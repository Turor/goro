package main

// Hand sculpting round trip (t471u): "I wonder if theres a way where I could
// work on the surface in a program that allows me to smooth the surfaces
// with autosaving of my work with undo and redo ... I could clean up all the
// vertexes and then you could transform it back into what it needs to be".
//
// `plan -sculpt-dump <file.npz>` writes the finished stitched world (after
// the seam blend, cliffs, corridors, walls, seam sync and the void fill) as
// one grid per placement group: one sample per GAT cell (the unit every plan
// pass edits; a GND tile is 2x2 of them), the world height of the cell's one
// visible surface, the map that owns it and flags (walkable, water, city,
// locked, ...). tools/seamless/blender/export_blend.py turns it into a .blend
// with one vertex per sample; import_blend.py reads the sculpted .blend back
// and writes an override: per group the flat indexes of the samples that
// moved, their height delta and their height at export.
//
// plan.yaml `sculpt: [overrides/sculpt-*.npz]` applies the overrides inside
// the normal pipeline, right after the seam sync (before the region A*
// checks): a delta moves the owner cell and every other map cell under the
// same world sample that carries the same surface (a hidden cell past a
// blended seam, a shared overlap), so seams stay one surface. Samples owned
// by a void fill patch are set to their sculpted height after the fill.
// Cities, vanilla maps (gef_fild13), the world rim and the straight portal
// corridors are locked: the exporter masks them, the importer reverts any
// edit there and the pipeline skips them again. The report
// (<out>/sculpt-report.md/.json) compares paths, cliff continuity, slopes and
// water before and after the sculpt.

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	sculptVersion     = 1
	sculptRim         = 2    // world rim cells locked (map borders with nothing past them)
	sculptSameSurface = 0.05 // a claimant this close to the owner height is the same surface
	sculptOrigTol     = 0.02 // owner height vs the height recorded at export
	sculptWaterTol    = 0.05 // water levels of two maps closer than this are one level
)

// per-sample flags (dump and .blend attribute "flags")
const (
	sfWalk   = 1 << iota // owner cell walkable
	sfWater              // owner cell wet (GAT water or under the map's water plane)
	sfTown               // owner is a city or a vanilla map
	sfLocked             // protected: town/vanilla, world rim or portal corridor
	sfRim                // within sculptRim cells of the world rim
	sfPortal             // straight portal corridor (seamPin columns each side)
	sfFill               // owner is a void fill patch
	sfDouble             // two visible maps claim the sample
)

// sculptCompMeta frames one placement group: the world rect (Pos frame,
// inclusive origin, w x h samples) and the side-by-side display shift the
// viewer uses.
type sculptCompMeta struct {
	Index  int    `json:"index"`
	Anchor string `json:"anchor"`
	X0     int    `json:"x0"`
	Y0     int    `json:"y0"`
	W      int    `json:"w"`
	H      int    `json:"h"`
	ShiftX int    `json:"shift_x"`
	ShiftY int    `json:"shift_y"`
}

type sculptMapMeta struct {
	Name    string   `json:"name"`
	Class   string   `json:"class"`
	Comp    int      `json:"comp"`
	X       int      `json:"x"`
	Y       int      `json:"y"`
	W       int      `json:"w"`
	H       int      `json:"h"`
	Z       float64  `json:"z"`
	Water   *float64 `json:"water,omitempty"` // world water level
	Town    bool     `json:"town,omitempty"`
	Vanilla bool     `json:"vanilla,omitempty"`
}

type sculptDumpMeta struct {
	Version  int              `json:"version"`
	Kind     string           `json:"kind"` // "seamless-sculpt-dump"
	Build    string           `json:"build"`
	Commit   string           `json:"commit"`
	Plan     string           `json:"plan"`
	Created  string           `json:"created"`
	CellSize float64          `json:"cell_size"` // world units per sample (GAT cells)
	Unit     string           `json:"unit"`
	Rim      int              `json:"rim"`
	Pin      int              `json:"portal_pin"`
	Flags    map[string]int   `json:"flags"`
	Maps     []sculptMapMeta  `json:"maps"`
	Comps    []sculptCompMeta `json:"comps"`
}

// sculptGrid is one placement group's surface: per world sample the owner
// map (index into names, -1 = uncovered), its world height and flags.
type sculptGrid struct {
	ci    int
	r     Rect // inclusive, Pos frame
	w, h  int
	hgt   []float32
	owner []int16
	cell  []int32 // owner's local cell index
	flags []uint8
}

