package main

import (
	"math"
	"sort"
	"strings"
)

// Side is the border of a map a portal sits on.
type Side string

const (
	North    Side = "N"
	South    Side = "S"
	East     Side = "E"
	West     Side = "W"
	Interior Side = "-"
)

func opposite(s Side) Side {
	switch s {
	case North:
		return South
	case South:
		return North
	case East:
		return West
	case West:
		return East
	}
	return Interior
}

// sideOf classifies a cell against the map rectangle. RO maps grow +y to the
// north. A portal is on a border when it is within thresh cells of the map
// edge; otherwise it is an interior portal (cave mouth, gate in the middle of
// a field) that stays a classic portal.
func sideOf(m *MapInfo, x, y, thresh int) (Side, int) {
	d := []struct {
		s Side
		v int
	}{{West, x}, {East, m.W - 1 - x}, {South, y}, {North, m.H - 1 - y}}
	sort.SliceStable(d, func(i, j int) bool { return d[i].v < d[j].v })
	if d[0].v <= thresh {
		return d[0].s, d[0].v
	}
	return Interior, d[0].v
}

// Pt is a cell coordinate.
type Pt struct{ X, Y int }

func (p Pt) Sub(o Pt) Pt { return Pt{p.X - o.X, p.Y - o.Y} }
func (p Pt) Add(o Pt) Pt { return Pt{p.X + o.X, p.Y + o.Y} }
func dist(a, b Pt) float64 {
	return math.Hypot(float64(a.X-b.X), float64(a.Y-b.Y))
}

// Crossing is one matched portal pair between two overworld maps.
type Crossing struct {
	A, B                    string
	PortalA                 Pt   // portal cell on A (leads to B)
	PortalB                 Pt   // reverse portal cell on B (leads to A)
	ArriveB                 Pt   // where A's portal drops you on B
	ArriveA                 Pt   // where B's portal drops you on A
	SideA                   Side // border of A the portal sits on
	SideB                   Side
	Offset                  Pt // origin of B in A's frame: world(B) = world(A) + Offset
	WarpA                   int
	WarpB                   int
	Residual                float64 // after the placement solve
	SeamCells               int     // cells sampled along the seam line
	SeamWalkMM              int     // walkability mismatches on the seam line
	SeamDH                  float64 // mean |height A - height B| where both walkable
	CutDist                 int     // best seam line, signed cells from the portal (+ toward B)
	PortalCells, PortalDead int     // seam quality if cut exactly at the portal
	SeamDZ                  float64 // signed mean height of A minus B on the cut (absorbed by a per-map height offset)
	DepthA                  int     // cells from portal A to A's edge on that side
	DepthB                  int
	AxialErr                int // placement error across the seam (fixed by padding or trimming a border)
	LateralErr              int // placement error along the seam (needs the road/portal moved)
	ZResidual               float64
	PortalGap               float64 // world distance between the two portal cells after placement
	Issues                  []string
}

// KeepPortal is a warp that stays a classic portal (with a loading screen).
type KeepPortal struct {
	Warp   int    `json:"warp"`
	Src    string `json:"src"`
	Dst    string `json:"dst"`
	Reason string `json:"reason"`
}

// Pair aggregates all crossings between two maps.
type Pair struct {
	A, B      string
	Crossings []int
	Offset    Pt      // mean offset
	Spread    float64 // max distance of a crossing offset from the mean
	Residual  float64
	TreeEdge  bool
	LoopError float64 // closure error of the fundamental cycle this edge closes
	Link      string  // plan entry id when the pair comes from an edit plan link (no portals)
}

// Link is a planned walkable connection between two maps that have no
// portal pair (or whose portal pair is kept); world(B) = world(A) + Offset.
type Link struct {
	ID     string
	A, B   string
	Offset Pt
}

