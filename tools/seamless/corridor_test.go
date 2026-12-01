package main

import "testing"

func TestTierTops(t *testing.T) {
	v := []float64{-3, -3, 5, 5, 6, 5, 13, 14, 13, 14}
	lo, hi := tierTops(v, -3)
	if lo < 4.5 || lo > 6 || hi < 13 || hi > 14 {
		t.Fatalf("tiers %v %v", lo, hi)
	}
}

func TestSecCapped(t *testing.T) {
	if s := sec(0); s != 1 {
		t.Fatal(s)
	}
	if s := sec(20); s > 1.42 {
		t.Fatalf("a path along the seam is not widened without bound: %v", s)
	}
}

func TestCitySharesNothing(t *testing.T) {
	w := &World{Maps: map[string]*MapInfo{"town": {Class: "town"}, "fld": {Class: "field"}, "f2": {Class: "field"}}}
	g := blendSeam{a: "town", b: "fld"}
	sh := g.shares(w)
	if sh["town"] != 0 || sh["fld"] != 1 {
		t.Fatalf("city side takes part of the step: %v", sh)
	}
	g = blendSeam{a: "f2", b: "fld"}
	if sh := g.shares(w); sh["f2"] != 0.5 {
		t.Fatalf("fields split the step: %v", sh)
	}
}

func TestCityOwnsOverlap(t *testing.T) {
	mk := func(c string) *MapInfo { return &MapInfo{Class: c, W: 40, H: 40} }
	w := &World{Maps: map[string]*MapInfo{"town": mk("town"), "fld": mk("field")}, Pos: map[string]Pt{"town": {0, 0}, "fld": {0, 20}}}
	g, ok := pairSeam(w, "town", "fld")
	if !ok || g.a != "town" || g.line != g.s1-cityEdge {
		t.Fatalf("city should own the overlap up to its border band: %+v", g)
	}
	w.Pos = map[string]Pt{"town": {0, 20}, "fld": {0, 0}}
	g, _ = pairSeam(w, "town", "fld")
	if g.b != "town" || g.line != g.s0-1+cityEdge {
		t.Fatalf("city should own the overlap up to its border band: %+v", g)
	}
}
