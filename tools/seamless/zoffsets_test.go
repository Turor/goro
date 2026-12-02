package main

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func zWorld() *World {
	a, b := box("a", 60, 60), box("b", 60, 60)
	for i := range a.Height {
		a.Height[i] = 10
		b.Height[i] = 14
	}
	w := gapWorld(a, b, 0, East)
	w.Drawn["a"] = DrawnBox{West: 0, South: 0, East: a.W - 1, North: a.H - 1}
	w.Drawn["b"] = DrawnBox{West: 0, South: 0, East: b.W - 1, North: b.H - 1}
	return w
}

// The export format parses back to the same offsets, zeros are dropped and
// the layout override's loader ignores the z block (and the other way round).
func TestZOffsetsYamlRoundTrip(t *testing.T) {
	in := map[string]float64{"moc_fild12": 1.25, "prt_fild10": -3, "gef_fild02": 0, "pay_fild03": 0.5}
	txt := formatZOffsets(in)
	if strings.Contains(txt, "gef_fild02") {
		t.Fatalf("a zero offset was written:\n%s", txt)
	}
	out, err := parseZOffsets([]byte(txt), "x.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 3 || out["moc_fild12"] != 1.25 || out["prt_fild10"] != -3 || out["pay_fild03"] != 0.5 {
		t.Fatalf("round trip: %v\n%s", out, txt)
	}
	// moves and offsets in one file: each loader reads its own block
	both := "version: 1\nmoves:\n  a: {x: 3, y: -4}\nz_offsets:\n  a: 2\n"
	d := t.TempDir()
	f := filepath.Join(d, "both.yaml")
	if err := os.WriteFile(f, []byte(both), 0o644); err != nil {
		t.Fatal(err)
	}
	mv, err := loadLayoutMoves(f)
	if err != nil || mv["a"] != (Pt{3, -4}) {
		t.Fatalf("moves %v %v", mv, err)
	}
	zo, err := loadZOffsetFile(f)
	if err != nil || zo["a"] != 2 {
		t.Fatalf("offsets %v %v", zo, err)
	}
	if _, err := parseZOffsets([]byte("z_offsets:\n  a: 1e9\n"), "bad.yaml"); err == nil {
		t.Fatal("out-of-range offset accepted")
	}
}

