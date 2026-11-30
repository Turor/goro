package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"math"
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
	for _, n := range []string{"prt_gld", "pay_gld", "alde_gld", "sch_gld", "aru_gld"} {
		if got := classify(n, false, ov); got != "field" {
			t.Fatalf("%s classified %q", n, got)
		}
	}
	if got := classify("te_prt_gld", false, ov); got != "variant" {
		t.Fatalf("te_prt_gld classified %q", got)
	}
	if got := classify("glast_01", false, ov); got != "field" {
		t.Fatalf("glast_01 classified %q", got)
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
	m.Flattened = map[int]float32{2*5 + 4: 7}
	f := filepath.Join(t.TempDir(), "m.swm")
	z := 1.5
	tr := &Terrain{Water: &z, Models: [][7]float32{{1, 2, 3, 4, 5, 6, 90}}}
	grid := image.NewNRGBA(image.Rect(0, 0, 5, 3))
	if err := writeSWM(f, m, 2, tr, grid); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(f)
	le := binary.LittleEndian
	if string(b[:4]) != "SWM2" || b[4] != 3 || b[6] != 2 || b[10] != 1 {
		t.Fatalf("header %v", b[:12])
	}
	n := 3 * 2
	// sample (2,1) -> cell (4,2): 2.5*4 = 10 flattened, 7*4 = 28 raw
	if v := int16(le.Uint16(b[12+2*5:])); v != 10 {
		t.Fatalf("height %d", v)
	}
	raw := 12 + 2*n + n
	if v := int16(le.Uint16(b[raw+2*5:])); v != 28 {
		t.Fatalf("raw height %d", v)
	}
	o := raw + 2*n
	if w := math.Float32frombits(le.Uint32(b[o:])); w != 1.5 || le.Uint32(b[o+4:]) != 1 {
		t.Fatalf("water %v models %d", w, le.Uint32(b[o+4:]))
	}
	o += 8 + 7*4
	if le.Uint32(b[o:]) != 0 { // no albedo
		t.Fatalf("jpg len %d", le.Uint32(b[o:]))
	}
	pl := int(le.Uint32(b[o+4:]))
	if _, err := png.Decode(bytes.NewReader(b[o+8 : o+8+pl])); err != nil || o+8+pl != len(b) {
		t.Fatalf("grid png: %v, end %d of %d", err, o+8+pl, len(b))
	}
}

