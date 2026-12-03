package main

import (
	"fmt"
	"math"
	"strings"
)

// GapFill is what we did with one drawn-edge gap: extend a neighbour
// into it, generate a transition strip, or leave it (loop residual).
type GapFill struct {
	A      string   `json:"a"`
	B      string   `json:"b"`
	Side   Side     `json:"side"`
	Gap    int      `json:"gap"`
	Kind   string   `json:"kind"` // extend, transition, skipped
	Maps   []string `json:"maps,omitempty"`
	DepthA int      `json:"depth_a,omitempty"`
	DepthB int      `json:"depth_b,omitempty"`
	Cells  int      `json:"cells,omitempty"`
	Why    string   `json:"why,omitempty"`
}

// GapFillReport is the per-seam extension / transition section of the plan.
type GapFillReport struct {
	Extended    int            `json:"extended"`
	Transitions int            `json:"transitions"`
	Skipped     int            `json:"skipped"`
	Seams       []GapFill      `json:"seams"`
	NewMaps     []NewMapResult `json:"new_maps,omitempty"`
}

func (r GapFillReport) summary() string {
	return fmt.Sprintf("%d seams extended, %d transition zones, %d left as loop residuals or blocked", r.Extended, r.Transitions, r.Skipped)
}

func (r GapFillReport) markdown() string {
	var b strings.Builder
	b.WriteString("## Drawn-edge gaps (t478u)\n\n" + r.summary() + "\n\n")
	b.WriteString("A drawn-edge gap is filled by extending the neighbouring map(s) when that works: the side with more coherent edge content (walkable entrance, cliffs, water, relief) takes the full width, or both sides meet in the middle. A generated transition zone is used only when an extension cannot work (conflicting biomes, a loop residual too large to grow into, or a third map in the way). Cities and vanilla maps are never grown.\n\n")
	b.WriteString("| A | B | gap | action | maps | cells | why |\n|---|---|---|---|---|---|---|\n")
	for _, s := range r.Seams {
		b.WriteString(fmt.Sprintf("| %s | %s | %d | %s | %s | %d | %s |\n", s.A, s.B, s.Gap, s.Kind, strings.Join(s.Maps, ", "), s.Cells, s.Why))
	}
	return b.String()
}

const extendSlope = 2.0 // cells of height per cell of run, matching smoothMaxStep
const extendCorridor = 8

// applyDrawnGaps fills every local drawn-edge gap, preferring a map
// extension over a generated transition. isNew is updated for any new strip.
func applyDrawnGaps(w *World, z map[string]float64, isNew map[string]bool) GapFillReport {
	rep := GapFillReport{}
	if w == nil || w.Tiling != "drawn_edge" {
		return rep
	}
	if w.Drawn == nil {
		w.Drawn = detectAllDrawn(w.Maps)
	}
	if len(w.DrawnPairs) == 0 {
		w.measureDrawnSeams()
	}
	pendingGapMaps = nil
	seen := map[[2]string]bool{}
	for _, p := range w.Pairs {
		g, side, ok := drawnSeamGap(w, p)
		if !ok || g <= 0 {
			continue
		}
		k := pairKey(p.A, p.B)
		if seen[k] {
			continue
		}
		if w.OnlyGaps != nil && !w.OnlyGaps[k] {
			continue
		}
		if w.PortalPairs[k] {
			continue // t525u: a portal-only pair gets no extension, transition or strip
		}
		seen[k] = true
		gf := fillOneDrawnGap(w, z, isNew, p, side, g)
		rep.Seams = append(rep.Seams, gf)
		switch gf.Kind {
		case "extend":
			rep.Extended++
		case "transition":
			rep.Transitions++
		default:
			rep.Skipped++
		}
	}
	// t493u: forced extensions between maps with no portal pair (or whose
	// pair has no single facing side) still grow over their drawn gap
	for _, k := range sortedPairKeys(forcedKeys(w)) {
		if seen[k] {
			continue
		}
		parent := w.ForceExtend[k]
		to := k[0]
		if to == parent {
			to = k[1]
		}
		ba, okA := drawnWorld(w, parent)
		bb, okB := drawnWorld(w, to)
		if !okA || !okB {
			continue
		}
		sd, g, lat := facing(ba, bb, "")
		if g <= 0 || lat < 10 {
			continue
		}
		seen[k] = true
		gf := fillOneDrawnGap(w, z, isNew, &Pair{A: parent, B: to}, Side(sd), g)
		rep.Seams = append(rep.Seams, gf)
		switch gf.Kind {
		case "extend":
			rep.Extended++
		case "transition":
			rep.Transitions++
		default:
			rep.Skipped++
		}
	}
	rep.NewMaps = append(rep.NewMaps, pendingGapMaps...)
	pendingGapMaps = nil
	return rep
}