func (g *sculptGrid) at(x, y int) (int, bool) {
	if x < g.r.X0 || y < g.r.Y0 || x > g.r.X1 || y > g.r.Y1 {
		return 0, false
	}
	return (y-g.r.Y0)*g.w + x - g.r.X0, true
}

func compRect(w *World, comp []string) Rect {
	r := Rect{math.MaxInt32, math.MaxInt32, math.MinInt32, math.MinInt32}
	for _, n := range comp {
		p, m := w.Pos[n], w.Maps[n]
		r = Rect{min(r.X0, p.X), min(r.Y0, p.Y), max(r.X1, p.X+m.W-1), max(r.Y1, p.Y+m.H-1)}
	}
	return r
}

// sculptShifts lays the groups side by side exactly like the viewer export.
func sculptShifts(w *World) []Pt {
	shift := make([]Pt, len(w.Components))
	cursor, baseY := 0, 0
	for i, comp := range w.Components {
		r := Rect{math.MaxInt32, math.MaxInt32, math.MinInt32, math.MinInt32}
		for _, n := range comp {
			p, m := w.Pos[n], w.Maps[n]
			r = Rect{min(r.X0, p.X), min(r.Y0, p.Y), max(r.X1, p.X+m.W), max(r.Y1, p.Y+m.H)}
		}
		if i == 0 {
			shift[0], cursor, baseY = Pt{}, r.X1+600, r.Y0
			continue
		}
		shift[i] = Pt{cursor - r.X0, baseY - r.Y0}
		cursor += r.X1 - r.X0 + 400
	}
	return shift
}

func sculptLocked(m *MapInfo, vanilla map[string]bool) bool {
	return fixedTerrain(m) || vanilla[m.Name] || m.Vanilla
}

// cellWet is the water the client draws on a map cell (as seamcut's wet).
func cellWet(m *MapInfo, i int) bool {
	if isWater(m, i) {
		return true
	}
	if m.PondLevel != nil && float64(m.Height[i]) < *m.PondLevel-0.2 {
		return true
	}
	return m.WaterLevel != nil && float64(m.Height[i]) < *m.WaterLevel-0.2
}

// buildSculptGrid resolves the one surface of group ci. Owner order: a
// visible map cell, then a visible fill patch cell, then a hidden cell;
// between two visible maps a city wins, else the first name.
func buildSculptGrid(w *World, z map[string]float64, ci int, index map[string]int, vanilla map[string]bool) *sculptGrid {
	comp := append([]string(nil), w.Components[ci]...)
	sort.Strings(comp)
	r := compRect(w, comp)
	g := &sculptGrid{ci: ci, r: r, w: r.X1 - r.X0 + 1, h: r.Y1 - r.Y0 + 1}
	n := g.w * g.h
	g.hgt = make([]float32, n)
	g.owner = make([]int16, n)
	g.cell = make([]int32, n)
	g.flags = make([]uint8, n)
	rank := make([]int8, n)
	for k := range g.owner {
		g.owner[k], rank[k], g.hgt[k] = -1, 127, float32(math.NaN())
	}
	double := make([]bool, n)
	for _, name := range comp {
		m := w.Maps[name]
		p := w.Pos[name]
		fill := m.Class == "fill"
		town := sculptLocked(m, vanilla)
		for y := 0; y < m.H; y++ {
			for x := 0; x < m.W; x++ {
				i := y*m.W + x
				k, _ := g.at(p.X+x, p.Y+y)
				var rk int8
				switch {
				case m.Hidden[i]:
					rk = 2
				case fill:
					rk = 1
				}
				cur := rank[k]
				take := rk < cur
				if rk == 0 && cur == 0 {
					double[k] = true
					o := w.Maps[nameAt(index, g.owner[k])]
					if town && !sculptLocked(o, vanilla) {
						take = true
					}
				}
				if take {
					rank[k], g.owner[k], g.cell[k] = rk, int16(index[name]), int32(i)
				}
			}
		}
	}
	names := indexNames(index)
	for k, o := range g.owner {
		if o < 0 {
			continue
		}
		m := w.Maps[names[o]]
		i := int(g.cell[k])
		g.hgt[k] = float32(z[m.Name] + float64(m.Height[i]))
		var f uint8
		if m.Walk[i] != 0 {
			f |= sfWalk
		}
		if cellWet(m, i) {
			f |= sfWater
		}
		if sculptLocked(m, vanilla) {
			f |= sfTown | sfLocked
		}
		if m.Class == "fill" {
			f |= sfFill
		}
		if double[k] {
			f |= sfDouble
		}
		g.flags[k] = f
	}
	// world rim: a covered sample with an uncovered one within sculptRim
	for y := 0; y < g.h; y++ {
		for x := 0; x < g.w; x++ {
			k := y*g.w + x
			if g.owner[k] < 0 {
				continue
			}
		rim:
			for dy := -sculptRim; dy <= sculptRim; dy++ {
				for dx := -sculptRim; dx <= sculptRim; dx++ {
					xx, yy := x+dx, y+dy
					if xx < 0 || yy < 0 || xx >= g.w || yy >= g.h || g.owner[yy*g.w+xx] < 0 {
						g.flags[k] |= sfRim | sfLocked
						break rim
					}
				}
			}
		}
	}
	// straight portal corridors: the seamPin columns each side of every
	// crossing entrance, across the whole overlap band (and 2 rows past it)
	in := map[string]bool{}
	for _, nm := range comp {
		in[nm] = true
	}
	for _, c := range w.Crossings {
		if !in[c.A] || !in[c.B] {
			continue
		}
		bs, ok := pairSeam(w, c.A, c.B)
		if !ok {
			continue
		}
		for _, e := range []struct {
			n string
			p Pt
		}{{c.A, c.PortalA}, {c.B, c.PortalB}} {
			q := w.Pos[e.n].Add(e.p)
			t := q.X
			if bs.crossX {
				t = q.Y
			}
			for s := bs.s0 - 2; s <= bs.s1+2; s++ {
				for tt := t - seamPin; tt <= t+seamPin; tt++ {
					x, y := tt, s
					if bs.crossX {
						x, y = s, tt
					}
					if k, ok := g.at(x, y); ok && g.owner[k] >= 0 {
						g.flags[k] |= sfPortal | sfLocked
					}
				}
			}
		}
	}
	return g
}

