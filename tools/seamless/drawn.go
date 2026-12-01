package main

import (
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
)

// padFlat is the max height range (cell units) a padding row or column may
// have once FlattenEdges has already removed steep border walls. Authored
// terrain — walkable ground, water, or unwalkable relief such as a cliff
// face — sits outside this band.
const padFlat = 1.0

// drawnTransMax is the largest drawn-edge gap we still treat as a
// future local transition zone. Bigger openings are loop residuals
// (the long way around the map graph), not a seam to fill.
const drawnTransMax = 120

// drawnOverlapMax is the authored-terrain overlap (cells) the tree search
// tries to move off a seam; smaller overlaps are left where the tree put them.
const drawnOverlapMax = 100

// minDrawnCells is how many authored cells a row or column needs before it
// counts as the map's furthest drawn edge (guards against a single stray
// walkable cell on the GAT rim).
const minDrawnCells = 3

// DrawnBox is the inclusive GAT rectangle of real authored terrain on a
// map: the outermost row and column on each side that are not void and not
// the flat unwalkable border padding (including walls FlattenEdges already
// treated as artifacts).
type DrawnBox struct {
	West  int `json:"west"`
	East  int `json:"east"`
	South int `json:"south"`
	North int `json:"north"`
	PadW  int `json:"pad_w"`
	PadE  int `json:"pad_e"`
	PadS  int `json:"pad_s"`
	PadN  int `json:"pad_n"`
}

func (d DrawnBox) String() string {
	return fmt.Sprintf("x %d..%d y %d..%d (pad W%d E%d S%d N%d)", d.West, d.East, d.South, d.North, d.PadW, d.PadE, d.PadS, d.PadN)
}

// PortalGap is how far apart a matched portal pair sits after placement
// (world cell of PortalA versus world cell of PortalB). Under portal
// tiling this is the placement residual; under drawn_edge it is the walk
// from one portal to its counterpart.
type PortalGap struct {
	A       string  `json:"a"`
	B       string  `json:"b"`
	WarpA   int     `json:"warp_a"`
	WarpB   int     `json:"warp_b"`
	SideA   Side    `json:"side_a"`
	PortalA Pt      `json:"portal_a"`
	PortalB Pt      `json:"portal_b"`
	WorldA  Pt      `json:"world_a"`
	WorldB  Pt      `json:"world_b"`
	Dist    float64 `json:"dist"`
	Axial   int     `json:"axial"`
	Lateral int     `json:"lateral"`
}

// DrawnReport is the tiling section of plan-report.json / plan.md.
type DrawnReport struct {
	Scheme          string          `json:"scheme"`
	Definition      string          `json:"definition"`
	Maps            []DrawnMap      `json:"maps"`
	Pairs           []DrawnPair     `json:"pairs"`
	Gaps            []PortalGap     `json:"portal_gaps"`
	GapMax          float64         `json:"gap_max"`
	GapMean         float64         `json:"gap_mean"`
	GapOver10       int             `json:"gaps_over_10"`
	PadMaps         int             `json:"maps_with_padding"`
	Conflicts       []DrawnConflict `json:"loop_conflicts,omitempty"`
	Transitions     int             `json:"transition_seams"`
	TransitionCells int             `json:"transition_cells"`
	OverlapsLeft    int             `json:"drawn_overlaps"`
}

// DrawnConflict is a loop that cannot satisfy every portal-axis or
// no-overlap constraint at once.
type DrawnConflict struct {
	A        string  `json:"a"`
	B        string  `json:"b"`
	Kind     string  `json:"kind"`
	Residual float64 `json:"residual"`
	Detail   string  `json:"detail"`
}

// DrawnMap is one map's detected authored rectangle.
type DrawnMap struct {
	Name   string   `json:"name"`
	W      int      `json:"w"`
	H      int      `json:"h"`
	Drawn  DrawnBox `json:"drawn"`
	DrawnW int      `json:"drawn_w"`
	DrawnH int      `json:"drawn_h"`
}

// DrawnPair is how one neighbour pair was placed under drawn_edge.
type DrawnPair struct {
	A          string  `json:"a"`
	B          string  `json:"b"`
	SideA      Side    `json:"side_a"`
	Offset     Pt      `json:"offset"`
	Portal     Pt      `json:"portal_offset"`
	Gap        int     `json:"drawn_gap"`
	AxisErr    float64 `json:"axis_err"`
	AxisSpread float64 `json:"axis_spread,omitempty"`
	Transition int     `json:"transition_cells"`
	Loop       bool    `json:"loop_edge,omitempty"`
	Detail     string  `json:"detail"`
}

