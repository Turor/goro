package main

import (
	"fmt"
	"math"
	"strings"
)

// Connector is one new field of a new_maps entry: it goes on Side of Near,
// between Near and Far, which today share a portal seam.
type Connector struct {
	Name  string `yaml:"name"`
	Near  string `yaml:"near"`
	Far   string `yaml:"far"`
	Side  string `yaml:"side"`
	Style string `yaml:"style,omitempty"` // terrain suggestion (report only)
	// Extend grows Near or Far ("near"/"far") over the gap instead of adding
	// a new field: the strip is reported as that map's new columns/rows.
	Extend string `yaml:"extend,omitempty"`
	// Valley makes the field hills with one walkable channel (Width cells,
	// default 14) from Near's portal toward Far to Far's portal, carved
	// through both maps' border hills too.
	Valley bool `yaml:"valley,omitempty"`
	Width  int  `yaml:"width,omitempty"`
	// Lake (with Valley) floods the field around the channel, which becomes
	// a bridge deck (Width cells) across it; Shore rows next to each joined
	// edge slope down to the water (default 10).
	Lake  bool `yaml:"lake,omitempty"`
	Shore int  `yaml:"shore,omitempty"`
	// Drawn (drawn_edge layouts) re-sizes the field once the world is
	// solved: it abuts Near's and Far's drawn edges where the solver put
	// them (no seam overlap) and spans the overlap of their drawn widths, so
	// the neighbours' own border hills are the valley's flanks.
	Drawn bool `yaml:"drawn,omitempty"`
}

// connSide is how a new map's ramp is built once the heights are known.
type connSide struct {
	Near, Far string
	Side      Side
	Valley    bool
	Width     int
	Entry     string
	Lake      bool
	Shore     int
	Drawn     bool
	From, To  *Pt // channel ends (local on Near / Far) when the pair has no portal crossing
}

// ends is where a connector's channel starts and ends (local on Near/Far).
func (cs connSide) ends(before *World) (Pt, Pt, bool) {
	if a, b, ok := crossingEnds(before, cs.Near, cs.Far); ok {
		return a, b, true
	}
	if cs.From != nil && cs.To != nil {
		return *cs.From, *cs.To, true
	}
	return Pt{}, Pt{}, false
}