func indexNames(index map[string]int) []string {
	out := make([]string, len(index))
	for n, i := range index {
		out[i] = n
	}
	return out
}

func nameAt(index map[string]int, o int16) string {
	for n, i := range index {
		if i == int(o) {
			return n
		}
	}
	return ""
}

func sculptIndex(w *World) map[string]int {
	index := map[string]int{}
	for i, n := range sortedKeys(w.Pos) {
		index[n] = i
	}
	return index
}

func planCommit(planPath string) string {
	if v := os.Getenv("SEAMLESS_PLAN_COMMIT"); v != "" {
		return v
	}
	dir := filepath.Dir(planPath)
	out, err := exec.Command("git", "-C", dir, "rev-parse", "--short=12", "HEAD").Output()
	if err != nil {
		return "unknown"
	}
	c := strings.TrimSpace(string(out))
	if st, err := exec.Command("git", "-C", dir, "status", "--porcelain", "--", ".").Output(); err == nil && len(strings.TrimSpace(string(st))) > 0 {
		c += "-dirty"
	}
	return c
}

// writeSculptDump writes the finished world for export_blend.py.
func writeSculptDump(path string, w *World, z map[string]float64, planPath string, vanilla map[string]bool) (sculptDumpMeta, error) {
	index := sculptIndex(w)
	names := indexNames(index)
	shift := sculptShifts(w)
	meta := sculptDumpMeta{Version: sculptVersion, Kind: "seamless-sculpt-dump", Build: "sculpt-" + time.Now().Format("200601021504"),
		Commit: planCommit(planPath), Plan: filepath.Base(planPath), Created: time.Now().Format(time.RFC3339), CellSize: 1,
		Unit: "GAT cell (x east, y north, z up, heights in cells)", Rim: sculptRim, Pin: seamPin,
		Flags: map[string]int{"walk": sfWalk, "water": sfWater, "town": sfTown, "locked": sfLocked, "rim": sfRim, "portal": sfPortal, "fill": sfFill, "double": sfDouble}}
	for _, n := range names {
		m := w.Maps[n]
		mm := sculptMapMeta{Name: n, Class: m.Class, Comp: w.Component[n], X: w.Pos[n].X, Y: w.Pos[n].Y, W: m.W, H: m.H, Z: z[n],
			Town: fixedTerrain(m), Vanilla: vanilla[n] || m.Vanilla}
		if lv, ok := waterLevel(w, z, n); ok {
			mm.Water = &lv
		}
		meta.Maps = append(meta.Maps, mm)
	}
	var zw npzWriter
	for ci := range w.Components {
		g := buildSculptGrid(w, z, ci, index, vanilla)
		comp := append([]string(nil), w.Components[ci]...)
		sort.Strings(comp)
		cm := sculptCompMeta{Index: ci, Anchor: comp[0], X0: g.r.X0, Y0: g.r.Y0, W: g.w, H: g.h, ShiftX: shift[ci].X, ShiftY: shift[ci].Y}
		meta.Comps = append(meta.Comps, cm)
		pre := fmt.Sprintf("c%d_", ci)
		sh := []int{g.h, g.w}
		if err := zw.add(pre+"h", sh, g.hgt); err != nil {
			return meta, err
		}
		if err := zw.add(pre+"owner", sh, g.owner); err != nil {
			return meta, err
		}
		if err := zw.add(pre+"flags", sh, g.flags); err != nil {
			return meta, err
		}
	}
	b, err := json.Marshal(meta)
	if err != nil {
		return meta, err
	}
	if err := zw.add("meta", []int{len(b)}, b); err != nil {
		return meta, err
	}
	return meta, zw.write(path)
}

