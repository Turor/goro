package main

import (
	"fmt"
	"math"
	"path"
	"sort"
	"strings"
)

// HeightResult is a height_offset entry: how far a set of maps would have
// to be lowered (terrain edit) so their seams with the maps around them
// meet without a runtime per-map offset.
type HeightResult struct {
	Maps    []string           `json:"maps"`
	Uniform float64            `json:"uniform_drop"` // lower every map in the set by this (median of the boundary seams)
	PerMap  map[string]float64 `json:"per_map_drop"` // least-squares drop per map, outside maps fixed
	Seams   []HeightSeam       `json:"seams"`
	// World view: the solved per-map offsets (runtime heights). RingZ is the
	// median offset of the outside maps that share a seam with the set;
	// WorldDrop lowers each map to that level, Anchor is the first named map.
	SolvedZ   map[string]float64 `json:"solved_z"`
	RingZ     float64            `json:"ring_z"`
	WorldDrop map[string]float64 `json:"world_drop"`
	Anchor    string             `json:"anchor"`
	Unchanged []string           `json:"internal_seams_note,omitempty"`
}

// HeightSeam is one seam touched by the set. TerrainDZ is how much higher
// In's stored terrain is than Out's on the cut; the steps are the |height
// difference| left on the cut in each variant.
type HeightSeam struct {
	In          string  `json:"in"`
	Out         string  `json:"out"`
	Boundary    bool    `json:"boundary"`
	TerrainDZ   float64 `json:"terrain_dz"`   // stored terrain of In minus Out on the cut
	RawStep     float64 `json:"raw_step"`     // today, terrain as is, no offsets
	UniformStep float64 `json:"uniform_step"` // after the uniform drop
	PerMapStep  float64 `json:"per_map_step"` // after the per-map drops
	WorldStep   float64 `json:"world_step"`   // solved world today (loop residual)
	FlatStep    float64 `json:"flat_step"`    // solved world with WorldDrop applied: the step terrain edits must absorb
}