// Options changes how BuildWorld stitches: Keep pairs stay classic portals,
// Links add planned connections to the placement solve.
type Options struct {
	Keep map[[2]string]string
	// Pairs keep their warps as classic portals like Keep, but are applied to the final rebuilds only,
	// on frozen positions, so the solve and the layout moves measured from it do not change (t525u).
	Pairs  map[[2]string]bool
	Links  []Link
	Tiling string // "portal" (default) or "drawn_edge"
	// Protect names maps (the carve_region joins) whose seams the drawn-edge
	// tree search may not make worse when it moves a loop's closure error.
	Protect map[string]bool
	// Override moves whole maps (world cells) after the solve (t493u);
	// generated maps named <map>_* (extension strips) move with <map>.
	Override map[string]Pt
	// Snaps is the part of Override that came from layout_snaps (t510u); the
	// editors subtract it when they export the layout file, as the plan adds it again
	Snaps   map[string]Pt
	NewMaps map[string]bool
	// Freeze keeps these world positions instead of the solve (t493u: the
	// rebuilds after terrain edits keep the layout the edits were made on)
	Freeze map[string]Pt
}

// World is the result of a scan.
type World struct {
	Maps           map[string]*MapInfo
	Warps          []Warp
	Crossings      []*Crossing
	Pairs          []*Pair
	Keep           []KeepPortal
	PortalPairs    map[[2]string]bool // pairs whose warps stay portals; no strip or extension joins them (t525u)
	Pos            map[string]Pt      // world offset of each placed map
	Protect        map[string]bool
	Z              map[string]float64
	Component      map[string]int
	Components     [][]string
	SideNbrs       map[string]map[Side][]string
	Overlaps       []Overlap
	Scores         []MapScore
	Thresh         int
	Tiling         string               // "portal" or "drawn_edge"
	Drawn          map[string]DrawnBox  // furthest authored terrain per map
	Override       map[string]Pt        // layout override applied after the solve (t493u); includes Snaps
	Snaps          map[string]Pt        // the layout_snaps share of Override (t510u)
	ZOverride      map[string]float64   // vertical offsets applied to the solved z (t508u); non-nil once applied
	TiltOverride   map[string]TiltXY    // planar tilts added to the cell heights (t524u); non-nil once applied
	WaterOnly      map[string]bool      // water-table alignment limited to these maps (t493u)
	OnlyGaps       map[[2]string]bool   // when set, only these drawn gaps are filled (t505u)
	ProjectGaps    map[[2]string]bool   // drawn gaps whose strip projects the parent terrain (t506u)
	Projected      map[string]bool      // strips made by projection
	ForceExtend    map[[2]string]string // drawn gap pair -> map that grows over the whole gap (t493u)
	DrawnPairs     []DrawnPair          // drawn_edge offsets that replaced portal offsets
	DrawnConflicts []DrawnConflict      // loop residuals that violate portal-axis or no-overlap
	PortalGaps     []PortalGap          // world distance between matched portals
	Edges          *EdgeFlatten         // border walls flattened at load (report only)
	// Cuts are the correspondence-driven seam cuts (t450u): per pair, the
	// cut row of each column along the seam (A owns s <= cut)
	Cuts map[[2]string]map[int]int
}

// Overlap is walkable space claimed by two maps once placed.
type Overlap struct {
	A, B      string
	Adjacent  bool
	Cells     int // cells walkable in both
	AreaCells int // bbox intersection area
}

// MapScore ranks how much editing a map needs.
type MapScore struct {
	Map     string
	Score   float64
	Reasons []string
}

func pairKey(a, b string) [2]string {
	if a < b {
		return [2]string{a, b}
	}
	return [2]string{b, a}
}

// BuildWorld turns warps into crossings, solves placement and finds conflicts.
func BuildWorld(maps map[string]*MapInfo, warps []Warp, thresh int, anchor string) *World {
	return BuildWorldOpts(maps, warps, thresh, anchor, Options{})
}