// resolveNewMaps places a set of connector fields that together cut the
// world in two: the near/far pairs are taken out of the seam solve (see
// keepPairs), the far side moves as one block by a shift T searched over
// e.Search (DX = world x, DY = world y), and every connector fills the gap
// T opens on its pair. The best T claims the fewest walkable cells twice
// between the two sides plus under the new fields; ties go to the smaller
// shift. before is the world without the plan (where the pairs still touch).
func resolveNewMaps(before, base *World, e PlanEntry) (PlanResult, []*MapInfo, []Link, map[string]connSide) {
	r := PlanResult{ID: e.ID, Type: e.Type, Request: e.Request, Maps: e.Maps, Status: "ok", Regions: map[string]Rect{}}
	fail := func(f string, a ...any) (PlanResult, []*MapInfo, []Link, map[string]connSide) {
		r.Status, r.Detail = "unresolved", fmt.Sprintf(f, a...)
		return r, nil, nil, nil
	}
	if len(e.Connectors) == 0 {
		return fail("new_maps needs connectors")
	}
	cs := e.Connectors
	base = withLoners(before, base, cs)
	nearComp, farComp := -1, -1
	for i, c := range cs {
		if base.Maps[c.Name] != nil {
			return fail("%s already exists", c.Name)
		}
		s, f := base.Maps[c.Near], base.Maps[c.Far]
		if s == nil || f == nil || s.Walk == nil || f.Walk == nil {
			return fail("%s: near/far map not loaded", c.Name)
		}
		if _, ok := base.Pos[c.Near]; !ok {
			return fail("%s: %s not placed", c.Name, c.Near)
		}
		if _, ok := base.Pos[c.Far]; !ok {
			return fail("%s: %s not placed", c.Name, c.Far)
		}
		if _, ok := before.Pos[c.Far]; !ok || before.Component[c.Near] != before.Component[c.Far] {
			return fail("%s: %s and %s are not joined before the plan", c.Name, c.Near, c.Far)
		}
		sd := Side(strings.ToUpper(c.Side))
		if sd != North && sd != South && sd != East && sd != West {
			return fail("%s: side must be N, S, E or W", c.Name)
		}
		if x := strings.ToLower(c.Extend); x != "" && x != "near" && x != "far" {
			return fail("%s: extend must be near or far", c.Name)
		}
		if i == 0 {
			nearComp, farComp = base.Component[c.Near], base.Component[c.Far]
		}
		if base.Component[c.Near] != nearComp || base.Component[c.Far] != farComp {
			return fail("%s: the connectors do not cut the world in two (%s/%s are in other groups)", c.Name, c.Near, c.Far)
		}
	}
	if nearComp == farComp {
		return fail("the near and far sides are still joined by other portals after taking out the connector pairs")
	}
	ov := e.SeamOverlap
	if ov == 0 {
		ov = 10
	}
	sr := OffsetSearch{DX: [2]int{-200, 200}, DY: [2]int{-200, 200}, Step: 20}
	if e.Search != nil {
		sr = *e.Search
		if sr.Step <= 0 {
			sr.Step = 20
		}
	}
	// S0: the far block's base shift that restores the touching layout
	c0 := cs[0]
	s0 := base.Pos[c0.Near].Add(before.Pos[c0.Far].Sub(before.Pos[c0.Near])).Sub(base.Pos[c0.Far])
	offOf := func(c Connector, T Pt) Pt { // far origin in near's frame
		return base.Pos[c.Far].Add(s0).Add(T).Sub(base.Pos[c.Near])
	}
	clearW := 0
	if cl := e.Clear; cl != nil {
		ma, mb := base.Maps[cl.A], base.Maps[cl.B]
		_, okA := base.Pos[cl.A]
		_, okB := base.Pos[cl.B]
		if ma == nil || mb == nil || !okA || !okB || base.Component[cl.A] != farComp || base.Component[cl.B] != nearComp {
			return fail("clear: %s must be placed on the far side and %s on the near side", cl.A, cl.B)
		}
		pa, pb := base.Pos[cl.A].Add(s0), base.Pos[cl.B]
		ra := Rect{pa.X, pa.Y, pa.X + ma.W - 1, pa.Y + ma.H - 1}
		rb := Rect{pb.X, pb.Y, pb.X + mb.W - 1, pb.Y + mb.H - 1}
		in := ra.Intersect(rb)
		if in.Empty() {
			return fail("clear: %s and %s do not overlap in the restored layout", cl.A, cl.B)
		}
		var ca, cb int
		switch strings.ToLower(cl.Axis) {
		case "x":
			clearW, ca, cb = in.X1-in.X0+1, ra.X0+ra.X1, rb.X0+rb.X1
		case "y":
			clearW, ca, cb = in.Y1-in.Y0+1, ra.Y0+ra.Y1, rb.Y0+rb.Y1
		default:
			return fail("clear: axis must be x or y")
		}
		v := clearW + cl.Margin
		if ca < cb {
			v = -v
		}
		if strings.ToLower(cl.Axis) == "x" {
			sr.DX = [2]int{v, v}
		} else {
			sr.DY = [2]int{v, v}
		}
	}
	type cand struct {
		T            Pt
		score, group int
		miss         int // cells off the Align relation
		own          []int
		rects        []Rect
	}
	var best *cand
	for dy := sr.DY[0]; dy <= sr.DY[1]; dy += sr.Step {
		for dx := sr.DX[0]; dx <= sr.DX[1]; dx += sr.Step {
			T := Pt{dx, dy}
			cd := cand{T: T}
			ok := true
			for _, c := range cs {
				rect, good := gapRect(base.Maps[c.Near], base.Maps[c.Far], offOf(c, T), Side(strings.ToUpper(c.Side)), ov)
				if !good {
					ok = false
					break
				}
				o := rectWalkOverlap(base, rect, c.Near, c.Far, offOf(c, T))
				if e.RectWeight > 0 {
					o += int(e.RectWeight * float64(rectAreaOverlap(base, rect, c.Near, c.Far, offOf(c, T))))
				}
				cd.rects = append(cd.rects, rect)
				cd.own = append(cd.own, o)
				cd.score += o
			}
			if !ok {
				continue
			}
			cd.group = groupOverlap(base, c0.Near, c0.Far, offOf(c0, T))
			cd.score += cd.group
			if al := e.Align; al != nil {
				d := base.Pos[al.B].Add(s0).Add(T).Sub(base.Pos[al.A]).Sub(al.Offset)
				cd.miss = abs(d.X) + abs(d.Y)
				cd.score += int(al.Weight * float64(cd.miss))
			}
			if best == nil || cd.score < best.score || (cd.score == best.score && abs(T.X)+abs(T.Y) < abs(best.T.X)+abs(best.T.Y)) {
				cc := cd
				best = &cc
			}
		}
	}
	if best == nil {
		return fail("no shift in dx %v dy %v opens a gap of at least 20 cells on every connector pair", sr.DX, sr.DY)
	}
	beforeOv := groupOverlap(base, c0.Near, c0.Far, offOf(c0, Pt{}))
	var nms []*MapInfo
	var links []Link
	sides := map[string]connSide{}
	var parts []string
	for i, c := range cs {
		rect := best.rects[i]
		w, h := rect.X1-rect.X0+1, rect.Y1-rect.Y0+1
		nm := &MapInfo{Name: c.Name, Class: "field", W: w, H: h, HasGAT: true, Walk: make([]byte, w*h), Height: make([]float32, w*h)}
		nm.BBox = Rect{0, 0, w - 1, h - 1}
		sd := Side(strings.ToUpper(c.Side))
		from := edgeHeight(base.Maps[c.Near], sd, base.Z[c.Near])
		to := edgeHeight(base.Maps[c.Far], opposite(sd), base.Z[c.Far])
		fillRamp(nm, sd, from, to)
		nm.Walkable = w * h
		org := Pt{rect.X0, rect.Y0}
		off := offOf(c, best.T)
		links = append(links, Link{ID: fmt.Sprintf("%s-%da", e.ID, i+1), A: c.Name, B: c.Near, Offset: Pt{-org.X, -org.Y}},
			Link{ID: fmt.Sprintf("%s-%db", e.ID, i+1), A: c.Name, B: c.Far, Offset: off.Sub(org)})
		nms = append(nms, nm)
		sides[c.Name] = connSide{Near: c.Near, Far: c.Far, Side: sd, Valley: c.Valley, Width: c.Width, Entry: e.ID, Lake: c.Lake, Shore: c.Shore, Drawn: c.Drawn}
		length := h
		if sd == East || sd == West {
			length = w
		}
		nr := NewMapResult{Name: c.Name, W: w, H: h, Origin: org, Shift: off, Overlap: best.group, Before: beforeOv,
			SelfCells: best.own[i], RampFrom: round2(from), RampTo: round2(to), Near: c.Near, Far: c.Far, Side: string(sd), Style: c.Style,
			Grade: round2(math.Abs(to-from) / float64(max(1, length))), Valley: c.Valley}
		r.EstCells += w * h
		if x := strings.ToLower(c.Extend); x != "" {
			ext := extensionOf(base, c, sd, x, rect, off, ov)
			nr.Extension = &ext
			parts = append(parts, fmt.Sprintf("%s grows %s by %d cells (%dx%d -> %dx%d, existing coordinates shift %+d,%+d; %d of its %d edge rows there are walkable)",
				ext.Map, ext.Side, ext.Grow, ext.OldW, ext.OldH, ext.NewW, ext.NewH, ext.CoordShift.X, ext.CoordShift.Y, ext.EdgeWalkRows, ext.Rows))
		} else {
			parts = append(parts, fmt.Sprintf("%s %dx%d %s of %s toward %s", c.Name, w, h, sd, c.Near, c.Far))
		}
		r.NewMaps = append(r.NewMaps, nr)
	}
	r.Anchors = map[string]Pt{}
	for _, nm := range nms {
		r.Anchors[nm.Name] = Pt{nm.W / 2, nm.H / 2}
	}
	r.Offset = &best.T
	if al := e.Align; al != nil {
		if _, ok := base.Pos[al.A]; !ok || base.Component[al.A] != nearComp || base.Component[al.B] != farComp {
			return fail("align: %s must be on the near side and %s on the far side", al.A, al.B)
		}
		parts = append(parts, fmt.Sprintf("%s lands %d cells from its wanted spot in %s's frame (%d,%d: %s)", al.B, best.miss, al.A, al.Offset.X, al.Offset.Y, al.Why))
	}
	under := 0
	for _, o := range best.own {
		under += o
	}
	if e.Clear != nil {
		parts = append(parts, fmt.Sprintf("the %s shift is the %d-cell %s overlap of %s with %s (+%d margin)", strings.ToLower(e.Clear.Axis), clearW, strings.ToLower(e.Clear.Axis), e.Clear.A, e.Clear.B, e.Clear.Margin))
	}
	r.Detail = fmt.Sprintf("%d connector fields (%s); the %s side moves as one block by %+d,%+d cells; doubly claimed walkable cells between the two sides %d -> %d, other maps under the new fields %d",
		len(cs), strings.Join(parts, "; "), c0.Far, best.T.X, best.T.Y, beforeOv, best.group, under)
	return r, nms, links, sides
}

