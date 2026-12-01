package main

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// Crossing width (t448u): every crossing is at least as wide as the
// narrower of the two floor gaps that held its portal (the walkable run
// between the cliffs on each map, measured through the map's arrival cell
// along the border, before any seam edit), and never under corrMin. The way
// across is the A* path between the two arrivals; on each of its rows the
// walkable run under the path is measured across the path's direction, and
// where it is narrower than the width the blocked cells beside the run are
// opened, carrying the floor on from the run's edge and fading into the
// ground beyond. City maps are never edited (t455u): only the field side
// opens. The crossing is A*-checked after, and an opening that loses the
// walk or makes it steeper than corrStep is put back.

const (
	corrMin   = 6   // least crossing width (cells)
	corrMaxW  = 24  // widest a crossing is opened to
	corrBand  = 18  // rows each side of the seam line that are measured
	corrFade  = 3   // cells over which an opened edge fades into the ground
	corrReach = 40  // farthest a floor gap is followed from the arrival
	corrSlope = 1.0 // steepest path slope (cells along per row) the width is corrected for
	corrStep  = 5.0 // an opening may make the walk this steep before it is put back
	corrRelax = 8   // passes of 3x3 averaging over the opened floor
	corrTol   = 0.5 // a crossing within half a cell of its width counts as wide enough
)

// fixedTerrain maps are never edited by the seam passes: city terrain takes
// precedence over fields (t455u), and the fill is not a map.
func fixedTerrain(m *MapInfo) bool { return m.Class == "town" }

// sameComponent is true when a and b sit in the same layout component.
// Maps with no component (unit tests, or both unindexed) are treated as
// together; a map parked at the origin in another component is not a
// neighbour of the main overworld even if the rectangles overlap.
func sameComponent(w *World, a, b string) bool {
	if w == nil || w.Component == nil {
		return true
	}
	ia, oka := w.Component[a]
	ib, okb := w.Component[b]
	if !oka && !okb {
		return true
	}
	if !oka || !okb {
		return false
	}
	return ia == ib
}

// CorridorSeam is one crossing.
type CorridorSeam struct {
	Seam       string    `json:"seam"`
	GapA       int       `json:"gap_a"` // floor gap through the arrival on A (0: none found)
	GapB       int       `json:"gap_b"`
	Want       int       `json:"width"` // max(6, min(gapA, gapB)), capped
	Before     float64   `json:"narrowest_before"`
	After      float64   `json:"narrowest_after"`
	Rows       int       `json:"rows_widened"`
	Cells      int       `json:"cells_opened"`
	Path       PathCheck `json:"path"`
	PathBefore PathCheck `json:"path_before"`
	Skip       string    `json:"skip,omitempty"`
	Widened    bool      `json:"widened"`
	Measured   int       `json:"rows_measured"`
}

// CorridorReport sums the pass.
type CorridorReport struct {
	Seams   int            `json:"seams"`
	Widened int            `json:"seams_widened"`
	Narrow  int            `json:"seams_still_narrow"`
	Results []CorridorSeam `json:"results"`
}

type gapKey struct{ a, b string }

// floorGap is the walkable run through local cell p of map n, along the
// seam axis of g (t), before any edit; 0 when p is not near floor.
func floorGap(w *World, g blendSeam, n string, p Pt) int {
	m := w.Maps[n]
	along := Pt{1, 0}
	if g.crossX {
		along = Pt{0, 1}
	}
	ok := func(q Pt) bool { return m.walk(q.X, q.Y) }
	if !ok(p) {
		found := false
		for r := 1; r <= 3 && !found; r++ {
			for _, d := range []int{r, -r} {
				q := Pt{p.X + along.X*d, p.Y + along.Y*d}
				if ok(q) {
					p, found = q, true
					break
				}
			}
		}
		if !found {
			return 0
		}
	}
	n0 := 1
	for d := 1; d <= corrReach; d++ {
		if !ok(Pt{p.X + along.X*d, p.Y + along.Y*d}) {
			break
		}
		n0++
	}
	for d := 1; d <= corrReach; d++ {
		if !ok(Pt{p.X - along.X*d, p.Y - along.Y*d}) {
			break
		}
		n0++
	}
	return n0
}

// measureGaps reads every crossing's two floor gaps (call before seam edits).
func measureGaps(w *World) map[gapKey][2]int {
	out := map[gapKey][2]int{}
	for _, c := range w.Crossings {
		if _, ok := w.Pos[c.A]; !ok {
			continue
		}
		if _, ok := w.Pos[c.B]; !ok {
			continue
		}
		g, ok := pairSeam(w, c.A, c.B)
		if !ok {
			continue
		}
		out[gapKey{c.A, c.B}] = [2]int{floorGap(w, g, c.A, c.ArriveA), floorGap(w, g, c.B, c.ArriveB)}
	}
	return out
}

