package main

// Plan features of t413u-t420u: crops, dropped maps, explicit connector
// fields, restyled void fills (water, mountains, meadows with roads),
// walled guard entrances, decorations (village houses, trees), bridges and
// hand-shaped connector fields. Every one edits the in-memory maps the
// viewer export and the A* checks read; none touches a game file. Models
// they add are listed per map (Decor) for the client RSW edits and drawn
// as boxes in the viewer.

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"os"
	"sort"
	"strings"
)

// PathSpec is an explicit carve_region join: walked (and carved) from From
// on Maps[0] to To on the last map; a three-map path runs through Maps[1].
type PathSpec struct {
	Maps  []string `yaml:"maps"`
	From  Pt       `yaml:"from"`
	To    Pt       `yaml:"to"`
	Width int      `yaml:"width,omitempty"`
	Road  bool     `yaml:"road,omitempty"`
	Wind  float64  `yaml:"wind,omitempty"`
}

// CropSpec takes cells out of Map: every cell under Overlap maps'
// rectangles (placed) grown by Margin, and every Rect (local x0 y0 x1 y1).
// Cut cells are blocked and hidden where the other map covers them.
type CropSpec struct {
	Map     string   `yaml:"map"`
	Overlap []string `yaml:"overlap,omitempty"`
	Rects   [][4]int `yaml:"rects,omitempty"`
	Margin  int      `yaml:"margin,omitempty"`
}

// FieldSpec places a new connector field at Offset (its origin) in
// LinkTo's frame. Style valley: hills cut by the plan's paths.
type FieldSpec struct {
	Name   string `yaml:"name"`
	LinkTo string `yaml:"link_to"`
	Offset Pt     `yaml:"offset"`
	W      int    `yaml:"w"`
	H      int    `yaml:"h"`
	Style  string `yaml:"style,omitempty"`
	// Extend names the map this field is folded into (t485u): the field is
	// that map's new columns/rows on Side, not a new map, and is painted from it.
	Extend string `yaml:"extend,omitempty"`
	Side   string `yaml:"side,omitempty"`
}

// FillSpec restyles the void fill patch whose neighbours include every
// Match map. Style water: water with shore rows and an optional mountain;
// water_plateau: a water band Band cells wide, then a mountain plateau;
// meadow: a walkable field renamed Name with roads between Roads entrances.
type FillSpec struct {
	Match      []string  `yaml:"match"`
	Style      string    `yaml:"style"`
	Name       string    `yaml:"name,omitempty"`
	Shore      int       `yaml:"shore,omitempty"`
	Band       int       `yaml:"band,omitempty"`
	Mountain   string    `yaml:"mountain_near,omitempty"`
	MountainR  int       `yaml:"mountain_radius,omitempty"`
	MountainH  float64   `yaml:"mountain_height,omitempty"`
	Roads      []RoadEnd `yaml:"roads,omitempty"`
	RoadWidth  int       `yaml:"road_width,omitempty"`
	Trees      int       `yaml:"trees,omitempty"`
	TreeModels []string  `yaml:"tree_models,omitempty"`
	// Region makes the patch when no void fill matches (the ground is open
	// to the outside, not a hole): the uncovered cells of Rect (x0 y0 x1 y1
	// in Map's frame) become a new fill patch
	Region *FillRegion `yaml:"region,omitempty"`
}

// FillRegion is a rectangle in a placed map's frame.
type FillRegion struct {
	Map  string `yaml:"map"`
	Rect [4]int `yaml:"rect"`
}

// RoadEnd is an entrance of a meadow fill: a walkable cell of Map.
type RoadEnd struct {
	Map string `yaml:"map"`
	At  *Pt    `yaml:"at,omitempty"` // local cell (default: the walkable cell nearest the patch centre)
}

// GuardSpec is a guard NPC standing at an entrance to wall off.
type GuardSpec struct {
	Map  string `yaml:"map"`
	NPC  string `yaml:"npc"`
	X    int    `yaml:"x"`
	Y    int    `yaml:"y"`
	Open string `yaml:"open,omitempty"` // left open (reason)
}

// DecorSpec adds models along Map. Style village: houses and props along
// the walkable floor of the rows Rows (local y0 y1).
type DecorSpec struct {
	Map    string     `yaml:"map"`
	Style  string     `yaml:"style"`
	Rows   [2]int     `yaml:"rows,omitempty"`
	Models []ModelDef `yaml:"models"`
	Count  int        `yaml:"count,omitempty"`
	Path   int        `yaml:"path,omitempty"` // width of the village path kept clear (default 6)
}

// ModelDef is one model kind: RSM name and its viewer box (cells).
type ModelDef struct {
	Name   string  `yaml:"name"`
	W      float64 `yaml:"w"`
	D      float64 `yaml:"d"`
	H      float64 `yaml:"h"`
	Weight int     `yaml:"weight,omitempty"`
	Kind   string  `yaml:"kind,omitempty"` // house, prop, tree, fence
}

// BridgeSpec lays a deck From -> To (local cells of Map), Width wide.
type BridgeSpec struct {
	Map   string `yaml:"map"`
	From  Pt     `yaml:"from"`
	To    Pt     `yaml:"to"`
	Width int    `yaml:"width,omitempty"`
}

// DesignSpec shapes a connector field: hills, a pond, tree clusters and
// ruins (the road is a carve_region path with wind).
type DesignSpec struct {
	Map        string     `yaml:"map"`
	Hills      float64    `yaml:"hills,omitempty"`
	Pond       bool       `yaml:"pond,omitempty"`
	Trees      int        `yaml:"trees,omitempty"`
	TreeModels []ModelDef `yaml:"tree_models,omitempty"`
	Ruins      []ModelDef `yaml:"ruins,omitempty"`
	Edge       int        `yaml:"edge,omitempty"` // rows next to each joined edge left as they are (default 14)
}

// Decor is one model a plan feature adds to a map.
type Decor struct {
	Model string  `json:"model"`
	Kind  string  `json:"kind"`
	X     float64 `json:"x"` // GAT cells, north-up
	Y     float64 `json:"y"`
	Z     float64 `json:"z"` // base height (local)
	Rot   float64 `json:"rot_y"`
	W     float64 `json:"-"`
	D     float64 `json:"-"`
	H     float64 `json:"-"`
}

func decorBoxes(m *MapInfo) [][7]float32 {
	var out [][7]float32
	for _, d := range m.Decor {
		out = append(out, [7]float32{float32(d.X), float32(d.Y), float32(d.Z), float32(d.W), float32(d.D), float32(d.H), float32(d.Rot)})
	}
	return out
}

func featureType(t string) bool {
	switch t {
	case "drop", "crop", "new_field", "fill_style", "walls", "decorate", "bridge", "design", "paint_style", "level":
		return true
	}
	return false
}

// valueNoise is smooth noise in [0,1] with cells of size s.
func valueNoise(p Pt, s int, seed int64) float64 {
	h := func(x, y int) float64 {
		v := uint64(int64(x)*73856093) ^ uint64(int64(y)*19349663) ^ uint64(seed*83492791)
		v ^= v >> 13
		v *= 0x5bd1e995
		v ^= v >> 15
		return float64(v%10007) / 10006
	}
	fx, fy := float64(p.X)/float64(s), float64(p.Y)/float64(s)
	x0, y0 := int(math.Floor(fx)), int(math.Floor(fy))
	tx, ty := fx-float64(x0), fy-float64(y0)
	tx, ty = tx*tx*(3-2*tx), ty*ty*(3-2*ty)
	a := h(x0, y0) + (h(x0+1, y0)-h(x0, y0))*tx
	b := h(x0, y0+1) + (h(x0+1, y0+1)-h(x0, y0+1))*tx
	return a + (b-a)*ty
}

