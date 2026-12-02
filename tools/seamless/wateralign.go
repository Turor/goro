package main

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// Water alignment (t465u, t472u): a map's water plane is one level over the
// whole map. Shared water across a seam pulls the two planes together
// strongly. Layout neighbours that both have a water plane, even when the
// overlap itself is dry (mjolnir_01 / gef_fild04), are also equalised, and
// that chain carries through a neighbourhood of water-bearing maps so the
// Mjolnir fields meet the Geffen river. There is no regional or global
// target level: cities disagree by tens of cells, and a single T would
// fight the shared-water equalities. Cities stay fixed; a city whose plane
// disagrees with a neighbour is reported, not moved. Dry maps are not
// pulled. Each map moves as a whole, and leftover steps are ramped by the
// seam blend.

const (
	alignMinWet   = 50   // water cells each map must have in the overlap to share a body
	alignW        = 1.0  // pull of a shared body
	alignPlane    = 0.5  // pull of two neighbouring maps that both have a water plane
	alignAbs      = 0.05 // weak regional pull; shared/plane edges dominate leftovers
	alignSoft     = 1e-2 // pull of a dry seam toward its baseline step
	alignLambda   = 1e-4 // pull toward the baseline offset (keeps components anchored)
	alignStepNote = 4.0  // induced seam step (cells) worth listing
)

// WaterEdge is one shared body or a pair of neighbouring water planes.
type WaterEdge struct {
	A      string  `json:"a"`
	B      string  `json:"b"`
	Kind   string  `json:"kind,omitempty"` // shared, plane
	WetA   int     `json:"wet_a"`
	WetB   int     `json:"wet_b"`
	Before float64 `json:"level_diff_before"` // world water level A - B
	After  float64 `json:"level_diff_after"`
}

// WaterRegion is one connected region and the water level it was aligned to.
type WaterRegion struct {
	Target  float64  `json:"target"`
	Maps    int      `json:"maps_with_water"`
	Why     string   `json:"why"`
	Members []string `json:"members,omitempty"`
}

// CityWater is a fixed city's water plane versus its region's target.
type CityWater struct {
	Map    string  `json:"map"`
	Level  float64 `json:"world_level"`
	Target float64 `json:"region_target"`
	Diff   float64 `json:"diff"`
}

// WaterStep is a seam whose new offset difference is large enough to note.
type WaterStep struct {
	A    string  `json:"a"`
	B    string  `json:"b"`
	Step float64 `json:"induced_step"`
}

// WaterAlign is the result of the pass.
type WaterAlign struct {
	Edges     []WaterEdge        `json:"edges"`
	Offsets   map[string]float64 `json:"offsets"`          // whole-map height change per moved map
	Levels    map[string]float64 `json:"levels,omitempty"` // world water after, maps with a plane
	Fixed     []string           `json:"fixed,omitempty"`
	Regions   []WaterRegion      `json:"regions,omitempty"`
	CityWater []CityWater        `json:"city_water,omitempty"`
	Steps     []WaterStep        `json:"large_steps,omitempty"`
	MaxLeft   float64            `json:"max_level_diff_after"` // leftover on shared bodies
	MaxPlane  float64            `json:"max_plane_diff_after"`
	Moved     int                `json:"maps_moved"`
}

// waterNeighbors is every pair of maps that meet in the layout: plan
// pairs, portal/link pairs, and any placed maps whose rectangles overlap
// or abut. Dry neighbours are included so a water plane can equalise
// through a chain of land (t472u: mjolnir to Geffen).
func waterNeighbors(w *World, extra map[[2]string]bool) map[[2]string]bool {
	out := map[[2]string]bool{}
	add := func(a, b string) {
		if a == "" || b == "" || a == b || w.Maps[a] == nil || w.Maps[b] == nil {
			return
		}
		out[pairKey(a, b)] = true
	}
	for k := range extra {
		add(k[0], k[1])
	}
	if w != nil {
		for _, p := range w.Pairs {
			add(p.A, p.B)
		}
		for a, sides := range w.SideNbrs {
			for _, nbrs := range sides {
				for _, b := range nbrs {
					add(a, b)
				}
			}
		}
		names := sortedKeys(w.Pos)
		for i, a := range names {
			ra := rectOf(w, a)
			touch := Rect{X0: ra.X0 - 1, Y0: ra.Y0 - 1, X1: ra.X1 + 1, Y1: ra.Y1 + 1}
			for _, b := range names[i+1:] {
				if sameComponent(w, a, b) && !touch.Intersect(rectOf(w, b)).Empty() {
					add(a, b)
				}
			}
		}
	}
	return out
}

