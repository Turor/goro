package main

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// Cliff matching (t427u): at every crossing the cliffs that run toward the
// shared border on both maps are paired and joined, so a valley wall on one
// map carries on as the same wall on the other. For each seam a profile row
// is read on each side, depth cells from the seam line inside the map that
// owns it; walls on a row are runs of blocked or steep cells. Walls are
// sorted outward from the entrance on each side and paired in that order
// (nearest with nearest, so the lower tier meets the lower tier and the
// higher the higher), when they rise the same way. The band between the two
// rows is then rebuilt as a 1D morph of the two rows: the wall edges and the
// entrance are control points whose positions slide linearly from one row to
// the other, every cell takes the two rows' heights at its matched positions,
// and walkability comes from the nearer row. The entrance corridor stays
// walkable and the crossing is A*-checked before and after; a seam whose walk
// gets worse is put back.

const (
	cliffSlope      = 1.2 // height per cell that counts as a wall cell
	cliffRelief     = 4.0 // least height a wall run stands over its ground
	cliffMaxW       = 30  // widest wall run
	cliffReach      = 80  // walls considered on each side of the entrance
	cliffPerSide    = 4   // nearest walls per side
	cliffMargin     = 12  // fade of the morph window along the seam
	cliffCorr       = 3   // half width of the kept entrance corridor
	cliffStepTol    = 3.0 // A* step tolerance (as pathMaxStep)
	cliffEdgeRelief = 1.0 // least height step at a floor edge that reads as a cliff
	cliffRowCost    = 16  // band rows that cost as much as one pair
	cliffTries      = 4   // depth choices tried before a seam is left alone
)

var cliffDepths = []int{4, 7, 10, 14, 18, 24, 30, 36}

// CliffWall is one wall run on a profile row (world cells along the seam).
type CliffWall struct {
	Kind string  `json:"kind"`           // edge: floor meets blocked ground; slope: a steep ramp
	Into int     `json:"into,omitempty"` // edge: +1 floor to blocked along +t, -1 blocked to floor
	T0   int     `json:"t0"`
	T1   int     `json:"t1"`
	Lo   float64 `json:"ground"` // lower ground beside the run
	Hi   float64 `json:"top"`    // highest cell of the run or the ground past it
	Rise float64 `json:"rise"`   // ground after - ground before (along +t)
	Side int     `json:"side"`   // -1 before the entrance along t, +1 after
	Dist int     `json:"dist"`   // cells from the entrance
}

// CliffPair is a wall on A joined to a wall on B.
type CliffPair struct {
	Side  string    `json:"side"` // "low" (-t) or "high" (+t) side of the entrance
	Tier  int       `json:"tier"` // 0 = nearest the entrance
	A     CliffWall `json:"a"`
	B     CliffWall `json:"b"`
	Shift int       `json:"shift"` // centre B - centre A along the seam
	// continuity across the band after the morph
	MinRise float64 `json:"min_rise"` // least wall relief on any band row (no gap)
	EndRise float64 `json:"end_rise"` // least relief of the two end rows
	MaxStep float64 `json:"max_step"` // steepest row-to-row step on the wall's top and foot lines
	Ok      bool    `json:"continuous"`
}

// CliffSeam is the result of one seam.
type CliffSeam struct {
	Seam       string      `json:"seam"`
	A          string      `json:"a"`
	B          string      `json:"b"`
	Axis       string      `json:"axis"`
	Line       int         `json:"line"`
	Depth      [2]int      `json:"depth"`    // profile rows: cells from the seam line on A and on B
	Entrance   [2]int      `json:"entrance"` // along-seam cell of the entrance on A's and B's row
	WallsA     int         `json:"walls_a"`
	WallsB     int         `json:"walls_b"`
	Pairs      []CliffPair `json:"pairs,omitempty"`
	UnmatchedA int         `json:"unmatched_a"`
	UnmatchedB int         `json:"unmatched_b"`
	Cells      int         `json:"cells_moved"`
	Before     PathCheck   `json:"path_before"`
	After      PathCheck   `json:"path_after"`
	Reverted   bool        `json:"reverted,omitempty"`
	KeptPath   bool        `json:"kept_old_path,omitempty"` // the old A* path's cells were kept walkable
	Skip       string      `json:"skip,omitempty"`
}

