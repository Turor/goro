package main

import "math"

// Vanilla maps (t447u): a map restored as shipped is only edited in the
// strips along its seams. The plan keeps a copy of its heights and walk as
// loaded and reports every cell that changed (and how deep into the map it
// lies), and A*-checks every warp on it from each neighbour it crosses into.

type vanillaCopy struct {
	h    []float32
	walk []byte
}

// VanillaCheck is the report for one vanilla map.
type VanillaCheck struct {
	Map       string      `json:"map"`
	Changed   int         `json:"changed_cells"`
	MaxDepth  int         `json:"max_depth"` // deepest changed cell, cells in from the nearest map edge
	MaxShift  float64     `json:"max_height_change"`
	Neighbour []string    `json:"crossings"`
	Portals   []PathCheck `json:"portals"` // each warp on the map, from each crossing neighbour's arrival
}

func snapVanilla(maps map[string]*MapInfo) map[string]vanillaCopy {
	out := map[string]vanillaCopy{}
	for n, m := range maps {
		if m.Vanilla {
			out[n] = vanillaCopy{append([]float32(nil), m.Height...), append([]byte(nil), m.Walk...)}
		}
	}
	return out
}

func checkVanilla(w *World, z map[string]float64, orig map[string]vanillaCopy, warps []Warp) []VanillaCheck {
	var out []VanillaCheck
	for _, n := range sortedKeys(orig) {
		m, ok := w.Maps[n]
		if !ok {
			continue
		}
		o := orig[n]
		vc := VanillaCheck{Map: n}
		for i := range m.Height {
			dh := math.Abs(float64(m.Height[i] - o.h[i]))
			if dh < 1e-3 && m.Walk[i] == o.walk[i] {
				continue
			}
			x, y := i%m.W, i/m.W
			vc.Changed++
			vc.MaxDepth = max(vc.MaxDepth, min(x, y, m.W-1-x, m.H-1-y))
			vc.MaxShift = math.Max(vc.MaxShift, round2(dh))
		}
		for _, c := range w.Crossings {
			nb, from := "", Pt{}
			switch n {
			case c.A:
				nb, from = c.B, c.ArriveB
			case c.B:
				nb, from = c.A, c.ArriveA
			default:
				continue
			}
			if _, placed := w.Pos[nb]; !placed {
				continue
			}
			vc.Neighbour = append(vc.Neighbour, nb)
			for _, wp := range warps {
				if wp.Src != n || wp.Dst == nb {
					continue
				}
				pc := checkJoin(w, z, valleyJoin{entry: "vanilla", kind: "portal", maps: []string{nb, n}, from: from, to: Pt{wp.X, wp.Y}})
				pc.Join = nb + " -> " + n + " " + wp.Name + " (to " + wp.Dst + ")"
				vc.Portals = append(vc.Portals, pc)
			}
		}
		out = append(out, vc)
	}
	return out
}