func noCarveAt(w *World, maps []string, p Pt) bool {
	for _, n := range maps {
		m := w.Maps[n]
		q := p.Sub(w.Pos[n])
		if q.X >= 0 && q.Y >= 0 && q.X < m.W && q.Y < m.H && m.NoCarve[q.Y*m.W+q.X] {
			return true
		}
	}
	return false
}

// markRoad marks a disc of width/2 around every path cell as road on the
// maps that hold it.
func markRoad(w *World, maps []string, path []Pt, width int) {
	hw := float64(max(width, 2)) / 2
	r := int(math.Ceil(hw))
	for _, n := range maps {
		m, p0 := w.Maps[n], w.Pos[n]
		if m.Road == nil {
			m.Road = map[int]bool{}
		}
		for _, p := range path {
			for dy := -r; dy <= r; dy++ {
				for dx := -r; dx <= r; dx++ {
					if float64(dx*dx+dy*dy) > hw*hw {
						continue
					}
					q := p.Add(Pt{dx, dy}).Sub(p0)
					if q.X >= 0 && q.Y >= 0 && q.X < m.W && q.Y < m.H {
						m.Road[q.Y*m.W+q.X] = true
					}
				}
			}
		}
	}
}

// ---- drop ----------------------------------------------------------------

// DropResult lists a map taken out of the seamless plan.
type DropResult struct {
	Maps  []string `json:"maps"`
	Warps []string `json:"warps_kept_as_portals"` // its warps (they stay classic portals)
}

func applyDrops(p *PlanFile, maps map[string]*MapInfo, warps []Warp) (map[string]*MapInfo, []Warp, map[string]DropResult) {
	out := map[string]DropResult{}
	dropped := map[string]bool{}
	for _, e := range p.Entries {
		if e.Type != "drop" {
			continue
		}
		dr := DropResult{Maps: e.Maps}
		for _, n := range e.Maps {
			dropped[n] = true
		}
		for _, wp := range warps {
			if dropped[wp.Src] || dropped[wp.Dst] {
				dr.Warps = append(dr.Warps, fmt.Sprintf("%s %d,%d -> %s %d,%d (%s)", wp.Src, wp.X, wp.Y, wp.Dst, wp.DX, wp.DY, wp.Name))
			}
		}
		out[e.ID] = dr
	}
	if len(dropped) == 0 {
		return maps, warps, out
	}
	// a new map set (the before world keeps the old one)
	nm := map[string]*MapInfo{}
	for k, v := range maps {
		if !dropped[k] {
			nm[k] = v
		}
	}
	// warps keep their indexes (crossings refer to them); a warp to a map
	// that is not loaded never becomes a seam
	return nm, warps, out
}

// ---- crop ----------------------------------------------------------------

// CropResult is one cropped map.
type CropResult struct {
	Map           string         `json:"map"`
	Cells         int            `json:"cells_cut"`
	WalkableCut   int            `json:"walkable_cells_cut"`
	Hidden        int            `json:"cells_hidden"`
	OverlapBefore map[string]int `json:"overlap_walkable_before"` // walkable cells both maps claim
	OverlapAfter  map[string]int `json:"overlap_walkable_after"`
}

func walkOverlapW(w *World, a, b string) int {
	ma, mb := w.Maps[a], w.Maps[b]
	pa, pb := w.Pos[a], w.Pos[b]
	n := 0
	for y := 0; y < ma.H; y++ {
		for x := 0; x < ma.W; x++ {
			if !ma.walk(x, y) {
				continue
			}
			q := Pt{x, y}.Add(pa).Sub(pb)
			if mb.walk(q.X, q.Y) {
				n++
			}
		}
	}
	return n
}

func applyCrops(p *PlanFile, res []PlanResult, w *World, first bool) {
	for i, e := range p.Entries {
		if e.Type != "crop" {
			continue
		}
		var out []CropResult
		for _, cs := range e.Crops {
			m := w.Maps[cs.Map]
			p0, ok := w.Pos[cs.Map]
			if m == nil || !ok {
				continue
			}
			cr := CropResult{Map: cs.Map, OverlapBefore: map[string]int{}, OverlapAfter: map[string]int{}}
			for _, o := range cs.Overlap {
				if _, ok := w.Pos[o]; ok && first {
					cr.OverlapBefore[o] = walkOverlapW(w, cs.Map, o)
				}
			}
			if m.Hidden == nil {
				m.Hidden = map[int]bool{}
			}
			if m.NoCarve == nil {
				m.NoCarve = map[int]bool{}
			}
			cut := func(x, y int, hide bool) {
				if x < 0 || y < 0 || x >= m.W || y >= m.H {
					return
				}
				c := y*m.W + x
				if _, carved := m.Carved[c]; carved && m.Walk[c] != 0 {
					return // a planned path through the cut
				}
				cr.Cells++
				if m.Walk[c] != 0 {
					m.Walk[c] = 0
					m.Walkable--
					cr.WalkableCut++
				}
				if hide && !m.Hidden[c] {
					m.Hidden[c] = true
					cr.Hidden++
				}
			}
			for _, o := range cs.Overlap {
				om, ok := w.Maps[o], false
				var op Pt
				op, ok = w.Pos[o]
				if om == nil || !ok {
					continue
				}
				r := Rect{op.X, op.Y, op.X + om.W - 1, op.Y + om.H - 1}
				g := Rect{r.X0 - cs.Margin, r.Y0 - cs.Margin, r.X1 + cs.Margin, r.Y1 + cs.Margin}
				for y := 0; y < m.H; y++ {
					for x := 0; x < m.W; x++ {
						q := Pt{x, y}.Add(p0)
						if q.X < g.X0 || q.X > g.X1 || q.Y < g.Y0 || q.Y > g.Y1 {
							continue
						}
						in := q.X >= r.X0 && q.X <= r.X1 && q.Y >= r.Y0 && q.Y <= r.Y1
						cut(x, y, in)
					}
				}
			}
			for _, rc := range cs.Rects {
				for y := rc[1]; y <= rc[3]; y++ {
					for x := rc[0]; x <= rc[2]; x++ {
						cut(x, y, false)
					}
				}
			}
			for _, o := range cs.Overlap {
				if _, ok := w.Pos[o]; ok {
					cr.OverlapAfter[o] = walkOverlapW(w, cs.Map, o)
				}
			}
			out = append(out, cr)
		}
		if first {
			res[i].Feature = out
			res[i].Status = "ok"
			var parts []string
			for _, c := range out {
				parts = append(parts, fmt.Sprintf("%s: %d cells cut (%d walkable), overlap %v -> %v", c.Map, c.Cells, c.WalkableCut, c.OverlapBefore, c.OverlapAfter))
			}
			res[i].Detail = strings.Join(parts, "; ")
		} else if prev, ok := res[i].Feature.([]CropResult); ok {
			for k := range prev {
				if k < len(out) {
					prev[k].OverlapAfter = out[k].OverlapAfter
				}
			}
		}
	}
}

// ---- new_field -----------------------------------------------------------