// sculptOverride is one import_blend.py result.
type sculptOverride struct {
	Path  string
	Meta  sculptOverrideMeta
	Comps []sculptOvComp
}

type sculptOverrideMeta struct {
	Version int              `json:"version"`
	Kind    string           `json:"kind"` // "seamless-sculpt-override"
	Source  string           `json:"source_build"`
	Commit  string           `json:"source_commit"`
	Created string           `json:"created"`
	Comps   []sculptCompMeta `json:"comps"`
}

type sculptOvComp struct {
	meta  sculptCompMeta
	idx   []int32
	delta []float32
	orig  []float32
	fill  []uint8
}

func loadSculptOverride(path string) (*sculptOverride, error) {
	arr, err := readNPZ(path)
	if err != nil {
		return nil, err
	}
	ma, ok := arr["meta"]
	if !ok || ma.U8 == nil {
		return nil, fmt.Errorf("%s: no meta", path)
	}
	o := &sculptOverride{Path: path}
	if err := json.Unmarshal(ma.U8, &o.Meta); err != nil {
		return nil, fmt.Errorf("%s: meta: %w", path, err)
	}
	if o.Meta.Kind != "seamless-sculpt-override" || o.Meta.Version != sculptVersion {
		return nil, fmt.Errorf("%s: not a sculpt override v%d (%q v%d)", path, sculptVersion, o.Meta.Kind, o.Meta.Version)
	}
	for k, cm := range o.Meta.Comps {
		pre := fmt.Sprintf("c%d_", k)
		c := sculptOvComp{meta: cm, idx: arr[pre+"idx"].I32, delta: arr[pre+"delta"].F32, orig: arr[pre+"orig"].F32, fill: arr[pre+"fill"].U8}
		n := len(c.idx)
		if len(c.delta) != n || len(c.orig) != n || len(c.fill) != n {
			return nil, fmt.Errorf("%s: group %s: array lengths %d/%d/%d/%d", path, cm.Anchor, n, len(c.delta), len(c.orig), len(c.fill))
		}
		for _, v := range c.idx {
			if v < 0 || int(v) >= cm.W*cm.H {
				return nil, fmt.Errorf("%s: group %s: index %d outside %dx%d", path, cm.Anchor, v, cm.W, cm.H)
			}
		}
		o.Comps = append(o.Comps, c)
	}
	return o, nil
}

// SculptReport is the sculpt section of a plan run.
type SculptReport struct {
	Files         []string       `json:"files"`
	Sources       []string       `json:"source_builds"`
	Samples       int            `json:"samples_changed"`   // world samples with a delta
	MapCells      int            `json:"map_cells_changed"` // map cells moved (owner + same-surface claimants)
	FillCells     int            `json:"fill_cells_set"`
	MaxDelta      float64        `json:"max_abs_delta"`
	MeanDelta     float64        `json:"mean_abs_delta"`
	Raised        int            `json:"samples_raised"`
	Lowered       int            `json:"samples_lowered"`
	LockedSkipped int            `json:"locked_skipped"`
	Stale         int            `json:"stale_samples"`   // owner height no longer matches the export
	Missing       int            `json:"missing_samples"` // group or sample not in this plan
	PerMap        map[string]int `json:"cells_per_map"`

	PathsChecked     int      `json:"crossing_paths_checked"`
	PathsBroken      []string `json:"crossing_paths_broken,omitempty"`
	PathsSteeper     []string `json:"crossing_paths_steeper,omitempty"`
	CliffPairs       int      `json:"cliff_pairs"`
	CliffBefore      int      `json:"cliff_pairs_continuous_before"`
	CliffAfter       int      `json:"cliff_pairs_continuous_after"`
	CliffBroken      []string `json:"cliff_pairs_broken,omitempty"`
	SteepBefore      int      `json:"steep_walk_steps_before"` // walkable neighbour steps > cliffStepTol near the edits
	SteepAfter       int      `json:"steep_walk_steps_after"`
	MaxWalkStep      float64  `json:"max_walk_step_after"`
	Flooded          int      `json:"samples_flooded"`
	Dried            int      `json:"samples_dried"`
	WaterMismatchBef int      `json:"water_level_mismatch_before"`
	WaterMismatchAft int      `json:"water_level_mismatch_after"`
	Failures         []string `json:"failures,omitempty"`
}

