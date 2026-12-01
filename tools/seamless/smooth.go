package main

import (
	"math"
	"sort"
)

// Seam blending: at every join of a carve_region the two maps' terrain is
// blended across the seam so heights and slopes meet. The seam line runs
// down the middle of the two maps' overlap band; the map on the low side
// owns cells up to the line, the other map the cells past it. For every
// position t along the seam the jump across the line (less the slope the
// ground already has there) is split between the two maps and faded out
// with a smoothstep over a feather band on each side, so the detail of
// each map is kept and only a low-frequency correction is added. Inside
// the overlap both maps then carry the owner's heights (one surface), and
// the cells past the line are marked hidden for the viewer.

// SeamSmooth is one blended seam.
type SeamSmooth struct {
	Join     string      `json:"join"`
	A        string      `json:"a"` // low side (owns cells up to the line)
	B        string      `json:"b"`
	Axis     string      `json:"axis"` // x: the line runs north-south (cross axis x); y: east-west
	Line     int         `json:"line"` // world coordinate of the last cell A owns
	Span     [2]int      `json:"span"` // world range along the line
	Feather  int         `json:"feather"`
	Cells    int         `json:"cells_moved"`
	MaxShift float64     `json:"max_shift"`   // largest height change on a cell
	Grade    float64     `json:"blend_grade"` // steepest slope the correction adds (height per cell)
	Before   SeamProfile `json:"before"`
	After    SeamProfile `json:"after"`
}

// SeamProfile measures the ground across a seam line.
type SeamProfile struct {
	MaxStep  float64 `json:"max_step"` // max |height jump| from A's last cell to B's first, all cells
	MeanStep float64 `json:"mean_step"`
	WalkStep float64 `json:"max_walk_step"` // same where both cells are walkable
	MaxKink  float64 `json:"max_kink"`      // max |slope on A's side - slope on B's side| (per cell, over 2 cells)
	MaxSlope float64 `json:"max_slope"`     // steepest cell-to-cell slope across the line within 3 cells
	Samples  int     `json:"samples"`
	StepAt   int     `json:"step_at"`  // position along the line of the max step
	SlopeAt  [2]int  `json:"slope_at"` // cross, along position of the max slope
}

// blendSeam is the blend frame of a pair: s is the cross axis, t along.
type blendSeam struct {
	a, b   string
	crossX bool
	line   int         // A owns s <= line (the straight cut)
	cut    map[int]int // per-column cut (t -> line) of a correspondence-driven seam cut, nil: straight
	s0, s1 int         // overlap band on the cross axis
	t0, t1 int         // overlap span along the line
}

func rectOf(w *World, n string) Rect {
	p, m := w.Pos[n], w.Maps[n]
	return Rect{p.X, p.Y, p.X + m.W - 1, p.Y + m.H - 1}
}

// pairSeam finds the seam frame of two placed maps from their overlap.
func pairSeam(w *World, a, b string) (blendSeam, bool) {
	ra, rb := rectOf(w, a), rectOf(w, b)
	in := ra.Intersect(rb)
	if in.Empty() {
		return blendSeam{}, false
	}
	g := blendSeam{a: a, b: b, crossX: in.X1-in.X0 < in.Y1-in.Y0}
	ca, cb := float64(ra.X0+ra.X1), float64(rb.X0+rb.X1)
	if g.crossX {
		g.s0, g.s1, g.t0, g.t1 = in.X0, in.X1, in.Y0, in.Y1
	} else {
		g.s0, g.s1, g.t0, g.t1 = in.Y0, in.Y1, in.X0, in.X1
		ca, cb = float64(ra.Y0+ra.Y1), float64(rb.Y0+rb.Y1)
	}
	if ca > cb {
		g.a, g.b = b, a
	}
	g.line = (g.s0 + g.s1) / 2
	if g.line == g.s1 && g.s1 > g.s0 {
		g.line--
	}
	// city terrain takes precedence (t455u): a city owns the overlap up to
	// its blocked border band (cityEdge cells from its map edge), so the cut
	// and every adjustment fall on the field side
	switch fa, fb := fixedTerrain(w.Maps[g.a]), fixedTerrain(w.Maps[g.b]); {
	case fa && !fb:
		g.line = max(g.s0-1, g.s1-cityEdge)
	case fb && !fa:
		g.line = min(g.s1, g.s0-1+cityEdge)
	}
	if w.Cuts != nil {
		g.cut = w.Cuts[pairKey(g.a, g.b)]
	}
	return g, true
}