// CliffReport sums the pass over the world.
type CliffReport struct {
	Seams      int         `json:"seams"`
	Paired     int         `json:"seams_paired"`
	Pairs      int         `json:"pairs"`
	Unmatched  int         `json:"seams_with_unmatched"`
	NoWalls    int         `json:"seams_without_walls"`
	Reverted   int         `json:"seams_reverted"`
	Skipped    int         `json:"seams_skipped"`
	Continuous int         `json:"pairs_continuous"`
	Results    []CliffSeam `json:"results"`
}

type cliffRow struct {
	t0 int
	h  []float64
	wk []bool
	ok []bool
}

func (r cliffRow) at(t float64) (float64, bool) {
	i := t - float64(r.t0)
	k := int(math.Floor(i))
	if k < 0 || k >= len(r.h) {
		return 0, false
	}
	if k+1 >= len(r.h) || !r.ok[k+1] {
		return r.h[k], r.ok[k]
	}
	if !r.ok[k] {
		return r.h[k+1], true
	}
	f := i - float64(k)
	return r.h[k]*(1-f) + r.h[k+1]*f, true
}

func (r cliffRow) walkAt(t float64) bool {
	k := int(math.Round(t)) - r.t0
	return k >= 0 && k < len(r.wk) && r.wk[k] && r.ok[k]
}

// row reads map n's own surface on cross position s over the seam span.
func (g blendSeam) row(w *World, z map[string]float64, n string, s int) cliffRow {
	r := cliffRow{t0: g.t0}
	for t := g.t0; t <= g.t1; t++ {
		h, ok := g.h(w, z, n, s, t)
		if ok {
			i, _ := g.cellAt(w, n, s, t)
			if isWater(w.Maps[n], i) {
				ok = false
			}
		}
		r.h = append(r.h, h)
		r.ok = append(r.ok, ok)
		r.wk = append(r.wk, ok && g.walk(w, n, s, t))
	}
	return r
}

// walls finds the wall lines that cross a row: the edges between walkable
// floor and blocked ground (a valley wall or the foot of a terrace) and the
// steep ramps inside either. e is the entrance (along-seam cell).
func (r cliffRow) walls(e int) []CliffWall {
	n := len(r.h)
	wk := make([]bool, n)
	copy(wk, r.wk)
	// drop one-cell holes and specks of floor
	for i := 1; i+1 < n; i++ {
		if !wk[i] && wk[i-1] && wk[i+1] {
			wk[i] = true
		}
	}
	for i := 0; i < n; {
		j := i
		for j < n && wk[j] == wk[i] {
			j++
		}
		if wk[i] && j-i <= 2 && i > 0 && j < n {
			for k := i; k < j; k++ {
				wk[k] = false
			}
		}
		i = j
	}
	hAvg := func(i, dir int) float64 {
		sum, c := 0.0, 0
		for k := 0; k < 3; k++ {
			j := i + dir*k
			if j >= 0 && j < n && r.ok[j] {
				sum += r.h[j]
				c++
			}
		}
		if c == 0 {
			return 0
		}
		return sum / float64(c)
	}
	var out []CliffWall
	add := func(cw CliffWall) {
		c := (cw.T0 + cw.T1) / 2
		if c < e {
			cw.Side, cw.Dist = -1, e-cw.T1
		} else {
			cw.Side, cw.Dist = 1, cw.T0-e
		}
		if cw.Dist >= 0 && cw.Dist <= cliffReach {
			cw.Lo, cw.Hi, cw.Rise = round2(cw.Lo), round2(cw.Hi), round2(cw.Rise)
			out = append(out, cw)
		}
	}
	var edges []int
	for i := 1; i < n; i++ {
		if !r.ok[i] || !r.ok[i-1] || wk[i] == wk[i-1] {
			continue
		}
		edges = append(edges, i)
		a, b := hAvg(i-1, -1), hAvg(i, 1)
		into := 1 // floor -> blocked along +t
		if wk[i] {
			into = -1
		}
		if math.Abs(a-b) < cliffEdgeRelief {
			continue
		}
		add(CliffWall{Kind: "edge", Into: into, T0: r.t0 + i, T1: r.t0 + i, Lo: math.Min(a, b), Hi: math.Max(a, b), Rise: b - a})
	}
	// steep ramps away from the edges
	st := func(k int) bool {
		return k > 0 && k+1 < n && r.ok[k-1] && r.ok[k+1] && math.Abs(r.h[k+1]-r.h[k-1])/2 > cliffSlope
	}
	for i := 1; i+1 < n; {
		if !st(i) {
			i++
			continue
		}
		j := i
		for j+1 < n-1 && st(j+1) {
			j++
		}
		near := false
		for _, ed := range edges {
			if ed >= i-3 && ed <= j+3 {
				near = true
			}
		}
		a, b := hAvg(i-1, -1), hAvg(j+1, 1)
		if !near && j-i+1 <= cliffMaxW && math.Abs(b-a) >= cliffRelief {
			add(CliffWall{Kind: "slope", T0: r.t0 + i, T1: r.t0 + j, Lo: math.Min(a, b), Hi: math.Max(a, b), Rise: b - a})
		}
		i = j + 1
	}
	return out
}

