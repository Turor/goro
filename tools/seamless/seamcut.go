package main

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// Correspondence-driven seam cutting (t450u, t453u). The straight seam line
// down the middle of an overlap often shows one map's terrace where the
// other map is already lower, so the blend has to ramp a cliff away. Here
// the cut is a path through the overlap instead: one cut row per column
// along the seam, moving at most one row per column, found by dynamic
// programming (seam carving) over a cost per column and row:
//
//   - water first: where the visible cells on the two sides of the cut are
//     both water their world water levels must agree (seamWLevel per cell of
//     level difference, the heaviest term), and a cut row where one map has
//     water and the other land breaks a shoreline (seamWShore); so a cut
//     keeps a water body wholly from one map or meets it at equal levels;
//     and since each map's water plane spans its whole rectangle, an
//     overlap cell whose owner's ground is wet under the higher plane where
//     that plane's own map was dry (or dry where it was wet) floods land or
//     dries a lake (seamWFlood); water within seamWetReach rows of the cut
//     costs a little too, so the blend stays off river beds;
//   - cliffs: the walls that cross each overlap row on the two maps are
//     paired with a min-cost assignment (Hungarian) on position, top and
//     foot height and facing; a cut through an unpaired wall breaks it
//     (seamWBreak), while the height mismatch on a paired wall is cheap
//     (the cliff pass joins it), so the cut prefers rows where the cliffs
//     correspond;
//   - elevation: the visible step across the cut plus the two maps'
//     disagreement on the cut rows;
//   - corridors: a walkability mismatch on the cut rows (seamWWalk);
//   - slope: steep ground beside the cut (seamWSlope), which the blend
//     would only steepen.
//
// The crossing windows keep the straight line (the corridor rule, the cliff
// pass and the A* checks stay as they were), cities and vanilla maps keep it
// too (t455u), and a seam takes its cut only where it costs well under the
// straight line (seamAdopt); the blend then only spreads the residual.
// Water levels that differ across a body the cut cannot avoid are reported
// (unified): a map has one water plane (RSW/GND), so a level can only be
// unified by moving a whole map's plane, which is left to the designer.

const (
	seamWLevel   = 100.0 // per cell of world water level difference across the cut
	seamWShore   = 40.0  // water on one map, land on the other on a cut row
	seamWBreak   = 30.0  // a cut through a wall the other map does not have
	seamWWalk    = 8.0   // walkable on one map, blocked on the other on a cut row
	seamWSlope   = 3.0   // per height of cross slope over seamSlopeOK beside the cut
	seamSlopeOK  = 0.5
	seamWFlood   = 20.0 // per overlap cell flooded or dried under the higher water plane
	seamWNear    = 5.0  // per water cell within seamWetReach rows of the cut
	seamWetReach = 6
	seamPaired   = 0.25 // height mismatch weight on a paired wall's cells
	seamTurn     = 0.5  // cost of moving the cut one row
	seamAdopt    = 0.95 // adopt the cut when it costs under this share of the straight line
	seamMinGain  = 20.0 // and saves at least this much
	seamPin      = 10   // columns each side of a crossing entrance kept on the straight line
	seamEdge     = 3    // rows of each map's own edge the cut stays off
	seamLvlTol   = 0.25 // water levels this close are equal
)

// SeamCut is the cut chosen for one pair.
type SeamCut struct {
	A        string     `json:"a"`
	B        string     `json:"b"`
	Axis     string     `json:"axis"`
	Line     int        `json:"line"`
	Span     [2]int     `json:"span"`
	Band     [2]int     `json:"band"`
	Straight float64    `json:"cost_straight"`
	Cut      float64    `json:"cost_cut"`
	Adopted  bool       `json:"adopted"`
	Skip     string     `json:"skip,omitempty"`
	Range    [2]int     `json:"cut_range"` // lowest and highest cut row
	Moved    int        `json:"columns_off_line"`
	WallsA   int        `json:"walls_a"`
	WallsB   int        `json:"walls_b"`
	Paired   int        `json:"walls_paired"`
	BreakS   int        `json:"walls_broken_straight"`
	BreakC   int        `json:"walls_broken_cut"`
	StepS    float64    `json:"max_step_straight"` // visible step across the cut before the blend
	StepC    float64    `json:"max_step_cut"`
	Water    *SeamWater `json:"water,omitempty"`
	// Best is the world cell (x, y) on the cut where it gains most on the
	// line: the column whose visible step drops the most
	Best *Pt `json:"best_at,omitempty"`
}