// corridorRows maps each band row to the path's position on it and the
// path's slope (dt per row).
func corridorRows(g blendSeam, path []Pt) map[int][2]float64 {
	byRow := map[int][]int{}
	for _, p := range path {
		s, t := p.Y, p.X
		if g.crossX {
			s, t = p.X, p.Y
		}
		byRow[s] = append(byRow[s], t)
	}
	mid := map[int]float64{}
	for s, ts := range byRow {
		sort.Ints(ts)
		mid[s] = float64(ts[len(ts)/2])
	}
	out := map[int][2]float64{}
	for s, c := range mid {
		lo, hi := c, c
		dl, dh := 0, 0
		for d := 1; d <= 3; d++ {
			if v, ok := mid[s-d]; ok {
				lo, dl = v, d
			}
			if v, ok := mid[s+d]; ok {
				hi, dh = v, d
			}
		}
		slope := 0.0
		if dl+dh > 0 {
			slope = (hi - lo) / float64(dl+dh)
		}
		out[s] = [2]float64{c, slope}
	}
	return out
}

// sec is the run-to-width factor of a path crossing rows at slope dt/ds;
// capped, since a path running along the seam has no width across rows.
func sec(slope float64) float64 {
	slope = math.Max(-corrSlope, math.Min(corrSlope, slope))
	return math.Sqrt(1 + slope*slope)
}

// crossWidth is the walkable run through (s, c) along t, across the path,
// on the same walk the A* uses.
func (g blendSeam) crossWidth(w *World, cg *cellGrid, s int, c, slope float64) (float64, int, int) {
	ok := func(t int) bool {
		p := Pt{t, s}
		if g.crossX {
			p = Pt{s, t}
		}
		v, _, _ := cg.walk(p, 0)
		return v
	}
	t := int(math.Round(c))
	if !ok(t) {
		return 0, t, t
	}
	lo, hi := t, t
	for ok(lo-1) && t-lo < 2*corrMaxW {
		lo--
	}
	for ok(hi+1) && hi-t < 2*corrMaxW {
		hi++
	}
	return float64(hi-lo+1) / sec(slope), lo, hi
}

func narrowest(w *World, z map[string]float64, g blendSeam, rows map[int][2]float64) (float64, int) {
	cg := newCellGrid(w, z, []string{g.a, g.b})
	mn, n := math.Inf(1), 0
	for s, r := range rows {
		cw, _, _ := g.crossWidth(w, cg, s, r[0], r[1])
		mn = math.Min(mn, cw)
		n++
	}
	if n == 0 {
		return 0, 0
	}
	return round2(mn), n
}

// widenCrossings opens every crossing to its width.
func widenCrossings(w *World, z map[string]float64, gaps map[gapKey][2]int) CorridorReport {
	var rep CorridorReport
	for _, c := range w.Crossings {
		gp, ok := gaps[gapKey{c.A, c.B}]
		if !ok {
			continue
		}
		rep.Seams++
		r := CorridorSeam{Seam: c.A + " / " + c.B, GapA: gp[0], GapB: gp[1]}
		r.Want = corrMin
		if gp[0] > 0 && gp[1] > 0 {
			r.Want = min(corrMaxW, max(corrMin, min(gp[0], gp[1])))
		}
		g, _ := pairSeam(w, c.A, c.B)
		j := valleyJoin{entry: "corridor", kind: "crossing", maps: []string{c.A, c.B}, from: c.ArriveA, to: c.ArriveB}
		path := joinPath(w, z, j)
		if path == nil {
			r.Skip = "no A* path between the arrivals"
			rep.Results = append(rep.Results, r)
			continue
		}
		rows := corridorRows(g, path)
		r.Before, r.Measured = narrowest(w, z, g, rows)
		r.PathBefore = checkJoin(w, z, j)
		r.Path = r.PathBefore
		r.After = r.Before
		if r.Before+corrTol < float64(r.Want) {
			ma, mb := w.Maps[g.a], w.Maps[g.b]
			ha, wa := append([]float32(nil), ma.Height...), append([]byte(nil), ma.Walk...)
			hb, wb := append([]float32(nil), mb.Height...), append([]byte(nil), mb.Walk...)
			r.Rows, r.Cells = g.openCorridor(w, z, rows, r.Want)
			r.Widened = r.Cells > 0
			r.After, _ = narrowest(w, z, g, rows)
			r.Path = checkJoin(w, z, j)
			// an opening that loses the walk or makes it steeper is put back
			if r.PathBefore.Found && (!r.Path.Found || r.Path.MaxStep > math.Max(r.PathBefore.MaxStep, corrStep)+0.01) {
				copy(ma.Height, ha)
				copy(ma.Walk, wa)
				copy(mb.Height, hb)
				copy(mb.Walk, wb)
				r.Skip = fmt.Sprintf("put back: opening made the walk worse (step %.2f -> %.2f)", r.PathBefore.MaxStep, r.Path.MaxStep)
				r.Rows, r.Cells, r.Widened = 0, 0, false
				r.After, r.Path = r.Before, r.PathBefore
			}
		}
		if r.Widened {
			rep.Widened++
		}
		if r.After+corrTol < float64(r.Want) {
			rep.Narrow++
			for _, n := range []string{c.A, c.B} {
				if fixedTerrain(w.Maps[n]) && r.Skip == "" {
					r.Skip = "still narrow: " + n + " is a city, only the field side was opened"
				}
			}
		}
		rep.Results = append(rep.Results, r)
	}
	for _, r := range rep.Results {
		if r.Cells == 0 {
			continue
		}
		for _, n := range strings.Split(r.Seam, " / ") {
			m := w.Maps[n]
			m.Walkable = 0
			for _, v := range m.Walk {
				if v != 0 {
					m.Walkable++
				}
			}
		}
	}
	return rep
}

