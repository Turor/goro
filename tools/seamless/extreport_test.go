package main

import "testing"

// A strip between two maps whose border band is blocked: carve opens the
// entrance, banks wall the rest, and the measurement finds a walk across.
func TestExtensionEntranceCarveAndBanks(t *testing.T) {
	a := box("a", 60, 60)
	b := box("b", 60, 60)
	for y := 0; y < b.H; y++ {
		for x := 0; x < b.W; x++ {
			if x < 6 || y < 26 || y > 33 {
				b.Walk[y*b.W+x] = 0
			}
		}
	}
	w := gapWorld(a, b, 20, East)
	w.Drawn["b"] = DrawnBox{West: 0, South: 0, East: b.W - 1, North: b.H - 1}
	z := map[string]float64{"a": 0, "b": 0}
	isNew := map[string]bool{}
	w.ForceExtend = map[[2]string]string{pairKey("a", "b"): "a"}
	w.OnlyGaps = map[[2]string]bool{pairKey("a", "b"): true}
	gr := applyDrawnGaps(w, z, isNew)
	if gr.Extended != 1 || len(gr.Seams[0].Maps) != 1 {
		t.Fatalf("report %+v", gr)
	}
	strip := gr.Seams[0].Maps[0]
	if ok, _ := extPath(w, "a", strip, "b", 3); ok {
		t.Fatalf("walk should be blocked by b's border band before the carve")
	}
	cs := carveExtensionEntrances(w, z, &gr)
	if len(cs) != 1 || cs[0].Map != "b" || cs[0].Cells != 6*8 || cs[0].Depth != 6 {
		t.Fatalf("carve %+v", cs)
	}
	bk := shapeExtensionBanks(w, z, &gr)
	if len(bk) == 0 {
		t.Fatalf("no banks shaped")
	}
	if ok, n := extPath(w, "a", strip, "b", 3); !ok || n == 0 {
		t.Fatalf("no walk through the strip after the carve: %v %d", ok, n)
	}
	ex := measureExtensions(w, &gr, nil)
	if len(ex) != 1 || ex[0].Parent != "a" || ex[0].Far != "b" || !ex[0].PathStep3 || ex[0].FarSeam.BankMatch < 0.99 {
		t.Fatalf("measure %+v", ex)
	}
}