// SeamWater is the water on one seam.
type SeamWater struct {
	CellsA    int      `json:"cells_a"` // water cells of each map inside the overlap
	CellsB    int      `json:"cells_b"`
	LevelA    *float64 `json:"level_a,omitempty"` // world water level
	LevelB    *float64 `json:"level_b,omitempty"`
	LevelDiff float64  `json:"level_diff"`
	MismatchS int      `json:"level_mismatch_straight"` // columns where the cut joins water of two levels
	MismatchC int      `json:"level_mismatch_cut"`
	ShoreS    int      `json:"shore_gaps_straight"` // columns where the cut ends a water body on land
	ShoreC    int      `json:"shore_gaps_cut"`
	FloodS    int      `json:"flooded_or_dried_straight"` // overlap cells whose water the cut floods or dries
	FloodC    int      `json:"flooded_or_dried_cut"`
	Unified   string   `json:"unified,omitempty"`
}

// SeamCutReport sums the pass.
type SeamCutReport struct {
	Seams      int       `json:"seams"`
	Adopted    int       `json:"adopted"`
	Skipped    int       `json:"skipped"`
	WaterSeams int       `json:"seams_with_water"`
	MismatchS  int       `json:"level_mismatch_straight"`
	MismatchC  int       `json:"level_mismatch_cut"`
	ShoreS     int       `json:"shore_gaps_straight"`
	ShoreC     int       `json:"shore_gaps_cut"`
	FloodS     int       `json:"flooded_or_dried_straight"`
	FloodC     int       `json:"flooded_or_dried_cut"`
	Results    []SeamCut `json:"results"`
}

// cutWall is one wall run crossing an overlap row along t.
type cutWall struct {
	t0, t1   int
	top, bot float64
	dir      int // +1 rises along +t, -1 falls, 0 a ridge
}

// waterLevel is map n's world water level.
func waterLevel(w *World, z map[string]float64, n string) (float64, bool) {
	m := w.Maps[n]
	if m.PondLevel != nil {
		return z[n] + *m.PondLevel, true
	}
	if m.WaterLevel == nil || !hasVisibleWater(m) {
		return 0, false
	}
	return z[n] + *m.WaterLevel, true
}

// hasVisibleWater is true when the map actually shows water, or its water
// plane sits close enough to the ground that aligning it would not lift
// the floor into the sky. A leftover GND/RSW plane tens of cells below
// the terrain (mjolnir_04) is ignored.
const phantomPlane = 30.0

func hasVisibleWater(m *MapInfo) bool {
	if m == nil {
		return false
	}
	wet := 0
	minH := math.Inf(1)
	n := 0
	if m.Water != nil {
		for i, v := range m.Water {
			if v != 0 {
				wet++
				if wet >= 20 {
					return true
				}
			}
			if i < len(m.Height) {
				h := float64(m.Height[i])
				if h < minH {
					minH = h
				}
				n++
				if m.WaterLevel != nil && h < *m.WaterLevel-0.2 {
					wet++
					if wet >= 20 {
						return true
					}
				}
			}
		}
	} else if len(m.Height) > 0 {
		for _, h := range m.Height {
			hf := float64(h)
			if hf < minH {
				minH = hf
			}
			n++
			if m.WaterLevel != nil && hf < *m.WaterLevel-0.2 {
				wet++
				if wet >= 20 {
					return true
				}
			}
		}
	}
	if m.WaterLevel == nil {
		return wet >= 20
	}
	if n == 0 {
		return false
	}
	// the plane meets or nearly meets the ground
	return minH <= *m.WaterLevel+phantomPlane
}

// wet is the water the client draws on a cell: GAT water or ground under
// the map's water plane (as the export reads it).
func (g blendSeam) wet(w *World, z map[string]float64, n string, s, t int) bool {
	i, ok := g.cellAt(w, n, s, t)
	if !ok {
		return false
	}
	m := w.Maps[n]
	if isWater(m, i) {
		return true
	}
	if m.WaterLevel != nil && float64(m.Height[i]) < *m.WaterLevel-0.2 {
		return true
	}
	return false
}

