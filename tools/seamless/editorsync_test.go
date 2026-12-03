package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// The shared working state of the tile and height editors (viewer/editor/sync.js, t515u), run under
// node with the same loader as the height editor helpers.

// a small published world: file moves + layout_snaps summed into "override" (as index.json holds
// them), one z_override, a strip that follows its map
const syncWorld = `
const idx = {
  override: { um_fild02: [97, 191], um_fild03: [101, 206], cmd_fild01: [107, 222], yuno_fild12: [0, 4] },
  layout_snaps: { um_fild02: [-4, 0], yuno_fild12: [0, 4] },
  z_override: { prt_fild10: -3, cmd_fild01: 0.5 },
  maps: [],
};
const names = [['um_fild02', 'field'], ['um_fild03', 'field'], ['cmd_fild01', 'field'], ['yuno_fild12', 'field'], ['prt_fild10', 'field'], ['prt_fild10_south', 'ext:prt_fild10'], ['ra_fild01', 'field'], ['ve_fild01', 'field']];
function mkMaps() { return names.map(([name, cls]) => { const m = { name, class: cls }; m.gen = isGenMap(m); m.dx = 0; m.dy = 0; m.dz = 0; return m; }); }
function show(maps, edits) { for (const m of maps) { const e = edits[m.name]; m.dx = e.dx; m.dy = e.dy; m.dz = m.gen ? 0 : e.dz; } }
function by(maps, n) { return maps.find(m => m.name === n); }
// what an editor does when the user moves / raises maps
function userEdits(maps) {
  by(maps, 'um_fild03').dx += 3; by(maps, 'um_fild03').dy -= 2;
  by(maps, 'yuno_fild12').dx -= 2;
  for (const n of ['prt_fild10', 'prt_fild10_south']) by(maps, n).dx += 5;   // the strip follows its map
  by(maps, 'cmd_fild01').dz = 1.25;
  by(maps, 'ra_fild01').dy = 7; by(maps, 've_fild01').dz = -2;
}
`

func TestSyncNoEditsIsThePublishedFile(t *testing.T) {
	out := runHeightLib(t, syncWorld+`
const maps = mkMaps(), d = dNew(dBaseKey(idx));
const f = mapsToFile(maps, idx);
return { f, base: baseMoves(idx), changed: dDiff(d, idx, f, 10), eff: dEffective(d, idx), cnt: dCount(d, idx), mv: Object.keys(d.mv).length, z: Object.keys(d.z).length };`)
	var r struct {
		F, Eff struct {
			Moves map[string][2]int
			Z     map[string]float64
		}
		Base    map[string][2]int
		Changed bool
		Cnt     struct{ Total int }
		Mv, Z   int
	}
	if err := json.Unmarshal(out, &r); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	want := map[string][2]int{"um_fild02": {101, 191}, "um_fild03": {101, 206}, "cmd_fild01": {107, 222}}
	if !reflect.DeepEqual(r.F.Moves, want) || !reflect.DeepEqual(r.Base, want) || !reflect.DeepEqual(r.Eff.Moves, want) {
		t.Fatalf("published moves (snaps removed) %v / %v / %v, want %v", r.F.Moves, r.Base, r.Eff.Moves, want)
	}
	if r.F.Z["prt_fild10"] != -3 || r.F.Z["cmd_fild01"] != 0.5 || len(r.F.Z) != 2 {
		t.Fatalf("published heights %v", r.F.Z)
	}
	if r.Changed || r.Cnt.Total != 0 || r.Mv != 0 || r.Z != 0 {
		t.Fatalf("an unedited editor made a draft: %+v", r)
	}
}