// BuildWorldOpts is BuildWorld with an edit plan applied.
func BuildWorldOpts(maps map[string]*MapInfo, warps []Warp, thresh int, anchor string, opt Options) *World {
	w := &World{Maps: maps, Warps: warps, Pos: map[string]Pt{}, Component: map[string]int{}, SideNbrs: map[string]map[Side][]string{}, Thresh: thresh, PortalPairs: opt.Pairs}
	type cand struct {
		w     Warp
		side  Side
		depth int
	}
	byPair := map[[2]string][2][]cand{} // [0]: lower->higher name, [1]: higher->lower
	for _, wp := range warps {
		a, b := maps[wp.Src], maps[wp.Dst]
		switch {
		case a == nil || b == nil:
			w.Keep = append(w.Keep, KeepPortal{wp.ID, wp.Src, wp.Dst, "unknown map"})
			continue
		case wp.Src == wp.Dst:
			w.Keep = append(w.Keep, KeepPortal{wp.ID, wp.Src, wp.Dst, "same-map warp"})
			continue
		case !isOverworld(a.Class) || !isOverworld(b.Class):
			cls := b.Class
			if !isOverworld(a.Class) {
				cls = a.Class
			}
			w.Keep = append(w.Keep, KeepPortal{wp.ID, wp.Src, wp.Dst, cls})
			continue
		case !a.HasGAT || !b.HasGAT:
			w.Keep = append(w.Keep, KeepPortal{wp.ID, wp.Src, wp.Dst, "no client GAT"})
			continue
		case wp.Kind == "script-multi":
			w.Keep = append(w.Keep, KeepPortal{wp.ID, wp.Src, wp.Dst, "script with several destinations"})
			continue
		case opt.Pairs[pairKey(wp.Src, wp.Dst)]:
			w.Keep = append(w.Keep, KeepPortal{wp.ID, wp.Src, wp.Dst, "portal-only pair (plan portal_pairs)"})
			continue
		case opt.Keep[pairKey(wp.Src, wp.Dst)] != "":
			w.Keep = append(w.Keep, KeepPortal{wp.ID, wp.Src, wp.Dst, opt.Keep[pairKey(wp.Src, wp.Dst)]})
			continue
		}
		// nearest edge, however deep; deep portals are matched first and
		// flagged afterwards so a pair is not split into two one-way warps
		s, depth := sideOf(a, wp.X, wp.Y, 1<<30)
		k := pairKey(wp.Src, wp.Dst)
		e := byPair[k]
		dir := 0
		if wp.Src != k[0] {
			dir = 1
		}
		e[dir] = append(e[dir], cand{wp, s, depth})
		byPair[k] = e
	}
	keys := make([][2]string, 0, len(byPair))
	for k := range byPair {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i][0] != keys[j][0] {
			return keys[i][0] < keys[j][0]
		}
		return keys[i][1] < keys[j][1]
	})
	const matchRadius = 25.0
	for _, k := range keys {
		e := byPair[k]
		fwd, back := e[0], e[1]
		used := make([]bool, len(back))
		pair := &Pair{A: k[0], B: k[1]}
		for _, f := range fwd {
			best, bestD := -1, math.MaxFloat64
			for j, b := range back {
				if used[j] {
					continue
				}
				d1 := dist(Pt{f.w.DX, f.w.DY}, Pt{b.w.X, b.w.Y})
				d2 := dist(Pt{b.w.DX, b.w.DY}, Pt{f.w.X, f.w.Y})
				if d1 <= matchRadius && d2 <= matchRadius && d1+d2 < bestD {
					best, bestD = j, d1+d2
				}
			}
			if best < 0 {
				w.Keep = append(w.Keep, KeepPortal{f.w.ID, f.w.Src, f.w.Dst, unmatchedReason(f.depth, thresh)})
				continue
			}
			used[best] = true
			b := back[best]
			c := &Crossing{A: k[0], B: k[1], PortalA: Pt{f.w.X, f.w.Y}, PortalB: Pt{b.w.X, b.w.Y},
				ArriveB: Pt{f.w.DX, f.w.DY}, ArriveA: Pt{b.w.DX, b.w.DY}, SideA: f.side, SideB: b.side,
				WarpA: f.w.ID, WarpB: b.w.ID, DepthA: f.depth, DepthB: b.depth}
			c.Offset = c.PortalA.Sub(c.PortalB)
			if c.DepthA > thresh || c.DepthB > thresh {
				c.Issues = append(c.Issues, "portal far from the map edge")
			}
			if c.SideB != opposite(c.SideA) {
				c.Issues = append(c.Issues, "side mismatch "+string(c.SideA)+"/"+string(c.SideB))
			}
			w.Crossings = append(w.Crossings, c)
			pair.Crossings = append(pair.Crossings, len(w.Crossings)-1)
		}
		for j, b := range back {
			if !used[j] {
				w.Keep = append(w.Keep, KeepPortal{b.w.ID, b.w.Src, b.w.Dst, unmatchedReason(b.depth, thresh)})
			}
		}
		if len(pair.Crossings) == 0 {
			continue
		}
		var sx, sy float64
		for _, ci := range pair.Crossings {
			sx += float64(w.Crossings[ci].Offset.X)
			sy += float64(w.Crossings[ci].Offset.Y)
		}
		n := float64(len(pair.Crossings))
		pair.Offset = Pt{int(math.Round(sx / n)), int(math.Round(sy / n))}
		for _, ci := range pair.Crossings {
			pair.Spread = math.Max(pair.Spread, dist(w.Crossings[ci].Offset, pair.Offset))
		}
		w.Pairs = append(w.Pairs, pair)
		for _, ci := range pair.Crossings {
			c := w.Crossings[ci]
			addNbr(w.SideNbrs, c.A, c.SideA, c.B)
			addNbr(w.SideNbrs, c.B, c.SideB, c.A)
		}
	}
	w.addLinks(opt.Links)
	w.Drawn = detectAllDrawn(w.Maps)
	w.Tiling = "portal"
	w.Protect = opt.Protect
	if opt.Tiling == "drawn_edge" {
		w.applyDrawnEdgeTiling()
	}
	if w.Tiling == "drawn_edge" {
		w.solveDrawn(anchor)
		w.measureDrawnSeams()
	} else {
		w.solve(anchor)
	}
	if opt.Freeze != nil {
		w.Override = opt.Override
		for n := range w.Pos {
			if p, ok := opt.Freeze[n]; ok {
				w.Pos[n] = p
			}
		}
	} else {
		w.applyOverride(opt.Override, opt.NewMaps)
	}
	w.Snaps = opt.Snaps
	if w.Tiling == "drawn_edge" && len(opt.Override) > 0 {
		w.measureDrawnSeams()
	}
	w.measurePortalGaps()
	w.measureSeams()
	w.findOverlaps()
	w.score()
	return w
}

