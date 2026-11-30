package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultClassesMorocc(t *testing.T) {
	ov, err := loadOverrides("")
	if err != nil {
		t.Fatal(err)
	}
	if got := classify("morocc", false, ov); got != "town" {
		t.Fatalf("morocc classified %q", got)
	}
	if got := classify("moc_fild22b", false, ov); got != "variant" {
		t.Fatalf("moc_fild22b classified %q", got)
	}
	f := filepath.Join(t.TempDir(), "c.txt")
	os.WriteFile(f, []byte("morocc other # file wins\n"), 0o644)
	ov, _ = loadOverrides(f)
	if ov["morocc"] != "other" {
		t.Fatalf("override file did not win: %q", ov["morocc"])
	}
}

func TestShippedPlanParses(t *testing.T) {
	p, err := LoadPlan("plan.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Entries) < 20 || len(p.Focus) == 0 {
		t.Fatalf("entries=%d focus=%d", len(p.Entries), len(p.Focus))
	}
	k := p.keepPairs()
	if k[pairKey("mjolnir_04", "mjolnir_03")] == "" {
		t.Fatalf("mjolnir_03/04 not kept: %v", k)
	}
	for _, e := range p.Entries {
		if e.ID == "P04" && (e.Offset == nil || e.Offset.X != 296 || e.Offset.Y != 365) {
			t.Fatalf("P04 offset %+v", e.Offset)
		}
	}
}

func lineWorld() (map[string]*MapInfo, []Warp) {
	// a - b - c in a row (E/W); d is alone.
	maps := map[string]*MapInfo{"a": box("a", 100, 100), "b": box("b", 100, 100), "c": box("c", 100, 100), "d": box("d", 100, 100)}
	ws := []Warp{
		{Src: "a", X: 98, Y: 50, Dst: "b", DX: 5, DY: 50}, {Src: "b", X: 1, Y: 50, Dst: "a", DX: 94, DY: 50},
		{Src: "b", X: 98, Y: 50, Dst: "c", DX: 5, DY: 50}, {Src: "c", X: 1, Y: 50, Dst: "b", DX: 94, DY: 50},
	}
	for i := range ws {
		ws[i].ID = i
	}
	return maps, ws
}

func TestKeepAndLinks(t *testing.T) {
	maps, ws := lineWorld()
	w := BuildWorldOpts(maps, ws, 10, "a", Options{Keep: map[[2]string]string{pairKey("b", "c"): "kept"}})
	if _, ok := w.Pos["c"]; ok {
		t.Fatalf("c placed although its only pair is kept")
	}
	if len(w.Keep) != 2 {
		t.Fatalf("keep=%d", len(w.Keep))
	}
	w = BuildWorldOpts(maps, ws, 10, "a", Options{Links: []Link{{ID: "L1", A: "d", B: "a", Offset: Pt{0, -100}}}})
	if p := w.Pos["d"]; p != (Pt{0, 100}) {
		t.Fatalf("d at %v, want 0,100 (a is 100 south of d)", p)
	}
	off, path, ok := w.graphPath("c", "d", [2]string{})
	if !ok || len(path) != 4 || dist(off, w.Pos["d"].Sub(w.Pos["c"])) > 0.5 {
		t.Fatalf("path %v off %v ok %v", path, off, ok)
	}
}

func TestResolveLinkGapAndAbut(t *testing.T) {
	maps, ws := lineWorld()
	// carve a's east half and c's west half unwalkable: a walkable box 0..49
	for y := 0; y < 100; y++ {
		for x := 50; x < 100; x++ {
			maps["a"].Walk[y*100+x] = 0
		}
	}
	maps["a"].BBox = Rect{0, 0, 49, 99}
	w := BuildWorld(maps, ws, 10, "a")
	r := resolveLink(w, PlanEntry{ID: "X", Type: "extend_path", Maps: []string{"a", "c"}}, 6, 120)
	if r.Status != "ok" {
		t.Fatalf("%+v", r)
	}
	// c starts 194 cells east of a (two 97-cell steps); a's walkway ends at 49
	if r.Gap < 143 || r.Gap > 146 || r.EstCells < 143*6 {
		t.Fatalf("gap %v est %d anchors %v", r.Gap, r.EstCells, r.Anchors)
	}
	off, err := abutOffset(maps["a"], maps["d"], Placement{Side: "N", Overlap: 0})
	if err != nil || off.Y != 100 || off.X != -25 {
		t.Fatalf("abut %v %v", off, err)
	}
}

