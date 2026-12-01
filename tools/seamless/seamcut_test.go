package main

import (
	"math"
	"testing"
)

func TestHungarian(t *testing.T) {
	c := [][]float64{{4, 1, 3}, {2, 0, 5}, {3, 2, 2}}
	got := hungarian(c)
	sum := 0.0
	for i, j := range got {
		sum += c[i][j]
	}
	if sum != 5 { // 1 + 2 + 2
		t.Fatalf("assignment %v costs %v, want 5", got, sum)
	}
}

func TestMatchWalls(t *testing.T) {
	as := []cutWall{{10, 12, 20, 5, 1}, {40, 42, 30, 20, -1}}
	bs := []cutWall{{41, 43, 30, 20, -1}}
	pa, pb := matchWalls(as, bs)
	if pa[0] || !pa[1] || !pb[0] {
		t.Fatalf("pairs %v %v", pa, pb)
	}
}

// a terrace that sits on rows past the line on A and before it on B: the
// cut follows the rows where the two maps agree, and keeps pinned columns
func TestCarveFollowsAgreement(t *testing.T) {
	nt, lo, hi := 30, 0, 9
	g := blendSeam{line: 4, t0: 0, t1: nt - 1}
	cg := cutGrid{g: g, lo: lo, hi: hi}
	for k := 0; k < nt; k++ {
		row := make([]float64, hi-lo+1)
		for r := range row {
			want := 2
			if k >= 15 {
				want = 7
			}
			row[r] = 10 * math.Abs(float64(r-want))
		}
		cg.cost = append(cg.cost, row)
	}
	pin := make([]bool, nt)
	pin[0] = true
	cut, cost := cg.carve(pin)
	if cut[0] != 4 {
		t.Fatalf("pinned column moved: %v", cut)
	}
	if cut[10] != 2 || cut[25] != 7 {
		t.Fatalf("cut %v", cut)
	}
	for k := 1; k < nt; k++ {
		if d := cut[k] - cut[k-1]; d < -1 || d > 1 {
			t.Fatalf("cut jumps at %d: %v", k, cut)
		}
	}
	if cost >= cg.total(make4(nt)) {
		t.Fatalf("cut %v not cheaper than the line", cost)
	}
}

func make4(n int) []int {
	v := make([]int, n)
	for i := range v {
		v[i] = 4
	}
	return v
}

// the blend owns by the per-column cut
func TestBlendSeamL(t *testing.T) {
	g := blendSeam{line: 5, t0: 0, t1: 3, cut: map[int]int{0: 5, 1: 6, 2: 7, 3: 6}}
	if g.L(2) != 7 || g.L(-4) != 5 || g.L(9) != 6 {
		t.Fatalf("L %d %d %d", g.L(2), g.L(-4), g.L(9))
	}
	if lo, hi := g.lineRange(); lo != 5 || hi != 7 {
		t.Fatalf("range %d %d", lo, hi)
	}
}

// two fields sharing a lake meet at one level; a city next to them stays put
func TestAlignWaterSolve(t *testing.T) {
	lv := func(v float64) *float64 { return &v }
	mk := func(n, class string, level float64) *MapInfo {
		m := &MapInfo{Name: n, Class: class, W: 20, H: 20, WaterLevel: lv(level)}
		m.Height = make([]float32, 400)
		m.Walk = make([]byte, 400)
		m.Water = make([]byte, 400)
		for i := range m.Water {
			m.Water[i] = 1
		}
		return m
	}
	w := &World{Maps: map[string]*MapInfo{"a": mk("a", "field", -2), "b": mk("b", "field", -5), "c": mk("c", "town", -1)},
		Pos: map[string]Pt{"a": {0, 0}, "b": {10, 0}, "c": {20, 0}}}
	z := map[string]float64{"a": 0, "b": 0, "c": 0}
	pairs := map[[2]string]bool{pairKey("a", "b"): true, pairKey("b", "c"): true}
	r := alignWater(w, z, pairs, nil)
	if z["c"] != 0 {
		t.Fatalf("city moved: %v", z)
	}
	if d := math.Abs((z["a"] - 2) - (z["b"] - 5)); d > 0.01 {
		t.Fatalf("a/b levels differ by %.3f: %v", d, z)
	}
	if d := math.Abs((z["b"] - 5) - (z["c"] - 1)); d > 0.01 {
		t.Fatalf("b/c levels differ by %.3f: %v", d, z)
	}
	if r.MaxLeft > 0.01 || len(r.Offsets) != 2 {
		t.Fatalf("report %+v", r)
	}
}

