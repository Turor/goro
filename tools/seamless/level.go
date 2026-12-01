package main

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// Level entries (t485u) re-seat one map's ground against named neighbours:
//
//   - floor: every walkable cell goes to one level, the median of the
//     neighbours' facing seam floors (mjolnir_10). Blocked relief keeps its
//     height above the old floor, so hills stay hills and the terraces the
//     floor used to climb through are gone.
//   - offset: the whole map moves by one offset so its facing seam floors
//     meet the neighbours' (prt_fild03 onto prt_fild02 and prt_monk). A map
//     with a water plane keeps the plane (it belongs to a shared water body)
//     and only its land moves, fading to nothing at the waterline.
//   - land: the land a map's crossing to Match[0] stands on is raised so the
//     two decks meet at that crossing (Izlude's bridge onto prt_fild08's);
//     the water plane and everything under it stay where they are, the raise
//     fades to nothing at the waterline, and islands that do not touch that
//     land keep their height just above the water.
type LevelSpec struct {
	Mode  string   `yaml:"mode"`
	Match []string `yaml:"match"`
}

// LevelResult is what a level entry did.
type LevelResult struct {
	Map      string             `json:"map"`
	Mode     string             `json:"mode"`
	Target   float64            `json:"target"`         // world floor (floor/offset) or deck (land)
	Before   float64            `json:"before"`         // own floor or deck before (world)
	Seams    map[string]float64 `json:"neighbour_seam"` // facing seam floor of each match map (world)
	Steps    map[string]float64 `json:"seam_step_before"`
	After    map[string]float64 `json:"seam_step_after"`
	Cells    int                `json:"cells"`
	MaxShift float64            `json:"max_shift"`
	Spread   [2]float64         `json:"walk_p5_p95_after"`
	Islands  int                `json:"islands_kept,omitempty"`
	Wet      bool               `json:"wet,omitempty"` // offset moved the land of a map with a water plane, not the plane
	Skip     string             `json:"skip,omitempty"`
}

// seamFloors is the median walkable (dry) world height on a's drawn edge
// facing b and on b's facing edge, over the part of the edge they share.
// levelSeam is where a meets b: horiz (an east-west seam), a's drawn edge
// line (world x for horiz, y otherwise), the step from that edge into a,
// b's edge line, and the world span along the seam they share.
type levelSeam struct {
	horiz        bool
	edgeA, edgeB int
	dir          int // into a; into b is -dir
	lo, hi       int
}

func seamOf(w *World, a, b string) (levelSeam, bool) {
	pa, okA := w.Pos[a]
	pb, okB := w.Pos[b]
	if w.Maps[a] == nil || w.Maps[b] == nil || !okA || !okB {
		return levelSeam{}, false
	}
	da, db := w.Drawn[a], w.Drawn[b]
	ra := Rect{pa.X + da.West, pa.Y + da.South, pa.X + da.East, pa.Y + da.North}
	rb := Rect{pb.X + db.West, pb.Y + db.South, pb.X + db.East, pb.Y + db.North}
	gx := max(rb.X0-ra.X1, ra.X0-rb.X1)
	gy := max(rb.Y0-ra.Y1, ra.Y0-rb.Y1)
	var e levelSeam
	e.horiz = gx >= gy
	if e.horiz {
		e.lo, e.hi = max(ra.Y0, rb.Y0), min(ra.Y1, rb.Y1)
		e.edgeA, e.edgeB, e.dir = ra.X1, rb.X0, -1 // a west of b
		if ra.X0+ra.X1 > rb.X0+rb.X1 {
			e.edgeA, e.edgeB, e.dir = ra.X0, rb.X1, 1
		}
	} else {
		e.lo, e.hi = max(ra.X0, rb.X0), min(ra.X1, rb.X1)
		e.edgeA, e.edgeB, e.dir = ra.Y1, rb.Y0, -1 // a south of b
		if ra.Y0+ra.Y1 > rb.Y0+rb.Y1 {
			e.edgeA, e.edgeB, e.dir = ra.Y0, rb.Y1, 1
		}
	}
	return e, e.hi > e.lo
}

// cell is the world cell d steps into a (or into b with -dir) at t along the seam.
func (e levelSeam) cell(edge, dir, t, d int) (int, int) {
	if e.horiz {
		return edge + dir*d, t
	}
	return t, edge + dir*d
}