func newFieldMap(f *FieldSpec) *MapInfo {
	nm := &MapInfo{Name: f.Name, Class: "field", W: f.W, H: f.H, HasGAT: true, Walk: make([]byte, f.W*f.H), Height: make([]float32, f.W*f.H)}
	nm.BBox = Rect{f.W, f.H, -1, -1}
	return nm
}

// fieldHeights gives a new field the heights of the maps around it
// (harmonic blend of the covered cells' world heights); valley style
// leaves it blocked for the paths to cut, the banks follow afterwards.
func fieldHeights(w *World, z map[string]float64, nm *MapInfo) {
	p0 := w.Pos[nm.Name]
	n := nm.W * nm.H
	inside := make([]bool, n)
	known := make([]bool, n)
	hv := make([]float64, n)
	for y := 0; y < nm.H; y++ {
		for x := 0; x < nm.W; x++ {
			i := y*nm.W + x
			inside[i] = true
			q := Pt{x, y}.Add(p0)
			for _, o := range sortedKeys(w.Pos) {
				if o == nm.Name || w.Component[o] != w.Component[nm.Name] {
					continue
				}
				om := w.Maps[o]
				l := q.Sub(w.Pos[o])
				if l.X >= 0 && l.Y >= 0 && l.X < om.W && l.Y < om.H && om.Walk != nil && !om.Hidden[l.Y*om.W+l.X] {
					known[i], inside[i] = true, false
					hv[i] = z[o] + float64(om.Height[l.Y*om.W+l.X])
					break
				}
			}
		}
	}
	any := false
	for _, k := range known {
		any = any || k
	}
	if any {
		harmonic(nm.W, nm.H, inside, known, [][]float64{hv}, 400)
	}
	for i := range hv {
		nm.Height[i] = float32(hv[i])
	}
}

// ---- fill_style ----------------------------------------------------------

// FillStyleResult is one restyled fill patch.
type FillStyleResult struct {
	Patch      string        `json:"patch"`
	Name       string        `json:"name"`
	Style      string        `json:"style"`
	Neighbours []string      `json:"neighbours"`
	Cells      int           `json:"cells"`
	Water      int           `json:"water_cells"`
	Mountain   int           `json:"mountain_cells"`
	Walkable   int           `json:"walkable_cells"`
	Level      float64       `json:"water_level,omitempty"`
	Peak       float64       `json:"peak,omitempty"`
	Roads      []PathCheck   `json:"roads,omitempty"`
	Carves     []CarveResult `json:"carves,omitempty"`
	Trees      int           `json:"trees,omitempty"`
}

// rimDist is, per patch cell, the 4-way distance to the nearest covered
// (rim) cell and that rim cell's height.
func rimDist(nm *MapInfo, vf *VoidFill, org Pt) ([]int, []float32) {
	n := nm.W * nm.H
	d := make([]int, n)
	h := make([]float32, n)
	for i := range d {
		d[i] = -1
	}
	var q []int
	for _, e := range vf.Edge {
		l := e.at.Sub(org)
		if l.X < 0 || l.Y < 0 || l.X >= nm.W || l.Y >= nm.H {
			continue
		}
		i := l.Y*nm.W + l.X
		if d[i] < 0 {
			d[i], h[i] = 0, nm.Height[i]
			q = append(q, i)
		}
	}
	for len(q) > 0 {
		i := q[0]
		q = q[1:]
		x, y := i%nm.W, i/nm.W
		for _, dd := range nbr8[:4] {
			ox, oy := x+dd.X, y+dd.Y
			if ox < 0 || oy < 0 || ox >= nm.W || oy >= nm.H {
				continue
			}
			o := oy*nm.W + ox
			if d[o] >= 0 {
				continue
			}
			d[o], h[o] = d[i]+1, h[i]
			q = append(q, o)
		}
	}
	return d, h
}

func rectDist(p Pt, r Rect) float64 {
	dx := math.Max(0, math.Max(float64(r.X0-p.X), float64(p.X-r.X1)))
	dy := math.Max(0, math.Max(float64(r.Y0-p.Y), float64(p.Y-r.Y1)))
	return math.Hypot(dx, dy)
}