const drawnDefinition = "A cell is authored (drawn) when it is walkable, has water, or is unwalkable relief whose height differs by more than 1 cell from the flat height of that side's outermost GAT row/column. Cells FlattenEdges already marked as border-wall artifacts are padding, as is a flat unwalkable fill matching that outer pad height (black/void rim). The furthest drawn edge on each side is the outermost row or column with at least max(3, length/50) authored cells. Neighbours are placed so those authored edges do not overlap: the preferred layout abuts them (zero-cell gap). East-west portal pairs stay on the same world Y row and north-south pairs stay on the same world X column; the portals themselves do not overlap. Map-graph loops can force a gap between drawn edges or a residual on the portal axis; those are reported. Local gaps (at most 120 cells) are filled by extending the neighbouring map(s) when their edge content can continue, meeting in the middle or with one side taking the full width. A generated transition zone is used only when an extension cannot work (conflicting biomes, a city or vanilla map on both sides, or a third map in the way). Loop residuals larger than 120 cells are left unfilled."

func detectDrawnBox(m *MapInfo) DrawnBox {
	if m == nil || m.W <= 0 || m.H <= 0 {
		return DrawnBox{}
	}
	west, east, south, north := 0, m.W-1, 0, m.H-1
	if m.FullDrawn {
		return DrawnBox{West: west, East: east, South: south, North: north}
	}
	padW := linePadHeight(m, true, 0)
	padE := linePadHeight(m, true, m.W-1)
	padS := linePadHeight(m, false, 0)
	padN := linePadHeight(m, false, m.H-1)
	for x := 0; x < m.W; x++ {
		if lineDrawn(m, true, x, padW) {
			west = x
			break
		}
	}
	for x := m.W - 1; x >= 0; x-- {
		if lineDrawn(m, true, x, padE) {
			east = x
			break
		}
	}
	for y := 0; y < m.H; y++ {
		if lineDrawn(m, false, y, padS) {
			south = y
			break
		}
	}
	for y := m.H - 1; y >= 0; y-- {
		if lineDrawn(m, false, y, padN) {
			north = y
			break
		}
	}
	if east < west {
		east = west
	}
	if north < south {
		north = south
	}
	return DrawnBox{
		West: west, East: east, South: south, North: north,
		PadW: west, PadE: m.W - 1 - east, PadS: south, PadN: m.H - 1 - north,
	}
}

func lineDrawn(m *MapInfo, vert bool, i int, padH float32) bool {
	n := m.H
	if !vert {
		n = m.W
	}
	drawn := 0
	for j := 0; j < n; j++ {
		x, y := i, j
		if !vert {
			x, y = j, i
		}
		if cellAuthored(m, x, y, padH) {
			drawn++
		}
	}
	need := minDrawnCells
	if n/50 > need {
		need = n / 50
	}
	return drawn >= need
}

func cellAuthored(m *MapInfo, x, y int, padH float32) bool {
	if x < 0 || y < 0 || x >= m.W || y >= m.H || len(m.Walk) == 0 {
		return false
	}
	i := y*m.W + x
	if m.Walk[i] != 0 {
		return true
	}
	if isWater(m, i) {
		return true
	}
	if m.Flattened != nil {
		if _, ok := m.Flattened[i]; ok {
			return false
		}
	}
	if len(m.Height) == 0 {
		return false
	}
	return math.Abs(float64(m.drawnH(i)-padH)) > padFlat
}

// drawnH is the height drawn-edge detection reads: the authored height,
// before FillRimDips raised a rim dip.
func (m *MapInfo) drawnH(i int) float32 {
	if h, ok := m.RimDips[i]; ok {
		return h
	}
	return m.Height[i]
}

func linePadHeight(m *MapInfo, vert bool, i int) float32 {
	if m == nil || len(m.Height) == 0 {
		return 0
	}
	n := m.H
	if !vert {
		n = m.W
	}
	var hs []float64
	for j := 0; j < n; j++ {
		x, y := i, j
		if !vert {
			x, y = j, i
		}
		ii := y*m.W + x
		if len(m.Walk) > ii && m.Walk[ii] != 0 {
			continue
		}
		if isWater(m, ii) {
			continue
		}
		hs = append(hs, float64(m.drawnH(ii)))
	}
	if len(hs) == 0 {
		return 0
	}
	sort.Float64s(hs)
	return float32(hs[len(hs)/2])
}

func detectAllDrawn(maps map[string]*MapInfo) map[string]DrawnBox {
	out := map[string]DrawnBox{}
	for n, m := range maps {
		if m == nil || !m.HasGAT && (m.W == 0 || len(m.Walk) == 0) {
			continue
		}
		out[n] = detectDrawnBox(m)
	}
	return out
}