// addLinks adds plan links as portal-less pairs. A link between maps that
// already have a portal pair adds nothing: the pair already places them.
func (w *World) addLinks(links []Link) {
	have := map[[2]string]bool{}
	for _, p := range w.Pairs {
		have[pairKey(p.A, p.B)] = true
	}
	for _, l := range links {
		k := pairKey(l.A, l.B)
		if have[k] || l.A == l.B || w.Maps[l.A] == nil || w.Maps[l.B] == nil {
			continue
		}
		have[k] = true
		off := l.Offset
		if k[0] != l.A {
			off = Pt{-off.X, -off.Y}
		}
		w.Pairs = append(w.Pairs, &Pair{A: k[0], B: k[1], Offset: off, Link: l.ID})
	}
}

func unmatchedReason(depth, thresh int) string {
	if depth > thresh {
		return "portal inside the map (not on a border)"
	}
	return "one-way (no matching return portal)"
}

func addNbr(m map[string]map[Side][]string, a string, s Side, b string) {
	if m[a] == nil {
		m[a] = map[Side][]string{}
	}
	for _, x := range m[a][s] {
		if x == b {
			return
		}
	}
	m[a][s] = append(m[a][s], b)
	sort.Strings(m[a][s])
}

// solve places every map: BFS spanning tree first (gives exact cycle closure
// errors for the non-tree edges), then weighted least squares refinement.
func (w *World) solve(anchor string) {
	adj := map[string][]int{}
	for i, p := range w.Pairs {
		adj[p.A] = append(adj[p.A], i)
		adj[p.B] = append(adj[p.B], i)
	}
	nodes := sortedKeys(adj)
	// largest components first; anchor in its own component
	visited := map[string]bool{}
	var comps [][]string
	start := func(root string) {
		comp := []string{root}
		visited[root] = true
		w.Pos[root] = Pt{}
		q := []string{root}
		for len(q) > 0 {
			n := q[0]
			q = q[1:]
			for _, pi := range adj[n] {
				p := w.Pairs[pi]
				o, d := p.B, p.Offset
				if n == p.B {
					o, d = p.A, Pt{-p.Offset.X, -p.Offset.Y}
				}
				if visited[o] {
					continue
				}
				visited[o] = true
				p.TreeEdge = true
				w.Pos[o] = w.Pos[n].Add(d)
				comp = append(comp, o)
				q = append(q, o)
			}
		}
		sort.Strings(comp)
		comps = append(comps, comp)
	}
	if _, ok := adj[anchor]; ok {
		start(anchor)
	}
	for _, n := range nodes {
		if !visited[n] {
			start(n)
		}
	}
	for _, p := range w.Pairs {
		if !p.TreeEdge {
			got := w.Pos[p.B].Sub(w.Pos[p.A])
			p.LoopError = dist(got, p.Offset)
		}
	}
	// least squares (Gauss-Seidel), anchor of each component fixed
	px := map[string][2]float64{}
	for n, p := range w.Pos {
		px[n] = [2]float64{float64(p.X), float64(p.Y)}
	}
	roots := map[string]bool{}
	for _, c := range comps {
		roots[c[0]] = true
	}
	if _, ok := adj[anchor]; ok {
		roots = map[string]bool{anchor: true}
		for _, c := range comps[1:] {
			roots[c[0]] = true
		}
	}
	for iter := 0; iter < 4000; iter++ {
		maxMove := 0.0
		for _, n := range nodes {
			if roots[n] {
				continue
			}
			var sx, sy, sw float64
			for _, pi := range adj[n] {
				p := w.Pairs[pi]
				wt := float64(max(1, len(p.Crossings)))
				if n == p.B {
					o := px[p.A]
					sx += wt * (o[0] + float64(p.Offset.X))
					sy += wt * (o[1] + float64(p.Offset.Y))
				} else {
					o := px[p.B]
					sx += wt * (o[0] - float64(p.Offset.X))
					sy += wt * (o[1] - float64(p.Offset.Y))
				}
				sw += wt
			}
			nx, ny := sx/sw, sy/sw
			maxMove = math.Max(maxMove, math.Hypot(nx-px[n][0], ny-px[n][1]))
			px[n] = [2]float64{nx, ny}
		}
		if maxMove < 1e-4 {
			break
		}
	}
	for n, v := range px {
		w.Pos[n] = Pt{int(math.Round(v[0])), int(math.Round(v[1]))}
	}
	sort.SliceStable(comps, func(i, j int) bool { return len(comps[i]) > len(comps[j]) })
	w.Components = comps
	for i, c := range comps {
		for _, n := range c {
			w.Component[n] = i
		}
	}
	for _, p := range w.Pairs {
		got := w.Pos[p.B].Sub(w.Pos[p.A])
		p.Residual = dist(got, p.Offset)
		for _, ci := range p.Crossings {
			c := w.Crossings[ci]
			c.Residual = dist(got, c.Offset)
		}
	}
}

