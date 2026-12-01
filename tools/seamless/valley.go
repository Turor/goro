package main

import (
	"container/heap"
	"fmt"
	"image"
	"image/color"
	"math"
	"sort"
	"strings"
)

// Valleys: walkable channels carved through the hills between two maps
// (a portal seam, or a connector field between its near and far map), and
// the pathfinding check that every join can be walked.

// CarveResult is one carved join.
type CarveResult struct {
	Entry      string         `json:"entry"`
	Join       string         `json:"join"`
	Kind       string         `json:"kind"` // seam (portal pair) or valley (connector field)
	Maps       []string       `json:"maps"`
	From       Pt             `json:"from"` // world cells
	To         Pt             `json:"to"`
	Route      int            `json:"route_cells"`  // centre line length
	CarvedRun  int            `json:"carved_route"` // centre line cells that were blocked
	Width      int            `json:"width"`
	Cells      map[string]int `json:"carved_cells"` // per map, cells made walkable
	HeightFrom float64        `json:"height_from"`
	HeightTo   float64        `json:"height_to"`
	MaxGrade   float64        `json:"max_grade"` // steepest carved stretch (height per cell)
	Lake       *LakeResult    `json:"lake,omitempty"`
}

// PathCheck is one A* walk between two maps over their walkable cells.
type PathCheck struct {
	Entry    string   `json:"entry"`
	Join     string   `json:"join"`
	Kind     string   `json:"kind"`
	Maps     []string `json:"maps"`
	From     Pt       `json:"from"`
	To       Pt       `json:"to"`
	Found    bool     `json:"found"`
	Steps    int      `json:"steps"`
	Direct   int      `json:"direct_cells"` // octile distance
	MaxStep  float64  `json:"max_height_step"`
	MaxAt    Pt       `json:"max_step_at"` // world cell of the steepest step
	Carved   int      `json:"carved_cells_on_path"`
	Expanded int      `json:"expanded"`
}

// RegionOverlap sums doubly claimed space between maps of a region that are
// not neighbours (no seam, link or connector between them).
type RegionOverlap struct {
	Pairs     int            `json:"pairs"`
	Walkable  int            `json:"walkable_cells"`
	Area      int            `json:"rect_area_cells"`
	PerPair   map[string]int `json:"per_pair_walkable"`
	PerPairRA map[string]int `json:"per_pair_rect_area"`
}

// valleyJoin is a join to carve and check.
type valleyJoin struct {
	entry, kind string
	maps        []string // walk order: near, [connector], far
	from, to    Pt       // local cells on maps[0] and maps[len-1]
	width       int
	conn        string  // connector field (all hills but the channel)
	road        bool    // mark the whole centre line (width cells) as road
	wind        float64 // meander: extra cost from a smooth noise field
}

func (j valleyJoin) name() string { return strings.Join(j.maps, " - ") }

func (j valleyJoin) worldEnds(w *World) (Pt, Pt) {
	a, b := j.maps[0], j.maps[len(j.maps)-1]
	return w.Pos[a].Add(j.from), w.Pos[b].Add(j.to)
}

// crossingEnds is where each map's portal toward the other drops you
// (local cells), from any crossing between a and b in w.
func crossingEnds(w *World, a, b string) (Pt, Pt, bool) {
	for _, c := range w.Crossings {
		switch {
		case c.A == a && c.B == b:
			return c.ArriveA, c.ArriveB, true
		case c.A == b && c.B == a:
			return c.ArriveB, c.ArriveA, true
		}
	}
	return Pt{}, Pt{}, false
}

// cellGrid is the union of some maps' cells in world coordinates.
type cellGrid struct {
	w     *World
	maps  []*MapInfo
	pos   []Pt
	z     []float64
	r     Rect // world, inclusive
	width int
}