func pairFacing(w *World, p *Pair) (Side, Side, bool) {
	if p == nil || len(p.Crossings) == 0 {
		return "", "", false
	}
	sA, sB := w.Crossings[p.Crossings[0]].SideA, w.Crossings[p.Crossings[0]].SideB
	for _, ci := range p.Crossings[1:] {
		c := w.Crossings[ci]
		if c.SideA != sA || c.SideB != sB {
			return sA, sB, false
		}
	}
	if sA == "" {
		return sA, sB, false
	}
	return sA, sB, true
}

// portalPlane returns the along-edge Offset that puts every matched
// portal pair on the same world row (east-west) or column (north-south),
// plus how far any one portal disagreed with that plane.
func portalPlane(w *World, p *Pair, horiz bool) (int, float64) {
	if p == nil || len(p.Crossings) == 0 {
		return 0, 0
	}
	var sum, n float64
	vals := make([]float64, 0, len(p.Crossings))
	for _, ci := range p.Crossings {
		c := w.Crossings[ci]
		var v float64
		if horiz {
			v = float64(c.PortalA.Y - c.PortalB.Y)
		} else {
			v = float64(c.PortalA.X - c.PortalB.X)
		}
		sum += v
		n++
		vals = append(vals, v)
	}
	mean := int(math.Round(sum / n))
	var spread float64
	for _, v := range vals {
		d := math.Abs(v - float64(mean))
		if d > spread {
			spread = d
		}
	}
	return mean, spread
}

func abutAxial(da, db DrawnBox, sideA Side) (axial int, horiz bool, ok bool) {
	switch sideA {
	case East:
		return da.East + 1 - db.West, true, true
	case West:
		return -(db.East + 1 - da.West), true, true
	case North:
		return da.North + 1 - db.South, false, true
	case South:
		return -(db.North + 1 - da.South), false, true
	}
	return 0, false, false
}

func drawnPairOffset(w *World, p *Pair) (Pt, float64, string, bool) {
	if w.Maps[p.A] == nil || w.Maps[p.B] == nil {
		return p.Offset, 0, "missing map", false
	}
	da, okA := w.Drawn[p.A]
	db, okB := w.Drawn[p.B]
	if !okA || !okB {
		return p.Offset, 0, "no drawn edge", false
	}
	sideA, sideB, ok := pairFacing(w, p)
	if !ok {
		return p.Offset, 0, "side mismatch", false
	}
	axial, horiz, ok := abutAxial(da, db, sideA)
	if !ok {
		return p.Offset, 0, "unknown side", false
	}
	plane, spread := portalPlane(w, p, horiz)
	var off Pt
	if horiz {
		off = Pt{X: axial, Y: plane}
	} else {
		off = Pt{X: plane, Y: axial}
	}
	detail := fmt.Sprintf("%s/%s abut axial %d portal plane %d (spread %.1f) A %s B %s", sideA, sideB, axial, plane, spread, da, db)
	return off, spread, detail, true
}

// drawnSeamGap is the cells between the two furthest drawn edges after
// placement: 0 is an abut, >0 is a gap that could take a transition
// zone later, <0 is an authored-terrain overlap.
func drawnSeamGap(w *World, p *Pair) (int, Side, bool) {
	sideA, _, ok := pairFacing(w, p)
	if !ok {
		return 0, "", false
	}
	da, okA := w.Drawn[p.A]
	db, okB := w.Drawn[p.B]
	if !okA || !okB {
		return 0, sideA, false
	}
	pa, pb := w.Pos[p.A], w.Pos[p.B]
	switch sideA {
	case East:
		return (pb.X + db.West) - (pa.X + da.East + 1), sideA, true
	case West:
		return (pa.X + da.West) - (pb.X + db.East + 1), sideA, true
	case North:
		return (pb.Y + db.South) - (pa.Y + da.North + 1), sideA, true
	case South:
		return (pa.Y + da.South) - (pb.Y + db.North + 1), sideA, true
	}
	return 0, sideA, false
}

func bumpAxialOffset(p *Pair, side Side, delta int) {
	if p == nil || delta == 0 {
		return
	}
	switch side {
	case East:
		p.Offset.X += delta
	case West:
		p.Offset.X -= delta
	case North:
		p.Offset.Y += delta
	case South:
		p.Offset.Y -= delta
	}
}

