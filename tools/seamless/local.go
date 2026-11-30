package main

import "sort"

// LocalConflict is a problem seen from one map when its neighbours are
// placed by their own pair offsets (a local frame) instead of the global
// solve. Only these are visible to a player standing on Map.
type LocalConflict struct {
	Map   string  `json:"map"`
	N1    string  `json:"n1"`
	N2    string  `json:"n2"`
	Kind  string  `json:"kind"` // "corner loop" or "neighbours overlap"
	Error float64 `json:"error_cells,omitempty"`
	Cells int     `json:"walkable_cells,omitempty"`
}

// viewRadius is how far past a map's walkable box a player can see.
const viewRadius = 20

func (w *World) pairOffset(a, b string) (Pt, bool) {
	for _, p := range w.Pairs {
		if p.A == a && p.B == b {
			return p.Offset, true
		}
		if p.A == b && p.B == a {
			return Pt{-p.Offset.X, -p.Offset.Y}, true
		}
	}
	return Pt{}, false
}

// LocalFrames checks every map in its own frame: neighbours placed by pair
// offset, then corner loops between two neighbours that also touch, and
// overlaps between two neighbours inside the visible area.
func (w *World) LocalFrames() []LocalConflict {
	nbrs := map[string][]string{}
	for _, p := range w.Pairs {
		nbrs[p.A] = append(nbrs[p.A], p.B)
		nbrs[p.B] = append(nbrs[p.B], p.A)
	}
	var out []LocalConflict
	for _, m := range sortedKeys(nbrs) {
		ns := nbrs[m]
		sort.Strings(ns)
		pos := map[string]Pt{}
		for _, n := range ns {
			pos[n], _ = w.pairOffset(m, n)
		}
		mm := w.Maps[m]
		view := Rect{mm.BBox.X0 - viewRadius, mm.BBox.Y0 - viewRadius, mm.BBox.X1 + viewRadius, mm.BBox.Y1 + viewRadius}
		for i := 0; i < len(ns); i++ {
			for j := i + 1; j < len(ns); j++ {
				a, b := ns[i], ns[j]
				if a == b {
					continue
				}
				if off, ok := w.pairOffset(a, b); ok {
					e := dist(pos[b].Sub(pos[a]), off)
					if e > 3 {
						out = append(out, LocalConflict{Map: m, N1: a, N2: b, Kind: "corner loop", Error: round2(e)})
					}
					continue
				}
				ma, mb := w.Maps[a], w.Maps[b]
				in := ma.BBox.Add(pos[a].X, pos[a].Y).Intersect(mb.BBox.Add(pos[b].X, pos[b].Y)).Intersect(view)
				if in.Empty() {
					continue
				}
				cells := 0
				for y := in.Y0; y <= in.Y1; y++ {
					for x := in.X0; x <= in.X1; x++ {
						if ma.walk(x-pos[a].X, y-pos[a].Y) && mb.walk(x-pos[b].X, y-pos[b].Y) {
							cells++
						}
					}
				}
				if cells > 0 {
					out = append(out, LocalConflict{Map: m, N1: a, N2: b, Kind: "neighbours overlap", Cells: cells})
				}
			}
		}
	}
	return out
}
