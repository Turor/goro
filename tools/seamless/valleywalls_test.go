package main

import "testing"

// two original fields with a walled entrance, a generated valley between
// them: after applyValleyCliffs the road is graded and the walls run through.
func TestValleyCliffsJoin(t *testing.T) {
	field := func(n string, wallL, wallR int, floor, rise float32) *MapInfo {
		m := &MapInfo{Name: n, Class: "field", W: 40, H: 20}
		m.Height = make([]float32, 40*20)
		m.Walk = make([]byte, 40*20)
		m.Hidden = map[int]bool{}
		for y := 0; y < 20; y++ {
			for x := 0; x < 40; x++ {
				i := y*40 + x
				if x >= wallL && x <= wallR {
					m.Walk[i] = 1
					m.Height[i] = floor
				} else {
					m.Height[i] = floor + rise
				}
			}
		}
		return m
	}
	// valley: 40 wide, 30 long, starts as a flat ramp with a narrow path, no walls
	v := &MapInfo{Name: "v", Class: "new", W: 40, H: 30}
	v.Height = make([]float32, 40*30)
	v.Walk = make([]byte, 40*30)
	v.Hidden = map[int]bool{}
	for y := 0; y < 30; y++ {
		for x := 0; x < 40; x++ {
			i := y*30 + x
			_ = i
			i = y*40 + x
			h := float32(2 + float32(y)*0.2)
			v.Height[i] = h
			if x >= 16 && x <= 24 {
				v.Walk[i] = 1
			} else {
				v.Height[i] = h + 2 // shy bank, not a real cliff
			}
		}
	}
	a := field("a", 12, 20, 4, 8)
	b := field("b", 18, 26, 10, 8)
	// layout: a (0,0) 40x20, v (0,10) 40x30 overlapping a by 10, b (0,30) 40x20 overlapping v by 10
	w := &World{
		Maps: map[string]*MapInfo{"a": a, "v": v, "b": b},
		Pos:  map[string]Pt{"a": {0, 0}, "v": {0, 10}, "b": {0, 30}},
	}
	z := map[string]float64{"a": 0, "v": 0, "b": 0}
	isNew := map[string]bool{"v": true}
	sides := map[string]connSide{"v": {Near: "a", Far: "b", Side: North, Valley: true}}
	r := applyValleyCliffs(w, z, isNew, sides)
	if len(r.Zones) != 1 {
		t.Fatalf("zones %+v", r.Zones)
	}
	zone := r.Zones[0]
	t.Logf("zone %+v", zone)
	if zone.After != "fixed" && zone.After != "already ok" {
		t.Fatalf("after %s before %s", zone.After, zone.Before)
	}
	// mid-corridor floor is between 4 and 10
	mid := v.Height[15*40+20]
	if mid < 5 || mid > 9 {
		t.Errorf("mid floor %v, want ~7", mid)
	}
	// banks at mid y, outside the walls, are raised
	left := v.Height[15*40+2]
	right := v.Height[15*40+38]
	if left < mid+4 || right < mid+4 {
		t.Errorf("banks not raised: floor %v left %v right %v", mid, left, right)
	}
}

func TestWalledJoinAbut(t *testing.T) {
	mk := func(n string) *MapInfo {
		m := &MapInfo{Name: n, Class: "field", W: 20, H: 80}
		m.Height = make([]float32, 20*80)
		m.Walk = make([]byte, 20*80)
		m.Hidden = map[int]bool{}
		for i := range m.Height {
			m.Height[i] = 3
		}
		return m
	}
	a, b := mk("a"), mk("b")
	// a at (0,0) 20x80, b at (20,0) 20x80: they abut at x=19/20
	w := &World{Maps: map[string]*MapInfo{"a": a, "b": b}, Pos: map[string]Pt{"a": {0, 0}, "b": {20, 0}}}
	z := map[string]float64{"a": 0, "b": 0}
	zone, err := applyWalledJoin(w, z, WalledJoinSpec{A: "a", B: "b", Align: "south", Length: 40, Width: 14})
	if err != nil {
		t.Fatal(err)
	}
	if zone.After != "fixed" || zone.Cells == 0 {
		t.Fatalf("%+v", zone)
	}
	// a walkable opening exists at the south window on the shared edge
	walk := 0
	for y := 0; y < 40; y++ {
		if a.walk(19, y) {
			walk++
		}
	}
	if walk < 8 {
		t.Fatalf("corridor not opened: %d walkable edge cells", walk)
	}
}