// rowWalls finds the wall runs of map n on overlap row s: blocked dry cells
// or steep steps standing cliffRelief over the ground beside them.
func (g blendSeam) rowWalls(w *World, z map[string]float64, n string, s int) []cutWall {
	var out []cutWall
	nt := g.t1 - g.t0 + 1
	h := make([]float64, nt)
	ok := make([]bool, nt)
	wall := make([]bool, nt)
	for k := 0; k < nt; k++ {
		t := g.t0 + k
		h[k], ok[k] = g.h(w, z, n, s, t)
		if ok[k] && !g.wet(w, z, n, s, t) {
			wall[k] = !g.walk(w, n, s, t)
		}
	}
	for k := 1; k < nt; k++ {
		if ok[k] && ok[k-1] && math.Abs(h[k]-h[k-1]) > cliffSlope {
			wall[k] = true
		}
	}
	for k := 0; k < nt; {
		if !wall[k] {
			k++
			continue
		}
		j := k
		for j+1 < nt && wall[j+1] {
			j++
		}
		if j-k+1 <= cliffMaxW && k > 0 && j+1 < nt && ok[k-1] && ok[j+1] {
			top := h[k]
			for q := k; q <= j; q++ {
				top = math.Max(top, h[q])
			}
			lo, hi := h[k-1], h[j+1]
			top = math.Max(top, math.Max(lo, hi))
			bot := math.Min(lo, hi)
			if top-bot >= cliffRelief {
				d := 0
				if hi-lo > cliffRelief/2 {
					d = 1
				} else if lo-hi > cliffRelief/2 {
					d = -1
				}
				out = append(out, cutWall{g.t0 + k, g.t0 + j, top, bot, d})
			}
		}
		k = j + 1
	}
	return out
}

// hungarian solves the min-cost assignment of a square cost matrix and
// returns the column assigned to each row.
func hungarian(c [][]float64) []int {
	n := len(c)
	if n == 0 {
		return nil
	}
	inf := math.Inf(1)
	u, v := make([]float64, n+1), make([]float64, n+1)
	p, way := make([]int, n+1), make([]int, n+1)
	for i := 1; i <= n; i++ {
		p[0] = i
		j0 := 0
		minv := make([]float64, n+1)
		used := make([]bool, n+1)
		for j := range minv {
			minv[j] = inf
		}
		for {
			used[j0] = true
			i0, delta, j1 := p[j0], inf, 0
			for j := 1; j <= n; j++ {
				if used[j] {
					continue
				}
				cur := c[i0-1][j-1] - u[i0] - v[j]
				if cur < minv[j] {
					minv[j], way[j] = cur, j0
				}
				if minv[j] < delta {
					delta, j1 = minv[j], j
				}
			}
			for j := 0; j <= n; j++ {
				if used[j] {
					u[p[j]] += delta
					v[j] -= delta
				} else {
					minv[j] -= delta
				}
			}
			j0 = j1
			if p[j0] == 0 {
				break
			}
		}
		for j0 != 0 {
			j1 := way[j0]
			p[j0] = p[j1]
			j0 = j1
		}
	}
	out := make([]int, n)
	for j := 1; j <= n; j++ {
		if p[j] > 0 {
			out[p[j]-1] = j - 1
		}
	}
	return out
}

// wallCost is the assignment cost of two walls; seamUnpaired leaves a wall alone.
const seamUnpaired = 40.0

func wallCost(a, b cutWall) float64 {
	c := math.Abs(float64(a.t0+a.t1-b.t0-b.t1))/4 + math.Abs(a.top-b.top) + math.Abs(a.bot-b.bot)
	if a.dir != b.dir {
		c += 50
	}
	return c
}

