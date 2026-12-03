package main

import (
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Planar tilt (t524u): the file, the draft, the editor's geometry and the build's application of it.

// runTiltLib runs a snippet against sync.js and proj-lib.js together under node.
func runTiltLib(t *testing.T, snippet string) []byte {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	var src []byte
	for _, f := range []string{"sync.js", "proj-lib.js"} {
		b, err := os.ReadFile(filepath.Join("viewer", "editor", f))
		if err != nil {
			t.Fatal(err)
		}
		src = append(append(src, b...), 10)
	}
	lib := filepath.Join(t.TempDir(), "lib.js")
	if err := os.WriteFile(lib, src, 0o644); err != nil {
		t.Fatal(err)
	}
	prog := `const vm=require('vm'),fs=require('fs');
const ctx=vm.createContext({});vm.runInContext(fs.readFileSync(process.argv[1],'utf8'),ctx);
const f=new Function('L','with(L){'+process.argv[2]+'}');
console.log(JSON.stringify(f(ctx)));`
	out, err := exec.Command(node, "-e", prog, lib, snippet).CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
	return out
}

// round trip: what the editor writes, the pipeline reads; the editor edit is the delta on the tilt the build
// already applied; a file from before tilts changes nothing
func TestTiltFileRoundTrip(t *testing.T) {
	out := runTiltLib(t, `
const idx = { override: {}, layout_snaps: {}, z_override: { a: 1 }, tilt_override: { a: { x: 0.01, y: -0.02 } } };
const maps = ['a', 'b', 'c', 'strip_ext'].map(name => ({ name, class: name === 'strip_ext' ? 'ext:a' : 'field', gen: name === 'strip_ext', dx: 0, dy: 0, dz: 0, dtx: 0, dty: 0 }));
maps[0].dtx = 0.004; maps[1].dty = -0.0123456789; maps[3].dtx = 0.5;
const f = mapsToFile(maps, idx);
const text = lxExport(f.moves, f.z, 'x', f.tilts);
const back = lxImport(text);
// the same file read back into fresh maps gives the same edits
const fresh = maps.map(m => ({ ...m, dtx: 0, dty: 0 }));
const e = fileToEdits({ moves: back.moves, z: back.z, tilts: back.tilts }, fresh, idx);
// a file from an older build (no tilts) leaves the tilt edits at zero
const e2 = fileToEdits({ moves: {}, z: {} }, fresh, idx);
return { text, tilts: back.tilts, hasTilts: back.hasTilts, ea: e.a, eb: e.b, ec: e.c, es: e.strip_ext, e2a: e2.a,
  z: zExport({ a: 1 }, { b: { x: 0.001, y: 0 } }), zi: tImport(zExport({ a: 1 }, { b: { x: 0.001, y: 0 } })), none: lxExport({}, {}, 'x', {}).includes('tilts:') };`)
	var r struct {
		Text   string
		Tilts  map[string]TiltXY
		HasT   bool `json:"hasTilts"`
		Ea, Eb map[string]float64
		Ec, Es map[string]float64
		E2a    map[string]float64
		Z      string
		Zi     map[string]TiltXY
		None   bool
	}
	if err := json.Unmarshal(out, &r); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if !r.HasT || r.None {
		t.Errorf("hasTilts %v, tilts block in an empty export %v", r.HasT, r.None)
	}
	// totals: a = applied + edit, b = edit, c and strip_ext absent (a generated map follows its parent)
	if got := r.Tilts["a"]; math.Abs(got.X-0.014) > 1e-9 || math.Abs(got.Y+0.02) > 1e-9 {
		t.Errorf("a total %+v, want 0.014 -0.02", got)
	}
	if got := r.Tilts["b"]; math.Abs(got.Y+0.012346) > 1e-9 {
		t.Errorf("b total %+v rounds to six decimals", got)
	}
	if _, ok := r.Tilts["c"]; ok {
		t.Errorf("c has no tilt and must not be listed: %v", r.Tilts)
	}
	if math.Abs(r.Ea["dtx"]-0.004) > 1e-9 || math.Abs(r.Ea["dty"]) > 1e-9 {
		t.Errorf("a edit %v, want the delta over the applied tilt", r.Ea)
	}
	if math.Abs(r.Eb["dty"]+0.012346) > 1e-9 || r.Ec["dtx"] != 0 || r.Es["dtx"] != 0 {
		t.Errorf("edits b %v c %v strip %v", r.Eb, r.Ec, r.Es)
	}
	if r.E2a["dtx"] != 0 || r.E2a["dty"] != 0 {
		t.Errorf("an old file without tilts changed a's tilt edit: %v", r.E2a)
	}
	// the pipeline reads what the editor wrote
	got, err := parseTilts([]byte(r.Text), "editor.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || math.Abs(got["a"].X-0.014) > 1e-9 || math.Abs(got["b"].Y+0.012346) > 1e-9 {
		t.Errorf("parseTilts = %+v", got)
	}
	if zt, err := parseTilts([]byte(r.Z), "z.yaml"); err != nil || len(zt) != 1 || math.Abs(zt["b"].X-0.001) > 1e-9 {
		t.Errorf("z-only file tilts %+v %v", zt, err)
	}
	if zz, err := parseZOffsets([]byte(r.Text), "editor.yaml"); err != nil || zz["a"] != 1 {
		t.Errorf("z offsets of a file with tilts: %v %v", zz, err)
	}
	if math.Abs(r.Zi["b"].X-0.001) > 1e-9 {
		t.Errorf("tImport of the z file %+v", r.Zi)
	}
	if _, err := parseTilts([]byte("tilts:\n  a: {x: 3, y: 0}\n"), "bad.yaml"); err == nil {
		t.Error("a slope of 3 should be refused")
	}
}

// the editor's tilt formula and the build's are one formula (dry, and under a water plane)
func TestTiltDeltaParity(t *testing.T) {
	type pt struct {
		X, Y int
		H    float64
	}
	pts := []pt{{0, 0, 3}, {39, 0, 3}, {0, 29, 8}, {39, 29, -1}, {20, 15, 0.2}, {7, 22, 5}, {33, 3, 1.5}}
	tl := TiltXY{X: 0.03, Y: -0.05}
	wl := -0.5
	b, _ := json.Marshal(pts)
	out := runTiltLib(t, `
const pts = `+string(b)+`;
const tl = { ax: 0.03, ay: -0.05, cx: 19.5, cy: 14.5, wl: null }, tw = { ...tl, wl: -0.5 };
return pts.map(p => [tiltDelta(tl, p.X, p.Y, p.H), tiltDelta(tw, p.X, p.Y, p.H)]);`)
	var got [][2]float64
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	for i, p := range pts {
		d0 := tiltDelta(tl, 40, 30, p.X, p.Y, p.H, nil)
		d1 := tiltDelta(tl, 40, 30, p.X, p.Y, p.H, &wl)
		if math.Abs(d0-got[i][0]) > 1e-9 || math.Abs(d1-got[i][1]) > 1e-9 {
			t.Errorf("point %+v: go %.6f %.6f, js %.6f %.6f", p, d0, d1, got[i][0], got[i][1])
		}
	}
	// centre untouched; below the water nothing moves; a map's plane never sinks land under the water
	if d := tiltDelta(tl, 41, 31, 20, 15, 4, nil); d != 0 {
		t.Errorf("centre moved by %v", d)
	}
	if d := tiltDelta(tl, 40, 30, 39, 0, -0.5, &wl); d != 0 {
		t.Errorf("shore moved by %v", d)
	}
	for _, p := range pts {
		if p.H > wl && p.H+tiltDelta(tl, 40, 30, p.X, p.Y, p.H, &wl) < wl-1e-9 {
			t.Errorf("land at %+v sank under the water", p)
		}
	}
}

// single application: the plane lands once on the cell heights, composes with z offsets, ignores
// generated maps, and a second pass changes nothing
func TestTiltAppliedOnce(t *testing.T) {
	mk := func(n string) *MapInfo {
		m := box(n, 40, 30)
		for y := 0; y < 30; y++ {
			for x := 0; x < 40; x++ {
				m.Height[y*40+x] = float32(5 + 0.1*float64(x))
			}
		}
		return m
	}
	a, b, gen := mk("a"), mk("b"), mk("strip")
	w := &World{Maps: map[string]*MapInfo{"a": a, "b": b, "strip": gen}, Pos: map[string]Pt{"a": {}, "b": {}, "strip": {}}, Z: map[string]float64{"a": 1, "b": 0, "strip": 0}}
	isNew := map[string]bool{"strip": true}
	tilts := map[string]TiltXY{"a": {X: 0.02, Y: -0.01}, "strip": {X: 0.5}, "ghost": {X: 0.1}, "b": {}}
	z := applyZOffsets(w, w.Z, isNew, map[string]float64{"a": 2})
	rep := applyTilts(w, isNew, tilts)
	if len(rep.Applied) != 1 || rep.Ignored["strip"] == "" || rep.Ignored["ghost"] == "" {
		t.Fatalf("report %+v (z %+v)", rep, z)
	}
	if w.Z["a"] != 3 {
		t.Errorf("z offset not kept: %v", w.Z["a"])
	}
	// plane: slope 0.02 per cell in x, -0.01 in y, centre (19.5, 14.5) unchanged
	for _, c := range [][2]int{{0, 0}, {39, 29}, {39, 0}, {10, 20}} {
		want := 5 + 0.1*float64(c[0]) + 0.02*(float64(c[0])-19.5) - 0.01*(float64(c[1])-14.5)
		if got := float64(a.Height[c[1]*40+c[0]]); math.Abs(got-want) > 1e-4 {
			t.Errorf("a(%d,%d) = %.4f want %.4f", c[0], c[1], got, want)
		}
	}
	if float64(b.Height[0]) != 5 || gen.Height[39] != float32(5+0.1*39) {
		t.Errorf("b or the generated map changed")
	}
	before := append([]float32(nil), a.Height...)
	again := applyTilts(w, isNew, tilts)
	if len(again.Applied) != 0 || again.Ignored["a"] != "tilts already applied" {
		t.Errorf("second pass %+v", again)
	}
	for i := range before {
		if a.Height[i] != before[i] {
			t.Fatalf("second pass moved cell %d", i)
		}
	}
	if w.TiltOverride["a"] != tilts["a"] || len(w.TiltOverride) != 1 {
		t.Errorf("recorded %+v", w.TiltOverride)
	}
}

// a map with a water plane keeps it level: the shore and the sea floor stay, land follows the plane
func TestTiltKeepsWaterLevel(t *testing.T) {
	m := box("lake", 40, 30)
	wl := 2.0
	m.WaterLevel, m.HadWater = &wl, true
	for y := 0; y < 30; y++ {
		for x := 0; x < 40; x++ {
			h := 8.0
			if x < 15 {
				h = -3 // sea floor
			} else if x == 15 {
				h = 2 // the shore
			}
			m.Height[y*40+x] = float32(h)
		}
	}
	tiltMap(m, TiltXY{X: 0.05, Y: 0.02})
	for y := 0; y < 30; y++ {
		if m.Height[y*40+3] != -3 || m.Height[y*40+15] != 2 {
			t.Fatalf("sea floor or shore moved at row %d: %v %v", y, m.Height[y*40+3], m.Height[y*40+15])
		}
		for x := 16; x < 40; x++ {
			if float64(m.Height[y*40+x]) < wl {
				t.Fatalf("land sank under the water at %d,%d: %v", x, y, m.Height[y*40+x])
			}
		}
	}
	if m.Height[10*40+39] <= 8 || m.Height[10*40+20] == 8 {
		t.Errorf("land did not follow the plane: %v %v", m.Height[10*40+39], m.Height[10*40+20])
	}
}

// auto-untilt: the browser fit is the build's fit, and cancelling it keeps the terraces
func TestTiltAutoUntiltMatchesBuildFit(t *testing.T) {
	const W, H = 100, 80
	terr := func(x, y int) float64 { // a diagonal floor plus an 8-high terrace and a 12-high hill
		h := 0.07*float64(x) - 0.04*float64(y)
		if x >= 50 {
			h += 8
		}
		if x >= 20 && x < 30 && y >= 50 && y < 60 {
			h += 12
		}
		return h
	}
	m := box("m", W, H)
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			m.Height[y*W+x] = float32(math.Round(terr(x, y)*4) / 4) // the .swm keeps quarter units
		}
	}
	pl := fitTrendPlane(m, 0)
	out := runTiltLib(t, swmFor(W, H)+`
const g = swmParse(mk(W, H, 1, (c, r) => terr(c, r)));
const f = fitTrendPlane(g, null, null);
// cancel it: the displayed terrain keeps its terraces, the grade is gone
const tl = { ax: -f.ax, ay: -f.ay, cx: (W - 1) / 2, cy: (H - 1) / 2, wl: null };
const f2 = fitTrendPlane(g, tl, null);
const step = (x, y) => g.hts[y * W + x] + tiltDelta(tl, x, y, g.hts[y * W + x]);
return { ax: f.ax, ay: f.ay, ok: f.ok, ax2: f2.ax, ay2: f2.ay, terrace: step(52, 30) - step(48, 30), hill: step(25, 55) - step(25, 40),
  // the same terrain on a step-2 grid fits about the same plane
  s2: (() => { const g2 = swmParse(mk(W / 2, H / 2, 2, (c, r) => terr(c * 2, r * 2))); const q = fitTrendPlane(g2, null, null); return [q.ax, q.ay, q.ok ? 1 : 0]; })() };`)
	var r struct {
		Ax, Ay, Ax2, Ay2, Terrace, Hill float64
		Ok                              bool
		S2                              []float64
	}
	if err := json.Unmarshal(out, &r); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if !r.Ok || math.Abs(r.Ax-pl.ax) > 1e-9 || math.Abs(r.Ay-pl.ay) > 1e-9 {
		t.Errorf("browser fit %.6f %.6f, build fit %.6f %.6f", r.Ax, r.Ay, pl.ax, pl.ay)
	}
	if math.Abs(r.Ax2) > 2e-3 || math.Abs(r.Ay2) > 2e-3 {
		t.Errorf("tilt left after cancelling: %.6f %.6f", r.Ax2, r.Ay2)
	}
	if math.Abs(r.Terrace-8) > 1 || r.Hill < 9 {
		t.Errorf("terrace %.2f (want ~8) or hill %.2f lost", r.Terrace, r.Hill)
	}
	if len(r.S2) != 3 || r.S2[2] != 1 || math.Abs(r.S2[0]-pl.ax) > 0.01 || math.Abs(r.S2[1]-pl.ay) > 0.01 {
		t.Errorf("step-2 fit %v vs build %.4f %.4f", r.S2, pl.ax, pl.ay)
	}
	// and the build, given the negative of the fit as a tilt, cancels it the same way
	tiltMap(m, TiltXY{X: -pl.ax, Y: -pl.ay})
	pl2 := fitTrendPlane(m, 0)
	if math.Abs(pl2.ax) > 2e-3 || math.Abs(pl2.ay) > 2e-3 {
		t.Errorf("build tilt of the negative fit left %.6f %.6f", pl2.ax, pl2.ay)
	}
	if step := float64(m.Height[30*W+52]) - float64(m.Height[30*W+48]); math.Abs(step-8) > 1 {
		t.Errorf("terrace after the build's cancel: %.2f", step)
	}
}