type sculptState struct {
	paths  map[string]PathCheck
	cliffs map[string]bool
}

// sculptRun carries the overrides through one plan run.
type sculptRun struct {
	ovs     []*sculptOverride
	vanilla map[string]bool
	cliffs  *CliffReport
	before  sculptState
	grids   map[int]*sculptGrid // owner grids before the edit, per group
	touched map[int][]int       // edited samples (grid index) per group
	sumAbs  float64
	rep     SculptReport
}

// beginSculpt loads the plan's overrides, measures the world and applies
// every non-fill sample. It returns nil when the plan has none.
func beginSculpt(p *PlanFile, planPath string, w *World, z map[string]float64, cliffs *CliffReport, vanilla map[string]bool) (*sculptRun, error) {
	if len(p.Sculpt) == 0 {
		return nil, nil
	}
	sr := &sculptRun{vanilla: vanilla, cliffs: cliffs, grids: map[int]*sculptGrid{}, touched: map[int][]int{}}
	sr.rep.PerMap = map[string]int{}
	for _, f := range p.Sculpt {
		path := f
		if !filepath.IsAbs(path) {
			path = filepath.Join(filepath.Dir(planPath), f)
		}
		o, err := loadSculptOverride(path)
		if err != nil {
			return nil, fmt.Errorf("sculpt: %w", err)
		}
		sr.ovs = append(sr.ovs, o)
		sr.rep.Files = append(sr.rep.Files, f)
		sr.rep.Sources = append(sr.rep.Sources, o.Meta.Source+" @ "+o.Meta.Commit)
	}
	sr.before = sculptMeasure(w, z, cliffs)
	index := sculptIndex(w)
	for _, o := range sr.ovs {
		for _, c := range o.Comps {
			ci, ok := w.Component[c.meta.Anchor]
			if !ok {
				sr.rep.Missing += len(c.idx)
				continue
			}
			if _, ok := sr.grids[ci]; !ok {
				sr.grids[ci] = buildSculptGrid(w, z, ci, index, vanilla)
			}
		}
	}
	sr.apply(w, z, false)
	return sr, nil
}

