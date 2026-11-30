package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// hill blocks columns x0..x1 of m and raises them by 10.
func hill(m *MapInfo, x0, x1 int) {
	for y := 0; y < m.H; y++ {
		for x := x0; x <= x1; x++ {
			m.Walk[y*m.W+x] = 0
			m.Height[y*m.W+x] = 10
		}
	}
}

func TestCarveSeamThroughHills(t *testing.T) {
	a, b := box("a", 100, 100), box("b", 100, 100)
	hill(a, 85, 99)
	hill(b, 0, 14)
	for i := range b.Height {
		if b.Walk[i] != 0 {
			b.Height[i] = 3
		}
	}
	w := BuildWorld(map[string]*MapInfo{"a": a, "b": b}, pairWarps("a", "b", 0), 10, "a")
	fa, fb, ok := crossingEnds(w, "a", "b")
	if !ok {
		t.Fatal("no crossing")
	}
	z := map[string]float64{"a": 0, "b": 0}
	j := valleyJoin{entry: "T", kind: "seam", maps: []string{"a", "b"}, from: fa, to: fb, width: 6}
	if pc := checkJoin(w, z, j); pc.Found {
		t.Fatalf("hills must block the seam before carving: %+v", pc)
	}
	cr := carveJoin(w, z, j)
	if cr.Cells["a"] == 0 || cr.Cells["b"] == 0 || cr.CarvedRun == 0 {
		t.Fatalf("nothing carved: %+v", cr)
	}
	pc := checkJoin(w, z, j)
	if !pc.Found || pc.Carved == 0 {
		t.Fatalf("carved seam not walkable: %+v", pc)
	}
	// the channel ramps from a's ground (0) to b's (3): no cliff on the way
	if pc.MaxStep > 1 {
		t.Fatalf("steepest step %.2f", pc.MaxStep)
	}
	// carving only opens blocked cells, and the baseline ignores them
	if len(a.Carved) != cr.Cells["a"] {
		t.Fatalf("carved %d, recorded %d", cr.Cells["a"], len(a.Carved))
	}
	if zb := baselineZ(w, "mean", nil); zb["a"] != 0 {
		t.Fatalf("carved cells moved the baseline: %v", zb["a"])
	}
}

func TestValleyConnectorAndClear(t *testing.T) {
	maps := map[string]*MapInfo{"a": box("a", 100, 100), "b": box("b", 100, 100), "c": box("c", 100, 100), "d": box("d", 100, 100)}
	ws := append(append(append(northWarps("a", "b", 0), northWarps("c", "d", 2)...), pairWarps("a", "c", 4)...), pairWarps("b", "d", 6)...)
	before := BuildWorld(maps, ws, 10, "a")
	e := PlanEntry{ID: "V", Type: "new_maps", Maps: []string{"n1", "n2"},
		Connectors: []Connector{{Name: "n1", Near: "a", Far: "b", Side: "N", Valley: true, Width: 8}, {Name: "n2", Near: "c", Far: "d", Side: "N", Valley: true}},
		Search:     &OffsetSearch{DX: [2]int{-20, 20}, DY: [2]int{0, 100}, Step: 10}, Clear: &ClearSpec{A: "b", B: "a", Axis: "y", Margin: 60}}
	p := PlanFile{Entries: []PlanEntry{e}}
	keep := p.keepPairs()
	base := BuildWorldOpts(maps, ws, 10, "a", Options{Keep: keep})
	r, nms, links, sides := resolveNewMaps(before, base, e)
	if r.Status != "ok" || len(nms) != 2 {
		t.Fatalf("%s: %s", r.Status, r.Detail)
	}
	// clear: the y shift is exactly the a/b rectangle overlap plus the margin
	ov := before.Pos["a"].Y + 100 - before.Pos["b"].Y
	if r.Offset.Y != ov+60 || !strings.Contains(r.Detail, "overlap of b with a") {
		t.Fatalf("clear shift %v (overlap %d): %s", *r.Offset, ov, r.Detail)
	}
	all := map[string]*MapInfo{}
	for k, v := range maps {
		all[k] = v
	}
	for _, nm := range nms {
		all[nm.Name] = nm
	}
	w := BuildWorldOpts(all, ws, 10, "a", Options{Keep: keep, Links: links})
	z := baselineZ(w, "mean", map[string]bool{"n1": true, "n2": true})
	res := []PlanResult{r}
	if !carveValleys(&PlanFile{Entries: []PlanEntry{e}}, res, before, w, z, nms, sides) {
		t.Fatal("no valley carved")
	}
	n1 := nms[0]
	if n1.Walkable == 0 || n1.Walkable > n1.W*n1.H/2 {
		t.Fatalf("valley field must be hills around one channel: %d of %d walkable", n1.Walkable, n1.W*n1.H)
	}
	if len(res[0].Carves) != 2 {
		t.Fatalf("carves %d", len(res[0].Carves))
	}
	for _, cs := range []string{"n1", "n2"} {
		s := sides[cs]
		fa, fb, _ := crossingEnds(before, s.Near, s.Far)
		pc := checkJoin(w, z, valleyJoin{maps: []string{s.Near, cs, s.Far}, from: fa, to: fb, conn: cs})
		if !pc.Found || pc.Steps < r.Offset.Y/2 {
			t.Fatalf("%s not walkable: %+v", cs, pc)
		}
	}
	// banks climb away from the floor
	var floor, bank float32
	for i := range n1.Walk {
		if n1.Walk[i] != 0 {
			floor = max(floor, n1.Height[i])
		} else {
			bank = max(bank, n1.Height[i])
		}
	}
	if bank <= floor {
		t.Fatalf("banks %.1f not above the floor %.1f", bank, floor)
	}
}

// TestPlanRegionPaths runs the shipped plan on real data when
// SEAMLESS_HERC and SEAMLESS_DATA (and optionally SEAMLESS_LOOSE) are set
// and fails when a carve_region join cannot be walked.
func TestPlanRegionPaths(t *testing.T) {
	herc, data := os.Getenv("SEAMLESS_HERC"), os.Getenv("SEAMLESS_DATA")
	if herc == "" || data == "" {
		t.Skip("SEAMLESS_HERC / SEAMLESS_DATA not set")
	}
	out := t.TempDir()
	args := []string{"-herc", herc, "-data", data, "-plan", "plan.yaml", "-out", out, "-check-paths"}
	if l := os.Getenv("SEAMLESS_LOOSE"); l != "" {
		args = append(args, "-loose", l)
	}
	if err := runPlan(args); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(out, "plan-report.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rep struct {
		Entries []PlanResult `json:"entries"`
	}
	if err := json.Unmarshal(raw, &rep); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range rep.Entries {
		if e.Region == nil {
			continue
		}
		for _, p := range e.Region.Paths {
			n++
			t.Logf("%s %s: walkable=%v path=%d steepest=%.2f", e.ID, p.Join, p.Found, p.Steps, p.MaxStep)
			if !p.Found {
				t.Errorf("%s: %s cannot be walked", e.ID, p.Join)
			}
		}
	}
	if n == 0 {
		t.Fatal("no carve_region joins checked")
	}
}