func forcedKeys(w *World) map[[2]string]bool {
	out := map[[2]string]bool{}
	for k := range w.ForceExtend {
		out[k] = true
	}
	return out
}

func fillOneDrawnGap(w *World, z map[string]float64, isNew map[string]bool, p *Pair, side Side, gap int) GapFill {
	gf := GapFill{A: p.A, B: p.B, Side: side, Gap: gap}
	rect, ok := gapRectWorld(w, p, side, gap)
	if !ok {
		gf.Kind, gf.Why = "skipped", "no overlapping drawn edges to grow between"
		return gf
	}
	// t493u: the plan says which map grows over this gap
	if parent, forced := w.ForceExtend[pairKey(p.A, p.B)]; forced && canExtend(w, parent) {
		ps := side
		if parent == p.B {
			ps = opposite(side)
		}
		if n, c := placeExtension(w, z, isNew, p, parent, ps, gap, rect); c > 0 {
			gf.Maps, gf.Kind, gf.Cells = append(gf.Maps, n), "extend", c
			if parent == p.A {
				gf.DepthA = gap
			} else {
				gf.DepthB = gap
			}
			gf.Why = fmt.Sprintf("%s extends the full %d-cell gap (plan extend_gaps)", parent, gap)
			return gf
		}
	}
	if third := gapBlockedBy(w, p.A, p.B, rect); third != "" {
		gf.Kind, gf.Why = "transition", "a third map ("+third+") already occupies the gap"
		if gap > drawnTransMax {
			gf.Kind, gf.Why = "skipped", "loop residual, and "+third+" occupies the gap"
			return gf
		}
		return placeTransition(w, z, isNew, p, side, gap, rect, gf)
	}
	canA := canExtend(w, p.A)
	canB := canExtend(w, p.B)
	if gap > drawnTransMax {
		gf.Kind, gf.Why = "skipped", fmt.Sprintf("loop residual of %d cells is too large for a local extension or transition", gap)
		return gf
	}
	hA := edgeHeight(w.Maps[p.A], side, z[p.A])
	hB := edgeHeight(w.Maps[p.B], opposite(side), z[p.B])
	// the floors where the two actually face each other beat the means of
	// their whole edges (a levelled map meets each neighbour on its own
	// ramp, t485u)
	if fa, fb, _, ok := seamFloors(w, z, p.A, p.B); ok {
		hA, hB = fa, fb
	}
	if gap > 0 && math.Abs(hA-hB)/float64(gap) > extendSlope {
		gf.Kind, gf.Why = "transition", fmt.Sprintf("height jump %.1f over %d cells exceeds the slope limit", math.Abs(hA-hB), gap)
		return placeTransition(w, z, isNew, p, side, gap, rect, gf)
	}
	if biomeConflict(w, z, p.A, p.B, side) && !canA && !canB {
		gf.Kind, gf.Why = "transition", "conflicting biomes and neither map can be extended"
		return placeTransition(w, z, isNew, p, side, gap, rect, gf)
	}
	if biomeConflict(w, z, p.A, p.B, side) {
		gf.Kind, gf.Why = "transition", "conflicting edge content (water vs high relief) would not continue cleanly"
		return placeTransition(w, z, isNew, p, side, gap, rect, gf)
	}
	if !canA && !canB {
		gf.Kind, gf.Why = "transition", "both sides are cities or vanilla maps and cannot grow"
		return placeTransition(w, z, isNew, p, side, gap, rect, gf)
	}
	sA, sB := edgeCoherence(w, z, p.A, side), edgeCoherence(w, z, p.B, opposite(side))
	if !canA {
		sA = -1
	}
	if !canB {
		sB = -1
	}
	dA, dB := 0, 0
	switch {
	case canA && !canB:
		dA = gap
	case canB && !canA:
		dB = gap
	case sA >= sB*1.5 && sA > 0:
		dA = gap
	case sB >= sA*1.5 && sB > 0:
		dB = gap
	default:
		dA = gap / 2
		dB = gap - dA
	}
	cells := 0
	if dA > 0 {
		n, c := placeExtension(w, z, isNew, p, p.A, side, dA, rect)
		if n != "" {
			gf.Maps = append(gf.Maps, n)
			gf.DepthA = dA
			cells += c
		}
	}
	if dB > 0 {
		n, c := placeExtension(w, z, isNew, p, p.B, opposite(side), dB, rect)
		if n != "" {
			gf.Maps = append(gf.Maps, n)
			gf.DepthB = dB
			cells += c
		}
	}
	if cells == 0 {
		gf.Kind, gf.Why = "transition", "extension produced no cells; falling back to a transition strip"
		return placeTransition(w, z, isNew, p, side, gap, rect, gf)
	}
	gf.Kind, gf.Cells = "extend", cells
	if dA > 0 && dB == 0 {
		gf.Why = fmt.Sprintf("%s extends the full %d-cell gap (coherence %.0f vs %.0f)", p.A, gap, sA, sB)
	} else if dB > 0 && dA == 0 {
		gf.Why = fmt.Sprintf("%s extends the full %d-cell gap (coherence %.0f vs %.0f)", p.B, gap, sB, sA)
	} else {
		gf.Why = fmt.Sprintf("%s grows %d cells, %s grows %d cells, meeting in the middle", p.A, dA, p.B, dB)
	}
	return gf
}