// t472u: neighbouring maps that both have a water plane, but do not share
// wet cells in the overlap, still equalise; the city stays put.
func TestAlignWaterPlanes(t *testing.T) {
	lv := func(v float64) *float64 { return &v }
	mk := func(n, class string, level, ground float64) *MapInfo {
		m := &MapInfo{Name: n, Class: class, W: 20, H: 20, WaterLevel: lv(level)}
		m.Height = make([]float32, 400)
		m.Walk = make([]byte, 400)
		for i := range m.Height {
			m.Height[i] = float32(ground)
			m.Walk[i] = 1
		}
		return m
	}
	// ground above the water plane: no wet overlap, but both have a plane
	w := &World{Maps: map[string]*MapInfo{
		"mjol": mk("mjol", "field", -20, 0),
		"gef":  mk("gef", "field", -9, 0),
		"town": mk("town", "town", -4, 0),
	}, Pos: map[string]Pt{"mjol": {0, 0}, "gef": {10, 0}, "town": {20, 0}}}
	z := map[string]float64{"mjol": 0, "gef": 0, "town": 0}
	pairs := map[[2]string]bool{pairKey("mjol", "gef"): true, pairKey("gef", "town"): true}
	r := alignWater(w, z, pairs, nil)
	if z["town"] != 0 {
		t.Fatalf("city moved: %v", z)
	}
	lm, _ := waterLevel(w, z, "mjol")
	lg, _ := waterLevel(w, z, "gef")
	if d := math.Abs(lm - lg); d > 0.05 {
		t.Fatalf("planes still differ by %.3f (mjol %v gef %v z %v)", d, lm, lg, z)
	}
	if r.Offsets["mjol"] == 0 && r.Offsets["gef"] == 0 {
		t.Fatalf("neither map moved: %+v", r)
	}
}

// t472u: adjacency comes from the layout even when the pair was not in
// the carve-region list (mjolnir_01 touches gef_fild04).
func TestAlignWaterLayoutNeighbors(t *testing.T) {
	lv := func(v float64) *float64 { return &v }
	mk := func(n string, level float64) *MapInfo {
		m := &MapInfo{Name: n, Class: "field", W: 20, H: 20, WaterLevel: lv(level)}
		m.Height = make([]float32, 400)
		m.Walk = make([]byte, 400)
		for i := range m.Height {
			m.Height[i] = 0
			m.Walk[i] = 1
		}
		return m
	}
	w := &World{Maps: map[string]*MapInfo{"mjolnir_01": mk("mjolnir_01", -20), "gef_fild04": mk("gef_fild04", -9)},
		Pos: map[string]Pt{"mjolnir_01": {0, 0}, "gef_fild04": {10, 0}}}
	z := map[string]float64{"mjolnir_01": 0, "gef_fild04": 0}
	r := alignWater(w, z, nil, nil)
	lm, _ := waterLevel(w, z, "mjolnir_01")
	lg, _ := waterLevel(w, z, "gef_fild04")
	if d := math.Abs(lm - lg); d > 0.05 {
		t.Fatalf("layout neighbours still differ by %.3f (mjol %v gef %v left %.2f)", d, lm, lg, r.MaxPlane)
	}
}

// A chain of fields next to two cities attaches to the city whose water
// is closer to the chain's median, so Mjolnir meets Geffen rather than a
// side-touching range at a different level.
func TestAlignWaterClosestCity(t *testing.T) {
	lv := func(v float64) *float64 { return &v }
	mk := func(n, class string, level, ground float64) *MapInfo {
		m := &MapInfo{Name: n, Class: class, W: 20, H: 20, WaterLevel: lv(level)}
		m.Height = make([]float32, 400)
		m.Walk = make([]byte, 400)
		for i := range m.Height {
			m.Height[i] = float32(ground)
			m.Walk[i] = 1
		}
		return m
	}
	w := &World{Maps: map[string]*MapInfo{
		"geffen":     mk("geffen", "town", -10.6, 0),
		"mjolnir_01": mk("mjolnir_01", "field", -20, 0),
		"mjolnir_02": mk("mjolnir_02", "field", -20, 0),
		"ein_fild09": mk("ein_fild09", "field", -7.3, 0),
		"einbech":    mk("einbech", "town", -7.3, 0),
	}, Pos: map[string]Pt{
		"geffen": {0, 0}, "mjolnir_01": {10, 0}, "mjolnir_02": {20, 0},
		"ein_fild09": {30, 0}, "einbech": {40, 0},
	}}
	z := map[string]float64{"geffen": 0, "mjolnir_01": 0, "mjolnir_02": 0, "ein_fild09": 0, "einbech": 0}
	alignWater(w, z, nil, nil)
	if z["geffen"] != 0 || z["einbech"] != 0 {
		t.Fatalf("city moved: %v", z)
	}
	lg, _ := waterLevel(w, z, "geffen")
	l1, _ := waterLevel(w, z, "mjolnir_01")
	l2, _ := waterLevel(w, z, "mjolnir_02")
	if math.Abs(l1-lg) > 0.05 || math.Abs(l2-lg) > 0.05 {
		t.Fatalf("mjolnir attached to the wrong city: gef %.3f mjol %.3f,%.3f einbech z %v", lg, l1, l2, z)
	}
}
