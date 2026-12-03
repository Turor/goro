package main

import (
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// runProjLib runs a snippet against the pure helpers of viewer/editor/proj-lib.js (the
// projected view of the height editor) under node and returns the JSON it prints. Skipped
// when node is not installed.
func runProjLib(t *testing.T, snippet string) []byte {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	lib, err := filepath.Abs(filepath.Join("viewer", "editor", "proj-lib.js"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(lib); err != nil {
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

// a synthetic .swm: w x h samples every `step` cells, heights from f(c, r) in cells, the walk
// byte from g(c, r), a water level and an empty model / texture tail.
const swmSnippet = `
function mk(w, h, step, f, g, lvl) {
  const n = w * h, b = new ArrayBuffer(12 + n * 3 + 4 + 4 + 4 + 4), v = new DataView(b);
  v.setUint32(0, 0x324d5753, true); v.setUint16(4, w, true); v.setUint16(6, h, true); v.setUint16(8, step, true); v.setUint16(10, 0, true);
  for (let r = 0; r < h; r++) for (let c = 0; c < w; c++) { v.setInt16(12 + (r * w + c) * 2, Math.round(f(c, r) * 4), true); v.setUint8(12 + n * 2 + r * w + c, g ? g(c, r) : 1); }
  v.setFloat32(12 + n * 3, lvl === undefined ? NaN : lvl, true);
  return b;
}`

func TestProjSwmParseAndSample(t *testing.T) {
	out := runProjLib(t, swmSnippet+`
const g = swmParse(mk(5, 4, 2, (c, r) => c + 10 * r, (c, r) => (c === 4 ? 3 : 1), -2.5));
const bad = swmParse(new ArrayBuffer(40));
return { w: g.w, h: g.h, step: g.step, lvl: g.lvl, h00: g.hts[0], h14: g.hts[1 * 5 + 4],
  mid: heightAt(g, 3, 1), clampLo: heightAt(g, -9, -9), clampHi: heightAt(g, 99, 99),
  w0: walkAt(g, 0, 0), w4: walkAt(g, 8, 2), bad: bad === null,
  nolvl: swmParse(mk(2, 2, 1, () => 0)).lvl };`)
	var r struct {
		W, H, Step  int
		Lvl         float64
		H00, H14    float64
		Mid         float64
		ClampLo     float64
		ClampHi     float64
		W0, W4, Bad bool
		Nolvl       *float64
	}
	if err := json.Unmarshal(out, &r); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if r.W != 5 || r.H != 4 || r.Step != 2 || r.Lvl != -2.5 || r.H00 != 0 || r.H14 != 14 {
		t.Fatalf("parse: %+v", r)
	}
	// local cell (3, 1) is between columns 1,2 and rows 0,1: c + 10 r = 1.5 + 5
	if math.Abs(r.Mid-6.5) > 1e-6 || r.ClampLo != 0 || r.ClampHi != 4+30 {
		t.Fatalf("sample: %+v", r)
	}
	if !r.W0 || !r.W4 || !r.Bad || r.Nolvl != nil {
		t.Fatalf("flags: %+v", r)
	}
}

func TestProjContactsAndMesh(t *testing.T) {
	out := runProjLib(t, `
const box = (x0, y0, x1, y1) => ({ x0, y0, x1, y1 });
const flush = contactOf(box(0, 0, 99, 99), box(100, 20, 199, 119));
const flushRev = contactOf(box(100, 20, 199, 119), box(0, 0, 99, 99));
const stack = contactOf(box(0, 0, 99, 99), box(10, 100, 109, 199));
const over = contactOf(box(0, 0, 99, 99), box(98, 0, 199, 99));
const far = contactOf(box(0, 0, 99, 99), box(110, 0, 199, 99));
const corner = contactOf(box(0, 0, 99, 99), box(100, 97, 199, 199));
// 4x4 samples, step 2: hide the whole last column, drawn box covers local cells 0..5 (inclusive)
const g = { w: 4, h: 4, step: 2, hts: new Float32Array(16), walk: new Uint8Array(16).map((_, i) => (i % 4 === 3 ? 2 : 1)) };
const all = meshIndices({ ...g, walk: new Uint8Array(16).fill(1) }, null).length / 6;
const hidden = meshIndices(g, null).length / 6;
const boxed = meshIndices({ ...g, walk: new Uint8Array(16).fill(1) }, [0, 0, 1, 1]).length / 6;
return { flush, flushRev, stack, over, far, corner, all, hidden, boxed };`)
	var r struct {
		Flush, FlushRev, Stack, Over struct {
			Axis     string
			Pos      float64
			Lo, Hi   float64
			Gap, Lat float64
			LowIsA   bool
		}
		Far, Corner        *struct{}
		All, Hidden, Boxed float64
	}
	if err := json.Unmarshal(out, &r); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	f := r.Flush
	if f.Axis != "x" || f.Pos != 100 || f.Lo != 20 || f.Hi != 100 || f.Gap != 0 || !f.LowIsA {
		t.Fatalf("flush: %+v", f)
	}
	if r.FlushRev.LowIsA || r.FlushRev.Pos != 100 {
		t.Fatalf("flush reversed: %+v", r.FlushRev)
	}
	if r.Stack.Axis != "y" || r.Stack.Pos != 100 || r.Stack.Lo != 10 || r.Stack.Hi != 100 {
		t.Fatalf("stack: %+v", r.Stack)
	}
	if r.Over.Axis != "x" || r.Over.Gap != -2 {
		t.Fatalf("overlap: %+v", r.Over)
	}
	if r.Far != nil || r.Corner != nil {
		t.Fatalf("far / corner contacts should be absent: %+v %+v", r.Far, r.Corner)
	}
	// 3x3 quads; the hidden last column spoils the last quad column (2 hidden corners each)
	if r.All != 9 || r.Hidden != 6 || r.Boxed != 1 {
		t.Fatalf("mesh quads: all %v hidden %v boxed %v", r.All, r.Hidden, r.Boxed)
	}
}

// What the 3D view shows is what the editor's seam step says: climb walking from A to B, and a
// map raised by dz moves its side of every sample by dz.
func TestProjEdgeSamplesAndProfile(t *testing.T) {
	out := runProjLib(t, swmSnippet+`
const flat = (v) => mk(50, 50, 2, () => v, null, 1);
const ga = swmParse(flat(10)), gb = swmParse(flat(14));
const A = { g: ga, m: { x: 0, y: 0 }, b: { x0: 0, y0: 0, x1: 99, y1: 99 }, z: 0 };
const B = { g: gb, m: { x: 100, y: 0 }, b: { x0: 100, y0: 0, x1: 199, y1: 99 }, z: 0 };
const ct = contactOf(A.b, B.b);
const s0 = edgeSamples(ct, A, B, 10);
B.z = -4;
const s1 = edgeSamples(ct, A, B, 10);
const pr = profileAt(ct, A, B, 50, 20, 4);
// a gap of 2 cells shows as nulls in both
const B2 = { ...B, m: { x: 102, y: 0 }, b: { x0: 102, y0: 0, x1: 201, y1: 99 } };
const ct2 = contactOf(A.b, B2.b);
const pr2 = profileAt(ct2, A, B2, 50, 4, 8);
return { n: s0.length, step0: s0[3].step, step1: s1[3].step, ha: s0[0].ha, wa: s0[0].wa, med: median(s0.map(s => s.step)),
  pa: s0[0].pa, pb: s0[0].pb, d: pr.d, low: pr.low, high: pr.high, lowIsA: pr.lowIsA, gap: ct2.gap, low2: pr2.low, high2: pr2.high };`)
	var r struct {
		N            int
		Step0, Step1 float64
		Ha           float64
		Wa           bool
		Med          float64
		Pa, Pb       []float64
		D, Low, High []float64
		LowIsA       bool
		Gap          float64
		Low2, High2  []*float64
	}
	if err := json.Unmarshal(out, &r); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if r.N != 11 || r.Step0 != 4 || r.Step1 != 0 || r.Ha != 10 || !r.Wa || r.Med != 4 {
		t.Fatalf("samples: %+v", r)
	}
	if r.Pa[0] != 100 || r.Pb[0] != 100 {
		t.Fatalf("edge points: %v %v", r.Pa, r.Pb)
	}
	want := []float64{-20, -10, 0, 10, 20}
	for i, v := range want {
		if r.D[i] != v {
			t.Fatalf("profile distances %v", r.D)
		}
	}
	// the low (west) map only reaches the seam, the high one starts there
	if r.Low[0] != 10 || r.Low[2] != 10 || r.Low[3] != 0 || r.High[2] != 10 || r.High[4] != 10 || r.High[1] != 0 {
		t.Fatalf("profile heights: low %v high %v", r.Low, r.High)
	}
	if r.Gap != 2 {
		t.Fatalf("gap %v", r.Gap)
	}
	var lowNull, highNull int
	for i := range r.Low2 {
		if r.Low2[i] == nil {
			lowNull++
		}
		if r.High2[i] == nil {
			highNull++
		}
	}
	if lowNull == 0 || highNull == 0 || lowNull+highNull < 5 {
		t.Fatalf("a 2 cell gap should leave holes: low %v high %v", r.Low2, r.High2)
	}
}

func TestProjCamera(t *testing.T) {
	out := runProjLib(t, `
const c = { tx: 10, ty: 20, tz: 5, yaw: 0, pitch: 0.6, dist: 300 };
const res = {};
for (const ortho of [false, true]) {
  const M = camMatrices(c, 1.5, ortho, 0.7);
  const t = project(M.vp, [10, 20, 5]);
  const east = project(M.vp, [60, 20, 5]);
  const north = project(M.vp, [10, 70, 5]);
  const up = project(M.vp, [10, 20, 55]);
  res[ortho ? 'o' : 'p'] = { t: [t.x, t.y], eastX: east.x, northY: north.y, upY: up.y, w: t.w };
}
const e = orbitEye({ tx: 0, ty: 0, tz: 0, yaw: 0, pitch: 0, dist: 10 });
const e2 = orbitEye({ tx: 0, ty: 0, tz: 0, yaw: Math.PI / 2, pitch: 0, dist: 10 });
const p = { tx: 0, ty: 0, tz: 0, yaw: 0, pitch: 1, dist: 10 };
panTarget(p, 10, 0, 1);
const q = { tx: 0, ty: 0, tz: 0, yaw: 0, pitch: 1.5, dist: 10 };
panTarget(q, 0, 10, 1);
return { res, e, e2, panx: p.tx, pany: q.ty };`)
	var r struct {
		Res map[string]struct {
			T                     []float64
			EastX, NorthY, UpY, W float64
		}
		E, E2      []float64
		Panx, Pany float64
	}
	if err := json.Unmarshal(out, &r); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for k, v := range r.Res {
		if math.Abs(v.T[0]) > 1e-9 || math.Abs(v.T[1]) > 1e-9 {
			t.Fatalf("%s: target not at the screen centre: %v", k, v.T)
		}
		if v.EastX <= 0 || v.NorthY <= 0 || v.UpY <= 0 || v.W <= 0 {
			t.Fatalf("%s: east should be right, north and up above the centre: %+v", k, v)
		}
	}
	// yaw 0 looks north from the south, yaw 90 deg looks west from the east
	if r.E[1] >= 0 || math.Abs(r.E[0]) > 1e-9 || r.E2[0] <= 0 {
		t.Fatalf("eyes: %v %v", r.E, r.E2)
	}
	if r.Panx >= 0 || r.Pany <= 0 {
		t.Fatalf("pan: dragging right moves the target west (%v), dragging down moves it north (%v)", r.Panx, r.Pany)
	}
}

// floorStep measures a seam the way the pipeline does: the first walkable dry cell within 24 cells
// inward of each drawn edge, so a blocked border band does not hide the floor behind it.
func TestProjFloorStepSeesPastBorderWalls(t *testing.T) {
	out := runProjLib(t, swmSnippet+`
const flat = (hgt, wallCols, fromEast) => swmParse(mk(50, 50, 2, () => hgt, (c, r) => {
  const x = c * 2; const dist = fromEast ? 98 - x : x; return dist < wallCols ? 2 : 1; }, undefined));
const A = (hgt, wall) => ({ g: flat(hgt, wall, true), m: { x: 0, y: 0 }, b: { x0: 0, y0: 0, x1: 99, y1: 99 }, z: 0 });
const B = (hgt, wall) => ({ g: flat(hgt, wall, false), m: { x: 100, y: 0 }, b: { x0: 100, y0: 0, x1: 199, y1: 99 }, z: 0 });
const ct = contactOf(A(0, 0).b, B(0, 0).b);
const ok = floorStep(ct, A(10, 6), B(14, 6));          // 6 blocked cells at each edge
const raised = floorStep(ct, A(10, 6), { ...B(14, 6), z: -4 });
const walled = floorStep(ct, A(10, 40), B(14, 6));     // A blocked deeper than 24 cells
const water = (() => { const g = swmParse(mk(50, 50, 2, () => 10, () => 1, 12)); return floorStep(ct, { g, m: { x: 0, y: 0 }, b: A(0,0).b, z: 0 }, B(14, 0)); })();
return { ok, raised, walled, water };`)
	var r struct {
		Ok, Raised *struct {
			Step float64
			N    float64
		}
		Walled, Water *struct{}
	}
	if err := json.Unmarshal(out, &r); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if r.Ok == nil || r.Ok.Step != 4 || r.Ok.N < 90 {
		t.Fatalf("step past the wall: %+v", r.Ok)
	}
	if r.Raised == nil || r.Raised.Step != 0 {
		t.Fatalf("a z of -4 on B should close the step: %+v", r.Raised)
	}
	if r.Walled != nil || r.Water != nil {
		t.Fatalf("no floor on one side should give null: %+v %+v", r.Walled, r.Water)
	}
}
