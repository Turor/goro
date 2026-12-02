package main

import "testing"

// A projected strip repeats the parent's edge lanes (floor, walk flag, a blocked
// lane as a wall) along its length and eases onto the far map at the seam.
func TestProjectStripExtrudesParentEdge(t *testing.T) {
	a := box("a", 60, 60)
	b := box("b", 60, 60)
	for i := range a.Height {
		a.Height[i] = 10
	}
	for i := range b.Height {
		b.Height[i] = 20
	}
	// lanes y=26..40 of a are blocked through the whole border band: a wall at height 40
	for y := 26; y <= 40; y++ {
		for x := 30; x < a.W; x++ {
			a.Walk[y*a.W+x] = 0
			a.Height[y*a.W+x] = 40
		}
	}
	w := gapWorld(a, b, 40, East)
	w.Drawn["a"] = DrawnBox{West: 0, South: 0, East: a.W - 1, North: a.H - 1}
	w.Drawn["b"] = DrawnBox{West: 0, South: 0, East: b.W - 1, North: b.H - 1}
	z := map[string]float64{"a": 0, "b": 0}
	w.ForceExtend = map[[2]string]string{pairKey("a", "b"): "a"}
	w.OnlyGaps = map[[2]string]bool{pairKey("a", "b"): true}
	w.ProjectGaps = map[[2]string]bool{pairKey("a", "b"): true}
	gr := applyDrawnGaps(w, z, map[string]bool{})
	if gr.Extended != 1 {
		t.Fatalf("report %+v", gr)
	}
	name := gr.Seams[0].Maps[0]
	if !w.Projected[name] {
		t.Fatalf("strip %s not marked projected", name)
	}
	m := w.Maps[name]
	at := func(k, y int) (float32, bool) { i := y*m.W + k; return m.Height[i], m.Walk[i] != 0 }
	if h, ok := at(0, 10); h != 10 || !ok {
		t.Fatalf("lane 10 at the parent edge: %v %v", h, ok)
	}
	// the wall is a cliff face: it rises from the lane floor (10) with distance
	// and reaches a crest well above it, never lower than the step before
	prev := float32(10)
	for y := 25; y <= 33; y++ { // 25 is the walkable lane next to the wall
		h, ok := at(20, y)
		if y == 25 && !ok {
			t.Fatalf("lane 25 should be floor")
		}
		if y > 25 && (ok || h < prev-0.01) {
			t.Fatalf("wall at y=%d: height %v walk %v after %v", y, h, ok, prev)
		}
		prev = h
	}
	if h, _ := at(20, 33); h < 10+6 {
		t.Fatalf("cliff crest %v should stand 6+ above the floor", h)
	}
	if h, ok := at(0, 30); h != 40 || ok {
		t.Fatalf("the wall meets the parent's edge cell: %v %v", h, ok)
	}
	if h, ok := at(m.W-1, 10); h != 20 || !ok {
		t.Fatalf("far seam should meet b at 20: %v %v", h, ok)
	}
	if h, _ := at(m.W-1, 30); h != 20 {
		t.Fatalf("wall eases onto b at the seam: %v", h)
	}
	// the cliff and the lane still walk end to end
	if ok, _ := extPath(w, "a", name, "b", 3); !ok {
		t.Fatalf("strip no longer walks")
	}
}
