package main

import "math"

// EdgeFlatten is the result of FlattenEdges over all maps.
type EdgeFlatten struct {
	Band   int            `json:"band_cells"`
	Thresh float64        `json:"threshold"`
	Maps   int            `json:"maps_affected"`
	Cells  int            `json:"cells_flattened"`
	Walk   int            `json:"walkable_cells_flattened"`
	PerMap map[string]int `json:"per_map"`
}

// FlattenEdges treats steep border walls as artifacts: every cell within
// band cells of a map edge whose height differs from the cell band cells
// further in (along the nearest edge's inward normal) by more than thresh
// takes that inner height. The original heights stay in m.Flattened.
func FlattenEdges(m *MapInfo, band int, thresh float64) int {
	if band <= 0 || m.W <= 2*band || m.H <= 2*band || len(m.Height) == 0 {
		return 0
	}
	n := 0
	orig := map[int]float32{}
	for y := 0; y < m.H; y++ {
		for x := 0; x < m.W; x++ {
			if min(x, m.W-1-x, y, m.H-1-y) >= band {
				continue
			}
			// the cell band cells in along the edge normal(s); clamping
			// covers corners too
			rx, ry := min(max(x, band), m.W-1-band), min(max(y, band), m.H-1-band)
			ref := m.Height[ry*m.W+rx]
			i := y*m.W + x
			if math.Abs(float64(m.Height[i]-ref)) > thresh {
				orig[i] = m.Height[i]
				n++
			}
		}
	}
	for i := range orig {
		x, y := i%m.W, i/m.W
		rx, ry := min(max(x, band), m.W-1-band), min(max(y, band), m.H-1-band)
		m.Height[i] = m.Height[ry*m.W+rx]
	}
	if n > 0 {
		m.Flattened = orig
	}
	return n
}

// flattenAll applies FlattenEdges to every loaded overworld (town/field) map.
func flattenAll(maps map[string]*MapInfo, band int, thresh float64) *EdgeFlatten {
	r := &EdgeFlatten{Band: band, Thresh: thresh, PerMap: map[string]int{}}
	if band <= 0 {
		return r
	}
	for _, n := range sortedKeys(maps) {
		m := maps[n]
		if m.Walk == nil || !isOverworld(m.Class) || m.Vanilla {
			continue
		}
		c := FlattenEdges(m, band, thresh)
		if c == 0 {
			continue
		}
		r.Maps++
		r.Cells += c
		r.PerMap[n] = c
		for i := range m.Flattened {
			if m.Walk[i] != 0 {
				r.Walk++
			}
		}
	}
	return r
}