// measureSeams compares walkability and height along each crossing's seam
// line (the line through the portal, perpendicular to the crossing). It uses
// the crossing's own alignment (portals on the same cell), so the seam
// quality is independent of the global placement residual.
func (w *World) measureSeams() {
	const reach = 40
	for _, p := range w.Pairs {
		if p.Spread > 3 {
			for _, ci := range p.Crossings {
				c := w.Crossings[ci]
				c.Issues = append(c.Issues, "crossings between the same maps disagree")
			}
		}
	}
	for _, c := range w.Crossings {
		a, b := w.Maps[c.A], w.Maps[c.B]
		alongX := c.SideA == North || c.SideA == South
		sA := 1
		if c.SideA == North || c.SideA == East {
			sA = -1
		}
		best, at := bestCut(a, b, alongX, sA, c.Offset, c.PortalA, reach, 40)
		c.PortalCells, c.PortalDead = at.Cells, at.Dead
		c.SeamCells, c.SeamWalkMM, c.SeamDZ, c.SeamDH, c.CutDist = best.Cells, best.Dead, best.MeanDZ, best.Rough, best.Dist
		err := w.Pos[c.B].Sub(w.Pos[c.A]).Sub(c.Offset)
		if alongX {
			c.AxialErr, c.LateralErr = err.Y, err.X
		} else {
			c.AxialErr, c.LateralErr = err.X, err.Y
		}
		if c.SeamCells > 0 && float64(c.SeamWalkMM)/float64(c.SeamCells) > 0.25 {
			c.Issues = append(c.Issues, "hard edge on seam (cosmetic)")
		}
		if c.SeamDH > 5 {
			c.Issues = append(c.Issues, "height step on seam")
		}
		if abs(c.LateralErr) > 3 {
			c.Issues = append(c.Issues, "placement residual (loop does not close)")
		} else if abs(c.AxialErr) > 3 {
			c.Issues = append(c.Issues, "border pad/trim needed")
		}
	}
	w.solveZ()
}