func TestCandidatesNearIsRelativeToWalkBox(t *testing.T) {
	m := box("m", 100, 100)
	for i := 0; i < 100*50; i++ { // bottom half unwalkable
		m.Walk[i] = 0
	}
	m.BBox = Rect{0, 50, 99, 99}
	if c := candidates(m, Interior, "bottom", 0, 1); len(c) == 0 || c[0].Y < 50 {
		t.Fatalf("bottom of the walkable box not found")
	}
}

func TestSWMRoundTrip(t *testing.T) {
	m := box("m", 5, 3)
	m.Height[2*5+4] = 2.5
	m.Walk[0] = 0
	f := filepath.Join(t.TempDir(), "m.swm")
	if err := writeSWM(f, m, 2); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(f)
	if string(b[:4]) != "SWM1" || b[4] != 3 || b[6] != 2 || len(b) != 10+3*2*3 {
		t.Fatalf("header %v len %d", b[:10], len(b))
	}
	// sample (2,1) -> cell (4,2): 2.5*4 = 10
	if v := int16(uint16(b[10+2*5]) | uint16(b[11+2*5])<<8); v != 10 {
		t.Fatalf("height %d", v)
	}
}

func pairWarps(a, b string, id int) []Warp {
	// a | b side by side, a to the west
	return []Warp{{ID: id, Src: a, X: 98, Y: 50, Dst: b, DX: 5, DY: 50}, {ID: id + 1, Src: b, X: 1, Y: 50, Dst: a, DX: 94, DY: 50}}
}

func TestHeightOffset(t *testing.T) {
	maps := map[string]*MapInfo{"a": box("a", 100, 100), "b": box("b", 100, 100), "c": box("c", 100, 100)}
	for i := range maps["b"].Height {
		maps["b"].Height[i] = 10
	}
	ws := append(pairWarps("a", "b", 0), pairWarps("b", "c", 2)...)
	w := BuildWorld(maps, ws, 10, "a")
	r := resolveHeight(w, PlanEntry{ID: "H", Type: "height_offset", Maps: []string{"b*"}})
	if r.Status != "ok" || r.Height == nil {
		t.Fatalf("%+v", r)
	}
	h := r.Height
	if h.Uniform < 9.9 || h.Uniform > 10.1 || h.PerMap["b"] < 9.9 || h.PerMap["b"] > 10.1 {
		t.Fatalf("uniform %v per map %v", h.Uniform, h.PerMap)
	}
	for _, s := range h.Seams {
		if !s.Boundary || s.RawStep < 9.9 || s.UniformStep > 0.1 || s.PerMapStep > 0.1 {
			t.Fatalf("seam %+v", s)
		}
	}
}

func TestNewMapSpacing(t *testing.T) {
	maps := map[string]*MapInfo{"s": box("s", 100, 100), "x": box("x", 100, 100), "f": box("f", 100, 100), "y": box("y", 100, 100)}
	ws := append(pairWarps("s", "x", 0), pairWarps("f", "y", 2)...)
	w := BuildWorld(maps, ws, 10, "s")
	if w.Component["s"] == w.Component["f"] {
		t.Fatal("s and f should start in different groups")
	}
	e := PlanEntry{ID: "N", Type: "new_map", Maps: []string{"n", "s", "f"}, Side: "N", Offset: &Pt{0, 80},
		Search: &OffsetSearch{DX: [2]int{0, 0}, DY: [2]int{0, 200}, Step: 10}}
	r, nm, links := resolveNewMap(w, e)
	if r.Status != "ok" || nm == nil || len(links) != 2 {
		t.Fatalf("%+v", r)
	}
	if r.NewMap.Spacing != 50 || nm.W != 100 || nm.H != 50 || r.NewMap.Overlap != 0 {
		t.Fatalf("%+v", r.NewMap)
	}
	all := map[string]*MapInfo{"n": nm}
	for k, v := range maps {
		all[k] = v
	}
	w2 := BuildWorldOpts(all, ws, 10, "s", Options{Links: links})
	if len(w2.Components) != 1 {
		t.Fatalf("groups %d", len(w2.Components))
	}
	if d := w2.Pos["f"].Sub(w2.Pos["s"]); d != (Pt{0, 130}) {
		t.Fatalf("f at %v from s", d)
	}
}
