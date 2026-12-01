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