// The plan loads the offsets from the layout override and the z override
// (which wins per map), and applying them moves exactly the named maps once,
// including through the seam measure the editor reads.
func TestZOffsetsPipelineIngestion(t *testing.T) {
	d := t.TempDir()
	write := func(n, s string) { _ = os.WriteFile(filepath.Join(d, n), []byte(s), 0o644) }
	write("layout.yaml", "version: 1\nmoves:\n  a: {x: 1, y: 1}\nz_offsets:\n  a: 1\n  b: 2\n")
	write("z.yaml", formatZOffsets(map[string]float64{"b": 3, "ghost": 5, "gen": 1}))
	p := &PlanFile{LayoutOverride: "layout.yaml", ZOverride: "z.yaml"}
	off, err := loadZOffsets(p, filepath.Join(d, "plan.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if off["a"] != 1 || off["b"] != 3 || len(off) != 4 {
		t.Fatalf("merge: %v", off)
	}
	// the same file under both keys does not stack
	p.ZOverride = "layout.yaml"
	same, _ := loadZOffsets(p, filepath.Join(d, "plan.yaml"))
	if same["a"] != 1 || same["b"] != 2 {
		t.Fatalf("same file twice stacked: %v", same)
	}

	w := zWorld()
	gm := box("gen", 10, 10)
	w.Maps["gen"], w.Pos["gen"], w.Z["gen"] = gm, Pt{500, 0}, 0
	isNew := map[string]bool{"gen": true}
	z := w.Z
	before, _, n0, _ := seamFloors(w, z, "a", "b")
	_ = before
	rep := applyZOffsets(w, z, isNew, off)
	if z["a"] != 1 || z["b"] != 3 {
		t.Fatalf("z after: %v", z)
	}
	if rep.Ignored["ghost"] == "" || rep.Ignored["gen"] == "" || len(rep.Applied) != 2 {
		t.Fatalf("report %+v", rep)
	}
	if w.ZOverride["a"] != 1 || w.ZOverride["b"] != 3 {
		t.Fatalf("world override %v", w.ZOverride)
	}
	// a second pass is a no-op (nothing stacks)
	again := applyZOffsets(w, z, isNew, off)
	if z["a"] != 1 || z["b"] != 3 || len(again.Applied) != 0 {
		t.Fatalf("offsets stacked: %v %+v", z, again)
	}
	// the editor's seam record: local floors are unchanged by the offsets,
	// and la + z(a) vs lb + z(b) is the step the walker meets
	seams := zSeams(w, map[string]string{"gen": ""})
	if len(seams) != 1 || seams[0].N != n0 {
		t.Fatalf("seams %+v", seams)
	}
	s := seams[0]
	if s.LA != 10 || s.LB != 14 {
		t.Fatalf("local floors %+v", s)
	}
	if step := (s.LB + z["b"]) - (s.LA + z["a"]); math.Abs(step-6) > 1e-9 {
		t.Fatalf("seam step %v, want 14+3-(10+1) = 6", step)
	}
}

// A generated map between two real maps yields one seam record joining them.
func TestZSeamsThroughGeneratedMap(t *testing.T) {
	a, g, b := box("a", 40, 40), box("g", 20, 40), box("b", 40, 40)
	for _, c := range []struct {
		m *MapInfo
		h float32
	}{{a, 5}, {g, 8}, {b, 11}} {
		for i := range c.m.Height {
			c.m.Height[i] = c.h
		}
	}
	w := &World{
		Tiling:     "drawn_edge",
		Maps:       map[string]*MapInfo{"a": a, "g": g, "b": b},
		Pos:        map[string]Pt{"a": {0, 0}, "g": {40, 0}, "b": {60, 0}},
		Z:          map[string]float64{"a": 0, "g": 0, "b": 0},
		Component:  map[string]int{"a": 0, "g": 0, "b": 0},
		Components: [][]string{{"a", "g", "b"}},
		Drawn: map[string]DrawnBox{
			"a": {East: 39, North: 39}, "g": {East: 19, North: 39}, "b": {East: 39, North: 39},
		},
	}
	seams := zSeams(w, map[string]string{"g": ""})
	if len(seams) != 1 || seams[0].Via != "g" || seams[0].LA != 5 || seams[0].LB != 11 {
		t.Fatalf("via seam: %+v", seams)
	}
}

// An extension strip between a parent and a far map becomes one seam record
// joining them (the parent first).
func TestZSeamsThroughExtensionStrip(t *testing.T) {
	a, b := box("a", 60, 60), box("b", 60, 60)
	for i := range a.Height {
		a.Height[i] = 10
	}
	for i := range b.Height {
		b.Height[i] = 20
	}
	w := gapWorld(a, b, 40, East)
	w.Drawn["a"] = DrawnBox{West: 0, South: 0, East: a.W - 1, North: a.H - 1}
	w.Drawn["b"] = DrawnBox{West: 0, South: 0, East: b.W - 1, North: b.H - 1}
	z := map[string]float64{"a": 0, "b": 0}
	w.ForceExtend = map[[2]string]string{pairKey("a", "b"): "a"}
	w.OnlyGaps = map[[2]string]bool{pairKey("a", "b"): true}
	w.ProjectGaps = map[[2]string]bool{pairKey("a", "b"): true}
	gr := applyDrawnGaps(w, z, map[string]bool{})
	if gr.Extended != 1 {
		t.Fatalf("report %+v", gr)
	}
	strip := gr.Seams[0].Maps[0]
	seams := zSeams(w, map[string]string{strip: "a"})
	if len(seams) != 1 || seams[0].Via != strip || seams[0].A != "a" || seams[0].B != "b" || seams[0].LA != 10 || seams[0].LB != 20 {
		t.Fatalf("strip seams: %+v (strip %s)", seams, strip)
	}
}