// alignWater solves the per-map offset changes and applies them to z.
func alignWater(w *World, z map[string]float64, pairs map[[2]string]bool, isNew map[string]bool) WaterAlign {
	res := WaterAlign{Offsets: map[string]float64{}}
	fixed := func(n string) bool {
		m := w.Maps[n]
		return fixedTerrain(m) || m.Vanilla || isNew[n] || m.Lake != nil || m.Class == "fill"
	}
	type edge struct {
		a, b string
		r    float64 // wanted d_a - d_b
		w    float64
	}
	var edges []edge
	type cand struct {
		a, b   string
		r      float64
		wa, wb int
		la, lb float64
		shared bool
	}
	var shared, planes []cand
	for _, k := range sortedPairKeys(waterNeighbors(w, pairs)) {
		// t493u: only the listed maps align by water table
		if w.WaterOnly != nil && (!w.WaterOnly[k[0]] || !w.WaterOnly[k[1]]) {
			continue
		}
		g, ok := touchSeam(w, k[0], k[1])
		if !ok {
			g, ok = pairSeam(w, k[0], k[1])
		}
		la, okA := waterLevel(w, z, k[0])
		lb, okB := waterLevel(w, z, k[1])
		if !okA || !okB {
			continue
		}
		if (ok && fixed(g.a) && fixed(g.b)) || (!ok && fixed(k[0]) && fixed(k[1])) {
			continue
		}
		if !ok {
			// drawn-edge gap: no GAT overlap, but both maps have a real
			// water plane and are layout neighbours, so the planes still
			// need to meet (mjolnir_05 / mjolnir_10).
			planes = append(planes, cand{a: k[0], b: k[1], r: lb - la, la: la, lb: lb})
			continue
		}
		wa, wb := 0, 0
		for s0 := g.s0; s0 <= g.s1; s0++ {
			for t := g.t0; t <= g.t1; t++ {
				if g.wet(w, z, g.a, s0, t) {
					wa++
				}
				if g.wet(w, z, g.b, s0, t) {
					wb++
				}
			}
		}
		c := cand{a: k[0], b: k[1], r: lb - la, wa: wa, wb: wb, la: la, lb: lb}
		if wa >= alignMinWet && wb >= alignMinWet {
			c.shared = true
			shared = append(shared, c)
		} else {
			planes = append(planes, c)
		}
	}
	addEdge := func(c cand) {
		if c.shared {
			edges = append(edges, edge{c.a, c.b, c.r, alignW})
			res.Edges = append(res.Edges, WaterEdge{A: c.a, B: c.b, Kind: "shared", WetA: c.wa, WetB: c.wb, Before: round2(c.la - c.lb)})
			return
		}
		edges = append(edges, edge{c.a, c.b, c.r, alignPlane})
		res.Edges = append(res.Edges, WaterEdge{A: c.a, B: c.b, Kind: "plane", WetA: c.wa, WetB: c.wb, Before: round2(c.la - c.lb)})
	}
	for _, c := range shared {
		addEdge(c)
	}
	// Union-find over water-bearing maps. Shared seams always join.
	// A plane seam is added only when it does not merge two city-anchored
	// neighbourhoods (those cities disagree and must stay put). Unanchored
	// maps first join each other, then attach to the neighbouring city
	// cluster whose water is closest to their own median — so Mjolnir
	// meets Geffen (~-10.6) rather than Yuno (~-32).
	parent := map[string]string{}
	var find func(string) string
	find = func(n string) string {
		p, ok := parent[n]
		if !ok || p == n {
			parent[n] = n
			return n
		}
		r := find(p)
		parent[n] = r
		return r
	}
	union := func(a, b string) {
		ra, rb := find(a), find(b)
		if ra != rb {
			parent[rb] = ra
		}
	}
	cityLevel := map[string]float64{}
	for n, m := range w.Maps {
		if m != nil && fixedTerrain(m) {
			if l, ok := waterLevel(w, z, n); ok {
				cityLevel[n] = l
				find(n)
			}
		}
	}
	for _, c := range shared {
		union(c.a, c.b)
		find(c.a)
		find(c.b)
	}
	for _, c := range planes {
		find(c.a)
		find(c.b)
	}
	anchorOf := func(root string) (string, float64, bool) {
		var city string
		var lv float64
		ok := false
		for n := range parent {
			if find(n) != root {
				continue
			}
			if l, is := cityLevel[n]; is {
				if !ok || n < city {
					city, lv, ok = n, l, true
				}
			}
		}
		return city, lv, ok
	}
	// Unanchored maps first join each other (so a range like Mjolnir
	// stays one neighbourhood). A flood from every city would let a
	// side-touching field (mjolnir_02 / ein_fild09) steal most of the
	// range before it can meet Geffen. After the unanchored unions,
	// each component attaches to the neighbouring city cluster whose
	// water is closest to its median.
	for _, c := range planes {
		ra, rb := find(c.a), find(c.b)
		if ra == rb {
			continue
		}
		_, _, oa := anchorOf(ra)
		_, _, ob := anchorOf(rb)
		if oa || ob {
			continue
		}
		addEdge(c)
		union(c.a, c.b)
	}
	// Phase 3: attach each remaining unanchored component to the
	// neighbouring city cluster with the closest water plane.
	type attachKey struct{ raw, city string }
	bestDiff := map[attachKey]float64{}
	bestCand := map[attachKey]cand{}
	medianOf := func(root string) float64 {
		var vs []float64
		for n := range parent {
			if find(n) != root {
				continue
			}
			if l, ok := waterLevel(w, z, n); ok {
				vs = append(vs, l)
			}
		}
		if len(vs) == 0 {
			return 0
		}
		sort.Float64s(vs)
		return vs[len(vs)/2]
	}
	for _, c := range planes {
		ra, rb := find(c.a), find(c.b)
		if ra == rb {
			continue
		}
		_, la, oa := anchorOf(ra)
		_, lb, ob := anchorOf(rb)
		if oa == ob {
			continue
		}
		raw, cityRoot, clv := ra, rb, lb
		if ob {
			// rb unanchored? no, ob means rb anchored
		}
		if oa && !ob {
			raw, cityRoot, clv = rb, ra, la
		} else if ob && !oa {
			raw, cityRoot, clv = ra, rb, lb
		} else {
			continue
		}
		d := math.Abs(medianOf(raw) - clv)
		k := attachKey{raw, cityRoot}
		if prev, ok := bestDiff[k]; !ok || d < prev {
			bestDiff[k] = d
			bestCand[k] = c
		}
	}
	// pick one city per unanchored component
	chosen := map[string]string{}
	chosenDiff := map[string]float64{}
	for k, d := range bestDiff {
		if prev, ok := chosenDiff[k.raw]; !ok || d < prev || (d == prev && k.city < chosen[k.raw]) {
			chosen[k.raw] = k.city
			chosenDiff[k.raw] = d
		}
	}
	for k, c := range bestCand {
		if chosen[k.raw] == k.city {
			addEdge(c)
			union(c.a, c.b)
		}
	}
	// any remaining plane edges that now sit inside the same component
	for _, c := range planes {
		if find(c.a) == find(c.b) {
			// may already have been added; skip duplicates by checking res.Edges
			seen := false
			for _, e := range res.Edges {
				if (e.A == c.a && e.B == c.b) || (e.A == c.b && e.B == c.a) {
					seen = true
					break
				}
			}
			if !seen {
				addEdge(c)
			}
		}
	}
	d := map[string]float64{}
	nb := map[string][]int{}
	for i, e := range edges {
		nb[e.a] = append(nb[e.a], i)
		nb[e.b] = append(nb[e.b], i)
	}
	for n := range w.Maps {
		if _, ok := waterLevel(w, z, n); ok {
			if _, seen := nb[n]; !seen {
				nb[n] = nil
			}
		}
	}
	names := sortedKeys(nb)
	for _, n := range names {
		if fixed(n) {
			res.Fixed = append(res.Fixed, n)
		}
	}
	type compInfo struct {
		maps   []string
		target float64
		water  []string
	}
	var comps []compInfo
	wetComp := map[string]bool{}
	target := map[string]float64{}
	var why string
	{
		seen := map[string]bool{}
		for _, start := range names {
			if seen[start] {
				continue
			}
			comp := []string{}
			stack := []string{start}
			seen[start] = true
			for len(stack) > 0 {
				n := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				comp = append(comp, n)
				for _, i := range nb[n] {
					e := edges[i]
					o := e.a
					if o == n {
						o = e.b
					}
					if !seen[o] {
						seen[o] = true
						stack = append(stack, o)
					}
				}
			}
			var cityLv, fieldLv []float64
			var water []string
			for _, n := range comp {
				l, ok := waterLevel(w, z, n)
				if !ok {
					continue
				}
				water = append(water, n)
				if fixed(n) && fixedTerrain(w.Maps[n]) {
					cityLv = append(cityLv, l)
				} else {
					fieldLv = append(fieldLv, l)
				}
			}
			if len(water) == 0 {
				continue
			}
			var T float64
			if len(cityLv) > 0 {
				sort.Float64s(cityLv)
				T = cityLv[len(cityLv)/2]
				why = "connected water neighbourhood (no regional target; neighbour equalities only). Cities stay put; disagreements are reported"
			} else {
				sort.Float64s(fieldLv)
				T = fieldLv[len(fieldLv)/2]
				why = "connected water neighbourhood with no city (neighbour equalities only; no regional target)"
			}
			for _, n := range comp {
				if !fixed(n) {
					wetComp[n] = true
					target[n] = T
				}
			}
			comps = append(comps, compInfo{maps: append([]string(nil), comp...), target: T, water: water})
			res.Regions = append(res.Regions, WaterRegion{Target: round2(T), Maps: len(water), Why: why, Members: water})
		}
	}
	for it := 0; it < 200000; it++ {
		mx := 0.0
		for _, n := range names {
			if fixed(n) || !wetComp[n] {
				continue
			}
			num, den := 0.0, alignLambda
			for _, i := range nb[n] {
				e := edges[i]
				if e.a == n {
					num += e.w * (d[e.b] + e.r)
				} else {
					num += e.w * (d[e.a] - e.r)
				}
				den += e.w
			}
			v := num / den
			mx = math.Max(mx, math.Abs(v-d[n]))
			d[n] = v
		}
		if mx < 1e-6 {
			break
		}
	}
	for _, n := range names {
		if v := d[n]; !fixed(n) && math.Abs(v) > 1e-3 {
			z[n] += v
			res.Offsets[n] = round2(v)
		}
	}
	res.Moved = len(res.Offsets)
	res.Levels = map[string]float64{}
	for n := range w.Maps {
		if l, ok := waterLevel(w, z, n); ok {
			res.Levels[n] = round2(l)
		}
	}
	for i := range res.Edges {
		e := &res.Edges[i]
		la, _ := waterLevel(w, z, e.A)
		lb, _ := waterLevel(w, z, e.B)
		e.After = round2(la - lb)
		if e.Kind == "shared" {
			res.MaxLeft = math.Max(res.MaxLeft, math.Abs(e.After))
		} else {
			res.MaxPlane = math.Max(res.MaxPlane, math.Abs(e.After))
		}
	}
	seenCity := map[string]bool{}
	for _, c := range comps {
		for _, n := range c.maps {
			if !fixed(n) || !fixedTerrain(w.Maps[n]) {
				continue
			}
			l, ok := waterLevel(w, z, n)
			if !ok || seenCity[n] {
				continue
			}
			seenCity[n] = true
			res.CityWater = append(res.CityWater, CityWater{Map: n, Level: round2(l), Target: round2(c.target), Diff: round2(l - c.target)})
		}
	}
	sort.Slice(res.CityWater, func(i, j int) bool { return res.CityWater[i].Map < res.CityWater[j].Map })
	for _, k := range sortedPairKeys(pairs) {
		st := d[k[0]] - d[k[1]]
		if math.Abs(st) >= alignStepNote {
			res.Steps = append(res.Steps, WaterStep{A: k[0], B: k[1], Step: round2(st)})
		}
	}
	sort.Slice(res.Steps, func(i, j int) bool { return math.Abs(res.Steps[i].Step) > math.Abs(res.Steps[j].Step) })
	return res
}

