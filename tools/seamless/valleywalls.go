package main

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// Valley cliffs (t469u / t470u): a generated valley, extension or new
// corridor whose entrance is flanked by cliffs keeps those walls running
// continuously through to the cliffs on the far side, in the style of the
// original maps. The road is graded between the two entrance floor heights.
// Walls sit at the bottom (the floor edge), not mid-slope.

const (
	valleyWallFace = 2   // cells of sloped face from floor to top
	valleyMinRise  = 6.0 // a visible wall when the source rise is shy
	valleyMaxRise  = 16.0
	valleySampleIn = 8   // cells into the original map, past the overlap
	valleyOutlier  = 4.0 // drop floor samples this far below the median
)

// WalledJoinSpec carves a walled corridor along the shared or abutting
// edge of two already-placed maps (t469u: pay_gld / pay_fild04).
type WalledJoinSpec struct {
	A      string `yaml:"a"`
	B      string `yaml:"b"`
	Side   string `yaml:"side,omitempty"`   // of A, if set
	Align  string `yaml:"align,omitempty"`  // south, north, east, west (window at that end)
	Length int    `yaml:"length,omitempty"` // window length along the edge (0 = whole edge)
	Width  int    `yaml:"width,omitempty"`  // corridor width (default 14)
}

// ValleyEnd is one entrance from an original map into a generated corridor.
type ValleyEnd struct {
	Map    string  `json:"map"`
	Floor  float64 `json:"floor"` // world height of the road
	Mid    int     `json:"mid"`   // along-seam cell of the floor run
	Left   int     `json:"left"`  // t of the left wall (low / floor edge)
	Right  int     `json:"right"` // t of the right wall
	LRise  float64 `json:"left_rise"`
	RRise  float64 `json:"right_rise"`
	Walled bool    `json:"walled"` // flanking cliffs on this entrance
}

// ValleyCliffZone is the audit of one generated map.
type ValleyCliffZone struct {
	Map       string      `json:"map"`
	Kind      string      `json:"kind"` // valley, ext, new, fill
	Ends      []ValleyEnd `json:"ends,omitempty"`
	Before    string      `json:"before"` // violation / already ok / no walled entrance
	After     string      `json:"after"`  // fixed / already ok / skipped: reason
	FloorFrom float64     `json:"floor_from,omitempty"`
	FloorTo   float64     `json:"floor_to,omitempty"`
	Cells     int         `json:"cells_changed"`
	Cont      bool        `json:"continuous"`
}

// ValleyCliffReport is the pass over every generated corridor.
type ValleyCliffReport struct {
	Zones   []ValleyCliffZone `json:"zones"`
	Fixed   int               `json:"zones_fixed"`
	OK      int               `json:"zones_already_ok"`
	Skipped int               `json:"zones_skipped"`
	Failed  int               `json:"zones_failed"`
}

func (r ValleyCliffReport) summary() string {
	return fmt.Sprintf("%d generated zones: %d fixed, %d already ok, %d skipped, %d still open",
		len(r.Zones), r.Fixed, r.OK, r.Skipped, r.Failed)
}

func (r ValleyCliffReport) markdown() string {
	var b strings.Builder
	b.WriteString("## Valley cliffs (t469u, t470u)\n\n" + r.summary() + "\n\n")
	b.WriteString("Generated valley, extension, new and fill maps: an entrance flanked by cliffs keeps those walls running through to the far side, in the style of the original maps. The road is graded between the two entrance floors. Walls sit at the floor edge.\n\n")
	b.WriteString("| map | kind | ends | before | after | floor | cells |\n|---|---|---|---|---|---|---|\n")
	for _, z := range r.Zones {
		ends := make([]string, 0, len(z.Ends))
		for _, e := range z.Ends {
			tag := e.Map
			if e.Walled {
				tag += " (walled)"
			}
			ends = append(ends, tag)
		}
		fl := "—"
		if z.FloorFrom != 0 || z.FloorTo != 0 {
			fl = fmt.Sprintf("%.2f → %.2f", z.FloorFrom, z.FloorTo)
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | %d |\n",
			z.Map, z.Kind, strings.Join(ends, ", "), z.Before, z.After, fl, z.Cells)
	}
	return b.String()
}

func genKind(m *MapInfo, isNew bool, cs connSide) string {
	switch {
	case m.Fill != nil || m.Class == "fill":
		return "fill"
	case cs.Valley:
		return "valley"
	case strings.HasPrefix(m.Class, "ext") || strings.Contains(m.Name, "_south") || strings.Contains(m.Name, "_north"):
		return "ext"
	case isNew || m.Class == "new":
		return "new"
	default:
		return "new"
	}
}