// matchWalls pairs the walls of two rows (Hungarian with a dummy per wall)
// and returns, per wall, whether it found a partner.
func matchWalls(as, bs []cutWall) ([]bool, []bool) {
	na, nb := len(as), len(bs)
	n := na + nb
	pa, pb := make([]bool, na), make([]bool, nb)
	if na == 0 || nb == 0 {
		return pa, pb
	}
	c := make([][]float64, n)
	for i := range c {
		c[i] = make([]float64, n)
		for j := range c[i] {
			switch {
			case i < na && j < nb:
				c[i][j] = wallCost(as[i], bs[j])
				if c[i][j] > 2*seamUnpaired {
					c[i][j] = 1e6
				}
			case i < na || j < nb:
				c[i][j] = seamUnpaired // one side left alone
			}
		}
	}
	for i, j := range hungarian(c) {
		if i < na && j < nb && c[i][j] < 1e6 {
			pa[i], pb[j] = true, true
		}
	}
	return pa, pb
}

// cutCells is the cost grid of one seam: cost[k][r] for column t0+k and cut row lo+r.
type cutGrid struct {
	g      blendSeam
	lo, hi int
	cost   [][]float64
	brk    [][]bool // the cut at (k, r) breaks a wall
	mism   [][]bool // joins water of two levels
	shore  [][]bool // ends water on land
	step   [][]float64
	walls  [3]int // A, B, paired
	floodA [][]int
	floodB [][]int
}