// L is the cut at column t: A owns s <= L(t).
func (g blendSeam) L(t int) int {
	if g.cut != nil {
		t = max(g.t0, min(g.t1, t))
		if v, ok := g.cut[t]; ok {
			return v
		}
	}
	return g.line
}

// lineRange is the lowest and highest cut row.
func (g blendSeam) lineRange() (int, int) {
	lo, hi := g.line, g.line
	for _, v := range g.cut {
		lo, hi = min(lo, v), max(hi, v)
	}
	return lo, hi
}

// cellAt returns map n's local index of world (s, t) in frame g.
func (g blendSeam) cellAt(w *World, n string, s, t int) (int, bool) {
	x, y := t, s
	if g.crossX {
		x, y = s, t
	}
	m := w.Maps[n]
	q := Pt{x, y}.Sub(w.Pos[n])
	if q.X < 0 || q.Y < 0 || q.X >= m.W || q.Y >= m.H {
		return 0, false
	}
	return q.Y*m.W + q.X, true
}

func (g blendSeam) h(w *World, z map[string]float64, n string, s, t int) (float64, bool) {
	i, ok := g.cellAt(w, n, s, t)
	if !ok {
		return 0, false
	}
	return z[n] + float64(w.Maps[n].Height[i]), true
}

// walk reads the map's own GAT walkability (before a blend shared it
// across the overlap).
func (g blendSeam) walk(w *World, n string, s, t int) bool {
	i, ok := g.cellAt(w, n, s, t)
	if !ok {
		return false
	}
	if o, shared := w.Maps[n].WalkOrig[i]; shared {
		return o != 0
	}
	return w.Maps[n].Walk[i] != 0
}

// owner is the height of the one surface at (s, t): A up to the line, B past it.
func (g blendSeam) owner(w *World, z map[string]float64, s, t int) (float64, bool) {
	if s <= g.L(t) {
		if v, ok := g.h(w, z, g.a, s, t); ok {
			return v, true
		}
		return g.h(w, z, g.b, s, t)
	}
	if v, ok := g.h(w, z, g.b, s, t); ok {
		return v, true
	}
	return g.h(w, z, g.a, s, t)
}

// cellFixed is a city cell the seam passes keep: everything but its border
// band and the cells an explicit plan entry already carved (a road into
// the city, which the seam smoothing may still settle).
func cellFixed(m *MapInfo, i int) bool {
	if !fixedTerrain(m) {
		return false
	}
	if _, carved := m.Carved[i]; carved {
		return false
	}
	x, y := i%m.W, i/m.W
	return min(x, y, m.W-1-x, m.H-1-y) >= cityEdge
}

// cityEdge is the border band of a city map (cells from its edge) that a
// field may cover: RO maps wall their last rows off, so it holds no content.
const cityEdge = 8

// shares is how much of a seam step each side takes: half each, or all of
// it on the field when the other side is a city (t455u).
func (g blendSeam) shares(w *World) map[string]float64 {
	fa, fb := fixedTerrain(w.Maps[g.a]), fixedTerrain(w.Maps[g.b])
	switch {
	case fa && !fb:
		return map[string]float64{g.a: 0, g.b: 1}
	case fb && !fa:
		return map[string]float64{g.a: 1, g.b: 0}
	}
	return map[string]float64{g.a: 0.5, g.b: 0.5}
}

func smoothstep(x float64) float64 {
	x = math.Max(0, math.Min(1, x))
	return x * x * (3 - 2*x)
}

