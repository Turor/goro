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
	// rim dips raised to the ground just inside (t485u)
	RimMaps  int `json:"rim_dip_maps"`
	RimCells int `json:"rim_dip_cells"`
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

// Rim dips (t485u): RO maps often drop their outermost one to three GAT
// rows a few cell units below the ground just inside (the client never
// shows that rim). FlattenEdges only takes jumps over its threshold (8), so
// a 4-8 unit drop survived and every seam between two placed maps showed a
// trench along the join. rimDipBand is how deep the rim is and rimDipMin
// the smallest drop that counts.
const (
	rimDipBand = 8
	rimDipMin  = 1.0
)

// FillRimDips raises every cell within rimDipBand of an edge that sits more
// than rimDipMin below the cell rimDipBand in along the edge normal(s) to
// that height. Only dips move: a rim that rises (a border hill) is authored
// relief and stays, walkable or water cells keep their height (a road or
// shore that really slopes toward the edge).
// Originals go to m.RimDips.
func FillRimDips(m *MapInfo) int {
	b := rimDipBand
	if m.W <= 2*b || m.H <= 2*b || len(m.Height) != m.W*m.H {
		return 0
	}
	n := 0
	for y := 0; y < m.H; y++ {
		for x := 0; x < m.W; x++ {
			if min(x, m.W-1-x, y, m.H-1-y) >= b {
				continue
			}
			rx, ry := min(max(x, b), m.W-1-b), min(max(y, b), m.H-1-b)
			i, ref := y*m.W+x, m.Height[ry*m.W+rx]
			if float64(ref-m.Height[i]) <= rimDipMin || m.Walk[i] != 0 || isWater(m, i) {
				continue
			}
			if m.RimDips == nil {
				m.RimDips = map[int]float32{}
			}
			if _, ok := m.RimDips[i]; !ok {
				m.RimDips[i] = m.Height[i]
			}
			m.Height[i] = ref
			n++
		}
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
		if m.Walk == nil || !isOverworld(m.Class) {
			continue
		}
		if m.Vanilla {
			// shipped terrain: only the rim, which is seam strip anyway
			if d := FillRimDips(m); d > 0 {
				r.RimMaps++
				r.RimCells += d
			}
			continue
		}
		c := FlattenEdges(m, band, thresh)
		if d := FillRimDips(m); d > 0 {
			r.RimMaps++
			r.RimCells += d
		}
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