func buildCutGrid(w *World, z map[string]float64, g blendSeam) cutGrid {
	e := min(seamEdge, max(0, (g.s1-g.s0+1)/2-2)) // thin overlaps keep less margin
	cg := cutGrid{g: g, lo: g.s0 - 1 + e, hi: g.s1 - e}
	if cg.hi < cg.lo {
		cg.lo, cg.hi = g.line, g.line
	}
	cg.lo, cg.hi = min(cg.lo, g.line), max(cg.hi, g.line)
	nt, nr := g.t1-g.t0+1, cg.hi-cg.lo+1
	lA, okA := waterLevel(w, z, g.a)
	lB, okB := waterLevel(w, z, g.b)
	levelsDiffer := okA && okB && math.Abs(lA-lB) > seamLvlTol
	// walls per row on each map, paired per row
	type rowWalls struct {
		a, b   []cutWall
		pa, pb []bool
	}
	rw := map[int]rowWalls{}
	for s := cg.lo; s <= cg.hi+1; s++ {
		as, bs := g.rowWalls(w, z, g.a, s), g.rowWalls(w, z, g.b, s)
		pa, pb := matchWalls(as, bs)
		rw[s] = rowWalls{as, bs, pa, pb}
		if s >= g.s0 && s <= g.s1 {
			cg.walls[0] += len(as)
			cg.walls[1] += len(bs)
			for _, p := range pa {
				if p {
					cg.walls[2]++
				}
			}
		}
	}
	// per (row, column): on a paired wall, on an unpaired wall
	paired := func(s, t int) (bool, bool) {
		r := rw[s]
		on, un := false, false
		for i, wl := range r.a {
			if t >= wl.t0 && t <= wl.t1 {
				if r.pa[i] {
					on = true
				} else {
					un = true
				}
			}
		}
		for i, wl := range r.b {
			if t >= wl.t0 && t <= wl.t1 {
				if r.pb[i] {
					on = true
				} else {
					un = true
				}
			}
		}
		return on, un
	}
	mk := func() [][]bool {
		v := make([][]bool, nt)
		for k := range v {
			v[k] = make([]bool, nr)
		}
		return v
	}
	// both maps' water planes span the whole overlap (the client draws each
	// map's plane over its rectangle), so the visible water there is the
	// owner's ground under the higher plane; the map that plane belongs to
	// says where that water was designed. A cell whose owner's ground is
	// wet where the designer's was dry (or the other way) floods land or
	// dries a lake: flood[k][s-s0] per owner
	top, topMap, haveTop := 0.0, "", false
	if okA {
		top, topMap, haveTop = lA, g.a, true
	}
	if okB && (!haveTop || lB > top) {
		top, topMap, haveTop = lB, g.b, true
	}
	ns := g.s1 - g.s0 + 1
	cg.floodA, cg.floodB = make([][]int, nt), make([][]int, nt) // prefix counts
	for k := 0; k < nt; k++ {
		t := g.t0 + k
		fa, fb := make([]int, ns+1), make([]int, ns+1)
		for q := 0; q < ns; q++ {
			s := g.s0 + q
			da, db := 0, 0
			if haveTop {
				href, okr := g.h(w, z, topMap, s, t)
				ha, oka := g.h(w, z, g.a, s, t)
				hb, okb := g.h(w, z, g.b, s, t)
				if okr && oka && okb {
					r := href < top-0.2
					if (ha < top-0.2) != r {
						da = 1
					}
					if (hb < top-0.2) != r {
						db = 1
					}
				}
			}
			fa[q+1], fb[q+1] = fa[q]+da, fb[q]+db
		}
		cg.floodA[k], cg.floodB[k] = fa, fb
	}
	cg.cost = make([][]float64, nt)
	cg.step = make([][]float64, nt)
	cg.brk, cg.mism, cg.shore = mk(), mk(), mk()
	for k := 0; k < nt; k++ {
		t := g.t0 + k
		cg.cost[k] = make([]float64, nr)
		cg.step[k] = make([]float64, nr)
		for r := 0; r < nr; r++ {
			L := cg.lo + r
			ha, oka := g.h(w, z, g.a, L, t)
			hb, okb := g.h(w, z, g.b, L+1, t)
			if !oka || !okb {
				cg.cost[k][r] = 1e4
				continue
			}
			c := math.Abs(ha - hb)
			cg.step[k][r] = c
			for _, s := range []int{L, L + 1} {
				xa, o1 := g.h(w, z, g.a, s, t)
				xb, o2 := g.h(w, z, g.b, s, t)
				if !o1 || !o2 {
					continue
				}
				d := math.Abs(xa - xb)
				on, un := paired(s, t)
				switch {
				case on && !un:
					d *= seamPaired
				case un:
					d += seamWBreak
					cg.brk[k][r] = true
				}
				c += 0.5 * d
				if g.walk(w, g.a, s, t) != g.walk(w, g.b, s, t) {
					c += seamWWalk
				}
				if g.wet(w, z, g.a, s, t) != g.wet(w, z, g.b, s, t) {
					c += seamWShore
				}
			}
			// a cut on steep ground leaves the blend a steeper slope
			if h2, ok := g.h(w, z, g.a, L-1, t); ok {
				c += seamWSlope * math.Max(0, math.Abs(ha-h2)-seamSlopeOK)
			}
			if h2, ok := g.h(w, z, g.b, L+2, t); ok {
				c += seamWSlope * math.Max(0, math.Abs(h2-hb)-seamSlopeOK)
			}
			// water the blend would reach: a cut kept off a river or lake
			// leaves its bed and plane alone
			for d := 1; d <= seamWetReach; d++ {
				if g.wet(w, z, g.a, L-d, t) {
					c += seamWNear
				}
				if g.wet(w, z, g.b, L+1+d, t) {
					c += seamWNear
				}
			}
			wa, wb := g.wet(w, z, g.a, L, t), g.wet(w, z, g.b, L+1, t)
			if wa && wb && levelsDiffer {
				c += seamWLevel * math.Abs(lA-lB)
				cg.mism[k][r] = true
			}
			if wa != wb {
				c += seamWShore
				cg.shore[k][r] = true
			}
			c += seamWFlood * float64(cg.flood(k, L))
			cg.cost[k][r] = c
		}
	}
	return cg
}

// flood is the overlap cells of column k whose water the cut at L floods
// or dries (A owns s0..L, B the rest).
func (cg cutGrid) flood(k, L int) int {
	fa, fb := cg.floodA[k], cg.floodB[k]
	ns := len(fa) - 1
	q := max(0, min(ns, L-cg.g.s0+1)) // cells A owns
	return fa[q] + fb[ns] - fb[q]
}

