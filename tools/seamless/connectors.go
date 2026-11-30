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
}

// connSide is how a new map's ramp is built once the heights are known.
type connSide struct {
	Near, Far string
	Side      Side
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
		sides[c.Name] = connSide{c.Near, c.Far, sd}
		length := h
		if sd == East || sd == West {
			length = w
		}
		r.NewMaps = append(r.NewMaps, NewMapResult{Name: c.Name, W: w, H: h, Origin: org, Shift: off, Overlap: best.group, Before: beforeOv,
			SelfCells: best.own[i], RampFrom: round2(from), RampTo: round2(to), Near: c.Near, Far: c.Far, Side: string(sd), Style: c.Style,
			Grade: round2(math.Abs(to-from) / float64(max(1, length)))})
		r.Anchors = map[string]Pt{}
		r.EstCells += w * h
		parts = append(parts, fmt.Sprintf("%s %dx%d %s of %s toward %s", c.Name, w, h, sd, c.Near, c.Far))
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
	r.Detail = fmt.Sprintf("%d connector fields (%s); the %s side moves as one block by %+d,%+d cells; doubly claimed walkable cells between the two sides %d -> %d, other maps under the new fields %d",
		len(cs), strings.Join(parts, "; "), c0.Far, best.T.X, best.T.Y, beforeOv, best.group, under)
	return r, nms, links, sides
}
