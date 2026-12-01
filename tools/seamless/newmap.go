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
	Match     bool               `json:"match,omitempty"`    // raise mode (resolveHeightMatch): WorldDrop = -raise
	Contacts  []HeightContact    `json:"contacts,omitempty"` // match mode: every contact of a set map in the final layout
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
	r.Detail = fmt.Sprintf("baseline world: %s sits at %.0f, the outside maps it meets at a median %.0f, so lowering it to their level is %.0f; terrain as stored (no offsets): lower the set by %.1f (median of %d boundary seams; range %.0f..%.0f), per-map: %s",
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
	// new_maps connectors
	Near      string     `json:"near,omitempty"`
	Far       string     `json:"far,omitempty"`
	Side      string     `json:"side,omitempty"`
	Style     string     `json:"style,omitempty"`
	Grade     float64    `json:"grade,omitempty"`
	Extension *Extension `json:"extension,omitempty"` // the strip is folded into an existing map
	Valley    bool       `json:"valley,omitempty"`    // hills with one carved channel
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

// gapRectDrawn is gapRect measured between the maps' drawn boxes (see
// DrawnBox): the field abuts the drawn edge of s and of f (placed at off in
// s's frame) and spans the overlap of their drawn widths.
func gapRectDrawn(s, f *MapInfo, off Pt, side Side) (Rect, bool) {
	ds, df := detectDrawnBox(s), detectDrawnBox(f)
	sb := Rect{ds.West, ds.South, ds.East, ds.North}
	fb := Rect{df.West + off.X, df.South + off.Y, df.East + off.X, df.North + off.Y}
	switch side {
	case North, South:
		x0, x1 := max(sb.X0, fb.X0), min(sb.X1, fb.X1)
		if x1-x0 < 60 {
			return Rect{}, false
		}
		y0, y1 := sb.Y1+1, fb.Y0-1
		if side == South {
			y0, y1 = fb.Y1+1, sb.Y0-1
		}
		if y1-y0 < 19 {
			return Rect{}, false
		}
		return Rect{x0, y0, x1, y1}, true
	default:
		y0, y1 := max(sb.Y0, fb.Y0), min(sb.Y1, fb.Y1)
		if y1-y0 < 60 {
			return Rect{}, false
		}
		x0, x1 := sb.X1+1, fb.X0-1
		if side == West {
			x0, x1 = fb.X1+1, sb.X0-1
		}
		if x1-x0 < 19 {
			return Rect{}, false
		}
		return Rect{x0, y0, x1, y1}, true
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

// outsideWeight scales contacts with maps outside a raised set, so the set
// keeps one plane and the outside seams take the ramp.
const outsideWeight = 0.3

// HeightContact is one place where a set map meets another placed map in
// the final layout (seam, link or overlap): Step is the median world
// height of In minus Out over the touching walkable cells.
type HeightContact struct {
	In      string  `json:"in"`
	Out     string  `json:"out"`
	InSet   bool    `json:"out_in_set"`
	Samples int     `json:"samples"`     // cut cells (crossing) or sampled walkable cells (contact)
	Source  string  `json:"source"`      // crossing or contact
	Used    bool    `json:"used"`        // a portal pair or plan link (solved for); otherwise reported only
	Before  float64 `json:"step_before"` // signed, In higher when > 0
	After   float64 `json:"step_after"`
}

// contactStep samples walkable cells of a within reach cells of a
// walkable cell of b (world positions from w) and returns the median of
// world height a - b and the sample count.
func contactStep(w *World, a, b string, reach int) (float64, int) {
	if _, ok := w.Pos[b]; !ok {
		return 0, 0
	}
	return contactStepAt(w, a, b, reach, w.Pos[b])
}

// contactStepAt is contactStep with b's origin at pb (world).
func contactStepAt(w *World, a, b string, reach int, pb Pt) (float64, int) {
	ma, mb := w.Maps[a], w.Maps[b]
	pa := w.Pos[a]
	if ma == nil || mb == nil || ma.Walk == nil || mb.Walk == nil {
		return 0, 0
	}
	ra := ma.BBox.Add(pa.X, pa.Y)
	rb := mb.BBox.Add(pb.X, pb.Y)
	grow := Rect{rb.X0 - reach, rb.Y0 - reach, rb.X1 + reach, rb.Y1 + reach}
	in := ra.Intersect(grow)
	if in.Empty() {
		return 0, 0
	}
	var d []float64
	for y := in.Y0; y <= in.Y1; y += 2 {
		for x := in.X0; x <= in.X1; x += 2 {
			ax, ay := x-pa.X, y-pa.Y
			if !ma.walk(ax, ay) {
				continue
			}
			best, bh := reach*reach+1, 0.0
			for dy := -reach; dy <= reach; dy++ {
				for dx := -reach; dx <= reach; dx++ {
					bx, by := x+dx-pb.X, y+dy-pb.Y
					if dx*dx+dy*dy < best && mb.walk(bx, by) {
						best, bh = dx*dx+dy*dy, mb.hgt(bx, by)
					}
				}
			}
			if best <= reach*reach {
				d = append(d, (ma.hgt(ax, ay)+w.Z[a])-(bh+w.Z[b]))
			}
		}
	}
	if len(d) < 10 {
		return 0, len(d)
	}
	return median(d), len(d)
}

// resolveHeightMatch is a height_offset entry with match: in the final
// layout every set map is raised by r so that (a) each matched map meets
// its target at the median contact and (b) the other set maps sit at the
// least-squares level between their contacts (outside maps fixed). Results
// go in WorldDrop as -r so the viewer presets can apply them.
func resolveHeightMatch(w *World, e PlanEntry) PlanResult {
	r := PlanResult{ID: e.ID, Type: e.Type, Request: e.Request, Status: "ok"}
	set := expandMaps(w, e.Maps)
	r.Maps = set
	in := map[string]bool{}
	for _, n := range set {
		in[n] = true
	}
	h := &HeightResult{Maps: set, PerMap: map[string]float64{}, SolvedZ: map[string]float64{}, WorldDrop: map[string]float64{}, Anchor: set[0]}
	if !strings.ContainsAny(e.Maps[0], "*?[") {
		h.Anchor = e.Maps[0]
	}
	type edge struct {
		o    string
		step float64
		wt   float64
	}
	// crossing cuts give the step where a portal pair exists; other
	// contacts (links, overlaps) are sampled; weight = cells, capped
	cross := map[[2]string][2]float64{} // pairKey -> (sum of signed step A-B * cells, cells)
	for _, c := range w.Crossings {
		if c.SeamCells == 0 {
			continue
		}
		k := pairKey(c.A, c.B)
		st := c.SeamDZ + w.Z[c.A] - w.Z[c.B]
		if k[0] != c.A {
			st = -st
		}
		v := cross[k]
		cross[k] = [2]float64{v[0] + st*float64(c.SeamCells), v[1] + float64(c.SeamCells)}
	}
	paired := map[[2]string]bool{}
	for _, pr := range w.Pairs {
		paired[pairKey(pr.A, pr.B)] = true
	}
	adj := map[string][]edge{}
	for _, a := range set {
		for _, b := range sortedKeys(w.Pos) {
			if a == b || (in[b] && b < a) || w.Component[a] != w.Component[b] {
				continue
			}
			var st float64
			var n int
			src := "contact"
			if v, ok := cross[pairKey(a, b)]; ok {
				st, n, src = v[0]/v[1], int(v[1]), "crossing"
				if pairKey(a, b)[0] != a {
					st = -st
				}
			} else if st, n = contactStep(w, a, b, 6); n < 10 {
				continue
			}
			used := paired[pairKey(a, b)]
			h.Contacts = append(h.Contacts, HeightContact{In: a, Out: b, InSet: in[b], Samples: n, Source: src, Used: used, Before: round2(st)})
			if !used {
				continue // overlaps with maps that are not neighbours are reported, not solved for
			}
			wt := 300.0 // the set stays one plane: its own seams are held hard
			if !in[b] {
				wt = math.Min(float64(n), 300) * outsideWeight // outside seams become ramps
			}
			adj[a] = append(adj[a], edge{b, st, wt})
			if in[b] {
				adj[b] = append(adj[b], edge{a, -st, wt})
			}
		}
	}
	raise := map[string]float64{}
	pinned := map[string]bool{}
	for m, t := range e.Match {
		st, n := contactStep(w, m, t, 6)
		if at, ok := e.MatchAt[t]; ok && (n < 10 || w.Component[m] != w.Component[t]) {
			// not placed together (e.g. a teleport-only map): meet it at
			// the given relative origin instead
			st, n = contactStepAt(w, m, t, 6, w.Pos[m].Add(at))
		}
		if n < 10 || !in[m] {
			r.Status, r.Detail = "unresolved", fmt.Sprintf("%s does not touch %s in the layout", m, t)
			return r
		}
		raise[m] = -st
		pinned[m] = true
	}
	for iter := 0; iter < 4000; iter++ {
		move := 0.0
		for _, n := range set {
			if pinned[n] || len(adj[n]) == 0 {
				continue
			}
			s, ws := 0.0, 0.0
			for _, ed := range adj[n] {
				// (h_n + r_n) - (h_o + r_o) = 0  ->  r_n = r_o - step
				s += (raise[ed.o] - ed.step) * ed.wt
				ws += ed.wt
			}
			v := s / ws
			move = math.Max(move, math.Abs(v-raise[n]))
			raise[n] = v
		}
		if move < 1e-4 {
			break
		}
	}
	var parts []string
	for _, n := range set {
		h.SolvedZ[n] = round2(w.Z[n])
		h.WorldDrop[n] = round2(-raise[n])
		parts = append(parts, fmt.Sprintf("%s %+.0f", n, raise[n]))
	}
	var before, after float64
	for i := range h.Contacts {
		c := &h.Contacts[i]
		c.After = round2(c.Before + raise[c.In] - raise[c.Out])
		before += math.Abs(c.Before)
		after += math.Abs(c.After)
	}
	h.Match = true
	r.Height = h
	var tg []string
	for _, m := range sortedKeys(e.Match) {
		tg = append(tg, m+" meets "+e.Match[m])
	}
	r.Detail = fmt.Sprintf("raise (world, final layout; %s): %s; mean |step| over %d contacts %.1f -> %.1f",
		strings.Join(tg, ", "), strings.Join(parts, ", "), len(h.Contacts), before/float64(max(1, len(h.Contacts))), after/float64(max(1, len(h.Contacts))))
	return r
}

// HeightBaseline is the per-map height baseline the height entries and the
// viewer use, with the seam step distribution under each height variant.
type HeightBaseline struct {
	Mode      string             `json:"mode"`
	Plane     map[string]float64 `json:"render_plane"` // the mean/median walkable height removed from each map
	PlanDelta map[string]float64 `json:"plan_drop"`    // deliberate per-map deltas (drop; raise < 0)
	Steps     []SeamStats        `json:"seam_steps"`
	Spread    []PlaneSpread      `json:"plane_spread"`
}

// SeamStats is the |height step| distribution over the crossing cuts.
type SeamStats struct {
	Name   string  `json:"name"`
	N      int     `json:"crossings"`
	Median float64 `json:"median"`
	P90    float64 `json:"p90"`
	Max    float64 `json:"max"`
}

func seamStats(w *World, name string, z map[string]float64) SeamStats {
	var v []float64
	for _, c := range w.Crossings {
		if c.SeamCells == 0 {
			continue
		}
		v = append(v, math.Abs(c.SeamDZ+z[c.A]-z[c.B]))
	}
	s := SeamStats{Name: name, N: len(v)}
	if len(v) == 0 {
		return s
	}
	sort.Float64s(v)
	s.Median = round2(median(v))
	s.P90 = round2(v[min(len(v)-1, int(math.Ceil(0.9*float64(len(v))))-1)])
	s.Max = round2(v[len(v)-1])
	return s
}

// baselineZ is the per-map offset for mode: solved keeps the seam solve,
// mean/median moves each map's walkable heights onto world zero.
func baselineZ(w *World, mode string, skip map[string]bool) map[string]float64 {
	z := map[string]float64{}
	for n := range w.Pos {
		if mode == "solved" {
			z[n] = w.Z[n]
			continue
		}
		if skip[n] {
			z[n] = 0
			continue
		}
		m := w.Maps[n]
		var hs []float64
		var sum float64
		for y := 0; y < m.H; y++ {
			for x := 0; x < m.W; x++ {
				wk := m.walk(x, y)
				if o, ok := m.WalkOrig[y*m.W+x]; ok {
					wk = o != 0
				}
				if _, cut := m.Carved[y*m.W+x]; wk && !cut {
					h := m.hgt(x, y)
					if o, ok := m.Smoothed[y*m.W+x]; ok {
						h = float64(o) // seam blends do not move the baseline
					}
					hs = append(hs, h)
					sum += h
				}
			}
		}
		if len(hs) == 0 {
			continue
		}
		if mode == "median" {
			z[n] = -median(hs)
		} else {
			z[n] = -sum / float64(len(hs))
		}
	}
	return z
}

// planDeltas are the deliberate per-map height deltas (as drops; a raise
// is negative): each lowering entry's first map and every raise entry.
func planDeltas(res []PlanResult) map[string]float64 {
	d := map[string]float64{}
	for _, r := range res {
		h := r.Height
		if h == nil || r.Status != "ok" {
			continue
		}
		if h.Match {
			for k, v := range h.WorldDrop {
				d[k] = v
			}
		} else {
			d[h.Anchor] = h.WorldDrop[h.Anchor]
		}
	}
	return d
}

// anchoredZ solves the per-map offsets that make the crossing cuts meet
// (weight 1 per crossing, as the seam solve) while pulling every map toward
// its normalized plane base[n] with weight lambda, so the world stays level
// around zero and seams still close where the terrain allows.
func anchoredZ(w *World, base map[string]float64, lambda float64) map[string]float64 {
	type link struct {
		o  string
		dz float64
	}
	adj := map[string][]link{}
	for _, c := range w.Crossings {
		if c.SeamCells == 0 {
			continue
		}
		adj[c.A] = append(adj[c.A], link{c.B, c.SeamDZ})
		adj[c.B] = append(adj[c.B], link{c.A, -c.SeamDZ})
	}
	z := map[string]float64{}
	for n, v := range base {
		z[n] = v
	}
	nodes := sortedKeys(base)
	for iter := 0; iter < 4000; iter++ {
		move := 0.0
		for _, n := range nodes {
			s, ws := lambda*base[n], lambda
			for _, l := range adj[n] {
				// Z[o] - Z[n] = dz (n = A)  ->  Z[n] = Z[o] - dz
				s += z[l.o] - l.dz
				ws++
			}
			v := s / ws
			move = math.Max(move, math.Abs(v-z[n]))
			z[n] = v
		}
		if move < 1e-4 {
			break
		}
	}
	return z
}

// PlaneSpread is how far maps' mean walkable heights sit from world zero
// under an offset set z (mean = the normalized offsets).
type PlaneSpread struct {
	Name   string  `json:"name"`
	Median float64 `json:"median"`
	P90    float64 `json:"p90"`
	Max    float64 `json:"max"`
}

func planeSpread(name string, z, mean map[string]float64) PlaneSpread {
	var v []float64
	for n, m := range mean {
		v = append(v, math.Abs(z[n]-m))
	}
	s := PlaneSpread{Name: name}
	if len(v) == 0 {
		return s
	}
	sort.Float64s(v)
	s.Median = round2(median(v))
	s.P90 = round2(v[min(len(v)-1, int(math.Ceil(0.9*float64(len(v))))-1)])
	s.Max = round2(v[len(v)-1])
	return s
}