func applyFillStyles(p *PlanFile, res []PlanResult, w *World, z map[string]float64) {
	for i, e := range p.Entries {
		if e.Type != "fill_style" || e.Fill == nil {
			continue
		}
		fs := e.Fill
		var name string
		for _, n := range sortedKeys(w.Maps) {
			m := w.Maps[n]
			if m.Fill != nil && hasAll(m.Fill.Neighbours, fs.Match) {
				if name == "" || m.Fill.Cells > w.Maps[name].Fill.Cells {
					name = n
				}
			}
		}
		if name == "" && fs.Region != nil {
			name = regionFill(w, z, fs.Region, e.ID)
		}
		if name == "" {
			res[i].Status, res[i].Detail = "unresolved", "no fill patch borders all of "+strings.Join(fs.Match, ", ")
			continue
		}
		nm := w.Maps[name]
		org := w.Pos[name]
		vf := nm.Fill
		fr := FillStyleResult{Patch: name, Name: name, Style: fs.Style, Neighbours: vf.Neighbours, Cells: vf.Cells}
		dist, rimH := rimDist(nm, vf, org)
		rng := rand.New(rand.NewSource(hashSeed(name + fs.Style)))
		switch fs.Style {
		case "water", "water_plateau":
			lvl := vf.HeightLo - 0.5
			if vf.WaterLevel != nil {
				lvl = *vf.WaterLevel
			}
			shore := fs.Shore
			if shore <= 0 {
				shore = 4
			}
			R := float64(fs.MountainR)
			if R <= 0 {
				R = 90
			}
			// the mountain is a peak standing off the named map: its centre
			// is R cells out from that map's rectangle, towards the middle
			// of the patch cells within 2R of it, so it rises out of the
			// water instead of walling the map's edge
			var mc Pt
			hasM := false
			if mm, ok := w.Maps[fs.Mountain]; ok && fs.Mountain != "" {
				mp := w.Pos[fs.Mountain]
				mr := Rect{mp.X, mp.Y, mp.X + mm.W - 1, mp.Y + mm.H - 1}
				var sx, sy, k float64
				for y := 0; y < nm.H; y++ {
					for x := 0; x < nm.W; x++ {
						if wp := (Pt{x, y}).Add(org); !nm.Hidden[y*nm.W+x] && rectDist(wp, mr) <= 2*R {
							sx, sy, k = sx+float64(wp.X), sy+float64(wp.Y), k+1
						}
					}
				}
				if k > 0 {
					cx, cy := float64(mr.X0+mr.X1)/2, float64(mr.Y0+mr.Y1)/2
					dx, dy := sx/k-cx, sy/k-cy
					if l := math.Hypot(dx, dy); l > 0 {
						dx, dy = dx/l, dy/l
					}
					// walk out from the rectangle centre until R cells off it
					t := 0.0
					for rectDist(Pt{int(cx + dx*t), int(cy + dy*t)}, mr) < R && t < 4096 {
						t++
					}
					mc, hasM = Pt{int(cx + dx*t), int(cy + dy*t)}, true
				}
			}
			MH := fs.MountainH
			if MH <= 0 {
				MH = 30
			}
			if nm.Water == nil {
				nm.Water = make([]byte, nm.W*nm.H)
			}
			for y := 0; y < nm.H; y++ {
				for x := 0; x < nm.W; x++ {
					c := y*nm.W + x
					if nm.Hidden[c] {
						continue
					}
					d := dist[c]
					if d < 0 {
						d = 1 << 20
					}
					wp := Pt{x, y}.Add(org)
					nz := valueNoise(wp, 17, 3)*0.6 + valueNoise(wp, 6, 5)*0.4
					mt := 0.0 // mountain share
					if hasM {
						// noise-bent radius, faded out near the rim (a water
						// channel stays along the neighbour maps)
						r := math.Hypot(float64(wp.X-mc.X), float64(wp.Y-mc.Y)) / (0.75 + 0.5*nz)
						mt = smoothstep(1-r/R) * smoothstep(float64(d)/float64(3*shore))
					}
					if fs.Style == "water_plateau" && fs.Band > 0 {
						mt = math.Max(mt, smoothstep(float64(d-fs.Band)/24))
					}
					bed := lvl - 2.5
					var h float64
					water := false
					switch {
					case d <= shore:
						t := float64(d) / float64(shore)
						h = float64(rimH[c])*(1-t) + (lvl-1)*t
						water = h < lvl-0.2
					default:
						h, water = bed, true
					}
					if mt > 0.02 {
						// the mountain rises out of the water (or off the shore);
						// its top is a plateau with some relief
						top := lvl + MH*(0.85+0.15*nz)
						mh := lvl + (top-lvl)*mt
						if fs.Style == "water_plateau" && mt > 0.92 {
							mh = top - 1.5*nz
						}
						if mh > h {
							h = mh
							water = h < lvl-0.2
						}
						fr.Mountain++
					}
					nm.Height[c] = float32(h)
					if water {
						nm.Water[c] = 1
						fr.Water++
					} else {
						nm.Water[c] = 0
					}
					if nm.Walk[c] != 0 {
						nm.Walk[c] = 0
						nm.Walkable--
					}
					fr.Peak = math.Max(fr.Peak, round2(h))
				}
			}
			lv := round2(lvl)
			vf.WaterLevel = &lv
			vf.Water = fr.Water
			vf.Walkable = 0
			fr.Level = lv
		case "meadow":
			// walkable ground with hills faded in away from the rim
			for y := 0; y < nm.H; y++ {
				for x := 0; x < nm.W; x++ {
					c := y*nm.W + x
					if nm.Hidden[c] {
						continue
					}
					d := dist[c]
					wp := Pt{x, y}.Add(org)
					f := smoothstep(float64(d) / 20)
					nm.Height[c] += float32(f * (valueNoise(wp, 29, 11)*6 - 2))
					if nm.Walk[c] == 0 {
						nm.Walk[c] = 1
						nm.Walkable++
					}
					if nm.Water != nil {
						nm.Water[c] = 0
					}
				}
			}
			vf.WaterLevel = nil
			if fs.Name != "" {
				renameMap(w, name, fs.Name)
				nm.Class = "new"
				fr.Name = fs.Name
				name = fs.Name
			}
			// trees in clusters away from the roads (placed after them)
			fr.Roads, fr.Carves = meadowRoads(w, z, name, e.ID, fs)
			fr.Trees = plantTrees(nm, rng, fs.Trees, treeDefs(fs.TreeModels), 6)
		}
		fr.Walkable = nm.Walkable
		res[i].Feature = fr
		res[i].Status = "ok"
		res[i].Detail = fmt.Sprintf("%s (%s, neighbours %s): %s, %d water, %d mountain, %d walkable cells", fr.Name, fr.Patch, strings.Join(fr.Neighbours, " "), fs.Style, fr.Water, fr.Mountain, fr.Walkable)
		for _, r := range fr.Roads {
			if !r.Found {
				res[i].Status = "unresolved"
			}
		}
	}
}

func renameMap(w *World, from, to string) {
	m := w.Maps[from]
	m.Name = to
	if m.Fill != nil {
		m.Fill.Name = to
	}
	w.Maps[to], w.Pos[to], w.Component[to], w.Z[to] = m, w.Pos[from], w.Component[from], w.Z[from]
	delete(w.Maps, from)
	delete(w.Pos, from)
	delete(w.Component, from)
	delete(w.Z, from)
	for ci, comp := range w.Components {
		for k, n := range comp {
			if n == from {
				w.Components[ci][k] = to
			}
		}
	}
}

// meadowRoads joins every entrance of a meadow fill to the first one (and
// the first to the second) with a road; returns the A* walks.
func meadowRoads(w *World, z map[string]float64, name, entry string, fs *FillSpec) ([]PathCheck, []CarveResult) {
	nm := w.Maps[name]
	org := w.Pos[name]
	centre := org.Add(Pt{nm.W / 2, nm.H / 2})
	wd := fs.RoadWidth
	if wd <= 0 {
		wd = 7
	}
	type end struct {
		m string
		p Pt
	}
	var ends []end
	for _, re := range fs.Roads {
		m, ok := w.Maps[re.Map]
		if !ok {
			continue
		}
		p0 := w.Pos[re.Map]
		if re.At != nil {
			ends = append(ends, end{re.Map, *re.At})
			continue
		}
		// the map's walkable cell nearest the patch centre that the patch
		// borders (within 12 cells of a patch cell)
		best, bd := Pt{-1, -1}, math.Inf(1)
		for y := 0; y < m.H; y++ {
			for x := 0; x < m.W; x++ {
				if !m.walk(x, y) || m.Hidden[y*m.W+x] {
					continue
				}
				q := Pt{x, y}.Add(p0)
				l := q.Sub(org)
				if l.X < -12 || l.Y < -12 || l.X >= nm.W+12 || l.Y >= nm.H+12 {
					continue
				}
				if d := octile(q, centre); d < bd {
					best, bd = Pt{x, y}, d
				}
			}
		}
		if best.X >= 0 {
			ends = append(ends, end{re.Map, best})
		}
	}
	var checks []PathCheck
	var carves []CarveResult
	if len(ends) < 2 {
		return nil, nil
	}
	pairs := [][2]int{}
	for k := 1; k < len(ends); k++ {
		pairs = append(pairs, [2]int{0, k})
	}
	for _, pr := range pairs {
		a, b := ends[pr[0]], ends[pr[1]]
		j := valleyJoin{entry: entry, kind: "road", maps: []string{a.m, name, b.m}, from: a.p, to: b.p, width: wd, conn: name, road: true, wind: 2}
		carves = append(carves, carveJoin(w, z, j))
		checks = append(checks, checkJoin(w, z, j))
	}
	return checks, carves
}

func treeDefs(names []string) []ModelDef {
	if len(names) == 0 {
		names = []string{"나무잡초꽃\\나무01.rsm"}
	}
	var out []ModelDef
	for _, n := range names {
		out = append(out, ModelDef{Name: n, W: 3, D: 3, H: 11, Kind: "tree"})
	}
	return out
}