func canExtend(w *World, n string) bool {
	m := w.Maps[n]
	return m != nil && m.Walk != nil && !fixedTerrain(m) && !m.Vanilla
}

func biomeConflict(w *World, z map[string]float64, a, b string, side Side) bool {
	// a lake face against a dry face is a conflicting biome, even when
	// both happen to share a similar walkable height just inside the rim
	wa := edgeWaterFrac(w, a, side)
	wb := edgeWaterFrac(w, b, opposite(side))
	return math.Abs(wa-wb) > 0.8
}

func edgeWaterFrac(w *World, n string, side Side) float64 {
	m := w.Maps[n]
	if m == nil || m.Water == nil {
		return 0
	}
	wet, cnt := 0, 0
	lim := edgeLenOf(m, side)
	for i := 0; i < lim; i++ {
		x, y := drawnEdgeCell(w, n, side, i)
		if x < 0 {
			continue
		}
		cnt++
		if m.Water[y*m.W+x] != 0 {
			wet++
		}
	}
	if cnt == 0 {
		return 0
	}
	return float64(wet) / float64(cnt)
}

func edgeLenOf(m *MapInfo, side Side) int {
	if side == North || side == South {
		return m.W
	}
	return m.H
}

func drawnEdgeCell(w *World, n string, side Side, i int) (int, int) {
	m := w.Maps[n]
	if m == nil {
		return -1, -1
	}
	x, y := 0, 0
	d, ok := w.Drawn[n]
	switch side {
	case East:
		x, y = m.W-1, i
		if ok {
			x = d.East
		}
	case West:
		x, y = 0, i
		if ok {
			x = d.West
		}
	case North:
		x, y = i, m.H-1
		if ok {
			y = d.North
		}
	default:
		x, y = i, 0
		if ok {
			y = d.South
		}
	}
	if x < 0 || y < 0 || x >= m.W || y >= m.H {
		return -1, -1
	}
	return x, y
}

func edgeCoherence(w *World, z map[string]float64, n string, side Side) float64 {
	m := w.Maps[n]
	if m == nil || m.Walk == nil {
		return 0
	}
	s := 0.0
	lim := edgeLenOf(m, side)
	var hs []float64
	walk, cliff, water := 0, 0, 0
	for i := 0; i < lim; i++ {
		x, y := drawnEdgeCell(w, n, side, i)
		if x < 0 {
			continue
		}
		h := z[n] + float64(m.height(x, y))
		hs = append(hs, h)
		if m.walk(x, y) {
			walk++
		} else if reliefCliff(m, z[n], x, y) {
			cliff++
		}
		if m.Water != nil && m.Water[y*m.W+x] != 0 {
			water++
		}
	}
	s += float64(walk) + 1.5*float64(cliff) + float64(water)
	if len(hs) > 2 {
		s += math.Min(12, stddev(hs))
	}
	return s
}

