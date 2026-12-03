package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Metrics are the headline numbers compared before and after a plan.
type Metrics struct {
	Placed          int     `json:"placed_maps"`
	Groups          int     `json:"groups"`
	LargestGroup    int     `json:"largest_group"`
	Pairs           int     `json:"pairs"`
	LinkPairs       int     `json:"plan_link_pairs"`
	Loops           int     `json:"independent_loops"` // pairs - maps + groups
	LoopEdgesBad    int     `json:"loop_edges_error_gt3"`
	LateralBad      int     `json:"crossings_lateral_error_gt3"`
	CornerLoops     int     `json:"local_corner_loops"`
	LocalOverlaps   int     `json:"local_neighbour_overlaps"`
	NonNbrOverlaps  int     `json:"global_non_neighbour_overlaps"`
	NonNbrCells     int     `json:"global_non_neighbour_overlap_cells"`
	WorstCornerLoop float64 `json:"worst_corner_loop_cells"`
}

func (w *World) metrics() Metrics {
	m := Metrics{Placed: len(w.Pos), Groups: len(w.Components), Pairs: len(w.Pairs)}
	if len(w.Components) > 0 {
		m.LargestGroup = len(w.Components[0])
	}
	for _, p := range w.Pairs {
		if p.Link != "" {
			m.LinkPairs++
		}
		if !p.TreeEdge && p.LoopError > 3 {
			m.LoopEdgesBad++
		}
	}
	m.Loops = m.Pairs - m.Placed + m.Groups
	for _, c := range w.Crossings {
		if abs(c.LateralErr) > 3 {
			m.LateralBad++
		}
	}
	for _, l := range w.LocalFrames() {
		if l.Kind == "corner loop" {
			m.CornerLoops++
			m.WorstCornerLoop = math.Max(m.WorstCornerLoop, l.Error)
		} else {
			m.LocalOverlaps++
		}
	}
	for _, o := range w.Overlaps {
		if !o.Adjacent {
			m.NonNbrOverlaps++
			m.NonNbrCells += o.Cells
		}
	}
	return m
}

// PlanReport is plan-report.json.
type PlanReport struct {
	Plan    string          `json:"plan"`
	Entries []PlanResult    `json:"entries"`
	Before  Metrics         `json:"before"` // scan without the plan
	After   Metrics         `json:"after"`  // keep_portal + links applied
	Heights *HeightBaseline `json:"heights,omitempty"`
	Edges   *EdgeFlatten    `json:"edge_flatten,omitempty"`
	// WithoutNewMaps is the plan with the replaced links and no new maps
	WithoutNewMaps *Metrics        `json:"after_without_new_maps,omitempty"`
	ClosedLoops    []LinkClosure   `json:"closed_loops"`
	ProblemCorner  []LocalConflict `json:"problem_corners"`
	NewOverlaps    []Overlap       `json:"new_non_neighbour_overlaps"`
	EstCellsTotal  int             `json:"est_cells_total"`
	Alternatives   []Alternative   `json:"alternatives,omitempty"`
	// Voids between placed zones before and after the fill patches
	VoidsBefore *VoidStats `json:"voids_before,omitempty"`
	VoidsAfter  *VoidStats `json:"voids_after,omitempty"`
	// OverlapOwners is how each authored overlap was resolved (t505u)
	OverlapOwners []OverlapOwner     `json:"overlap_owners,omitempty"`
	Cliffs        *CliffReport       `json:"cliffs,omitempty"`
	Corridors     *CorridorReport    `json:"corridors,omitempty"`
	SeamCuts      *SeamCutReport     `json:"seam_cuts,omitempty"`
	WaterAlign    *WaterAlign        `json:"water_align,omitempty"`
	Entrance      *EntranceAlign     `json:"entrance_align,omitempty"`
	ZOffsets      *ZOffsetReport     `json:"z_offsets,omitempty"`
	Rules         *RuleReport        `json:"rules,omitempty"`
	ValleyCliffs  *ValleyCliffReport `json:"valley_cliffs,omitempty"`
	Tiling        string             `json:"tiling,omitempty"`
	Drawn         *DrawnReport       `json:"drawn_tiling,omitempty"`
	GapFills      *GapFillReport     `json:"gap_fills,omitempty"`
	Extensions    []ExtReport        `json:"extensions,omitempty"`
	ExtCarves     []ExtCarve         `json:"extension_entrances,omitempty"`
	ExtBanks      []ExtBanks         `json:"extension_banks,omitempty"`
	Floors        *FloorReport       `json:"floors,omitempty"`
	Vanilla       []VanillaCheck     `json:"vanilla,omitempty"`
	Cities        []CityCheck        `json:"cities_changed"`
	CityMaps      []string           `json:"cities"`
}

// Alternative is the layout with one link moved to its searched offset.
type Alternative struct {
	ID      string  `json:"id"`
	Offset  Pt      `json:"offset"`
	Metrics Metrics `json:"metrics"`
}

// LinkClosure is a plan link that closes a loop with existing portals.
type LinkClosure struct {
	ID       string  `json:"id"`
	A        string  `json:"a"`
	B        string  `json:"b"`
	Closure  float64 `json:"closure_cells"`  // link offset vs existing portal path
	Residual float64 `json:"residual_cells"` // after the re-solve
}