// profile measures the ground across g's line.
func (g blendSeam) profile(w *World, z map[string]float64) SeamProfile {
	var p SeamProfile
	var sum float64
	for t := g.t0; t <= g.t1; t++ {
		line := g.L(t)
		ha, okA := g.h(w, z, g.a, line, t)
		hb, okB := g.h(w, z, g.b, line+1, t)
		if !okA || !okB {
			continue
		}
		p.Samples++
		j := math.Abs(hb - ha)
		sum += j
		if j > p.MaxStep {
			p.MaxStep, p.StepAt = j, t
		}
		if g.walk(w, g.a, line, t) && g.walk(w, g.b, line+1, t) {
			p.WalkStep = math.Max(p.WalkStep, j)
		}
		ha2, ok2 := g.h(w, z, g.a, line-2, t)
		hb2, ok3 := g.h(w, z, g.b, line+3, t)
		if ok2 && ok3 {
			p.MaxKink = math.Max(p.MaxKink, math.Abs((ha-ha2)/2-(hb2-hb)/2))
		}
		prev, okp := g.owner(w, z, line-3, t)
		for s := line - 2; s <= line+4; s++ {
			v, ok := g.owner(w, z, s, t)
			if ok && okp && math.Abs(v-prev) > p.MaxSlope {
				p.MaxSlope, p.SlopeAt = math.Abs(v-prev), [2]int{s, t}
			}
			prev, okp = v, ok
		}
	}
	if p.Samples > 0 {
		p.MeanStep = round2(sum / float64(p.Samples))
	}
	p.MaxStep, p.WalkStep, p.MaxKink, p.MaxSlope = round2(p.MaxStep), round2(p.WalkStep), round2(p.MaxKink), round2(p.MaxSlope)
	return p
}

// blend applies one pass of the seam blend; feather is the minimum band,
// maxFeather the widest one used to keep the correction grade <= grade.
func (g blendSeam) blend(w *World, z map[string]float64, feather, maxFeather int, grade float64, ss *SeamSmooth) {
	n := g.t1 - g.t0 + 1
	delta := make([]float64, n)
	have := make([]bool, n)
	for k := 0; k < n; k++ {
		t := g.t0 + k
		line := g.L(t)
		ha, okA := g.h(w, z, g.a, line, t)
		hb, okB := g.h(w, z, g.b, line+1, t)
		if !okA || !okB {
			continue
		}
		var e float64 // slope the ground already has across the line
		if ha2, ok := g.h(w, z, g.a, line-2, t); ok {
			e += (ha - ha2) / 2
		}
		if hb2, ok := g.h(w, z, g.b, line+3, t); ok {
			e += (hb2 - hb) / 2
		}
		e = math.Max(-1, math.Min(1, e/2))
		delta[k], have[k] = hb-ha-e, true
	}
	// fill gaps from the nearest sample
	last := -1
	for k := 0; k < n; k++ {
		if have[k] {
			for j := last + 1; j < k; j++ {
				if last < 0 {
					delta[j] = delta[k]
				} else {
					delta[j] = delta[last] + (delta[k]-delta[last])*float64(j-last)/float64(k-last)
				}
			}
			last = k
		}
	}
	if last < 0 {
		return
	}
	for j := last + 1; j < n; j++ {
		delta[j] = delta[last]
	}
	// low-frequency part (window 15) and the per-cell residual
	low := make([]float64, n)
	const win = 7
	maxLow := 0.0
	for k := 0; k < n; k++ {
		var s float64
		c := 0
		for j := max(0, k-win); j <= min(n-1, k+win); j++ {
			s += delta[j]
			c++
		}
		low[k] = s / float64(c)
		maxLow = math.Max(maxLow, math.Abs(low[k]))
	}
	F := feather
	if grade > 0 {
		F = max(F, int(math.Ceil(0.75*maxLow/grade)))
	}
	if maxFeather > 0 {
		F = min(F, max(feather, maxFeather))
	}
	Fr := max(4, feather/2)
	ss.Feather = max(ss.Feather, F)
	ss.Grade = math.Max(ss.Grade, round2(0.75*maxLow/float64(F)))
	at := func(t int) (float64, float64, float64) { // low, residual, along-line taper
		k := t - g.t0
		out := 0
		if k < 0 {
			out, k = -k, 0
		} else if k >= n {
			out, k = k-n+1, n-1
		}
		return low[k], delta[k] - low[k], 1 - smoothstep(float64(out)/float64(F))
	}
	share := g.shares(w)
	move := func(n string, s, t int, d int, sign float64) {
		i, ok := g.cellAt(w, n, s, t)
		if !ok {
			return
		}
		lo, r, tw := at(t)
		dd := float64(max(d, 0))
		v := sign * share[n] * tw * (lo*(1-smoothstep(dd/float64(F))) + r*(1-smoothstep(dd/float64(Fr))))
		if v == 0 {
			return
		}
		m := w.Maps[n]
		if m.Smoothed == nil {
			m.Smoothed = map[int]float32{}
		}
		if _, ok := m.Smoothed[i]; !ok {
			m.Smoothed[i] = m.Height[i]
		}
		m.Height[i] += float32(v)
	}
	for t := g.t0 - F; t <= g.t1+F; t++ {
		line := g.L(t)
		for s := line - F; s <= line; s++ {
			move(g.a, s, t, line-s, 1)
		}
		for s := line + 1; s <= line+1+F; s++ {
			move(g.b, s, t, s-line-1, -1)
		}
	}
	// one surface inside the overlap: each map carries the owner's heights
	for t := g.t0; t <= g.t1; t++ {
		for s := g.s0; s <= g.s1; s++ {
			hidden, owner := g.a, g.b
			if s <= g.L(t) {
				hidden, owner = g.b, g.a
			}
			i, ok := g.cellAt(w, hidden, s, t)
			v, ok2 := g.h(w, z, owner, s, t)
			if !ok || !ok2 {
				continue
			}
			m := w.Maps[hidden]
			if m.Smoothed == nil {
				m.Smoothed = map[int]float32{}
			}
			if _, ok := m.Smoothed[i]; !ok {
				m.Smoothed[i] = m.Height[i]
			}
			m.Height[i] = float32(v - z[hidden])
			// and one walkability: a cell either map can walk is walkable in
			// both, so the owner's GAT keeps every crossing the overlap had
			// and a path walks the surface the player stands on
			if oi, ok := g.cellAt(w, owner, s, t); ok && m.Walk[i] != w.Maps[owner].Walk[oi] && (isWater(w.Maps[owner], oi) || isWater(m, i) || fixedTerrain(w.Maps[owner])) {
				// water (a lake connector) is never walked, and a city's
				// walk is never changed: the hidden cell takes the owner's
				if m.WalkOrig == nil {
					m.WalkOrig = map[int]byte{}
				}
				if _, ok := m.WalkOrig[i]; !ok {
					m.WalkOrig[i] = m.Walk[i]
				}
				m.Walk[i] = w.Maps[owner].Walk[oi]
			} else if oi, ok := g.cellAt(w, owner, s, t); ok && m.Walk[i] != w.Maps[owner].Walk[oi] {
				om := w.Maps[owner]
				for _, c := range []struct {
					m *MapInfo
					i int
				}{{m, i}, {om, oi}} {
					if c.m.Walk[c.i] != 0 {
						continue
					}
					if c.m.WalkOrig == nil {
						c.m.WalkOrig = map[int]byte{}
					}
					if _, ok := c.m.WalkOrig[c.i]; !ok {
						c.m.WalkOrig[c.i] = c.m.Walk[c.i]
					}
					c.m.Walk[c.i] = 1
				}
			}
			if m.Hidden == nil {
				m.Hidden = map[int]bool{}
			}
			m.Hidden[i] = true
		}
	}
}