func expandMaps(base *World, pats []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, p := range pats {
		for _, n := range sortedKeys(base.Pos) {
			if ok, _ := path.Match(p, n); ok && !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	sort.Strings(out)
	return out
}

func resolveHeight(base *World, e PlanEntry) PlanResult {
	r := PlanResult{ID: e.ID, Type: e.Type, Request: e.Request, Status: "ok"}
	set := expandMaps(base, e.Maps)
	r.Maps = set
	in := map[string]bool{}
	for _, n := range set {
		in[n] = true
	}
	if len(set) == 0 {
		r.Status, r.Detail = "unresolved", "no placed map matches"
		return r
	}
	h := &HeightResult{Maps: set, PerMap: map[string]float64{}, SolvedZ: map[string]float64{}, WorldDrop: map[string]float64{}, Anchor: set[0]}
	if !strings.ContainsAny(e.Maps[0], "*?[") {
		h.Anchor = e.Maps[0]
	}
	var ring []float64
	ringSeen := map[string]bool{}
	type link struct {
		o  string
		dz float64 // d(n) = d(o) + dz makes the seam meet
	}
	adj := map[string][]link{}
	var needs []float64
	for _, c := range base.Crossings {
		if c.SeamCells == 0 || (!in[c.A] && !in[c.B]) {
			continue
		}
		// (hA+dA) - (hB+dB) = 0  ->  dA = dB - SeamDZ
		adj[c.A] = append(adj[c.A], link{c.B, -c.SeamDZ})
		adj[c.B] = append(adj[c.B], link{c.A, c.SeamDZ})
		if in[c.A] != in[c.B] {
			o := c.B
			if in[c.B] {
				o = c.A
			}
			if !ringSeen[o] {
				ringSeen[o] = true
				ring = append(ring, base.Z[o])
			}
			if in[c.A] {
				needs = append(needs, -c.SeamDZ)
			} else {
				needs = append(needs, c.SeamDZ)
			}
		}
	}
	if len(needs) == 0 {
		r.Status, r.Detail = "unresolved", "the set has no seam with a map outside it"
		return r
	}
	sort.Float64s(needs)
	d := needs[len(needs)/2]
	if len(needs)%2 == 0 {
		d = (needs[len(needs)/2-1] + needs[len(needs)/2]) / 2
	}
	h.Uniform = round2(-d)
	// per map: Gauss-Seidel with outside maps fixed at 0
	per := map[string]float64{}
	for _, n := range set {
		per[n] = d
	}
	for iter := 0; iter < 4000; iter++ {
		move := 0.0
		for _, n := range set {
			if len(adj[n]) == 0 {
				continue
			}
			s := 0.0
			for _, l := range adj[n] {
				s += per[l.o] + l.dz
			}
			v := s / float64(len(adj[n]))
			move = math.Max(move, math.Abs(v-per[n]))
			per[n] = v
		}
		if move < 1e-4 {
			break
		}
	}
	for _, n := range set {
		h.PerMap[n] = round2(-per[n])
	}
	h.RingZ = round2(median(ring))
	for _, n := range set {
		h.SolvedZ[n] = round2(base.Z[n])
		h.WorldDrop[n] = round2(base.Z[n] - median(ring))
	}
	wd := func(n string) float64 { return h.WorldDrop[n] } // 0 outside the set
	for _, c := range base.Crossings {
		if c.SeamCells == 0 || (!in[c.A] && !in[c.B]) {
			continue
		}
		a, b, dz := c.A, c.B, c.SeamDZ
		if !in[a] {
			a, b, dz = b, a, -dz
		}
		uni := func(n string) float64 {
			if in[n] {
				return d
			}
			return 0
		}
		row := HeightSeam{In: a, Out: b, Boundary: !in[b], TerrainDZ: round2(dz), RawStep: round2(math.Abs(dz)),
			UniformStep: round2(math.Abs(dz + uni(a) - uni(b))), PerMapStep: round2(math.Abs(dz + per[a] - per[b])),
			WorldStep: round2(math.Abs(base.Z[a] + dz - base.Z[b])), FlatStep: round2(math.Abs(base.Z[a] - wd(a) + dz - base.Z[b] + wd(b)))}
		h.Seams = append(h.Seams, row)
	}
	sort.SliceStable(h.Seams, func(i, j int) bool {
		if h.Seams[i].Boundary != h.Seams[j].Boundary {
			return h.Seams[i].Boundary
		}
		return h.Seams[i].In+h.Seams[i].Out < h.Seams[j].In+h.Seams[j].Out
	})
	r.Height = h
	var hi []string
	for _, n := range set {
		hi = append(hi, fmt.Sprintf("%s %.0f", n, h.PerMap[n]))
	}
	r.Detail = fmt.Sprintf("solved world: %s sits at %.0f, the outside maps it meets at a median %.0f, so lowering it to their level is %.0f; terrain as stored (no offsets): lower the set by %.1f (median of %d boundary seams; range %.0f..%.0f), per-map: %s",
		h.Anchor, h.SolvedZ[h.Anchor], h.RingZ, h.WorldDrop[h.Anchor], h.Uniform, len(needs), -needs[len(needs)-1], -needs[0], strings.Join(hi, ", "))
	return r
}

// NewMapResult is a new_map entry: a new field inserted between two maps of
// different groups to move one group away from the other.
type NewMapResult struct {
	Name      string  `json:"name"`
	W         int     `json:"w"`
	H         int     `json:"h"`
	Origin    Pt      `json:"origin_in_south_frame"` // origin in maps[1]'s frame
	Spacing   int     `json:"spacing_cells"`         // how far the far map moves out compared to the replaced link
	Shift     Pt      `json:"far_map_offset"`        // maps[2] origin in maps[1]'s frame
	Overlap   int     `json:"group_overlap_cells"`   // doubly claimed walkable cells between the two groups
	Before    int     `json:"group_overlap_before"`  // with the replaced link
	SelfCells int     `json:"new_map_overlap_cells"` // walkable cells of other maps under the new map
	RampFrom  float64 `json:"ramp_from"`             // world height at the maps[1] edge
	RampTo    float64 `json:"ramp_to"`               // world height at the maps[2] edge
}

// resolveNewMap searches the spacing a new field between maps[1] (moving
// group) and maps[2] (fixed group) has to supply. The far map sits on Side
// of maps[1]; candidates add 0..dy cells of spacing and dx sideways shift to
// the replaced link's offset (Offset) and keep the one whose groups claim
// the fewest walkable cells twice.
func resolveNewMap(base *World, e PlanEntry) (PlanResult, *MapInfo, []Link) {
	r := PlanResult{ID: e.ID, Type: e.Type, Request: e.Request, Maps: e.Maps, Status: "ok", Regions: map[string]Rect{}}
	if len(e.Maps) != 3 || e.Offset == nil {
		r.Status, r.Detail = "unresolved", "new_map needs maps [new, near, far] and the replaced link's offset"
		return r, nil, nil
	}
	name, sn, fn := e.Maps[0], e.Maps[1], e.Maps[2]
	s, f := base.Maps[sn], base.Maps[fn]
	if s == nil || f == nil || s.Walk == nil || f.Walk == nil {
		r.Status, r.Detail = "unresolved", "near/far map not loaded"
		return r, nil, nil
	}
	side := Side(strings.ToUpper(e.Side))
	if side != North && side != South && side != East && side != West {
		r.Status, r.Detail = "unresolved", "side must be N, S, E or W"
		return r, nil, nil
	}
	ov := e.SeamOverlap
	if ov == 0 {
		ov = 10
	}
	sr := OffsetSearch{DX: [2]int{-200, 200}, DY: [2]int{0, 400}, Step: 10}
	if e.Search != nil {
		sr = *e.Search
		if sr.Step <= 0 {
			sr.Step = 10
		}
	}
	dir := map[Side]Pt{North: {0, 1}, South: {0, -1}, East: {1, 0}, West: {-1, 0}}[side]
	lat := Pt{dir.Y, dir.X}
	if lat.X < 0 || lat.Y < 0 {
		lat = Pt{-lat.X, -lat.Y}
	}
	before := groupOverlap(base, sn, fn, *e.Offset)
	type cand struct {
		off            Pt
		sp, sideways   int
		score, ov, own int
		rect           Rect // new map in s's frame
	}
	var best *cand
	for sp := sr.DY[0]; sp <= sr.DY[1]; sp += sr.Step {
		for sw := sr.DX[0]; sw <= sr.DX[1]; sw += sr.Step {
			off := e.Offset.Add(Pt{dir.X*sp + lat.X*sw, dir.Y*sp + lat.Y*sw})
			rect, ok := gapRect(s, f, off, side, ov)
			if !ok {
				continue
			}
			o := groupOverlap(base, sn, fn, off)
			own := rectWalkOverlap(base, rect, sn, fn, off)
			c := cand{off, sp, sw, o + own, o, own, rect}
			if best == nil || c.score < best.score || (c.score == best.score && c.sp < best.sp) {
				cc := c
				best = &cc
			}
		}
	}
	if best == nil {
		r.Status, r.Detail = "unresolved", "no spacing gives the two maps a gap to fill"
		return r, nil, nil
	}
	w, h := best.rect.X1-best.rect.X0+1, best.rect.Y1-best.rect.Y0+1
	nm := &MapInfo{Name: name, Class: "field", W: w, H: h, HasGAT: true, InList: false, Walk: make([]byte, w*h), Height: make([]float32, w*h)}
	nm.BBox = Rect{0, 0, w - 1, h - 1}
	// placeholder: walkable sand plain with a linear height ramp between the
	// two edges (world heights; the new map's own offset is 0)
	from := edgeHeight(s, side, base.Z[sn])
	to := edgeHeight(f, opposite(side), base.Z[fn])
	fillRamp(nm, side, from, to)
	nm.Walkable = w * h
	org := Pt{best.rect.X0, best.rect.Y0}
	links := []Link{{ID: e.ID + "a", A: name, B: sn, Offset: Pt{-org.X, -org.Y}}, {ID: e.ID + "b", A: name, B: fn, Offset: best.off.Sub(org)}}
	r.NewMap = &NewMapResult{Name: name, W: w, H: h, Origin: org, Spacing: best.sp, Shift: best.off, Overlap: best.ov, Before: before, SelfCells: best.own,
		RampFrom: round2(from), RampTo: round2(to)}
	r.Offset = &best.off
	r.EstCells = w * h
	r.Anchors = map[string]Pt{name: {w / 2, h / 2}}
	length := h
	if side == East || side == West {
		length = w
	}
	r.Detail = fmt.Sprintf("new %dx%d field %s between %s and %s (%s of %s), origin %d,%d in %s's frame; %s moves %d cells further out and %+d sideways; doubly claimed cells between the groups %d -> %d, other maps under the new field %d; height ramp %.1f -> %.1f over %d cells (grade %.2f)",
		w, h, name, sn, fn, side, sn, org.X, org.Y, sn, fn, best.sp, best.sideways, before, best.ov, best.own, from, to, length, math.Abs(to-from)/float64(max(1, length)))
	return r, nm, links
}

// gapRect is the new map between s (origin) and f (at off) on side: as wide
// as the two maps' shared span (at least 60 cells) and as deep as the gap
// between their walkable boxes plus ov rows into each.
func gapRect(s, f *MapInfo, off Pt, side Side, ov int) (Rect, bool) {
	fb := f.BBox.Add(off.X, off.Y)
	sb := s.BBox
	switch side {
	case North, South:
		x0, x1 := max(sb.X0, fb.X0), min(sb.X1, fb.X1)
		if x1-x0 < 60 {
			c := (max(sb.X0, fb.X0) + min(sb.X1, fb.X1)) / 2
			x0, x1 = c-30, c+29
		}
		y0, y1 := sb.Y1+1, fb.Y0-1
		if side == South {
			y0, y1 = fb.Y1+1, sb.Y0-1
		}
		if y1-y0 < 20 {
			return Rect{}, false
		}
		return Rect{x0, y0 - ov, x1, y1 + ov}, true
	default:
		y0, y1 := max(sb.Y0, fb.Y0), min(sb.Y1, fb.Y1)
		if y1-y0 < 60 {
			c := (max(sb.Y0, fb.Y0) + min(sb.Y1, fb.Y1)) / 2
			y0, y1 = c-30, c+29
		}
		x0, x1 := sb.X1+1, fb.X0-1
		if side == West {
			x0, x1 = fb.X1+1, sb.X0-1
		}
		if x1-x0 < 20 {
			return Rect{}, false
		}
		return Rect{x0 - ov, y0, x1 + ov, y1}, true
	}
}

// rectWalkOverlap counts walkable cells of other placed maps (both groups,
// the far group moved to off) under rect (in sn's frame), skipping sn and fn.
func rectWalkOverlap(base *World, rect Rect, sn, fn string, off Pt) int {
	gs, gf := base.Component[sn], base.Component[fn]
	n := 0
	count := func(comp int, frame Pt) {
		for _, m := range base.Components[comp] {
			if m == sn || m == fn {
				continue
			}
			mi := base.Maps[m]
			p := base.Pos[m].Sub(frame)
			in := rect.Intersect(mi.BBox.Add(p.X, p.Y))
			for y := in.Y0; y <= in.Y1; y += 2 {
				for x := in.X0; x <= in.X1; x += 2 {
					if mi.walk(x-p.X, y-p.Y) {
						n += 4
					}
				}
			}
		}
	}
	count(gs, base.Pos[sn])
	if gf != gs {
		// far group: its maps in sn's frame are Pos[m] - Pos[fn] + off
		count(gf, base.Pos[fn].Sub(off))
	}
	return n
}

// edgeHeight is the mean world height of the walkable cells in the 10 rows
// along m's s edge.
func edgeHeight(m *MapInfo, s Side, z float64) float64 {
	var sum float64
	n := 0
	for y := 0; y < m.H; y++ {
		for x := 0; x < m.W; x++ {
			if m.walk(x, y) && distToEdge(m, Pt{x, y}, s) < 10+edgeInset(m, s) {
				sum += m.hgt(x, y)
				n++
			}
		}
	}
	if n == 0 {
		return z
	}
	return z + sum/float64(n)
}

// edgeInset is how far the walkable box sits inside the map on side s.
func edgeInset(m *MapInfo, s Side) int {
	switch s {
	case North:
		return m.H - 1 - m.BBox.Y1
	case South:
		return m.BBox.Y0
	case East:
		return m.W - 1 - m.BBox.X1
	case West:
		return m.BBox.X0
	}
	return 0
}

// fillRamp makes nm a walkable plain whose height runs linearly from the
// edge on the near side (opposite of side) to the far edge.
func fillRamp(nm *MapInfo, side Side, from, to float64) {
	w, h := nm.W, nm.H
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			t := 0.0
			switch side {
			case North:
				t = float64(y) / float64(max(1, h-1))
			case South:
				t = 1 - float64(y)/float64(max(1, h-1))
			case East:
				t = float64(x) / float64(max(1, w-1))
			case West:
				t = 1 - float64(x)/float64(max(1, w-1))
			}
			nm.Walk[y*w+x] = 1
			nm.Height[y*w+x] = float32(from + t*(to-from))
		}
	}
}

func median(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	if len(s)%2 == 1 {
		return s[len(s)/2]
	}
	return (s[len(s)/2-1] + s[len(s)/2]) / 2
}