// solveZ gives every map a height offset so the seams meet; ZResidual is
// what the per-map offset cannot absorb (a vertical loop error).
func (w *World) solveZ() {
	w.Z = map[string]float64{}
	type link struct {
		o  string
		dz float64 // z(o) = z(n) + dz
	}
	adj := map[string][]link{}
	for _, c := range w.Crossings {
		if c.SeamCells == 0 {
			continue
		}
		adj[c.A] = append(adj[c.A], link{c.B, c.SeamDZ})
		adj[c.B] = append(adj[c.B], link{c.A, -c.SeamDZ})
	}
	roots := map[string]bool{}
	for _, comp := range w.Components {
		roots[comp[0]] = true
	}
	if _, ok := w.Pos["prontera"]; ok {
		for _, comp := range w.Components {
			for _, n := range comp {
				if n == "prontera" {
					delete(roots, comp[0])
					roots["prontera"] = true
				}
			}
		}
	}
	nodes := sortedKeys(adj)
	for iter := 0; iter < 4000; iter++ {
		move := 0.0
		for _, n := range nodes {
			if roots[n] {
				continue
			}
			var s float64
			for _, l := range adj[n] {
				s += w.Z[l.o] - l.dz
			}
			nz := s / float64(len(adj[n]))
			move = math.Max(move, math.Abs(nz-w.Z[n]))
			w.Z[n] = nz
		}
		if move < 1e-4 {
			break
		}
	}
	for _, c := range w.Crossings {
		if c.SeamCells == 0 {
			continue
		}
		c.ZResidual = math.Abs(w.Z[c.B] - w.Z[c.A] - c.SeamDZ)
		if c.ZResidual > 5 {
			c.Issues = append(c.Issues, "height loop does not close")
		}
	}
}

func (w *World) findOverlaps() {
	adjacent := map[[2]string]bool{}
	for _, p := range w.Pairs {
		adjacent[pairKey(p.A, p.B)] = true
	}
	for _, comp := range w.Components {
		for i := 0; i < len(comp); i++ {
			a := w.Maps[comp[i]]
			ra := a.BBox.Add(w.Pos[a.Name].X, w.Pos[a.Name].Y)
			for j := i + 1; j < len(comp); j++ {
				b := w.Maps[comp[j]]
				rb := b.BBox.Add(w.Pos[b.Name].X, w.Pos[b.Name].Y)
				in := ra.Intersect(rb)
				if in.Empty() {
					continue
				}
				o := Overlap{A: a.Name, B: b.Name, Adjacent: adjacent[pairKey(a.Name, b.Name)],
					AreaCells: (in.X1 - in.X0 + 1) * (in.Y1 - in.Y0 + 1)}
				for y := in.Y0; y <= in.Y1; y++ {
					for x := in.X0; x <= in.X1; x++ {
						if a.walk(x-w.Pos[a.Name].X, y-w.Pos[a.Name].Y) && b.walk(x-w.Pos[b.Name].X, y-w.Pos[b.Name].Y) {
							o.Cells++
						}
					}
				}
				if o.Cells > 0 {
					w.Overlaps = append(w.Overlaps, o)
				}
			}
		}
	}
	sort.Slice(w.Overlaps, func(i, j int) bool { return w.Overlaps[i].Cells > w.Overlaps[j].Cells })
}