func swmFor(w, h int) string {
	return swmSnippet + `
const W = ` + jsonInt(w) + `, H = ` + jsonInt(h) + `;
function terr(x, y) { let h = 0.07 * x - 0.04 * y; if (x >= 50) h += 8; if (x >= 20 && x < 30 && y >= 50 && y < 60) h += 12; return h; }
`
}

func jsonInt(n int) string { b, _ := json.Marshal(n); return string(b) }

// live geometry: a tilt moves the heights the editor reads (seam steps, labels, the match)
func TestTiltLiveSeamSteps(t *testing.T) {
	out := runTiltLib(t, swmSnippet+`
const flat = swmParse(mk(21, 21, 2, () => 4, null, undefined));  // 40 x 40 cells
const A = { g: flat, m: { x: 0, y: 0 }, b: { x0: 0, y0: 0, x1: 39, y1: 39 }, z: 0, tl: null };
const B = { g: flat, m: { x: 40, y: 0 }, b: { x0: 40, y0: 0, x1: 79, y1: 39 }, z: 0, tl: null };
const ct = contactOf(A.b, B.b);
const f0 = floorStep(ct, A, B);
// tip B up along x by 0.1 per cell about its centre: its west edge (x = 0..24 cells from the seam) drops
B.tl = { ax: 0.1, ay: 0, cx: 19.5, cy: 19.5, wl: null };
const f1 = floorStep(ct, A, B);
const hB = sideHeight(B, 79, 10).h, hB0 = sideHeight({ ...B, tl: null }, 79, 10).h, cen = sideHeight(B, 59.5, 19.5).h;
// matching: the live step plus the match offset is zero
return { f0: f0.step, f1: f1.step, hB, hB0, cen, edge: sideHeight(B, 40, 10).h };`)
	var r struct{ F0, F1, HB, HB0, Cen, Edge float64 }
	if err := json.Unmarshal(out, &r); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if r.F0 != 0 {
		t.Errorf("flat step %v", r.F0)
	}
	// B's west edge is ~19.5 cells west of its centre: 4 - 0.1*19.5 = 2.05 at x = 0.5 (the first floor cell)
	if math.Abs(r.F1+1.95) > 0.1 {
		t.Errorf("tilted step %.3f, want about -1.95", r.F1)
	}
	if math.Abs(r.HB-r.HB0-1.95) > 0.05 || math.Abs(r.Cen-4) > 0.01 {
		t.Errorf("east edge +%.3f, centre %.3f", r.HB-r.HB0, r.Cen)
	}
	if r.Edge > 2.3 {
		t.Errorf("west edge %.3f", r.Edge)
	}
}