// The draft makes the combined file both editors export, the pipeline ingests it, and the plan's
// layout_snaps added on top give exactly the layout the editor showed (no double snaps).
func TestSyncDraftRoundTripAndIngest(t *testing.T) {
	out := runHeightLib(t, syncWorld+`
const A = mkMaps(); userEdits(A);
const f = mapsToFile(A, idx), d = dNew(dBaseKey(idx));
dDiff(d, idx, f, 100);
const eff = dEffective(d, idx);
const B = mkMaps(); show(B, fileToEdits(eff, B, idx));         // another tab / device shows the draft
const f2 = mapsToFile(B, idx);
// a third time round: nothing new to record
const again = dDiff(d, idx, f2, 200);
return { txt: lxExport(f.moves, f.z, 't'), txtEff: lxExport(eff.moves, eff.z, 't'), txtB: lxExport(f2.moves, f2.z, 't'), again, cnt: dCount(d, idx),
  strip: [by(B, 'prt_fild10_south').dx, by(B, 'prt_fild10_south').dy], listed: Object.keys(f.moves), text: dExportText(d, idx, 't'),
  dxs: B.filter(m => m.dx || m.dy || m.dz).map(m => [m.name, m.dx, m.dy, m.dz]) };`)
	var r struct {
		Txt, TxtEff, TxtB, Text string
		Again                   bool
		Cnt                     struct{ Moved, Height, Total int }
		Strip                   [2]int
		Listed                  []string
		Dxs                     [][]any
	}
	if err := json.Unmarshal(out, &r); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if r.Txt != r.TxtEff || r.Txt != r.TxtB || r.Txt != r.Text {
		t.Fatalf("the editors and the draft disagree about the file:\n%s\n--\n%s\n--\n%s", r.Txt, r.TxtEff, r.TxtB)
	}
	if r.Again {
		t.Error("showing the draft and recording it again changed the draft")
	}
	if r.Cnt.Moved != 4 || r.Cnt.Height != 2 {
		t.Errorf("drafted edits %+v, want 4 moved (um_fild03, yuno_fild12, prt_fild10, ra_fild01) and 2 heights", r.Cnt)
	}
	if r.Strip != [2]int{5, 0} {
		t.Errorf("the strip does not follow its map: %v", r.Strip)
	}
	for _, n := range r.Listed {
		if n == "prt_fild10_south" {
			t.Error("a strip that follows its moved map is listed in the file")
		}
	}

	f := filepath.Join(t.TempDir(), "edits.yaml")
	if err := os.WriteFile(f, []byte(r.Text), 0o644); err != nil {
		t.Fatal(err)
	}
	mv, err := loadLayoutMoves(f)
	if err != nil {
		t.Fatalf("%v\n%s", err, r.Text)
	}
	zo, err := loadZOffsetFile(f)
	if err != nil {
		t.Fatal(err)
	}
	// the plan adds layout_snaps on top of the file's moves
	snaps := map[string]Pt{"um_fild02": {-4, 0}, "yuno_fild12": {0, 4}}
	total := map[string]Pt{}
	for n, p := range mv {
		total[n] = p
	}
	for n, s := range snaps {
		total[n] = total[n].Add(s)
	}
	// what the editor showed: published override + the user's edit
	show := map[string]Pt{
		"um_fild02": {97, 191}, "um_fild03": {104, 204}, "cmd_fild01": {107, 222},
		"yuno_fild12": {-2, 4}, "prt_fild10": {5, 0}, "ra_fild01": {0, 7},
	}
	for n, want := range show {
		if total[n] != want {
			t.Errorf("%s: the pipeline places it at %v, the editor showed %v", n, total[n], want)
		}
	}
	if zo["cmd_fild01"] != 1.75 || zo["ve_fild01"] != -2 || zo["prt_fild10"] != -3 || len(zo) != 3 {
		t.Errorf("z_offsets %v", zo)
	}
}