// entrance is the centre of the floor run nearest the portal cell p.
func (r cliffRow) entrance(p int) int {
	best, bd := p, cliffReach/2+1
	for i := 0; i < len(r.wk); {
		if !r.wk[i] {
			i++
			continue
		}
		j := i
		for j+1 < len(r.wk) && r.wk[j+1] {
			j++
		}
		t0, t1 := r.t0+i, r.t0+j
		d := 0
		if p < t0 {
			d = t0 - p
		} else if p > t1 {
			d = p - t1
		}
		if d < bd && j-i >= 2 {
			best, bd = (t0+t1)/2, d
		}
		i = j + 1
	}
	return best
}

// sameRise: two walls are the same wall line when they are the same kind,
// face the same way and rise the same way (an edge step under
// 2*cliffEdgeRelief reads as level and goes with either).
func sameRise(a, b CliffWall) bool {
	if a.Kind != b.Kind || a.Into != b.Into {
		return false
	}
	if a.Kind == "edge" && (math.Abs(a.Rise) < 2*cliffEdgeRelief || math.Abs(b.Rise) < 2*cliffEdgeRelief) {
		return true
	}
	return a.Rise*b.Rise > 0
}

// pairWalls pairs the walls of one side, nearest first.
func pairWalls(as, bs []CliffWall, maxShift int) ([]CliffPair, int, int) {
	sort.Slice(as, func(i, j int) bool { return as[i].Dist < as[j].Dist })
	sort.Slice(bs, func(i, j int) bool { return bs[i].Dist < bs[j].Dist })
	if len(as) > cliffPerSide {
		as = as[:cliffPerSide]
	}
	if len(bs) > cliffPerSide {
		bs = bs[:cliffPerSide]
	}
	ok := func(a, b CliffWall) bool {
		d := (b.T0 + b.T1 - a.T0 - a.T1) / 2
		return sameRise(a, b) && abs(d) <= maxShift
	}
	var out []CliffPair
	i, j := 0, 0
	for i < len(as) && j < len(bs) {
		switch {
		case ok(as[i], bs[j]):
		case j+1 < len(bs) && ok(as[i], bs[j+1]):
			j++
		case i+1 < len(as) && ok(as[i+1], bs[j]):
			i++
		default:
			i, j = i+1, j+1
			continue
		}
		out = append(out, CliffPair{Tier: len(out), A: as[i], B: bs[j], Shift: (bs[j].T0 + bs[j].T1 - as[i].T0 - as[i].T1) / 2})
		i, j = i+1, j+1
	}
	return out, len(as) - len(out), len(bs) - len(out)
}

// cliffPlan pairs the walls of the two rows at depth d.
func cliffPlan(ra, rb cliffRow, ea, eb, band int) ([]CliffPair, int, int, int, int) {
	wa, wb := ra.walls(ea), rb.walls(eb)
	maxShift := max(12, band)
	var pairs []CliffPair
	ua, ub := 0, 0
	for _, side := range []int{-1, 1} {
		var as, bs []CliffWall
		for _, c := range wa {
			if c.Side == side {
				as = append(as, c)
			}
		}
		for _, c := range wb {
			if c.Side == side {
				bs = append(bs, c)
			}
		}
		ps, xa, xb := pairWalls(as, bs, maxShift)
		for k := range ps {
			ps[k].Side = map[int]string{-1: "low", 1: "high"}[side]
		}
		pairs = append(pairs, ps...)
		ua, ub = ua+xa, ub+xb
	}
	return pairs, ua, ub, len(wa), len(wb)
}