// carve is the min-cost cut through the grid with pinned columns (cut row
// fixed to the straight line); it returns the cut row per column and its cost.
func (cg cutGrid) carve(pin []bool) ([]int, float64) {
	nt, nr := len(cg.cost), cg.hi-cg.lo+1
	line := cg.g.line - cg.lo
	inf := math.Inf(1)
	dp := make([][]float64, nt)
	from := make([][]int8, nt)
	for k := 0; k < nt; k++ {
		dp[k] = make([]float64, nr)
		from[k] = make([]int8, nr)
		for r := 0; r < nr; r++ {
			if pin[k] && r != line {
				dp[k][r] = inf
				continue
			}
			if k == 0 {
				dp[k][r] = cg.cost[k][r]
				continue
			}
			best, bd := inf, int8(0)
			for d := -1; d <= 1; d++ {
				q := r + d
				if q < 0 || q >= nr {
					continue
				}
				v := dp[k-1][q] + math.Abs(float64(d))*seamTurn
				if v < best {
					best, bd = v, int8(d)
				}
			}
			dp[k][r] = best + cg.cost[k][r]
			from[k][r] = bd
		}
	}
	r, best := 0, inf
	for q := 0; q < nr; q++ {
		if dp[nt-1][q] < best {
			r, best = q, dp[nt-1][q]
		}
	}
	cut := make([]int, nt)
	for k := nt - 1; k >= 0; k-- {
		cut[k] = cg.lo + r
		r += int(from[k][r])
	}
	return cut, best
}

// pins marks the columns kept on the straight line: crossing entrances.
func cutPins(w *World, g blendSeam) []bool {
	pin := make([]bool, g.t1-g.t0+1)
	for _, c := range w.Crossings {
		if pairKey(c.A, c.B) != pairKey(g.a, g.b) {
			continue
		}
		for _, e := range []struct {
			n string
			p Pt
		}{{c.A, c.PortalA}, {c.B, c.PortalB}} {
			q := w.Pos[e.n].Add(e.p)
			t := q.X
			if g.crossX {
				t = q.Y
			}
			for k := t - seamPin - g.t0; k <= t+seamPin-g.t0; k++ {
				if k >= 0 && k < len(pin) {
					pin[k] = true
				}
			}
		}
	}
	return pin
}

// seamCuts picks the cut of every overlapping pair of placed maps.
func seamCuts(w *World, z map[string]float64, pairs map[[2]string]bool, skip []string) (map[[2]string]map[int]int, SeamCutReport) {
	var rep SeamCutReport
	cuts := map[[2]string]map[int]int{}
	names := sortedKeys(w.Pos)
	sk := map[string]bool{}
	for _, s := range skip {
		sk[s] = true
	}
	for i, a := range names {
		for _, b := range names[i+1:] {
			if !pairs[pairKey(a, b)] || rectOf(w, a).Intersect(rectOf(w, b)).Empty() {
				continue
			}
			g, ok := pairSeam(w, a, b)
			if !ok || g.t1-g.t0 < 8 || g.s1 < g.s0 {
				continue
			}
			r, c := seamCut(w, z, g, sk)
			rep.Seams++
			if r.Skip != "" {
				rep.Skipped++
			}
			if r.Adopted {
				rep.Adopted++
			}
			if wt := r.Water; wt != nil {
				rep.WaterSeams++
				rep.MismatchS += wt.MismatchS
				rep.MismatchC += wt.MismatchC
				rep.ShoreS += wt.ShoreS
				rep.ShoreC += wt.ShoreC
				rep.FloodS += wt.FloodS
				rep.FloodC += wt.FloodC
			}
			if r.Adopted {
				cut := map[int]int{}
				for k, v := range c {
					cut[g.t0+k] = v
				}
				cuts[pairKey(g.a, g.b)] = cut
			}
			rep.Results = append(rep.Results, r)
		}
	}
	return cuts, rep
}