func (r WaterAlign) sharedN() int {
	n := 0
	for _, e := range r.Edges {
		if e.Kind != "plane" {
			n++
		}
	}
	return n
}

func (r WaterAlign) planeN() int {
	n := 0
	for _, e := range r.Edges {
		if e.Kind == "plane" {
			n++
		}
	}
	return n
}

func (r WaterAlign) summary() string {
	return fmt.Sprintf("%d shared water bodies, %d plane seams, %d maps moved, %d regions, largest shared-level difference left %.2f, largest plane difference %.2f",
		r.sharedN(), r.planeN(), len(r.Offsets), len(r.Regions), r.MaxLeft, r.MaxPlane)
}

func (r WaterAlign) markdown() string {
	var b strings.Builder
	b.WriteString("## Water alignment (t465u, t472u)\n\n" + r.summary() + "\n\n")
	if len(r.Regions) > 0 {
		b.WriteString("Neighbour equalities only (shared water, then neighbouring planes). There is no regional or global target, because cities in the same overworld disagree by tens of cells. Mjolnir meets Geffen because they are neighbouring water planes. Isolated continents stay where they are.\n\n")
		b.WriteString("| region target | maps with water | why |\n|---|---|---|\n")
		for _, g := range r.Regions {
			fmt.Fprintf(&b, "| %.2f | %d | %s |\n", g.Target, g.Maps, g.Why)
		}
		b.WriteString("\n")
	}
	b.WriteString("| seam | kind | wet cells A/B | level A-B before | after |\n|---|---|---|---|---|\n")
	for _, e := range r.Edges {
		k := e.Kind
		if k == "" {
			k = "shared"
		}
		fmt.Fprintf(&b, "| %s / %s | %s | %d/%d | %.2f | %.2f |\n", e.A, e.B, k, e.WetA, e.WetB, e.Before, e.After)
	}
	if len(r.Levels) > 0 {
		b.WriteString("\n| map | world water after | offset change |\n|---|---|---|\n")
		ns := make([]string, 0, len(r.Levels))
		for n := range r.Levels {
			ns = append(ns, n)
		}
		sort.Strings(ns)
		for _, n := range ns {
			fmt.Fprintf(&b, "| %s | %.2f | %+.2f |\n", n, r.Levels[n], r.Offsets[n])
		}
	}
	if len(r.CityWater) > 0 {
		b.WriteString("\nCity water planes (cities were not moved). The comparison is the median of other city planes in the same neighbourhood; a non-zero difference is a conflict, not a reason to move the city.\n\n| city | world water | neighbourhood city median | difference |\n|---|---|---|---|\n")
		for _, c := range r.CityWater {
			fmt.Fprintf(&b, "| %s | %.2f | %.2f | %+.2f |\n", c.Map, c.Level, c.Target, c.Diff)
		}
	}
	if len(r.Steps) > 0 {
		b.WriteString("\nSeams whose new offset difference is at least 4 cells (the blend ramps these; listed so slope limits can be checked):\n\n| seam | induced step |\n|---|---|\n")
		for _, st := range r.Steps {
			fmt.Fprintf(&b, "| %s / %s | %.2f |\n", st.A, st.B, st.Step)
		}
	}
	return b.String()
}