func (w *World) applyDrawnEdgeTiling() {
	w.Tiling = "drawn_edge"
	if w.Drawn == nil {
		w.Drawn = detectAllDrawn(w.Maps)
	}
	w.DrawnPairs = nil
	for _, p := range w.Pairs {
		if p.Link != "" && len(p.Crossings) == 0 {
			continue
		}
		if len(p.Crossings) == 0 {
			continue
		}
		portal := p.Offset
		off, spread, detail, ok := drawnPairOffset(w, p)
		if !ok {
			w.DrawnPairs = append(w.DrawnPairs, DrawnPair{A: p.A, B: p.B, Offset: p.Offset, Portal: portal, Detail: detail})
			continue
		}
		p.Offset = off
		for _, ci := range p.Crossings {
			w.Crossings[ci].Offset = off
		}
		sideA, _, _ := pairFacing(w, p)
		w.DrawnPairs = append(w.DrawnPairs, DrawnPair{A: p.A, B: p.B, SideA: sideA, Offset: off, Portal: portal, AxisSpread: spread, Detail: detail})
	}
}

// solveDrawn places maps so east-west portals share a Y row, north-south
// portals share an X column, and authored terrain never overlaps. A loop
// that cannot abut every drawn edge opens a gap instead; those gaps are
// left empty for a later transition zone, which is not generated here.
func (w *World) solveDrawn(anchor string) {
	// Place on a spanning tree using each pair's drawn-edge offset (abut
	// plus portal plane). A longest-path pack over all no-overlap
	// inequalities inflates loop shortcuts into multi-thousand-cell
	// "gaps" that are not local transitions. Tree edges abut; loop
	// edges are measured afterwards and reported as residuals.
	for _, p := range w.Pairs {
		p.TreeEdge = false
		p.LoopError = 0
	}
	adj := map[string][]int{}
	for i, p := range w.Pairs {
		adj[p.A] = append(adj[p.A], i)
		adj[p.B] = append(adj[p.B], i)
	}
	nodes := sortedKeys(adj)
	w.Pos = map[string]Pt{}
	visited := map[string]bool{}
	var comps [][]string
	// Tree edges are picked by rank, then discovery order: seams that touch a
	// town come first (towns are never edited or extended, so a loop residual
	// left on one can only be closed by the field's extension and breaks the
	// walk), the rest keep the breadth-first order.
	rank := func(p *Pair) int {
		for _, n := range []string{p.A, p.B} {
			if m := w.Maps[n]; m != nil && m.Class == "town" {
				return 0
			}
		}
		return 1
	}
	type fedge struct{ pi, rank, seq int }
	walk := func(root string) {
		comp := []string{root}
		visited[root] = true
		w.Pos[root] = Pt{}
		var front []fedge
		seq := 0
		push := func(n string) {
			for _, pi := range adj[n] {
				front = append(front, fedge{pi: pi, rank: rank(w.Pairs[pi]), seq: seq})
				seq++
			}
		}
		push(root)
		for len(front) > 0 {
			bi := 0
			for i, f := range front {
				if f.rank < front[bi].rank || (f.rank == front[bi].rank && f.seq < front[bi].seq) {
					bi = i
				}
			}
			f := front[bi]
			front = append(front[:bi], front[bi+1:]...)
			p := w.Pairs[f.pi]
			var n, o string
			var d Pt
			switch {
			case visited[p.A] && !visited[p.B]:
				n, o, d = p.A, p.B, p.Offset
			case visited[p.B] && !visited[p.A]:
				n, o, d = p.B, p.A, Pt{-p.Offset.X, -p.Offset.Y}
			default:
				continue
			}
			visited[o] = true
			p.TreeEdge = true
			w.Pos[o] = w.Pos[n].Add(d)
			comp = append(comp, o)
			push(o)
		}
		sort.Strings(comp)
		comps = append(comps, comp)
	}
	var roots []string
	if _, ok := adj[anchor]; ok {
		roots = append(roots, anchor)
		walk(anchor)
	}
	for _, n := range nodes {
		if !visited[n] {
			roots = append(roots, n)
			walk(n)
		}
	}
	if os.Getenv("SEAMLESS_TREE_OPT") != "off" {
		w.optimizeDrawnTree(roots)
	}
	sort.SliceStable(comps, func(i, j int) bool { return len(comps[i]) > len(comps[j]) })
	w.Components = comps
	if w.Component == nil {
		w.Component = map[string]int{}
	}
	for i, c := range comps {
		for _, n := range c {
			w.Component[n] = i
		}
	}
	for _, p := range w.Pairs {
		got := w.Pos[p.B].Sub(w.Pos[p.A])
		p.Residual = dist(got, p.Offset)
		if !p.TreeEdge {
			p.LoopError = p.Residual
		}
		for _, ci := range p.Crossings {
			w.Crossings[ci].Residual = dist(got, w.Crossings[ci].Offset)
		}
	}
	hideDrawnPadding(w)
}