// plantTrees sets n trees in clusters on walkable ground at least clear
// cells off any road; each trunk blocks one cell.
func plantTrees(m *MapInfo, rng *rand.Rand, n int, defs []ModelDef, clear int) int {
	if n <= 0 || len(defs) == 0 {
		return 0
	}
	ok := func(x, y int) bool {
		if x < 2 || y < 2 || x >= m.W-2 || y >= m.H-2 {
			return false
		}
		for dy := -clear; dy <= clear; dy++ {
			for dx := -clear; dx <= clear; dx++ {
				xx, yy := x+dx, y+dy
				if xx >= 0 && yy >= 0 && xx < m.W && yy < m.H && m.Road[yy*m.W+xx] {
					return false
				}
			}
		}
		c := y*m.W + x
		return m.Walk[c] != 0 && !m.Hidden[c]
	}
	if m.NoCarve == nil {
		m.NoCarve = map[int]bool{}
	}
	planted := 0
	clusters := max(1, n/7)
	for k := 0; k < clusters*40 && planted < n; k++ {
		cx, cy := rng.Intn(m.W), rng.Intn(m.H)
		if !ok(cx, cy) {
			continue
		}
		size := 4 + rng.Intn(6)
		for t := 0; t < size*4 && planted < n && size > 0; t++ {
			x := cx + int(rng.NormFloat64()*5)
			y := cy + int(rng.NormFloat64()*5)
			if !ok(x, y) {
				continue
			}
			c := y*m.W + x
			if m.NoCarve[c] {
				continue
			}
			d := defs[rng.Intn(len(defs))]
			m.Decor = append(m.Decor, Decor{Model: d.Name, Kind: "tree", X: float64(x) + 0.5, Y: float64(y) + 0.5, Z: float64(m.Height[c]), Rot: float64(rng.Intn(360)), W: d.W, D: d.D, H: d.H})
			m.Walk[c] = 0
			m.Walkable--
			m.NoCarve[c] = true
			planted++
			size--
		}
	}
	return planted
}

// ---- walls ---------------------------------------------------------------

// GuardWall is one walled entrance.
type GuardWall struct {
	NPC     string `json:"npc"`
	Map     string `json:"map"`
	At      Pt     `json:"guard"`
	Side    string `json:"edge"`
	Line    [2]Pt  `json:"wall_line"` // local cells, inclusive
	Cells   int    `json:"cells_blocked"`
	Models  int    `json:"wall_models"`
	Blocked bool   `json:"blocked"` // A* from the guard to the edge past the wall fails
	Open    string `json:"left_open,omitempty"`
	Warp    string `json:"guard_warp"`
}

const morrocWall = "모로코\\성_벽.rsm"

var walledMaps = map[string]bool{}

// walledJoin: a join leaving a walled guard map through a wall.
func walledJoin(j valleyJoin) bool {
	for _, n := range j.maps {
		if walledMaps[n] {
			return true
		}
	}
	return false
}

func applyWalls(p *PlanFile, res []PlanResult, w *World) {
	for i, e := range p.Entries {
		if e.Type != "walls" {
			continue
		}
		var out []GuardWall
		for _, g := range e.Guards {
			m := w.Maps[g.Map]
			gw := GuardWall{NPC: g.NPC, Map: g.Map, At: Pt{g.X, g.Y}, Warp: "moc_fild20 208,207 (Continental Guard#man script, unchanged)"}
			if m == nil {
				gw.Open = "map not placed"
				out = append(out, gw)
				continue
			}
			if g.Open != "" {
				gw.Open = g.Open
				out = append(out, gw)
				continue
			}
			// nearest edge
			ds := []struct {
				s string
				d int
			}{{"W", g.X}, {"E", m.W - 1 - g.X}, {"S", g.Y}, {"N", m.H - 1 - g.Y}}
			sort.SliceStable(ds, func(a, b int) bool { return ds[a].d < ds[b].d })
			gw.Side = ds[0].s
			dist := ds[0].d
			if m.NoCarve == nil {
				m.NoCarve = map[int]bool{}
			}
			cell := func(along, depth int) (int, int) {
				switch gw.Side {
				case "W":
					return depth, along
				case "E":
					return m.W - 1 - depth, along
				case "S":
					return along, depth
				}
				return along, m.H - 1 - depth
			}
			guardAlong := g.Y
			alongMax := m.H
			if gw.Side == "S" || gw.Side == "N" {
				guardAlong, alongMax = g.X, m.W
			}
			lo, hi := max(0, guardAlong-40), min(alongMax-1, guardAlong+40)
			// the wall goes across the narrowest walkable cross-section of
			// the corridor between the edge and a few cells past the guard
			k, best := -1, 1<<30
			for d := 1; d <= dist+4 && d < 120; d++ {
				n := 0
				for a := lo; a <= hi; a++ {
					x, y := cell(a, d)
					if m.walk(x, y) {
						n++
					}
				}
				if n > 0 && n < best {
					k, best = d, n
				}
			}
			if k < 0 {
				gw.Open = "no walkable corridor to the edge"
				out = append(out, gw)
				continue
			}
			wlo, whi := hi, lo
			for a := lo; a <= hi; a++ {
				for dd := k; dd <= k+1; dd++ {
					x, y := cell(a, dd)
					if x < 0 || y < 0 || x >= m.W || y >= m.H || !m.walk(x, y) {
						continue
					}
					wlo, whi = min(wlo, a), max(whi, a)
				}
			}
			open2 := func(a int) bool {
				for dd := k; dd <= k+1; dd++ {
					x, y := cell(a, dd)
					if x >= 0 && y >= 0 && x < m.W && y < m.H && m.walk(x, y) {
						return true
					}
				}
				return false
			}
			for wlo > 0 && open2(wlo-1) {
				wlo--
			}
			for whi < alongMax-1 && open2(whi+1) {
				whi++
			}
			wlo, whi = max(0, wlo-1), min(alongMax-1, whi+1)
			for a := wlo; a <= whi; a++ {
				for dd := k; dd <= k+1; dd++ {
					x, y := cell(a, dd)
					if x < 0 || y < 0 || x >= m.W || y >= m.H {
						continue
					}
					c := y*m.W + x
					if m.Walk[c] != 0 {
						m.Walk[c] = 0
						m.Walkable--
					}
					m.NoCarve[c] = true
					gw.Cells++
				}
			}
			lo, hi = wlo, whi
			x0, y0 := cell(lo, k)
			x1, y1 := cell(hi, k+1)
			gw.Line = [2]Pt{{x0, y0}, {x1, y1}}
			// models every 6 cells along the line
			rot := 0.0
			if gw.Side == "W" || gw.Side == "E" {
				rot = 90
			}
			for a := lo; a <= hi; a += 6 {
				x, y := cell(min(a+3, hi), k)
				c := y*m.W + x
				d := Decor{Model: morrocWall, Kind: "wall", X: float64(x) + 0.5, Y: float64(y) + 0.5, Z: float64(m.Height[c]), Rot: rot, W: 6, D: 2, H: 7}
				if rot == 90 {
					d.W, d.D = 2, 6
				}
				m.Decor = append(m.Decor, d)
				gw.Models++
			}
			// check: no walk from the guard's side to the edge strip
			gw.Blocked = !reachEdge(m, Pt{g.X, g.Y}, gw.Side, k, lo, hi)
			walledMaps[g.Map] = true
			out = append(out, gw)
		}
		res[i].Feature = out
		res[i].Status = "ok"
		var parts []string
		for _, gw := range out {
			if gw.Open != "" {
				parts = append(parts, fmt.Sprintf("%s %s: open (%s)", gw.Map, gw.NPC, gw.Open))
				continue
			}
			parts = append(parts, fmt.Sprintf("%s %s: %s wall %d cells, %d models, blocked %v", gw.Map, gw.NPC, gw.Side, gw.Cells, gw.Models, gw.Blocked))
			if !gw.Blocked {
				res[i].Status = "unresolved"
			}
		}
		res[i].Detail = strings.Join(parts, "; ")
	}
}

