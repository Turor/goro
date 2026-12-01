package main

import "testing"

func gapWorld(a, b *MapInfo, gap int, side Side) *World {
	if a.Water == nil {
		a.Water = make([]byte, a.W*a.H)
	}
	if b.Water == nil {
		b.Water = make([]byte, b.W*b.H)
	}
	posB := Pt{a.W + gap, 0}
	if side == North {
		posB = Pt{0, a.H + gap}
	}
	w := &World{
		Tiling:     "drawn_edge",
		Maps:       map[string]*MapInfo{a.Name: a, b.Name: b},
		Pos:        map[string]Pt{a.Name: {0, 0}, b.Name: posB},
		Z:          map[string]float64{a.Name: 0, b.Name: 0},
		Component:  map[string]int{a.Name: 0, b.Name: 0},
		Components: [][]string{{a.Name, b.Name}},
		Crossings: []*Crossing{{
			A: a.Name, B: b.Name, SideA: side, SideB: opposite(side),
			PortalA: Pt{a.W - 1, a.H / 2}, PortalB: Pt{0, b.H / 2},
		}},
	}
	if side == North {
		w.Crossings[0].PortalA = Pt{a.W / 2, a.H - 1}
		w.Crossings[0].PortalB = Pt{b.W / 2, 0}
	}
	w.Pairs = []*Pair{{A: a.Name, B: b.Name, TreeEdge: true, Crossings: []int{0}, Offset: posB}}
	w.Drawn = detectAllDrawn(w.Maps)
	return w
}

func TestExtendMeetsInTheMiddle(t *testing.T) {
	a := box("a", 40, 40)
	b := box("b", 40, 40)
	w := gapWorld(a, b, 10, East)
	z := map[string]float64{"a": 0, "b": 0}
	isNew := map[string]bool{}
	rep := applyDrawnGaps(w, z, isNew)
	if rep.Extended != 1 || rep.Transitions != 0 {
		t.Fatalf("report %+v", rep)
	}
	s := rep.Seams[0]
	if s.Kind != "extend" || s.DepthA+s.DepthB != 10 || s.Cells != 10*40 {
		t.Fatalf("seam %+v", s)
	}
	if len(s.Maps) != 2 {
		t.Fatalf("wanted both sides to grow, maps %v why %s", s.Maps, s.Why)
	}
	// the two strips should cover the 10-cell gap without a hole or overlap
	cover := map[int]string{}
	for n, m := range w.Maps {
		if n == "a" || n == "b" {
			continue
		}
		p := w.Pos[n]
		for y := 0; y < m.H; y++ {
			for x := 0; x < m.W; x++ {
				wx := p.X + x
				if wx < 40 || wx > 49 {
					t.Fatalf("%s cell %d,%d landed at world x=%d outside the gap", n, x, y, wx)
				}
				if other, ok := cover[wx]; ok && other != n {
					// meeting cell is ok if they share the mid line; depths 5+5 should not overlap
					t.Fatalf("overlap at x=%d between %s and %s", wx, other, n)
				}
				cover[wx] = n
			}
		}
	}
	if len(cover) != 10 {
		t.Fatalf("covered %d of 10 gap columns: %v", len(cover), cover)
	}
	// walkable corridor along the portal row (y=20)
	walked := 0
	for n, m := range w.Maps {
		if n == "a" || n == "b" {
			continue
		}
		p := w.Pos[n]
		for x := 0; x < m.W; x++ {
			if m.walk(x, 20-p.Y) {
				walked++
			}
		}
	}
	if walked != 10 {
		t.Fatalf("corridor covers %d of 10 gap cells", walked)
	}
}

func TestExtendCityLeavesTheFieldToGrow(t *testing.T) {
	a := box("geffen", 40, 40)
	a.Class = "town"
	b := box("gef_fild01", 40, 40)
	w := gapWorld(a, b, 8, East)
	rep := applyDrawnGaps(w, map[string]float64{"geffen": 0, "gef_fild01": 0}, map[string]bool{})
	if rep.Extended != 1 {
		t.Fatalf("report %+v", rep)
	}
	s := rep.Seams[0]
	if s.DepthA != 0 || s.DepthB != 8 {
		t.Fatalf("city should not grow, field takes the gap: %+v", s)
	}
	if len(s.Maps) != 1 || s.Maps[0] != "gef_fild01_ext_w" {
		t.Fatalf("maps %v why %s", s.Maps, s.Why)
	}
	if len(rep.NewMaps) != 1 || rep.NewMaps[0].Extension == nil || rep.NewMaps[0].Extension.Map != "gef_fild01" || rep.NewMaps[0].Extension.Grow != 8 {
		t.Fatalf("extension %+v", rep.NewMaps)
	}
}

func TestExtendSkipsLoopResidual(t *testing.T) {
	a := box("a", 20, 20)
	b := box("b", 20, 20)
	w := gapWorld(a, b, 200, East)
	w.Pairs[0].TreeEdge = false
	rep := applyDrawnGaps(w, map[string]float64{"a": 0, "b": 0}, map[string]bool{})
	if rep.Skipped != 1 || rep.Seams[0].Kind != "skipped" {
		t.Fatalf("report %+v", rep)
	}
	if w.Maps["a_ext_e"] != nil || w.Maps["trans_a_b"] != nil {
		t.Fatalf("loop residual grew a strip")
	}
}

func TestExtendBiomeConflictUsesTransition(t *testing.T) {
	a := box("a", 30, 30)
	b := box("b", 30, 30)
	a.Water = make([]byte, 30*30)
	b.Water = make([]byte, 30*30)
	// a is a lake along its east edge; b is a high dry cliff
	for y := 0; y < 30; y++ {
		a.Water[y*30+29] = 1
		b.Walk[y*30+0] = 0
		b.Height[y*30+0] = 20
	}
	lvl := -10.0
	a.WaterLevel = &lvl
	w := gapWorld(a, b, 6, East)
	rep := applyDrawnGaps(w, map[string]float64{"a": 0, "b": 0}, map[string]bool{})
	if rep.Transitions != 1 {
		t.Fatalf("wanted a transition, got %+v", rep)
	}
	if w.Maps["trans_a_b"] == nil {
		t.Fatalf("missing transition map: %+v", rep.Seams)
	}
}

func TestExtendCoherentSideTakesFullWidth(t *testing.T) {
	a := paddedField("a", 40, 40, 2, 2, 2, 2, 4)
	b := box("b", 40, 40)
	// b's facing edge is an almost empty pad: only two walkable cells, no
	// cliffs, no water. a has a continuous cliffed entrance.
	for y := 0; y < 40; y++ {
		b.Walk[y*40+0] = 0
		b.Walk[y*40+1] = 0
		b.Height[y*40+0] = 0
		b.Height[y*40+1] = 0
	}
	b.Walk[20*40+0] = 1
	b.Walk[21*40+0] = 1
	w := gapWorld(a, b, 6, East)
	rep := applyDrawnGaps(w, map[string]float64{"a": 0, "b": 0}, map[string]bool{})
	if rep.Extended != 1 {
		t.Fatalf("report %+v", rep)
	}
	s := rep.Seams[0]
	if s.DepthA+s.DepthB != s.Gap {
		t.Fatalf("depths %d+%d != gap %d: %+v", s.DepthA, s.DepthB, s.Gap, s)
	}
	if s.DepthA == 0 || s.DepthA < s.DepthB {
		t.Fatalf("coherent cliffed side should take the gap (or the larger share): %+v", s)
	}
}
