package main

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func wetMap(name string, lvl float64, wet, dryH float32) *MapInfo {
	const W, H = 20, 20
	m := &MapInfo{Name: name, Class: "field", W: W, H: H, WaterLevel: &lvl, Height: make([]float32, W*H), Water: make([]byte, W*H), Walk: make([]byte, W*H)}
	for i := range m.Height {
		x := i % W
		m.Walk[i] = 1
		if x >= 12 {
			m.Water[i] = 1
			m.Height[i] = wet
		} else {
			m.Height[i] = dryH
		}
	}
	m.Walkable = W * H
	m.HadWater = hasSourceWater(m)
	return m
}

func TestMapWaterPlaneMatchesSourcePresence(t *testing.T) {
	// a field with a shore keeps its plane
	hugel := wetMap("hugel", -1.4, -3, 4)
	if !hugel.HadWater {
		t.Fatal("source hugel should have visible water")
	}
	if lv := mapWaterPlane(hugel, nil); lv == nil || *lv != -1.4 {
		t.Fatalf("hugel plane = %v, want -1.4", lv)
	}
	// raising every cell above the plane (untilt / blend / entrance
	// offsets change heights or z; the local plane must stay)
	for i := range hugel.Height {
		hugel.Height[i] = 40
	}
	if lv := mapWaterPlane(hugel, nil); lv == nil || *lv != -1.4 {
		t.Fatalf("after raising terrain, plane = %v, want -1.4 (moves with map z)", lv)
	}
	// a leftover GND/RSW level tens of cells below a dry floor is not
	// exported (hasVisibleWater's phantom-plane rule)
	phantom := 1.0
	dry := &MapInfo{Name: "mjolnir_04", Class: "field", W: 10, H: 10, WaterLevel: &phantom, Height: make([]float32, 100), Water: make([]byte, 100), Walk: make([]byte, 100)}
	for i := range dry.Height {
		dry.Height[i] = 50
		dry.Walk[i] = 1
	}
	dry.HadWater = hasVisibleWater(dry)
	if dry.HadWater {
		t.Fatal("dry map with a buried leftover plane should not be marked HadWater")
	}
	if lv := mapWaterPlane(dry, nil); lv != nil {
		t.Fatalf("dry map unexpectedly exported a plane at %v", *lv)
	}
	// Terrain already carrying a plane wins (lake / fill / bake)
	lvl := 3.5
	tr := &Terrain{Water: &lvl}
	empty := &MapInfo{Name: "lake"}
	if lv := mapWaterPlane(empty, tr); lv == nil || *lv != 3.5 {
		t.Fatalf("terrain plane = %v, want 3.5", lv)
	}
	// a pond on a designed field
	pond := 2.0
	field := &MapInfo{Name: "pond", PondLevel: &pond}
	if lv := mapWaterPlane(field, nil); lv == nil || *lv != 2.0 {
		t.Fatalf("pond plane = %v, want 2.0", lv)
	}
}

func readSWMWater(path string) (float32, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	w := int(binary.LittleEndian.Uint16(raw[4:6]))
	h := int(binary.LittleEndian.Uint16(raw[6:8]))
	fl := binary.LittleEndian.Uint16(raw[10:12])
	o := 12 + w*h*2 + w*h
	if fl&1 != 0 {
		o += w * h * 2
	}
	return math.Float32frombits(binary.LittleEndian.Uint32(raw[o:])), nil
}

func isNaN32(v float32) bool { return math.IsNaN(float64(v)) }

func TestWriteSWMKeepsWaterPlane(t *testing.T) {
	dir := t.TempDir()
	m := wetMap("izlude", -9, -11, 2)
	m.Flattened = nil
	path := dir + "/izlude.swm"
	if err := writeSWM(path, m, 1, nil, nil); err != nil {
		t.Fatal(err)
	}
	b, err := readSWMWater(path)
	if err != nil {
		t.Fatal(err)
	}
	if b != float32(-9) {
		t.Fatalf("swm water = %v, want -9", b)
	}
	// dry map writes NaN
	dry := wetMap("geffen", 0, 0, 0)
	for i := range dry.Water {
		dry.Water[i] = 0
		dry.Height[i] = 5
	}
	dry.WaterLevel = nil
	dry.HadWater = hasVisibleWater(dry)
	if err := writeSWM(dir+"/geffen.swm", dry, 1, nil, nil); err != nil {
		t.Fatal(err)
	}
	g, err := readSWMWater(dir + "/geffen.swm")
	if err != nil {
		t.Fatal(err)
	}
	if !isNaN32(g) {
		t.Fatalf("dry swm water = %v, want NaN", g)
	}
}

