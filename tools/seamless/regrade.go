package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
)

// dumpMaps writes heights, walk and placement of the named maps (debug,
// SEAMLESS_DUMP=a,b,c:file.json).
func dumpMaps(w *World, z map[string]float64) {
	spec := os.Getenv("SEAMLESS_DUMP")
	if spec == "" {
		return
	}
	names, file, _ := strings.Cut(spec, ":")
	type dm struct {
		X, Y, W, H int
		Z          float64
		Class      string
		Height     []float32
		Walk       []byte
		Water      []byte
	}
	out := map[string]dm{}
	for _, n := range strings.Split(names, ",") {
		m, ok := w.Maps[n]
		if !ok {
			continue
		}
		p := w.Pos[n]
		out[n] = dm{p.X, p.Y, m.W, m.H, z[n], m.Class, m.Height, m.Walk, m.Water}
	}
	b, _ := json.Marshal(out)
	_ = os.WriteFile(file, b, 0o644)
}

// Regrade (t449u, t454u): a field that climbs toward one neighbour is
// re-graded row by row between two height constraints. The north end
// starts at the north neighbour's edge height (a city's edge is fixed,
// t455u: only the regraded field moves); at the south end the field's
// cliffs meet the south neighbour's chosen cliff tier. Each row gets one
// height shift, so every row keeps its own shape across the map: the
// field's floor (walkable median per row, smoothed) is moved onto a straight
// line between the two ends, which removes the climb and keeps everything
// built on the floor (cliffs, dunes, models) the same height above it.

// RegradeSpec is the regrade entry's options.
type RegradeSpec struct {
	North     string `yaml:"north"`      // map whose south edge the field's north edge starts at
	South     string `yaml:"south"`      // map whose north cliffs the field's south cliffs meet
	SouthTier string `yaml:"south_tier"` // lower or upper cliff tier of the south map
}

// RegradeResult is what a regrade did.
type RegradeResult struct {
	Map         string  `json:"map"`
	NorthEdge   float64 `json:"north_edge"`   // north neighbour's edge floor (world)
	NorthBefore float64 `json:"north_before"` // field floor at the north seam line, before
	SouthTier   float64 `json:"south_tier"`   // south neighbour's cliff tier top (world)
	SouthFloor  float64 `json:"south_floor"`  // south neighbour's floor at the seam
	CliffBefore float64 `json:"south_cliffs_before"`
	CliffAfter  float64 `json:"south_cliffs_after"`
	ClimbBefore float64 `json:"climb_before"` // floor rise from the north seam line to the south one
	ClimbAfter  float64 `json:"climb_after"`
	Grade       float64 `json:"grade_after"` // floor rise per row toward the south, after (negative: down)
	MaxShift    float64 `json:"max_shift"`
	Rows        int     `json:"rows"`
	Skip        string  `json:"skip,omitempty"`
}

// rowFloor is each row's walkable median height (world), smoothed over
// win rows; rows with too few walkable cells take their neighbours'.
func rowFloor(m *MapInfo, z float64, win int) []float64 {
	raw := make([]float64, m.H)
	ok := make([]bool, m.H)
	for y := 0; y < m.H; y++ {
		var v []float64
		for x := 0; x < m.W; x++ {
			if i := y*m.W + x; m.Walk[i] != 0 && !isWater(m, i) {
				v = append(v, float64(m.Height[i])+z)
			}
		}
		if len(v) >= max(8, m.W/20) {
			raw[y], ok[y] = median(v), true
		}
	}
	out := make([]float64, m.H)
	for y := range out {
		var v []float64
		for d := -win; d <= win; d++ {
			if k := y + d; k >= 0 && k < m.H && ok[k] {
				v = append(v, raw[k])
			}
		}
		if len(v) == 0 {
			for d := 1; d < m.H && len(v) == 0; d++ {
				for _, k := range []int{y - d, y + d} {
					if k >= 0 && k < m.H && ok[k] {
						v = append(v, raw[k])
					}
				}
			}
		}
		out[y] = median(v)
	}
	return out
}

// tierTops clusters the blocked heights above the floor in a band into two
// tiers (1-D two-means) and returns their centres, lower first.
func tierTops(v []float64, floor float64) (float64, float64) {
	var up []float64
	for _, h := range v {
		if h > floor+1 {
			up = append(up, h)
		}
	}
	if len(up) == 0 {
		return floor, floor
	}
	sort.Float64s(up)
	lo, hi := up[len(up)/4], up[len(up)*3/4]
	for it := 0; it < 20; it++ {
		var a, b []float64
		for _, h := range up {
			if math.Abs(h-lo) <= math.Abs(h-hi) {
				a = append(a, h)
			} else {
				b = append(b, h)
			}
		}
		if len(a) > 0 {
			lo = median(a)
		}
		if len(b) > 0 {
			hi = median(b)
		}
	}
	return lo, hi
}

