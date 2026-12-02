package main

import (
	"math"
	"sort"
)

// wallReach is how many cells a cliff face is measured and built over.
const wallReach = 12

// wallSeamEase is how many cells from a seam the strip's cliffs ease onto the
// neighbour's own edge heights.
const wallSeamEase = 6

// defaultCliff is the face used when a map has too few cliffs to measure:
// about 1.6 cells of rise per cell out to an 8 cell crest.
func defaultCliff() []float64 {
	p := make([]float64, wallReach+1)
	for d := range p {
		p[d] = math.Min(8, 1.6*float64(d))
	}
	return p
}

// cliffProfile is the typical wall of map m: the rise above the nearest
// walkable floor of the blocked cells d cells (4-neighbour) from it, at the
// 75th percentile (median walls include low rocks and trees), over the map
// interior (the flattened border band is skipped). P[0] is 0; the profile
// only rises and never climbs faster than 3 cells per cell.
func cliffProfile(m *MapInfo) []float64 {
	if m == nil || len(m.Walk) != m.W*m.H || len(m.Height) != m.W*m.H {
		return defaultCliff()
	}
	const margin = 24
	dist := make([]int8, m.W*m.H)
	floor := make([]float32, m.W*m.H)
	for i := range dist {
		dist[i] = -1
	}
	var q []int
	for i, v := range m.Walk {
		if v != 0 && !m.Hidden[i] {
			dist[i], floor[i] = 0, m.Height[i]
			q = append(q, i)
		}
	}
	rises := make([][]float64, wallReach+1)
	for h := 0; h < len(q); h++ {
		i := q[h]
		d := dist[i]
		if int(d) >= wallReach {
			continue
		}
		x, y := i%m.W, i/m.W
		for _, dd := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			nx, ny := x+dd[0], y+dd[1]
			if nx < 0 || ny < 0 || nx >= m.W || ny >= m.H {
				continue
			}
			j := ny*m.W + nx
			if dist[j] >= 0 || m.Walk[j] != 0 {
				continue
			}
			dist[j], floor[j] = d+1, floor[i]
			q = append(q, j)
			if nx >= margin && ny >= margin && nx < m.W-margin && ny < m.H-margin {
				rises[d+1] = append(rises[d+1], float64(m.Height[j]-floor[j]))
			}
		}
	}
	def := defaultCliff()
	p := make([]float64, wallReach+1)
	for d := 1; d <= wallReach; d++ {
		v := def[d]
		if len(rises[d]) >= 100 {
			sort.Float64s(rises[d])
			v = rises[d][len(rises[d])*3/4]
		}
		p[d] = math.Max(p[d-1], math.Min(v, p[d-1]+3))
	}
	if p[wallReach] < 2 {
		return def
	}
	return p
}

func profileAt(p []float64, d float64) float64 {
	if d <= 0 {
		return 0
	}
	if d >= float64(len(p)-1) {
		return p[len(p)-1]
	}
	i := int(d)
	return p[i] + (p[i+1]-p[i])*(d-float64(i))
}

// raiseStripCliffs (t507u) turns the strip's blocked cells into cliffs: each
// rises from the nearest walkable floor of the strip along the parent's
// measured wall (the far map's wall toward the far end), out to a crest, and
// eases onto the projected edge heights over wallSeamEase cells at both seams so
// the wall meets each neighbour's edge cell by cell. Walk flags are untouched.
// Heights are in strip-local (= world) units.
func raiseStripCliffs(nm *MapInfo, side Side, parent, far *MapInfo) {
	ww, hh := nm.W, nm.H
	horiz := side == East || side == West
	pp, fp := cliffProfile(parent), cliffProfile(far)
	if far == nil {
		fp = pp
	}
	depth := ww
	if !horiz {
		depth = hh
	}
	dist, floor := wallDistances(nm)
	for i := range nm.Walk {
		if nm.Walk[i] != 0 {
			continue
		}
		x, y := i%ww, i/ww
		var k int // cells from the parent's edge
		switch side {
		case East:
			k = x
		case West:
			k = ww - 1 - x
		case North:
			k = y
		default:
			k = hh - 1 - y
		}
		near := math.Min(float64(k), float64(depth-1-k))
		wc := math.Min(1, near/float64(wallSeamEase))
		wc = wc * wc * (3 - 2*wc)
		d := float64(dist[i])
		if dist[i] < 0 {
			d = wallReach
		}
		u := float64(k) / float64(max(1, depth-1))
		rise := (1-u)*profileAt(pp, d) + u*profileAt(fp, d)
		crest := float64(floor[i]) + rise
		if dist[i] < 0 {
			// no floor within reach: keep the projected plateau
			continue
		}
		nm.Height[i] = float32(float64(nm.Height[i])*(1-wc) + crest*wc)
	}
}