// relax smooths the one surface in a band of r cells on each side of g's
// line (3x3 averaging, strongest at the line and fading out with a
// smoothstep), then writes it to the owner and, inside the overlap, to the
// other map too. This removes the kink and short cliffs right at the seam
// that the low-frequency correction keeps.
func (g blendSeam) relax(w *World, z map[string]float64, r, iters int) {
	lmin, lmax := g.lineRange()
	sLo, sHi := lmin-r, lmax+1+r
	tLo, tHi := g.t0-r, g.t1+r // past the ends, on whichever map continues
	ns, nt := sHi-sLo+1, tHi-tLo+1
	c := make([]float64, ns*nt)
	ok := make([]bool, ns*nt)
	for t := tLo; t <= tHi; t++ {
		for s := sLo; s <= sHi; s++ {
			k := (t-tLo)*ns + s - sLo
			c[k], ok[k] = g.owner(w, z, s, t)
		}
	}
	wgt := func(s, t int) float64 {
		d := math.Abs(float64(s) - (float64(g.L(t)) + 0.5))
		return 0.85 * (1 - smoothstep((d-0.5)/float64(r)))
	}
	nx := make([]float64, len(c))
	for it := 0; it < iters; it++ {
		copy(nx, c)
		for t := tLo; t <= tHi; t++ {
			for s := sLo + 1; s < sHi; s++ {
				k := (t-tLo)*ns + s - sLo
				if !ok[k] {
					continue
				}
				var sum float64
				cnt := 0
				for dt := -1; dt <= 1; dt++ {
					for ds := -1; ds <= 1; ds++ {
						tt, s2 := t+dt, s+ds
						if tt < tLo || tt > tHi {
							continue
						}
						j := (tt-tLo)*ns + s2 - sLo
						if ok[j] {
							sum += c[j]
							cnt++
						}
					}
				}
				a := wgt(s, t)
				if out := max(g.t0-t, t-g.t1); out > 0 { // fade out past the ends of the line
					a *= 1 - smoothstep(float64(out)/float64(r))
				}
				nx[k] = c[k] + a*(sum/float64(cnt)-c[k])
			}
		}
		c, nx = nx, c
	}
	set := func(n string, i int, v float64) {
		m := w.Maps[n]
		if cellFixed(m, i) {
			return
		}
		if m.Smoothed == nil {
			m.Smoothed = map[int]float32{}
		}
		if _, ok := m.Smoothed[i]; !ok {
			m.Smoothed[i] = m.Height[i]
		}
		m.Height[i] = float32(v - z[n])
	}
	for t := tLo; t <= tHi; t++ {
		for s := sLo; s <= sHi; s++ {
			k := (t-tLo)*ns + s - sLo
			if !ok[k] {
				continue
			}
			ia, inA := g.cellAt(w, g.a, s, t)
			ib, inB := g.cellAt(w, g.b, s, t)
			both := inA && inB
			if inA && (!both || s <= g.L(t) || s <= g.s1) {
				set(g.a, ia, c[k])
			}
			if inB && (!both || s > g.L(t) || s >= g.s0) {
				set(g.b, ib, c[k])
			}
		}
	}
}