// seamFloors is the median walkable (dry) world height on a's drawn edge
// facing b and on b's facing edge, over the part of the edge they share:
// per line across the seam, the first walkable dry cell within 24 of the
// drawn edge (border hills often keep the floor a few cells back).
func seamFloors(w *World, z map[string]float64, a, b string) (float64, float64, int, bool) {
	e, ok := seamOf(w, a, b)
	ma, mb := w.Maps[a], w.Maps[b]
	if !ok || ma.Walk == nil || mb.Walk == nil {
		return 0, 0, 0, false
	}
	pa, pb := w.Pos[a], w.Pos[b]
	take := func(m *MapInfo, p Pt, zz float64, edge, dir, t int, out *[]float64) {
		for d := 0; d < 24; d++ {
			wx, wy := e.cell(edge, dir, t, d)
			x, y := wx-p.X, wy-p.Y
			if x < 0 || y < 0 || x >= m.W || y >= m.H {
				return
			}
			if i := y*m.W + x; m.Walk[i] != 0 && !isWater(m, i) && !m.Hidden[i] {
				*out = append(*out, zz+float64(m.Height[i]))
				return
			}
		}
	}
	var ha, hb []float64
	for t := e.lo; t <= e.hi; t++ {
		take(ma, pa, z[a], e.edgeA, e.dir, t, &ha)
		take(mb, pb, z[b], e.edgeB, -e.dir, t, &hb)
	}
	if len(ha) < 6 || len(hb) < 6 {
		return 0, 0, min(len(ha), len(hb)), false
	}
	return median(ha), median(hb), min(len(ha), len(hb)), true
}

// rampToSeam fades a's walkable floor from its level to b's seam floor over
// fade cells, counted from each line's first walkable cell at the seam they
// share, so a levelled map meets each neighbour without a step.
func rampToSeam(w *World, z map[string]float64, a, b string, fade int) int {
	e, ok := seamOf(w, a, b)
	if !ok {
		return 0
	}
	_, hb, _, ok := seamFloors(w, z, a, b)
	if !ok {
		return 0
	}
	m, p := w.Maps[a], w.Pos[a]
	n := 0
	at := func(t, d int) (int, bool) {
		wx, wy := e.cell(e.edgeA, e.dir, t, d)
		x, y := wx-p.X, wy-p.Y
		if x < 0 || y < 0 || x >= m.W || y >= m.H {
			return 0, false
		}
		i := y*m.W + x
		return i, m.Walk[i] != 0 && !isWater(m, i)
	}
	for t := e.lo; t <= e.hi; t++ {
		// the fade starts at the line's first walkable cell (the one
		// seamFloors reads), which border hills can keep well back
		d0 := -1
		for d := 0; d < 24 && d0 < 0; d++ {
			if _, ok := at(t, d); ok {
				d0 = d
			}
		}
		if d0 < 0 {
			continue
		}
		for d := d0; d < d0+fade; d++ {
			i, ok := at(t, d)
			if !ok {
				continue
			}
			k := 1 - float64(d-d0)/float64(fade)
			h := float64(m.Height[i]) + z[a]
			m.Height[i] = float32(h + (hb-h)*k - z[a])
			n++
		}
	}
	return n
}

func applyLevels(p *PlanFile, res []PlanResult, w *World, z map[string]float64) {
	for i, e := range p.Entries {
		if e.Type != "level" || e.Level == nil || len(e.Maps) != 1 {
			continue
		}
		lr := levelMap(w, z, e.Maps[0], *e.Level)
		res[i].Feature = lr
		if lr.Skip != "" {
			res[i].Status, res[i].Detail = "unresolved", lr.Skip
			fmt.Println(e.ID + ": " + lr.Skip)
			continue
		}
		res[i].Status = "ok"
		var st []string
		for _, n := range e.Level.Match {
			st = append(st, fmt.Sprintf("%s %.2f -> %.2f", n, lr.Steps[n], lr.After[n]))
		}
		res[i].Detail = fmt.Sprintf("%s %s: %.2f -> %.2f (%d cells, largest shift %.2f); seam floor step %s; walkable p5..p95 after %.2f..%.2f",
			lr.Map, lr.Mode, lr.Before, lr.Target, lr.Cells, lr.MaxShift, strings.Join(st, ", "), lr.Spread[0], lr.Spread[1])
		if lr.Wet {
			res[i].Detail += "; its water plane stayed on the shared level (land moved, faded at the shore)"
		}
		if lr.Islands > 0 {
			res[i].Detail += fmt.Sprintf("; %d islands left just above the water", lr.Islands)
		}
		fmt.Println(e.ID + ": " + res[i].Detail)
	}
}

