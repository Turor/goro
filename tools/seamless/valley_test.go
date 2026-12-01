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
	smoothCitySlope   = 3.5 // a city seam: the city's own slope at the cut is kept (t455u)
	smoothCityKink    = 2.0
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
		Entries      []PlanResult       `json:"entries"`
		VoidsBefore  *VoidStats         `json:"voids_before"`
		VoidsAfter   *VoidStats         `json:"voids_after"`
		Cliffs       *CliffReport       `json:"cliffs"`
		Vanilla      []VanillaCheck     `json:"vanilla"`
		Corridors    *CorridorReport    `json:"corridors"`
		SeamCuts     *SeamCutReport     `json:"seam_cuts"`
		WaterAlign   *WaterAlign        `json:"water_align"`
		ValleyCliffs *ValleyCliffReport `json:"valley_cliffs"`
		Cities       []CityCheck        `json:"cities_changed"`
		CityMaps     []string           `json:"cities"`
	}
	if err := json.Unmarshal(raw, &rep); err != nil {
		t.Fatal(err)
	}
	cityClass := map[string]bool{}
	for _, n := range rep.CityMaps {
		cityClass[n] = true
	}
	// t409u: no black voids between placed zones
	if rep.VoidsBefore == nil || rep.VoidsAfter == nil {
		t.Fatal("plan has no void fill")
	}
	t.Logf("voids: %d cells (%d holes, %d gaps) -> %d after %d patches", rep.VoidsBefore.Cells, rep.VoidsBefore.HoleCells, rep.VoidsBefore.GapCells, rep.VoidsAfter.Cells, rep.VoidsBefore.Patches)
	if rep.VoidsAfter.Cells != 0 {
		t.Errorf("%d void cells left between zones", rep.VoidsAfter.Cells)
	}
	walls := map[string]int{}
	for _, e := range rep.Entries {
		for _, w := range e.Walls {
			walls[w.Map] = w.Models
			t.Logf("%s %s: %d wall models removed, %d cells opened, step %.2f -> %.2f", e.ID, w.Map, w.Models, w.Opened, w.Before, w.After)
			if w.After > 1.5 {
				t.Errorf("%s %s: wall band step %.2f", e.ID, w.Map, w.After)
			}
		}
	}
	for _, n := range []string{"gef_fild00", "gef_fild04", "gef_fild07"} {
		if walls[n] == 0 {
			t.Errorf("no city wall removed from %s", n)
		}
	}
	// t485u: pay_fild12 (the t410u lake), pay_fild13/14 and moc_fild24 are
	// gone: Payon, pay_fild08/09 and moc_fild03 grow over those gaps instead
	for _, e := range rep.Entries {
		for _, nm := range e.NewMaps {
			switch nm.Name {
			case "pay_fild12", "pay_fild13", "pay_fild14", "moc_fild24":
				t.Errorf("%s: %s is still a separate map", e.ID, nm.Name)
			case "payon_south", "pay_fild08_south", "pay_fild09_south", "moc_fild03_east":
				if nm.Extension == nil {
					t.Errorf("%s: %s is not reported as an extension", e.ID, nm.Name)
				}
			}
		}
	}
	joins := map[string]bool{}
	n := 0
	for _, e := range rep.Entries {
		if e.Region == nil {
			continue
		}
		for _, p := range e.Region.Paths {
			n++
			joins[p.Join] = p.Found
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
			slope, kink := smoothMaxSlope, smoothMaxKink
			if cityClass[sm.A] || cityClass[sm.B] {
				// t455u: the city side keeps its own slope at the cut, so
				// only the field bends to meet it
				slope, kink = smoothCitySlope, smoothCityKink
			}
			if a.MaxStep > smoothMaxStep || a.WalkStep > smoothMaxWalkStep || a.MaxSlope > slope || a.MaxKink > kink {
				t.Errorf("%s: seam %s/%s not smooth: %+v", e.ID, sm.A, sm.B, a)
			}
		}
	}
	if n == 0 {
		t.Fatal("no carve_region joins checked")
	}
	// the Geffen joins of t409u, 103 and 104 among them
	for _, j := range []string{"pay_fild01 - payon_south - payon", "gef_fild05 - gef_fild07", "gef_fild06 - gef_fild08", "gef_fild00 - geffen", "gef_fild04 - geffen", "gef_fild07 - geffen"} {
		if f, ok := joins[j]; !ok || !f {
			t.Errorf("Geffen join %s: checked %v walkable %v", j, ok, f)
		}
	}
	// t447u: gef_fild13 is back as shipped; only its seam strip changes.
	// t485u: it hangs off gef_fild08's south exit and gef_fild07 reaches it
	// by the old portal again, so a crossing (when the layout has one) is
	// from gef_fild07 or gef_fild08, and its castle portals walk from there
	var g13 *VanillaCheck
	for i := range rep.Vanilla {
		if rep.Vanilla[i].Map == "gef_fild13" {
			g13 = &rep.Vanilla[i]
		}
	}
	if g13 == nil {
		t.Fatal("gef_fild13 is not in the plan as a vanilla map")
	}
	t.Logf("gef_fild13: %d cells changed, deepest %d cells in, crossings %v", g13.Changed, g13.MaxDepth, g13.Neighbour)
	if g13.MaxDepth > 40 {
		t.Errorf("gef_fild13 changed %d cells in from its edge (only the seam strip may change)", g13.MaxDepth)
	}
	for _, n := range g13.Neighbour {
		if n != "gef_fild07" && n != "gef_fild08" {
			t.Errorf("gef_fild13 crossings %v, want gef_fild07 or gef_fild08", g13.Neighbour)
		}
	}
	castles := map[string]int{}
	for _, pc := range g13.Portals {
		for _, c := range []string{"gefg_cas01", "gefg_cas02", "gefg_cas03", "gefg_cas04", "gefg_cas05"} {
			if strings.Contains(pc.Join, "(to "+c+")") {
				castles[c]++
				if !pc.Found || pc.MaxStep > pathMaxStep {
					t.Errorf("%s: A* %v, steepest %.2f", pc.Join, pc.Found, pc.MaxStep)
				}
			}
		}
	}
	for c, n := range map[string]int{"gefg_cas01": 2, "gefg_cas02": 1, "gefg_cas03": 4, "gefg_cas04": 1, "gefg_cas05": 2} {
		if len(g13.Neighbour) > 0 && castles[c] != n {
			t.Errorf("%s: %d portals checked on gef_fild13, want %d", c, castles[c], n)
		}
	}
	// t427u: the cliffs at seams 187 (pay_fild03 / pay_fild07) and 185
	// (pay_fild02 / pay_fild03) are joined, by side and tier, and continuous
	if rep.Cliffs == nil {
		t.Fatal("plan has no cliff matching")
	}
	t.Logf("cliffs: %s", rep.Cliffs.summary())
	if rep.Cliffs.Pairs == 0 || float64(rep.Cliffs.Continuous) < 0.85*float64(rep.Cliffs.Pairs) {
		t.Errorf("cliffs: %d of %d pairs continuous", rep.Cliffs.Continuous, rep.Cliffs.Pairs)
	}
	want := map[string]map[string]int{ // seam -> side -> least pairs
		"pay_fild03 / pay_fild07": {"low": 1, "high": 1},
		"pay_fild02 / pay_fild03": {"low": 1, "high": 2},
	}
	for _, cs := range rep.Cliffs.Results {
		w, ok := want[cs.A+" / "+cs.B]
		if !ok {
			continue
		}
		delete(want, cs.A+" / "+cs.B)
		got := map[string]int{}
		for _, p := range cs.Pairs {
			got[p.Side]++
			t.Logf("%s %s tier %d: %s %d..%d -> %d..%d, relief %.2f (ends %.2f), step %.2f", cs.Seam, p.Side, p.Tier, p.A.Kind, p.A.T0, p.A.T1, p.B.T0, p.B.T1, p.MinRise, p.EndRise, p.MaxStep)
			if !p.Ok {
				t.Errorf("%s %s tier %d: not continuous (relief %.2f of %.2f, step %.2f)", cs.Seam, p.Side, p.Tier, p.MinRise, p.EndRise, p.MaxStep)
			}
		}
		for side, n := range w {
			if got[side] < n {
				t.Errorf("%s: %d %s-side pairs, want %d", cs.Seam, got[side], side, n)
			}
		}
		if cs.Reverted || !cs.After.Found || cs.After.MaxStep > pathMaxStep {
			t.Errorf("%s: walk after the join %+v (put back %v)", cs.Seam, cs.After, cs.Reverted)
		}
	}
	for s := range want {
		t.Errorf("%s: no cliff result", s)
	}
	// t448u: every crossing at least max(6, min floor gap) wide, unless a
	// city side holds it narrow, the opening was put back, or the crossing
	// has no A* path between its arrivals in the first place
	if rep.Corridors == nil {
		t.Fatal("plan has no crossing widths")
	}
	t.Logf("corridors: %s", rep.Corridors.summary())
	for _, cs := range rep.Corridors.Results {
		if cs.After+corrTol < float64(cs.Want) && cs.Skip == "" && cs.Cells == 0 {
			t.Errorf("%s: %.2f wide, want %d, and nothing was opened", cs.Seam, cs.After, cs.Want)
		}
		if cs.PathBefore.Found && (!cs.Path.Found || cs.Path.MaxStep > math.Max(cs.PathBefore.MaxStep, corrStep)+0.01) {
			t.Errorf("%s: widening broke the walk %+v", cs.Seam, cs.Path)
		}
	}
	for _, s := range []string{"pay_fild02 / pay_fild03", "pay_fild03 / pay_fild07"} {
		found := false
		for _, cs := range rep.Corridors.Results {
			if cs.Seam == s {
				found = true
				if cs.After+corrTol < float64(cs.Want) {
					t.Errorf("%s: %.2f wide, want %d", s, cs.After, cs.Want)
				}
			}
		}
		if !found {
			t.Errorf("%s: no crossing width result", s)
		}
	}
	// t450u/t453u: seams take a correspondence cut where it is better;
	// cities keep the straight line and water never gets worse
	if sc := rep.SeamCuts; sc == nil || sc.Adopted == 0 {
		t.Errorf("no seam cut adopted: %+v", sc)
	} else {
		t.Logf("seam cuts: %s", sc.summary())
		if sc.MismatchC > sc.MismatchS {
			t.Errorf("seam cuts raise water level mismatches %d -> %d", sc.MismatchS, sc.MismatchC)
		}
		for _, r := range sc.Results {
			if r.Adopted && (cityClass[r.A] || cityClass[r.B]) {
				t.Errorf("city seam %s/%s cut off its line", r.A, r.B)
			}
			if r.Adopted && r.Water != nil && 10*r.Water.MismatchC+r.Water.ShoreC+r.Water.FloodC > 10*r.Water.MismatchS+r.Water.ShoreS+r.Water.FloodS {
				t.Errorf("seam %s/%s: cut has more water mismatch than the line: %+v", r.A, r.B, *r.Water)
			}
		}
	}
	// t465u: maps sharing water meet at one level; cities never move
	if wa := rep.WaterAlign; wa == nil || len(wa.Edges) == 0 {
		t.Errorf("no water alignment: %+v", wa)
	} else {
		t.Logf("water align: %s", wa.summary())
		if wa.MaxLeft > 0.05 {
			t.Errorf("water levels still differ by %.2f", wa.MaxLeft)
		}
		for n := range wa.Offsets {
			if cityClass[n] || n == "gef_fild13" {
				t.Errorf("fixed map %s moved by %.2f", n, wa.Offsets[n])
			}
		}
		for _, want := range []string{"gef_fild07", "gef_fild05", "gef_fild04"} {
			if _, ok := wa.Offsets[want]; !ok {
				t.Errorf("Geffen river map %s not aligned", want)
			}
		}
		if sc := rep.SeamCuts; sc != nil && sc.MismatchC != 0 {
			t.Errorf("water level mismatch columns left after alignment: %d", sc.MismatchC)
		}
	}
	// t469u / t470u: generated valleys with walled entrances are joined
	if vc := rep.ValleyCliffs; vc == nil {
		t.Error("no valley cliff pass")
	} else {
		t.Logf("valley cliffs: %s", vc.summary())
		for _, z := range vc.Zones {
			t.Logf("  %s [%s] before=%s after=%s", z.Map, z.Kind, z.Before, z.After)
			if z.Kind == "valley" && strings.HasPrefix(z.Before, "violation") && !strings.HasPrefix(z.After, "fixed") && !strings.HasPrefix(z.After, "already") {
				t.Errorf("%s still open: %s", z.Map, z.After)
			}
		}
	}
	for _, e := range rep.Entries {
		if e.ID == "P60" && e.Status != "ok" {
			t.Errorf("P60 walled join: %s %s", e.Status, e.Detail)
		}
	}
	// t455u: the seam passes never edit a city; only explicit entries
	// (P39 Payon roads, P41 Geffen walls and paths, P42-P44 Aldebaran) may
	// (t485u: P66 raises Izlude's land to prt_fild08's bridge deck)
	cityOK := map[string]bool{"payon": true, "pay_arche": true, "geffen": true, "aldebaran": true, "izlude": true}
	for _, cc := range rep.Cities {
		if !cityOK[cc.Map] {
			t.Errorf("city %s changed: %+v", cc.Map, cc)
		}
	}
	// t449u/t454u: moc_fild12 starts at Morroc's south edge, ends with its
	// south cliffs on moc_fild18's lower tier, and no longer climbs south
	var rg *RegradeResult
	for _, e := range rep.Entries {
		if e.ID == "P62" {
			b, _ := json.Marshal(e.Feature)
			rg = &RegradeResult{}
			_ = json.Unmarshal(b, rg)
		}
	}
	if rg == nil || rg.Skip != "" {
		t.Fatalf("P62 regrade missing: %+v", rg)
	}
	t.Logf("P62: %+v", *rg)
	if math.Abs(rg.CliffAfter-rg.SouthTier) > 0.5 || rg.ClimbAfter > 1 || rg.ClimbBefore < 20 {
		t.Errorf("moc_fild12 regrade: %+v", *rg)
	}
}