func TestSyncMergeLaws(t *testing.T) {
	out := runHeightLib(t, `
let seed = 12345; const rnd = () => (seed = (seed * 1103515245 + 12345) & 0x7fffffff) / 0x7fffffff;
const nm = ['a', 'b', 'c', 'd', 'e'];
function rd() {
  const d = dNew(rnd() < 0.5 ? 'aa' : 'bb');
  for (const n of nm) { if (rnd() < 0.7) d.mv[n] = { v: rnd() < 0.3 ? null : [Math.floor(rnd() * 5), Math.floor(rnd() * 5)], t: Math.floor(rnd() * 6) }; if (rnd() < 0.7) d.z[n] = { v: rnd() < 0.3 ? null : Math.floor(rnd() * 5) / 4, t: Math.floor(rnd() * 6) }; }
  return d;
}
let bad = [];
for (let i = 0; i < 400; i++) {
  const a = rd(), b = rd(), c = rd();
  const ab = dMerge(a, b), ba = dMerge(b, a);
  if (JSON.stringify([sortObj(ab.mv), sortObj(ab.z)]) !== JSON.stringify([sortObj(ba.mv), sortObj(ba.z)])) bad.push('commutative ' + i);
  const l = dMerge(dMerge(a, b), c), r = dMerge(a, dMerge(b, c));
  if (JSON.stringify([sortObj(l.mv), sortObj(l.z)]) !== JSON.stringify([sortObj(r.mv), sortObj(r.z)])) bad.push('associative ' + i);
  const aa = dMerge(a, a);
  if (!dEqual(aa, dMerge(aa, a)) || JSON.stringify([sortObj(aa.mv), sortObj(aa.z)]) !== JSON.stringify([sortObj(a.mv), sortObj(a.z)])) bad.push('idempotent ' + i);
}
return bad;`)
	var bad []string
	if err := json.Unmarshal(out, &bad); err != nil || len(bad) > 0 {
		t.Fatalf("%v %v", err, bad)
	}
}

// two devices: concurrent edits of different maps both survive, the newer edit of one map wins,
// a reset beats older edits but not newer ones, and a device that has seen an edit always stamps after it
func TestSyncTwoDevices(t *testing.T) {
	out := runHeightLib(t, syncWorld+`
const key = dBaseKey(idx);
const phone = dNew(key), laptop = dNew(key);
const P = mkMaps(), L = mkMaps();
// the laptop moves um_fild03, the phone raises cmd_fild01 and moves ra_fild01 meanwhile
by(L, 'um_fild03').dx = 4; dDiff(laptop, idx, mapsToFile(L, idx), dTick(laptop, 1000));
by(P, 'cmd_fild01').dz = 2; by(P, 'ra_fild01').dx = 1; dDiff(phone, idx, mapsToFile(P, idx), dTick(phone, 1001));
const m1 = dMerge(laptop, phone), e1 = dEffective(m1, idx);
// the phone saw the laptop's edit: its next change (clock a little behind) still stamps later
let ph = dMerge(phone, laptop);
const t2 = dTick(ph, 900);                       // behind both clocks
by(P, 'um_fild03').dx = 9; show(P, fileToEdits(dEffective(ph, idx), P, idx)); by(P, 'um_fild03').dx = 9; dDiff(ph, idx, mapsToFile(P, idx), t2);
const m2 = dMerge(laptop, ph);
// the laptop resets, offline; the phone edits afterwards (newer) and before (older)
const lr = JSON.parse(JSON.stringify(m2)); dReset(lr, dTick(lr, 2000));
const old = JSON.parse(JSON.stringify(m2)); old.mv.ra_fild01 = { v: [5, 5], t: 1500 };
const newer = JSON.parse(JSON.stringify(m2)); newer.mv.ve_fild01 = { v: [1, 1], t: 3000 };
const afterReset = dMerge(lr, old), afterNewer = dMerge(lr, newer);
return { e1, um2: dEffective(m2, idx).moves.um_fild03, t2, maxBefore: dMaxT(ph),
  resetCnt: dCount(afterReset, idx).total, resetEff: dEffective(afterReset, idx), newerCnt: dCount(afterNewer, idx), newerEff: dEffective(afterNewer, idx).moves.ve_fild01 };`)
	var r struct {
		E1 struct {
			Moves map[string][2]int
			Z     map[string]float64
		}
		Um2       [2]int
		T2        int
		MaxBefore int
		ResetCnt  int
		ResetEff  struct{ Moves map[string][2]int }
		NewerCnt  struct{ Total int }
		NewerEff  [2]int
	}
	if err := json.Unmarshal(out, &r); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if r.E1.Moves["um_fild03"] != [2]int{105, 206} || r.E1.Moves["ra_fild01"] != [2]int{1, 0} || r.E1.Z["cmd_fild01"] != 2.5 {
		t.Errorf("concurrent edits of different maps did not both survive: %+v", r.E1)
	}
	if r.Um2 != [2]int{110, 206} || r.T2 <= 1001 {
		t.Errorf("the phone's later edit lost to the laptop's older one: %v (stamp %d)", r.Um2, r.T2)
	}
	if r.ResetCnt != 0 || !reflect.DeepEqual(r.ResetEff.Moves, map[string][2]int{"um_fild02": {101, 191}, "um_fild03": {101, 206}, "cmd_fild01": {107, 222}}) {
		t.Errorf("a reset did not win over older edits: %d %v", r.ResetCnt, r.ResetEff.Moves)
	}
	if r.NewerCnt.Total != 1 || r.NewerEff != [2]int{1, 1} {
		t.Errorf("an edit newer than the reset was lost: %+v %v", r.NewerCnt, r.NewerEff)
	}
}