func portalAxisErr(w *World, p *Pair, side Side) float64 {
	if len(p.Crossings) == 0 {
		return 0
	}
	var max float64
	for _, ci := range p.Crossings {
		c := w.Crossings[ci]
		wa := w.Pos[c.A].Add(c.PortalA)
		wb := w.Pos[c.B].Add(c.PortalB)
		var d float64
		if side == East || side == West {
			d = math.Abs(float64(wa.Y - wb.Y))
		} else {
			d = math.Abs(float64(wa.X - wb.X))
		}
		if d > max {
			max = d
		}
	}
	return max
}

func (w *World) measureDrawnSeams() {
	if w.Tiling != "drawn_edge" {
		return
	}
	by := map[[2]string]int{}
	for i, dp := range w.DrawnPairs {
		by[pairKey(dp.A, dp.B)] = i
	}
	conflicts := []DrawnConflict{}
	for _, p := range w.Pairs {
		g, side, ok := drawnSeamGap(w, p)
		if !ok {
			continue
		}
		ax := portalAxisErr(w, p, side)
		trans := 0
		if g > 0 && g <= drawnTransMax {
			trans = g
		}
		k := pairKey(p.A, p.B)
		if i, seen := by[k]; seen {
			w.DrawnPairs[i].Offset = p.Offset
			w.DrawnPairs[i].Gap = g
			w.DrawnPairs[i].AxisErr = ax
			w.DrawnPairs[i].Transition = trans
			w.DrawnPairs[i].Loop = !p.TreeEdge
			w.DrawnPairs[i].Detail = fmt.Sprintf("%s gap %d axis-err %.1f", w.DrawnPairs[i].Detail, g, ax)
		} else {
			w.DrawnPairs = append(w.DrawnPairs, DrawnPair{A: p.A, B: p.B, SideA: side, Offset: p.Offset, Gap: g, AxisErr: ax, Transition: trans, Loop: !p.TreeEdge, Detail: fmt.Sprintf("gap %d", g)})
			by[k] = len(w.DrawnPairs) - 1
		}
		if g < 0 {
			conflicts = append(conflicts, DrawnConflict{A: p.A, B: p.B, Kind: "drawn overlap", Residual: float64(-g), Detail: fmt.Sprintf("%s authored edges overlap by %d cells", side, -g)})
		}
		if g > drawnTransMax {
			kind := "loop residual"
			if p.TreeEdge {
				kind = "large gap"
			}
			conflicts = append(conflicts, DrawnConflict{A: p.A, B: p.B, Kind: kind, Residual: float64(g), Detail: fmt.Sprintf("%s drawn edges are %d cells apart (not a local transition; the map graph does not close at the abut distance)", side, g)})
		}
		if ax > 1 {
			conflicts = append(conflicts, DrawnConflict{A: p.A, B: p.B, Kind: "portal axis", Residual: ax, Detail: fmt.Sprintf("%s portals miss the shared plane by %.1f cells (loop or disagreeing portal rows/columns)", side, ax)})
		}
		if i, seen := by[k]; seen && w.DrawnPairs[i].AxisSpread > 1 {
			conflicts = append(conflicts, DrawnConflict{A: p.A, B: p.B, Kind: "portal spread", Residual: w.DrawnPairs[i].AxisSpread, Detail: fmt.Sprintf("matched portals between the same maps disagree on the shared plane by %.1f cells", w.DrawnPairs[i].AxisSpread)})
		}
	}
	sort.Slice(conflicts, func(i, j int) bool {
		if conflicts[i].Residual != conflicts[j].Residual {
			return conflicts[i].Residual > conflicts[j].Residual
		}
		if conflicts[i].A != conflicts[j].A {
			return conflicts[i].A < conflicts[j].A
		}
		return conflicts[i].B < conflicts[j].B
	})
	w.DrawnConflicts = conflicts
}

func (w *World) measurePortalGaps() {
	w.PortalGaps = nil
	for _, c := range w.Crossings {
		wa := w.Pos[c.A].Add(c.PortalA)
		wb := w.Pos[c.B].Add(c.PortalB)
		d := dist(wa, wb)
		c.PortalGap = d
		err := wb.Sub(wa)
		ax, lat := err.X, err.Y
		if c.SideA == North || c.SideA == South {
			ax, lat = err.Y, err.X
		}
		w.PortalGaps = append(w.PortalGaps, PortalGap{
			A: c.A, B: c.B, WarpA: c.WarpA, WarpB: c.WarpB, SideA: c.SideA,
			PortalA: c.PortalA, PortalB: c.PortalB, WorldA: wa, WorldB: wb,
			Dist: d, Axial: ax, Lateral: lat,
		})
	}
	sort.Slice(w.PortalGaps, func(i, j int) bool {
		if w.PortalGaps[i].Dist != w.PortalGaps[j].Dist {
			return w.PortalGaps[i].Dist > w.PortalGaps[j].Dist
		}
		if w.PortalGaps[i].A != w.PortalGaps[j].A {
			return w.PortalGaps[i].A < w.PortalGaps[j].A
		}
		return w.PortalGaps[i].B < w.PortalGaps[j].B
	})
}