// score ranks maps by how much editing the stitch needs. Weights:
// shared side +40 per extra neighbour, side mismatch +30, residual 2/cell
// (max 100 per pair), non-neighbour overlap 1 per 50 walkable cells (max 200),
// hard seam edge 10*fraction, seam height step |dh|/2 (max 25).
func (w *World) score() {
	s := map[string]*MapScore{}
	get := func(n string) *MapScore {
		if s[n] == nil {
			s[n] = &MapScore{Map: n}
		}
		return s[n]
	}
	for n, sides := range w.SideNbrs {
		for side, nb := range sides {
			if len(nb) > 1 {
				m := get(n)
				m.Score += 40 * float64(len(nb)-1)
				m.Reasons = append(m.Reasons, "side "+string(side)+" shared by "+joinNames(nb))
			}
		}
	}
	for _, c := range w.Crossings {
		for _, n := range []string{c.A, c.B} {
			m := get(n)
			for _, is := range c.Issues {
				switch is {
				case "hard edge on seam (cosmetic)":
					m.Score += 10 * float64(c.SeamWalkMM) / float64(max(1, c.SeamCells))
				case "height step on seam":
					m.Score += math.Min(25, c.SeamDH/2)
				case "placement residual (loop does not close)":
					m.Score += math.Min(100, 3*float64(abs(c.LateralErr)))
				case "border pad/trim needed":
					m.Score += math.Min(40, float64(abs(c.AxialErr)))
				case "height loop does not close":
					m.Score += math.Min(25, c.ZResidual/2)
				case "crossings between the same maps disagree":
					m.Score += 10
				case "portal far from the map edge":
					m.Score += 30
				default:
					m.Score += 30
				}
				m.Reasons = append(m.Reasons, is+" ("+c.A+"<->"+c.B+")")
			}
		}
	}
	for _, o := range w.Overlaps {
		if o.Adjacent || o.Cells == 0 {
			continue
		}
		for _, n := range []string{o.A, o.B} {
			m := get(n)
			m.Score += math.Min(200, float64(o.Cells)/50)
			other := o.B
			if n == o.B {
				other = o.A
			}
			m.Reasons = append(m.Reasons, "overlaps "+other+" ("+itoa(o.Cells)+" walkable cells)")
		}
	}
	for _, m := range s {
		if m.Score > 0 {
			w.Scores = append(w.Scores, *m)
		}
	}
	sort.Slice(w.Scores, func(i, j int) bool {
		if w.Scores[i].Score != w.Scores[j].Score {
			return w.Scores[i].Score > w.Scores[j].Score
		}
		return w.Scores[i].Map < w.Scores[j].Map
	})
}

// Conflicting reports whether a map has any issue.
func (w *World) Conflicting(name string) bool {
	for _, s := range w.Scores {
		if s.Map == name {
			return true
		}
	}
	return false
}

func joinNames(n []string) string {
	out := ""
	for i, s := range n {
		if i > 0 {
			out += ", "
		}
		out += s
	}
	return out
}

// applyOverride moves the named maps by whole cells after the solve. A
// generated map (extension strip, connector) whose name starts with the
// moved map's name and "_" moves with it.
func (w *World) applyOverride(ov map[string]Pt, isNew map[string]bool) {
	if len(ov) == 0 {
		return
	}
	w.Override = ov
	moved := map[string]bool{}
	for n, d := range ov {
		if _, ok := w.Pos[n]; !ok || moved[n] {
			continue
		}
		w.Pos[n] = w.Pos[n].Add(d)
		moved[n] = true
		for c := range w.Pos {
			if isNew[c] && !moved[c] && strings.HasPrefix(c, n+"_") {
				if _, own := ov[c]; own {
					continue
				}
				w.Pos[c] = w.Pos[c].Add(d)
				moved[c] = true
			}
		}
	}
}
