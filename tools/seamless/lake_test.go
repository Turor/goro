package main

import "testing"

func TestMakeLake(t *testing.T) {
	// a 60x40 north-south connector with a carved 8-wide channel at x 26..33
	nm := box("l", 60, 40)
	ramp := make([]float32, len(nm.Height))
	for y := 0; y < 40; y++ {
		for x := 0; x < 60; x++ {
			i := y*60 + x
			ramp[i] = float32(y) * 0.1
			nm.Height[i] = 8
			nm.Walk[i] = 0
			if x >= 26 && x <= 33 {
				nm.Walk[i], nm.Height[i] = 1, float32(y)*0.1
			}
		}
	}
	lr := makeLake(nm, North, ramp, 8)
	if lr == nil || nm.Lake != lr {
		t.Fatal("no lake")
	}
	if lr.Deck != 8*40 || lr.DeckWidth != [2]int{8, 8} {
		t.Fatalf("deck %d %v", lr.Deck, lr.DeckWidth)
	}
	if lr.Level > 0.8-1.5+0.01 || lr.Clearance < 1.5 {
		t.Fatalf("level %.2f clearance %.2f", lr.Level, lr.Clearance)
	}
	for y := 8; y < 32; y++ {
		for x := 0; x < 60; x++ {
			i := y*60 + x
			if (x < 26 || x > 33) && (nm.Water[i] == 0 || nm.walk(x, y) || float64(nm.Height[i]) > lr.Level-1) {
				t.Fatalf("cell %d,%d not open water: h %.2f", x, y, nm.Height[i])
			}
		}
	}
	// shore rows start at the joined edge's height
	if h := nm.Height[0*60+5]; h != ramp[5] {
		t.Fatalf("shore at the edge %.2f, ramp %.2f", h, ramp[5])
	}
	if len(lr.Models) < 3 || lr.Models[0].Name != bridgeEnd || lr.Models[len(lr.Models)-1].Name != bridgeEnd {
		t.Fatalf("bridge models %+v", lr.Models)
	}
	bx := bridgeBoxes(nm)
	if len(bx) == 0 || lr.Boxes != len(bx) {
		t.Fatal("no bridge boxes")
	}
	// the blend may move the field: the level follows the deck
	for i := range nm.Height {
		if nm.Walk[i] != 0 {
			nm.Height[i] -= 2
		}
	}
	settleLake(nm)
	if lr.Clearance < 1.5 || lr.Level > 0.8-3.5+0.01 {
		t.Fatalf("settled level %.2f clearance %.2f", lr.Level, lr.Clearance)
	}
}