func seamCut(w *World, z map[string]float64, g blendSeam, skip map[string]bool) (SeamCut, []int) {
	r := SeamCut{A: g.a, B: g.b, Axis: map[bool]string{true: "x", false: "y"}[g.crossX], Line: g.line, Span: [2]int{g.t0, g.t1}, Band: [2]int{g.s0, g.s1}}
	r.Range = [2]int{g.line, g.line}
	ma, mb := w.Maps[g.a], w.Maps[g.b]
	switch {
	case skip[g.a+"/"+g.b] || skip[g.b+"/"+g.a]:
		r.Skip = "seam_cut_skip"
	case fixedTerrain(ma) || fixedTerrain(mb):
		r.Skip = "city (t455u: the city keeps the straight line)"
	case ma.Vanilla || mb.Vanilla:
		r.Skip = "vanilla map"
	case ma.Lake != nil || mb.Lake != nil || ma.Class == "fill" || mb.Class == "fill":
		r.Skip = "lake or fill"
	case g.s1-g.s0 < 1:
		r.Skip = "overlap too thin"
	}
	cg := buildCutGrid(w, z, g)
	r.WallsA, r.WallsB, r.Paired = cg.walls[0], cg.walls[1], cg.walls[2]
	pin := cutPins(w, g)
	straight := make([]int, len(cg.cost))
	for k := range straight {
		straight[k] = g.line
	}
	r.Straight = cg.total(straight)
	cut := straight
	if r.Skip == "" {
		c, cost := cg.carve(pin)
		r.Cut = cost
		if cost < seamAdopt*r.Straight && r.Straight-cost >= seamMinGain {
			r.Adopted, cut = true, c
		}
	} else {
		r.Cut = r.Straight
	}
	r.Cut, r.Straight = round2(r.Cut), round2(r.Straight)
	var wat SeamWater
	for s := g.s0; s <= g.s1; s++ {
		for t := g.t0; t <= g.t1; t++ {
			if g.wet(w, z, g.a, s, t) {
				wat.CellsA++
			}
			if g.wet(w, z, g.b, s, t) {
				wat.CellsB++
			}
		}
	}
	for k := range cut {
		ks, kc := straight[k]-cg.lo, cut[k]-cg.lo
		if cg.brk[k][ks] {
			r.BreakS++
		}
		if cg.brk[k][kc] {
			r.BreakC++
		}
		if cg.mism[k][ks] {
			wat.MismatchS++
		}
		if cg.mism[k][kc] {
			wat.MismatchC++
		}
		if cg.shore[k][ks] {
			wat.ShoreS++
		}
		wat.FloodS += cg.flood(k, straight[k])
		wat.FloodC += cg.flood(k, cut[k])
		if cg.shore[k][kc] {
			wat.ShoreC++
		}
		r.StepS = math.Max(r.StepS, cg.step[k][ks])
		r.StepC = math.Max(r.StepC, cg.step[k][kc])
		if cut[k] != g.line {
			r.Moved++
		}
		r.Range[0], r.Range[1] = min(r.Range[0], cut[k]), max(r.Range[1], cut[k])
	}
	r.StepS, r.StepC = round2(r.StepS), round2(r.StepC)
	if r.Adopted {
		bk, bg := -1, 0.0
		for k := range cut {
			if d := cg.cost[k][straight[k]-cg.lo] - cg.cost[k][cut[k]-cg.lo]; d > bg {
				bk, bg = k, d
			}
		}
		if bk >= 0 {
			p := Pt{g.t0 + bk, cut[bk]}
			if g.crossX {
				p = Pt{cut[bk], g.t0 + bk}
			}
			r.Best = &p
		}
	}
	if wat.CellsA+wat.CellsB+wat.FloodS+wat.FloodC > 0 {
		if l, ok := waterLevel(w, z, g.a); ok && wat.CellsA > 0 {
			l = round2(l)
			wat.LevelA = &l
		}
		if l, ok := waterLevel(w, z, g.b); ok && wat.CellsB > 0 {
			l = round2(l)
			wat.LevelB = &l
		}
		if wat.LevelA != nil && wat.LevelB != nil {
			wat.LevelDiff = round2(math.Abs(*wat.LevelA - *wat.LevelB))
		}
		if wat.MismatchC > 0 {
			wat.Unified = "irreconcilable on this cut: one water plane per map (RSW), left as a limit"
		}
		r.Water = &wat
	}
	return r, cut
}

// total is the cost of a given cut.
func (cg cutGrid) total(cut []int) float64 {
	c := 0.0
	for k, v := range cut {
		c += cg.cost[k][v-cg.lo]
		if k > 0 {
			c += math.Abs(float64(v-cut[k-1])) * seamTurn
		}
	}
	return c
}

func (r SeamCutReport) summary() string {
	return fmt.Sprintf("%d seams, %d cut, %d kept straight by rule; water on %d seams, level mismatch columns %d -> %d, shore gaps %d -> %d, flooded/dried cells %d -> %d",
		r.Seams, r.Adopted, r.Skipped, r.WaterSeams, r.MismatchS, r.MismatchC, r.ShoreS, r.ShoreC, r.FloodS, r.FloodC)
}

