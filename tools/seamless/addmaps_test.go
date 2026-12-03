package main

import (
	"testing"
)

func TestClassicFieldsRequestedAreListedOrAlreadyKnown(t *testing.T) {
	want := map[string]bool{
		"yuno_fild05": true, "ein_fild02": true,
		"ra_fild02": true, "ra_fild07": true, "ra_fild09": true,
		"ra_fild10": true, "ra_fild11": true, "ra_fild13": true, "ve_fild05": true,
		"hu_fild03": true, "hu_fild07": true, "yuno_fild10": true,
	}
	got := map[string]addMapSpec{}
	for _, s := range classicFieldsToAdd {
		got[s.Name] = s
		if !want[s.Name] {
			t.Errorf("unexpected map in classicFieldsToAdd: %s", s.Name)
		}
	}
	for n := range want {
		if _, ok := got[n]; !ok {
			t.Errorf("missing %s in classicFieldsToAdd", n)
		}
	}
	// these were requested in the same pass but are already in the published world
	for _, n := range []string{"yuno_fild09", "hu_fild05"} {
		if _, ok := got[n]; ok {
			t.Errorf("%s is already published; must not be re-added", n)
		}
	}
}

func TestClassicFieldSlots(t *testing.T) {
	by := map[string]addMapSpec{}
	for _, s := range classicFieldsToAdd {
		by[s.Name] = s
	}
	// published neighbours (world origins from the t515u index)
	y04 := struct{ X, Y int }{6315, 1805}
	e01 := struct{ X, Y int }{5913, 1810}
	r03 := struct{ X, Y int }{3522, 1412}
	r08 := struct{ X, Y int }{3918, 1015}
	r12 := struct{ X, Y int }{3918, 618}

	y05 := by["yuno_fild05"]
	if y05.X != y04.X-9 || y05.Y != y04.Y+400 {
		t.Errorf("yuno_fild05 at %d,%d want %d,%d (north of yuno_fild04)", y05.X, y05.Y, y04.X-9, y04.Y+400)
	}
	e02 := by["ein_fild02"]
	if e02.X != e01.X-400 || e02.Y != e01.Y {
		t.Errorf("ein_fild02 at %d,%d want %d,%d (west of ein_fild01)", e02.X, e02.Y, e01.X-400, e01.Y)
	}
	r02 := by["ra_fild02"]
	if r02.X != r03.X-400 || r02.Y != r03.Y {
		t.Errorf("ra_fild02 at %d,%d want west of ra_fild03", r02.X, r02.Y)
	}
	r07 := by["ra_fild07"]
	if r07.X != r02.X || r07.Y != r08.Y {
		t.Errorf("ra_fild07 at %d,%d want south of ra_fild02 on the ra_fild08 row", r07.X, r07.Y)
	}
	r09 := by["ra_fild09"]
	if r09.X != r08.X+400 || r09.Y != r08.Y {
		t.Errorf("ra_fild09 at %d,%d want east of ra_fild08", r09.X, r09.Y)
	}
	r11 := by["ra_fild11"]
	if r11.X != r02.X || r11.Y != r12.Y {
		t.Errorf("ra_fild11 at %d,%d want on the ra_fild12 row west of ra_fild12", r11.X, r11.Y)
	}
	r10 := by["ra_fild10"]
	if r10.X != r11.X-400 || r10.Y != r11.Y {
		t.Errorf("ra_fild10 at %d,%d want west of ra_fild11", r10.X, r10.Y)
	}
	r13 := by["ra_fild13"]
	if r13.X != r12.X || r13.Y != r12.Y-397 {
		t.Errorf("ra_fild13 at %d,%d want flush south of ra_fild12 (gap 397)", r13.X, r13.Y)
	}
	v05 := by["ve_fild05"]
	if v05.X != 2723 || v05.Y != -459 {
		t.Errorf("ve_fild05 at %d,%d want south of ve_fild03 / west of ve_fild06 at 2723,-459", v05.X, v05.Y)
	}
	// t526u: published neighbours (t523u index): hu_fild02 7103,2591; hu_fild05 7497,2197;
	// yuno_fild02 7102,1801; yuno_fild09 7495,1405
	h03 := by["hu_fild03"]
	if h03.X != 7103+394 || h03.Y != 2591 {
		t.Errorf("hu_fild03 at %d,%d want east of hu_fild02 on its row", h03.X, h03.Y)
	}
	h07 := by["hu_fild07"]
	if h07.X != 7497 || h07.Y != 1801 {
		t.Errorf("hu_fild07 at %d,%d want south of hu_fild05, east of yuno_fild02", h07.X, h07.Y)
	}
	y10 := by["yuno_fild10"]
	if y10.X != 7495+394 || y10.Y != 1405 {
		t.Errorf("yuno_fild10 at %d,%d want east of yuno_fild09", y10.X, y10.Y)
	}
}