// Extension describes a connector strip folded into an existing map.
type Extension struct {
	Map          string `json:"map"`
	Side         string `json:"side"`       // the edge that grows
	Grow         int    `json:"grow_cells"` // new columns/rows outside the old map
	OldW         int    `json:"old_w"`
	OldH         int    `json:"old_h"`
	NewW         int    `json:"new_w"`
	NewH         int    `json:"new_h"`
	CoordShift   Pt     `json:"coord_shift"`   // added to every existing cell coordinate (warps, NPCs, spawns) when it grows west/south
	Rows         int    `json:"rows"`          // length of the strip along the edge
	EdgeWalkRows int    `json:"edge_walkable"` // of those, rows whose outermost walkable cell is within 8 cells of the edge
	MaxSize      bool   `json:"within_max_map_size"`
}

// extensionOf works out how map Near or Far grows to cover rect (in Near's
// frame); off is Far's origin in Near's frame.
func extensionOf(base *World, c Connector, sd Side, which string, rect Rect, off Pt, ov int) Extension {
	name, side, frame := c.Near, sd, Pt{}
	if which == "far" {
		name, side, frame = c.Far, opposite(sd), off
	}
	m := base.Maps[name]
	r := Rect{rect.X0 - frame.X, rect.Y0 - frame.Y, rect.X1 - frame.X, rect.Y1 - frame.Y} // in the grown map's frame
	e := Extension{Map: name, Side: string(side), OldW: m.W, OldH: m.H, NewW: m.W, NewH: m.H}
	var lo, hi int // strip span along the edge, clamped to the map
	switch side {
	case East:
		e.Grow = r.X1 + 1 - m.W
		e.NewW += e.Grow
		lo, hi = r.Y0, r.Y1
	case West:
		e.Grow = -r.X0
		e.NewW += e.Grow
		e.CoordShift = Pt{e.Grow, 0}
		lo, hi = r.Y0, r.Y1
	case North:
		e.Grow = r.Y1 + 1 - m.H
		e.NewH += e.Grow
		lo, hi = r.X0, r.X1
	default:
		e.Grow = -r.Y0
		e.NewH += e.Grow
		e.CoordShift = Pt{0, e.Grow}
		lo, hi = r.X0, r.X1
	}
	lo, hi = max(lo, 0), min(hi, map[bool]int{true: m.H - 1, false: m.W - 1}[side == East || side == West])
	for k := lo; k <= hi; k++ {
		e.Rows++
		for d := 0; d < 8; d++ {
			x, y := m.W-1-d, k
			switch side {
			case West:
				x = d
			case North:
				x, y = k, m.H-1-d
			case South:
				x, y = k, d
			}
			if m.Walk[y*m.W+x] != 0 {
				e.EdgeWalkRows++
				break
			}
		}
	}
	e.MaxSize = e.NewW*e.NewH <= 512*512
	_ = ov
	return e
}

