package main

import (
	"math"
	"testing"
)

// ringWorld places four maps around a 40x40 hole and a fifth map joined to
// a across a 9-cell gap: the voids a top view shows as black.
func ringWorld() *World {
	// one terrain under the whole ring: height = (x+y)/10 in world cells,
	// which the fill (a harmonic surface) should reproduce
	pos := map[string]Pt{"a": {0, 0}, "b": {0, 70}, "c": {0, 30}, "d": {70, 30}, "e": {109, 0}}
	size := map[string]Pt{"a": {100, 30}, "b": {100, 30}, "c": {30, 40}, "d": {30, 40}, "e": {40, 30}}
	w := &World{Maps: map[string]*MapInfo{}, Pos: pos, Z: map[string]float64{}}
	for n, sz := range size {
		m := box(n, sz.X, sz.Y)
		for y := 0; y < sz.Y; y++ {
			for x := 0; x < sz.X; x++ {
				m.Height[y*sz.X+x] = float32(pos[n].X+x+pos[n].Y+y) / 10
			}
		}
		w.Maps[n] = m
	}
	w.Components = [][]string{{"a", "b", "c", "d", "e"}}
	w.Component = map[string]int{"a": 0, "b": 0, "c": 0, "d": 0, "e": 0}
	w.Pairs = []*Pair{{A: "a", B: "e"}}
	return w
}

func TestVoidFill(t *testing.T) {
	w := ringWorld()
	z := map[string]float64{"a": 0, "b": 0, "c": 0, "d": 0, "e": 0}
	vs := measureVoids(w, 64)
	if vs.HoleCells != 40*40 || vs.GapCells != 9*30 {
		t.Fatalf("voids before: holes %d gaps %d", vs.HoleCells, vs.GapCells)
	}
	fw, fs := fillVoids(w, z, 64)
	if fs.Patches != 2 {
		t.Fatalf("patches %d", fs.Patches)
	}
	if after := measureVoids(fw, 64); after.Cells != 0 {
		t.Fatalf("voids after fill: %+v", after)
	}
	if len(w.Maps) != 5 {
		t.Fatal("fill changed the input world")
	}
	for _, f := range fs.Fills {
		m := fw.Maps[f.Name]
		if m == nil || m.Class != "fill" {
			t.Fatalf("%s not placed", f.Name)
		}
		if f.Walkable != f.Cells {
			t.Errorf("%s: %d of %d cells walkable between walkable maps", f.Name, f.Walkable, f.Cells)
		}
		// the fill carries the terrain on: every cell within 0.5 of the
		// surface the maps share (the gap strip's open ends are free, so
		// its corners bend a little)
		for y := 0; y < m.H; y++ {
			for x := 0; x < m.W; x++ {
				if m.Hidden[y*m.W+x] {
					continue
				}
				p := fw.Pos[f.Name].Add(Pt{x, y})
				if d := math.Abs(float64(m.Height[y*m.W+x]) - float64(p.X+p.Y)/10); d > 0.5 {
					t.Fatalf("%s: cell %v height %.2f, terrain %.2f", f.Name, p, m.Height[y*m.W+x], float64(p.X+p.Y)/10)
				}
			}
		}
		if f.MaxSlope > 0.3 {
			t.Errorf("%s: max slope %.2f", f.Name, f.MaxSlope)
		}
	}
}

func TestOpenWallBand(t *testing.T) {
	// a wall row at x=20 on a blocked 8-high terrace between ground at 0
	// (x < 14) and a field at 4 (x > 26)
	m := box("f", 60, 60)
	for y := 0; y < 60; y++ {
		for x := 0; x < 60; x++ {
			i := y*60 + x
			switch {
			case x < 14:
				m.Height[i] = 0
			case x <= 26:
				m.Height[i], m.Walk[i] = 8, 0
			default:
				m.Height[i] = 4
			}
		}
	}
	var pts [][2]float64
	for y := 0; y < 60; y += 4 {
		pts = append(pts, [2]float64{20, float64(y)})
	}
	var wr WallResult
	openWallBand(m, pts, 7, "", 0, &wr)
	if wr.Opened == 0 || wr.Before < 4 {
		t.Fatalf("band: %+v", wr)
	}
	if wr.After > 1.2 {
		t.Fatalf("terrace not ramped: step %.2f -> %.2f", wr.Before, wr.After)
	}
	for y := 4; y < 56; y++ {
		for x := 14; x <= 26; x++ {
			if !m.walk(x, y) {
				t.Fatalf("cell %d,%d still blocked", x, y)
			}
		}
	}
	// on an edges map the band runs out to the near side too
	m2 := box("g", 60, 60)
	for i := range m2.Walk {
		if i%60 >= 40 {
			m2.Walk[i], m2.Height[i] = 0, 8
		}
	}
	var wr2 WallResult
	openWallBand(m2, [][2]float64{{44, 30}}, 4, "e", 20, &wr2)
	if !m2.walk(59, 30) || !m2.walk(44, 30) || m2.walk(59, 50) {
		t.Fatalf("edge band: %+v", wr2)
	}
	if !nearSide("e w n/40", 230, 10, 240, 240, edgeDepth("e w n/40", 32)) || nearSide("e w n/40", 120, 10, 240, 240, 40) {
		t.Fatal("nearSide")
	}
}