func TestGridOverlay(t *testing.T) {
	maps := map[string]*MapInfo{"a": box("a", 100, 100), "b": box("b", 100, 100)}
	w := BuildWorld(maps, pairWarps("a", "b", 0), 10, "a")
	img, st := GridOverlay(w, nil, "a")
	if img.Bounds().Dx() != 100 || st.Seam == 0 || st.Double != 0 {
		t.Fatalf("grid %v stats %+v", img.Bounds(), st)
	}
	maps["a"].Flattened = map[int]float32{0: 9}
	if _, st := GridOverlay(w, nil, "a"); st.Edge != 1 {
		t.Fatalf("edge %+v", st)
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

func TestHeightMatchRaise(t *testing.T) {
	// t | a | b in a row; a and b are 10 below t; a must meet t, b ramps to a
	maps := map[string]*MapInfo{"t": box("t", 100, 100), "a": box("a", 100, 100), "b": box("b", 100, 100)}
	for _, n := range []string{"a", "b"} {
		for i := range maps[n].Height {
			maps[n].Height[i] = -10
		}
	}
	ws := append(pairWarps("t", "a", 0), pairWarps("a", "b", 2)...)
	w := BuildWorld(maps, ws, 10, "t")
	for n := range w.Z { // no runtime offsets: compare stored terrain
		w.Z[n] = 0
	}
	r := resolveHeightMatch(w, PlanEntry{ID: "M", Type: "height_offset", Maps: []string{"a", "b"}, Match: map[string]string{"a": "t"}})
	if r.Status != "ok" {
		t.Fatalf("%+v", r)
	}
	h := r.Height
	if d := h.WorldDrop["a"]; d > -9.9 || d < -10.1 {
		t.Fatalf("a raise %v", -d)
	}
	if d := h.WorldDrop["b"]; d > -9.9 || d < -10.1 {
		t.Fatalf("b raise %v", -d)
	}
	for _, c := range h.Contacts {
		if math.Abs(c.After) > 0.1 {
			t.Fatalf("contact %+v", c)
		}
	}
}

func TestBaselineNormalizes(t *testing.T) {
	maps := map[string]*MapInfo{"a": box("a", 100, 100), "b": box("b", 100, 100)}
	for i := range maps["b"].Height {
		maps["b"].Height[i] = 30
	}
	w := BuildWorld(maps, pairWarps("a", "b", 0), 10, "a")
	z := baselineZ(w, "mean", nil)
	if z["a"] != 0 || math.Abs(z["b"]+30) > 1e-6 {
		t.Fatalf("baseline %v", z)
	}
	if s := seamStats(w, "raw", map[string]float64{}); s.N != 1 || math.Abs(s.Median-30) > 0.1 {
		t.Fatalf("raw %+v", s)
	}
	if s := seamStats(w, "norm", z); s.Max > 0.1 {
		t.Fatalf("norm %+v", s)
	}
}

func TestFlattenEdges(t *testing.T) {
	m := &MapInfo{Name: "f", Class: "field", W: 30, H: 30, HasGAT: true}
	m.Walk = make([]byte, 900)
	m.Height = make([]float32, 900)
	for i := range m.Height {
		m.Walk[i] = 1
		m.Height[i] = 2
	}
	// a 20-high wall on the west border, 3 cells deep, plus a gentle
	// 1-cell bump on the east border that must stay
	for y := 0; y < 30; y++ {
		for x := 0; x < 3; x++ {
			m.Height[y*30+x] = 22
		}
		m.Height[y*30+29] = 3
	}
	r := flattenAll(map[string]*MapInfo{"f": m}, 8, 8)
	if r.Cells != 90 || r.Maps != 1 || r.Walk != 90 {
		t.Fatalf("flattened %+v, want 90 cells on 1 map", r)
	}
	if m.Height[5*30+1] != 2 || m.Height[5*30+29] != 3 || m.Flattened[5*30+1] != 22 {
		t.Fatalf("heights %v %v orig %v", m.Height[5*30+1], m.Height[5*30+29], m.Flattened[5*30+1])
	}
	if flattenAll(map[string]*MapInfo{"f": m}, 0, 8).Cells != 0 {
		t.Fatal("band 0 must be off")
	}
}

func northWarps(a, b string, id int) []Warp {
	// b north of a
	return []Warp{{ID: id, Src: a, X: 50, Y: 98, Dst: b, DX: 50, DY: 5}, {ID: id + 1, Src: b, X: 50, Y: 1, Dst: a, DX: 50, DY: 94}}
}

func TestNewMapsConnectors(t *testing.T) {
	maps := map[string]*MapInfo{"a": box("a", 100, 100), "b": box("b", 100, 100), "c": box("c", 100, 100), "d": box("d", 100, 100)}
	ws := append(append(append(northWarps("a", "b", 0), northWarps("c", "d", 2)...), pairWarps("a", "c", 4)...), pairWarps("b", "d", 6)...)
	before := BuildWorld(maps, ws, 10, "a")
	e := PlanEntry{ID: "C", Type: "new_maps", Maps: []string{"n1", "n2"}, Connectors: []Connector{{Name: "n1", Near: "a", Far: "b", Side: "N"}, {Name: "n2", Near: "c", Far: "d", Side: "N"}},
		Search: &OffsetSearch{DX: [2]int{0, 0}, DY: [2]int{0, 100}, Step: 10}, Align: &AlignSpec{A: "a", B: "b", Offset: Pt{0, 150}, Weight: 1}}
	p := PlanFile{Entries: []PlanEntry{e}}
	base := BuildWorldOpts(maps, ws, 10, "a", Options{Keep: p.keepPairs()})
	r, nms, links, sides := resolveNewMaps(before, base, e)
	if r.Status != "ok" || len(nms) != 2 || len(links) != 4 || len(sides) != 2 {
		t.Fatalf("%s: %s (%d maps)", r.Status, r.Detail, len(nms))
	}
	// gap of at least 20 cells opens; the align pulls b to 150 above a
	if r.Offset.Y < 20 || abs(r.NewMaps[0].Shift.Y-150) > 5 || nms[0].H != r.NewMaps[0].H {
		t.Fatalf("shift %v far %v", *r.Offset, r.NewMaps[0].Shift)
	}
	// extend: the strip folds into the far map, which grows south (its coordinates shift north)
	ex := e
	ex.Connectors = append([]Connector{}, e.Connectors...)
	ex.Connectors[0].Extend = "far"
	if r3, _, _, _ := resolveNewMaps(before, base, ex); r3.Status != "ok" || r3.NewMaps[0].Extension == nil {
		t.Fatalf("extend: %s %s", r3.Status, r3.Detail)
	} else if x := r3.NewMaps[0].Extension; x.Map != "b" || x.Side != "S" || x.Grow <= 0 || x.CoordShift.Y != x.Grow || x.NewH != 100+x.Grow || !x.MaxSize {
		t.Fatalf("extension %+v", *x)
	}
	// a connector pair still joined some other way is refused
	e2 := e
	e2.Connectors = e.Connectors[:1]
	p2 := PlanFile{Entries: []PlanEntry{e2}}
	base2 := BuildWorldOpts(maps, ws, 10, "a", Options{Keep: p2.keepPairs()})
	if r2, _, _, _ := resolveNewMaps(before, base2, e2); r2.Status == "ok" {
		t.Fatalf("one cut of a loop must not resolve: %s", r2.Detail)
	}
}