func reliefCliff(m *MapInfo, z float64, x, y int) bool {
	if m.walk(x, y) {
		return false
	}
	h := z + float64(m.height(x, y))
	for _, d := range []Pt{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
		nx, ny := x+d.X, y+d.Y
		if !m.walk(nx, ny) {
			continue
		}
		if h-(z+float64(m.height(nx, ny))) >= 2 {
			return true
		}
	}
	return false
}

func stddev(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	var s float64
	for _, x := range v {
		s += x
	}
	mu := s / float64(len(v))
	var q float64
	for _, x := range v {
		d := x - mu
		q += d * d
	}
	return math.Sqrt(q / float64(len(v)))
}

func edgeCell(m *MapInfo, side Side, i int) (int, int) {
	switch side {
	case East:
		if i < 0 || i >= m.H {
			return -1, -1
		}
		return m.W - 1, i
	case West:
		if i < 0 || i >= m.H {
			return -1, -1
		}
		return 0, i
	case North:
		if i < 0 || i >= m.W {
			return -1, -1
		}
		return i, m.H - 1
	default:
		if i < 0 || i >= m.W {
			return -1, -1
		}
		return i, 0
	}
}

func gapRectWorld(w *World, p *Pair, side Side, gap int) (Rect, bool) {
	da, db := w.Drawn[p.A], w.Drawn[p.B]
	pa, pb := w.Pos[p.A], w.Pos[p.B]
	var x0, x1, y0, y1 int
	switch side {
	case East:
		x0 = pa.X + da.East + 1
		x1 = x0 + gap - 1
		y0 = max(pa.Y+da.South, pb.Y+db.South)
		y1 = min(pa.Y+da.North, pb.Y+db.North)
	case West:
		x1 = pa.X + da.West - 1
		x0 = x1 - gap + 1
		y0 = max(pa.Y+da.South, pb.Y+db.South)
		y1 = min(pa.Y+da.North, pb.Y+db.North)
	case North:
		y0 = pa.Y + da.North + 1
		y1 = y0 + gap - 1
		x0 = max(pa.X+da.West, pb.X+db.West)
		x1 = min(pa.X+da.East, pb.X+db.East)
	case South:
		y1 = pa.Y + da.South - 1
		y0 = y1 - gap + 1
		x0 = max(pa.X+da.West, pb.X+db.West)
		x1 = min(pa.X+da.East, pb.X+db.East)
	}
	if x1 < x0 || y1 < y0 {
		return Rect{}, false
	}
	return Rect{x0, y0, x1, y1}, true
}

func gapBlockedBy(w *World, a, b string, r Rect) string {
	for n, p := range w.Pos {
		if n == a || n == b || w.Maps[n] == nil || w.Maps[n].Walk == nil {
			continue
		}
		if !sameComponent(w, a, n) {
			continue
		}
		m := w.Maps[n]
		o := Rect{p.X, p.Y, p.X + m.W - 1, p.Y + m.H - 1}
		if !r.Intersect(o).Empty() {
			return n
		}
	}
	return ""
}

func placeExtension(w *World, z map[string]float64, isNew map[string]bool, p *Pair, parent string, side Side, depth int, full Rect) (string, int) {
	if depth <= 0 {
		return "", 0
	}
	r := sliceFrom(full, side, depth)
	if r.Empty() {
		return "", 0
	}
	name := fmt.Sprintf("%s_ext_%s", parent, strings.ToLower(string(side)))
	if w.Maps[name] != nil {
		name = fmt.Sprintf("%s_ext_%s_%s", parent, strings.ToLower(string(side)), p.A)
		if name == parent+"_ext_"+strings.ToLower(string(side))+"_"+parent {
			name = fmt.Sprintf("%s_ext_%s_%s", parent, strings.ToLower(string(side)), p.B)
		}
	}
	nm := makeStrip(w, z, p, parent, side, r, full)
	if nm == nil {
		return "", 0
	}
	nm.Name = name
	if w.ProjectGaps[pairKey(p.A, p.B)] {
		if w.Projected == nil {
			w.Projected = map[string]bool{}
		}
		w.Projected[name] = true
		nm.Projected = true
	}
	ext := stripExtension(w.Maps[parent], side, depth, edgeLen(r, side))
	w.Maps[name] = nm
	w.Pos[name] = Pt{r.X0, r.Y0}
	if z != nil {
		z[name] = 0
	}
	if isNew != nil {
		isNew[name] = true
	}
	if w.Component != nil {
		w.Component[name] = w.Component[parent]
	}
	if w.Components != nil && w.Component != nil {
		ci := w.Component[parent]
		if ci >= 0 && ci < len(w.Components) {
			w.Components[ci] = append(w.Components[ci], name)
		}
	}
	if w.Z != nil {
		w.Z[name] = 0
	}
	appendNew := NewMapResult{Name: name, W: nm.W, H: nm.H, Origin: Pt{r.X0, r.Y0}, Near: parent, Side: string(side), Style: "extension", Extension: &ext}
	// the report is filled by the caller via registerNew; stash on the map Fill field? no.
	_ = appendNew
	registerGapMap(w, appendNew)
	return name, nm.W * nm.H
}