func (w *World) drawnReport() *DrawnReport {
	r := &DrawnReport{Scheme: w.Tiling, Definition: drawnDefinition, Gaps: w.PortalGaps, Pairs: w.DrawnPairs, Conflicts: w.DrawnConflicts}
	if r.Scheme == "" {
		r.Scheme = "portal"
	}
	for _, p := range r.Pairs {
		if p.Transition > 0 {
			r.Transitions++
			r.TransitionCells += p.Transition
		}
		if p.Gap < 0 {
			r.OverlapsLeft++
		}
	}
	for _, n := range sortedKeys(w.Drawn) {
		d := w.Drawn[n]
		m := w.Maps[n]
		if m == nil {
			continue
		}
		r.Maps = append(r.Maps, DrawnMap{Name: n, W: m.W, H: m.H, Drawn: d, DrawnW: d.East - d.West + 1, DrawnH: d.North - d.South + 1})
		if d.PadW > 0 || d.PadE > 0 || d.PadS > 0 || d.PadN > 0 {
			r.PadMaps++
		}
	}
	var sum float64
	for _, g := range r.Gaps {
		sum += g.Dist
		if g.Dist > r.GapMax {
			r.GapMax = g.Dist
		}
		if g.Dist > 10 {
			r.GapOver10++
		}
	}
	if len(r.Gaps) > 0 {
		r.GapMean = sum / float64(len(r.Gaps))
	}
	return r
}

func (r *DrawnReport) markdown() string {
	if r == nil {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "### Tiling (%s)\n\n", r.Scheme)
	b.WriteString(r.Definition + "\n\n")
	fmt.Fprintf(&b, "Detected authored rectangles on %d maps; %d have some GAT padding on at least one side. Matched portal pairs: %d. Mean portal-to-counterpart distance %.2f cells, max %.2f, %d pairs more than 10 cells apart. Drawn-edge seams that would need a later transition zone: %d (total %d cells of gap). Authored overlaps left after relax: %d. Loop/axis conflicts: %d.\n\n",
		len(r.Maps), r.PadMaps, len(r.Gaps), r.GapMean, r.GapMax, r.GapOver10, r.Transitions, r.TransitionCells, r.OverlapsLeft, len(r.Conflicts))
	if r.Scheme == "drawn_edge" && len(r.Pairs) > 0 {
		b.WriteString("Neighbour placement. Gap is the space between furthest drawn edges (0 = abut). Transition cells are that gap; zones are not generated in this run. Axis err is how far a portal pair missed the shared row or column.\n\n")
		b.WriteString("| A | B | side | offset | portal offset | gap | trans | axis err | loop | notes |\n|---|---|---|---|---|---|---|---|---|---|\n")
		for _, p := range r.Pairs {
			loop := ""
			if p.Loop {
				loop = "yes"
			}
			fmt.Fprintf(&b, "| %s | %s | %s | (%d,%d) | (%d,%d) | %d | %d | %.1f | %s | %s |\n", p.A, p.B, p.SideA, p.Offset.X, p.Offset.Y, p.Portal.X, p.Portal.Y, p.Gap, p.Transition, p.AxisErr, loop, p.Detail)
		}
		b.WriteString("\n")
	}
	if len(r.Conflicts) > 0 {
		b.WriteString("Placement conflicts (map-graph loops that cannot satisfy every portal-axis or no-overlap constraint):\n\n")
		b.WriteString("| A | B | kind | residual | detail |\n|---|---|---|---|---|\n")
		for _, c := range r.Conflicts {
			fmt.Fprintf(&b, "| %s | %s | %s | %.1f | %s |\n", c.A, c.B, c.Kind, c.Residual, c.Detail)
		}
		b.WriteString("\n")
	}
	if len(r.Gaps) > 0 {
		b.WriteString("Portal pair mismatch (world cell of each portal; the walk from one to its counterpart):\n\n")
		b.WriteString("| A | B | side | world A | world B | dist | axial | lateral |\n|---|---|---|---|---|---|---|---|\n")
		n := len(r.Gaps)
		if n > 40 {
			n = 40
		}
		for _, g := range r.Gaps[:n] {
			fmt.Fprintf(&b, "| %s | %s | %s | (%d,%d) | (%d,%d) | %.1f | %d | %d |\n", g.A, g.B, g.SideA, g.WorldA.X, g.WorldA.Y, g.WorldB.X, g.WorldB.Y, g.Dist, g.Axial, g.Lateral)
		}
		if len(r.Gaps) > n {
			fmt.Fprintf(&b, "\n…and %d more pairs.\n", len(r.Gaps)-n)
		}
		b.WriteString("\n")
	}
	// padding summary, maps with the deepest pads first
	type padRow struct {
		name string
		d    DrawnBox
	}
	var pads []padRow
	for _, m := range r.Maps {
		if m.Drawn.PadW+m.Drawn.PadE+m.Drawn.PadS+m.Drawn.PadN > 0 {
			pads = append(pads, padRow{m.Name, m.Drawn})
		}
	}
	sort.Slice(pads, func(i, j int) bool {
		si := pads[i].d.PadW + pads[i].d.PadE + pads[i].d.PadS + pads[i].d.PadN
		sj := pads[j].d.PadW + pads[j].d.PadE + pads[j].d.PadS + pads[j].d.PadN
		if si != sj {
			return si > sj
		}
		return pads[i].name < pads[j].name
	})
	if len(pads) > 0 {
		b.WriteString("Furthest drawn edges (maps with GAT padding, deepest first):\n\n")
		b.WriteString("| map | drawn box | pad W/E/S/N |\n|---|---|---|\n")
		n := len(pads)
		if n > 30 {
			n = 30
		}
		for _, p := range pads[:n] {
			fmt.Fprintf(&b, "| %s | %s | %d/%d/%d/%d |\n", p.name, p.d, p.d.PadW, p.d.PadE, p.d.PadS, p.d.PadN)
		}
		if len(pads) > n {
			fmt.Fprintf(&b, "\n…and %d more maps with padding.\n", len(pads)-n)
		}
		b.WriteString("\n")
	}
	return b.String()
}