func levelMap(w *World, z map[string]float64, n string, sp LevelSpec) LevelResult {
	r := LevelResult{Map: n, Mode: sp.Mode, Seams: map[string]float64{}, Steps: map[string]float64{}, After: map[string]float64{}}
	m := w.Maps[n]
	if m == nil || m.Walk == nil || len(sp.Match) == 0 {
		r.Skip = "level needs a loaded map and at least one match map"
		return r
	}
	steps := func(into map[string]float64) {
		for _, o := range sp.Match {
			if a, b, _, ok := seamFloors(w, z, n, o); ok {
				into[o] = round2(a - b)
			}
		}
	}
	steps(r.Steps)
	switch sp.Mode {
	case "floor", "offset":
		var own, neigh []float64
		for _, o := range sp.Match {
			a, b, _, ok := seamFloors(w, z, n, o)
			if !ok {
				continue
			}
			r.Seams[o] = round2(b)
			own, neigh = append(own, a), append(neigh, b)
		}
		if len(neigh) == 0 {
			r.Skip = fmt.Sprintf("%s shares no walkable seam with %s", n, strings.Join(sp.Match, ", "))
			return r
		}
		target := mean(neigh)
		if sp.Mode == "offset" {
			d := target - mean(own)
			r.Before, r.Target = round2(mean(own)), round2(target)
			if m.WaterLevel != nil {
				// a wet map keeps its water plane on the shared water body:
				// the land moves instead, fading to nothing at the waterline
				// so no shore floods or dries
				r.Cells, r.MaxShift = shiftLand(m, mean(own)-z[n], d)
				r.Wet = true
			} else {
				z[n] += d
				if w.Z != nil {
					w.Z[n] = z[n]
				}
				r.Cells, r.MaxShift = m.W*m.H, round2(math.Abs(d))
			}
			// the neighbours themselves may differ: the last cells before
			// each seam meet that neighbour exactly
			for _, o := range sp.Match {
				rampToSeam(w, z, n, o, 12)
			}
		} else {
			r.Before = round2(median(walkableHeights(m, z[n])))
			r.Target = round2(target)
			r.Cells, r.MaxShift = levelFloor(m, target-z[n])
			for _, o := range sp.Match {
				rampToSeam(w, z, n, o, 12)
			}
		}
	case "land":
		r.Target, r.Before, r.Cells, r.MaxShift, r.Islands, r.Skip = raiseLand(w, z, n, sp.Match[0])
		if r.Skip != "" {
			return r
		}
	default:
		r.Skip = "level mode must be floor, offset or land"
		return r
	}
	steps(r.After)
	if hs := walkableHeights(m, z[n]); len(hs) > 0 {
		r.Spread = [2]float64{round2(percentile(hs, 5)), round2(percentile(hs, 95))}
	}
	return r
}

func mean(v []float64) float64 {
	s := 0.0
	for _, x := range v {
		s += x
	}
	return s / float64(max(1, len(v)))
}

func percentile(v []float64, p float64) float64 {
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	k := int(math.Round(p / 100 * float64(len(s)-1)))
	return s[min(max(k, 0), len(s)-1)]
}

// levelFloor puts every dry walkable cell at L (local) and keeps blocked
// cells at their height above the floor field: the walkable heights spread
// into the blocked cells (Jacobi fill), so a blocked cell between two floor
// terraces follows the step it sat on and a hill keeps its rise above the
// ground around it.
func levelFloor(m *MapInfo, L float64) (int, float64) {
	W, H := m.W, m.H
	floor := make([]float64, W*H)
	known := make([]bool, W*H)
	for i := range floor {
		if m.Walk[i] != 0 && !isWater(m, i) {
			floor[i], known[i] = float64(m.Height[i]), true
		}
	}
	// coarse-to-fine seed: unknown cells start from the nearest known row value
	for y := 0; y < H; y++ {
		last, have := 0.0, false
		for x := 0; x < W; x++ {
			if i := y*W + x; known[i] {
				last, have = floor[i], true
			} else if have {
				floor[i] = last
			}
		}
	}
	nxt := make([]float64, W*H)
	for it := 0; it < 300; it++ {
		for y := 0; y < H; y++ {
			for x := 0; x < W; x++ {
				i := y*W + x
				if known[i] {
					nxt[i] = floor[i]
					continue
				}
				s, c := 0.0, 0
				for _, d := range [4]Pt{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
					if xx, yy := x+d.X, y+d.Y; xx >= 0 && yy >= 0 && xx < W && yy < H {
						s += floor[yy*W+xx]
						c++
					}
				}
				nxt[i] = s / float64(c)
			}
		}
		floor, nxt = nxt, floor
	}
	n, maxd := 0, 0.0
	for i := range floor {
		if isWater(m, i) {
			continue
		}
		want := float64(m.Height[i]) - floor[i] + L
		if m.Walk[i] != 0 {
			want = L
		}
		d := want - float64(m.Height[i])
		if math.Abs(d) < 0.01 {
			continue
		}
		m.Height[i] = float32(want)
		n++
		maxd = math.Max(maxd, math.Abs(d))
	}
	return n, round2(maxd)
}