func placeTransition(w *World, z map[string]float64, isNew map[string]bool, p *Pair, side Side, gap int, r Rect, gf GapFill) GapFill {
	if r.Empty() || gap <= 0 {
		gf.Kind = "skipped"
		if gf.Why == "" {
			gf.Why = "empty gap"
		}
		return gf
	}
	name := fmt.Sprintf("trans_%s_%s", p.A, p.B)
	if w.Maps[name] != nil {
		name = fmt.Sprintf("trans_%s_%s_%s", p.A, p.B, strings.ToLower(string(side)))
	}
	// a transition still ramps both edges; it is not folded into either map
	nm := makeStrip(w, z, p, p.A, side, r, r)
	if nm == nil {
		gf.Kind = "skipped"
		gf.Why = "could not build a transition strip"
		return gf
	}
	nm.Name = name
	nm.Class = "fill"
	nm.Fill = &VoidFill{Name: name, Origin: Pt{r.X0, r.Y0}, W: nm.W, H: nm.H, Cells: nm.W * nm.H, Neighbours: []string{p.A, p.B}}
	w.Maps[name] = nm
	w.Pos[name] = Pt{r.X0, r.Y0}
	if z != nil {
		z[name] = 0
	}
	if isNew != nil {
		isNew[name] = true
	}
	if w.Component != nil {
		w.Component[name] = w.Component[p.A]
	}
	if w.Z != nil {
		w.Z[name] = 0
	}
	registerGapMap(w, NewMapResult{Name: name, W: nm.W, H: nm.H, Origin: Pt{r.X0, r.Y0}, Near: p.A, Far: p.B, Side: string(side), Style: "transition"})
	gf.Kind = "transition"
	gf.Maps = []string{name}
	gf.Cells = nm.W * nm.H
	return gf
}

// sliceFrom takes the strip of `depth` cells adjacent to the parent that
// looks into the gap along side (East = parent is west of the gap, etc.).
func sliceFrom(full Rect, side Side, depth int) Rect {
	r := full
	switch side {
	case East:
		r.X1 = r.X0 + depth - 1
	case West:
		r.X0 = r.X1 - depth + 1
	case North:
		r.Y1 = r.Y0 + depth - 1
	case South:
		r.Y0 = r.Y1 - depth + 1
	}
	if r.X1 < r.X0 || r.Y1 < r.Y0 {
		return Rect{}
	}
	return r
}

func edgeLen(r Rect, side Side) int {
	if side == East || side == West {
		return r.Y1 - r.Y0 + 1
	}
	return r.X1 - r.X0 + 1
}

func stripExtension(parent *MapInfo, side Side, grow, rows int) Extension {
	e := Extension{Map: parent.Name, Side: string(side), Grow: grow, OldW: parent.W, OldH: parent.H, NewW: parent.W, NewH: parent.H, Rows: rows}
	switch side {
	case East:
		e.NewW += grow
	case West:
		e.NewW += grow
		e.CoordShift = Pt{grow, 0}
	case North:
		e.NewH += grow
	default:
		e.NewH += grow
		e.CoordShift = Pt{0, grow}
	}
	e.MaxSize = e.NewW*e.NewH <= 512*512 && e.NewW <= 512 && e.NewH <= 512
	return e
}

// pendingGapMaps is filled during applyDrawnGaps and drained into the report.
var pendingGapMaps []NewMapResult