// apply moves the map cells under every edited sample (fill: only the
// samples a fill patch owned at export, set to their sculpted height).
func (sr *sculptRun) apply(w *World, z map[string]float64, fill bool) {
	index := sculptIndex(w)
	names := indexNames(index)
	sumAbs := 0.0
	// the surface each override was exported from: the world before the
	// edits for the first, rebuilt after every override that touched the
	// group (chained overrides); fill samples read the filled world
	cur := map[int]*sculptGrid{}
	dirty := map[int]bool{}
	grid := func(ci int) *sculptGrid {
		g, ok := cur[ci]
		if !ok || dirty[ci] {
			if !ok && !fill && sr.grids[ci] != nil {
				g = sr.grids[ci]
			} else {
				g = buildSculptGrid(w, z, ci, index, sr.vanilla)
			}
			cur[ci], dirty[ci] = g, false
		}
		return g
	}
	for _, o := range sr.ovs {
		done := map[int]bool{}
		for _, c := range o.Comps {
			ci, ok := w.Component[c.meta.Anchor]
			if !ok {
				continue
			}
			g := grid(ci)
			done[ci] = true
			comp := append([]string(nil), w.Components[ci]...)
			sort.Strings(comp)
			for k, idx := range c.idx {
				if (c.fill[k] != 0) != fill {
					continue
				}
				d := float64(c.delta[k])
				if d == 0 || math.IsNaN(d) {
					continue
				}
				x, y := c.meta.X0+int(idx)%c.meta.W, c.meta.Y0+int(idx)/c.meta.W
				gk, ok := g.at(x, y)
				if !ok || g.owner[gk] < 0 {
					sr.rep.Missing++
					continue
				}
				if g.flags[gk]&sfLocked != 0 {
					sr.rep.LockedSkipped++
					continue
				}
				ho := float64(g.hgt[gk])
				orig := float64(c.orig[k])
				if !fill && math.Abs(ho-orig) > sculptOrigTol {
					sr.rep.Stale++
				}
				owner := names[g.owner[gk]]
				moved := 0
				for _, n := range comp {
					m := w.Maps[n]
					if (m.Class == "fill") != fill {
						continue
					}
					q := Pt{x, y}.Sub(w.Pos[n])
					if q.X < 0 || q.Y < 0 || q.X >= m.W || q.Y >= m.H {
						continue
					}
					i := q.Y*m.W + q.X
					if fill {
						m.Height[i] = float32(orig + d - z[n])
						moved++
						continue
					}
					hm := z[n] + float64(m.Height[i])
					if n == owner || math.Abs(hm-ho) <= sculptSameSurface {
						m.Height[i] += float32(d)
						moved++
						sr.rep.PerMap[n]++
					}
				}
				if moved == 0 {
					continue
				}
				if fill {
					sr.rep.FillCells += moved
				} else {
					sr.rep.MapCells += moved
					sr.touched[ci] = append(sr.touched[ci], gk)
				}
				sr.rep.Samples++
				sumAbs += math.Abs(d)
				sr.rep.MaxDelta = math.Max(sr.rep.MaxDelta, math.Abs(d))
				if d > 0 {
					sr.rep.Raised++
				} else {
					sr.rep.Lowered++
				}
			}
		}
		for ci := range done {
			dirty[ci] = true
		}
	}
	sr.sumAbs += sumAbs
	if sr.rep.Samples > 0 {
		sr.rep.MeanDelta = round2(sr.sumAbs / float64(sr.rep.Samples))
	}
	sr.rep.MaxDelta = round2(sr.rep.MaxDelta)
}

// sculptMeasure takes what the checks compare: the A* walk of every
// crossing, the continuity of every joined cliff pair and the water level
// mismatch between overlapping maps.
func sculptMeasure(w *World, z map[string]float64, cliffs *CliffReport) sculptState {
	st := sculptState{paths: map[string]PathCheck{}, cliffs: map[string]bool{}}
	for i, c := range w.Crossings {
		if _, ok := w.Pos[c.A]; !ok {
			continue
		}
		if _, ok := w.Pos[c.B]; !ok {
			continue
		}
		if ma, mb := w.Maps[c.A], w.Maps[c.B]; ma.Lake != nil || mb.Lake != nil || ma.Class == "fill" || mb.Class == "fill" {
			continue
		}
		g, ok := pairSeam(w, c.A, c.B)
		if !ok {
			continue
		}
		st.paths[fmt.Sprintf("%s/%s#%d", c.A, c.B, i)] = checkJoin(w, z, crossJoin(w, c, g))
	}
	if cliffs != nil {
		for _, r := range cliffs.Results {
			if len(r.Pairs) == 0 {
				continue
			}
			g, ok := pairSeam(w, r.A, r.B)
			if !ok {
				continue
			}
			sa, sb := r.Line-r.Depth[0], r.Line+1+r.Depth[1]
			for j, p := range r.Pairs {
				cp := cliffContinuity(w, z, g, p, sa, sb)
				st.cliffs[fmt.Sprintf("%s %s tier %d #%d", r.Seam, p.Side, p.Tier, j)] = cp.Ok
			}
		}
	}
	return st
}

// waterMismatch counts the places where the visible surface passes from
// one map's water to another map's water at a different level: grid
// neighbours owned by two maps, both wet, levels more than sculptWaterTol
// apart (the seam-cut "level mismatch" seen on the one surface).
func waterMismatch(w *World, z map[string]float64, g *sculptGrid, names []string) int {
	lv := map[int16]*float64{}
	level := func(o int16) *float64 {
		if v, ok := lv[o]; ok {
			return v
		}
		var p *float64
		if l, ok := waterLevel(w, z, names[o]); ok {
			p = &l
		}
		lv[o] = p
		return p
	}
	n := 0
	for y := 0; y < g.h; y++ {
		for x := 0; x < g.w; x++ {
			k := y*g.w + x
			if g.owner[k] < 0 || g.flags[k]&sfWater == 0 {
				continue
			}
			for _, k2 := range []int{k + 1, k + g.w} {
				if (k2 == k+1 && x+1 >= g.w) || k2 >= len(g.owner) {
					continue
				}
				if g.owner[k2] < 0 || g.owner[k2] == g.owner[k] || g.flags[k2]&sfWater == 0 {
					continue
				}
				la, lb := level(g.owner[k]), level(g.owner[k2])
				if la != nil && lb != nil && math.Abs(*la-*lb) > sculptWaterTol {
					n++
				}
			}
		}
	}
	return n
}

