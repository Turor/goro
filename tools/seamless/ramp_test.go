package main

import (
	"math"
	"testing"
)

// TestReRampStripFollowsBothEnds: an open strip north of a, south of b,
// ramps each line from the ground just south of it to the ground just north
// of it (b's edge is uneven: low road on the west half, a hill on the east),
// where fillRamp's whole-edge means would leave the road side metres high.
func TestReRampStripFollowsBothEnds(t *testing.T) {
	a, s, b := box("a", 40, 40), box("s", 40, 20), box("b", 40, 40)
	for i := range b.Height {
		if i%b.W >= 20 {
			b.Height[i] = 10
		}
	}
	fillRamp(s, North, 0, 5) // the whole-edge mean of b is 5
	w := &World{Maps: map[string]*MapInfo{"a": a, "s": s, "b": b},
		Pos: map[string]Pt{"a": {0, 0}, "s": {0, 40}, "b": {0, 60}}}
	z := map[string]float64{"a": 1, "s": 0, "b": -2}
	sides := map[string]connSide{"s": {Near: "a", Far: "b", Side: North},
		"v": {Near: "a", Far: "b", Side: North, Valley: true}}
	if n := reRampStrips(w, z, sides); n != 1 {
		t.Fatalf("re-ramped %d strips, want 1 (valleys keep their carve)", n)
	}
	for _, c := range []struct {
		x       int
		lo, top float64
	}{{5, 1, -2}, {35, 1, 8}} {
		got0 := float64(s.Height[c.x])
		got1 := float64(s.Height[(s.H-1)*s.W+c.x])
		if math.Abs(got0-c.lo) > 1e-4 || math.Abs(got1-c.top) > 1e-4 {
			t.Errorf("x %d: strip runs %.2f -> %.2f, want %.2f -> %.2f", c.x, got0, got1, c.lo, c.top)
		}
	}
}