// withLoners returns base with every connector far map that lost its only
// seam (so the solve did not place it) placed alone as its own group, at
// origin 0,0; the search then moves it like any far block.
func withLoners(before, base *World, cs []Connector) *World {
	var add []string
	for _, c := range cs {
		if _, ok := base.Pos[c.Far]; ok {
			continue
		}
		if _, ok := before.Pos[c.Far]; !ok || base.Maps[c.Far] == nil || base.Maps[c.Far].Walk == nil {
			continue
		}
		add = append(add, c.Far)
	}
	if len(add) == 0 {
		return base
	}
	w := *base
	w.Pos, w.Component = map[string]Pt{}, map[string]int{}
	for k, v := range base.Pos {
		w.Pos[k] = v
	}
	for k, v := range base.Component {
		w.Component[k] = v
	}
	w.Components = append([][]string(nil), base.Components...)
	for _, n := range add {
		w.Pos[n] = Pt{}
		w.Component[n] = len(w.Components)
		w.Components = append(w.Components, []string{n})
	}
	return &w
}

// rectAreaOverlap is how many cells of rect (in sn's frame) lie over other
// placed maps' rectangles (both groups, the far group moved to off).
func rectAreaOverlap(base *World, rect Rect, sn, fn string, off Pt) int {
	gs, gf := base.Component[sn], base.Component[fn]
	n := 0
	count := func(comp int, frame Pt) {
		for _, m := range base.Components[comp] {
			if m == sn || m == fn {
				continue
			}
			mi := base.Maps[m]
			p := base.Pos[m].Sub(frame)
			in := rect.Intersect(Rect{p.X, p.Y, p.X + mi.W - 1, p.Y + mi.H - 1})
			if !in.Empty() {
				n += (in.X1 - in.X0 + 1) * (in.Y1 - in.Y0 + 1)
			}
		}
	}
	count(gs, base.Pos[sn])
	if gf != gs {
		count(gf, base.Pos[fn].Sub(off))
	}
	return n
}