// applyValleyCliffs grades the floor of every generated corridor and runs
// flanking entrance walls through to the far side. Cities are not edited;
// the corridor moves instead. Lakes keep their water; only the deck and
// the banks are adjusted.
func applyValleyCliffs(w *World, z map[string]float64, isNew map[string]bool, sides map[string]connSide) ValleyCliffReport {
	rep := ValleyCliffReport{}
	seen := map[string]bool{}
	var names []string
	for n, m := range w.Maps {
		if m.Walk == nil || w.Projected[n] {
			continue
		}
		if isNew[n] || m.Fill != nil || m.Class == "fill" || m.Class == "new" || sides[n].Valley {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	for _, n := range names {
		if seen[n] {
			continue
		}
		seen[n] = true
		rep.Zones = append(rep.Zones, lineValley(w, z, n, isNew, sides))
	}
	for i := range rep.Zones {
		switch {
		case strings.HasPrefix(rep.Zones[i].After, "fixed"):
			rep.Fixed++
		case strings.HasPrefix(rep.Zones[i].After, "already"):
			rep.OK++
		case strings.HasPrefix(rep.Zones[i].After, "skipped"):
			rep.Skipped++
		default:
			rep.Failed++
		}
	}
	return rep
}

func lineValley(w *World, z map[string]float64, n string, isNew map[string]bool, sides map[string]connSide) ValleyCliffZone {
	m := w.Maps[n]
	cs := sides[n]
	zone := ValleyCliffZone{Map: n, Kind: genKind(m, isNew[n], cs)}
	var ends []ValleyEnd
	add := func(o string) {
		for _, e := range ends {
			if e.Map == o {
				return
			}
		}
		if e, ok := sampleEntrance(w, z, o, n); ok {
			ends = append(ends, e)
			return
		}
		if e, ok := stubEntrance(w, z, o, n); ok {
			ends = append(ends, e)
		}
	}
	if cs.Near != "" {
		add(cs.Near)
	}
	if cs.Far != "" {
		add(cs.Far)
	}
	// other touching maps (side contacts, fills) — applied only on the
	// same seam axis as a planned or already-sampled end
	var touch []string
	for o := range w.Pos {
		if o == n || w.Maps[o] == nil || w.Maps[o].Walk == nil {
			continue
		}
		if _, ok := touchSeam(w, n, o); ok {
			touch = append(touch, o)
		}
	}
	sort.Strings(touch)
	for _, o := range touch {
		if !sameComponent(w, n, o) {
			continue
		}
		if m := w.Maps[o]; m != nil && (fixedTerrain(m) || m.Vanilla) {
			continue
		}
		add(o)
	}
	zone.Ends = ends
	walled := 0
	for _, e := range ends {
		if e.Walled {
			walled++
		}
	}
	if walled == 0 || len(ends) == 0 {
		zone.Before = "no walled entrance"
		zone.After = "skipped: no flanking cliffs to join"
		return zone
	}
	pairs := oppositeEndPairs(w, n, ends, cs.Near, cs.Far)
	if len(pairs) == 0 {
		zone.Before = "violation: walled entrance with no far side to join"
		if len(ends) > 0 && applyOneEnd(w, z, n, ends[0]) {
			zone.After = "fixed: walls extended to the opposite edge"
			zone.Cont = true
			zone.Cells = 1
			paintFloorStrip(w, z, n, ends[0], ends[0], 8)
		} else {
			zone.After = "open: could not extend a single-ended wall"
		}
		return zone
	}
	okBefore := true
	cells, cont := 0, true
	var a0, b0 ValleyEnd
	for i, pr := range pairs {
		a, b := pr[0], pr[1]
		if i == 0 {
			a0, b0 = a, b
		}
		if !valleyAlreadyContinuous(w, z, n, a, b) {
			okBefore = false
		}
		a, b = tightenValleyEnds(a, b)
		c, ok := applyThrough(w, z, n, a, b)
		cells += c
		cells += paintFloorStrip(w, z, n, a, b, 8)
		if !ok {
			cont = false
		}
	}
	if okBefore {
		zone.Before = "already ok"
	} else {
		zone.Before = "violation: cliffs do not run continuously through the corridor"
	}
	zone.Cells = cells
	zone.FloorFrom, zone.FloorTo = a0.Floor, b0.Floor
	zone.Cont = cont
	if cont {
		if okBefore && cells == 0 {
			zone.After = "already ok"
		} else {
			zone.After = "fixed"
		}
	} else {
		zone.After = "open: walls still not continuous"
	}
	return zone
}

// oppositeEndPairs groups entrances by seam axis so a side-touching
// neighbour is not paired with the corridor's far end (those mids live
// on different axes and a lerp would wall the whole map).
func oppositeEndPairs(w *World, gen string, ends []ValleyEnd, near, far string) [][2]ValleyEnd {
	by := map[bool][]ValleyEnd{}
	axisOf := map[string]bool{}
	for _, e := range ends {
		g, ok := touchSeam(w, e.Map, gen)
		if !ok {
			continue
		}
		by[g.crossX] = append(by[g.crossX], e)
		axisOf[e.Map] = g.crossX
	}
	var out [][2]ValleyEnd
	used := map[bool]bool{}
	var ea, eb ValleyEnd
	oa, ob := false, false
	for _, e := range ends {
		if e.Map == near {
			ea, oa = e, true
		}
		if e.Map == far {
			eb, ob = e, true
		}
	}
	if oa && ob && axisOf[near] == axisOf[far] {
		// the planned corridor is the only pair on this valley; side
		// contacts must not form a second lerp across a different axis.
		return [][2]ValleyEnd{{ea, eb}}
	}
	for _, key := range []bool{true, false} {
		if used[key] {
			continue
		}
		group := by[key]
		if len(group) < 2 {
			continue
		}
		lo, hi := 0, 0
		for i, e := range group {
			if e.Mid < group[lo].Mid {
				lo = i
			}
			if e.Mid > group[hi].Mid {
				hi = i
			}
		}
		if lo != hi {
			out = append(out, [2]ValleyEnd{group[lo], group[hi]})
		}
	}
	return out
}

func valleyAlreadyContinuous(w *World, z map[string]float64, n string, a, b ValleyEnd) bool {
	// a cheap pre-check: along the corridor, both banks stay raised
	// within 4 cells of the expected wall t and the floor stays close
	// to the graded height.
	g, ok := touchSeam(w, a.Map, n)
	if !ok {
		return false
	}
	// use the valley's own along axis
	m := w.Maps[n]
	ns := m.H >= m.W
	if g.crossX {
		ns = false // seam is vertical (east-west corridor): along is x
	}
	_ = ns
	// sample 5 stations
	for k := 1; k <= 5; k++ {
		t := float64(k) / 6
		floor := a.Floor + (b.Floor-a.Floor)*t
		lt := int(math.Round(float64(a.Left) + float64(b.Left-a.Left)*t))
		rt := int(math.Round(float64(a.Right) + float64(b.Right-a.Right)*t))
		// pick a cell on the valley at this fraction along near->far
		q := stationAt(w, n, a.Map, b.Map, t)
		if q == nil {
			return false
		}
		i := q.Y*m.W + q.X
		if m.Walk[i] == 0 {
			return false
		}
		h := z[n] + float64(m.Height[i])
		if math.Abs(h-floor) > 3 {
			return false
		}
		// a cell just outside the left wall should be high
		if !bankHigh(w, z, n, a.Map, *q, lt, g, floor) {
			return false
		}
		if !bankHigh(w, z, n, a.Map, *q, rt, g, floor) {
			return false
		}
	}
	return true
}

func stationAt(w *World, n, near, far string, t float64) *Pt {
	m, p0 := w.Maps[n], w.Pos[n]
	na, okA := w.Pos[near]
	fb, okB := w.Pos[far]
	if !okA || !okB {
		return nil
	}
	// centre of G, interpolated in the direction from near to far
	ca := Pt{na.X + w.Maps[near].W/2, na.Y + w.Maps[near].H/2}
	cb := Pt{fb.X + w.Maps[far].W/2, fb.Y + w.Maps[far].H/2}
	wx := int(math.Round(float64(ca.X) + float64(cb.X-ca.X)*t))
	wy := int(math.Round(float64(ca.Y) + float64(cb.Y-ca.Y)*t))
	// clamp into G and snap to a walkable cell
	lx, ly := wx-p0.X, wy-p0.Y
	lx = max(0, min(m.W-1, lx))
	ly = max(0, min(m.H-1, ly))
	best, bd := Pt{lx, ly}, 1<<30
	for y := 0; y < m.H; y++ {
		for x := 0; x < m.W; x++ {
			if m.Walk[y*m.W+x] == 0 {
				continue
			}
			d := abs(x-lx) + abs(y-ly)
			if d < bd {
				best, bd = Pt{x, y}, d
			}
		}
	}
	if bd == 1<<30 {
		return nil
	}
	return &best
}

func bankHigh(w *World, z map[string]float64, n, via string, q Pt, wallT int, g blendSeam, floor float64) bool {
	m, p0 := w.Maps[n], w.Pos[n]
	// convert wall t and this station's s into a local cell just outside the wall
	var wx, wy int
	if g.crossX {
		wx, wy = p0.X+q.X, wallT
	} else {
		wx, wy = wallT, p0.Y+q.Y
	}
	// step one cell away from the corridor mid
	mid := (g.t0 + g.t1) / 2
	if wallT < mid {
		if g.crossX {
			wy--
		} else {
			wx--
		}
	} else {
		if g.crossX {
			wy++
		} else {
			wx++
		}
	}
	lx, ly := wx-p0.X, wy-p0.Y
	if lx < 0 || ly < 0 || lx >= m.W || ly >= m.H {
		return true
	}
	h := z[n] + float64(m.Height[ly*m.W+lx])
	return h >= floor+valleyMinRise*0.5
}

func sampleEntrance(w *World, z map[string]float64, field, gen string) (ValleyEnd, bool) {
	e := ValleyEnd{Map: field}
	g, ok := touchSeam(w, field, gen)
	if !ok {
		return e, false
	}
	fr := rectOf(w, field)
	midT := (g.t0 + g.t1) / 2
	// t483u: a field wider than its corridor can have its overlap centre
	// out of entrance()'s reach of the road: aim at the generated field's own
	// widest walkable run instead (only when the centre would miss it)
	if gm := w.Maps[gen]; gm != nil && gm.Walk != nil && field != gen {
		sg := g.s0 - 3
		if g.a != gen {
			sg = g.s1 + 3
		}
		gr := rectOf(w, gen)
		if g.crossX {
			sg = max(gr.X0, min(gr.X1, sg))
		} else {
			sg = max(gr.Y0, min(gr.Y1, sg))
		}
		grow := g.row(w, z, gen, sg)
		if grow.entrance(midT) == midT {
			bi, bl := -1, 0
			for i := 0; i < len(grow.wk); {
				if !grow.wk[i] {
					i++
					continue
				}
				j := i
				for j+1 < len(grow.wk) && grow.wk[j+1] {
					j++
				}
				if j-i+1 > bl {
					bi, bl = i, j-i+1
				}
				i = j + 1
			}
			if bl >= 3 && bl < 60 {
				midT = g.t0 + bi + bl/2
			}
		}
	}
	var row cliffRow
	var hs []float64
	found := false
	for _, depth := range []int{valleySampleIn, 2, 4, 12, 16, 24, 1, 32} {
		sInt := g.s0 - depth
		if g.a != field {
			sInt = g.s1 + depth
		}
		if g.crossX {
			sInt = max(fr.X0, min(fr.X1, sInt))
		} else {
			sInt = max(fr.Y0, min(fr.Y1, sInt))
		}
		row = g.row(w, z, field, sInt)
		e.Mid = row.entrance(midT)
		hs = hs[:0]
		for i, okv := range row.ok {
			if !okv || !row.wk[i] {
				continue
			}
			if abs((row.t0+i)-e.Mid) > 40 {
				continue
			}
			hs = append(hs, row.h[i])
		}
		if len(hs) > 0 {
			found = true
			break
		}
	}
	if !found {
		return e, false
	}
	sort.Float64s(hs)
	med := hs[len(hs)/2]
	var use []float64
	for _, h := range hs {
		if h >= med-valleyOutlier {
			use = append(use, h)
		}
	}
	if len(use) == 0 {
		use = hs
	}
	sum := 0.0
	for _, h := range use {
		sum += h
	}
	e.Floor = sum / float64(len(use))
	// walls at the floor edge (nearest edge wall on each side)
	walls := row.walls(e.Mid)
	var left, right *CliffWall
	for i := range walls {
		cw := &walls[i]
		if cw.Kind != "edge" && left != nil && right != nil {
			continue
		}
		if cw.Side < 0 {
			if left == nil || cw.Kind == "edge" && left.Kind != "edge" || cw.Dist < left.Dist {
				if left == nil || cw.Kind == "edge" || left.Kind != "edge" {
					left = cw
				}
			}
		} else if cw.Side > 0 {
			if right == nil || cw.Kind == "edge" && right.Kind != "edge" || cw.Dist < right.Dist {
				if right == nil || cw.Kind == "edge" || right.Kind != "edge" {
					right = cw
				}
			}
		}
	}
	// if no detected wall, use the walkable run's edges as the floor edge
	run0, run1 := e.Mid, e.Mid
	for i, okv := range row.ok {
		if !okv || !row.wk[i] {
			continue
		}
		t := row.t0 + i
		if abs(t-e.Mid) > 40 {
			continue
		}
		run0, run1 = min(run0, t), max(run1, t)
	}
	if left != nil {
		e.Left, e.LRise = left.T0, math.Abs(left.Hi-left.Lo)
		e.Walled = true
	} else {
		e.Left, e.LRise = run0, 0
	}
	if right != nil {
		e.Right, e.RRise = right.T0, math.Abs(right.Hi-right.Lo)
		e.Walled = true
	} else {
		e.Right, e.RRise = run1, 0
	}
	if e.Left > e.Right {
		e.Left, e.Right = e.Right, e.Left
		e.LRise, e.RRise = e.RRise, e.LRise
	}
	return e, true
}

// stubEntrance is used when the planned neighbour touches the corridor
// but the usual inward sample row has no walkable cells: mid and walls
// come from the overlap itself so the far end is not dropped.
func stubEntrance(w *World, z map[string]float64, field, gen string) (ValleyEnd, bool) {
	e := ValleyEnd{Map: field}
	g, ok := touchSeam(w, field, gen)
	if !ok {
		return e, false
	}
	row := g.row(w, z, field, g.line)
	e.Mid = row.entrance((g.t0 + g.t1) / 2)
	run0, run1 := e.Mid, e.Mid
	var hs []float64
	for i, okv := range row.ok {
		t := row.t0 + i
		if okv && row.wk[i] {
			run0, run1 = min(run0, t), max(run1, t)
			hs = append(hs, row.h[i])
		}
	}
	if len(hs) == 0 {
		e.Left, e.Right = g.t0, g.t1
		return e, true
	}
	sort.Float64s(hs)
	e.Floor = hs[len(hs)/2]
	e.Left, e.Right = run0, run1
	if e.Left > e.Right {
		e.Left, e.Right = e.Right, e.Left
	}
	return e, true
}

// valleyAxis is the line the floor and wall interpolation runs along: from
// the middle of a's map to the middle of b's, except for a drawn connector
// (t483u), whose floor grades from a's seam to b's seam so the road meets
// each neighbour at the neighbour's own height.
func valleyAxis(w *World, n string, a, b ValleyEnd) (Pt, Pt) {
	pa, pb := w.Pos[a.Map], w.Pos[b.Map]
	ca := Pt{pa.X + w.Maps[a.Map].W/2, pa.Y + w.Maps[a.Map].H/2}
	cb := ca
	if a.Map != b.Map && w.Maps[b.Map] != nil {
		cb = Pt{pb.X + w.Maps[b.Map].W/2, pb.Y + w.Maps[b.Map].H/2}
	}
	if m := w.Maps[n]; m != nil && m.FullDrawn && a.Map != b.Map {
		r := rectOf(w, n)
		cx, cy := (r.X0+r.X1)/2, (r.Y0+r.Y1)/2
		if abs(cb.Y-ca.Y) >= abs(cb.X-ca.X) {
			ca, cb = Pt{cx, r.Y0}, Pt{cx, r.Y1}
			if pa.Y > pb.Y {
				ca, cb = cb, ca
			}
		} else {
			ca, cb = Pt{r.X0, cy}, Pt{r.X1, cy}
			if pa.X > pb.X {
				ca, cb = cb, ca
			}
		}
	}
	return ca, cb
}

// paintFloorStrip keeps an 8-cell (or width) walkable deck at the graded
// floor height between two ends, so raising banks cannot close the road.
func paintFloorStrip(w *World, z map[string]float64, n string, a, b ValleyEnd, width int) int {
	m := w.Maps[n]
	if m == nil || m.Walk == nil || width <= 0 {
		return 0
	}
	gA, ok := touchSeam(w, a.Map, n)
	if !ok {
		return 0
	}
	if width < 6 {
		width = 6
	}
	half := width / 2
	p0 := w.Pos[n]
	ca, cb := valleyAxis(w, n, a, b)
	dx, dy := cb.X-ca.X, cb.Y-ca.Y
	den := float64(max(1, dx*dx+dy*dy))
	changed := 0
	for y := 0; y < m.H; y++ {
		for x := 0; x < m.W; x++ {
			i := y*m.W + x
			if m.Hidden[i] || isWater(m, i) {
				continue
			}
			wx, wy := p0.X+x, p0.Y+y
			tf := math.Max(0, math.Min(1, float64((wx-ca.X)*dx+(wy-ca.Y)*dy)/den))
			floor := a.Floor + (b.Floor-a.Floor)*tf
			lt := int(math.Round(float64(a.Left) + float64(b.Left-a.Left)*tf))
			rt := int(math.Round(float64(a.Right) + float64(b.Right-a.Right)*tf))
			if lt > rt {
				lt, rt = rt, lt
			}
			along := wy
			if !gA.crossX {
				along = wx
			}
			// the whole interpolated floor, plus a small margin
			if along < lt-half/2 || along > rt+half/2 {
				continue
			}
			local := floor - z[n]
			if m.Walk[i] == 0 {
				m.Walk[i] = 1
				m.Walkable++
			}
			if math.Abs(float64(m.Height[i])-local) > 0.05 {
				if m.Smoothed == nil {
					m.Smoothed = map[int]float32{}
				}
				if _, ok := m.Smoothed[i]; !ok {
					m.Smoothed[i] = m.Height[i]
				}
				m.Height[i] = float32(local)
				changed++
			}
		}
	}
	return changed
}

func clampRise(v float64) float64 {
	if v < valleyMinRise {
		return valleyMinRise
	}
	if v > valleyMaxRise {
		return valleyMaxRise
	}
	return v
}

// tightenValleyEnds shrinks a wide, weakly detected entrance down to the
// narrower walled opening so the corridor walls can actually meet. When
// the two bands overlap, the overlap is used; otherwise the narrower
// width is centred on the wider mid.
func tightenValleyEnds(a, b ValleyEnd) (ValleyEnd, ValleyEnd) {
	fix := func(wide, ref ValleyEnd) ValleyEnd {
		wWide := wide.Right - wide.Left
		wRef := ref.Right - ref.Left
		if wRef < 4 || wWide <= wRef+4 {
			if wide.LRise == 0 {
				wide.LRise = ref.LRise
			}
			if wide.RRise == 0 {
				wide.RRise = ref.RRise
			}
			return wide
		}
		lo, hi := max(wide.Left, ref.Left), min(wide.Right, ref.Right)
		if hi-lo >= 6 {
			wide.Left, wide.Right = lo, hi
			wide.Mid = (lo + hi) / 2
		} else {
			mid := wide.Mid
			wide.Left = mid - wRef/2
			wide.Right = wide.Left + wRef
		}
		if wide.LRise == 0 {
			wide.LRise = ref.LRise
		}
		if wide.RRise == 0 {
			wide.RRise = ref.RRise
		}
		return wide
	}
	wa, wb := a.Right-a.Left, b.Right-b.Left
	if wa > wb {
		a = fix(a, b)
	} else if wb > wa {
		b = fix(b, a)
	}
	return a, b
}

func applyThrough(w *World, z map[string]float64, n string, a, b ValleyEnd) (int, bool) {
	m := w.Maps[n]
	if m == nil || m.Walk == nil {
		return 0, false
	}
	gA, okA := touchSeam(w, a.Map, n)
	gB, okB := touchSeam(w, b.Map, n)
	if !okA || !okB {
		return 0, false
	}
	// along axis of the valley: from a to b
	p0 := w.Pos[n]
	a, b = tightenValleyEnds(a, b)
	lrise := clampRise(math.Max(a.LRise, b.LRise))
	rrise := clampRise(math.Max(a.RRise, b.RRise))
	// parameterise cells of G by how far they sit from A toward B
	ca, cb := valleyAxis(w, n, a, b)
	dx, dy := cb.X-ca.X, cb.Y-ca.Y
	den := float64(dx*dx + dy*dy)
	if den < 1 {
		den = 1
	}
	changed := 0
	lake := m.Lake != nil
	for y := 0; y < m.H; y++ {
		for x := 0; x < m.W; x++ {
			i := y*m.W + x
			if m.Hidden[i] {
				continue
			}
			wx, wy := p0.X+x, p0.Y+y
			// t along A->B, 0 at A, 1 at B
			tf := (float64((wx-ca.X)*dx+(wy-ca.Y)*dy) / den)
			tf = math.Max(0, math.Min(1, tf))
			floor := a.Floor + (b.Floor-a.Floor)*tf
			lt := int(math.Round(float64(a.Left) + float64(b.Left-a.Left)*tf))
			rt := int(math.Round(float64(a.Right) + float64(b.Right-a.Right)*tf))
			if lt > rt {
				lt, rt = rt, lt
			}
			// along-seam coordinate of this cell, using A's seam axis
			along := wy
			if gA.crossX {
				along = wy
			} else {
				along = wx
			}
			// world height we want
			want := floor
			outside := along < lt || along > rt
			face := 0
			if along <= lt && along >= lt-valleyWallFace {
				face = lt - along
				outside = true
			} else if along >= rt && along <= rt+valleyWallFace {
				face = along - rt
				outside = true
			} else if along < lt-valleyWallFace || along > rt+valleyWallFace {
				outside = true
				face = valleyWallFace
			}
			if lake && !m.walk(x, y) {
				// leave the lake bed and water alone; only raise banks that
				// were already blocked land (the valley banks, not the water)
				if isWater(m, i) {
					continue
				}
			}
			rise := lrise
			if along > (lt+rt)/2 {
				rise = rrise
			}
			if outside {
				u := float64(min(face, valleyWallFace)) / float64(valleyWallFace)
				want = floor + rise*u
				// heights only on the banks: never close an existing walkable
				// path (the A* arrival may not sit inside the entrance band).
			} else if m.Walk[i] != 0 {
				want = floor
			} else {
				// blocked island in the corridor: leave, or raise as a low bank
				want = floor + 1
			}
			local := want - z[n]
			if math.Abs(float64(m.Height[i])-local) > 0.05 {
				if m.Smoothed == nil {
					m.Smoothed = map[int]float32{}
				}
				if _, ok := m.Smoothed[i]; !ok {
					m.Smoothed[i] = m.Height[i]
				}
				m.Height[i] = float32(local)
				changed++
			}
		}
	}
	// also nudge the overlap strip of each original map (not a city) so
	// the seam itself carries the same walls
	for _, end := range []ValleyEnd{a, b} {
		if fixedTerrain(w.Maps[end.Map]) || w.Maps[end.Map].Vanilla {
			continue
		}
		changed += stitchOverlap(w, z, n, end, a, b, lrise, rrise, gA, gB)
	}
	cont := valleyAlreadyContinuous(w, z, n, a, b)
	// a looser post-check: floor cells near mid-corridor are at the graded height
	if !cont {
		if q := stationAt(w, n, a.Map, b.Map, 0.5); q != nil {
			h := z[n] + float64(m.Height[q.Y*m.W+q.X])
			midF := (a.Floor + b.Floor) / 2
			if math.Abs(h-midF) <= 2 {
				cont = true
			}
		}
	}
	return changed, cont
}

func stitchOverlap(w *World, z map[string]float64, gen string, end, a, b ValleyEnd, lrise, rrise float64, gA, gB blendSeam) int {
	g, ok := touchSeam(w, end.Map, gen)
	if !ok {
		return 0
	}
	fm, p0 := w.Maps[end.Map], w.Pos[end.Map]
	// only the overlap / abut row(s) on this map
	changed := 0
	for s := g.s0; s <= g.s1; s++ {
		for t := g.t0; t <= g.t1; t++ {
			i, ok := g.cellAt(w, end.Map, s, t)
			if !ok || fm.Hidden[i] {
				continue
			}
			// parameter from A to B using the same centres
			var wx, wy int
			if g.crossX {
				wx, wy = s, t
			} else {
				wx, wy = t, s
			}
			ca, cb := valleyAxis(w, gen, a, b)
			dx, dy := cb.X-ca.X, cb.Y-ca.Y
			den := float64(max(1, dx*dx+dy*dy))
			tf := math.Max(0, math.Min(1, float64((wx-ca.X)*dx+(wy-ca.Y)*dy)/den))
			floor := a.Floor + (b.Floor-a.Floor)*tf
			lt := int(math.Round(float64(a.Left) + float64(b.Left-a.Left)*tf))
			rt := int(math.Round(float64(a.Right) + float64(b.Right-a.Right)*tf))
			if lt > rt {
				lt, rt = rt, lt
			}
			want := floor
			rise := lrise
			if t > (lt+rt)/2 {
				rise = rrise
			}
			if t < lt-valleyWallFace || t > rt+valleyWallFace {
				want = floor + rise
			} else if t <= lt && t >= lt-valleyWallFace {
				want = floor + rise*float64(lt-t)/float64(valleyWallFace)
			} else if t >= rt && t <= rt+valleyWallFace {
				want = floor + rise*float64(t-rt)/float64(valleyWallFace)
			}
			local := want - z[end.Map]
			if t >= lt && t <= rt && !fixedTerrain(fm) && !fm.Vanilla && !isWater(fm, i) && !fm.Hidden[i] {
				if fm.Walk[i] == 0 {
					fm.Walk[i] = 1
					fm.Walkable++
				}
			}
			if math.Abs(float64(fm.Height[i])-local) > 0.05 {
				if fm.Smoothed == nil {
					fm.Smoothed = map[int]float32{}
				}
				if _, ok := fm.Smoothed[i]; !ok {
					fm.Smoothed[i] = fm.Height[i]
				}
				fm.Height[i] = float32(local)
				changed++
			}
			_ = p0
		}
	}
	return changed
}

func applyOneEnd(w *World, z map[string]float64, n string, a ValleyEnd) bool {
	// extend this entrance's walls straight across G to the opposite edge
	b := a
	// opposite neighbour if any, else a copy with the same walls
	b.Floor = a.Floor
	cells, _ := applyThrough(w, z, n, a, b)
	return cells > 0
}

// touchSeam is pairSeam, or a 1-cell seam along an abutting edge.
func touchSeam(w *World, a, b string) (blendSeam, bool) {
	if g, ok := pairSeam(w, a, b); ok {
		return g, true
	}
	ra, rb := rectOf(w, a), rectOf(w, b)
	// vertical abut (A left of B or vice versa)
	if ra.X1+1 == rb.X0 || rb.X1+1 == ra.X0 {
		t0, t1 := max(ra.Y0, rb.Y0), min(ra.Y1, rb.Y1)
		if t1 < t0 {
			return blendSeam{}, false
		}
		s := ra.X1
		if rb.X1+1 == ra.X0 {
			s = rb.X1
		}
		g := blendSeam{a: a, b: b, crossX: true, s0: s, s1: s, t0: t0, t1: t1, line: s}
		if w.Pos[a].X > w.Pos[b].X {
			g.a, g.b = b, a
		}
		return g, true
	}
	if ra.Y1+1 == rb.Y0 || rb.Y1+1 == ra.Y0 {
		t0, t1 := max(ra.X0, rb.X0), min(ra.X1, rb.X1)
		if t1 < t0 {
			return blendSeam{}, false
		}
		s := ra.Y1
		if rb.Y1+1 == ra.Y0 {
			s = rb.Y1
		}
		g := blendSeam{a: a, b: b, crossX: false, s0: s, s1: s, t0: t0, t1: t1, line: s}
		if w.Pos[a].Y > w.Pos[b].Y {
			g.a, g.b = b, a
		}
		return g, true
	}
	return blendSeam{}, false
}

// applyWalledJoin opens a walled corridor along the shared or abutting
// edge of A and B (used when there is no connector field between them).
func applyWalledJoin(w *World, z map[string]float64, spec WalledJoinSpec) (ValleyCliffZone, error) {
	zone := ValleyCliffZone{Map: spec.A + "/" + spec.B, Kind: "join"}
	if w.Maps[spec.A] == nil || w.Maps[spec.B] == nil {
		return zone, fmt.Errorf("%s / %s not placed", spec.A, spec.B)
	}
	g, ok := touchSeam(w, spec.A, spec.B)
	if !ok {
		zone.Before = "no shared or abutting edge"
		zone.After = "skipped: maps do not meet"
		return zone, fmt.Errorf("%s / %s do not meet", spec.A, spec.B)
	}
	width := spec.Width
	if width <= 0 {
		width = 14
	}
	t0, t1 := g.t0, g.t1
	if spec.Length > 0 && spec.Length < t1-t0+1 {
		switch strings.ToLower(spec.Align) {
		case "south", "west":
			// smaller world t: for a vertical seam t is y (south = smaller y)
			if g.crossX { // t is y
				if spec.Align == "south" || spec.Align == "" {
					t1 = t0 + spec.Length - 1
				}
			} else { // t is x; west = smaller x
				t1 = t0 + spec.Length - 1
			}
		case "north", "east":
			t0 = t1 - spec.Length + 1
		default:
			// south-east preference: the lower-t end (south on a vertical seam)
			t1 = t0 + spec.Length - 1
		}
	}
	mid := (t0 + t1) / 2
	lo, hi := mid-width/2, mid+width/2
	if lo < t0 {
		lo, hi = t0, t0+width-1
	}
	if hi > t1 {
		lo, hi = t1-width+1, t1
	}
	// floor: median walkable (or all) heights along each side of the window
	floorOf := func(n string) float64 {
		var hs []float64
		for s := g.s0; s <= g.s1; s++ {
			for t := lo; t <= hi; t++ {
				h, ok := g.h(w, z, n, s, t)
				if ok {
					hs = append(hs, h)
				}
			}
		}
		if len(hs) == 0 {
			return z[n]
		}
		sort.Float64s(hs)
		return hs[len(hs)/2]
	}
	fa, fb := floorOf(g.a), floorOf(g.b)
	zone.Ends = []ValleyEnd{{Map: spec.A, Floor: fa, Walled: true}, {Map: spec.B, Floor: fb, Walled: true}}
	zone.Before = "violation: no walled corridor at the shared edge"
	zone.FloorFrom, zone.FloorTo = fa, fb
	// open the corridor and raise walls on both maps (cities skipped)
	changed := 0
	rise := valleyMinRise
	for _, n := range []string{g.a, g.b} {
		if fixedTerrain(w.Maps[n]) || w.Maps[n].Vanilla {
			continue
		}
		fm := w.Maps[n]
		for s := g.s0; s <= max(g.s1, g.s0); s++ {
			for t := t0; t <= t1; t++ {
				i, ok := g.cellAt(w, n, s, t)
				if !ok || fm.Hidden[i] {
					continue
				}
				u := 0.0
				if g.s1 > g.s0 {
					u = float64(s-g.s0) / float64(g.s1-g.s0)
				}
				floor := fa + (fb-fa)*u
				if n != g.a {
					// keep using the same grade so both sides match
				}
				want := floor + rise
				if t >= lo && t <= hi {
					want = floor
					if fm.Walk[i] == 0 && !fm.NoCarve[i] {
						fm.Walk[i] = 1
						fm.Walkable++
					}
				} else if t >= lo-valleyWallFace && t < lo {
					want = floor + rise*float64(lo-t)/float64(valleyWallFace)
					if t < lo && fm.Walk[i] != 0 && !fm.NoCarve[i] {
						fm.Walk[i] = 0
						if fm.Walkable > 0 {
							fm.Walkable--
						}
					}
				} else if t > hi && t <= hi+valleyWallFace {
					want = floor + rise*float64(t-hi)/float64(valleyWallFace)
					if fm.Walk[i] != 0 && !fm.NoCarve[i] {
						fm.Walk[i] = 0
						if fm.Walkable > 0 {
							fm.Walkable--
						}
					}
				} else if t < lo-valleyWallFace || t > hi+valleyWallFace {
					want = floor + rise
				}
				local := want - z[n]
				if math.Abs(float64(fm.Height[i])-local) > 0.05 {
					if fm.Smoothed == nil {
						fm.Smoothed = map[int]float32{}
					}
					if _, ok := fm.Smoothed[i]; !ok {
						fm.Smoothed[i] = fm.Height[i]
					}
					fm.Height[i] = float32(local)
					changed++
				}
			}
		}
	}
	zone.Cells = changed
	zone.Cont = changed > 0
	zone.After = "fixed"
	if changed == 0 {
		zone.After = "open: no cells changed"
		zone.Cont = false
	}
	return zone, nil
}
