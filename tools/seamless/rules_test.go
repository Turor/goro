package main

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"
)

// two 60x60 maps side by side: a at (0,0), b at (60, dy)
func pairWorld(dy int, hb float32) *World {
	a, b := box("a", 60, 60), box("b", 60, 60)
	for i := range b.Height {
		b.Height[i] = hb
	}
	return &World{
		Maps: map[string]*MapInfo{"a": a, "b": b},
		Pos:  map[string]Pt{"a": {0, 0}, "b": {60, dy}},
		Z:    map[string]float64{"a": 0, "b": 0},
		Drawn: map[string]DrawnBox{"a": {West: 0, East: 59, South: 0, North: 59},
			"b": {West: 0, East: 59, South: 0, North: 59}},
		Component: map[string]int{"a": 0, "b": 0},
	}
}

func TestRulesFlushAlignOverlap(t *testing.T) {
	w := pairWorld(0, 0)
	f := &RuleFile{Rules: []Rule{
		{ID: "f", Kind: "flush", A: "a", B: "b", Side: "E"},
		{ID: "al", Kind: "align", A: "a", B: "b", Edge: "N"},
		{ID: "o", Kind: "no_overlap", Maps: []string{"a", "b"}},
		{ID: "s", Kind: "seam_walk", A: "a", B: "b"},
	}}
	rep := checkRules(f, w, nil, nil)
	if rep.Fail != 0 {
		t.Fatalf("aligned flush pair should pass: %+v", rep.Results)
	}
	w = pairWorld(5, 6) // b 5 north and 6 higher
	w.Pos["b"] = Pt{58, 5}
	rep = checkRules(f, w, nil, nil)
	for _, r := range rep.Results {
		if r.Pass {
			t.Fatalf("%s should fail: %s", r.ID, r.Value)
		}
	}
}

func TestRulesTiltMetric(t *testing.T) {
	m := box("m", 200, 200)
	for y := 0; y < 200; y++ {
		for x := 0; x < 200; x++ {
			h := 30 * float64(y) / 199
			if x >= 150 { // a terrace step is relief, not tilt
				h += 12
			}
			m.Height[y*200+x] = float32(h)
		}
	}
	w := &World{Maps: map[string]*MapInfo{"m": m}, Pos: map[string]Pt{"m": {}}, Z: map[string]float64{"m": 0}}
	dx, dy, ok := robustTilt(w, "m")
	if !ok || math.Abs(dy-30) > 2 || math.Abs(dx) > 2 {
		t.Fatalf("ramp of 30 north: got dx %.1f dy %.1f", dx, dy)
	}
	for i := range m.Height {
		if i%200 >= 100 {
			m.Height[i] = 12
		} else {
			m.Height[i] = 0
		}
	}
	if dx, dy, _ := robustTilt(w, "m"); math.Hypot(dx, dy) > 1 {
		t.Fatalf("two flat terraces measured as tilt %.1f %.1f", dx, dy)
	}
}

func TestBlendEntrancesAndRidge(t *testing.T) {
	w := pairWorld(0, 10)
	if c, n := blendEntrances(w, 8, 40); c == 0 || n != 1 {
		t.Fatalf("blend touched %d cells on %d seams", c, n)
	}
	steps := seamSteps(w, "a", "b", "E")
	if len(steps) == 0 || percentile(steps, 90) > 0.01 {
		t.Fatalf("seam not smooth after blend: %v", steps[:3])
	}
	// far from the seam both keep their floor
	if w.Maps["a"].Height[30*60+5] != 0 || w.Maps["b"].Height[30*60+50] != 10 {
		t.Fatal("blend reached past the fade")
	}

	// wet: both under water 6 back, a rim at the seam
	w = pairWorld(0, -5)
	lv := float64(-2)
	for _, n := range []string{"a", "b"} {
		m := w.Maps[n]
		m.WaterLevel = &lv
		for i := range m.Height {
			m.Height[i] = -5
		}
	}
	for y := 0; y < 60; y++ {
		w.Maps["a"].Height[y*60+59] = 3
		w.Maps["b"].Height[y*60] = 3
	}
	if c, _ := ridgeCols(w, "a", "b", 0.5); c == 0 {
		t.Fatal("ridge not detected")
	}
	if c, _ := fixWetRidges(w, nil); c == 0 {
		t.Fatal("ridge not fixed")
	}
	if c, _ := ridgeCols(w, "a", "b", 0.5); c != 0 {
		t.Fatalf("%d ridge cells left", c)
	}
}

func TestEntranceAlignMeetsAnchor(t *testing.T) {
	w := pairWorld(0, 0)
	w.Maps["a"].Class = "town"
	z := map[string]float64{"a": 0, "b": 9}
	ea := alignEntrances(w, z, map[string]bool{})
	if math.Abs(z["b"]) > 0.05 || ea.Moved != 1 {
		t.Fatalf("b should drop to the town's floor: z %.2f, %+v", z["b"], ea)
	}
}