// wallDistances is, per cell of a strip, how many cells (4-neighbour, up to
// wallReach) it is from the nearest walkable cell, and that cell's height.
func wallDistances(nm *MapInfo) ([]int8, []float32) {
	ww, hh := nm.W, nm.H
	dist := make([]int8, ww*hh)
	floor := make([]float32, ww*hh)
	for i := range dist {
		dist[i] = -1
	}
	var q []int
	for i, v := range nm.Walk {
		if v != 0 {
			dist[i], floor[i] = 0, nm.Height[i]
			q = append(q, i)
		}
	}
	for h := 0; h < len(q); h++ {
		i := q[h]
		if int(dist[i]) >= wallReach {
			continue
		}
		x, y := i%ww, i/ww
		for _, dd := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			nx, ny := x+dd[0], y+dd[1]
			if nx < 0 || ny < 0 || nx >= ww || ny >= hh {
				continue
			}
			j := ny*ww + nx
			if dist[j] >= 0 || nm.Walk[j] != 0 {
				continue
			}
			dist[j], floor[j] = dist[i]+1, floor[i]
			q = append(q, j)
		}
	}
	return dist, floor
}

// wallRise is the 90th percentile height of the strip's blocked cells above
// the nearest walkable floor (the crest of its cliffs).
func wallRise(nm *MapInfo) float64 {
	dist, floor := wallDistances(nm)
	var r []float64
	for i := range nm.Walk {
		if nm.Walk[i] == 0 && dist[i] >= 1 {
			r = append(r, float64(nm.Height[i]-floor[i]))
		}
	}
	if len(r) == 0 {
		return 0
	}
	return percentile(r, 90)
}

// sheerFaces counts the lane-to-lane steps over 3 between walkable cells
// (one-cell vertical walls) in the strip.
func sheerFaces(nm *MapInfo) int {
	n := 0
	for y := 0; y < nm.H; y++ {
		for x := 0; x < nm.W; x++ {
			i := y*nm.W + x
			if nm.Walk[i] == 0 {
				continue
			}
			for _, j := range []int{i + 1, i + nm.W} {
				if (j == i+1 && x+1 >= nm.W) || j >= len(nm.Walk) || nm.Walk[j] == 0 {
					continue
				}
				if math.Abs(float64(nm.Height[i]-nm.Height[j])) > 3 {
					n++
				}
			}
		}
	}
	return n
}

// rampSteepFaces (t507u) turns the sheer walkable steps between neighbouring
// lanes into cliff faces. The projection extrudes each lane's floor, so a
// lane that sits 8 or 50 above its neighbour leaves a one-cell vertical wall
// whose texture smears. In each row (a fixed distance k from the parent) the
// cells on the high side of such a step become a blocked slope that eases down
// to the low lane over about one cell per 1.5 of drop; the face is only cut
// away from the seams (its width eases in over 2*wallSeamEase cells), so the
// lanes still meet the parent and the far map as before and every other lane
// keeps its walk flag and height. A ridge too narrow to give up the cells (or one that already ends in
// blocked cells) stays sheer.
func rampSteepFaces(nm *MapInfo, side Side) int {
	ww, hh := nm.W, nm.H
	horiz := side == East || side == West
	lanes, depth := hh, ww
	if !horiz {
		lanes, depth = ww, hh
	}
	cell := func(k, l int) int {
		switch side {
		case East:
			return l*ww + k
		case West:
			return l*ww + (ww - 1 - k)
		case North:
			return k*ww + l
		}
		return (hh-1-k)*ww + l
	}
	const maxStep = 3.0
	cut := 0
	for k := 0; k < depth; k++ {
		near := math.Min(float64(k), float64(depth-1-k)) / float64(2*wallSeamEase)
		e := math.Min(1, near)
		e = e * e * (3 - 2*e)
		if e <= 0 {
			continue
		}
		for l := 0; l+1 < lanes; l++ {
			a, b := cell(k, l), cell(k, l+1)
			if nm.Walk[a] == 0 || nm.Walk[b] == 0 {
				continue
			}
			d := float64(nm.Height[b] - nm.Height[a])
			if math.Abs(d) <= maxStep {
				continue
			}
			fw := int(math.Round(math.Ceil(math.Abs(d)/1.5) * e))
			if fw < 1 {
				continue
			}
			// the face is cut from the high side, away from the step
			dir, hi, lo := 1, l+1, l // high lane index hi, low lane lo
			if d < 0 {
				hi, lo = l, l+1
			}
			dir = hi - lo
			hiH, loH := nm.Height[cell(k, hi)], nm.Height[cell(k, lo)]
			// the high side must keep two walkable cells beyond the face
			ok := true
			for j := 0; j < fw+2; j++ {
				x := hi + dir*j
				if x < 0 || x >= lanes || nm.Walk[cell(k, x)] == 0 {
					ok = false
					break
				}
			}
			if !ok {
				continue
			}
			for j := 0; j < fw; j++ {
				t := float64(j+1) / float64(fw+1)
				t = t * t * (3 - 2*t)
				// j = 0 is next to the low lane
				x := lo + dir*(j+1)
				i := cell(k, x)
				nm.Height[i] = loH + float32(t)*(hiH-loH)
				nm.Walk[i] = 0
				cut++
			}
		}
	}
	return cut
}
