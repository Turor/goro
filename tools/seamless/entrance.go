package main

import (
	"fmt"
	"math"
	"sort"
)

// EntranceAlign is the t493u vertical policy: maps outside the water-table
// list get one whole-map offset each so their seam floors meet their
// neighbours' (you walk from one zone into the next without a step).
// Water-listed maps, towns, vanilla maps and generated maps are anchors.
type EntranceAlign struct {
	Seams      int                `json:"seams"`
	Moved      int                `json:"maps_moved"`
	Offsets    map[string]float64 `json:"offsets"`
	StepBefore SeamStepStats      `json:"step_before"`
	StepAfter  SeamStepStats      `json:"step_after"`
}

// SeamStepStats summarises |seam floor step| over the solved seams.
type SeamStepStats struct {
	Median float64 `json:"median"`
	P90    float64 `json:"p90"`
	Max    float64 `json:"max"`
}

func (e EntranceAlign) summary() string {
	return fmt.Sprintf("%d seams, %d maps moved; seam floor step median %.2f -> %.2f, p90 %.2f -> %.2f, max %.2f -> %.2f",
		e.Seams, e.Moved, e.StepBefore.Median, e.StepAfter.Median, e.StepBefore.P90, e.StepAfter.P90, e.StepBefore.Max, e.StepAfter.Max)
}

func entranceAnchor(w *World, n string, isNew map[string]bool) bool {
	m := w.Maps[n]
	if m == nil || fixedTerrain(m) || m.Vanilla || isNew[n] || m.Lake != nil || m.Class == "fill" {
		return true
	}
	return w.WaterOnly != nil && w.WaterOnly[n]
}

// alignEntrances solves the offsets by weighted least squares on the
// seam floor steps (seamFloors: walkable ground on both sides of each
// drawn seam) and applies them to z.
func alignEntrances(w *World, z map[string]float64, isNew map[string]bool) EntranceAlign {
	type seam struct {
		a, b   string
		la, lb float64 // local seam floors (world minus z)
		wt     float64
	}
	var seams []seam
	for _, k := range sortedPairKeys(waterNeighbors(w, nil)) {
		if entranceAnchor(w, k[0], isNew) && entranceAnchor(w, k[1], isNew) {
			continue
		}
		fa, fb, n, ok := seamFloors(w, z, k[0], k[1])
		if !ok || n < 3 {
			continue
		}
		seams = append(seams, seam{k[0], k[1], fa - z[k[0]], fb - z[k[1]], math.Sqrt(float64(n))})
	}
	res := EntranceAlign{Seams: len(seams), Offsets: map[string]float64{}}
	steps := func() SeamStepStats {
		var v []float64
		for _, s := range seams {
			v = append(v, math.Abs(s.la+z[s.a]-s.lb-z[s.b]))
		}
		if len(v) == 0 {
			return SeamStepStats{}
		}
		sort.Float64s(v)
		return SeamStepStats{round2(percentile(v, 50)), round2(percentile(v, 90)), round2(v[len(v)-1])}
	}
	res.StepBefore = steps()
	nbr := map[string][]int{}
	for i, s := range seams {
		nbr[s.a] = append(nbr[s.a], i)
		nbr[s.b] = append(nbr[s.b], i)
	}
	free := []string{}
	for n := range nbr {
		if !entranceAnchor(w, n, isNew) {
			free = append(free, n)
		}
	}
	sort.Strings(free)
	z0 := map[string]float64{}
	for _, n := range free {
		z0[n] = z[n]
	}
	// Gauss-Seidel: each free map takes the weighted mean offset that
	// zeroes its seam steps against the current neighbours
	for it := 0; it < 200; it++ {
		maxd := 0.0
		for _, n := range free {
			var sw, sd float64
			for _, i := range nbr[n] {
				s := seams[i]
				var want float64
				if s.a == n {
					want = s.lb + z[s.b] - s.la
				} else {
					want = s.la + z[s.a] - s.lb
				}
				sw += s.wt
				sd += s.wt * want
			}
			if sw == 0 {
				continue
			}
			nz := sd / sw
			maxd = math.Max(maxd, math.Abs(nz-z[n]))
			z[n] = nz
		}
		if maxd < 0.01 {
			break
		}
	}
	// components with no anchor would float: keep their mean offset
	comp := map[string]int{}
	var walk func(string, int)
	walk = func(n string, c int) {
		if _, ok := comp[n]; ok || entranceAnchor(w, n, isNew) {
			return
		}
		comp[n] = c
		for _, i := range nbr[n] {
			o := seams[i].a
			if o == n {
				o = seams[i].b
			}
			walk(o, c)
		}
	}
	c := 0
	for _, n := range free {
		if _, ok := comp[n]; !ok {
			walk(n, c)
			c++
		}
	}
	anchored := map[int]bool{}
	for _, s := range seams {
		if entranceAnchor(w, s.a, isNew) {
			anchored[comp[s.b]] = true
		}
		if entranceAnchor(w, s.b, isNew) {
			anchored[comp[s.a]] = true
		}
	}
	shift := map[int][2]float64{}
	for _, n := range free {
		if !anchored[comp[n]] {
			v := shift[comp[n]]
			shift[comp[n]] = [2]float64{v[0] + z[n] - z0[n], v[1] + 1}
		}
	}
	for _, n := range free {
		if v, ok := shift[comp[n]]; ok && v[1] > 0 {
			z[n] -= v[0] / v[1]
		}
		if d := z[n] - z0[n]; math.Abs(d) > 0.05 {
			res.Offsets[n] = round2(d)
			res.Moved++
		}
	}
	res.StepAfter = steps()
	return res
}