// the shared draft: tilts merge per map and per field, old drafts have neither key, and the base key of a world
// without tilts is unchanged
func TestTiltDraftSync(t *testing.T) {
	out := runTiltLib(t, `
let seed = 777; const rnd = () => (seed = (seed * 1103515245 + 12345) & 0x7fffffff) / 0x7fffffff;
const nm = ['a', 'b', 'c'];
function rd() {
  const d = dNew('aa');
  for (const n of nm) for (const k of ['mv', 'z', 'tx', 'ty']) if (rnd() < 0.6) d[k][n] = { v: rnd() < 0.3 ? null : (k === 'mv' ? [Math.floor(rnd() * 4), 1] : Math.floor(rnd() * 5) / 1000), t: Math.floor(rnd() * 6) };
  return d;
}
const key = d => JSON.stringify(['mv', 'z', 'tx', 'ty'].map(k => sortObj(d[k])));
let bad = [];
for (let i = 0; i < 400; i++) {
  const a = rd(), b = rd(), c = rd();
  if (key(dMerge(a, b)) !== key(dMerge(b, a))) bad.push('commutative ' + i);
  if (key(dMerge(dMerge(a, b), c)) !== key(dMerge(a, dMerge(b, c)))) bad.push('associative ' + i);
  const aa = dMerge(a, a); if (key(aa) !== key(a) || !dEqual(aa, dMerge(aa, a))) bad.push('idempotent ' + i);
}
// two devices: x and y of one map are separate fields, the newer stamp wins each
const d1 = dNew('aa'), d2 = dNew('aa');
d1.tx.m = { v: 0.01, t: 5 }; d1.ty.m = { v: 0.02, t: 5 };
d2.tx.m = { v: 0.03, t: 9 }; d2.ty.m = { v: 0.04, t: 3 };
const m = dMerge(d1, d2);
// an older draft (no tx / ty) is accepted and gains empty sections; bad slopes are refused
const old = dSanitize({ v: 1, base: 'ab', mv: { a: { v: [1, 2], t: 3 } }, z: {} });
const refused = [3, NaN, 'x', 1.01].map(v => { try { dSanitize({ v: 1, base: '', mv: {}, z: {}, tx: { a: { v, t: 1 } }, ty: {} }); return false; } catch (e) { return true; } });
// counting, effective file, reset and the file text
const idx = { override: {}, layout_snaps: {}, z_override: {}, tilt_override: { a: { x: 0.01, y: 0 } } };
const d = dNew('aa'); d.tx.a = { v: 0.01, t: 1 }; d.tx.b = { v: 0.002, t: 2 }; d.ty.b = { v: -0.004, t: 2 }; d.ty.c = { v: null, t: 2 };
const c1 = dCount(d, idx), eff = dEffective(d, idx), text = dExportText(d, idx, 'x');
const r = dReset(d, 50), c2 = dCount(d, idx);
// dDiff records the file an editor shows, and only touches tilts when the file has them
const dd = dNew('aa');
const ch1 = dDiff(dd, idx, { moves: {}, z: {}, tilts: { a: { x: 0.01, y: 0 }, b: { x: 0.005, y: 0 } } }, 7);
const ch2 = dDiff(dd, idx, { moves: {}, z: {}, tilts: { a: { x: 0.01, y: 0 }, b: { x: 0.005, y: 0 } } }, 8);
const noTilts = dDiff(dd, idx, { moves: {}, z: {} }, 9);
const ch3 = dDiff(dd, idx, { moves: {}, z: {}, tilts: { a: { x: 0.01, y: 0 } } }, 10);
// base key: unchanged without tilt_override, different with it
const parts = JSON.stringify([sortObj({ a: [1, 2] }), sortObj({}), sortObj({ a: 1 })]);
let h = 0x811c9dc5; for (let i = 0; i < parts.length; i++) { h ^= parts.charCodeAt(i); h = Math.imul(h, 0x01000193) >>> 0; }
const legacyKey = h.toString(16).padStart(8, '0');
const k0 = dBaseKey({ override: { a: [1, 2] }, z_override: { a: 1 } }), k1 = dBaseKey({ override: { a: [1, 2] }, z_override: { a: 1 }, tilt_override: { a: { x: 0.1, y: 0 } } });
return { bad, mx: m.tx.m, my: m.ty.m, oldKeys: Object.keys(old), refused, c1, eff: eff.tilts, text: text.split('tilts:')[1], r, c2, ch1, ch2, noTilts, ch3, ddx: dd.tx, legacyKey, k0, k1,
  dEq: dEqual(dMerge(dNew('q'), dNew('q')), dNew('q')) };`)
	var r struct {
		Bad    []string
		Mx, My struct {
			V float64
			T int
		}
		OldKeys           []string
		Refused           []bool
		C1                struct{ Moved, Height, Tilted, Total int }
		Eff               map[string]TiltXY
		Text              string
		R                 bool
		C2                struct{ Tilted, Total int }
		Ch1, Ch2          bool
		NoTilts           bool
		Ch3               bool
		Ddx               map[string]struct{ V *float64 }
		LegacyKey, K0, K1 string
		DEq               bool
	}
	if err := json.Unmarshal(out, &r); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if len(r.Bad) > 0 {
		t.Fatalf("merge laws: %v", r.Bad)
	}
	if r.Mx.V != 0.03 || r.My.V != 0.02 {
		t.Errorf("per field merge: x %+v y %+v (newest stamp wins each)", r.Mx, r.My)
	}
	if len(r.OldKeys) != 6 {
		t.Errorf("old draft keys %v", r.OldKeys)
	}
	for i, ok := range r.Refused {
		if !ok {
			t.Errorf("bad slope %d accepted", i)
		}
	}
	// a's x equals the applied tilt: no edit; b has x and y: one map; c is a tombstone
	if r.C1.Tilted != 1 || r.C1.Total != 1 {
		t.Errorf("count %+v", r.C1)
	}
	if r.Eff["a"].X != 0.01 || r.Eff["b"].X != 0.002 || r.Eff["b"].Y != -0.004 || len(r.Eff) != 2 {
		t.Errorf("effective tilts %+v", r.Eff)
	}
	if !r.R || r.C2.Tilted != 0 || r.C2.Total != 0 {
		t.Errorf("reset %v %+v", r.R, r.C2)
	}
	if got, err := parseTilts([]byte("tilts:"+r.Text), "t.yaml"); err != nil || len(got) != 2 {
		t.Errorf("exported tilts %q: %v %v", r.Text, got, err)
	}
	if !r.Ch1 || r.Ch2 || r.NoTilts || !r.Ch3 {
		t.Errorf("dDiff changed: first %v again %v file without tilts %v b removed %v", r.Ch1, r.Ch2, r.NoTilts, r.Ch3)
	}
	if r.Ddx["b"].V != nil {
		t.Errorf("b's tilt was not dropped from the draft: %+v", r.Ddx)
	}
	if r.K0 != r.LegacyKey || r.K1 == r.K0 {
		t.Errorf("base keys: now %s, before tilts %s, with tilt_override %s", r.K0, r.LegacyKey, r.K1)
	}
}