// cliffCtrl builds monotonic control points (A position, B position).
func cliffCtrl(pairs []CliffPair, ea, eb, lo, hi int) ([][2]float64, []CliffPair) {
	for {
		pts := [][2]float64{{float64(ea), float64(eb)}}
		for _, p := range pairs {
			pts = append(pts, [2]float64{float64(p.A.T0), float64(p.B.T0)})
			if p.A.T1 > p.A.T0 && p.B.T1 > p.B.T0 {
				pts = append(pts, [2]float64{float64(p.A.T1), float64(p.B.T1)})
			}
		}
		sort.Slice(pts, func(i, j int) bool { return pts[i][0] < pts[j][0] })
		mn, mx := math.Inf(1), math.Inf(-1)
		for _, p := range pts {
			mn, mx = math.Min(mn, math.Min(p[0], p[1])), math.Max(mx, math.Max(p[0], p[1]))
		}
		a := math.Max(float64(lo), mn-cliffMargin)
		b := math.Min(float64(hi), mx+cliffMargin)
		pts = append([][2]float64{{a, a}}, append(pts, [2]float64{b, b})...)
		bad := -1
		for i := 1; i < len(pts); i++ {
			if pts[i][0] <= pts[i-1][0] || pts[i][1] <= pts[i-1][1] {
				bad = i
				break
			}
		}
		if bad < 0 {
			return pts, pairs
		}
		if len(pairs) == 0 {
			return nil, nil
		}
		// drop the pair farthest from the entrance and retry
		far := 0
		for k, p := range pairs {
			if p.A.Dist+p.B.Dist > pairs[far].A.Dist+pairs[far].B.Dist {
				far = k
			}
		}
		pairs = append(pairs[:far:far], pairs[far+1:]...)
	}
}

// morphAt maps along-seam position t on the row at fraction u to positions on A's and B's rows.
func morphAt(pts [][2]float64, u, t float64) (float64, float64, bool) {
	at := func(k int) float64 { return pts[k][0]*(1-u) + pts[k][1]*u }
	for k := 0; k+1 < len(pts); k++ {
		c0, c1 := at(k), at(k+1)
		if t >= c0 && t <= c1 && c1 > c0 {
			f := (t - c0) / (c1 - c0)
			return pts[k][0] + f*(pts[k+1][0]-pts[k][0]), pts[k][1] + f*(pts[k+1][1]-pts[k][1]), true
		}
	}
	return 0, 0, false
}

type cliffUndo struct {
	m     *MapInfo
	i     int
	h     float32
	walk  byte
	fresh bool // the Smoothed entry was added here
}