func (r SeamCutReport) markdown() string {
	var b strings.Builder
	b.WriteString("## Seam cuts (t450u)\n\n" + r.summary() + "\n\n")
	b.WriteString("| seam | axis | line | cut rows | cols off line | cost straight | cost cut | walls A/B/paired | broken straight/cut | step straight/cut | water | skip |\n|---|---|---|---|---|---|---|---|---|---|---|---|\n")
	rs := append([]SeamCut(nil), r.Results...)
	sort.SliceStable(rs, func(i, j int) bool { return rs[i].A+rs[i].B < rs[j].A+rs[j].B })
	for _, s := range rs {
		wt := ""
		if s.Water != nil {
			wt = fmt.Sprintf("%d/%d cells, dLevel %.2f, mismatch %d->%d, shore %d->%d, flood %d->%d", s.Water.CellsA, s.Water.CellsB, s.Water.LevelDiff, s.Water.MismatchS, s.Water.MismatchC, s.Water.ShoreS, s.Water.ShoreC, s.Water.FloodS, s.Water.FloodC)
		}
		fmt.Fprintf(&b, "| %s / %s | %s | %d | %d..%d | %d | %.1f | %.1f | %d/%d/%d | %d/%d | %.2f/%.2f | %s | %s |\n", s.A, s.B, s.Axis, s.Line, s.Range[0], s.Range[1], s.Moved, s.Straight, s.Cut, s.WallsA, s.WallsB, s.Paired, s.BreakS, s.BreakC, s.StepS, s.StepC, wt, s.Skip)
	}
	return b.String()
}

// syncSeams makes the overlap one surface again after the passes that run
// past the blend (cliff morph, corridor widening): every cell past the cut
// carries the owner's height, and where the cut turns, the two cells that
// meet along the seam settle on their mean, so no crack opens between the
// two maps' meshes. It returns the cells changed.
func syncSeams(w *World, z map[string]float64, pairs map[[2]string]bool) int {
	n := 0
	set := func(m *MapInfo, nm string, i int, v float64) {
		nv := float32(v - z[nm])
		if math.Abs(float64(m.Height[i]-nv)) < 1e-3 {
			return
		}
		if m.Smoothed == nil {
			m.Smoothed = map[int]float32{}
		}
		if _, ok := m.Smoothed[i]; !ok {
			m.Smoothed[i] = m.Height[i]
		}
		m.Height[i] = nv
		n++
	}
	for _, k := range sortedPairKeys(pairs) {
		g, ok := pairSeam(w, k[0], k[1])
		if !ok {
			continue
		}
		if g.cut != nil {
			for t := g.t0; t < g.t1; t++ {
				l0, l1 := g.L(t), g.L(t+1)
				if l0 == l1 {
					continue
				}
				// rows between the two cut rows change owner from t to t+1
				for s := min(l0, l1) + 1; s <= max(l0, l1); s++ {
					h0, ok0 := g.owner(w, z, s, t)
					h1, ok1 := g.owner(w, z, s, t+1)
					if !ok0 || !ok1 {
						continue
					}
					v := (h0 + h1) / 2
					for _, nm := range []string{g.a, g.b} {
						m := w.Maps[nm]
						for _, tt := range []int{t, t + 1} {
							if i, ok := g.cellAt(w, nm, s, tt); ok && !cellFixed(m, i) && !isWater(m, i) {
								set(m, nm, i, v)
							}
						}
					}
				}
			}
		}
		for t := g.t0; t <= g.t1; t++ {
			for s := g.s0; s <= g.s1; s++ {
				hidden, owner := g.a, g.b
				if s <= g.L(t) {
					hidden, owner = g.b, g.a
				}
				i, ok := g.cellAt(w, hidden, s, t)
				v, ok2 := g.h(w, z, owner, s, t)
				if ok && ok2 {
					set(w.Maps[hidden], hidden, i, v)
				}
			}
		}
	}
	return n
}

func sortedPairKeys(m map[[2]string]bool) [][2]string {
	out := make([][2]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i][0] != out[j][0] {
			return out[i][0] < out[j][0]
		}
		return out[i][1] < out[j][1]
	})
	return out
}