// seal moves both sides of the line towards their mean height (the step
// shared half each), fading out over r cells into each map; inside the
// overlap the hidden map's cells follow the owner's.
func (g blendSeam) seal(w *World, z map[string]float64, r int) {
	share := g.shares(w)
	set := func(n string, s, t int, dv float64) {
		i, ok := g.cellAt(w, n, s, t)
		if !ok || dv == 0 {
			return
		}
		m := w.Maps[n]
		if cellFixed(m, i) {
			return
		}
		if m.Smoothed == nil {
			m.Smoothed = map[int]float32{}
		}
		if _, ok := m.Smoothed[i]; !ok {
			m.Smoothed[i] = m.Height[i]
		}
		m.Height[i] += float32(dv)
	}
	for t := g.t0; t <= g.t1; t++ {
		line := g.L(t)
		ha, okA := g.h(w, z, g.a, line, t)
		hb, okB := g.h(w, z, g.b, line+1, t)
		if !okA || !okB || math.Abs(hb-ha) < 0.3 {
			continue
		}
		step := hb - ha
		for d := 0; d < r; d++ {
			f := 1 - smoothstep(float64(d)/float64(r))
			for _, n := range []string{g.a, g.b} { // the owner's cell and the hidden copy under it
				set(n, line-d, t, share[g.a]*step*f)
				set(n, line+1+d, t, -share[g.b]*step*f)
			}
		}
	}
}