// check measures the world again after the edit and compares.
func (sr *sculptRun) check(w *World, z map[string]float64) {
	after := sculptMeasure(w, z, sr.cliffs)
	r := &sr.rep
	for _, k := range sortedKeys(sr.before.paths) {
		b := sr.before.paths[k]
		a, ok := after.paths[k]
		r.PathsChecked++
		switch {
		case b.Found && (!ok || !a.Found):
			r.PathsBroken = append(r.PathsBroken, k)
		case b.Found && a.MaxStep > math.Max(b.MaxStep, cliffStepTol)+0.01:
			r.PathsSteeper = append(r.PathsSteeper, fmt.Sprintf("%s (steepest step %.2f -> %.2f)", k, b.MaxStep, a.MaxStep))
		}
	}
	for _, k := range sortedKeys(sr.before.cliffs) {
		r.CliffPairs++
		if sr.before.cliffs[k] {
			r.CliffBefore++
		}
		if after.cliffs[k] {
			r.CliffAfter++
		}
		if sr.before.cliffs[k] && !after.cliffs[k] {
			r.CliffBroken = append(r.CliffBroken, k)
		}
	}
	index := sculptIndex(w)
	names := indexNames(index)
	for _, ci := range sortedIntKeys(sr.touched) {
		bg := sr.grids[ci]
		ag := buildSculptGrid(w, z, ci, index, sr.vanilla)
		r.WaterMismatchBef += waterMismatch(w, z, bg, names)
		r.WaterMismatchAft += waterMismatch(w, z, ag, names)
		seen := map[[2]int]bool{}
		once := map[int]bool{}
		for _, k := range sr.touched[ci] {
			if once[k] {
				continue
			}
			once[k] = true
			if bw, aw := bg.flags[k]&sfWater != 0, ag.flags[k]&sfWater != 0; bw != aw {
				if aw {
					r.Flooded++
				} else {
					r.Dried++
				}
			}
			x, y := k%bg.w, k/bg.w
			for _, d := range []Pt{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				xx, yy := x+d.X, y+d.Y
				if xx < 0 || yy < 0 || xx >= bg.w || yy >= bg.h {
					continue
				}
				k2 := yy*bg.w + xx
				key := [2]int{min(k, k2), max(k, k2)}
				if seen[key] {
					continue
				}
				seen[key] = true
				steep := func(g *sculptGrid) (bool, float64) {
					if g.owner[k] < 0 || g.owner[k2] < 0 || g.flags[k]&sfWalk == 0 || g.flags[k2]&sfWalk == 0 {
						return false, 0
					}
					dh := math.Abs(float64(g.hgt[k] - g.hgt[k2]))
					return dh > cliffStepTol, dh
				}
				if s, _ := steep(bg); s {
					r.SteepBefore++
				}
				s, dh := steep(ag)
				if s {
					r.SteepAfter++
				}
				r.MaxWalkStep = math.Max(r.MaxWalkStep, round2(dh))
			}
		}
	}
	if len(r.PathsBroken) > 0 {
		r.Failures = append(r.Failures, fmt.Sprintf("%d crossing walks broken", len(r.PathsBroken)))
	}
	if len(r.PathsSteeper) > 0 {
		r.Failures = append(r.Failures, fmt.Sprintf("%d crossing walks steeper than %.0f per cell", len(r.PathsSteeper), cliffStepTol))
	}
	if len(r.CliffBroken) > 0 {
		r.Failures = append(r.Failures, fmt.Sprintf("%d joined cliff pairs no longer continuous", len(r.CliffBroken)))
	}
	if r.SteepAfter > r.SteepBefore {
		r.Failures = append(r.Failures, fmt.Sprintf("walkable steps steeper than %.0f near the edits %d -> %d", cliffStepTol, r.SteepBefore, r.SteepAfter))
	}
	if r.WaterMismatchAft > r.WaterMismatchBef {
		r.Failures = append(r.Failures, fmt.Sprintf("water level mismatch cells %d -> %d", r.WaterMismatchBef, r.WaterMismatchAft))
	}
}