func TestApplyOverrideMovesStrips(t *testing.T) {
	w := &World{Pos: map[string]Pt{"m": {0, 0}, "m_ext_w": {-10, 0}, "mx": {100, 0}}}
	w.applyOverride(map[string]Pt{"m": {5, -2}}, map[string]bool{"m_ext_w": true})
	if w.Pos["m"] != (Pt{5, -2}) || w.Pos["m_ext_w"] != (Pt{-5, -2}) || w.Pos["mx"] != (Pt{100, 0}) {
		t.Fatalf("override: %+v", w.Pos)
	}
}

func TestLoadRulesAndOverride(t *testing.T) {
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, "r.yaml"), []byte("rules:\n  - {id: A, kind: flush, a: x, b: y}\n  - {id: A, kind: tilt, a: x}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadRules(filepath.Join(d, "r.yaml")); err == nil {
		t.Fatal("duplicate rule id accepted")
	}
	if err := os.WriteFile(filepath.Join(d, "o.yaml"), []byte("version: 1\nmoves:\n  m: {x: 3, y: -4}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mv, err := loadLayoutOverride(&PlanFile{LayoutOverride: "o.yaml"}, filepath.Join(d, "plan.yaml"))
	if err != nil || mv["m"] != (Pt{3, -4}) {
		t.Fatalf("override %v %v", mv, err)
	}
	// the repo's checklist parses
	if f, err := LoadRules("rules-t493u.yaml"); err != nil || len(f.Rules) < 50 {
		t.Fatalf("rules-t493u.yaml: %v", err)
	}
}

// rules naming a portal-only or removed map are skipped, and region lists
// lose those maps (t501u)
func TestRulesDroppedMaps(t *testing.T) {
	w := pairWorld(0, 0)
	f := &RuleFile{Rules: []Rule{
		{ID: "gone", Kind: "flush", A: "a", B: "town", Side: "E"},
		{ID: "list", Kind: "no_overlap", Maps: []string{"a", "b", "town"}},
		{ID: "sq", Kind: "square", Maps: []string{"a", "b", "town", "x"}},
	}}
	path := filepath.Join(t.TempDir(), "r.yaml")
	raw, _ := yaml.Marshal(f)
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := checkRulesFile(path, w, nil, nil, nil, nil, map[string]bool{"town": true})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Skipped != 2 || rep.Pass != 1 || rep.Fail != 0 || rep.Results[0].Value == "" {
		t.Fatalf("want 2 skipped (pair rule, square) and 1 list rule passing: %+v", rep)
	}
}

func TestPlanYamlIslandsAndPortalOnly(t *testing.T) {
	raw, err := os.ReadFile("plan.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var p PlanFile
	if err := yaml.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	if len(p.Islands) != 1 || len(p.Islands[0]) != 2 || p.Islands[0][0] != "moc_fild19" || p.Islands[0][1] != "moc_ruins" {
		t.Fatalf("islands = %v", p.Islands)
	}
	for _, n := range p.PortalOnly {
		if n == "moc_ruins" || n == "moc_fild19" || n == "ve_fild06" || n == "ve_fild07" {
			t.Fatalf("%s must stay in the world", n)
		}
	}
}

func TestRulesAuthoredOverlapAllowed(t *testing.T) {
	w := pairWorld(0, 0)
	w.Pos["b"] = Pt{58, 0} // b overlaps a by 2 columns
	f := &RuleFile{Rules: []Rule{
		{ID: "f", Kind: "flush", A: "a", B: "b", Side: "E"},
		{ID: "o", Kind: "no_overlap", Maps: []string{"a", "b"}},
	}}
	real := map[string]bool{"a": true, "b": true}
	rep := checkRules(f, w, nil, real)
	if rep.Fail != 0 {
		t.Fatalf("authored overlap between real maps should pass: %+v", rep.Results)
	}
	// b is a generated strip: the overlap is not the designer's
	rep = checkRules(f, w, nil, map[string]bool{"a": true})
	if rep.Pass != 0 {
		t.Fatalf("an overlap with a generated map should fail: %+v", rep.Results)
	}
}

func TestHideAuthoredOverlapsOwnerIsInterior(t *testing.T) {
	w := pairWorld(0, 0)
	w.Tiling = "drawn_edge"
	w.Pos["b"] = Pt{50, 0} // 10 columns shared: x 50..59
	for _, n := range []string{"a", "b"} {
		m := w.Maps[n]
		m.Walk = make([]byte, m.W*m.H)
		m.Height = make([]float32, m.W*m.H)
	}
	out := hideAuthoredOverlaps(w, w.Z, nil)
	if len(out) != 1 || out[0].Cells != 10*60 {
		t.Fatalf("overlaps = %+v", out)
	}
	a, b := w.Maps["a"], w.Maps["b"]
	// a owns the west half of the overlap (x 50..54), b the east half
	if a.Hidden[30*a.W+52] || !b.Hidden[30*b.W+2] {
		t.Fatalf("x=52 should be a's (b hidden), a hidden %v b hidden %v", a.Hidden[30*a.W+52], b.Hidden[30*b.W+2])
	}
	if !a.Hidden[30*a.W+57] || b.Hidden[30*b.W+7] {
		t.Fatalf("x=57 should be b's (a hidden)")
	}
}