// smoothJoins blends every seam of the joins (a pair per seam: near-far,
// or near-connector and connector-far) in a few passes, so corners where
// several seams meet settle; it returns the per-seam results.
func smoothJoins(w *World, z map[string]float64, joins []valleyJoin, feather, maxFeather int) []SeamSmooth {
	type pr struct {
		join string
		g    blendSeam
	}
	var seams []pr
	seen := map[[2]string]bool{}
	for _, j := range joins {
		for k := 0; k+1 < len(j.maps); k++ {
			a, b := j.maps[k], j.maps[k+1]
			if _, ok := w.Pos[a]; !ok {
				continue
			}
			if _, ok := w.Pos[b]; !ok {
				continue
			}
			key := pairKey(a, b)
			if seen[key] {
				continue
			}
			g, ok := pairSeam(w, a, b)
			if !ok {
				continue
			}
			seen[key] = true
			seams = append(seams, pr{j.name(), g})
		}
	}
	sort.SliceStable(seams, func(i, j int) bool { return seams[i].g.a+seams[i].g.b < seams[j].g.a+seams[j].g.b })
	orig := map[string][]float32{}
	out := make([]SeamSmooth, len(seams))
	for i, s := range seams {
		g := s.g
		ax := "y"
		if g.crossX {
			ax = "x"
		}
		out[i] = SeamSmooth{Join: s.join, A: g.a, B: g.b, Axis: ax, Line: g.line, Span: [2]int{g.t0, g.t1}, Before: g.profile(w, z)}
		for _, n := range []string{g.a, g.b} {
			if _, ok := orig[n]; !ok {
				orig[n] = append([]float32(nil), w.Maps[n].Height...)
			}
		}
	}
	const passes = 4
	const relaxBand = 6
	for p := 0; p < passes; p++ {
		for i := range seams {
			seams[i].g.blend(w, z, feather, maxFeather, 0.3, &out[i])
		}
	}
	for k := 0; k < 2; k++ {
		for i := range seams {
			seams[i].g.relax(w, z, relaxBand, 6)
		}
	}
	// seal: a later seam's blend can move cells near the end of an earlier
	// one (corners where several seams meet), so close what is left of the
	// step on each line, tapered over a few cells, a few rounds
	for k := 0; k < 3; k++ {
		for i := range seams {
			seams[i].g.seal(w, z, 6)
		}
		for i := range seams {
			seams[i].g.relax(w, z, relaxBand, 4)
		}
	}
	for i := range seams {
		seams[i].g.seal(w, z, 6)
	}
	for i, s := range seams {
		g := s.g
		out[i].After = g.profile(w, z)
		for _, n := range []string{g.a, g.b} {
			m := w.Maps[n]
			cnt, mx := 0, 0.0
			lmin, lmax := g.lineRange()
			lo := min(lmin-out[i].Feather, g.s0)
			hi := max(lmax+1+out[i].Feather, g.s1)
			for t := g.t0 - out[i].Feather; t <= g.t1+out[i].Feather; t++ {
				for s := lo; s <= hi; s++ {
					k, ok := g.cellAt(w, n, s, t)
					if !ok {
						continue
					}
					d := math.Abs(float64(m.Height[k] - orig[n][k]))
					if d > 1e-4 {
						cnt++
						mx = math.Max(mx, d)
					}
				}
			}
			out[i].Cells += cnt
			out[i].MaxShift = math.Max(out[i].MaxShift, round2(mx))
		}
	}
	return out
}

// smoothRegions blends the seams of every carve_region entry with a smooth
// band; it reports whether any height changed.
func smoothRegions(p *PlanFile, res []PlanResult, before, w *World, z map[string]float64, sides map[string]connSide) bool {
	changed := false
	for i, e := range p.Entries {
		if e.Type != "carve_region" || e.Smooth <= 0 || e.CheckOnly {
			continue
		}
		reg := res[i].Region
		if reg == nil {
			reg = &CarveRegion{Maps: expandMaps(w, e.Maps)}
			res[i].Region = reg
		}
		js := regionJoins(e, reg.Maps, w, before, sides)
		reg.PathsBeforeSmooth = nil
		for _, j := range js {
			reg.PathsBeforeSmooth = append(reg.PathsBeforeSmooth, checkJoin(w, z, j))
		}
		reg.Smooth = smoothJoins(w, z, js, e.Smooth, e.SmoothMax)
		changed = changed || len(reg.Smooth) > 0
	}
	return changed
}

// smoothPairs is every pair smoothRegions blends.
func smoothPairs(p *PlanFile, res []PlanResult, before, w *World, sides map[string]connSide) map[[2]string]bool {
	out := map[[2]string]bool{}
	for i, e := range p.Entries {
		if e.Type != "carve_region" || e.Smooth <= 0 || e.CheckOnly {
			continue
		}
		ms := expandMaps(w, e.Maps)
		if reg := res[i].Region; reg != nil {
			ms = reg.Maps
		}
		for _, j := range regionJoins(e, ms, w, before, sides) {
			for k := 0; k+1 < len(j.maps); k++ {
				out[pairKey(j.maps[k], j.maps[k+1])] = true
			}
		}
	}
	return out
}

func isWater(m *MapInfo, i int) bool { return m.Water != nil && m.Water[i] != 0 }
