package main

import "testing"

// cliffProfile reads a map's walls: blocked cells rise from the nearest floor
// with distance, never falling back, and a map without walls gets the default.
func TestCliffProfileReadsWalls(t *testing.T) {
	m := box("m", 200, 200)
	for i := range m.Height {
		m.Height[i] = 5
	}
	// a 40 cell wide block of wall that climbs 2 per cell up to +10 above the floor
	for y := 30; y < 170; y++ {
		for x := 80; x < 120; x++ {
			d := min(x-79, 120-x)
			m.Walk[y*m.W+x] = 0
			m.Height[y*m.W+x] = 5 + float32(min(2*d, 10))
		}
	}
	p := cliffProfile(m)
	if len(p) != wallReach+1 || p[0] != 0 {
		t.Fatalf("profile %v", p)
	}
	for d := 1; d < len(p); d++ {
		if p[d] < p[d-1] || p[d] > p[d-1]+3.001 {
			t.Fatalf("profile not a monotone cliff at %d: %v", d, p)
		}
	}
	if p[1] < 1.9 || p[1] > 2.1 || p[wallReach] < 9.9 {
		t.Fatalf("profile should follow the 2/cell wall to +10: %v", p)
	}
	flat := box("f", 100, 100)
	if q := cliffProfile(flat); q[wallReach] < 7 {
		t.Fatalf("default cliff %v", q)
	}
}

// A one-cell vertical wall between two walkable lanes becomes a blocked slope
// cut from the high side away from the seams; lanes at the seams, the low lane
// and the high lane beyond the face stay walkable and in place.
func TestRampSteepFacesCutsSlope(t *testing.T) {
	m := box("s", 100, 60) // strip growing east: k = x, lanes = y
	for y := 0; y < m.H; y++ {
		for x := 0; x < m.W; x++ {
			m.Height[y*m.W+x] = 0
			if y >= 30 {
				m.Height[y*m.W+x] = 9
			}
		}
	}
	if n := sheerFaces(m); n != m.W {
		t.Fatalf("expected one sheer face per row, got %d", n)
	}
	cut := rampSteepFaces(m, East)
	if cut == 0 {
		t.Fatal("no face cut")
	}
	// only the columns next to the seams stay sheer
	if n := sheerFaces(m); n == 0 || n > 8 {
		t.Fatalf("%d sheer faces left, want only the seam columns", n)
	}
	mid := 50
	prev := float32(0)
	blocked := 0
	for y := 29; y < 45; y++ {
		i := y*m.W + mid
		if m.Height[i] < prev {
			t.Fatalf("face not monotone at y=%d", y)
		}
		prev = m.Height[i]
		if m.Walk[i] == 0 {
			blocked++
		}
	}
	if blocked < 5 {
		t.Fatalf("face too narrow in the middle: %d", blocked)
	}
	if m.Walk[29*m.W+mid] == 0 || m.Walk[55*m.W+mid] == 0 {
		t.Fatal("lanes beside the face must stay walkable")
	}
	// the seams keep the lane as it was (sheer there, same as the parent)
	for _, k := range []int{0, m.W - 1} {
		if m.Walk[30*m.W+k] == 0 || m.Height[30*m.W+k] != 9 {
			t.Fatalf("seam column %d changed", k)
		}
	}
}