func newCellGrid(w *World, z map[string]float64, names []string) *cellGrid {
	g := &cellGrid{w: w, r: Rect{math.MaxInt32, math.MaxInt32, math.MinInt32, math.MinInt32}}
	for _, n := range names {
		m := w.Maps[n]
		p := w.Pos[n]
		g.maps = append(g.maps, m)
		g.pos = append(g.pos, p)
		g.z = append(g.z, z[n])
		g.r = Rect{min(g.r.X0, p.X), min(g.r.Y0, p.Y), max(g.r.X1, p.X+m.W-1), max(g.r.Y1, p.Y+m.H-1)}
	}
	g.width = g.r.X1 - g.r.X0 + 1
	return g
}

func (g *cellGrid) idx(p Pt) int { return (p.Y-g.r.Y0)*g.width + p.X - g.r.X0 }
func (g *cellGrid) at(i int) Pt  { return Pt{g.r.X0 + i%g.width, g.r.Y0 + i/g.width} }
func (g *cellGrid) size() int    { return g.width * (g.r.Y1 - g.r.Y0 + 1) }
func (g *cellGrid) in(p Pt) bool {
	return p.X >= g.r.X0 && p.Y >= g.r.Y0 && p.X <= g.r.X1 && p.Y <= g.r.Y1
}

// covered reports whether any map has a cell at p; walk whether any map
// is walkable there, with the world height closest to ref.
func (g *cellGrid) covered(p Pt) bool {
	for k, m := range g.maps {
		q := p.Sub(g.pos[k])
		if q.X >= 0 && q.Y >= 0 && q.X < m.W && q.Y < m.H {
			return true
		}
	}
	return false
}

func (g *cellGrid) walk(p Pt, ref float64) (bool, float64, bool) {
	ok, best, carved := false, 0.0, false
	for k, m := range g.maps {
		q := p.Sub(g.pos[k])
		if !m.walk(q.X, q.Y) {
			continue
		}
		h := g.z[k] + m.hgt(q.X, q.Y)
		if !ok || math.Abs(h-ref) < math.Abs(best-ref) {
			ok, best = true, h
			_, carved = m.Carved[q.Y*m.W+q.X]
		}
	}
	return ok, best, carved
}

type pqItem struct {
	i int
	f float64
}
type pq []pqItem

func (q pq) Len() int            { return len(q) }
func (q pq) Less(a, b int) bool  { return q[a].f < q[b].f }
func (q pq) Swap(a, b int)       { q[a], q[b] = q[b], q[a] }
func (q *pq) Push(x interface{}) { *q = append(*q, x.(pqItem)) }
func (q *pq) Pop() interface{} {
	o := *q
	it := o[len(o)-1]
	*q = o[:len(o)-1]
	return it
}

var nbr8 = []Pt{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {1, 1}, {1, -1}, {-1, 1}, {-1, -1}}

func octile(a, b Pt) float64 {
	dx, dy := math.Abs(float64(a.X-b.X)), math.Abs(float64(a.Y-b.Y))
	return math.Max(dx, dy) + (math.Sqrt2-1)*math.Min(dx, dy)
}

// astar searches a..b; cost(p) < 0 blocks p, otherwise it is the cell's
// entry cost (1 = plain walking). Diagonals may not cut a blocked corner.
func (g *cellGrid) astar(a, b Pt, cost func(Pt) float64) ([]Pt, int) {
	n := g.size()
	gs := make([]float32, n)
	for i := range gs {
		gs[i] = -1
	}
	from := make([]int32, n)
	done := make([]bool, n)
	q := &pq{}
	ai, bi := g.idx(a), g.idx(b)
	gs[ai] = 0
	heap.Push(q, pqItem{ai, octile(a, b)})
	exp := 0
	for q.Len() > 0 {
		it := heap.Pop(q).(pqItem)
		if done[it.i] {
			continue
		}
		done[it.i] = true
		exp++
		if it.i == bi {
			var path []Pt
			for i := bi; ; i = int(from[i]) {
				path = append(path, g.at(i))
				if i == ai {
					break
				}
			}
			for l, r := 0, len(path)-1; l < r; l, r = l+1, r-1 {
				path[l], path[r] = path[r], path[l]
			}
			return path, exp
		}
		p := g.at(it.i)
		for _, d := range nbr8 {
			o := p.Add(d)
			if !g.in(o) {
				continue
			}
			c := cost(o)
			if c < 0 {
				continue
			}
			step := 1.0
			if d.X != 0 && d.Y != 0 {
				if cost(Pt{p.X + d.X, p.Y}) < 0 || cost(Pt{p.X, p.Y + d.Y}) < 0 {
					continue
				}
				step = math.Sqrt2
			}
			oi := g.idx(o)
			ng := float64(gs[it.i]) + step*c
			if gs[oi] >= 0 && float64(gs[oi]) <= ng {
				continue
			}
			gs[oi] = float32(ng)
			from[oi] = int32(it.i)
			heap.Push(q, pqItem{oi, ng + octile(o, b)})
		}
	}
	return nil, exp
}