func TestSyncResetToPublished(t *testing.T) {
	out := runHeightLib(t, syncWorld+`
const A = mkMaps(); userEdits(A);
const d = dNew(dBaseKey(idx)); dDiff(d, idx, mapsToFile(A, idx), 10);
const before = dCount(d, idx).total;
const changed = dReset(d, 20), again = dReset(d, 21);
const B = mkMaps(); userEdits(B); show(B, fileToEdits(dEffective(d, idx), B, idx));
return { before, changed, again, after: dCount(d, idx), eff: dEffective(d, idx), base: baseMoves(idx), left: B.filter(m => m.dx || m.dy || m.dz).length, f: mapsToFile(B, idx) };`)
	var r struct {
		Before         int
		Changed, Again bool
		After          struct{ Total int }
		Eff            struct{ Moves map[string][2]int }
		Base           map[string][2]int
		Left           int
		F              struct{ Moves map[string][2]int }
	}
	if err := json.Unmarshal(out, &r); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if r.Before != 6 || !r.Changed || r.Again || r.After.Total != 0 || r.Left != 0 {
		t.Errorf("reset: %+v", r)
	}
	if !reflect.DeepEqual(r.Eff.Moves, r.Base) || !reflect.DeepEqual(r.F.Moves, r.Base) {
		t.Errorf("after the reset the file is not the published one: %v vs %v", r.Eff.Moves, r.Base)
	}
}

// After the edits are exported, applied and republished, the same draft does not move anything twice.
func TestSyncRepublishedDraftIsNotAppliedTwice(t *testing.T) {
	out := runHeightLib(t, syncWorld+`
const A = mkMaps(); userEdits(A);
const f = mapsToFile(A, idx), d = dNew(dBaseKey(idx)); dDiff(d, idx, f, 10);
// the published world after "apply": the file's moves become the layout override (snaps still added on top), heights the z override
const idx2 = JSON.parse(JSON.stringify(idx));
idx2.override = {}; for (const n of Object.keys(f.moves)) idx2.override[n] = [f.moves[n][0], f.moves[n][1]];
for (const n of Object.keys(idx.layout_snaps)) { const o = idx2.override[n] || [0, 0]; idx2.override[n] = [o[0] + idx.layout_snaps[n][0], o[1] + idx.layout_snaps[n][1]]; }
idx2.z_override = f.z;
const B = mkMaps(); show(B, fileToEdits(dEffective(d, idx2), B, idx2));
return { cnt: dCount(d, idx2), same: dBaseKey(idx) === dBaseKey(idx2), left: B.filter(m => m.dx || m.dy || m.dz).length, f2: mapsToFile(B, idx2), f };`)
	var r struct {
		Cnt  struct{ Total int }
		Same bool
		Left int
		F2   struct {
			Moves map[string][2]int
			Z     map[string]float64
		}
		F struct {
			Moves map[string][2]int
			Z     map[string]float64
		}
	}
	if err := json.Unmarshal(out, &r); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if r.Same {
		t.Error("the base key did not change when the published world changed")
	}
	if r.Cnt.Total != 0 || r.Left != 0 {
		t.Errorf("a published draft still counts / moves maps: %+v left %d", r.Cnt, r.Left)
	}
	if !reflect.DeepEqual(r.F2.Moves, r.F.Moves) || !reflect.DeepEqual(r.F2.Z, r.F.Z) {
		t.Errorf("republished world exports differently:\n%v %v\n%v %v", r.F2.Moves, r.F2.Z, r.F.Moves, r.F.Z)
	}
}