// reachEdge BFS-walks m from the guard (snapped to walkable on the inner
// side) and reports whether any cell between the wall and the edge in the
// wall's span is reached.
func reachEdge(m *MapInfo, g Pt, side string, k, lo, hi int) bool {
	depth := func(x, y int) (int, int) {
		switch side {
		case "W":
			return x, y
		case "E":
			return m.W - 1 - x, y
		case "S":
			return y, x
		}
		return m.H - 1 - y, x
	}
	start := -1
	for r := 0; r < 8 && start < 0; r++ {
		for dy := -r; dy <= r && start < 0; dy++ {
			for dx := -r; dx <= r; dx++ {
				x, y := g.X+dx, g.Y+dy
				if d, _ := depth(x, y); d > k+1 && m.walk(x, y) {
					start = y*m.W + x
					break
				}
			}
		}
	}
	if start < 0 {
		return false
	}
	seen := map[int]bool{start: true}
	q := []int{start}
	for len(q) > 0 {
		i := q[0]
		q = q[1:]
		x, y := i%m.W, i/m.W
		if d, a := depth(x, y); d < k && a >= lo && a <= hi {
			return true
		}
		for _, dd := range nbr8[:4] {
			ox, oy := x+dd.X, y+dd.Y
			o := oy*m.W + ox
			// the outermost rows are the GAT border (under the neighbour's
			// seam), not a way around the wall
			if d, a := depth(ox, oy); d < 2 && (a < lo || a > hi) {
				continue
			}
			if m.walk(ox, oy) && !seen[o] {
				seen[o] = true
				q = append(q, o)
			}
		}
	}
	return false
}

// ---- decorate (village) --------------------------------------------------

// DecorResult is what a decorate entry placed.
type DecorResult struct {
	Map      string         `json:"map"`
	Style    string         `json:"style"`
	Models   map[string]int `json:"models"`
	Placed   []Decor        `json:"placed"`
	Road     int            `json:"path_cells"`
	Floor    [3]int         `json:"floor_width_min_median_max"`
	Rows     int            `json:"rows"`
	Rejected int            `json:"rejected_spots"`
}

func applyDecor(p *PlanFile, res []PlanResult, w *World) {
	for i, e := range p.Entries {
		if e.Type != "decorate" || e.Decor == nil {
			continue
		}
		ds := e.Decor
		m := w.Maps[ds.Map]
		if m == nil {
			res[i].Status, res[i].Detail = "unresolved", ds.Map+" is not placed"
			continue
		}
		rng := rand.New(rand.NewSource(hashSeed(ds.Map + ds.Style)))
		dr := DecorResult{Map: ds.Map, Style: ds.Style, Models: map[string]int{}}
		y0, y1 := ds.Rows[0], ds.Rows[1]
		if y1 <= y0 {
			y0, y1 = 0, m.H-1
		}
		pw := ds.Path
		if pw <= 0 {
			pw = 6
		}
		// the village path: per row, the middle of the walkable run nearest
		// the previous row's middle
		if m.Road == nil {
			m.Road = map[int]bool{}
		}
		mid := -1
		mids := map[int]int{}
		var widths []int
		for y := y0; y <= y1; y++ {
			bx, bd := -1, 1<<30
			for x := 0; x < m.W; x++ {
				if !m.walk(x, y) {
					continue
				}
				x2 := x
				for x2+1 < m.W && m.walk(x2+1, y) {
					x2++
				}
				c := (x + x2) / 2
				d := 0
				if mid >= 0 {
					d = abs(c - mid)
				} else {
					d = -(x2 - x)
				}
				if d < bd {
					bx, bd = c, d
				}
				x = x2
			}
			if bx < 0 {
				continue
			}
			mid = bx
			mids[y] = bx
			x0, x1 := bx, bx
			for x0 > 0 && m.walk(x0-1, y) {
				x0--
			}
			for x1 < m.W-1 && m.walk(x1+1, y) {
				x1++
			}
			widths = append(widths, x1-x0+1)
			for x := bx - pw/2; x <= bx+pw/2; x++ {
				if m.walk(x, y) {
					m.Road[y*m.W+x] = true
					dr.Road++
				}
			}
		}
		if len(widths) > 0 {
			sort.Ints(widths)
			dr.Floor = [3]int{widths[0], widths[len(widths)/2], widths[len(widths)-1]}
		}
		dr.Rows = len(widths)
		// houses and props on both sides of the path, facing it
		var wsum int
		for _, md := range ds.Models {
			wsum += max(1, md.Weight)
		}
		pick := func() ModelDef {
			r := rng.Intn(max(1, wsum))
			for _, md := range ds.Models {
				r -= max(1, md.Weight)
				if r < 0 {
					return md
				}
			}
			return ds.Models[0]
		}
		if m.NoCarve == nil {
			m.NoCarve = map[int]bool{}
		}
		free := func(cx, cy int, hw, hd int) bool {
			for y := cy - hd; y <= cy+hd; y++ {
				for x := cx - hw; x <= cx+hw; x++ {
					if x < 0 || y < 0 || x >= m.W || y >= m.H {
						return false
					}
					c := y*m.W + x
					if !m.walk(x, y) || m.Road[c] || m.Hidden[c] || m.NoCarve[c] {
						return false
					}
				}
			}
			return true
		}
		count := ds.Count
		if count <= 0 {
			count = 24
		}
		rows := make([]int, 0, len(mids))
		for y := range mids {
			rows = append(rows, y)
		}
		sort.Ints(rows)
		houses := 0
		for _, md := range ds.Models {
			if md.Kind == "house" {
				houses++
			}
		}
		for t := 0; t < count*60 && len(dr.Placed) < count && len(rows) > 0; t++ {
			y := rows[rng.Intn(len(rows))]
			md := pick()
			// houses first: the first half of the models are houses
			if houses > 0 && len(dr.Placed) < count/2 && md.Kind != "house" {
				continue
			}
			side := 1
			if rng.Intn(2) == 0 {
				side = -1
			}
			hw, hd := int(math.Ceil(md.W/2)), int(math.Ceil(md.D/2))
			// the path is slanted: step the model out until it clears it
			cx, found := 0, false
			for gap := pw/2 + 1 + hw + rng.Intn(2); gap <= pw/2+hw+hd+8; gap++ {
				cx = mids[y] + side*gap
				if free(cx, y, hw, hd) {
					found = true
					break
				}
			}
			if !found {
				dr.Rejected++
				continue
			}
			rot := 90.0
			if side < 0 {
				rot = 270
			}
			var hs float64
			for yy := y - hd; yy <= y+hd; yy++ {
				for xx := cx - hw; xx <= cx+hw; xx++ {
					c := yy*m.W + xx
					hs += float64(m.Height[c])
					if md.Kind == "house" || md.Kind == "fence" || md.Kind == "tree" {
						m.Walk[c] = 0
						m.Walkable--
					}
					m.NoCarve[c] = true
				}
			}
			hs /= float64((2*hw + 1) * (2*hd + 1))
			d := Decor{Model: md.Name, Kind: md.Kind, X: float64(cx) + 0.5, Y: float64(y) + 0.5, Z: round2(hs), Rot: rot, W: md.W, D: md.D, H: md.H}
			m.Decor = append(m.Decor, d)
			dr.Placed = append(dr.Placed, d)
			dr.Models[md.Name]++
		}
		res[i].Feature = dr
		res[i].Status = "ok"
		res[i].Detail = fmt.Sprintf("%s: %d models (%v), %d path cells", ds.Map, len(dr.Placed), dr.Models, dr.Road)
	}
}