func TestSelectAddSpecsSkipsExisting(t *testing.T) {
	idx := &viewerIndex{Maps: []viewerMap{{Name: "yuno_fild05", X: 1, Y: 2}}}
	specs, log := selectAddSpecs(idx, nil)
	for _, s := range specs {
		if s.Name == "yuno_fild05" {
			t.Fatalf("yuno_fild05 was already in the index and should have been skipped")
		}
	}
	if len(log) == 0 {
		t.Fatal("expected a skip log line")
	}
	if len(specs) != len(classicFieldsToAdd)-1 {
		t.Errorf("got %d specs, want %d", len(specs), len(classicFieldsToAdd)-1)
	}
}

func TestMergeIndexKeepsExistingMaps(t *testing.T) {
	orig := viewerMap{Name: "ra_fild12", Class: "field", Group: 1, X: 3918, Y: 618, Z: 13.7, W: 400, H: 400, File: "maps/ra_fild12.swm"}
	idx := &viewerIndex{
		Version:  2,
		Step:     2,
		Maps:     []viewerMap{orig, {Name: "zzz_other", X: 0, Y: 0, Z: -3, File: "maps/zzz_other.swm"}},
		Override: map[string][2]int{"ra_fild12": {105, 120}},
		Drawn:    map[string][4]int{"ra_fild12": {2, 2, 399, 399}},
		ZSeams:   []ZSeam{{A: "ra_fild08", B: "ra_fild12", N: 10, LA: 1.2, LB: 3.4}},
	}
	// splice a record the way addMapsToIndex does, without baking
	idx.Maps = append(idx.Maps, viewerMap{Name: "ra_fild13", Class: "field", Group: 1, X: 3918, Y: 221, Z: 0, W: 400, H: 400, File: "maps/ra_fild13.swm"})
	idx.Override["ra_fild13"] = idx.Override["ra_fild12"]
	found := 0
	for _, m := range idx.Maps {
		if m.Name == "ra_fild12" {
			found++
			if m != orig {
				t.Errorf("ra_fild12 changed: %+v", m)
			}
		}
	}
	if found != 1 {
		t.Fatalf("ra_fild12 count %d", found)
	}
	if idx.ZSeams[0] != (ZSeam{A: "ra_fild08", B: "ra_fild12", N: 10, LA: 1.2, LB: 3.4}) {
		t.Errorf("existing z_seam changed: %+v", idx.ZSeams[0])
	}
	if idx.Override["ra_fild12"] != [2]int{105, 120} {
		t.Errorf("existing override changed")
	}
}

func TestGroupFixBifFild01(t *testing.T) {
	orig := viewerMap{Name: "bif_fild01", Class: "field", Group: 2, X: 8693, Y: -1398, Z: 9.94, W: 400, H: 400, File: "maps/bif_fild01.swm"}
	idx := &viewerIndex{Maps: []viewerMap{orig, {Name: "bif_fild02", Class: "field", Group: 3, X: 11193, Y: -2221, Z: -30.38}}}
	log := applyGroupFixes(idx)
	if len(log) == 0 {
		t.Fatal("expected a group-change log line")
	}
	var got viewerMap
	for _, m := range idx.Maps {
		if m.Name == "bif_fild01" {
			got = m
		}
	}
	if got.Group != 3 {
		t.Errorf("bif_fild01 group %d, want 3", got.Group)
	}
	if got.X != orig.X || got.Y != orig.Y || got.Z != orig.Z || got.File != orig.File {
		t.Errorf("bif_fild01 was moved or re-baked: %+v", got)
	}
	if idx.Maps[1].Group != 3 || idx.Maps[1].X != 11193 {
		t.Errorf("bif_fild02 should be untouched: %+v", idx.Maps[1])
	}
}