func runPlan(args []string) error {
	fs := flag.NewFlagSet("plan", flag.ExitOnError)
	var c common
	c.flags(fs)
	planPath := fs.String("plan", "tools/seamless/plan.yaml", "edit plan")
	export := fs.String("export", "", "write 3D viewer data (index.json + per-map heightfields) here")
	step := fs.Int("step", 2, "viewer heightfield sampling step in cells")
	width := fs.Int("width", 2600, "overview width in pixels")
	heights := fs.String("heights", "mean", "height baseline for height entries and the viewer: mean or median (each map's walkable heights centred on world zero), anchored (seam solve pulled toward the mean planes) or solved (per-map seam solve)")
	checkPaths := fs.Bool("check-paths", false, "fail when a carve_region join cannot be walked (A* over the joined maps' walkable cells)")
	tilingFlag := fs.String("tiling", "", "placement scheme: portal (default) or drawn_edge; overrides plan.yaml")
	sculptDump := fs.String("sculpt-dump", "", "write the finished world as a sculpt dump (.npz) for tools/seamless/blender/export_blend.py")
	fs.Parse(args)
	if *heights != "mean" && *heights != "median" && *heights != "solved" && *heights != "anchored" {
		return fmt.Errorf("-heights must be mean, median, anchored or solved")
	}
	p, err := LoadPlan(*planPath)
	if err != nil {
		return err
	}
	if *tilingFlag != "" {
		tl, err := resolveTiling(*tilingFlag)
		if err != nil {
			return err
		}
		p.Tiling = tl
	}
	c.vanilla = map[string]bool{}
	for _, n := range p.Vanilla {
		c.vanilla[n] = true
	}
	maps, warps, a, err := c.loadMaps()
	if err != nil {
		return err
	}
	defer a.Close()
	vorig := snapVanilla(maps)
	corig := snapCities(maps)
	if os.Getenv("SEAMLESS_DUMP0") != "" {
		os.Setenv("SEAMLESS_DUMP", os.Getenv("SEAMLESS_DUMP0"))
		dumpMaps(&World{Maps: maps, Pos: map[string]Pt{}}, map[string]float64{})
		os.Setenv("SEAMLESS_DUMP", "")
	}
	before := BuildWorld(maps, warps, c.thresh, c.anchor)
	// t415u: dropped maps leave the seamless plan (their warps stay portals)
	maps, warps, dropRes := applyDrops(p, maps, warps)
	fields := map[string]*FieldSpec{}
	// city walls come out of their fields before anything is placed
	wallRes := map[string]PlanResult{}
	for _, e := range p.Entries {
		if e.Type == "remove_walls" {
			wallRes[e.ID] = removeWalls(a, maps, e)
		}
	}
	keep := p.keepPairs()
	protect := map[string]bool{}
	for _, e := range p.Entries {
		if e.Type == "carve_region" {
			for _, n := range e.Maps {
				protect[n] = true
			}
		}
	}
	override, err := loadLayoutOverride(p, *planPath)
	if err != nil {
		return err
	}
	var snapMoves map[string]Pt
	// t505u: snaps are added to the tile moves of the same maps
	if p.LayoutSnaps != "" {
		snaps, err := loadLayoutMoves(filepath.Join(filepath.Dir(*planPath), p.LayoutSnaps))
		if err != nil {
			return err
		}
		if override == nil {
			override = map[string]Pt{}
		}
		snapMoves = snaps
		for n, d := range snaps {
			override[n] = override[n].Add(d)
		}
	}
	// t508u: whole-map vertical offsets from the height editor
	zoff, err := loadZOffsets(p, *planPath)
	if err != nil {
		return err
	}
	// t524u: whole-map planar tilts from the same files
	tilts, err := loadTilts(p, *planPath)
	if err != nil {
		return err
	}
	newNames := map[string]bool{}
	opts := func(links []Link) Options {
		return Options{Keep: keep, Links: links, Tiling: p.Tiling, Protect: protect}
	}
	// t493u: the layout override moves maps on the final solve only, so the
	// earlier solves (new-map placement, connector sizing) and with them the
	// solved layout the moves are measured from do not depend on it
	optsA := func(links []Link) Options {
		o := opts(links)
		o.Override, o.NewMaps, o.Snaps = override, newNames, snapMoves
		return o
	}
	base := BuildWorldOpts(maps, warps, c.thresh, c.anchor, opts(nil))
	var res []PlanResult
	var links []Link
	var newMaps []*MapInfo
	var newLinks []Link
	newSide := map[string]connSide{}
	replaced := map[string]bool{}
	var seqMaps []*MapInfo // new_maps connector fields so far
	var seqLinks []Link
	for _, e := range p.Entries {
		var r PlanResult
		if featureType(e.Type) {
			r = PlanResult{ID: e.ID, Type: e.Type, Request: e.Request, Maps: e.Maps, Status: "pending"}
			switch e.Type {
			case "drop":
				r.Status, r.Feature = "ok", dropRes[e.ID]
				r.Detail = fmt.Sprintf("%s out of the seamless plan; %d warps stay classic portals", strings.Join(e.Maps, ", "), len(dropRes[e.ID].Warps))
			case "paint_style":
				r.Status, r.Feature = "ok", PaintStyle{Targets: e.Maps, Sources: e.Sources}
				r.Detail = fmt.Sprintf("%s painted from %s", strings.Join(e.Maps, ", "), strings.Join(e.Sources, ", "))
			case "new_field":
				if f := e.Field; f != nil && maps[f.LinkTo] != nil {
					nm := newFieldMap(f)
					newMaps = append(newMaps, nm)
					newLinks = append(newLinks, Link{ID: e.ID, A: f.LinkTo, B: f.Name, Offset: f.Offset})
					fields[f.Name] = f
					r.Status = "ok"
					r.NewMaps = []NewMapResult{{Name: f.Name, W: f.W, H: f.H, Origin: f.Offset, Near: f.LinkTo, Style: f.Style, Valley: f.Style == "valley"}}
					r.Detail = fmt.Sprintf("%s %dx%d at %d,%d in %s's frame (%s)", f.Name, f.W, f.H, f.Offset.X, f.Offset.Y, f.LinkTo, f.Style)
					if pm := maps[f.Extend]; pm != nil {
						sd := Side(strings.ToUpper(f.Side))
						grow, rows := f.W, f.H
						if sd == North || sd == South {
							grow, rows = f.H, f.W
						}
						ext := stripExtension(pm, sd, grow, rows)
						r.NewMaps[0].Extension = &ext
						r.Detail = fmt.Sprintf("%s grows %s by %d cells (%dx%d -> %dx%d, existing coordinates shift %+d,%+d): the %dx%d strip at %d,%d in %s's frame (%s)",
							ext.Map, ext.Side, ext.Grow, ext.OldW, ext.OldH, ext.NewW, ext.NewH, ext.CoordShift.X, ext.CoordShift.Y, f.W, f.H, f.Offset.X, f.Offset.Y, f.LinkTo, f.Style)
					}
				} else {
					r.Status, r.Detail = "unresolved", "new_field needs field.link_to on a loaded map"
				}
			}
		} else if e.Type == "remove_walls" {
			r = wallRes[e.ID]
		} else if e.Type == "height_offset" || e.Type == "carve_region" {
			r = PlanResult{ID: e.ID, Type: e.Type, Request: e.Request, Maps: e.Maps, Status: "pending"} // resolved on the final layout and height baseline below
		} else if e.Type == "new_map" {
			var nm *MapInfo
			var nl []Link
			r, nm, nl = resolveNewMap(base, e)
			if nm != nil {
				newMaps = append(newMaps, nm)
				newLinks = append(newLinks, nl...)
				newSide[nm.Name] = connSide{Near: e.Maps[1], Far: e.Maps[2], Side: Side(strings.ToUpper(e.Side)), Entry: e.ID, Valley: e.Lake, Lake: e.Lake, Width: e.Width, Shore: e.Shore, From: e.From, To: e.To}
				if e.Replaces != "" {
					replaced[e.Replaces] = true
				}
			}
		} else if e.Type == "new_maps" {
			var nms []*MapInfo
			var nl []Link
			var sd map[string]connSide
			// later new_maps entries see the earlier ones' connector fields
			// and links, so nested cuts (a block inside a moved block) work
			b := base
			if len(seqLinks) > 0 {
				all := map[string]*MapInfo{}
				for k, v := range maps {
					all[k] = v
				}
				for _, nm := range seqMaps {
					all[nm.Name] = nm
				}
				b = BuildWorldOpts(all, warps, c.thresh, c.anchor, opts(seqLinks))
			}
			r, nms, nl, sd = resolveNewMaps(before, b, e)
			seqMaps = append(seqMaps, nms...)
			seqLinks = append(seqLinks, nl...)
			newMaps = append(newMaps, nms...)
			newLinks = append(newLinks, nl...)
			for k, v := range sd {
				newSide[k] = v
			}
		} else if linkTypes[e.Type] {
			wd := e.Width
			if wd == 0 {
				wd = p.Width
			}
			r = resolveLink(base, e, wd, p.Band)
			if r.Status == "ok" && r.NewLink {
				links = append(links, Link{ID: e.ID, A: e.Maps[0], B: e.Maps[1], Offset: *r.Offset})
			}
		} else {
			r = resolveOther(base, e, p.Width)
		}
		res = append(res, r)
	}
	for i := range res {
		for _, e := range p.Entries {
			if e.Type == "new_map" && e.Replaces == res[i].ID && replaced[res[i].ID] {
				res[i].Detail = "replaced by " + e.ID + " (not applied): " + res[i].Detail
			}
		}
	}
	var withoutNew *Metrics
	if len(newMaps) > 0 {
		m := BuildWorldOpts(maps, warps, c.thresh, c.anchor, opts(links)).metrics()
		withoutNew = &m
		all := map[string]*MapInfo{}
		for k, v := range maps {
			all[k] = v
		}
		for _, nm := range newMaps {
			all[nm.Name] = nm
		}
		maps = all
		var kept []Link
		for _, l := range links {
			if !replaced[l.ID] {
				kept = append(kept, l)
			}
		}
		links = append(kept, newLinks...)
		// t483u: connectors marked drawn take the size of the gap the
		// drawn-edge solve leaves between their neighbours
		if opts(nil).Tiling == "drawn_edge" {
			for _, n := range resizeDrawnConnectors(maps, newMaps, newSide, links, res, func(l []Link) *World {
				return BuildWorldOpts(maps, warps, c.thresh, c.anchor, opts(l))
			}) {
				fmt.Println("drawn connector: " + n)
			}
		}
	}
	for _, nm := range newMaps {
		newNames[nm.Name] = true
	}
	after := BuildWorldOpts(maps, warps, c.thresh, c.anchor, optsA(links))
	// t493u: with a layout override the rebuilds after terrain edits keep
	// this layout (the drawn-edge solve reads the edited terrain and would
	// otherwise drift from the positions the edits were made at)
	optsR := optsA
	frozen := map[string]Pt{}
	if len(override) > 0 {
		for n, q := range after.Pos {
			frozen[n] = q
		}
		optsR = func(links []Link) Options {
			o := optsA(links)
			o.Freeze = frozen
			return o
		}
	}
	dropped := map[string]bool{} // portal-only and removed maps (rules skip them)
	if p.NoExtensions || len(p.PortalOnly) > 0 || len(p.RemoveMaps) > 0 {
		drop := map[string]bool{}
		for _, n := range append(append([]string{}, p.PortalOnly...), p.RemoveMaps...) {
			drop[n] = true
			dropped[n] = true
		}
		for _, r := range res {
			for _, nm := range r.NewMaps {
				if nm.Extension != nil && p.NoExtensions {
					drop[nm.Name] = true
					dropped[nm.Name] = true
				}
			}
		}
		// generated maps that only exist between or beside a dropped map go too
		for changed := true; changed; {
			changed = false
			for _, nm := range newMaps {
				if drop[nm.Name] {
					continue
				}
				gone := false
				if e, ok := newSide[nm.Name]; ok && (drop[e.Near] || drop[e.Far]) {
					gone = true
				}
				for _, l := range links {
					if (l.A == nm.Name && drop[l.B]) || (l.B == nm.Name && drop[l.A]) {
						gone = true
					}
				}
				if gone {
					drop[nm.Name], dropped[nm.Name], changed = true, true, true
				}
			}
		}
		var keptNew []*MapInfo
		for _, nm := range newMaps {
			if !drop[nm.Name] {
				keptNew = append(keptNew, nm)
			}
		}
		newMaps = keptNew
		// a dropped connector that joined two kept maps (a strip between
		// pay_fild07 and pay_fild08) leaves them held where the layout put
		// them: a portal-less link, no strip, so the gap shows as a gap
		oldPos := after.Pos
		ends := map[string][]string{}
		for _, l := range links {
			if drop[l.A] && !drop[l.B] {
				ends[l.A] = append(ends[l.A], l.B)
			}
			if drop[l.B] && !drop[l.A] {
				ends[l.B] = append(ends[l.B], l.A)
			}
		}
		islandOf := map[string]int{}
		for i, is := range p.Islands {
			for _, n := range is {
				islandOf[n] = i + 1
			}
		}
		// island members after the first sit flush against it: the
		// drawn-edge offset of their pair, from the first map's position
		for i, is := range p.Islands {
			for _, n := range is[1:] {
				found := false
				for _, pr := range after.Pairs {
					var d Pt
					switch {
					case pr.A == is[0] && pr.B == n:
						d = pr.Offset
					case pr.B == is[0] && pr.A == n:
						d = Pt{-pr.Offset.X, -pr.Offset.Y}
					default:
						continue
					}
					if q, ok := frozen[is[0]]; ok && len(frozen) > 0 {
						frozen[n] = q.Add(d)
						found = true
						fmt.Printf("island %d: %s placed flush against %s at (%d,%d) (override move on it ignored)\n", i+1, n, is[0], d.X, d.Y)
					}
					break
				}
				if !found {
					fmt.Printf("island %d: no portal pair between %s and %s, left where the layout put it\n", i+1, is[0], n)
				}
			}
		}
		var keptLinks []Link
		for _, l := range links {
			if !drop[l.A] && !drop[l.B] {
				keptLinks = append(keptLinks, l)
			}
		}
		links = keptLinks
		for _, d := range sortedKeys(ends) {
			es := ends[d]
			if _, isNewMap := newSide[d]; !isNewMap && fields[d] == nil {
				continue // a dropped real map: its neighbours are not tied together
			}
			for i := 1; i < len(es); i++ {
				a, b := es[0], es[i]
				if islandOf[a] != 0 && islandOf[a] == islandOf[b] {
					continue
				}
				if _, ok := oldPos[a]; !ok {
					continue
				}
				if _, ok := oldPos[b]; !ok {
					continue
				}
				links = append(links, Link{ID: "held:" + d, A: a, B: b, Offset: oldPos[b].Sub(oldPos[a])})
			}
		}
		for n := range drop {
			delete(maps, n)
			delete(newSide, n)
			delete(fields, n)
			delete(newNames, n)
		}
		for i := range res {
			for _, nm := range res[i].NewMaps {
				if drop[nm.Name] {
					res[i].Status, res[i].Detail = "dropped", "removed after the solve: "+nm.Name
				}
			}
		}
		// edits that name a dropped map cannot run (their joins, crops and
		// levels need it): they are retired, not half applied
		skipped := 0
		for i := range p.Entries {
			e := &p.Entries[i]
			if e.Type == "drop" || e.Type == "paint_style" || e.Type == "superseded" {
				continue
			}
			// every map name the entry uses (maps, field, regrade, level, paths...),
			// not the prose in its request and notes
			cp := *e
			cp.Request, cp.Notes = "", ""
			raw, _ := yaml.Marshal(cp)
			words := map[string]bool{}
			for _, w := range regexp.MustCompile(`[A-Za-z0-9_@]+`).FindAllString(string(raw), -1) {
				words[w] = true
			}
			hit := ""
			for _, n := range sortedKeys(drop) {
				if words[n] {
					hit = n
					break
				}
			}
			if hit == "" {
				continue
			}
			if i < len(res) {
				res[i].Status, res[i].Detail = "dropped", "superseded: "+hit+" is portal-only or removed (t501u)"
			}
			e.Type = "superseded"
			skipped++
		}
		fmt.Printf("portal_only/remove_maps: %d plan entries superseded because they name a dropped map\n", skipped)
		after = BuildWorldOpts(maps, warps, c.thresh, c.anchor, optsR(links))
		// a map that was placed only through a strip (pay_arche) keeps its
		// tile where the layout put it: a portal-less link to the nearest
		// placed map holds it in the world without a strip
		var orphans []string
		for n := range oldPos {
			if _, ok := after.Pos[n]; !ok && !drop[n] && maps[n] != nil {
				orphans = append(orphans, n)
			}
		}
		sort.Strings(orphans)
		for _, n := range orphans {
			best, bd := "", math.MaxFloat64
			for _, o := range sortedKeys(after.Pos) {
				if d := dist(oldPos[n], oldPos[o]); d < bd {
					best, bd = o, d
				}
			}
			if best != "" {
				links = append(links, Link{ID: "orphan:" + n, A: best, B: n, Offset: oldPos[n].Sub(oldPos[best])})
			}
		}
		if len(orphans) > 0 {
			after = BuildWorldOpts(maps, warps, c.thresh, c.anchor, optsR(links))
			fmt.Printf("no_extensions: %d maps only held by a strip kept in place: %s\n", len(orphans), strings.Join(orphans, ", "))
		}
		// a focus view of only dropped maps has nothing to draw
		var keptFocus []PlanFocus
		for _, f := range p.Focus {
			for _, n := range f.Maps {
				if _, ok := after.Pos[n]; ok {
					keptFocus = append(keptFocus, f)
					break
				}
			}
		}
		p.Focus = keptFocus
		fmt.Printf("no_extensions: %d maps removed after the solve (extension strips, portal-only, removed): %s\n", len(drop), strings.Join(sortedKeys(drop), ", "))
	}
	// t525u: pairs that keep their classic warps. The final rebuilds hold every map where the solve put it
	// (frozen), so the layout moves measured from the solve stay valid; only the pair's crossing goes
	if pp := p.portalPairKeys(); len(pp) > 0 {
		if len(frozen) == 0 {
			for n, q := range after.Pos {
				frozen[n] = q
			}
			optsR = func(links []Link) Options {
				o := optsA(links)
				o.Freeze = frozen
				return o
			}
		}
		prev := optsR
		optsR = func(links []Link) Options {
			o := prev(links)
			o.Pairs = pp
			return o
		}
		after = BuildWorldOpts(maps, warps, c.thresh, c.anchor, optsR(links))
		n := 0
		for _, k := range after.Keep {
			if pp[pairKey(k.Src, k.Dst)] {
				n++
			}
		}
		fmt.Printf("portal_pairs: %d pairs, %d warps stay classic portals\n", len(pp), n)
	}
	// height baseline: per-map constant offsets (server and client apply the
	// same one); new maps carry world heights and get 0
	isNew := map[string]bool{}
	for _, nm := range newMaps {
		isNew[nm.Name] = true
	}
	zb := baselineZ(after, *heights, isNew)
	if *heights == "anchored" {
		zb = anchoredZ(after, baselineZ(after, "mean", isNew), 0.25)
		for n := range isNew {
			zb[n] = 0
		}
	}
	// t465u: whole-map offsets so maps sharing water meet at one level
	var walign *WaterAlign
	var waterOnly map[string]bool // t493u: only these align by water table
	if len(p.WaterAlignOnly) > 0 {
		waterOnly = map[string]bool{}
		for _, n := range p.WaterAlignOnly {
			waterOnly[n] = true
		}
	}
	after.WaterOnly = waterOnly
	if p.WaterAlign && os.Getenv("SEAMLESS_WATER_ALIGN") != "off" {
		wa := alignWater(after, zb, smoothPairs(p, res, before, after, newSide), isNew)
		walign = &wa
		fmt.Println("water align: " + wa.summary())
	}
	// t493u: every map outside the water list meets its neighbours at the
	// entrances (seam floors), not at a water table
	var ealign *EntranceAlign
	if p.EntranceAlign {
		ea := alignEntrances(after, zb, isNew)
		ealign = &ea
		fmt.Println("entrance align: " + ea.summary())
	}
	hw := *after
	hw.Z = zb
	for _, nm := range newMaps {
		// ramp between the two edges in baseline world heights
		e, ok := newSide[nm.Name]
		if !ok {
			continue
		}
		from := edgeHeight(maps[e.Near], e.Side, zb[e.Near])
		to := edgeHeight(maps[e.Far], opposite(e.Side), zb[e.Far])
		fillRamp(nm, e.Side, from, to)
		length := nm.H
		if e.Side == East || e.Side == West {
			length = nm.W
		}
		for i := range res {
			if res[i].NewMap != nil && res[i].NewMap.Name == nm.Name {
				res[i].NewMap.RampFrom, res[i].NewMap.RampTo = round2(from), round2(to)
			}
			for j := range res[i].NewMaps {
				if res[i].NewMaps[j].Name == nm.Name {
					res[i].NewMaps[j].RampFrom, res[i].NewMaps[j].RampTo = round2(from), round2(to)
					res[i].NewMaps[j].Grade = round2(math.Abs(to-from) / float64(max(1, length)))
				}
			}
		}
	}
	// valleys: connector fields marked valley become hills with one carved
	// channel, carve_region entries carve their portal seams; then the
	// layout is rebuilt (same offsets) and every join is walked with A*
	for _, nm := range newMaps {
		if f := fields[nm.Name]; f != nil {
			fieldHeights(&hw, zb, nm)
			if f.Style != "valley" {
				for i := range nm.Walk {
					nm.Walk[i] = 1
				}
				nm.Walkable = len(nm.Walk)
				nm.BBox = Rect{0, 0, nm.W - 1, nm.H - 1}
			}
		}
	}
	dumpMaps(&hw, zb)
	// t449u: fields re-graded between two neighbours, before any seam edit
	applyRegrades(p, res, &hw, zb)
	// t413u crops and t417u designed fields come before the carves
	applyCrops(p, res, &hw, true)
	applyDesigns(p, res, &hw, newSide)
	// t485u: open (non-valley) connector strips ramp line by line between
	// the ground they actually join, not between whole-edge means
	if n := reRampStrips(&hw, zb, newSide); n > 0 {
		fmt.Printf("strip ramps: %d open connector strips re-ramped line by line\n", n)
	}
	carved := carveValleys(p, res, before, &hw, zb, newMaps, newSide)
	for _, nm := range newMaps {
		if f := fields[nm.Name]; f != nil && f.Style == "valley" {
			valleyBanks(nm)
		}
	}
	if carved {
		after = BuildWorldOpts(maps, warps, c.thresh, c.anchor, optsR(links))
		hw = *after
		hw.Z = zb
	}
	// t450u: correspondence-driven seam cuts, on the carved terrain before
	// the blend (SEAMLESS_CUT=off runs the straight lines for comparison)
	var cuts map[[2]string]map[int]int
	var cutRep *SeamCutReport
	if p.SeamCut && os.Getenv("SEAMLESS_CUT") != "off" {
		c, cr := seamCuts(&hw, zb, smoothPairs(p, res, before, &hw, newSide), p.SeamCutSkip)
		cuts, cutRep = c, &cr
		hw.Cuts = cuts
		fmt.Println("seam cuts: " + cr.summary())
	}
	// terrain blend across every carve_region seam (heights only)
	if smoothRegions(p, res, before, &hw, zb, newSide) {
		for _, n := range sortedKeys(hw.Maps) {
			if m := hw.Maps[n]; m.Lake != nil {
				settleLake(m)
			}
		}
		after = BuildWorldOpts(maps, warps, c.thresh, c.anchor, optsR(links))
		hw = *after
		hw.Z = zb
		hw.Cuts = cuts
	}
	// t479u / t480u: undo map-wide floor tilts (mjolnir_10) and drop dry
	// maps (mjolnir_04) to their neighbours' seam floors.
	// t485u: level entries (mjolnir_10 floor, prt_fild03 offset, Izlude's
	// land) after the last rebuild, so drawn edges and the layout stay put
	applyLevels(p, res, &hw, zb)
	fr := applyFloorFixes(&hw, zb)
	floors := &fr
	if fr.Flattened > 0 || fr.DryMoved > 0 {
		fmt.Println("floors: " + fr.summary())
	}
	// t508u: the height editor's offsets land on top of the solved offsets,
	// before the cliff matching, strips and every edit that reads them
	var zrep *ZOffsetReport
	if len(zoff) > 0 {
		zr := applyZOffsets(&hw, zb, isNew, zoff)
		zrep = &zr
		fmt.Println("z offsets: " + zr.summary())
		for n, why := range zr.Ignored {
			fmt.Printf("z offsets: %s ignored (%s)\n", n, why)
		}
	}
	// t524u: planar tilts land after the offsets and before the cliff matching
	if len(tilts) > 0 {
		tr := applyTilts(&hw, isNew, tilts)
		fmt.Println("tilts: " + tr.summary())
		for n, why := range tr.Ignored {
			fmt.Printf("tilts: %s ignored (%s)\n", n, why)
		}
	}
	// t427u: join the cliffs on both sides of every crossing
	var cliffs *CliffReport
	var gaps map[gapKey][2]int
	if p.WidenCrossings {
		gaps = measureGaps(&hw)
	}
	if p.MatchCliffs {
		cr := matchCliffs(&hw, zb)
		cliffs = &cr
		fmt.Println("cliffs: " + cr.summary())
	}
	// t448u: every crossing at least max(6, min floor gap) wide
	var corr *CorridorReport
	if p.WidenCrossings {
		cw := widenCrossings(&hw, zb, gaps)
		corr = &cw
		fmt.Println("corridors: " + cw.summary())
	}
	// t478u: drawn-edge gaps prefer extending the neighbouring maps;
	// a generated transition is only used when an extension cannot work.
	var gapFills *GapFillReport
	if after.Tiling == "drawn_edge" && (!p.NoExtensions || len(p.FillGaps) > 0) {
		if len(p.ExtendGaps) > 0 && !p.NoExtensions {
			hw.ForceExtend = map[[2]string]string{}
			for _, e := range p.ExtendGaps {
				hw.ForceExtend[pairKey(e.Parent, e.To)] = e.Parent
			}
		}
		if p.NoExtensions {
			hw.OnlyGaps = map[[2]string]bool{}
			for _, f := range p.FillGaps {
				hw.OnlyGaps[pairKey(f.Maps[0], f.Maps[1])] = true
				if f.Mode != "blend" {
					if hw.ProjectGaps == nil {
						hw.ProjectGaps = map[[2]string]bool{}
					}
					hw.ProjectGaps[pairKey(f.Maps[0], f.Maps[1])] = true
				}
				if f.Parent != "" {
					if hw.ForceExtend == nil {
						hw.ForceExtend = map[[2]string]string{}
					}
					hw.ForceExtend[pairKey(f.Maps[0], f.Maps[1])] = f.Parent
				}
			}
		}
		gr := applyDrawnGaps(&hw, zb, isNew)
		gapFills = &gr
		if len(gr.NewMaps) > 0 {
			res = append(res, PlanResult{ID: "drawn_gaps", Type: "drawn_gaps", Status: "ok", Detail: gr.summary(), NewMaps: gr.NewMaps})
		}
		fmt.Println("drawn gaps: " + gr.summary())
		after.measureDrawnSeams()
	}
	// t469u / t470u: generated valleys keep flanking cliffs continuous,
	// and optional walled joins on already-placed edges
	var vcliffs *ValleyCliffReport
	if p.ValleyCliffs {
		vr := applyValleyCliffs(&hw, zb, isNew, newSide)
		for i, e := range p.Entries {
			if e.Type != "walled_join" || e.WalledJoin == nil {
				continue
			}
			z, err := applyWalledJoin(&hw, zb, *e.WalledJoin)
			if err != nil {
				res[i].Status, res[i].Detail = "unresolved", err.Error()
			} else {
				res[i].Status, res[i].Detail = "ok", z.After
				res[i].Feature = z
				vr.Zones = append(vr.Zones, z)
				if z.Cont {
					vr.Fixed++
				} else {
					vr.Failed++
				}
			}
		}
		vcliffs = &vr
		fmt.Println("valley cliffs: " + vr.summary())
	}
	var extCarves []ExtCarve
	var extBanks []ExtBanks
	if p.NoExtensions && len(p.FillGaps) > 0 {
		extCarves = carveExtensionEntrances(&hw, zb, gapFills)
		for _, c := range extCarves {
			fmt.Printf("extension entrance: %s opened %d cells (%d laterals, up to %d deep) toward %s\n", c.Map, c.Cells, c.Lats, c.Depth, c.Strip)
		}
		extBanks = shapeExtensionBanks(&hw, zb, gapFills)
		for _, c := range extBanks {
			fmt.Printf("extension banks: %s walled %d cells of %s (taper %d)\n", c.Map, c.Cells, c.Strip, c.Taper)
		}
	}
	// re-assert crops over the seam blend, then the models and walls
	applyCrops(p, res, &hw, false)
	finishDesigns(p, res, &hw)
	applyBridges(p, res, &hw)
	applyDecor(p, res, &hw)
	applyWalls(p, res, &hw)
	if cuts != nil {
		fmt.Printf("seam sync: %d cells set to one surface\n", syncSeams(&hw, zb, smoothPairs(p, res, before, &hw, newSide)))
	}
	// t471u: hand-sculpt overrides (plan.yaml sculpt), checked against the
	// world before them
	sculpt, err := beginSculpt(p, *planPath, &hw, zb, cliffs, c.vanilla)
	if err != nil {
		return err
	}
	if sculpt != nil {
		sculpt.check(&hw, zb)
	}
	pathFail := checkRegions(p, res, before, &hw, zb, newSide)
	for i, e := range p.Entries {
		if e.Type != "height_offset" {
			continue
		}
		if len(e.Match) > 0 {
			res[i] = resolveHeightMatch(&hw, e)
		} else {
			res[i] = resolveHeight(&hw, e)
		}
	}
	plan := planDeltas(res)
	hs := &HeightBaseline{Mode: *heights, PlanDelta: plan, Plane: map[string]float64{}}
	for n, z := range zb {
		if !isNew[n] {
			hs.Plane[n] = round2(-z)
		}
	}
	zero := map[string]float64{}
	zp := map[string]float64{}
	for n, z := range zb {
		zp[n] = z - plan[n]
	}
	mean := baselineZ(after, "mean", isNew)
	med := baselineZ(after, "median", isNew)
	anch := anchoredZ(after, mean, 0.25)
	hs.Steps = []SeamStats{seamStats(after, "raw terrain (no offsets)", zero), seamStats(after, "solved per-map offsets", after.Z),
		seamStats(after, "normalized (mean)", mean), seamStats(after, "normalized (median)", med), seamStats(after, "anchored (seam solve pulled to the mean planes, lambda 0.25)", anch),
		seamStats(after, "baseline ("+*heights+") + plan deltas", zp)}
	hs.Spread = []PlaneSpread{planeSpread("solved per-map offsets", after.Z, mean), planeSpread("normalized (mean)", mean, mean), planeSpread("anchored", anch, mean)}
	// entries naming a dropped map are superseded, not unresolved
	for i := range res {
		if res[i].Status != "unresolved" {
			continue
		}
		for id, dr := range dropRes {
			for _, n := range dr.Maps {
				if slices.Contains(res[i].Maps, n) {
					res[i].Status, res[i].Detail = "dropped", fmt.Sprintf("superseded: %s is out of the plan (%s)", n, id)
				}
			}
		}
	}
	// t493u: no ridge where two water-listed maps' water meets
	if p.WaterAlign && waterOnly != nil {
		if c, n := fixWetRidges(&hw, waterOnly); c > 0 {
			fmt.Printf("wet ridges: %d seam cells lowered under the water line on %d seams\n", c, n)
		}
	}
	// t493u: entrances walk-smooth line by line (whole-map offsets alone
	// cannot zero every seam of a map with several neighbours)
	if p.EntranceAlign {
		c, n := blendEntrances(&hw, 16, 80)
		// a second pass settles corner seams whose neighbour was edited by
		// the first (three-map corners such as ein_fild06/07/10)
		c2, _ := blendEntrances(&hw, 16, 80)
		c += c2
		fmt.Printf("entrance blend: %d cells on %d seams\n", c, n)
	}
	var rules *RuleReport
	if p.Rules != "" {
		rr, err := checkRulesFile(filepath.Join(filepath.Dir(*planPath), p.Rules), &hw, walign, isNew, before, map[string]bool{"no_extensions": p.NoExtensions}, dropped)
		if err != nil {
			return err
		}
		rules = &rr
		fmt.Println("rules: " + rr.summary())
		for _, r := range rr.Results {
			fmt.Println("  " + r.line())
		}
	}
	rep := PlanReport{Rules: rules, Entrance: ealign, ZOffsets: zrep, Plan: *planPath, Cliffs: cliffs, Corridors: corr, SeamCuts: cutRep, WaterAlign: walign, ValleyCliffs: vcliffs, Extensions: measureExtensions(&hw, gapFills, vcliffs), ExtCarves: extCarves, ExtBanks: extBanks, Tiling: p.Tiling, Drawn: after.drawnReport(), GapFills: gapFills, Floors: floors, Heights: hs, Edges: c.edges, Entries: res, Before: before.metrics(), After: after.metrics(), WithoutNewMaps: withoutNew}
	for _, r := range res {
		rep.EstCellsTotal += r.EstCells
	}
	for _, pr := range after.Pairs {
		if pr.Link == "" {
			continue
		}
		var cl float64
		for _, r := range res {
			if r.ID == pr.Link {
				cl = r.LoopClosure
			}
		}
		rep.ClosedLoops = append(rep.ClosedLoops, LinkClosure{pr.Link, pr.A, pr.B, cl, round2(pr.Residual)})
	}
	for _, l := range after.LocalFrames() {
		if l.Kind == "corner loop" {
			rep.ProblemCorner = append(rep.ProblemCorner, l)
		}
	}
	sort.SliceStable(rep.ProblemCorner, func(i, j int) bool { return rep.ProblemCorner[i].Error > rep.ProblemCorner[j].Error })
	old := map[[2]string]bool{}
	for _, o := range before.Overlaps {
		if !o.Adjacent {
			old[pairKey(o.A, o.B)] = true
		}
	}
	for _, o := range after.Overlaps {
		if !o.Adjacent && !old[pairKey(o.A, o.B)] {
			rep.NewOverlaps = append(rep.NewOverlaps, o)
		}
	}
	out := c.out
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	if _, err := after.WriteOutputs(filepath.Join(out, "plan")); err != nil {
		return err
	}
	if err := RenderWorld(after, filepath.Join(out, "plan", "overview.png"), *width); err != nil {
		return err
	}
	for _, f := range p.Focus {
		if err := RenderFocus(after, f, res, filepath.Join(out, "plan", "focus-"+f.Name+".png"), 1800); err != nil {
			return fmt.Errorf("focus %s: %w", f.Name, err)
		}
	}
	for _, r := range res {
		if r.BestOffset == nil || !r.NewLink || replaced[r.ID] {
			continue
		}
		alt := append([]Link(nil), links...)
		for i := range alt {
			if alt[i].ID == r.ID {
				alt[i].Offset = *r.BestOffset
			}
		}
		aw := BuildWorldOpts(maps, warps, c.thresh, c.anchor, opts(alt))
		rep.Alternatives = append(rep.Alternatives, Alternative{r.ID, *r.BestOffset, aw.metrics()})
		for _, f := range p.Focus {
			if hasAll(f.Maps, r.Maps) {
				f.Name += "-best"
				f.Title += fmt.Sprintf(" - searched offset %d,%d", r.BestOffset.X, r.BestOffset.Y)
				if err := RenderFocus(aw, f, res, filepath.Join(out, "plan", "focus-"+f.Name+".png"), 1800); err != nil {
					return err
				}
			}
		}
	}
	b, _ := json.MarshalIndent(rep, "", "  ")
	if err := os.WriteFile(filepath.Join(out, "plan-report.json"), append(b, '\n'), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "plan-report.md"), []byte(rep.markdown()), 0o644); err != nil {
		return err
	}
	ew := &hw
	if p.FillVoids {
		gap := p.VoidGap
		if gap <= 0 {
			gap = 64
		}
		filled, vs := fillVoids(&hw, zb, gap)
		applyFillStyles(p, res, filled, zb)
		for i, r := range res {
			if r.Type == "fill_style" {
				if fr, ok := r.Feature.(FillStyleResult); ok {
					for _, pc := range fr.Roads {
						if !pc.Found {
							pathFail++
						}
					}
				}
				_ = i
			}
		}
		va := measureVoids(filled, gap)
		rep.VoidsBefore, rep.VoidsAfter = &vs, &va
		ew = filled
		if sculpt != nil {
			sculpt.apply(ew, ew.Z, true)
		}
		b, _ := json.MarshalIndent(rep, "", "  ")
		if err := os.WriteFile(filepath.Join(out, "plan-report.json"), append(b, '\n'), 0o644); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(out, "plan-report.md"), []byte(rep.markdown()), 0o644); err != nil {
			return err
		}
		fmt.Printf("voids: %d cells between zones (%d in holes, %d in gaps between joined maps) -> %d after %d fill patches\n", vs.Cells, vs.HoleCells, vs.GapCells, va.Cells, vs.Patches)
	}
	// t505u: authored overlaps are deliberate; the composite takes the cells
	// of the map whose interior they are
	if p.NoExtensions {
		rep.OverlapOwners = hideAuthoredOverlaps(ew, ew.Z, isNew)
		hidden, amb := 0, 0
		for _, o := range rep.OverlapOwners {
			hidden += o.HiddenA + o.HiddenB
			if o.Ambiguous {
				amb++
			}
		}
		fmt.Printf("overlaps: %d authored overlaps kept, %d cells hidden under the owning map, %d flagged\n", len(rep.OverlapOwners), hidden, amb)
		b, _ := json.MarshalIndent(rep, "", "  ")
		if err := os.WriteFile(filepath.Join(out, "plan-report.json"), append(b, '\n'), 0o644); err != nil {
			return err
		}
	}
	if v := os.Getenv("SEAMLESS_DUMP_END"); v != "" {
		os.Setenv("SEAMLESS_DUMP", v)
		dumpMaps(ew, zb)
	}
	rep.Cities = checkCities(ew, corig)
	rep.CityMaps = sortedKeys(corig)
	fmt.Printf("cities: %d of %d with visible cells changed\n", len(rep.Cities), len(corig))
	for _, cc := range rep.Cities {
		fmt.Printf("  city %s: %d cells changed (%d walk, max height change %.2f, deepest %d in)\n", cc.Map, cc.Changed, cc.Walk, cc.MaxShift, cc.MaxDepth)
	}
	if len(vorig) > 0 || len(corig) > 0 {
		rep.Vanilla = checkVanilla(ew, zb, vorig, warps)
		for _, vc := range rep.Vanilla {
			fmt.Printf("vanilla %s: %d cells changed (deepest %d cells in, max height change %.2f), crossings %v\n", vc.Map, vc.Changed, vc.MaxDepth, vc.MaxShift, vc.Neighbour)
			for _, pc := range vc.Portals {
				if !pc.Found {
					pathFail++
				}
			}
		}
		b, _ := json.MarshalIndent(rep, "", "  ")
		if err := os.WriteFile(filepath.Join(out, "plan-report.json"), append(b, '\n'), 0o644); err != nil {
			return err
		}
	}
	if err := writeDecor(ew, filepath.Join(out, "decor.json")); err != nil {
		return err
	}
	if sculpt != nil {
		if err := sculpt.write(out); err != nil {
			return err
		}
		if len(sculpt.rep.Failures) > 0 {
			pathFail++
		}
	}
	if *sculptDump != "" {
		sm, err := writeSculptDump(*sculptDump, ew, ew.Z, *planPath, c.vanilla)
		if err != nil {
			return err
		}
		fmt.Printf("sculpt dump: %s (build %s, plan %s, %d groups)\n", *sculptDump, sm.Build, sm.Commit, len(sm.Comps))
	}
	if *export != "" {
		est, err := ExportViewer(a, ew, res, p.Focus, *export, *step, map[string]map[string]float64{"solved per-map offsets (seam solve)": after.Z, "anchored (seam solve pulled to the mean planes)": anch}, *heights)
		if err != nil {
			return err
		}
		fmt.Printf("viewer: %d maps (%d textured, %d with water, %d model boxes, %d with valley cells); grid: %d doubly claimed, %d seam, %d blocked-seam, %d flattened-edge, %d valley cells; RSW axis check (used vs mirrored): model centres on walkable cells %d vs %d, mean |base-ground| %.2f vs %.2f\npaint: %s\n",
			est.Maps, est.Textured, est.Water, est.Models, est.Valleys, est.Grid.Double, est.Grid.Seam, est.Grid.SeamWall, est.Grid.Edge, est.Grid.Valley, est.ModelOnWalk[0], est.ModelOnWalk[1], est.ModelZFit[0], est.ModelZFit[1], est.Paint.summary())
	}
	fmt.Printf("plan: %d entries, %d new links; groups %d->%d, placed %d->%d, corner loops %d->%d (worst %.1f), lateral>3 %d->%d, est cells %d\n",
		len(res), len(links), rep.Before.Groups, rep.After.Groups, rep.Before.Placed, rep.After.Placed,
		rep.Before.CornerLoops, rep.After.CornerLoops, rep.After.WorstCornerLoop, rep.Before.LateralBad, rep.After.LateralBad, rep.EstCellsTotal)
	for _, r := range res {
		if r.Region != nil {
			fmt.Printf("%s: %s\n", r.ID, r.Region.summary())
		}
	}
	if *checkPaths && pathFail > 0 {
		return fmt.Errorf("%d region joins are not walkable (see carve_region in plan-report)", pathFail)
	}
	return nil
}