// ---- bridge --------------------------------------------------------------

// BridgeResult is one bridge deck.
type BridgeResult struct {
	Map    string        `json:"map"`
	From   Pt            `json:"from"`
	To     Pt            `json:"to"`
	Width  int           `json:"width"`
	Deck   int           `json:"deck_cells"`
	Opened int           `json:"cells_opened"`
	Models []BridgeModel `json:"bridge_models"`
	Grade  float64       `json:"max_grade"`
}

func applyBridges(p *PlanFile, res []PlanResult, w *World) {
	for i, e := range p.Entries {
		if e.Type != "bridge" || e.Bridge == nil {
			continue
		}
		b := e.Bridge
		m := w.Maps[b.Map]
		if m == nil {
			res[i].Status, res[i].Detail = "unresolved", b.Map+" is not placed"
			continue
		}
		wd := b.Width
		if wd <= 0 {
			wd = 7
		}
		br := BridgeResult{Map: b.Map, From: b.From, To: b.To, Width: wd}
		h0, h1 := float64(m.height(b.From.X, b.From.Y)), float64(m.height(b.To.X, b.To.Y))
		dx, dy := float64(b.To.X-b.From.X), float64(b.To.Y-b.From.Y)
		L := math.Hypot(dx, dy)
		ux, uy := dx/L, dy/L
		hw := float64(wd) / 2
		if m.Road == nil {
			m.Road = map[int]bool{}
		}
		if m.Carved == nil {
			m.Carved = map[int]float32{}
		}
		if m.Hidden == nil {
			m.Hidden = map[int]bool{}
		}
		if m.NoCarve == nil {
			m.NoCarve = map[int]bool{}
		}
		lowest := math.Inf(1)
		for y := 0; y < m.H; y++ {
			for x := 0; x < m.W; x++ {
				px, py := float64(x-b.From.X), float64(y-b.From.Y)
				t := px*ux + py*uy
				s := -px*uy + py*ux
				if t < -1 || t > L+1 || math.Abs(s) > hw {
					continue
				}
				c := y*m.W + x
				f := math.Max(0, math.Min(1, t/L))
				h := h0 + (h1-h0)*f
				if _, ok := m.Carved[c]; !ok {
					m.Carved[c] = m.Height[c]
				}
				lowest = math.Min(lowest, float64(m.Carved[c]))
				m.Height[c] = float32(h)
				if m.Walk[c] == 0 {
					m.Walk[c] = 1
					m.Walkable++
					br.Opened++
				}
				delete(m.NoCarve, c)
				m.Hidden[c] = false
				br.Deck++
			}
		}
		br.Grade = round2(math.Abs(h1-h0) / L)
		rot := math.Atan2(dx, dy) * 180 / math.Pi
		for t := 0.0; t <= L+0.01; t += 5.5 {
			name := bridgeMid
			if t == 0 || t+5.5 > L {
				name = bridgeEnd
			}
			x, y := float64(b.From.X)+0.5+ux*t, float64(b.From.Y)+0.5+uy*t
			h := h0 + (h1-h0)*t/L
			br.Models = append(br.Models, BridgeModel{name, round2(x), round2(y), round2(h), round2(rot), 0.1})
		}
		// viewer: deck slabs every 2 cells, rails and piers down to the old ground
		bed := lowest
		for t := 0.0; t <= L; t += 2 {
			x, y := float64(b.From.X)+0.5+ux*t, float64(b.From.Y)+0.5+uy*t
			h := h0 + (h1-h0)*t/L
			m.Decor = append(m.Decor, Decor{Model: "", Kind: "bridge", X: x, Y: y, Z: h - 0.5, Rot: rot, W: float64(wd) + 1, D: 2.2, H: 0.5})
			for _, s := range []float64{-hw - 0.3, hw + 0.3} {
				m.Decor = append(m.Decor, Decor{Kind: "bridge", X: x - uy*s, Y: y + ux*s, Z: h, Rot: rot, W: 0.4, D: 2.2, H: 1.2})
				if int(t)%6 == 0 && h-0.5 > bed {
					m.Decor = append(m.Decor, Decor{Kind: "bridge", X: x - uy*s, Y: y + ux*s, Z: bed, Rot: rot, W: 0.8, D: 0.8, H: h - 0.5 - bed})
				}
			}
		}
		res[i].Feature = br
		res[i].Status = "ok"
		res[i].Detail = fmt.Sprintf("%s: deck %d cells (%d opened) from %d,%d to %d,%d, width %d, grade %.2f, %d bridge models", b.Map, br.Deck, br.Opened, b.From.X, b.From.Y, b.To.X, b.To.Y, wd, br.Grade, len(br.Models))
	}
}

// ---- design --------------------------------------------------------------

// DesignResult describes a shaped connector field.
type DesignResult struct {
	Map   string  `json:"map"`
	Hills float64 `json:"hill_relief"`
	Pond  int     `json:"pond_cells"`
	Trees int     `json:"trees"`
	Ruins int     `json:"ruin_models"`
}

// applyDesigns shapes connector fields before the carves: relief faded in
// away from the joined edges, a pond away from the straight line between
// the portals, tree clusters and ruins. The road is the plan's wind path.
func applyDesigns(p *PlanFile, res []PlanResult, w *World, sides map[string]connSide) {
	for i, e := range p.Entries {
		if e.Type != "design" || e.Design == nil {
			continue
		}
		ds := e.Design
		m := w.Maps[ds.Map]
		if m == nil {
			res[i].Status, res[i].Detail = "unresolved", ds.Map+" is not placed"
			continue
		}
		cs := sides[ds.Map]
		dr := DesignResult{Map: ds.Map, Hills: ds.Hills}
		edge := ds.Edge
		if edge <= 0 {
			edge = 14
		}
		ns := cs.Side == North || cs.Side == South
		fade := func(x, y int) float64 {
			d := y
			if !ns {
				d = x
			}
			L := m.H
			if !ns {
				L = m.W
			}
			e := math.Min(float64(d), float64(L-1-d))
			return smoothstep((e - float64(edge)) / 30)
		}
		org := w.Pos[ds.Map]
		for y := 0; y < m.H; y++ {
			for x := 0; x < m.W; x++ {
				c := y*m.W + x
				wp := Pt{x, y}.Add(org)
				hn := valueNoise(wp, 37, 21)*0.7 + valueNoise(wp, 13, 22)*0.3
				m.Height[c] += float32(fade(x, y) * ds.Hills * (hn - 0.35))
			}
		}
		if m.NoCarve == nil {
			m.NoCarve = map[int]bool{}
		}
		if m.Water == nil {
			m.Water = make([]byte, m.W*m.H)
		}
		if ds.Pond {
			// pond centre: off the middle line toward one side, mid-way along
			rx, ry := float64(m.W)/7, float64(m.H)/8
			cx, cy := float64(m.W)*0.28, float64(m.H)*0.55
			if !ns {
				rx, ry = float64(m.W)/8, float64(m.H)/7
				cx, cy = float64(m.W)*0.55, float64(m.H)*0.28
			}
			lvl := math.Inf(1)
			for y := 0; y < m.H; y++ {
				for x := 0; x < m.W; x++ {
					dx, dy := (float64(x)-cx)/rx, (float64(y)-cy)/ry
					if r := dx*dx + dy*dy; r < 1.6 {
						lvl = math.Min(lvl, float64(m.Height[y*m.W+x]))
					}
				}
			}
			lvl -= 0.8
			for y := 0; y < m.H; y++ {
				for x := 0; x < m.W; x++ {
					dx, dy := (float64(x)-cx)/rx, (float64(y)-cy)/ry
					r := dx*dx + dy*dy + 0.25*(valueNoise(Pt{x, y}, 9, 31)-0.5)
					c := y*m.W + x
					switch {
					case r < 1:
						m.Height[c] = float32(lvl - 2.5*(1-r))
						m.Water[c] = 1
						if m.Walk[c] != 0 {
							m.Walk[c] = 0
							m.Walkable--
						}
						m.NoCarve[c] = true
						dr.Pond++
					case r < 1.6:
						t := (r - 1) / 0.6
						m.Height[c] = float32(lvl+0.3) + float32(t)*(m.Height[c]-float32(lvl+0.3))
					}
				}
			}
			m.Lake = nil
			lv := lvl
			m.PondLevel = &lv
		}
		res[i].Feature = &dr
		res[i].Status = "ok"
	}
}

