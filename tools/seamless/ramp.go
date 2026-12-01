package main

import "sort"

// reRampStrips re-ramps every open (non-valley) connector strip line by
// line once the world is placed (t485u). The first ramp (fillRamp) runs
// from Near's to Far's whole-edge mean height, which is fine for a valley
// (its channel is carved to the portals anyway) but leaves an open plain
// metres above or below the ground it actually meets wherever that edge
// is uneven (aldebaran_north stood 7 above yuno_fild01's road, and the seam
// blend could only fold that into yuno_fild01's border). Each line across
// the strip now runs from the ground just outside its near end to the
// ground just outside its far end, both taken as the median over a window
// of rampDepth cells into the neighbour and rampWindow cells to either side.
func reRampStrips(w *World, z map[string]float64, sides map[string]connSide) int {
	n := 0
	for _, name := range sortedKeys(sides) {
		cs := sides[name]
		nm, near, far := w.Maps[name], w.Maps[cs.Near], w.Maps[cs.Far]
		_, ok := w.Pos[name]
		if cs.Valley || cs.Lake || nm == nil || near == nil || far == nil || !ok {
			continue
		}
		if rampStrip(w, z, name, cs) {
			n++
		}
	}
	return n
}

const (
	rampDepth  = 10
	rampWindow = 6
)

func rampStrip(w *World, z map[string]float64, name string, cs connSide) bool {
	nm, p := w.Maps[name], w.Pos[name]
	ns := cs.Side == North || cs.Side == South
	lines, length := nm.W, nm.H
	if !ns {
		lines, length = nm.H, nm.W
	}
	// world cell at lateral index l, step d along the ramp axis from the
	// near end (d < 0 is past the near end, d >= length past the far end)
	cell := func(l, d int) (int, int) {
		switch cs.Side {
		case North:
			return p.X + l, p.Y + d
		case South:
			return p.X + l, p.Y + nm.H - 1 - d
		case East:
			return p.X + d, p.Y + l
		default:
			return p.X + nm.W - 1 - d, p.Y + l
		}
	}
	sample := func(mapName string, l int, past bool) (float64, bool) {
		m, mp := w.Maps[mapName], w.Pos[mapName]
		var v []float64
		for dl := -rampWindow; dl <= rampWindow; dl++ {
			for k := 0; k < rampDepth; k++ {
				d := -1 - k
				if past {
					d = length + k
				}
				wx, wy := cell(l+dl, d)
				x, y := wx-mp.X, wy-mp.Y
				if x < 0 || y < 0 || x >= m.W || y >= m.H {
					continue
				}
				i := y*m.W + x
				if isWater(m, i) {
					continue
				}
				v = append(v, z[mapName]+float64(m.Height[i]))
			}
		}
		if len(v) < rampDepth {
			return 0, false
		}
		sort.Float64s(v)
		return v[len(v)/2], true
	}
	// lines whose neighbour ground is all water (a city canal)
	// take the nearest line that has ground
	ends := func(mapName string, past bool) ([]float64, bool) {
		v := make([]float64, lines)
		ok := make([]bool, lines)
		any := false
		for l := 0; l < lines; l++ {
			v[l], ok[l] = sample(mapName, l, past)
			any = any || ok[l]
		}
		if !any {
			return nil, false
		}
		for l := 0; l < lines; l++ {
			for r := 1; !ok[l]; r++ {
				if l-r >= 0 && ok[l-r] {
					v[l] = v[l-r]
					break
				}
				if l+r < lines && ok[l+r] {
					v[l] = v[l+r]
					break
				}
			}
		}
		return v, true
	}
	from, okA := ends(cs.Near, false)
	to, okB := ends(cs.Far, true)
	if !okA || !okB {
		return false // the strip does not sit between its two maps
	}
	for l := 0; l < lines; l++ {
		for d := 0; d < length; d++ {
			t := float64(d) / float64(max(1, length-1))
			x, y := l, d
			switch cs.Side {
			case South:
				y = nm.H - 1 - d
			case East:
				x, y = d, l
			case West:
				x, y = nm.W-1-d, l
			}
			nm.Height[y*nm.W+x] = float32(from[l] + t*(to[l]-from[l]) - z[name])
		}
	}
	return true
}