// snapWalk moves p (world) to the nearest walkable cell of map n within r.
func snapWalk(w *World, n string, p Pt, r int) Pt {
	m := w.Maps[n]
	q := p.Sub(w.Pos[n])
	if m.walk(q.X, q.Y) {
		return p
	}
	best, bd := p, r*r+1
	for dy := -r; dy <= r; dy++ {
		for dx := -r; dx <= r; dx++ {
			if dx*dx+dy*dy < bd && m.walk(q.X+dx, q.Y+dy) {
				best, bd = p.Add(Pt{dx, dy}), dx*dx+dy*dy
			}
		}
	}
	return best
}

// carveJoin routes a centre line from j's start to its end over the join
// maps' cells (walkable 1, a connector's hills 2, other hills 8, cells
// other placed maps walk on +40) and makes every blocked stretch walkable
// with a width-cell channel whose height runs linearly between the
// walkable ground at both ends of the stretch.
func carveJoin(w *World, z map[string]float64, j valleyJoin) CarveResult {
	res := CarveResult{Entry: j.entry, Join: j.name(), Kind: j.kind, Maps: j.maps, Width: j.width, Cells: map[string]int{}}
	g := newCellGrid(w, z, j.maps)
	a, b := j.worldEnds(w)
	a, b = snapWalk(w, j.maps[0], a, 12), snapWalk(w, j.maps[len(j.maps)-1], b, 12)
	res.From, res.To = a, b
	others := map[string]bool{}
	for _, n := range j.maps {
		others[n] = true
	}
	var outside []string // placed maps of the same group overlapping the grid
	for n, p := range w.Pos {
		m := w.Maps[n]
		if others[n] || m.Walk == nil || w.Component[n] != w.Component[j.maps[0]] {
			continue
		}
		if !g.r.Intersect(Rect{p.X, p.Y, p.X + m.W - 1, p.Y + m.H - 1}).Empty() {
			outside = append(outside, n)
		}
	}
	sort.Strings(outside)
	og := newCellGrid(w, z, outside)
	isConn := func(p Pt) bool {
		if j.conn == "" {
			return false
		}
		m, q := w.Maps[j.conn], p.Sub(w.Pos[j.conn])
		return q.X >= 0 && q.Y >= 0 && q.X < m.W && q.Y < m.H
	}
	cost := func(p Pt) float64 {
		if !g.covered(p) {
			return -1
		}
		c := 8.0
		if ok, _, _ := g.walk(p, 0); ok {
			c = 1
		} else if noCarveAt(w, j.maps, p) {
			return -1
		} else if isConn(p) {
			c = 2
		}
		if j.wind > 0 {
			c += j.wind * valueNoise(p, 23, 7)
		}
		if len(outside) > 0 {
			if ok, _, _ := og.walk(p, 0); ok {
				c += 40
			}
		}
		return c
	}
	path, _ := g.astar(a, b, cost)
	if path == nil {
		return res
	}
	res.Route = len(path)
	// heights along the centre line: walkable cells keep theirs, blocked
	// stretches interpolate between their walkable ends
	hs := make([]float64, len(path))
	blocked := make([]bool, len(path))
	ref := 0.0
	if _, h, _ := g.walk(a, 0); true {
		ref = h
	}
	for i, p := range path {
		if ok, h, _ := g.walk(p, ref); ok {
			hs[i], ref = h, h
		} else {
			blocked[i] = true
		}
	}
	for i := 0; i < len(path); {
		if !blocked[i] {
			i++
			continue
		}
		k := i
		for k < len(path) && blocked[k] {
			k++
		}
		h0, h1 := hs[max(i-1, 0)], hs[min(k, len(path)-1)]
		if i == 0 {
			h0 = h1
		}
		if k == len(path) {
			h1 = h0
		}
		n := k - i + 1
		for t := i; t < k; t++ {
			hs[t] = h0 + (h1-h0)*float64(t-i+1)/float64(n)
		}
		res.MaxGrade = math.Max(res.MaxGrade, round2(math.Abs(h1-h0)/float64(n)))
		res.CarvedRun += k - i
		i = k
	}
	// brush: a disc of width/2 around every blocked centre cell (and every
	// connector cell, so the valley floor keeps its width)
	hw := float64(j.width) / 2
	r := int(math.Ceil(hw))
	type cut struct {
		h float64
	}
	cuts := map[Pt]cut{}
	if j.road {
		markRoad(w, j.maps, path, j.width)
	}
	for i, p := range path {
		if !blocked[i] && !isConn(p) {
			continue
		}
		for dy := -r; dy <= r; dy++ {
			for dx := -r; dx <= r; dx++ {
				if float64(dx*dx+dy*dy) > hw*hw {
					continue
				}
				c := p.Add(Pt{dx, dy})
				if _, ok := cuts[c]; !ok {
					cuts[c] = cut{hs[i]}
				}
			}
		}
	}
	for _, n := range j.maps {
		m, p0 := w.Maps[n], w.Pos[n]
		for c, ct := range cuts {
			q := c.Sub(p0)
			if q.X < 0 || q.Y < 0 || q.X >= m.W || q.Y >= m.H || m.walk(q.X, q.Y) {
				continue
			}
			if len(outside) > 0 {
				if ok, _, _ := og.walk(c, 0); ok {
					continue // never open a cell another map walks on (it stays that map's)
				}
			}
			i := q.Y*m.W + q.X
			if m.NoCarve[i] {
				continue
			}
			if m.Carved == nil {
				m.Carved = map[int]float32{}
			}
			m.Carved[i] = m.Height[i]
			m.Walk[i] = 1
			m.Height[i] = float32(ct.h - z[n])
			m.Walkable++
			m.BBox = Rect{min(m.BBox.X0, q.X), min(m.BBox.Y0, q.Y), max(m.BBox.X1, q.X), max(m.BBox.Y1, q.Y)}
			res.Cells[n]++
		}
	}
	res.HeightFrom, res.HeightTo = round2(hs[0]), round2(hs[len(hs)-1])
	return res
}