func TestSyncSanitize(t *testing.T) {
	out := runHeightLib(t, `
const ok = { v: 1, base: 'ab12', mv: { a: { v: [1, -2], t: 5 }, b: { v: null, t: 6 } }, z: { a: { v: 1.2549, t: 7 } } };
const bad = [null, [], { v: 2 }, { v: 1, base: '', mv: [], z: {} }, { v: 1, base: '', mv: { 'x/y': { v: null, t: 1 } }, z: {} },
  { v: 1, base: '', mv: { a: { v: [1.5, 0], t: 1 } }, z: {} }, { v: 1, base: '', mv: { a: { v: [1, 0], t: -1 } }, z: {} },
  { v: 1, base: '', mv: { a: { v: [1, 0], t: 1.5 } }, z: {} }, { v: 1, base: '', mv: {}, z: { a: { v: 'x', t: 1 } } },
  { v: 1, base: '', mv: {}, z: { a: { v: 99999, t: 1 } } }, { v: 1, base: '', mv: { a: { v: [1e9, 0], t: 1 } }, z: {} }];
const rejected = bad.map(b => { try { dSanitize(b); return false; } catch (e) { return true; } });
const big = { v: 1, base: '', mv: {}, z: {} }; for (let i = 0; i < DRAFT_MAX + 1; i++) big.mv['m' + i] = { v: null, t: 1 };
let bigRejected = false; try { dSanitize(big); } catch (e) { bigRejected = true; }
const c = dSanitize(ok);
return { rejected, bigRejected, z: c.z.a.v, evil: dSanitize({ ...ok, base: '<script>' }).base };`)
	var r struct {
		Rejected    []bool
		BigRejected bool
		Z           float64
		Evil        string
	}
	if err := json.Unmarshal(out, &r); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for i, b := range r.Rejected {
		if !b {
			t.Errorf("bad draft %d was accepted", i)
		}
	}
	if !r.BigRejected || r.Z != 1.25 || r.Evil != "" {
		t.Errorf("sanitize: %+v", r)
	}
}

// edits an older editor build kept as deltas in localStorage move into the draft as absolute values
func TestSyncLegacyEditsMigrate(t *testing.T) {
	out := runHeightLib(t, syncWorld+`
const maps = mkMaps();
const f = legacyToFile([['um_fild03', 3, -2], ['prt_fild10', 5, 0], ['prt_fild10_south', 5, 0]], [['cmd_fild01', 1.25, 0, 0], ['ve_fild01', -2, 0, 0], ['prt_fild10', 0, 5, 0]], maps, idx);
const d = dNew(dBaseKey(idx)); dDiff(d, idx, f, 5);
return { f, cnt: dCount(d, idx) };`)
	var r struct {
		F struct {
			Moves map[string][2]int
			Z     map[string]float64
		}
		Cnt struct{ Moved, Height int }
	}
	if err := json.Unmarshal(out, &r); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if r.F.Moves["um_fild03"] != [2]int{104, 204} || r.F.Moves["prt_fild10"] != [2]int{5, 0} {
		t.Errorf("moves %v", r.F.Moves)
	}
	if _, ok := r.F.Moves["prt_fild10_south"]; ok {
		t.Error("a strip that follows its map was migrated as its own move")
	}
	if r.F.Z["cmd_fild01"] != 1.75 || r.F.Z["ve_fild01"] != -2 || r.Cnt.Moved != 2 || r.Cnt.Height != 2 {
		t.Errorf("heights / counts %v %+v", r.F.Z, r.Cnt)
	}
}
