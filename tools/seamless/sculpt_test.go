package main

import (
	"encoding/json"
	"math"
	"path/filepath"
	"testing"
)

func TestNPZRoundTrip(t *testing.T) {
	var z npzWriter
	f := []float32{1.5, float32(math.NaN()), -2}
	if err := z.add("f", []int{1, 3}, f); err != nil {
		t.Fatal(err)
	}
	if err := z.add("i", []int{2}, []int32{-7, 9}); err != nil {
		t.Fatal(err)
	}
	if err := z.add("s", []int{2}, []int16{-1, 300}); err != nil {
		t.Fatal(err)
	}
	if err := z.add("b", []int{3}, []uint8{1, 2, 255}); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "x.npz")
	if err := z.write(p); err != nil {
		t.Fatal(err)
	}
	got, err := readNPZ(p)
	if err != nil {
		t.Fatal(err)
	}
	if a := got["f"]; len(a.Shape) != 2 || a.Shape[1] != 3 || a.F32[0] != 1.5 || !math.IsNaN(float64(a.F32[1])) || a.F32[2] != -2 {
		t.Fatalf("f: %+v", a)
	}
	if a := got["i"]; a.I32[0] != -7 || a.I32[1] != 9 {
		t.Fatalf("i: %+v", a)
	}
	if a := got["s"]; a.I16[0] != -1 || a.I16[1] != 300 {
		t.Fatalf("s: %+v", a)
	}
	if a := got["b"]; a.U8[2] != 255 {
		t.Fatalf("b: %+v", a)
	}
}

// sculptWorld: two fields side by side overlapping 4 columns (world x
// 16..19, cut after x=17: a owns 16..17, b owns 18..19) and a town north of
// field a. Heights: fields 1, town 3; every map at z 0.
func sculptWorld() *World {
	mk := func(name, class string, w, h int, hv float32) *MapInfo {
		m := &MapInfo{Name: name, Class: class, W: w, H: h, Walk: make([]byte, w*h), Height: make([]float32, w*h), Hidden: map[int]bool{}}
		for i := range m.Height {
			m.Height[i], m.Walk[i] = hv, 1
		}
		return m
	}
	a := mk("a_fild01", "field", 20, 10, 1)
	b := mk("b_fild01", "field", 20, 10, 1)
	c := mk("c_town", "town", 20, 10, 3)
	for y := 0; y < 10; y++ {
		a.Hidden[y*20+18], a.Hidden[y*20+19] = true, true // world 18, 19: b owns
		b.Hidden[y*20+0], b.Hidden[y*20+1] = true, true   // world 16, 17: a owns
	}
	w := &World{Maps: map[string]*MapInfo{"a_fild01": a, "b_fild01": b, "c_town": c},
		Pos:       map[string]Pt{"a_fild01": {0, 0}, "b_fild01": {16, 0}, "c_town": {0, 10}},
		Z:         map[string]float64{"a_fild01": 0, "b_fild01": 0, "c_town": 0},
		Component: map[string]int{"a_fild01": 0, "b_fild01": 0, "c_town": 0}}
	w.Components = [][]string{{"a_fild01", "b_fild01", "c_town"}}
	return w
}

func TestSculptGridOwners(t *testing.T) {
	w := sculptWorld()
	g := buildSculptGrid(w, w.Z, 0, sculptIndex(w), nil)
	if g.w != 36 || g.h != 20 {
		t.Fatalf("grid %dx%d", g.w, g.h)
	}
	names := indexNames(sculptIndex(w))
	at := func(x, y int) (string, uint8, float32) {
		k, _ := g.at(x, y)
		if g.owner[k] < 0 {
			return "", g.flags[k], g.hgt[k]
		}
		return names[g.owner[k]], g.flags[k], g.hgt[k]
	}
	if n, _, _ := at(17, 5); n != "a_fild01" {
		t.Fatalf("(17,5) owner %q", n)
	}
	if n, _, _ := at(18, 5); n != "b_fild01" {
		t.Fatalf("(18,5) owner %q", n)
	}
	if n, f, h := at(5, 15); n != "c_town" || f&sfLocked == 0 || f&sfTown == 0 || h != 3 {
		t.Fatalf("(5,15) %q flags %b h %v", n, f, h)
	}
	if n, _, _ := at(30, 15); n != "" {
		t.Fatalf("(30,15) should be uncovered, got %q", n)
	}
	// rim: next to the uncovered corner and on the world edge
	if _, f, _ := at(0, 5); f&sfRim == 0 {
		t.Fatal("(0,5) not rim")
	}
	if _, f, _ := at(30, 8); f&sfRim == 0 {
		t.Fatal("(30,8) next to the void not rim")
	}
	if _, f, _ := at(5, 5); f&sfLocked != 0 {
		t.Fatalf("(5,5) locked %b", f)
	}
	// dump written and read back
	p := filepath.Join(t.TempDir(), "d.npz")
	meta, err := writeSculptDump(p, w, w.Z, filepath.Join(t.TempDir(), "plan.yaml"), nil)
	if err != nil {
		t.Fatal(err)
	}
	arr, err := readNPZ(p)
	if err != nil {
		t.Fatal(err)
	}
	var m sculptDumpMeta
	if err := json.Unmarshal(arr["meta"].U8, &m); err != nil {
		t.Fatal(err)
	}
	if m.Kind != "seamless-sculpt-dump" || len(m.Comps) != 1 || m.Comps[0].Anchor != "a_fild01" || len(m.Maps) != 3 || meta.Build == "" {
		t.Fatalf("meta %+v", m)
	}
	if h := arr["c0_h"]; len(h.Shape) != 2 || h.Shape[0] != 20 || h.Shape[1] != 36 {
		t.Fatalf("c0_h shape %v", h.Shape)
	}
}