// blendEntrances (t493u) makes every seam walk-smooth line by line: on
// each line across a seam the first walkable cell on both sides (within
// seamDepth of the drawn edge) is brought to their mean, faded back into
// each map over fade cells. Towns are never edited (the other side takes
// the whole step); dry ground never sinks under its map's water plane
// (water-table maps keep their water where it was aligned); steps above
// maxStep are left (a cliff, not an entrance).
func blendEntrances(w *World, fade int, maxStep float64) (cells, seams int) {
	for _, k := range sortedPairKeys(waterNeighbors(w, nil)) {
		a, b := k[0], k[1]
		ma, mb := w.Maps[a], w.Maps[b]
		if ma == nil || mb == nil || ma.Walk == nil || mb.Walk == nil || ma.Vanilla || mb.Vanilla {
			continue
		}
		fa, fb := fixedTerrain(ma), fixedTerrain(mb)
		if fa && fb {
			continue
		}
		ba, _ := drawnWorld(w, a)
		bb, _ := drawnWorld(w, b)
		sd, gap, lat := facing(ba, bb, "")
		if abs(gap) > 1 || lat < 10 {
			continue
		}
		lo, hi := max(ba.Y0, bb.Y0), min(ba.Y1, bb.Y1)
		if sd == "N" || sd == "S" {
			lo, hi = max(ba.X0, bb.X0), min(ba.X1, bb.X1)
		}
		var ea, eb, da int
		switch sd {
		case "E":
			ea, eb, da = ba.X1, bb.X0, -1
		case "W":
			ea, eb, da = ba.X0, bb.X1, 1
		case "N":
			ea, eb, da = ba.Y1, bb.Y0, -1
		default:
			ea, eb, da = ba.Y0, bb.Y1, 1
		}
		cell := func(t, line int) (int, int) {
			if sd == "N" || sd == "S" {
				return t, line
			}
			return line, t
		}
		ok := func(n string, x, y int) (float64, bool) {
			h, walk, in := worldH(w, n, x, y)
			if !in || !walk {
				return 0, false
			}
			i := w.idx(n, x, y)
			m := w.Maps[n]
			return h, !isWater(m, i) && !m.Hidden[i]
		}
		first := func(n string, edge, dir, t int) (int, float64, bool) {
			for d := 0; d < seamDepth; d++ {
				x, y := cell(t, edge+dir*d)
				if h, good := ok(n, x, y); good {
					return d, h, true
				}
			}
			return 0, 0, false
		}
		ramp := func(n string, edge, dir, t, d0 int, target float64) {
			x0, y0 := cell(t, edge+dir*d0)
			h0, _ := ok(n, x0, y0)
			delta := target - h0
			// a big step fades over more cells (about 1 height unit per cell)
			fade := min(max(fade, int(math.Abs(delta))), 40)
			for d := d0; d < d0+fade; d++ {
				x, y := cell(t, edge+dir*d)
				if _, good := ok(n, x, y); !good {
					continue
				}
				kf := 1 - float64(d-d0)/float64(fade)
				m := w.Maps[n]
				i := w.idx(n, x, y)
				nh := float64(m.Height[i]) + delta*kf
				if m.WaterLevel != nil && float64(m.Height[i]) > *m.WaterLevel && nh < *m.WaterLevel+0.5 {
					nh = math.Min(float64(m.Height[i]), *m.WaterLevel+0.5)
				}
				m.Height[i] = float32(nh)
				cells++
			}
		}
		touched := false
		for t := lo; t <= hi; t++ {
			d1, h1, ok1 := first(a, ea, da, t)
			d2, h2, ok2 := first(b, eb, -da, t)
			if !ok1 || !ok2 || math.Abs(h1-h2) < 0.3 || math.Abs(h1-h2) > maxStep {
				continue
			}
			mid := (h1 + h2) / 2
			if fa {
				mid = h1
			} else if fb {
				mid = h2
			}
			if !fa {
				ramp(a, ea, da, t, d1, mid)
			}
			if !fb {
				ramp(b, eb, -da, t, d2, mid)
			}
			touched = true
		}
		if touched {
			seams++
		}
	}
	return cells, seams
}
