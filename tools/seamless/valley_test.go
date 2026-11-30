package main

import (
	"encoding/json"
	"math"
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
func TestSmoothSeamStep(t *testing.T) {
	a, b := box("a", 100, 100), box("b", 100, 100)
	for i := range b.Height {
		b.Height[i] = 12 // a 12-cell cliff where the two maps meet
		a.Height[i] = float32(i%100) * 0.02
	}
	w := BuildWorld(map[string]*MapInfo{"a": a, "b": b}, pairWarps("a", "b", 0), 10, "a")
	fa, fb, ok := crossingEnds(w, "a", "b")
	if !ok {
		t.Fatal("no crossing")
	}
	if _, ok := pairSeam(w, "a", "b"); !ok {
		t.Fatalf("no overlap between a %v and b %v", w.Pos["a"], w.Pos["b"])
	}
	z := map[string]float64{"a": 0, "b": 0}
	zb := baselineZ(w, "mean", nil)
	j := valleyJoin{entry: "T", kind: "seam", maps: []string{"a", "b"}, from: fa, to: fb}
	sm := smoothJoins(w, z, []valleyJoin{j}, 16, 32)
	if len(sm) != 1 {
		t.Fatalf("seams %d", len(sm))
	}
	r := sm[0]
	if r.Before.MaxStep < 9 {
		t.Fatalf("before step %.2f", r.Before.MaxStep)
	}
	if r.After.MaxStep > 0.5 || r.After.MaxSlope > 1 || r.After.MaxKink > 0.5 {
		t.Fatalf("seam not blended: %+v", r.After)
	}
	if r.Grade > 0.31 || r.Feather < 16 {
		t.Fatalf("feather %d grade %.2f", r.Feather, r.Grade)
	}
	if len(a.Hidden)+len(b.Hidden) == 0 {
		t.Fatal("no cells handed to the owner")
	}
	if pc := checkJoin(w, z, j); !pc.Found || pc.MaxStep > 1 {
		t.Fatalf("blended seam path: %+v", pc)
	}
	if z2 := baselineZ(w, "mean", nil); math.Abs(z2["a"]-zb["a"]) > 1e-6 || math.Abs(z2["b"]-zb["b"]) > 1e-6 {
		t.Fatalf("blend moved the baseline: %v -> %v", zb, z2)
	}
}

// Limits for the Payon region seams after the terrain blend (t408u).
const (
	smoothMaxStep     = 2.0 // height jump across the seam line, any cell
	smoothMaxWalkStep = 1.0 // same where both sides are walkable
	smoothMaxSlope    = 2.0 // steepest cell-to-cell rise within 3 cells of the line
	smoothMaxKink     = 1.2 // slope difference across the line
	pathMaxStep       = 3.0 // steepest step on any A* join path
)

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
			if p.MaxStep > pathMaxStep {
				t.Errorf("%s: %s steepest path step %.2f > %.1f at %v", e.ID, p.Join, p.MaxStep, pathMaxStep, p.MaxAt)
			}
		}
		if len(e.Region.Smooth) == 0 {
			t.Errorf("%s: no seams blended", e.ID)
		}
		for _, sm := range e.Region.Smooth {
			a := sm.After
			t.Logf("%s seam %s/%s: step %.2f -> %.2f, slope %.2f -> %.2f, kink %.2f -> %.2f", e.ID, sm.A, sm.B, sm.Before.MaxStep, a.MaxStep, sm.Before.MaxSlope, a.MaxSlope, sm.Before.MaxKink, a.MaxKink)
			if a.MaxStep > smoothMaxStep || a.WalkStep > smoothMaxWalkStep || a.MaxSlope > smoothMaxSlope || a.MaxKink > smoothMaxKink {
				t.Errorf("%s: seam %s/%s not smooth: %+v", e.ID, sm.A, sm.B, a)
			}
		}
	}
	if n == 0 {
		t.Fatal("no carve_region joins checked")
	}
}