// finishDesigns plants the trees and ruins once the road is carved.
func finishDesigns(p *PlanFile, res []PlanResult, w *World) {
	for i, e := range p.Entries {
		if e.Type != "design" || e.Design == nil {
			continue
		}
		dr, ok := res[i].Feature.(*DesignResult)
		m := w.Maps[e.Design.Map]
		if !ok || m == nil {
			continue
		}
		rng := rand.New(rand.NewSource(hashSeed(m.Name + "trees")))
		defs := e.Design.TreeModels
		if len(defs) == 0 {
			defs = treeDefs(nil)
		}
		dr.Trees = plantTrees(m, rng, e.Design.Trees, defs, 5)
		// ruins: a ring of pillars on a rise, off the road
		for _, md := range e.Design.Ruins {
			for t := 0; t < 400; t++ {
				x, y := 20+rng.Intn(max(1, m.W-40)), 20+rng.Intn(max(1, m.H-40))
				okp := true
				for dy := -6; dy <= 6 && okp; dy++ {
					for dx := -6; dx <= 6; dx++ {
						c := (y+dy)*m.W + x + dx
						if m.Road[c] || m.NoCarve[c] || m.Walk[c] == 0 {
							okp = false
							break
						}
					}
				}
				if !okp {
					continue
				}
				for k := 0; k < 5; k++ {
					a := float64(k) * 2 * math.Pi / 5
					px, py := x+int(math.Round(4*math.Cos(a))), y+int(math.Round(4*math.Sin(a)))
					c := py*m.W + px
					m.Decor = append(m.Decor, Decor{Model: md.Name, Kind: "ruin", X: float64(px) + 0.5, Y: float64(py) + 0.5, Z: float64(m.Height[c]), Rot: float64(rng.Intn(360)), W: md.W, D: md.D, H: md.H * (0.5 + 0.5*rng.Float64())})
					m.Walk[c] = 0
					m.Walkable--
					m.NoCarve[c] = true
					dr.Ruins++
				}
				break
			}
		}
		res[i].Detail = fmt.Sprintf("%s: relief %.0f, pond %d cells, %d trees, %d ruin pillars", m.Name, dr.Hills, dr.Pond, dr.Trees, dr.Ruins)
	}
}

// writeDecor writes every map's added models (client RSW edit list).
func writeDecor(w *World, path string) error {
	out := map[string][]Decor{}
	for _, n := range sortedKeys(w.Maps) {
		if m := w.Maps[n]; len(m.Decor) > 0 {
			for _, d := range m.Decor {
				if d.Model != "" {
					out[n] = append(out[n], d)
				}
			}
		}
	}
	b, err := json.MarshalIndent(out, "", " ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

// regionFill makes a fill patch of the cells of rg no placed map covers
// (same group as rg.Map), interpolated from the covered cells around them
// like fillVoids; returns its name ("" when nothing is uncovered).
func regionFill(w *World, z map[string]float64, rg *FillRegion, id string) string {
	p0, ok := w.Pos[rg.Map]
	if !ok {
		return ""
	}
	ci := w.Component[rg.Map]
	comp := w.Components[ci]
	org := p0.Add(Pt{rg.Rect[0], rg.Rect[1]})
	pw, ph := rg.Rect[2]-rg.Rect[0]+1, rg.Rect[3]-rg.Rect[1]+1
	n := pw * ph
	inside := make([]bool, n)
	known := make([]bool, n)
	hv := make([]float64, n)
	wv := make([]float64, n)
	cov := make([]bool, n)
	owner := make([]string, n)
	cell := make([]Pt, n)
	cells := 0
	for y := 0; y < ph; y++ {
		for x := 0; x < pw; x++ {
			i := y*pw + x
			nm, c, ok := coverAt(w, comp, org.Add(Pt{x, y}))
			if ok {
				cov[i], owner[i], cell[i] = true, nm, c
				m := w.Maps[nm]
				hv[i] = z[nm] + float64(m.Height[c.Y*m.W+c.X])
			} else {
				inside[i] = true
				cells++
			}
		}
	}
	if cells == 0 {
		return ""
	}
	name := "fill_" + strings.ToLower(id)
	vf := VoidFill{Name: name, Group: ci, Origin: org, W: pw, H: ph, Cells: cells}
	nb := map[string]bool{}
	for y := 0; y < ph; y++ {
		for x := 0; x < pw; x++ {
			i := y*pw + x
			if !cov[i] {
				continue
			}
			touch := false
			for _, d := range nbr8 {
				xx, yy := x+d.X, y+d.Y
				if xx >= 0 && yy >= 0 && xx < pw && yy < ph && inside[yy*pw+xx] {
					touch = true
				}
			}
			if touch {
				known[i] = true
				m := w.Maps[owner[i]]
				if m.walk(cell[i].X, cell[i].Y) {
					wv[i] = 1
				}
				nb[owner[i]] = true
				vf.Edge = append(vf.Edge, voidEdge{org.Add(Pt{x, y}), owner[i], cell[i]})
			}
		}
	}
	if len(vf.Edge) == 0 {
		return ""
	}
	harmonic(pw, ph, inside, known, [][]float64{hv, wv}, 300)
	nm := &MapInfo{Name: name, Class: "fill", W: pw, H: ph, HasGAT: true, Walk: make([]byte, n), Height: make([]float32, n), Hidden: map[int]bool{}}
	vf.HeightLo, vf.HeightHi = math.Inf(1), math.Inf(-1)
	for i := range inside {
		nm.Height[i] = float32(hv[i])
		if !inside[i] {
			nm.Hidden[i] = true
			continue
		}
		vf.HeightLo, vf.HeightHi = math.Min(vf.HeightLo, hv[i]), math.Max(vf.HeightHi, hv[i])
	}
	for k := range nb {
		vf.Neighbours = append(vf.Neighbours, k)
	}
	sort.Strings(vf.Neighbours)
	fc := vf
	nm.Fill = &fc
	w.Pos[name], w.Maps[name], w.Component[name], w.Z[name] = org, nm, ci, 0
	w.Components[ci] = append(w.Components[ci], name)
	return name
}