func sculptOv(idx []int32, delta, orig []float32, fill []uint8) *sculptOverride {
	cm := sculptCompMeta{Index: 0, Anchor: "a_fild01", X0: 0, Y0: 0, W: 36, H: 20}
	return &sculptOverride{Meta: sculptOverrideMeta{Version: 1, Kind: "seamless-sculpt-override", Comps: []sculptCompMeta{cm}},
		Comps: []sculptOvComp{{meta: cm, idx: idx, delta: delta, orig: orig, fill: fill}}}
}

func runSculpt(t *testing.T, w *World, ov *sculptOverride) *sculptRun {
	t.Helper()
	sr := &sculptRun{grids: map[int]*sculptGrid{}, touched: map[int][]int{}, ovs: []*sculptOverride{ov}}
	sr.rep.PerMap = map[string]int{}
	sr.before = sculptMeasure(w, w.Z, nil)
	sr.grids[0] = buildSculptGrid(w, w.Z, 0, sculptIndex(w), nil)
	sr.apply(w, w.Z, false)
	sr.check(w, w.Z)
	return sr
}

func heights(w *World) map[string][]float32 {
	out := map[string][]float32{}
	for n, m := range w.Maps {
		out[n] = append([]float32(nil), m.Height...)
	}
	return out
}

func TestSculptApplyNoEdit(t *testing.T) {
	w := sculptWorld()
	before := heights(w)
	sr := runSculpt(t, w, sculptOv(nil, nil, nil, nil))
	for n, hs := range heights(w) {
		for i := range hs {
			if hs[i] != before[n][i] {
				t.Fatalf("%s[%d] changed %v -> %v", n, i, before[n][i], hs[i])
			}
		}
	}
	if sr.rep.Samples != 0 || sr.rep.MapCells != 0 || len(sr.rep.Failures) != 0 {
		t.Fatalf("report %+v", sr.rep)
	}
}

func TestSculptApplySmoothEdit(t *testing.T) {
	w := sculptWorld()
	// a smoothing bump: (5,5) +0.5, its 4 neighbours +0.25; and the seam
	// sample (17,5) -0.3, owned by a with b's hidden cell under it
	idx := []int32{5*36 + 5, 5*36 + 4, 5*36 + 6, 4*36 + 5, 6*36 + 5, 5*36 + 17}
	delta := []float32{0.5, 0.25, 0.25, 0.25, 0.25, -0.3}
	orig := []float32{1, 1, 1, 1, 1, 1}
	sr := runSculpt(t, w, sculptOv(idx, delta, orig, make([]uint8, len(idx))))
	a, b := w.Maps["a_fild01"], w.Maps["b_fild01"]
	if got := a.Height[5*20+5]; math.Abs(float64(got-1.5)) > 1e-6 {
		t.Fatalf("a(5,5) = %v, want 1.5", got)
	}
	if got := a.Height[5*20+4]; math.Abs(float64(got-1.25)) > 1e-6 {
		t.Fatalf("a(4,5) = %v, want 1.25", got)
	}
	if got := a.Height[5*20+17]; math.Abs(float64(got-0.7)) > 1e-6 {
		t.Fatalf("a(17,5) = %v, want 0.7", got)
	}
	if got := b.Height[5*20+1]; math.Abs(float64(got-0.7)) > 1e-6 {
		t.Fatalf("hidden b(1,5) under the seam sample = %v, want 0.7 (one surface)", got)
	}
	if got := b.Height[5*20+2]; got != 1 {
		t.Fatalf("b(2,5) moved: %v", got)
	}
	r := sr.rep
	if r.Samples != 6 || r.MapCells != 7 || r.Stale != 0 || r.LockedSkipped != 0 || math.Abs(r.MaxDelta-0.5) > 1e-9 || r.Raised != 5 || r.Lowered != 1 {
		t.Fatalf("report %+v", r)
	}
	if len(r.Failures) != 0 {
		t.Fatalf("failures %v", r.Failures)
	}
}