// valleyHills turns a connector field into hills: every cell is blocked
// except later carves; heights follow the field's ramp plus a bank.
func valleyHills(nm *MapInfo) {
	for i := range nm.Walk {
		nm.Walk[i] = 0
	}
	nm.Walkable = 0
	nm.BBox = Rect{nm.W, nm.H, -1, -1}
}

// valleyBanks raises a connector's blocked cells into banks that climb
// from the nearest valley floor: +0.5 per cell, at most +8.
func valleyBanks(nm *MapInfo) {
	n := nm.W * nm.H
	dist := make([]int, n)
	floor := make([]float32, n)
	var q []int
	for i := 0; i < n; i++ {
		dist[i] = -1
		if nm.Walk[i] != 0 {
			dist[i], floor[i] = 0, nm.Height[i]
			q = append(q, i)
		}
	}
	for len(q) > 0 {
		i := q[0]
		q = q[1:]
		x, y := i%nm.W, i/nm.W
		for _, d := range nbr8[:4] {
			ox, oy := x+d.X, y+d.Y
			if ox < 0 || oy < 0 || ox >= nm.W || oy >= nm.H {
				continue
			}
			o := oy*nm.W + ox
			if dist[o] >= 0 {
				continue
			}
			dist[o], floor[o] = dist[i]+1, floor[i]
			q = append(q, o)
		}
	}
	for i := 0; i < n; i++ {
		if nm.Walk[i] == 0 && dist[i] > 0 {
			nm.Height[i] = floor[i] + float32(math.Min(8, 0.5*float64(dist[i])))
		}
	}
}