func sortedIntKeys[T any](m map[int]T) []int {
	out := make([]int, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Ints(out)
	return out
}

func (r SculptReport) summary() string {
	s := fmt.Sprintf("%d samples (%d map cells, %d fill cells) from %d file(s), max |delta| %.2f, mean %.2f, %d raised / %d lowered; locked skipped %d, stale %d, missing %d; walks %d checked (%d broken, %d steeper); cliff pairs continuous %d -> %d of %d; steep walk steps near edits %d -> %d (max %.2f); flooded %d, dried %d; water mismatch %d -> %d",
		r.Samples, r.MapCells, r.FillCells, len(r.Files), r.MaxDelta, r.MeanDelta, r.Raised, r.Lowered, r.LockedSkipped, r.Stale, r.Missing,
		r.PathsChecked, len(r.PathsBroken), len(r.PathsSteeper), r.CliffBefore, r.CliffAfter, r.CliffPairs, r.SteepBefore, r.SteepAfter, r.MaxWalkStep, r.Flooded, r.Dried, r.WaterMismatchBef, r.WaterMismatchAft)
	if len(r.Failures) == 0 {
		return s + "; checks PASS"
	}
	return s + "; checks FAIL: " + strings.Join(r.Failures, ", ")
}

func (r SculptReport) markdown() string {
	var b strings.Builder
	b.WriteString("# Sculpt override report\n\n")
	fmt.Fprintf(&b, "Files: %s (from %s)\n\n", strings.Join(r.Files, ", "), strings.Join(r.Sources, ", "))
	b.WriteString("| | |\n|---|---|\n")
	row := func(k string, v any) { fmt.Fprintf(&b, "| %s | %v |\n", k, v) }
	row("samples changed", r.Samples)
	row("map cells moved (owner + same-surface)", r.MapCells)
	row("fill patch cells set", r.FillCells)
	row("max abs delta (cells)", r.MaxDelta)
	row("mean abs delta", r.MeanDelta)
	row("raised / lowered", fmt.Sprintf("%d / %d", r.Raised, r.Lowered))
	row("locked samples skipped", r.LockedSkipped)
	row("stale samples (plan changed since export)", r.Stale)
	row("missing samples", r.Missing)
	row("crossing walks checked", r.PathsChecked)
	row("crossing walks broken", len(r.PathsBroken))
	row("crossing walks steeper", len(r.PathsSteeper))
	row("cliff pairs continuous before -> after", fmt.Sprintf("%d -> %d of %d", r.CliffBefore, r.CliffAfter, r.CliffPairs))
	row("steep walkable steps near the edits", fmt.Sprintf("%d -> %d (max %.2f)", r.SteepBefore, r.SteepAfter, r.MaxWalkStep))
	row("samples flooded / dried", fmt.Sprintf("%d / %d", r.Flooded, r.Dried))
	row("water level mismatch cells", fmt.Sprintf("%d -> %d", r.WaterMismatchBef, r.WaterMismatchAft))
	if len(r.Failures) == 0 {
		row("checks", "PASS")
	} else {
		row("checks", "FAIL: "+strings.Join(r.Failures, "; "))
	}
	list := func(t string, v []string) {
		if len(v) == 0 {
			return
		}
		fmt.Fprintf(&b, "\n## %s\n\n", t)
		for _, s := range v {
			b.WriteString("- " + s + "\n")
		}
	}
	list("Broken crossing walks", r.PathsBroken)
	list("Steeper crossing walks", r.PathsSteeper)
	list("Cliff pairs no longer continuous", r.CliffBroken)
	if len(r.PerMap) > 0 {
		b.WriteString("\n## Cells moved per map\n\n| map | cells |\n|---|---|\n")
		for _, n := range sortedKeys(r.PerMap) {
			fmt.Fprintf(&b, "| %s | %d |\n", n, r.PerMap[n])
		}
	}
	return b.String()
}

// write prints the summary and writes <out>/sculpt-report.{md,json}.
func (sr *sculptRun) write(out string) error {
	fmt.Println("sculpt: " + sr.rep.summary())
	b, _ := json.MarshalIndent(sr.rep, "", "  ")
	if err := os.WriteFile(filepath.Join(out, "sculpt-report.json"), append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(out, "sculpt-report.md"), []byte(sr.rep.markdown()), 0o644)
}
