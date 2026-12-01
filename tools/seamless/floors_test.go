package main

import "testing"

func TestFlattenDiagonalFloor(t *testing.T) {
	m := box("mjolnir_10", 40, 40)
	// a clear diagonal floor: height = 0.3*x + 0.2*y
	for y := 0; y < 40; y++ {
		for x := 0; x < 40; x++ {
			m.Height[y*40+x] = float32(0.3*float64(x) + 0.2*float64(y))
		}
	}
	pl := fitFloorPlane(m, 0)
	if pl.rise < 10 {
		t.Fatalf("expected a large diagonal rise, got %+v", pl)
	}
	flattenFloor(m, pl)
	after := fitFloorPlane(m, 0)
	if after.rise > 1 {
		t.Fatalf("floor still tilted: rise %.2f (before %.2f)", after.rise, pl.rise)
	}
	// median preserved around the original mid-map height (~0.3*20+0.2*20=10)
	if med := median(walkableHeights(m, 0)); med < 8 || med > 12 {
		t.Fatalf("median %v drifted", med)
	}
}

func TestDryMapOffsetToNeighbours(t *testing.T) {
	a := box("mjolnir_04", 30, 30) // dry, sitting high
	b := box("mjolnir_05", 30, 30)
	c := box("mjolnir_03", 30, 30)
	for i := range a.Height {
		a.Height[i] = 12
		b.Height[i] = 2
		c.Height[i] = 2
	}
	lvl := -10.0
	b.WaterLevel, c.WaterLevel = &lvl, &lvl
	b.Water, c.Water = make([]byte, 30*30), make([]byte, 30*30)
	b.Water[15*30+15], c.Water[15*30+15] = 1, 1
	// no water on a
	w := &World{
		Maps:      map[string]*MapInfo{"mjolnir_04": a, "mjolnir_05": b, "mjolnir_03": c},
		Pos:       map[string]Pt{"mjolnir_04": {0, 0}, "mjolnir_05": {30, 0}, "mjolnir_03": {0, 30}},
		Z:         map[string]float64{"mjolnir_04": 0, "mjolnir_05": 0, "mjolnir_03": 0},
		Tiling:    "drawn_edge",
		Component: map[string]int{"mjolnir_04": 0, "mjolnir_05": 0, "mjolnir_03": 0},
		Crossings: []*Crossing{{A: "mjolnir_04", B: "mjolnir_05", SideA: East, SideB: West}, {A: "mjolnir_04", B: "mjolnir_03", SideA: North, SideB: South}},
	}
	w.Pairs = []*Pair{{A: "mjolnir_04", B: "mjolnir_05", TreeEdge: true, Crossings: []int{0}}, {A: "mjolnir_04", B: "mjolnir_03", TreeEdge: true, Crossings: []int{1}}}
	w.Drawn = detectAllDrawn(w.Maps)
	z := map[string]float64{"mjolnir_04": 0, "mjolnir_05": 0, "mjolnir_03": 0}
	rep := applyFloorFixes(w, z)
	if rep.DryMoved != 1 {
		t.Fatalf("expected dry offset, got %+v", rep)
	}
	if z["mjolnir_04"] > -8 {
		t.Fatalf("dry map should drop toward neighbour floor 2, z=%.2f", z["mjolnir_04"])
	}
	// a wet map at the same height is left alone
	d := box("mjolnir_11", 30, 30)
	for i := range d.Height {
		d.Height[i] = 12
	}
	lvl2 := 10.0
	d.WaterLevel = &lvl2
	d.Water = make([]byte, 30*30)
	d.Water[15*30+15] = 1
	w.Maps["mjolnir_11"] = d
	w.Pos["mjolnir_11"] = Pt{60, 0}
	z["mjolnir_11"] = 0
	w.Z["mjolnir_11"] = 0
	before := z["mjolnir_11"]
	applyFloorFixes(w, z)
	if z["mjolnir_11"] != before {
		t.Fatalf("wet map should not get a dry offset, z %v -> %v", before, z["mjolnir_11"])
	}
}

func TestPhantomPlaneIsDryAndDropped(t *testing.T) {
	// leftover water plane 80 cells under the floor must not count as water
	a := box("mjolnir_04", 30, 30)
	b := box("mjolnir_05", 30, 30)
	for i := range a.Height {
		a.Height[i] = 0
		b.Height[i] = 2
	}
	phantom := -80.0
	a.WaterLevel = &phantom
	a.Water = make([]byte, 30*30)
	lvl := -10.0
	b.WaterLevel = &lvl
	b.Water = make([]byte, 30*30)
	b.Water[15*30+15] = 1
	if hasVisibleWater(a) {
		t.Fatal("phantom plane should not count as visible water")
	}
	if !hasVisibleWater(b) {
		t.Fatal("neighbour with a near plane should count as wet")
	}
	w := &World{
		Maps:      map[string]*MapInfo{"mjolnir_04": a, "mjolnir_05": b},
		Pos:       map[string]Pt{"mjolnir_04": {0, 0}, "mjolnir_05": {30, 0}},
		Z:         map[string]float64{"mjolnir_04": 0, "mjolnir_05": 0},
		Tiling:    "drawn_edge",
		Component: map[string]int{"mjolnir_04": 0, "mjolnir_05": 0},
		Crossings: []*Crossing{{A: "mjolnir_04", B: "mjolnir_05", SideA: East, SideB: West}},
	}
	w.Pairs = []*Pair{{A: "mjolnir_04", B: "mjolnir_05", TreeEdge: true, Crossings: []int{0}}}
	w.Drawn = detectAllDrawn(w.Maps)
	z := map[string]float64{"mjolnir_04": 0, "mjolnir_05": 0}
	// water align must not lift 04 to the phantom plane
	alignWater(w, z, nil, nil)
	if z["mjolnir_04"] > 10 {
		t.Fatalf("phantom plane moved 04 by %.1f", z["mjolnir_04"])
	}
	rep := applyFloorFixes(w, z)
	if rep.DryMoved != 1 {
		t.Fatalf("expected a dry offset, got %+v", rep)
	}
}

func TestFlattenRequiresPlanarFloor(t *testing.T) {
	m := box("hilly", 40, 40)
	// a hill on the north, not a plane: rise across the map but poor R²
	for y := 0; y < 40; y++ {
		for x := 0; x < 40; x++ {
			h := 0.0
			if y > 25 {
				h = 20
			}
			m.Height[y*40+x] = float32(h)
		}
	}
	pl := fitFloorPlane(m, 0)
	if pl.r2 >= 0.80 && pl.rise >= 4 {
		// if this accidentally looks planar, the test still documents the gate
		t.Logf("note: synthetic hill r2=%.2f rise=%.1f", pl.r2, pl.rise)
	}
	w := &World{Maps: map[string]*MapInfo{"hilly": m}, Pos: map[string]Pt{"hilly": {}}, Z: map[string]float64{"hilly": 0}}
	rep := applyFloorFixes(w, map[string]float64{"hilly": 0})
	for _, f := range rep.Fixes {
		if f.Map == "hilly" && f.Kind == "flatten" && pl.r2 < 0.80 {
			t.Fatalf("authored hill was flattened: %+v plane %+v", f, pl)
		}
	}
}