// checkJoin walks j over the join maps' walkable cells with A* (8-way, no
// corner cutting) from its start to its end.
func checkJoin(w *World, z map[string]float64, j valleyJoin) PathCheck {
	pc := PathCheck{Entry: j.entry, Join: j.name(), Kind: j.kind, Maps: j.maps}
	g := newCellGrid(w, z, j.maps)
	a, b := j.worldEnds(w)
	a, b = snapWalk(w, j.maps[0], a, 12), snapWalk(w, j.maps[len(j.maps)-1], b, 12)
	pc.From, pc.To = a, b
	pc.Direct = int(math.Round(octile(a, b)))
	cost := func(p Pt) float64 {
		if ok, _, _ := g.walk(p, 0); ok {
			return 1
		}
		return -1
	}
	if cost(a) < 0 || cost(b) < 0 {
		return pc
	}
	path, exp := g.astar(a, b, cost)
	pc.Expanded = exp
	if path == nil {
		return pc
	}
	pc.Found, pc.Steps = true, len(path)
	_, ref, _ := g.walk(a, 0)
	for _, p := range path[1:] {
		_, h, carved := g.walk(p, ref)
		if d := math.Abs(h - ref); d > pc.MaxStep {
			pc.MaxStep, pc.MaxAt = d, p
		}
		if carved {
			pc.Carved++
		}
		ref = h
	}
	pc.MaxStep = round2(pc.MaxStep)
	return pc
}

// regionOverlap measures doubly claimed space among the region's maps that
// are not neighbours in w.
func regionOverlap(w *World, region []string) RegionOverlap {
	nb := map[[2]string]bool{}
	for _, p := range w.Pairs {
		nb[pairKey(p.A, p.B)] = true
	}
	ro := RegionOverlap{PerPair: map[string]int{}, PerPairRA: map[string]int{}}
	for i, a := range region {
		pa, ok := w.Pos[a]
		ma := w.Maps[a]
		if !ok || ma == nil || ma.Walk == nil {
			continue
		}
		for _, b := range region[i+1:] {
			pb, ok := w.Pos[b]
			mb := w.Maps[b]
			if !ok || mb == nil || mb.Walk == nil || nb[pairKey(a, b)] || w.Component[a] != w.Component[b] {
				continue
			}
			in := Rect{pa.X, pa.Y, pa.X + ma.W - 1, pa.Y + ma.H - 1}.Intersect(Rect{pb.X, pb.Y, pb.X + mb.W - 1, pb.Y + mb.H - 1})
			if in.Empty() {
				continue
			}
			area := (in.X1 - in.X0 + 1) * (in.Y1 - in.Y0 + 1)
			cells := 0
			for y := in.Y0; y <= in.Y1; y++ {
				for x := in.X0; x <= in.X1; x++ {
					if ma.walk(x-pa.X, y-pa.Y) && mb.walk(x-pb.X, y-pb.Y) {
						cells++
					}
				}
			}
			k := a + " / " + b
			ro.Pairs++
			ro.Area += area
			ro.Walkable += cells
			ro.PerPairRA[k] = area
			if cells > 0 {
				ro.PerPair[k] = cells
			}
		}
	}
	return ro
}