func resolveTiling(s string) (string, error) {
	switch strings.TrimSpace(s) {
	case "", "portal":
		return "portal", nil
	case "drawn_edge":
		return "drawn_edge", nil
	default:
		return "", fmt.Errorf("tiling %q: want portal or drawn_edge", s)
	}
}

// hideDrawnPadding hides the flat unwalkable rim outside each map's
// furthest drawn edge so those void cells are not meshed as a strip in
// the neighbour's overlap (or as a halo when maps merely abut).
func hideDrawnPadding(w *World) int {
	if w == nil || w.Tiling != "drawn_edge" {
		return 0
	}
	if w.Drawn == nil {
		w.Drawn = detectAllDrawn(w.Maps)
	}
	n := 0
	for name, m := range w.Maps {
		d, ok := w.Drawn[name]
		if !ok || m == nil || m.Walk == nil {
			continue
		}
		if m.Hidden == nil {
			m.Hidden = map[int]bool{}
		}
		for y := 0; y < m.H; y++ {
			for x := 0; x < m.W; x++ {
				if x < d.West || x > d.East || y < d.South || y > d.North {
					i := y*m.W + x
					if !m.Hidden[i] {
						m.Hidden[i] = true
						n++
					}
				}
			}
		}
	}
	return n
}

// abutVoidCells counts world cells between two drawn edges that no map
// covers with an unhidden authored cell. Zero means the edges share a
// boundary with no void strip.
func abutVoidCells(w *World, p *Pair) int {
	g, side, ok := drawnSeamGap(w, p)
	if !ok {
		return -1
	}
	if g <= 0 {
		return 0
	}
	r, ok := gapRectWorld(w, p, side, g)
	if !ok {
		return g
	}
	void := 0
	for y := r.Y0; y <= r.Y1; y++ {
		for x := r.X0; x <= r.X1; x++ {
			covered := false
			for n, pos := range w.Pos {
				m := w.Maps[n]
				if m == nil || m.Walk == nil {
					continue
				}
				lx, ly := x-pos.X, y-pos.Y
				if lx < 0 || ly < 0 || lx >= m.W || ly >= m.H {
					continue
				}
				if m.Hidden[ly*m.W+lx] {
					continue
				}
				covered = true
				break
			}
			if !covered {
				void++
			}
		}
	}
	return void
}

// drawnLoopCost is what one loop edge (a pair outside the spanning tree)
// costs where the tree left it: authored terrain overlapping is worst, a gap
// the extension rules cannot close (over drawnTransMax) next, a closable gap
// is cheap, and a seam on a town or vanilla map weighs 30x because those are
// never edited or extended.
func (w *World) drawnLoopCost(p *Pair) float64 {
	got := w.Pos[p.B].Sub(w.Pos[p.A])
	res := dist(got, p.Offset)
	if res < 0.5 {
		return 0
	}
	mult := 1.0
	for _, n := range []string{p.A, p.B} {
		if m := w.Maps[n]; m != nil && (m.Class == "town" || m.Vanilla) {
			mult = 30
		}
	}
	if len(p.Crossings) == 0 {
		return 3 * res * mult
	}
	g, side, ok := drawnSeamGap(w, p)
	cost := res
	if ok {
		switch {
		case g < 0:
			o := float64(-g)
			cost = 2*o + 2*math.Max(0, o-60)
		case g > drawnTransMax:
			cost = float64(g)
		default:
			cost = 0.3 * float64(g)
		}
		cost += 4 * portalAxisErr(w, p, side)
	}
	return cost * mult
}