func hasAll(set, want []string) bool {
	in := map[string]bool{}
	for _, s := range set {
		in[s] = true
	}
	for _, w := range want {
		if !in[w] {
			return false
		}
	}
	return true
}

func (r PlanReport) markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Seamless edit plan report\n\nPlan: `%s`. Cells are GAT cells; regions are inclusive local cell boxes `x0,y0..x1,y1`.\n\n", r.Plan)
	if e := r.Edges; e != nil && e.Band > 0 {
		fmt.Fprintf(&b, "Edge artifacts: steep border walls (within %d cells of an overworld map edge, jumping more than %.0f cell units against the height %d cells in) are treated as not meant to be there and flattened before seams, means and offsets are measured: %d cells (%d walkable) on %d maps.\n\n", e.Band, e.Thresh, e.Band, e.Cells, e.Walk, e.Maps)
		fmt.Fprintf(&b, "Rim dips (t485u): cells within %d of an edge more than %.0f below the ground %d cells in were raised to it (only dips; drawn-edge detection still reads the authored rim, so no map moves): %d cells on %d maps.\n\n", rimDipBand, rimDipMin, rimDipBand, e.RimCells, e.RimMaps)
	}
	b.WriteString("Gaps are measured in the frame named under *offset from*: the local frame (portal pair or the common neighbour's view, the chosen direction) when there is one. *Global gap* is the same link on the single global sheet.\n\n")
	b.WriteString("| id | type | maps | offset from | gap | global gap | est cells | regions | notes |\n|---|---|---|---|---|---|---|---|---|\n")
	for _, e := range r.Entries {
		var regs []string
		for _, n := range e.Maps {
			if g, ok := e.Regions[n]; ok && !g.Empty() {
				regs = append(regs, fmt.Sprintf("%s %d,%d..%d,%d", n, g.X0, g.Y0, g.X1, g.Y1))
			}
		}
		st := e.Detail
		if e.Status != "ok" {
			st = "**" + e.Status + "**: " + st
		}
		gg := ""
		if e.GlobalGap >= 0 && linkTypes[e.Type] && e.Status == "ok" {
			gg = fmt.Sprintf("%.0f", e.GlobalGap)
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %.0f | %s | %d | %s | %s |\n", e.ID, e.Type, strings.Join(e.Maps, ", "), e.OffsetSource, e.Gap, gg, e.EstCells, strings.Join(regs, "; "), strings.ReplaceAll(st, "|", "/"))
	}
	fmt.Fprintf(&b, "\nEstimated cells to edit in total: %d\n\n", r.EstCellsTotal)
	if r.Cliffs != nil {
		b.WriteString(r.Cliffs.markdown())
	}
	if r.Rules != nil {
		b.WriteString(r.Rules.markdown() + "\n")
	}
	if r.WaterAlign != nil {
		b.WriteString(r.WaterAlign.markdown() + "\n")
	}
	if r.Entrance != nil {
		b.WriteString("## Entrance align\n\n" + r.Entrance.summary() + "\n\n")
	}
	if r.ValleyCliffs != nil {
		b.WriteString(r.ValleyCliffs.markdown() + "\n")
	}
	if r.Drawn != nil {
		b.WriteString(r.Drawn.markdown() + "\n")
	}
	if r.GapFills != nil {
		b.WriteString(r.GapFills.markdown() + "\n")
	}
	if r.Floors != nil {
		b.WriteString(r.Floors.markdown() + "\n")
	}
	if r.SeamCuts != nil {
		b.WriteString(r.SeamCuts.markdown() + "\n")
	}
	if r.Corridors != nil {
		b.WriteString(r.Corridors.markdown())
	}
	b.WriteString("## Before / after\n\n| metric | before | after |\n|---|---|---|\n")
	row := func(n string, x, y any) { fmt.Fprintf(&b, "| %s | %v | %v |\n", n, x, y) }
	row("placed maps", r.Before.Placed, r.After.Placed)
	row("groups", r.Before.Groups, r.After.Groups)
	row("largest group", r.Before.LargestGroup, r.After.LargestGroup)
	row("pairs (plan links)", fmt.Sprintf("%d (%d)", r.Before.Pairs, r.Before.LinkPairs), fmt.Sprintf("%d (%d)", r.After.Pairs, r.After.LinkPairs))
	row("independent loops", r.Before.Loops, r.After.Loops)
	row("loop edges error >3", r.Before.LoopEdgesBad, r.After.LoopEdgesBad)
	row("crossings lateral error >3", r.Before.LateralBad, r.After.LateralBad)
	row("local corner loops (worst cells)", fmt.Sprintf("%d (%.1f)", r.Before.CornerLoops, r.Before.WorstCornerLoop), fmt.Sprintf("%d (%.1f)", r.After.CornerLoops, r.After.WorstCornerLoop))
	row("local neighbour overlaps", r.Before.LocalOverlaps, r.After.LocalOverlaps)
	row("global non-neighbour overlaps (cells)", fmt.Sprintf("%d (%d)", r.Before.NonNbrOverlaps, r.Before.NonNbrCells), fmt.Sprintf("%d (%d)", r.After.NonNbrOverlaps, r.After.NonNbrCells))
	for _, a := range r.Alternatives {
		fmt.Fprintf(&b, "| with %s at searched offset %d,%d: global non-neighbour overlaps (cells) | | %d (%d) |\n", a.ID, a.Offset.X, a.Offset.Y, a.Metrics.NonNbrOverlaps, a.Metrics.NonNbrCells)
	}
	if h := r.Heights; h != nil {
		fmt.Fprintf(&b, "\n## Height baseline: %s\n\nEach map's walkable GAT heights are shifted by one constant so their %s sits on world zero (the map's render plane is that value; server and client must apply the same per-map offset; nothing is rescaled inside a map). Plan deltas from the height entries go on top. Seam step = |height difference| on every crossing cut:\n\n| heights | crossings | median step | p90 | max |\n|---|---|---|---|---|\n", h.Mode, h.Mode)
		for _, s := range h.Steps {
			fmt.Fprintf(&b, "| %s | %d | %.1f | %.1f | %.1f |\n", s.Name, s.N, s.Median, s.P90, s.Max)
		}
		b.WriteString("\nHow far each map's mean walkable height sits from world zero (0 = level world):\n\n| heights | median |plane| | p90 | max |\n|---|---|---|---|\n")
		for _, s := range h.Spread {
			fmt.Fprintf(&b, "| %s | %.1f | %.1f | %.1f |\n", s.Name, s.Median, s.P90, s.Max)
		}
		b.WriteString("\nPlan deltas (raise > 0):\n\n| map | render plane | delta |\n|---|---|---|\n")
		for _, n := range sortedKeys(h.PlanDelta) {
			fmt.Fprintf(&b, "| %s | %.1f | %+.1f |\n", n, h.Plane[n], -h.PlanDelta[n])
		}
	}
	for _, e := range r.Entries {
		if len(e.NewMaps) == 0 {
			continue
		}
		fmt.Fprintf(&b, "\n## %s: connector fields\n\n%s\n\nOrigin is in the near map's frame; the far map's origin there after the shift; ramp heights are baseline world heights at the near and far edges.\n\n| field | size | between | side | origin | far map at | ramp | grade | other maps under it | terrain |\n|---|---|---|---|---|---|---|---|---|---|\n", e.ID, e.Detail)
		for _, n := range e.NewMaps {
			fmt.Fprintf(&b, "| %s | %dx%d | %s - %s | %s | %d,%d | %d,%d | %.1f -> %.1f | %.2f | %d | %s |\n", n.Name, n.W, n.H, n.Near, n.Far, n.Side, n.Origin.X, n.Origin.Y, n.Shift.X, n.Shift.Y, n.RampFrom, n.RampTo, n.Grade, n.SelfCells, n.Style)
		}
	}
	for _, e := range r.Entries {
		cv := e.Carves
		if e.Region != nil {
			cv = append(append([]CarveResult(nil), cv...), e.Region.Carves...)
		}
		if len(cv) > 0 {
			fmt.Fprintf(&b, "\n## %s: carved valleys\n\nA centre line routed from one map's arrival cell to the other's over the joined maps (walkable ground first, blocked hills only where needed); every blocked stretch becomes a channel this wide, its height running linearly between the walkable ground at both ends. Cells another map walks on are never opened.\n\n| join | kind | width | route | blocked on route | cells made walkable | height from -> to | steepest stretch |\n|---|---|---|---|---|---|---|---|\n", e.ID)
			for _, c := range cv {
				var cells []string
				for _, n := range sortedKeys(c.Cells) {
					cells = append(cells, fmt.Sprintf("%s %d", n, c.Cells[n]))
				}
				fmt.Fprintf(&b, "| %s | %s | %d | %d | %d | %s | %.1f -> %.1f | %.2f |\n", c.Join, c.Kind, c.Width, c.Route, c.CarvedRun, strings.Join(cells, ", "), c.HeightFrom, c.HeightTo, c.MaxGrade)
			}
		}
		if g := e.Region; g != nil {
			fmt.Fprintf(&b, "\n## %s: pathfinding (A*, 8-way, no corner cutting, over the joined maps' walkable cells)\n\n%s\n\n| join | kind | walkable | path cells | direct | steepest step | carved cells on path |\n|---|---|---|---|---|---|---|\n", e.ID, g.summary())
			for _, p := range g.Paths {
				ok := "**no**"
				if p.Found {
					ok = "yes"
				}
				fmt.Fprintf(&b, "| %s | %s | %s | %d | %d | %.2f | %d |\n", p.Join, p.Kind, ok, p.Steps, p.Direct, p.MaxStep, p.Carved)
			}
			if len(g.Smooth) > 0 {
				b.WriteString("\nTerrain blend at every seam of the joins (seam line down the middle of the overlap band; step = height jump from A's last cell to B's first; kink = slope difference across the line; slope = steepest cell-to-cell rise within 3 cells of the line):\n\n| seam | join | axis | feather | cells moved | max shift | blend grade | max step before -> after | walkable step | kink | slope |\n|---|---|---|---|---|---|---|---|---|---|---|\n")
				for _, sm := range g.Smooth {
					fmt.Fprintf(&b, "| %s / %s | %s | %s | %d | %d | %.2f | %.2f | %.2f -> %.2f | %.2f -> %.2f | %.2f -> %.2f | %.2f -> %.2f |\n", sm.A, sm.B, sm.Join, sm.Axis, sm.Feather, sm.Cells, sm.MaxShift, sm.Grade,
						sm.Before.MaxStep, sm.After.MaxStep, sm.Before.WalkStep, sm.After.WalkStep, sm.Before.MaxKink, sm.After.MaxKink, sm.Before.MaxSlope, sm.After.MaxSlope)
				}
				if len(g.PathsBeforeSmooth) == len(g.Paths) {
					b.WriteString("\nA* steepest step on each join path, before -> after the blend:\n\n| join | before | after |\n|---|---|---|\n")
					for k, p := range g.Paths {
						fmt.Fprintf(&b, "| %s | %.2f | %.2f |\n", p.Join, g.PathsBeforeSmooth[k].MaxStep, p.MaxStep)
					}
				}
			}
			if len(g.SeamsBefore) > 0 {
				b.WriteString("\nPortal seams before carving:\n\n| join | walkable |\n|---|---|\n")
				for _, p := range g.SeamsBefore {
					ok := "**no**"
					if p.Found {
						ok = "yes"
					}
					fmt.Fprintf(&b, "| %s | %s |\n", p.Join, ok)
				}
			}
			b.WriteString("\nMaps of the region (and its connector fields) that are not neighbours but share space:\n\n| maps | walkable cells claimed twice | map rectangles overlap |\n|---|---|---|\n")
			for _, k := range sortedKeys(g.Overlap.PerPairRA) {
				fmt.Fprintf(&b, "| %s | %d | %d |\n", k, g.Overlap.PerPair[k], g.Overlap.PerPairRA[k])
			}
		}
	}
	if w := r.WithoutNewMaps; w != nil {
		b.WriteString("\n## New maps: replaced link vs new field\n\n| metric | plan with the replaced link | plan with the new field |\n|---|---|---|\n")
		row("placed maps", w.Placed, r.After.Placed)
		row("groups (largest)", fmt.Sprintf("%d (%d)", w.Groups, w.LargestGroup), fmt.Sprintf("%d (%d)", r.After.Groups, r.After.LargestGroup))
		row("crossings lateral error >3", w.LateralBad, r.After.LateralBad)
		row("local corner loops (worst cells)", fmt.Sprintf("%d (%.1f)", w.CornerLoops, w.WorstCornerLoop), fmt.Sprintf("%d (%.1f)", r.After.CornerLoops, r.After.WorstCornerLoop))
		row("global non-neighbour overlaps (cells)", fmt.Sprintf("%d (%d)", w.NonNbrOverlaps, w.NonNbrCells), fmt.Sprintf("%d (%d)", r.After.NonNbrOverlaps, r.After.NonNbrCells))
	}
	for _, e := range r.Entries {
		h := e.Height
		if h == nil {
			continue
		}
		if h.Match {
			fmt.Fprintf(&b, "\n## %s: height raise for %d maps (final layout, baseline world heights)\n\n%s\n\n| map | baseline z | raise | new z |\n|---|---|---|---|\n", e.ID, len(h.Maps), e.Detail)
			for _, n := range h.Maps {
				fmt.Fprintf(&b, "| %s | %.1f | %+.1f | %.1f |\n", n, h.SolvedZ[n], -h.WorldDrop[n], h.SolvedZ[n]-h.WorldDrop[n])
			}
			b.WriteString("\nContacts (median world height of the set map minus the other map over touching walkable cells; > 0 = set map higher):\n\n| set map | other map | other in set | from | solved for | cells | step before | step after |\n|---|---|---|---|---|---|---|---|\n")
			for _, c := range h.Contacts {
				ins := ""
				if c.InSet {
					ins = "yes"
				}
				used := "no (not neighbours)"
				if c.Used {
					used = "yes"
				}
				fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %d | %.1f | %.1f |\n", c.In, c.Out, ins, c.Source, used, c.Samples, c.Before, c.After)
			}
			continue
		}
		fmt.Fprintf(&b, "\n## %s: height offset for %d maps\n\nHeights are GAT heights / 5 (cell units, up positive). *Baseline z* is the per-map offset under the height baseline (see above); the outside maps the set meets sit at a median **%.1f**. *World drop* lowers a map to that level. *Terrain drop* is the edit to the stored heights (no runtime offsets) that makes the seams meet, outside maps unchanged; the whole set together would move by %.1f (median boundary seam).\n\n| map | baseline z | world drop | terrain drop |\n|---|---|---|---|\n", e.ID, len(h.Maps), h.RingZ, h.Uniform)
		for _, n := range h.Maps {
			fmt.Fprintf(&b, "| %s | %.1f | %.1f | %.1f |\n", n, h.SolvedZ[n], h.WorldDrop[n], h.PerMap[n])
		}
		b.WriteString("\nSeams (step = height difference left on the cut; *terrain dz* > 0 means the set map's stored terrain is higher by that much; *world step after flattening* is the step a terrain ramp must absorb when the set is lowered by its world drops):\n\n| set map | other map | boundary | terrain dz | terrain step | after uniform terrain drop | after per-map terrain drops | world step today | world step after flattening |\n|---|---|---|---|---|---|---|---|---|\n")
		for _, s := range h.Seams {
			bd := ""
			if s.Boundary {
				bd = "yes"
			}
			fmt.Fprintf(&b, "| %s | %s | %s | %.1f | %.1f | %.1f | %.1f | %.1f | %.1f |\n", s.In, s.Out, bd, s.TerrainDZ, s.RawStep, s.UniformStep, s.PerMapStep, s.WorldStep, s.FlatStep)
		}
	}
	for _, e := range r.Entries {
		if len(e.Walls) == 0 {
			continue
		}
		fmt.Fprintf(&b, "\n## %s: city walls removed\n\n%s\n\n| map | models | by name | cells opened | cells relaxed | steepest step in the band |\n|---|---|---|---|---|---|\n", e.ID, e.Detail)
		for _, w := range e.Walls {
			var names []string
			for _, k := range sortedKeys(w.Names) {
				names = append(names, fmt.Sprintf("%s %d", k, w.Names[k]))
			}
			fmt.Fprintf(&b, "| %s | %d | %s | %d | %d | %.2f -> %.2f |\n", w.Map, w.Models, strings.Join(names, ", "), w.Opened, w.Relaxed, w.Before, w.After)
		}
		b.WriteString("\nClient edit list (RSW model indexes to delete; positions in GAT cells, north-up):\n\n| map | rsw index | model | x | y | rot |\n|---|---|---|---|---|---|\n")
		for _, w := range e.Walls {
			for _, m := range w.List {
				fmt.Fprintf(&b, "| %s | %d | %s | %.1f | %.1f | %.0f |\n", w.Map, m.Index, m.Name, m.X, m.Y, m.Rot)
			}
		}
	}
	for _, e := range r.Entries {
		for _, c := range e.Carves {
			l := c.Lake
			if l == nil {
				continue
			}
			fmt.Fprintf(&b, "\n## %s: %s is a lake with a bridge\n\nWater level %.2f (local cells; lake bed %.2f), %d water cells, %d shore rows at each joined edge. Bridge deck %d walkable cells, %d-%d cells wide over the water, lowest deck %.2f (%.2f above the water), steepest row-to-row deck step %.2f. Viewer: %d boxes (deck, rails, piers).\n\nClient edit list (RSW models to add; GAT cells of %s, north-up):\n\n| model | x | y | z | rot | scale |\n|---|---|---|---|---|---|\n",
				e.ID, l.Map, l.Level, l.Bed, l.Water, l.Shore, l.Deck, l.DeckWidth[0], l.DeckWidth[1], l.DeckLow, l.Clearance, l.MaxDeckRow, l.Boxes, l.Map)
			for _, m := range l.Models {
				fmt.Fprintf(&b, "| %s | %.1f | %.1f | %.2f | %.0f | %.1f |\n", m.Name, m.X, m.Y, m.Z, m.Rot, m.Scale)
			}
		}
	}
	if v := r.VoidsBefore; v != nil {
		after := 0
		if r.VoidsAfter != nil {
			after = r.VoidsAfter.Cells
		}
		fmt.Fprintf(&b, "\n## Voids between zones\n\n%d uncovered cells inside the placed groups (%d in holes the maps enclose, %d in gaps up to the gap limit between joined maps) -> %d after %d fill patches. A patch covers one void plus a 1-cell rim; its heights and walkable share are interpolated (harmonic) from the surrounding maps' edge cells and its ground colour from their textures. The patches are new terrain the client needs as well.\n\n| patch | origin | size | cells | walkable | height | steepest step | neighbours |\n|---|---|---|---|---|---|---|---|\n", v.Cells, v.HoleCells, v.GapCells, after, v.Patches)
		for _, f := range v.Fills {
			fmt.Fprintf(&b, "| %s | %d,%d | %dx%d | %d | %d | %.1f..%.1f | %.2f | %s |\n", f.Name, f.Origin.X, f.Origin.Y, f.W, f.H, f.Cells, f.Walkable, f.HeightLo, f.HeightHi, f.MaxSlope, strings.Join(f.Neighbours, ", "))
		}
	}
	b.WriteString("\n## Plan links in the solve\n\n| id | maps | global sheet vs link offset | residual after solve |\n|---|---|---|---|\n")
	for _, l := range r.ClosedLoops {
		fmt.Fprintf(&b, "| %s | %s, %s | %.1f | %.1f |\n", l.ID, l.A, l.B, l.Closure, l.Residual)
	}
	b.WriteString("\n## Remaining corner loops (local frames)\n\n| map | neighbours | error cells |\n|---|---|---|\n")
	for i, l := range r.ProblemCorner {
		if i >= 25 {
			break
		}
		fmt.Fprintf(&b, "| %s | %s, %s | %.1f |\n", l.Map, l.N1, l.N2, l.Error)
	}
	if len(r.NewOverlaps) > 0 {
		b.WriteString("\n## New global overlaps (non-neighbours)\n\n| maps | walkable cells |\n|---|---|\n")
		for _, o := range r.NewOverlaps {
			fmt.Fprintf(&b, "| %s, %s | %d |\n", o.A, o.B, o.Cells)
		}
	}
	return b.String()
}