// CarveRegion is the result of a carve_region entry.
type CarveRegion struct {
	Maps   []string      `json:"maps"`
	Carves []CarveResult `json:"carves"`
	Paths  []PathCheck   `json:"paths"`
	// SeamsBefore walks the portal seams before they are carved
	SeamsBefore []PathCheck   `json:"seams_before_carving"`
	Overlap     RegionOverlap `json:"overlap"`
	Passed      int           `json:"paths_passed"`
	// Smooth is the terrain blend at every seam of the joins (smooth > 0)
	Smooth            []SeamSmooth `json:"smooth,omitempty"`
	PathsBeforeSmooth []PathCheck  `json:"paths_before_smooth,omitempty"`
}

func (c CarveRegion) summary() string {
	var fail []string
	cells := 0
	for _, cv := range c.Carves {
		for _, v := range cv.Cells {
			cells += v
		}
	}
	for _, p := range c.Paths {
		if !p.Found {
			fail = append(fail, p.Join)
		}
	}
	s := fmt.Sprintf("%d joins carved (%d cells made walkable); A* walks %d/%d joins; non-neighbour overlap in the region %d walkable cells, %d cells of map rectangles over %d pairs",
		len(c.Carves), cells, c.Passed, len(c.Paths), c.Overlap.Walkable, c.Overlap.Area, c.Overlap.Pairs)
	if len(c.Smooth) > 0 {
		var b, a float64
		cells := 0
		for _, sm := range c.Smooth {
			b, a = math.Max(b, sm.Before.MaxStep), math.Max(a, sm.After.MaxStep)
			cells += sm.Cells
		}
		s += fmt.Sprintf("; %d seams blended (%d cells), max seam step %.2f -> %.2f", len(c.Smooth), cells, b, a)
	}
	if len(fail) > 0 {
		s += "; NOT walkable: " + strings.Join(fail, ", ")
	}
	return s
}

// carveValleys builds the valley connector fields and carves the seams of
// every carve_region entry (in place on the maps); it reports whether any
// cell changed.
func carveValleys(p *PlanFile, res []PlanResult, before, w *World, z map[string]float64, newMaps []*MapInfo, sides map[string]connSide) bool {
	changed := false
	for _, nm := range newMaps {
		cs := sides[nm.Name]
		if !cs.Valley {
			continue
		}
		fa, fb, ok := cs.ends(before)
		if _, placed := w.Pos[nm.Name]; !ok || !placed {
			continue
		}
		wd := cs.Width
		if wd <= 0 {
			wd = 14
		}
		valleyHills(nm)
		ramp := append([]float32(nil), nm.Height...)
		cr := carveJoin(w, z, valleyJoin{entry: cs.Entry, kind: "valley", maps: []string{cs.Near, nm.Name, cs.Far}, from: fa, to: fb, width: wd, conn: nm.Name})
		valleyBanks(nm)
		if cs.Lake {
			sh := cs.Shore
			if sh <= 0 {
				sh = 10
			}
			cr.Lake = makeLake(nm, cs.Side, ramp, sh)
		}
		changed = true
		for i := range res {
			if res[i].ID == cs.Entry {
				res[i].Carves = append(res[i].Carves, cr)
			}
		}
	}
	for i, e := range p.Entries {
		if e.Type != "carve_region" {
			continue
		}
		reg := &CarveRegion{Maps: expandMaps(w, e.Maps)}
		res[i].Region = reg
		for _, j := range regionJoins(e, reg.Maps, w, before, sides) {
			if j.kind != "seam" && j.kind != "path" && !(j.kind == "connector" && e.Roads) {
				continue
			}
			reg.SeamsBefore = append(reg.SeamsBefore, checkJoin(w, z, j))
			if e.CheckOnly {
				continue
			}
			cr := carveJoin(w, z, j)
			reg.Carves = append(reg.Carves, cr)
			changed = true
		}
	}
	return changed
}