func openTestArchive(t *testing.T) *Archive {
	t.Helper()
	cands := [][2]string{
		{os.Getenv("SEAMLESS_RODATA"), os.Getenv("SEAMLESS_LOOSE")},
		{"/workspace/seamless/local/rodata", "/workspace/seamless/local/loose"},
	}
	for _, c := range cands {
		if c[0] == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(c[0], "DATA.INI")); err != nil {
			continue
		}
		a, err := OpenArchive(c[0], c[1])
		if err != nil {
			t.Log(err)
			continue
		}
		return a
	}
	t.Skip("source GRF (rodata) not available")
	return nil
}

// TestExportedWaterMatchesSourceMaps checks the official client maps: every
// field or town that shows water in GAT/GND/RSW still exports a water plane
// at the same local level, and dry maps stay dry.
func TestExportedWaterMatchesSourceMaps(t *testing.T) {
	a := openTestArchive(t)
	defer a.Close()
	names := []string{
		"hugel", "hu_fild06", "izlude", "alberta", "pay_fild04",
		"gef_fild00", "gef_fild01", "gef_fild04", "gef_fild05", "gef_fild06",
		"gef_fild07", "gef_fild10", "gef_fild11", "glast_01",
		"cmd_fild06", "cmd_fild07", "cmd_fild08", "cmd_fild09",
		"geffen", "yuno", "prontera", "moc_fild17",
	}
	dir := t.TempDir()
	var want, got, dropped, extra []string
	for _, n := range names {
		m := &MapInfo{Name: n, Class: "field"}
		if err := loadCells(a, m); err != nil {
			t.Errorf("%s: load source: %v", n, err)
			continue
		}
		lv := mapWaterPlane(m, nil)
		path := filepath.Join(dir, n+".swm")
		if err := writeSWM(path, m, 1, nil, nil); err != nil {
			t.Errorf("%s: writeSWM: %v", n, err)
			continue
		}
		w, err := readSWMWater(path)
		if err != nil {
			t.Errorf("%s: read SWM: %v", n, err)
			continue
		}
		if m.HadWater {
			want = append(want, n)
			if lv == nil || isNaN32(w) {
				dropped = append(dropped, n)
				continue
			}
			if m.WaterLevel != nil {
				if d := math.Abs(*m.WaterLevel - float64(w)); d > 0.05 {
					t.Errorf("%s: swm water %v != source %v", n, w, *m.WaterLevel)
				}
			}
			got = append(got, n)
			// height edits must not drop the plane
			for i := range m.Height {
				m.Height[i] = 80
			}
			if mapWaterPlane(m, nil) == nil {
				t.Errorf("%s: plane dropped after raising terrain", n)
			}
		} else if lv != nil || !isNaN32(w) {
			extra = append(extra, n)
		}
	}
	if len(dropped) > 0 {
		t.Fatalf("source water missing from export: %v", dropped)
	}
	if len(extra) > 0 {
		t.Fatalf("export grew a plane on dry source maps: %v", extra)
	}
	if len(want) < 12 {
		t.Fatalf("too few source maps with water in the sample: %d (loaded ok %d)", len(want), len(got))
	}
	t.Logf("water plane count: %d of %d sampled source maps; presence matches per map", len(got), len(names))
}

// a dry town whose leftover water level sits just under the ground has no
// source water: it must not gain a plane (geffen, yuno), while a map with a
// real shore keeps its plane (t500u)
func TestSourceWaterIgnoresPhantomLevel(t *testing.T) {
	if !hasSourceWater(wetMap("shore", -2, -8, 5)) {
		t.Fatal("a shore with 160 wet cells has source water")
	}
	lvl := 0.0
	dry := &MapInfo{Name: "geffen", Class: "town", W: 20, H: 20, WaterLevel: &lvl, Height: make([]float32, 400), Water: make([]byte, 400), Walk: make([]byte, 400)}
	for i := range dry.Height {
		dry.Height[i] = 0.1 // ground meets the leftover level
	}
	for i := 0; i < 5; i++ {
		dry.Height[i] = -3 // a few cells under it
	}
	if hasSourceWater(dry) {
		t.Fatal("5 cells under a leftover level are not source water")
	}
}

func TestRulesSupersededAreSkipped(t *testing.T) {
	w := pairWorld(0, 0)
	f := &RuleFile{Rules: []Rule{
		{ID: "c", Kind: "connect", A: "a", B: "zz", Superseded: "no_extensions", skip: true, skipWhy: "x"},
		{ID: "f", Kind: "flush", A: "a", B: "b", Side: "E"},
	}}
	rep := checkRules(f, w, nil, nil)
	if rep.Fail != 0 || rep.Pass != 1 || rep.Skipped != 1 || !rep.Results[0].Skipped {
		t.Fatalf("superseded rule should be skipped, not failed: %+v", rep)
	}
}