func TestSculptApplyLockedAndStale(t *testing.T) {
	w := sculptWorld()
	// (5,15) is the town: skipped; (0,5) is the rim: skipped; (8,8) has a
	// stale export height: applied but counted
	idx := []int32{15*36 + 5, 5*36 + 0, 8*36 + 8}
	delta := []float32{4, 1, 0.5}
	orig := []float32{3, 1, 2}
	sr := runSculpt(t, w, sculptOv(idx, delta, orig, make([]uint8, 3)))
	if got := w.Maps["c_town"].Height[5*20+5]; got != 3 {
		t.Fatalf("town moved to %v", got)
	}
	if got := w.Maps["a_fild01"].Height[5*20+0]; got != 1 {
		t.Fatalf("rim moved to %v", got)
	}
	if got := w.Maps["a_fild01"].Height[8*20+8]; math.Abs(float64(got-1.5)) > 1e-6 {
		t.Fatalf("(8,8) = %v", got)
	}
	if sr.rep.LockedSkipped != 2 || sr.rep.Stale != 1 || sr.rep.Samples != 1 {
		t.Fatalf("report %+v", sr.rep)
	}
}

func TestSculptSteepFails(t *testing.T) {
	w := sculptWorld()
	// a 5-cell spike on walkable ground is steeper than the walk limit
	sr := runSculpt(t, w, sculptOv([]int32{5*36 + 9}, []float32{5}, []float32{1}, []uint8{0}))
	if sr.rep.SteepAfter == 0 || len(sr.rep.Failures) == 0 {
		t.Fatalf("spike not flagged: %+v", sr.rep)
	}
}

// The override numpy writes (import_blend.py, np.savez_compressed) loads.
func TestSculptOverrideFromPython(t *testing.T) {
	o, err := loadSculptOverride(filepath.Join("testdata", "sculpt-override-py.npz"))
	if err != nil {
		t.Fatal(err)
	}
	w := sculptWorld()
	sr := &sculptRun{grids: map[int]*sculptGrid{0: buildSculptGrid(w, w.Z, 0, sculptIndex(w), nil)}, touched: map[int][]int{}, ovs: []*sculptOverride{o}}
	sr.rep.PerMap = map[string]int{}
	sr.apply(w, w.Z, false)
	if got := w.Maps["a_fild01"].Height[5*20+5]; math.Abs(float64(got-1.5)) > 1e-6 {
		t.Fatalf("a(5,5) = %v after the python override", got)
	}
	if sr.rep.Samples != 1 || sr.rep.LockedSkipped != 1 {
		t.Fatalf("report %+v", sr.rep)
	}
}

// Two overrides on the same seam sample: the second was exported after the
// first, so it is not stale and still moves both maps of the one surface.
func TestSculptChainedOverrides(t *testing.T) {
	w := sculptWorld()
	k := int32(5*36 + 17)
	o1 := sculptOv([]int32{k}, []float32{0.5}, []float32{1}, []uint8{0})
	o2 := sculptOv([]int32{k}, []float32{0.25}, []float32{1.5}, []uint8{0})
	sr := &sculptRun{grids: map[int]*sculptGrid{0: buildSculptGrid(w, w.Z, 0, sculptIndex(w), nil)}, touched: map[int][]int{}, ovs: []*sculptOverride{o1, o2}}
	sr.rep.PerMap = map[string]int{}
	sr.before = sculptMeasure(w, w.Z, nil)
	sr.apply(w, w.Z, false)
	sr.check(w, w.Z)
	if a, b := w.Maps["a_fild01"].Height[5*20+17], w.Maps["b_fild01"].Height[5*20+1]; math.Abs(float64(a-1.75)) > 1e-6 || math.Abs(float64(b-1.75)) > 1e-6 {
		t.Fatalf("seam sample a %v b %v, want 1.75 both", a, b)
	}
	if sr.rep.Stale != 0 || sr.rep.Samples != 2 {
		t.Fatalf("report %+v", sr.rep)
	}
}

// A sample a void fill patch owned is set to its sculpted height after the
// fill, whatever the fill interpolated.
func TestSculptFillPass(t *testing.T) {
	w := sculptWorld()
	f := &MapInfo{Name: "fill_0_0", Class: "fill", W: 16, H: 10, Walk: make([]byte, 160), Height: make([]float32, 160), Hidden: map[int]bool{}}
	for i := range f.Height {
		f.Height[i], f.Walk[i] = 2, 1
	}
	w.Maps[f.Name], w.Pos[f.Name], w.Z[f.Name], w.Component[f.Name] = f, Pt{20, 10}, 0, 0
	w.Components[0] = append(w.Components[0], f.Name)
	k := int32(15*36 + 28) // world (28, 15): local (8, 5) of the patch
	o := sculptOv([]int32{k}, []float32{-1}, []float32{2.5}, []uint8{1})
	sr := &sculptRun{grids: map[int]*sculptGrid{}, touched: map[int][]int{}, ovs: []*sculptOverride{o}}
	sr.rep.PerMap = map[string]int{}
	sr.apply(w, w.Z, false)
	if f.Height[5*16+8] != 2 || sr.rep.Samples != 0 {
		t.Fatalf("map pass touched the fill sample: %v %+v", f.Height[5*16+8], sr.rep)
	}
	sr.apply(w, w.Z, true)
	if got := f.Height[5*16+8]; math.Abs(float64(got-1.5)) > 1e-6 || sr.rep.FillCells != 1 {
		t.Fatalf("fill sample %v (want 1.5 = export 2.5 - 1), report %+v", got, sr.rep)
	}
}