// applyRegrades runs the regrade entries on the placed world (heights in
// world units, z the baseline).
func applyRegrades(p *PlanFile, res []PlanResult, w *World, z map[string]float64) {
	for i, e := range p.Entries {
		if e.Type != "regrade" || e.Regrade == nil || len(e.Maps) != 1 {
			continue
		}
		rr := regrade(w, z, e.Maps[0], *e.Regrade)
		res[i].Feature = rr
		if rr.Skip != "" {
			res[i].Status, res[i].Detail = "unresolved", rr.Skip
			continue
		}
		res[i].Detail = fmt.Sprintf("%s floor %.2f -> %.2f at the %s seam (its edge %.2f); south cliffs %.2f -> %.2f against %s's %s tier %.2f; climb toward the south %.2f -> %.2f (%.3f per row), largest row shift %.2f",
			rr.Map, rr.NorthBefore, rr.NorthEdge, e.Regrade.North, rr.NorthEdge, rr.CliffBefore, rr.CliffAfter, e.Regrade.South, e.Regrade.SouthTier, rr.SouthTier, rr.ClimbBefore, rr.ClimbAfter, rr.Grade, rr.MaxShift)
		fmt.Println(e.ID + ": " + res[i].Detail)
	}
}

func regrade(w *World, z map[string]float64, n string, sp RegradeSpec) RegradeResult {
	r := RegradeResult{Map: n}
	m := w.Maps[n]
	if m == nil || fixedTerrain(m) {
		r.Skip = n + " is not a field that may be regraded"
		return r
	}
	gn, okN := pairSeam(w, n, sp.North)
	gs, okS := pairSeam(w, n, sp.South)
	if !okN || !okS || gn.crossX || gs.crossX {
		r.Skip = "regrade needs a north and a south neighbour overlapping " + n
		return r
	}
	pos := w.Pos[n]
	// local rows of the two seam lines (world y grows to the north)
	yN := gn.line - pos.Y
	yS := gs.line - pos.Y
	if yN <= yS {
		r.Skip = sp.North + " is not north of " + sp.South
		return r
	}
	floor := rowFloor(m, z[n], 12)
	// north: the neighbour's edge floor along the seam line (its own cells)
	var ne []float64
	var neAll []float64
	for t := gn.t0; t <= gn.t1; t++ {
		for s := gn.s0; s <= gn.s0+8; s++ { // the north map's south edge rows
			if h, ok := gn.h(w, z, sp.North, s, t); ok {
				neAll = append(neAll, h)
				if gn.walk(w, sp.North, s, t) {
					ne = append(ne, h)
				}
			}
		}
	}
	if len(ne) < 8 {
		ne = neAll
	}
	r.NorthEdge = round2(median(ne))
	r.NorthBefore = round2(floor[clampI(yN, 0, m.H-1)])
	// south: the neighbour's cliff tiers in its north edge band, and the
	// field's own cliff tops in its south edge band
	var sb, sf, fb []float64
	for t := gs.t0; t <= gs.t1; t++ {
		for s := gs.s0; s <= gs.s1; s++ {
			if h, ok := gs.h(w, z, sp.South, s, t); ok {
				if gs.walk(w, sp.South, s, t) {
					sf = append(sf, h)
				} else {
					sb = append(sb, h)
				}
			}
			if h, ok := gs.h(w, z, n, s, t); ok && !gs.walk(w, n, s, t) {
				fb = append(fb, h)
			}
		}
	}
	r.SouthFloor = round2(median(sf))
	lo, hi := tierTops(sb, r.SouthFloor)
	r.SouthTier = round2(lo)
	if sp.SouthTier == "upper" {
		r.SouthTier = round2(hi)
	}
	fFloor := floor[clampI(yS, 0, m.H-1)]
	fl, fh := tierTops(fb, fFloor)
	cliff := fh // the field's south cliffs: its tallest tier at the seam
	if len(fb) == 0 {
		cliff = fl
	}
	r.CliffBefore = round2(cliff)
	dS := r.SouthTier - cliff // shift of the south seam row
	dN := r.NorthEdge - floor[clampI(yN, 0, m.H-1)]
	// the floor after runs straight from the north edge to the south seam
	tN := r.NorthEdge
	tS := fFloor + dS
	r.ClimbBefore = round2(fFloor - floor[clampI(yN, 0, m.H-1)])
	r.ClimbAfter = round2(tS - tN)
	r.Grade = math.Round((tS-tN)/float64(yN-yS)*1000) / 1000
	_ = dN
	for y := 0; y < m.H; y++ {
		f := float64(y-yS) / float64(yN-yS)
		f = math.Max(0, math.Min(1, f))
		target := tS + f*(tN-tS)
		var d float64
		switch {
		case y >= yN:
			d = tN - floor[clampI(yN, 0, m.H-1)]
		case y <= yS:
			d = tS - fFloor
		default:
			d = target - floor[y]
		}
		r.MaxShift = math.Max(r.MaxShift, round2(math.Abs(d)))
		for x := 0; x < m.W; x++ {
			m.Height[y*m.W+x] += float32(d)
		}
		r.Rows++
	}
	r.CliffAfter = round2(cliff + dS)
	return r
}

func clampI(v, lo, hi int) int { return max(lo, min(hi, v)) }