// auto-untilt under a water plane: the tilt is scaled down near the water, so one pass cancels only part of the
// grade; the repeated fit still ends with (nearly) none, and a dry map is done in one pass
func TestTiltAutoUntiltRepeatsUnderWater(t *testing.T) {
	out := runTiltLib(t, swmSnippet+`
const W = 100, H = 80;
const grade = (c, r) => 10 + 0.5 * r + 0.05 * c;   // 40 cells of rise in y, 5 in x
const wet = untiltFit(swmParse(mk(W, H, 1, grade, null, -2)), null, null, W, H);
const dry = untiltFit(swmParse(mk(W, H, 1, grade, null, undefined)), null, null, W, H);
const none = untiltFit(swmParse(mk(W, H, 1, () => 3, () => 0, undefined)), null, null, W, H);
const rise = f => Math.hypot(f.ax * (W - 1), f.ay * (H - 1));
return { wetOk: wet.ok, wetPasses: wet.passes, wetFirst: rise(wet.first), wetLast: rise(wet.last), wetAy: wet.ay,
  dryPasses: dry.passes, dryLast: rise(dry.last), dryAy: dry.ay, dryAx: dry.ax, noneOk: none.ok };`)
	var r struct {
		WetOk                    bool
		WetPasses                int
		WetFirst, WetLast, WetAy float64
		DryPasses                int
		DryLast, DryAy, DryAx    float64
		NoneOk                   bool
	}
	if err := json.Unmarshal(out, &r); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if !r.WetOk || r.WetFirst < 30 || r.WetLast > 1 || r.WetPasses < 2 || r.WetAy >= 0 {
		t.Errorf("water map: first rise %.2f, last %.2f after %d passes, ay %.4f", r.WetFirst, r.WetLast, r.WetPasses, r.WetAy)
	}
	if r.DryPasses != 1 || r.DryLast > 0.01 || math.Abs(r.DryAy+0.5) > 1e-6 || math.Abs(r.DryAx+0.05) > 1e-6 {
		t.Errorf("dry map: %d passes, last %.4f, slopes %.5f %.5f", r.DryPasses, r.DryLast, r.DryAx, r.DryAy)
	}
	if r.NoneOk {
		t.Error("a map with no walkable floor must not fit a plane")
	}
}