func registerGapMap(w *World, n NewMapResult) {
	pendingGapMaps = append(pendingGapMaps, n)
}

func makeStrip(w *World, z map[string]float64, p *Pair, parent string, side Side, r, full Rect) *MapInfo {
	ww, hh := r.X1-r.X0+1, r.Y1-r.Y0+1
	if ww <= 0 || hh <= 0 {
		return nil
	}
	nm := &MapInfo{Class: "field", W: ww, H: hh, HasGAT: true, Walk: make([]byte, ww*hh), Height: make([]float32, ww*hh), Water: make([]byte, ww*hh), Hidden: map[int]bool{}}
	pm := w.Maps[parent]
	if w.ProjectGaps[pairKey(p.A, p.B)] {
		return projectStrip(w, z, p, parent, side, r, full, nm)
	}
	omName := p.B
	if parent == p.B {
		omName = p.A
	}
	om := w.Maps[omName]
	pz, oz := z[parent], z[omName]
	// along-edge samples from both faces, then lerp + clamp slope
	horiz := side == East || side == West
	along := hh
	if !horiz {
		along = ww
	}
	type samp struct {
		h                  float64
		walk, water, cliff bool
	}
	src := make([]samp, along)
	dst := make([]samp, along)
	for i := 0; i < along; i++ {
		src[i] = sampleFacing(w, pm, w.Pos[parent], pz, side, r, i)
		if om != nil {
			dst[i] = sampleFacing(w, om, w.Pos[omName], oz, opposite(side), r, i)
		} else {
			dst[i] = src[i]
		}
	}
	for y := 0; y < hh; y++ {
		for x := 0; x < ww; x++ {
			i := y*ww + x
			var t float64
			var idx int
			wx, wy := r.X0+x, r.Y0+y
			span := max(1, full.X1-full.X0)
			switch side {
			case East:
				t, idx = float64(wx-full.X0)/float64(span), y
			case West:
				t, idx = float64(full.X1-wx)/float64(span), y
			case North:
				span = max(1, full.Y1-full.Y0)
				t, idx = float64(wy-full.Y0)/float64(span), x
			default:
				span = max(1, full.Y1-full.Y0)
				t, idx = float64(full.Y1-wy)/float64(span), x
			}
			if t < 0 {
				t = 0
			}
			if t > 1 {
				t = 1
			}
			if idx < 0 {
				idx = 0
			}
			if idx >= along {
				idx = along - 1
			}
			want := src[idx].h + t*(dst[idx].h-src[idx].h)
			// clamp step from the parent face
			maxStep := extendSlope * t * float64(max(ww, hh))
			if math.Abs(want-src[idx].h) > maxStep {
				if want > src[idx].h {
					want = src[idx].h + maxStep
				} else {
					want = src[idx].h - maxStep
				}
			}
			nm.Height[i] = float32(want) // world height; strip offset is 0
			walk := src[idx].walk || dst[idx].walk
			if src[idx].cliff && dst[idx].cliff {
				walk = false
			}
			if walk {
				nm.Walk[i] = 1
			}
			if src[idx].water && (t < 0.7 || dst[idx].water) {
				nm.Water[i] = 1
			}
			if src[idx].cliff && t < 0.85 {
				nm.Walk[i] = 0
				if nm.Height[i] < float32(src[idx].h) {
					nm.Height[i] = float32(src[idx].h)
				}
			}
		}
	}
	if pm != nil && pm.WaterLevel != nil {
		lvl := *pm.WaterLevel + pz
		nm.WaterLevel = &lvl
	}
	openCorridor(w, p, side, nm, r)
	sparseDecor(pm, nm, side)
	nm.Walkable = 0
	for _, v := range nm.Walk {
		if v != 0 {
			nm.Walkable++
		}
	}
	if nm.Walkable == 0 {
		// never leave a sealed strip: open a mid corridor
		mid := hh / 2
		if !horiz {
			mid = ww / 2
		}
		for x := 0; x < ww; x++ {
			for y := 0; y < hh; y++ {
				on := (horiz && abs(y-mid) <= extendCorridor/2) || (!horiz && abs(x-mid) <= extendCorridor/2)
				if on {
					nm.Walk[y*ww+x] = 1
					nm.Walkable++
				}
			}
		}
	}
	nm.BBox = Rect{0, 0, ww - 1, hh - 1}
	return nm
}