// regionJoins lists a carve_region's joins: every portal seam between two
// region maps and every connector field touching the region.
func regionJoins(e PlanEntry, region []string, w, before *World, sides map[string]connSide) []valleyJoin {
	in := map[string]bool{}
	for _, n := range region {
		in[n] = true
	}
	wd := e.Width
	if wd <= 0 {
		wd = 8
	}
	var js []valleyJoin
	for _, pr := range w.Pairs {
		if pr.Link != "" || !in[pr.A] || !in[pr.B] || len(pr.Crossings) == 0 {
			continue
		}
		c := w.Crossings[pr.Crossings[0]]
		jw := wd
		if v, ok := e.JoinWidth[c.A+" - "+c.B]; ok {
			jw = v
		} else if v, ok := e.JoinWidth[c.B+" - "+c.A]; ok {
			jw = v
		}
		js = append(js, valleyJoin{entry: e.ID, kind: "seam", maps: []string{c.A, c.B}, from: c.ArriveA, to: c.ArriveB, width: jw})
	}
	for _, n := range sortedKeys(sides) {
		cs := sides[n]
		if !in[cs.Near] && !in[cs.Far] {
			continue
		}
		fa, fb, ok := cs.ends(before)
		if !ok {
			continue
		}
		kind := "connector"
		if cs.Valley {
			kind = "valley"
		}
		js = append(js, valleyJoin{entry: e.ID, kind: kind, maps: []string{cs.Near, n, cs.Far}, from: fa, to: fb, width: wd, conn: n, road: e.Roads && !cs.Valley, wind: e.Wind})
	}
	for _, ps := range e.Paths {
		placed := len(ps.Maps) >= 2
		for _, n := range ps.Maps {
			if _, ok := w.Pos[n]; !ok {
				placed = false
			}
		}
		if !placed {
			continue
		}
		pw := ps.Width
		if pw <= 0 {
			pw = wd
		}
		j := valleyJoin{entry: e.ID, kind: "path", maps: ps.Maps, from: ps.From, to: ps.To, width: pw, road: ps.Road, wind: ps.Wind}
		if len(ps.Maps) == 3 {
			j.conn = ps.Maps[1]
		}
		js = append(js, j)
	}
	return js
}

// checkRegions walks every carve_region join with A* and records the
// region's overlap; it returns the number of joins that cannot be walked.
func checkRegions(p *PlanFile, res []PlanResult, before, w *World, z map[string]float64, sides map[string]connSide) int {
	fail := 0
	for i, e := range p.Entries {
		if e.Type != "carve_region" {
			continue
		}
		reg := res[i].Region
		if reg == nil {
			reg = &CarveRegion{Maps: expandMaps(w, e.Maps)}
			res[i].Region = reg
		}
		all := append([]string(nil), reg.Maps...)
		for _, n := range sortedKeys(sides) {
			cs := sides[n]
			if _, ok := w.Pos[n]; ok && !containsStr(all, n) && (containsStr(reg.Maps, cs.Near) || containsStr(reg.Maps, cs.Far)) {
				all = append(all, n)
			}
		}
		sort.Strings(all)
		reg.Overlap = regionOverlap(w, all)
		reg.Paths = nil
		reg.Passed = 0
		for _, j := range regionJoins(e, reg.Maps, w, before, sides) {
			pc := checkJoin(w, z, j)
			if !pc.Found && walledJoin(j) {
				pc.Kind += " (walled: guard teleport only)"
				reg.Passed++
			} else if pc.Found {
				reg.Passed++
			} else {
				fail++
			}
			reg.Paths = append(reg.Paths, pc)
		}
		res[i].Status = "ok"
		if reg.Passed < len(reg.Paths) {
			res[i].Status = "unresolved"
		}
		res[i].Detail = reg.summary()
	}
	return fail
}

func containsStr(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func mixRGBA(a, b color.RGBA, f float64) color.RGBA {
	l := func(u, v uint8) uint8 { return uint8(float64(u) + (float64(v)-float64(u))*f) }
	return color.RGBA{l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), 255}
}

func fillCell(img *image.RGBA, m *MapInfo, x, y int, c color.RGBA) {
	py := (m.H - 1 - y) * TexPx
	for dy := 0; dy < TexPx; dy++ {
		for dx := 0; dx < TexPx; dx++ {
			img.SetRGBA(x*TexPx+dx, py+dy, c)
		}
	}
}
