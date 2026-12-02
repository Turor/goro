package main

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"strings"
)

// Level entries (t485u) re-seat one map's ground against named neighbours:
//
//   - floor: every walkable cell goes to one level, the median of the
//     neighbours' facing seam floors. Blocked relief keeps its height above
//     the old floor, so hills stay hills and the terraces the floor used to
//     climb through are gone.
//   - untilt: the map-wide diagonal tilt of the walkable floor is removed
//     and local relief is kept (mjolnir_10, t488u). A robust plane is fit
//     to the walkable floor and its slope is subtracted on cells that lie
//     on that plane; a flat plain that does not continue the slope is left
//     alone. A single offset and a short seam ramp then meet the named
//     neighbours.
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
	// Plane (untilt): "local" removes the median local slope of the planar
	// 20-cell tiles (the tilt rule's measure; terraces and steps are not
	// slope), pivoting on the map centre. "trend" fits the plane through
	// every tile's low floor (p10, trimmed least squares). Default is the
	// robust plane with the plain split (t488u mjolnir_10).
	Plane string `yaml:"plane,omitempty"`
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
	TiltX    float64            `json:"tilt_x,omitempty"`
	TiltY    float64            `json:"tilt_y,omitempty"`
	TiltRise float64            `json:"tilt_rise,omitempty"`
	TiltR2   float64            `json:"tilt_r2,omitempty"`
	TiltDir  string             `json:"tilt_dir,omitempty"`
	Offset   float64            `json:"offset,omitempty"`
	Skip     string             `json:"skip,omitempty"`
	Note     string             `json:"note,omitempty"`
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
		if lr.Note != "" {
			res[i].Detail += "; " + lr.Note
		}
		if lr.Mode == "untilt" && lr.TiltRise > 0 {
			r2 := fmt.Sprintf("R² %.2f; ", lr.TiltR2)
			if e.Level.Plane == "local" {
				r2 = "median local slope; "
			}
			res[i].Detail += fmt.Sprintf("; removed a planar tilt of %.1f toward %s (%sx %+.1f, y %+.1f), offset %+.2f",
				lr.TiltRise, lr.TiltDir, r2, lr.TiltX, lr.TiltY, lr.Offset)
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
	case "untilt":
		levelUntilt(w, z, n, sp, &r)
		if r.Skip != "" {
			return r
		}
	case "land":
		r.Target, r.Before, r.Cells, r.MaxShift, r.Islands, r.Skip = raiseLand(w, z, n, sp.Match[0])
		if r.Skip != "" {
			return r
		}
	default:
		r.Skip = "level mode must be floor, offset, land or untilt"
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

// levelUntilt removes the map-wide grade of n and then offsets it so its
// facing seams meet the match maps.
func levelUntilt(w *World, z map[string]float64, n string, sp LevelSpec, r *LevelResult) {
	m := w.Maps[n]
	var own, neigh []float64
	for _, o := range sp.Match {
		a, b, _, ok := seamFloors(w, z, n, o)
		if !ok {
			continue
		}
		r.Seams[o] = round2(b)
		own, neigh = append(own, a), append(neigh, b)
	}
	// t493u: a map walled off from its match maps (moc_fild17, ra_fild12)
	// still loses its tilt; it lands on its own low floor (p15) and keeps
	// its offset, since there is no seam floor to meet
	noSeam := len(neigh) == 0
	pl := fitRobustFloorPlane(m, z[n])
	r.TiltX = round2(pl.ax * float64(max(1, m.W-1)))
	r.TiltY = round2(pl.ay * float64(max(1, m.H-1)))
	r.TiltRise, r.TiltR2 = round2(pl.rise), round2(pl.r2)
	r.TiltDir = tiltDir(r.TiltX, r.TiltY)
	r.Before = round2(mean(own))
	var cells int
	var maxd float64
	if sp.Plane == "local" {
		// t493u: remove the median local slope (the tilt rule's measure),
		// pivoting on the map centre; terraces and steps stay
		if ax, ay, ok := localSlope(m); ok {
			low := percentile(walkableHeights(m, z[n]), 15)
			pl = floorPlane{ax: ax, ay: ay, n: 1, med: low}
			pl.c = low - ax*float64(m.W-1)/2 - ay*float64(m.H-1)/2
			pl.rise = math.Hypot(ax*float64(m.W-1), ay*float64(m.H-1))
			cells, maxd, pl = untiltByPlaneMode(m, z[n], pl, low, false)
		}
	} else if sp.Plane == "trend" {
		pl = fitTrendPlane(m, z[n])
		cells, maxd, pl = untiltByPlaneMode(m, z[n], pl, percentile(walkableHeights(m, z[n]), 15), false)
	} else {
		cells, maxd, pl = untiltByPlane(m, z[n], pl, percentile(walkableHeights(m, z[n]), 15))
	}
	r.TiltX = round2(pl.ax * float64(max(1, m.W-1)))
	r.TiltY = round2(pl.ay * float64(max(1, m.H-1)))
	r.TiltRise, r.TiltR2 = round2(pl.rise), round2(pl.r2)
	r.TiltDir = tiltDir(r.TiltX, r.TiltY)

	if noSeam {
		r.Note = fmt.Sprintf("%s shares no walkable seam with %s: untilted in place, no seam offset", n, strings.Join(sp.Match, ", "))
		r.Cells, r.MaxShift = cells, round2(maxd)
		return
	}
	// remeasure our seams on the untilted floor, then one offset
	own = own[:0]
	for _, o := range sp.Match {
		if a, _, _, ok := seamFloors(w, z, n, o); ok {
			own = append(own, a)
		}
	}
	target := mean(neigh)
	d := target - mean(own)
	r.Target, r.Offset = round2(target), round2(d)
	if m.WaterLevel != nil && hasVisibleWater(m) {
		c, md := shiftLand(m, mean(own)-z[n], d)
		cells, maxd = cells+c, math.Max(maxd, md)
		r.Wet = true
	} else {
		z[n] += d
		if w.Z != nil {
			w.Z[n] = z[n]
		}
		maxd = math.Max(maxd, math.Abs(d))
	}
	for _, o := range sp.Match {
		rampToSeam(w, z, n, o, 12)
	}
	r.Cells, r.MaxShift = cells, round2(maxd)
}

// untiltByPlane subtracts the slope of a robust floor plane and keeps
// local relief (terraces, hills). If the map has a large flat low plain
// that does not continue the slope (mjolnir_10's south), the plane is
// fit on the upland only and rebased so it meets the plain at their
// boundary; the plain is left alone. Otherwise the plane is fit on the
// whole walkable floor and subtracted everywhere, landing at low.
func untiltByPlane(m *MapInfo, z float64, pl floorPlane, low float64) (cells int, maxd float64, used floorPlane) {
	return untiltByPlaneMode(m, z, pl, low, true)
}

// untiltByPlaneMode is untiltByPlane; split false skips the plain/upland
// split and removes pl from the whole map.
func untiltByPlaneMode(m *MapInfo, z float64, pl floorPlane, low float64, split bool) (cells int, maxd float64, used floorPlane) {
	var plain, upland []bool
	hasPlain := false
	if split {
		plain, upland, hasPlain = plainAndUpland(m, z)
	}
	if hasPlain {
		if up := fitLowEnvelopePlane(m, z, upland); up.n >= 6 && up.rise >= 4 {
			pl = up
		}
		low = rebaseAtBoundary(m, pl, plain, upland)
	}
	used = pl
	fade := untiltFade(m, plain, upland, hasPlain)
	const slack = 4.0
	corr := make([]float32, m.W*m.H)
	for y := 0; y < m.H; y++ {
		for x := 0; x < m.W; x++ {
			i := y*m.W + x
			if isWater(m, i) {
				continue
			}
			f := fade[i]
			if f < 0.01 {
				continue
			}
			pred := pl.ax*float64(x) + pl.ay*float64(y) + pl.c
			delta := pred - low
			if hasPlain && delta < 0 {
				delta = 0
			}
			d := f * delta
			if math.Abs(d) < 0.01 {
				continue
			}
			corr[i] = float32(d)
		}
	}
	for i, d := range corr {
		if d == 0 {
			continue
		}
		h := float64(m.Height[i])
		nh := h - float64(d)
		// walkable cells that were already at or above the landing
		// must not be pushed into a pit
		if m.Walk[i] != 0 && h >= low-slack && nh < low-slack {
			nh = low - slack
		}
		m.Height[i] = float32(nh)
		cells++
		maxd = math.Max(maxd, math.Abs(h-nh))
	}
	return cells, round2(maxd), used
}

const flatLowTile = 20

// plainAndUpland finds a large, internally flat low region (the south
// of mjolnir_10) and the largest connected upland above it. hasPlain
// is false when the low floor is just the bottom of the same slope.
func plainAndUpland(m *MapInfo, z float64) (plain, upland []bool, hasPlain bool) {
	hs := walkableHeights(m, z)
	if len(hs) < 50 {
		return nil, nil, false
	}
	L := percentile(hs, 15)
	ts := flatLowTile
	if m.W < 2*ts || m.H < 2*ts {
		ts = max(8, min(m.W, m.H)/4)
	}
	flat := make([]bool, m.W*m.H)
	tiles := 0
	for ty := 0; ty < m.H; ty += ts {
		for tx := 0; tx < m.W; tx += ts {
			var tile []float64
			x1, y1 := min(m.W, tx+ts), min(m.H, ty+ts)
			for y := ty; y < y1; y++ {
				for x := tx; x < x1; x++ {
					i := y*m.W + x
					if m.Walk[i] != 0 && !isWater(m, i) {
						tile = append(tile, z+float64(m.Height[i]))
					}
				}
			}
			if len(tile) < 20 {
				continue
			}
			lo, med, hi := percentile(tile, 5), percentile(tile, 50), percentile(tile, 95)
			if hi-lo >= 4 || med > L+4 || hi > L+8 {
				continue
			}
			tiles++
			for y := ty; y < y1; y++ {
				for x := tx; x < x1; x++ {
					flat[y*m.W+x] = true
				}
			}
		}
	}
	if tiles < 4 {
		return nil, nil, false
	}
	plain = largestMask(m, func(x, y int) bool {
		i := y*m.W + x
		return flat[i] && m.Walk[i] != 0 && !isWater(m, i)
	})
	nPlain := 0
	for _, v := range plain {
		if v {
			nPlain++
		}
	}
	if nPlain < 200 {
		return nil, nil, false
	}
	upland = largestMask(m, func(x, y int) bool {
		i := y*m.W + x
		if m.Walk[i] == 0 || isWater(m, i) || flat[i] {
			return false
		}
		return z+float64(m.Height[i]) > L+6
	})
	nUp := 0
	for _, v := range upland {
		if v {
			nUp++
		}
	}
	if nUp < 200 {
		return nil, nil, false
	}
	return plain, upland, true
}

// fitLowEnvelopePlane fits a plane to the p10 walkable height of each
// tile inside mask (the lower envelope, so hills stay as residual).
func fitLowEnvelopePlane(m *MapInfo, z float64, mask []bool) floorPlane {
	const ts, band, tries, minRise = 20, 4.0, 800, 8.0
	var xs, ys, zs []float64
	for ty := 0; ty < m.H; ty += ts {
		for tx := 0; tx < m.W; tx += ts {
			var tile []float64
			x1, y1 := min(m.W, tx+ts), min(m.H, ty+ts)
			for y := ty; y < y1; y++ {
				for x := tx; x < x1; x++ {
					i := y*m.W + x
					if mask != nil && (i >= len(mask) || !mask[i]) {
						continue
					}
					if m.Walk[i] != 0 && !isWater(m, i) {
						tile = append(tile, z+float64(m.Height[i]))
					}
				}
			}
			if len(tile) < 20 {
				continue
			}
			xs = append(xs, float64(tx)+float64(x1-tx)/2)
			ys = append(ys, float64(ty)+float64(y1-ty)/2)
			zs = append(zs, percentile(tile, 10))
		}
	}
	pl := floorPlane{n: len(zs), med: median(zs)}
	if pl.n < 6 {
		return pl
	}
	rng := rand.New(rand.NewSource(1))
	bestN := 0
	var bax, bay, bc float64
	for try := 0; try < tries; try++ {
		i, j, k := rng.Intn(len(zs)), rng.Intn(len(zs)), rng.Intn(len(zs))
		if i == j || j == k || i == k {
			continue
		}
		ax, ay, c, ok := solve3(
			xs[i], ys[i], 1, zs[i],
			xs[j], ys[j], 1, zs[j],
			xs[k], ys[k], 1, zs[k],
		)
		if !ok {
			continue
		}
		if math.Hypot(math.Abs(ax*float64(max(1, m.W-1))), math.Abs(ay*float64(max(1, m.H-1)))) < minRise {
			continue
		}
		n := 0
		for t := range zs {
			if math.Abs(zs[t]-(ax*xs[t]+ay*ys[t]+c)) < band {
				n++
			}
		}
		if n > bestN {
			bestN, bax, bay, bc = n, ax, ay, c
		}
	}
	if bestN < 4 {
		return pl
	}
	var sx, sy, sz, sxx, syy, sxy, sxz, syz float64
	var in []int
	for t := range zs {
		if math.Abs(zs[t]-(bax*xs[t]+bay*ys[t]+bc)) < band {
			in = append(in, t)
			sx += xs[t]
			sy += ys[t]
			sz += zs[t]
			sxx += xs[t] * xs[t]
			syy += ys[t] * ys[t]
			sxy += xs[t] * ys[t]
			sxz += xs[t] * zs[t]
			syz += ys[t] * zs[t]
		}
	}
	n := float64(len(in))
	if ax, ay, c, ok := solve3(sxx, sxy, sx, sxz, sxy, syy, sy, syz, sx, sy, n, sz); ok {
		pl.ax, pl.ay, pl.c, pl.n = ax, ay, c, len(in)
	} else {
		pl.ax, pl.ay, pl.c, pl.n = bax, bay, bc, bestN
	}
	pl.rise = math.Hypot(math.Abs(pl.ax*float64(max(1, m.W-1))), math.Abs(pl.ay*float64(max(1, m.H-1))))
	var ssRes, ssTot, mean float64
	for _, t := range in {
		mean += zs[t]
	}
	mean /= float64(len(in))
	for _, t := range in {
		d, u := zs[t]-(pl.ax*xs[t]+pl.ay*ys[t]+pl.c), zs[t]-mean
		ssRes += d * d
		ssTot += u * u
	}
	if ssTot > 1e-9 {
		pl.r2 = 1 - ssRes/ssTot
	}
	return pl
}

// rebaseAtBoundary is the plane height at the plain/upland meeting, so
// subtracting (pred - low) does not dig the boundary or the plain.
func rebaseAtBoundary(m *MapInfo, pl floorPlane, plain, upland []bool) float64 {
	dp := distTo(m, plain)
	var pred []float64
	for y := 0; y < m.H; y++ {
		for x := 0; x < m.W; x++ {
			i := y*m.W + x
			if !upland[i] || dp[i] > 12 {
				continue
			}
			pred = append(pred, pl.ax*float64(x)+pl.ay*float64(y)+pl.c)
		}
	}
	if len(pred) < 8 {
		// fall back to any fade-band cells
		for y := 0; y < m.H; y++ {
			for x := 0; x < m.W; x++ {
				i := y*m.W + x
				if dp[i] > 4 && dp[i] <= 16 {
					pred = append(pred, pl.ax*float64(x)+pl.ay*float64(y)+pl.c)
				}
			}
		}
	}
	if len(pred) == 0 {
		return 0
	}
	return median(pred)
}

// untiltFade is 0 on the plain and 1 on the upland, eased over 16 cells.
// With no plain it is 1 everywhere.
func untiltFade(m *MapInfo, plain, upland []bool, hasPlain bool) []float64 {
	f := make([]float64, m.W*m.H)
	if !hasPlain {
		for i := range f {
			f[i] = 1
		}
		return f
	}
	dp, du := distTo(m, plain), distTo(m, upland)
	for i := range f {
		v := float64(dp[i]) / 16
		if v < 0 {
			v = 0
		}
		if v > 1 {
			v = 1
		}
		if du[i] > 24 && dp[i] <= du[i] {
			v = 0
		}
		f[i] = v
	}
	return f
}

func largestMask(m *MapInfo, ok func(x, y int) bool) []bool {
	vis := make([]bool, m.W*m.H)
	best := []int{}
	var qx, qy []int
	for y := 0; y < m.H; y++ {
		for x := 0; x < m.W; x++ {
			i := y*m.W + x
			if !ok(x, y) || vis[i] {
				continue
			}
			qx, qy = qx[:0], qy[:0]
			qx, qy = append(qx, x), append(qy, y)
			vis[i] = true
			cur := []int{i}
			for head := 0; head < len(qx); head++ {
				cx, cy := qx[head], qy[head]
				for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
					nx, ny := cx+d[0], cy+d[1]
					if nx < 0 || ny < 0 || nx >= m.W || ny >= m.H {
						continue
					}
					j := ny*m.W + nx
					if vis[j] || !ok(nx, ny) {
						continue
					}
					vis[j] = true
					qx, qy = append(qx, nx), append(qy, ny)
					cur = append(cur, j)
				}
			}
			if len(cur) > len(best) {
				best = cur
			}
		}
	}
	out := make([]bool, m.W*m.H)
	for _, i := range best {
		out[i] = true
	}
	return out
}