func sampleFacing(w *World, m *MapInfo, pos Pt, zoff float64, side Side, gap Rect, i int) struct {
	h                  float64
	walk, water, cliff bool
} {
	var out struct {
		h                  float64
		walk, water, cliff bool
	}
	if m == nil {
		return out
	}
	// world coordinate along the gap's lateral axis, sampled on the map's facing drawn/outer edge
	var wx, wy int
	// sample the furthest drawn edge (or the GAT rim if the box is missing)
	var d DrawnBox
	ok := false
	if w != nil {
		d, ok = w.Drawn[m.Name]
	}
	if side == East || side == West {
		wy = gap.Y0 + i
		if side == East {
			wx = pos.X + m.W - 1
			if ok {
				wx = pos.X + d.East
			}
		} else {
			wx = pos.X
			if ok {
				wx = pos.X + d.West
			}
		}
	} else {
		wx = gap.X0 + i
		if side == North {
			wy = pos.Y + m.H - 1
			if ok {
				wy = pos.Y + d.North
			}
		} else {
			wy = pos.Y
			if ok {
				wy = pos.Y + d.South
			}
		}
	}
	x, y := wx-pos.X, wy-pos.Y
	if x < 0 || y < 0 || x >= m.W || y >= m.H {
		// pick nearest cell on that edge
		x = min(max(x, 0), m.W-1)
		y = min(max(y, 0), m.H-1)
	}
	out.h = zoff + float64(m.height(x, y))
	out.walk = m.walk(x, y)
	if m.Water != nil && m.Water[y*m.W+x] != 0 {
		out.water = true
	}
	out.cliff = reliefCliff(m, zoff, x, y)
	return out
}

func openCorridor(w *World, p *Pair, side Side, nm *MapInfo, r Rect) {
	// walkable band along the shared portal axis (or mid-span if none)
	mids := []int{}
	horiz := side == East || side == West
	for _, ci := range p.Crossings {
		c := w.Crossings[ci]
		wa := w.Pos[c.A].Add(c.PortalA)
		wb := w.Pos[c.B].Add(c.PortalB)
		if horiz {
			mids = append(mids, (wa.Y+wb.Y)/2)
		} else {
			mids = append(mids, (wa.X+wb.X)/2)
		}
	}
	if len(mids) == 0 {
		if horiz {
			mids = append(mids, (r.Y0+r.Y1)/2)
		} else {
			mids = append(mids, (r.X0+r.X1)/2)
		}
	}
	for y := 0; y < nm.H; y++ {
		for x := 0; x < nm.W; x++ {
			world := Pt{r.X0 + x, r.Y0 + y}
			v := world.Y
			if !horiz {
				v = world.X
			}
			for _, mid := range mids {
				if abs(v-mid) <= extendCorridor/2 {
					nm.Walk[y*nm.W+x] = 1
				}
			}
		}
	}
}

func sparseDecor(parent, nm *MapInfo, side Side) {
	if parent == nil || len(parent.Decor) == 0 || nm == nil {
		return
	}
	// copy about half the vegetation-like decor that sits near the facing edge
	near := 8
	var picks []Decor
	for _, d := range parent.Decor {
		edge := false
		switch side {
		case East:
			edge = d.X >= float64(parent.W-near)
		case West:
			edge = d.X < float64(near)
		case North:
			edge = d.Y >= float64(parent.H-near)
		default:
			edge = d.Y < float64(near)
		}
		if edge {
			picks = append(picks, d)
		}
	}
	for i, d := range picks {
		if i%2 != 0 {
			continue
		}
		nd := d
		// place along the strip at a corresponding lateral coordinate
		switch side {
		case East, West:
			nd.X = float64(nm.W) * 0.4
			lat := d.Y
			if lat < 0 {
				lat = 0
			}
			if lat > float64(nm.H-1) {
				lat = float64(nm.H - 1)
			}
			nd.Y = lat
		default:
			nd.Y = float64(nm.H) * 0.4
			lat := d.X
			if lat < 0 {
				lat = 0
			}
			if lat > float64(nm.W-1) {
				lat = float64(nm.W - 1)
			}
			nd.X = lat
		}
		nd.Z = float64(nm.height(int(nd.X), int(nd.Y)))
		nm.Decor = append(nm.Decor, nd)
	}
}