// optimizeDrawnTree swaps spanning-tree edges for loop edges while that
// lowers the summed drawnLoopCost. The initial tree decides where each map
// loop's closure error lands; moving it to another seam of the same loop can
// turn an authored-terrain overlap into a gap an extension can fill, or move
// it off a town. roots is one start map per component.
func (w *World) optimizeDrawnTree(roots []string) {
	np := len(w.Pairs)
	place := func() {
		for k := range w.Pos {
			delete(w.Pos, k)
		}
		tadj := map[string][]int{}
		for i, p := range w.Pairs {
			if p.TreeEdge {
				tadj[p.A] = append(tadj[p.A], i)
				tadj[p.B] = append(tadj[p.B], i)
			}
		}
		for _, r := range roots {
			if _, seen := w.Pos[r]; seen {
				continue
			}
			w.Pos[r] = Pt{}
			q := []string{r}
			for len(q) > 0 {
				n := q[0]
				q = q[1:]
				for _, pi := range tadj[n] {
					p := w.Pairs[pi]
					o, d := p.B, p.Offset
					if n == p.B {
						o, d = p.A, Pt{-p.Offset.X, -p.Offset.Y}
					}
					if _, seen := w.Pos[o]; seen {
						continue
					}
					w.Pos[o] = w.Pos[n].Add(d)
					q = append(q, o)
				}
			}
		}
	}
	cost := func() float64 {
		c := 0.0
		for _, p := range w.Pairs {
			if !p.TreeEdge {
				c += w.drawnLoopCost(p)
			}
		}
		return c
	}
	// the closure error already sitting on seams next to a protected map
	// (carve_region joins, walked with A*) may not grow
	prot := func() float64 {
		c := 0.0
		for _, p := range w.Pairs {
			if w.Protect[p.A] || w.Protect[p.B] {
				c += dist(w.Pos[p.B].Sub(w.Pos[p.A]), p.Offset)
			}
		}
		return c
	}
	// tree path between a and b as pair indices
	path := func(a, b string) []int {
		tadj := map[string][]int{}
		for i, p := range w.Pairs {
			if p.TreeEdge {
				tadj[p.A] = append(tadj[p.A], i)
				tadj[p.B] = append(tadj[p.B], i)
			}
		}
		prev := map[string]int{a: -1}
		q := []string{a}
		for len(q) > 0 && prev[b] == 0 {
			n := q[0]
			q = q[1:]
			for _, pi := range tadj[n] {
				p := w.Pairs[pi]
				o := p.B
				if n == p.B {
					o = p.A
				}
				if _, seen := prev[o]; seen {
					continue
				}
				prev[o] = pi
				q = append(q, o)
			}
		}
		if _, ok := prev[b]; !ok {
			return nil
		}
		var out []int
		for n := b; n != a; {
			pi := prev[n]
			out = append(out, pi)
			if w.Pairs[pi].A == n {
				n = w.Pairs[pi].B
			} else {
				n = w.Pairs[pi].A
			}
		}
		return out
	}
	place()
	cur, curProt := cost(), prot()
	for pass := 0; pass < 6; pass++ {
		improved := false
		for e := 0; e < np; e++ {
			pe := w.Pairs[e]
			if pe.TreeEdge || !w.drawnBigOverlap(pe) {
				continue
			}
			cyc := path(pe.A, pe.B)
			best, bestF := cur-1e-6, -1
			for _, f := range cyc {
				w.Pairs[f].TreeEdge, pe.TreeEdge = false, true
				place()
				if c := cost(); c < best && prot() <= curProt+1e-6 {
					best, bestF = c, f
				}
				w.Pairs[f].TreeEdge, pe.TreeEdge = true, false
			}
			if bestF >= 0 {
				w.Pairs[bestF].TreeEdge, pe.TreeEdge = false, true
				cur = best
				improved = true
			}
			place()
			curProt = prot()
		}
		if !improved {
			break
		}
	}
	place()
}

// drawnBigOverlap marks the loop edges the tree search works on: authored
// terrain overlapping by more than drawnOverlapMax cells.
func (w *World) drawnBigOverlap(p *Pair) bool {
	if len(p.Crossings) == 0 {
		return false
	}
	g, _, ok := drawnSeamGap(w, p)
	return ok && -g > drawnOverlapMax
}
