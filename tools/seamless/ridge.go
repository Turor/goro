package main

import "math"

// fixWetRidges (t493u) lowers the ground that stands above the water line
// right at a seam where both maps are under water a few cells back (each
// map's border rim meeting the other's: hugel / hu_fild06). Cells within
// 6 of the drawn seam on both sides drop to 1 below the lower water line;
// only lines with water 6 cells back on both sides are touched, so
// shores, bridges and islands away from the seam stay. only limits it to
// pairs of those maps (the water-table list) when non-nil.
func fixWetRidges(w *World, only map[string]bool) (cells, seams int) {
	for _, k := range sortedPairKeys(waterNeighbors(w, nil)) {
		a, b := k[0], k[1]
		if only != nil && (!only[a] || !only[b]) {
			continue
		}
		la, okA := waterLevel(w, w.Z, a)
		lb, okB := waterLevel(w, w.Z, b)
		if !okA || !okB {
			continue
		}
		ba, _ := drawnWorld(w, a)
		bb, _ := drawnWorld(w, b)
		sd, gap, lat := facing(ba, bb, "")
		if abs(gap) > 1 || lat < 10 {
			continue
		}
		lv := math.Min(la, lb) - 1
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
		touched := 0
		for t := lo; t <= hi; t++ {
			x1, y1 := cell(t, ea+6*da)
			x2, y2 := cell(t, eb-6*da)
			h1, _, ok1 := worldH(w, a, x1, y1)
			h2, _, ok2 := worldH(w, b, x2, y2)
			if !ok1 || !ok2 || h1 >= la || h2 >= lb {
				continue
			}
			for d := 0; d < 6; d++ {
				for _, s := range []struct {
					n    string
					line int
				}{{a, ea + d*da}, {b, eb - d*da}} {
					x, y := cell(t, s.line)
					if h, _, ok := worldH(w, s.n, x, y); ok && h > lv {
						m := w.Maps[s.n]
						m.Height[w.idx(s.n, x, y)] = float32(lv - w.Z[s.n])
						cells++
						touched++
					}
				}
			}
		}
		if touched > 0 {
			seams++
		}
	}
	return cells, seams
}