func distTo(m *MapInfo, seed []bool) []int {
	const inf = 1 << 29
	d := make([]int, m.W*m.H)
	for i := range d {
		d[i] = inf
	}
	if seed == nil || len(seed) != len(d) {
		return d
	}
	var qx, qy []int
	for y := 0; y < m.H; y++ {
		for x := 0; x < m.W; x++ {
			i := y*m.W + x
			if seed[i] {
				d[i] = 0
				qx, qy = append(qx, x), append(qy, y)
			}
		}
	}
	for head := 0; head < len(qx); head++ {
		cx, cy := qx[head], qy[head]
		di := d[cy*m.W+cx]
		for _, off := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			nx, ny := cx+off[0], cy+off[1]
			if nx < 0 || ny < 0 || nx >= m.W || ny >= m.H {
				continue
			}
			j := ny*m.W + nx
			if d[j] > di+1 {
				d[j] = di + 1
				qx, qy = append(qx, nx), append(qy, ny)
			}
		}
	}
	return d
}

// fitTrendPlane fits z = ax + ay y + c (world) through the low floor of
// each 20-cell tile (p10 of its walkable dry cells), dropping tiles more
// than max(3, 2.5 MAD) off the fit (cliff tops, pits) for three rounds.
func fitTrendPlane(m *MapInfo, z float64) floorPlane {
	const ts = 20
	var xs, ys, zs []float64
	for ty := 0; ty < m.H; ty += ts {
		for tx := 0; tx < m.W; tx += ts {
			var v []float64
			for y := ty; y < min(m.H, ty+ts); y++ {
				for x := tx; x < min(m.W, tx+ts); x++ {
					if i := y*m.W + x; m.Walk[i] != 0 && !isWater(m, i) {
						v = append(v, z+float64(m.Height[i]))
					}
				}
			}
			if len(v) < 20 {
				continue
			}
			xs, ys, zs = append(xs, float64(tx)+ts/2), append(ys, float64(ty)+ts/2), append(zs, percentile(v, 10))
		}
	}
	pl := floorPlane{n: len(zs)}
	if len(zs) < 6 {
		return pl
	}
	pl.med = median(zs)
	use := make([]bool, len(zs))
	for i := range use {
		use[i] = true
	}
	for round := 0; round < 3; round++ {
		var sx, sy, sz, sxx, syy, sxy, sxz, syz, nn float64
		for t := range zs {
			if use[t] {
				sx, sy, sz = sx+xs[t], sy+ys[t], sz+zs[t]
				sxx, syy, sxy = sxx+xs[t]*xs[t], syy+ys[t]*ys[t], sxy+xs[t]*ys[t]
				sxz, syz = sxz+xs[t]*zs[t], syz+ys[t]*zs[t]
				nn++
			}
		}
		ax, ay, c, ok := solve3(sxx, sxy, sx, sxz, sxy, syy, sy, syz, sx, sy, nn, sz)
		if !ok {
			break
		}
		pl.ax, pl.ay, pl.c, pl.n = ax, ay, c, int(nn)
		var res []float64
		for t := range zs {
			res = append(res, math.Abs(zs[t]-(ax*xs[t]+ay*ys[t]+c)))
		}
		cut := math.Max(3, 2.5*median(res))
		for t := range zs {
			use[t] = res[t] <= cut
		}
	}
	pl.rise = math.Hypot(pl.ax*float64(m.W-1), pl.ay*float64(m.H-1))
	var ss, st float64
	for t := range zs {
		r := zs[t] - (pl.ax*xs[t] + pl.ay*ys[t] + pl.c)
		ss += r * r
		st += (zs[t] - pl.med) * (zs[t] - pl.med)
	}
	if st > 0 {
		pl.r2 = 1 - ss/st
	}
	return pl
}