// openCorridor makes every band row walkable for want cells across the
// path at the path's floor height.
func (g blendSeam) openCorridor(w *World, z map[string]float64, rows map[int][2]float64, want int) (int, int) {
	nrows, cells := 0, 0
	cg := newCellGrid(w, z, []string{g.a, g.b})
	type edit struct {
		s, t int
		h, f float64
		open bool
	}
	var edits []edit
	for s, r := range rows {
		cw, lo, hi := g.crossWidth(w, cg, s, r[0], r[1])
		if cw+corrTol >= float64(want) || cw == 0 {
			continue
		}
		nrows++
		// the floor carries on from the edge of the walkable run
		hLo, okL := g.owner(w, z, s, lo)
		hHi, okH := g.owner(w, z, s, hi)
		if !okL || !okH {
			continue
		}
		half := (float64(want) + 0.5) * sec(r[1]) / 2
		a, b := r[0]-half, r[0]+half
		for t := int(math.Floor(a - corrFade)); t <= int(math.Ceil(b+corrFade)); t++ {
			if t >= lo && t <= hi {
				continue
			}
			floor := hLo
			if t > hi {
				floor = hHi
			}
			d := math.Max(a-float64(t), float64(t)-b)
			f := 1.0
			if d > 0 {
				f = 1 - smoothstep(d/corrFade)
			}
			edits = append(edits, edit{s, t, floor, f, d <= 0})
		}
	}
	opened := map[string]map[int]bool{}
	for _, e := range edits {
		for _, n := range []string{g.a, g.b} {
			i, ok := g.cellAt(w, n, e.s, e.t)
			if !ok {
				continue
			}
			m := w.Maps[n]
			if isWater(m, i) || fixedTerrain(m) {
				continue
			}
			if m.Smoothed == nil {
				m.Smoothed = map[int]float32{}
			}
			if _, had := m.Smoothed[i]; !had {
				m.Smoothed[i] = m.Height[i]
			}
			m.Height[i] += float32(e.f * (e.h - z[n] - float64(m.Height[i])))
			if e.open && m.Walk[i] == 0 {
				m.Walk[i] = 1
				cells++
			}
			if e.open {
				if opened[n] == nil {
					opened[n] = map[int]bool{}
				}
				opened[n][i] = true
			}
		}
	}
	// the opened floor is relaxed toward its walkable neighbours, so rows
	// whose edges sat at different heights do not leave steps between them
	for n, set := range opened {
		m := w.Maps[n]
		for it := 0; it < corrRelax; it++ {
			next := map[int]float32{}
			for i := range set {
				x, y := i%m.W, i/m.W
				var sum float64
				c := 0
				for dy := -1; dy <= 1; dy++ {
					for dx := -1; dx <= 1; dx++ {
						if m.walk(x+dx, y+dy) {
							sum += float64(m.Height[(y+dy)*m.W+x+dx])
							c++
						}
					}
				}
				if c > 0 {
					next[i] = float32(sum / float64(c))
				}
			}
			for i, v := range next {
				m.Height[i] = v
			}
		}
	}
	return nrows, cells
}

func (r CorridorReport) summary() string {
	return fmt.Sprintf("%d crossings: %d widened, %d still under their width", r.Seams, r.Widened, r.Narrow)
}

func (r CorridorReport) markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "## Crossing width (t448u)\n\n%s. Width = max(%d, min(gap A, gap B)), capped at %d.\n\n| seam | gap A | gap B | width | narrowest before | after | rows widened | cells opened | A* |\n|---|---|---|---|---|---|---|---|---|\n", r.summary(), corrMin, corrMaxW)
	for _, s := range r.Results {
		if s.Skip != "" {
			fmt.Fprintf(&b, "| %s | %d | %d | %d | | | | | %s |\n", s.Seam, s.GapA, s.GapB, s.Want, s.Skip)
			continue
		}
		fmt.Fprintf(&b, "| %s | %d | %d | %d | %.1f | %.1f | %d | %d | %v %.2f |\n", s.Seam, s.GapA, s.GapB, s.Want, s.Before, s.After, s.Rows, s.Cells, s.Path.Found, s.Path.MaxStep)
	}
	b.WriteString("\n")
	return b.String()
}