// matchCliffs runs the pass over every crossing of w.
func matchCliffs(w *World, z map[string]float64) CliffReport {
	var rep CliffReport
	for _, c := range w.Crossings {
		_, pa := w.Pos[c.A]
		_, pb := w.Pos[c.B]
		if !pa || !pb {
			continue
		}
		rep.Seams++
		r := cliffSeam(w, z, c)
		switch {
		case r.Skip != "":
			rep.Skipped++
		case r.Reverted:
			rep.Reverted++
		case len(r.Pairs) > 0:
			rep.Paired++
			rep.Pairs += len(r.Pairs)
			for _, p := range r.Pairs {
				if p.Ok {
					rep.Continuous++
				}
			}
		case r.WallsA+r.WallsB == 0:
			rep.NoWalls++
		}
		if r.Skip == "" && (r.UnmatchedA > 0 || r.UnmatchedB > 0) {
			rep.Unmatched++
		}
		rep.Results = append(rep.Results, r)
	}
	// the morph moves walkability; keep the per-map counts true
	for _, r := range rep.Results {
		if r.Cells == 0 {
			continue
		}
		for _, n := range []string{r.A, r.B} {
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

func cliffSeam(w *World, z map[string]float64, c *Crossing) CliffSeam {
	r := CliffSeam{Seam: c.A + " / " + c.B, A: c.A, B: c.B}
	for _, n := range []string{c.A, c.B} {
		if m := w.Maps[n]; m.Lake != nil || m.Class == "fill" {
			r.Skip = n + " is a lake or fill"
			return r
		}
	}
	g, ok := pairSeam(w, c.A, c.B)
	if !ok {
		r.Skip = "no overlap"
		return r
	}
	r.A, r.B, r.Line = g.a, g.b, g.line
	r.Axis = map[bool]string{true: "x", false: "y"}[g.crossX]
	along := func(n string, p Pt) int {
		q := w.Pos[n].Add(p)
		if g.crossX {
			return q.Y
		}
		return q.X
	}
	pa, pb := c.PortalA, c.PortalB
	if g.a != c.A {
		pa, pb = pb, pa
	}
	pta, ptb := along(g.a, pa), along(g.b, pb)
	// the profile rows: each side's depth is searched on its own (a wall can
	// stop short of the border on one map), scored by pairs less a cost per
	// row of the band, so the band stays as short as the walls allow
	rowsA, rowsB := map[int]cliffRow{}, map[int]cliffRow{}
	depthsA, depthsB := cliffDepths, cliffDepths
	// a city is never edited (t455u): its profile row is its own edge row at
	// the cut, so the band starts on the city's terrain and only the field moves
	if fixedTerrain(w.Maps[g.a]) {
		depthsA = []int{0}
	}
	if fixedTerrain(w.Maps[g.b]) {
		depthsB = []int{0}
	}
	for _, d := range append(append([]int(nil), cliffDepths...), 0) {
		if ra := g.row(w, z, g.a, g.line-d); hasRow(ra) {
			rowsA[d] = ra
		}
		if rb := g.row(w, z, g.b, g.line+1+d); hasRow(rb) {
			rowsB[d] = rb
		}
	}
	type cand struct {
		da, db, ua, ub, wa, wb int
		ps                     []CliffPair
		sc                     float64
	}
	var cands []cand
	for _, da := range depthsA {
		ra, ok := rowsA[da]
		if !ok {
			continue
		}
		for _, db := range depthsB {
			rb, ok := rowsB[db]
			if !ok {
				continue
			}
			ea, eb := ra.entrance(pta), rb.entrance(ptb)
			ps, ua, ub, wa, wb := cliffPlan(ra, rb, ea, eb, da+db)
			cands = append(cands, cand{da, db, ua, ub, wa, wb, ps, float64(len(ps)) - float64(da+db)/cliffRowCost})
		}
	}
	if len(cands) == 0 {
		r.Skip = "no profile rows"
		return r
	}
	sort.SliceStable(cands, func(i, j int) bool { return cands[i].sc > cands[j].sc })
	ends := crossJoin(w, c, g)
	tried := 0
	var beforePath []Pt
	for _, cd := range cands {
		r.Depth, r.UnmatchedA, r.UnmatchedB, r.WallsA, r.WallsB = [2]int{cd.da, cd.db}, cd.ua, cd.ub, cd.wa, cd.wb
		r.Pairs, r.Cells, r.Reverted, r.KeptPath = nil, 0, false, false
		if len(cd.ps) == 0 {
			return r
		}
		if tried == cliffTries {
			r.Reverted = true
			return r
		}
		tried++
		sa, sb := g.line-cd.da, g.line+1+cd.db
		ra, rb := rowsA[cd.da], rowsB[cd.db]
		ea, eb := ra.entrance(pta), rb.entrance(ptb)
		r.Entrance = [2]int{ea, eb}
		pts, pairs := cliffCtrl(append([]CliffPair(nil), cd.ps...), ea, eb, g.t0, g.t1)
		if pts == nil || len(pairs) == 0 {
			continue
		}
		r.UnmatchedA += len(cd.ps) - len(pairs)
		r.UnmatchedB += len(cd.ps) - len(pairs)
		if tried == 1 {
			r.Before = checkJoin(w, z, ends)
			beforePath = joinPath(w, z, ends)
		}
		undo, moved := cliffMorph(w, z, g, ra, rb, pts, ea, eb, sa, sb)
		undo = append(undo, cliffHold(w, z, g, pairs, sa, sb)...)
		r.After = checkJoin(w, z, ends)
		if r.Before.Found && !r.After.Found && len(beforePath) > 0 {
			// the band cut the old way through (an arrival inside the band):
			// keep the cells of the old path walkable
			undo = append(undo, cliffKeepPath(w, g, beforePath, sa, sb)...)
			r.After = checkJoin(w, z, ends)
			r.KeptPath = true
		}
		if r.Before.Found && (!r.After.Found || r.After.MaxStep > math.Max(r.Before.MaxStep, cliffStepTol)) {
			for k := len(undo) - 1; k >= 0; k-- {
				u := undo[k]
				u.m.Height[u.i], u.m.Walk[u.i] = u.h, u.walk
				if u.fresh {
					delete(u.m.Smoothed, u.i)
				}
			}
			r.Reverted = true
			continue
		}
		r.Cells = moved
		for k := range pairs {
			pairs[k] = cliffContinuity(w, z, g, pairs[k], sa, sb)
		}
		r.Pairs = pairs
		return r
	}
	r.Reverted = true
	return r
}

// cliffMorph rebuilds the band between rows sa and sb (exclusive) as the
// morph of rows ra and rb through the control points.
func cliffMorph(w *World, z map[string]float64, g blendSeam, ra, rb cliffRow, pts [][2]float64, ea, eb, sa, sb int) ([]cliffUndo, int) {
	var undo []cliffUndo
	moved := map[Pt]bool{}
	lo, hi := int(math.Ceil(pts[0][0])), int(math.Floor(pts[len(pts)-1][0]))
	for s := sa + 1; s < sb; s++ {
		f := float64(s-sa) / float64(sb-sa)
		u := smoothstep(f)
		for t := lo; t <= hi; t++ {
			ta, tb, ok := morphAt(pts, u, float64(t))
			if !ok {
				continue
			}
			ha, okA := ra.at(ta)
			hb, okB := rb.at(tb)
			if !okA || !okB {
				continue
			}
			hm := ha*(1-u) + hb*u
			wt := smoothstep(math.Min(1, math.Min(float64(t-lo), float64(hi-t))/cliffMargin))
			wk := ra.walkAt(ta)
			if u >= 0.5 {
				wk = rb.walkAt(tb)
			}
			ce := float64(ea)*(1-u) + float64(eb)*u
			if math.Abs(float64(t)-ce) <= cliffCorr && ra.walkAt(float64(ea)) && rb.walkAt(float64(eb)) {
				wk = true
			}
			for _, n := range []string{g.a, g.b} {
				i, ok := g.cellAt(w, n, s, t)
				if !ok {
					continue
				}
				m := w.Maps[n]
				if isWater(m, i) || m.Road[i] || fixedTerrain(m) {
					continue
				}
				nh := float32(float64(m.Height[i]) + wt*(hm-z[n]-float64(m.Height[i])))
				nw := m.Walk[i]
				if wt >= 0.5 {
					nw = map[bool]byte{true: 1, false: 0}[wk]
				}
				if nh == m.Height[i] && nw == m.Walk[i] {
					continue
				}
				if m.Smoothed == nil {
					m.Smoothed = map[int]float32{}
				}
				_, had := m.Smoothed[i]
				undo = append(undo, cliffUndo{m, i, m.Height[i], m.Walk[i], !had})
				if !had {
					m.Smoothed[i] = m.Height[i]
				}
				m.Height[i], m.Walk[i] = nh, nw
				moved[Pt{s, t}] = true
			}
		}
	}
	return undo, len(moved)
}

func hasRow(r cliffRow) bool {
	n := 0
	for _, ok := range r.ok {
		if ok {
			n++
		}
	}
	return n >= 20
}

// crossJoin is the A* check of a crossing: arrival on A to arrival on B.
func crossJoin(w *World, c *Crossing, g blendSeam) valleyJoin {
	return valleyJoin{entry: "cliffs", kind: "cliff", maps: []string{c.A, c.B}, from: c.ArriveA, to: c.ArriveB}
}

// cliffContinuity follows a pair's wall across the band on the one surface:
// on every row the wall's relief (top - foot within its slid window) must
// stay near the ends' relief, and the top and foot lines must not step.
func cliffContinuity(w *World, z map[string]float64, g blendSeam, p CliffPair, sa, sb int) CliffPair {
	relief := func(s int, c0, c1 float64) (float64, float64, float64) {
		top, foot := math.Inf(-1), math.Inf(1)
		for t := int(math.Floor(c0)) - 3; t <= int(math.Ceil(c1))+3; t++ {
			h, ok := g.owner(w, z, s, t)
			if !ok {
				continue
			}
			top, foot = math.Max(top, h), math.Min(foot, h)
		}
		return top - foot, top, foot
	}
	p.MinRise = math.Inf(1)
	var pt, pf float64
	for s := sa; s <= sb; s++ {
		u := smoothstep(float64(s-sa) / float64(sb-sa))
		c0 := float64(p.A.T0)*(1-u) + float64(p.B.T0)*u
		c1 := float64(p.A.T1)*(1-u) + float64(p.B.T1)*u
		rl, top, foot := relief(s, c0, c1)
		if s == sa || s == sb {
			if s == sa {
				p.EndRise = rl
			} else {
				p.EndRise = math.Min(p.EndRise, rl)
			}
		}
		p.MinRise = math.Min(p.MinRise, rl)
		if s > sa {
			p.MaxStep = math.Max(p.MaxStep, math.Max(math.Abs(top-pt), math.Abs(foot-pf)))
		}
		pt, pf = top, foot
	}
	p.MinRise, p.EndRise, p.MaxStep = round2(p.MinRise), round2(p.EndRise), round2(p.MaxStep)
	p.Ok = p.MinRise >= 0.5*p.EndRise && p.MaxStep <= cliffStepLimit(p.EndRise)
	return p
}

func (r CliffReport) summary() string {
	return fmt.Sprintf("%d seams: %d with paired cliffs (%d pairs, %d continuous), %d with unmatched cliffs, %d without walls near the entrance, %d put back (walk got worse), %d skipped",
		r.Seams, r.Paired, r.Pairs, r.Continuous, r.Unmatched, r.NoWalls, r.Reverted, r.Skipped)
}

// joinPath is the A* path of a join (world cells), nil when there is none.
func joinPath(w *World, z map[string]float64, j valleyJoin) []Pt {
	g := newCellGrid(w, z, j.maps)
	a, b := j.worldEnds(w)
	a, b = snapWalk(w, j.maps[0], a, 12), snapWalk(w, j.maps[len(j.maps)-1], b, 12)
	cost := func(p Pt) float64 {
		if ok, _, _ := g.walk(p, 0); ok {
			return 1
		}
		return -1
	}
	if cost(a) < 0 || cost(b) < 0 {
		return nil
	}
	path, _ := g.astar(a, b, cost)
	return path
}

// cliffKeepPath makes the band cells on and beside a path walkable again.
func cliffKeepPath(w *World, g blendSeam, path []Pt, sa, sb int) []cliffUndo {
	var undo []cliffUndo
	for _, p := range path {
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				q := Pt{p.X + dx, p.Y + dy}
				s, t := q.Y, q.X
				if g.crossX {
					s, t = q.X, q.Y
				}
				if s <= sa || s >= sb {
					continue
				}
				for _, n := range []string{g.a, g.b} {
					if i, ok := g.cellAt(w, n, s, t); ok && w.Maps[n].Walk[i] == 0 && !fixedTerrain(w.Maps[n]) {
						m := w.Maps[n]
						undo = append(undo, cliffUndo{m, i, m.Height[i], 0, false})
						m.Walk[i] = 1
					}
				}
			}
		}
	}
	return undo
}

// wallStep is a wall's signed height from its floor side to its wall side
// (edges: floor to blocked; slopes: -t to +t), and the side's direction.
func wallStep(c CliffWall) (float64, int) {
	if c.Kind == "edge" && c.Into < 0 {
		return -c.Rise, -1
	}
	return c.Rise, 1
}

// cliffHold keeps every paired wall standing across the band: on each row
// the wall's step (wall side less floor side, beside the slid wall line) is
// pulled up to the step interpolated between the two ends. When the ends
// rise opposite ways (a wall up on one map, a ditch on the other) the larger
// end's sense is kept all the way across, so the wall never fades out.
func cliffHold(w *World, z map[string]float64, g blendSeam, pairs []CliffPair, sa, sb int) []cliffUndo {
	var undo []cliffUndo
	for _, p := range pairs {
		da, dir := wallStep(p.A)
		db, _ := wallStep(p.B)
		sign := 1.0
		if math.Abs(db) > math.Abs(da) {
			sign = math.Copysign(1, db)
		} else {
			sign = math.Copysign(1, da)
		}
		for s := sa + 1; s < sb; s++ {
			u := smoothstep(float64(s-sa) / float64(sb-sa))
			want := sign * (math.Abs(da)*(1-u) + math.Abs(db)*u)
			if da*db > 0 {
				want = da*(1-u) + db*u
			}
			// wall line on this row: the floor side ends at c0, the wall side starts at c1
			c0 := math.Round(float64(p.A.T0)*(1-u) + float64(p.B.T0)*u)
			c1 := math.Round(float64(p.A.T1)*(1-u) + float64(p.B.T1)*u)
			if dir < 0 {
				c0, c1 = c1, c0
			}
			mean := func(from float64, step int) (float64, bool) {
				sum, n := 0.0, 0
				for k := 1; k <= 3; k++ {
					if h, ok := g.owner(w, z, s, int(from)+step*k); ok {
						sum += h
						n++
					}
				}
				return sum / float64(max(n, 1)), n > 0
			}
			hf, okF := mean(c0, -dir)
			hw, okW := mean(c1, dir)
			if !okF || !okW {
				continue
			}
			cur := hw - hf
			if math.Abs(want) < cliffEdgeRelief || (cur*want > 0 && math.Abs(cur) >= 0.8*math.Abs(want)) {
				continue
			}
			dv := want - cur
			for k := 0; k <= 8; k++ {
				f := 1.0
				if k > 4 {
					f = 1 - smoothstep(float64(k-4)/4)
				}
				t := int(c1) + dir*k
				for _, n := range []string{g.a, g.b} {
					i, ok := g.cellAt(w, n, s, t)
					if !ok {
						continue
					}
					m := w.Maps[n]
					if isWater(m, i) || m.Road[i] || m.Walk[i] != 0 || fixedTerrain(m) {
						continue
					}
					if m.Smoothed == nil {
						m.Smoothed = map[int]float32{}
					}
					_, had := m.Smoothed[i]
					undo = append(undo, cliffUndo{m, i, m.Height[i], m.Walk[i], !had})
					if !had {
						m.Smoothed[i] = m.Height[i]
					}
					m.Height[i] += float32(dv * f)
				}
			}
		}
	}
	return undo
}

// cliffStepLimit is the steepest row-to-row step allowed along a joined
// wall's top and foot lines: the A* step, or a third of a tall wall.
func cliffStepLimit(rise float64) float64 { return math.Max(cliffStepTol, rise/3) }

func (r CliffReport) markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "## Cliff matching (t427u)\n\n%s.\n\n| seam | rows (A, B) | walls A/B | pairs (continuous) | unmatched A/B | cells | A* before -> after |\n|---|---|---|---|---|---|---|\n", r.summary())
	for _, s := range r.Results {
		if s.Skip != "" {
			fmt.Fprintf(&b, "| %s | | | | | | skipped: %s |\n", s.Seam, s.Skip)
			continue
		}
		ok := 0
		for _, p := range s.Pairs {
			if p.Ok {
				ok++
			}
		}
		pairs := fmt.Sprintf("%d (%d)", len(s.Pairs), ok)
		if s.Reverted {
			pairs = "put back"
		}
		walk := "-"
		if len(s.Pairs) > 0 {
			walk = fmt.Sprintf("%v %.2f -> %v %.2f", s.Before.Found, s.Before.MaxStep, s.After.Found, s.After.MaxStep)
		}
		fmt.Fprintf(&b, "| %s | %d, %d | %d/%d | %s | %d/%d | %d | %s |\n", s.Seam, s.Depth[0], s.Depth[1], s.WallsA, s.WallsB, pairs, s.UnmatchedA, s.UnmatchedB, s.Cells, walk)
	}
	b.WriteString("\n")
	return b.String()
}
