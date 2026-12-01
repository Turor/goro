package main

import "testing"

// rimField is a 100x80 field: walkable ground at 5 inside a 6-cell
// unwalkable rim. The east rim (A) or west rim (B) dips toward the edge the
// way RO maps do: a few cells a few units down, then the flat outer pad.
func rimField(name string, eastDip, westDip bool) *MapInfo {
	m := box(name, 100, 80)
	for y := 0; y < m.H; y++ {
		for x := 0; x < m.W; x++ {
			i := y*m.W + x
			m.Height[i] = 5
			if x < 6 || x > 93 || y < 6 || y > 73 {
				m.Walk[i] = 0
			}
			switch {
			case eastDip && x >= 94 && x <= 98:
				m.Height[i] = -2 // 7 below the ground: under FlattenEdges' 8
			case eastDip && x == 99:
				m.Height[i] = 0
			case westDip && x == 0:
				m.Height[i] = 0
			case westDip && x >= 1 && x <= 4:
				m.Height[i] = -1
			}
		}
	}
	m.BBox = Rect{6, 6, 93, 73}
	return m
}

// walkSeam walks every row across the drawn seam between a (west) and b
// (east), reading whichever map owns the cell, and returns the deepest dip
// below the lower of the two ends of the walk.
func walkSeam(w *World) float64 {
	pa, pb := w.Pos["a"], w.Pos["b"]
	da, db := w.Drawn["a"], w.Drawn["b"]
	worst := 0.0
	for y := 10; y < 70; y++ {
		x0, x1 := pa.X+da.East-10, pb.X+db.West+10
		h := func(wx int) float64 {
			if wx <= pa.X+da.East {
				return w.Z["a"] + float64(w.Maps["a"].height(wx-pa.X, y-pa.Y))
			}
			return w.Z["b"] + float64(w.Maps["b"].height(wx-pb.X, y-pb.Y))
		}
		lo := min(h(x0), h(x1))
		for x := x0; x <= x1; x++ {
			worst = max(worst, lo-h(x))
		}
	}
	return worst
}

func TestSeamWalkHasNoEdgeDips(t *testing.T) {
	ws := pairWarps("a", "b", 0)
	mk := func() map[string]*MapInfo {
		return map[string]*MapInfo{"a": rimField("a", true, false), "b": rimField("b", false, true)}
	}
	raw := BuildWorldOpts(mk(), ws, 10, "a", Options{Tiling: "drawn_edge"})
	if d := walkSeam(raw); d < 5 {
		t.Fatalf("the unfixed rims should dip about 7 at the seam, walk saw %.2f", d)
	}
	maps := mk()
	r := flattenAll(maps, 8, 8)
	if r.Cells != 0 {
		t.Fatalf("FlattenEdges should leave a 7-unit rim alone (%d cells)", r.Cells)
	}
	if r.RimMaps != 2 || r.RimCells == 0 {
		t.Fatalf("rim dips %+v, want both maps fixed", r)
	}
	fixed := BuildWorldOpts(maps, ws, 10, "a", Options{Tiling: "drawn_edge"})
	if d := walkSeam(fixed); d > rimDipMin {
		t.Fatalf("seam walk still dips %.2f below its ends", d)
	}
	// the fix must not move anything: drawn edges read the authored rim
	for _, n := range []string{"a", "b"} {
		if fixed.Pos[n] != raw.Pos[n] || fixed.Drawn[n] != raw.Drawn[n] {
			t.Fatalf("%s moved: pos %v -> %v, drawn %+v -> %+v", n, raw.Pos[n], fixed.Pos[n], raw.Drawn[n], fixed.Drawn[n])
		}
	}
	// walkable ground that really slopes to the edge is left alone
	m := rimField("c", false, false)
	for y := 0; y < m.H; y++ {
		for x := 90; x < 100; x++ {
			m.Walk[y*m.W+x] = 1
			m.Height[y*m.W+x] = 5 - float32(x-90)
		}
	}
	if n := FillRimDips(m); n != 0 {
		t.Fatalf("walkable slope changed (%d cells)", n)
	}
}