// raiseLand lifts the land under n's crossing to o so the two decks meet.
func raiseLand(w *World, z map[string]float64, n, o string) (target, before float64, cells int, maxd float64, islands int, skip string) {
	m := w.Maps[n]
	if m.WaterLevel == nil {
		return 0, 0, 0, 0, 0, n + " has no water plane"
	}
	var cr *Crossing
	for _, c := range w.Crossings {
		if (c.A == n && c.B == o) || (c.A == o && c.B == n) {
			cr = c
			break
		}
	}
	if cr == nil {
		return 0, 0, 0, 0, 0, fmt.Sprintf("%s and %s share no crossing", n, o)
	}
	pn, po := cr.PortalA, cr.PortalB
	if cr.A != n {
		pn, po = cr.PortalB, cr.PortalA
	}
	deck := func(mm *MapInfo, p Pt, zz float64) (float64, bool) {
		var v []float64
		for dy := -6; dy <= 6; dy++ {
			for dx := -6; dx <= 6; dx++ {
				x, y := p.X+dx, p.Y+dy
				if x >= 0 && y >= 0 && x < mm.W && y < mm.H && mm.Walk[y*mm.W+x] != 0 && !isWater(mm, y*mm.W+x) {
					v = append(v, zz+float64(mm.Height[y*mm.W+x]))
				}
			}
		}
		if len(v) < 4 {
			return 0, false
		}
		return median(v), true
	}
	hn, ok1 := deck(m, pn, z[n])
	ho, ok2 := deck(w.Maps[o], po, z[o])
	if !ok1 || !ok2 {
		return 0, 0, 0, 0, 0, "no walkable deck around the crossing portals"
	}
	delta := ho - hn
	wl := *m.WaterLevel
	// the land the portal stands on (4-connected cells above the water)
	W, H := m.W, m.H
	land := func(i int) bool { return float64(m.Height[i]) > wl+0.5 }
	comp := make([]int, W*H)
	id := 0
	var mainID int
	for s := range comp {
		if comp[s] != 0 || !land(s) {
			continue
		}
		id++
		q := []int{s}
		comp[s] = id
		for len(q) > 0 {
			c := q[len(q)-1]
			q = q[:len(q)-1]
			x, y := c%W, c/W
			for _, d := range [4]Pt{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				xx, yy := x+d.X, y+d.Y
				if xx < 0 || yy < 0 || xx >= W || yy >= H {
					continue
				}
				if k := yy*W + xx; comp[k] == 0 && land(k) {
					comp[k] = id
					q = append(q, k)
				}
			}
		}
	}
	// the portal cell may sit on a deck over water; take the nearest land
	best := math.MaxFloat64
	for i, c := range comp {
		if c == 0 {
			continue
		}
		if d := math.Hypot(float64(i%W-pn.X), float64(i/W-pn.Y)); d < best {
			best, mainID = d, c
		}
	}
	if mainID == 0 {
		return 0, 0, 0, 0, 0, n + " has no land above its water"
	}
	ramp := hn - z[n] - wl // the deck's height above the water
	if ramp < 1 {
		ramp = 1
	}
	seen := map[int]bool{}
	for i, c := range comp {
		if c == 0 {
			continue
		}
		if c != mainID {
			seen[c] = true
			continue
		}
		t := math.Min(1, (float64(m.Height[i])-wl)/ramp)
		d := delta * t
		m.Height[i] += float32(d)
		cells++
		maxd = math.Max(maxd, math.Abs(d))
	}
	return round2(ho), round2(hn), cells, round2(maxd), len(seen), ""
}

// shiftLand moves every cell above m's water plane by d, scaled by its height
// above the water over ramp (the seam floor's height above it, at least |d|
// plus one) so the shift fades to nothing at the waterline: lowered land
// never sinks under the water and the seabed stays where it is.
func shiftLand(m *MapInfo, floor, d float64) (cells int, maxd float64) {
	wl := *m.WaterLevel
	ramp := math.Max(floor-wl, math.Abs(d)+1)
	for i, h := range m.Height {
		if float64(h) <= wl {
			continue
		}
		s := d * math.Min(1, (float64(h)-wl)/ramp)
		m.Height[i] += float32(s)
		cells++
		maxd = math.Max(maxd, math.Abs(s))
	}
	return cells, round2(maxd)
}
