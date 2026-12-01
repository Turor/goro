package main

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// Water alignment (t465u): a map's water plane is one level over the whole
// map, so two maps that share a body of water across a seam can only show
// it at one level if their whole-map height offsets put the two planes at
// the same world height. The offsets of every map in a water-sharing
// component are solved together (least squares: each shared body pulls its
// two maps' world water levels together; every dry seam weakly keeps its
// baseline step, so the dry neighbours of a moved map move with it and the
// leftover lands on the seams nearest the fixed maps; a tiny pull keeps a
// free component at its baseline). Cities and vanilla maps keep their offset (their
// terrain takes precedence), so the fields around them move. Each map moves
// as a whole (terrain, water plane, models and markers all hang off the
// per-map offset), and the steps this opens at the map's other seams are
// ramped by the seam blend.

const (
	alignMinWet = 50   // water cells each map must have in the overlap to share a body
	alignW      = 1.0  // pull of a shared body
	alignSoft   = 1e-2 // pull of a dry seam toward its baseline step
	alignLambda = 1e-4 // pull toward the baseline offset (keeps components anchored)
)

// WaterEdge is one shared body of water across a seam.
type WaterEdge struct {
	A      string  `json:"a"`
	B      string  `json:"b"`
	WetA   int     `json:"wet_a"`
	WetB   int     `json:"wet_b"`
	Before float64 `json:"level_diff_before"` // world water level A - B
	After  float64 `json:"level_diff_after"`
}

// WaterAlign is the result of the pass.
type WaterAlign struct {
	Edges   []WaterEdge        `json:"edges"`
	Offsets map[string]float64 `json:"offsets"` // whole-map height change per moved map
	Fixed   []string           `json:"fixed,omitempty"`
	MaxLeft float64            `json:"max_level_diff_after"`
	Moved   int                `json:"maps_moved"`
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
	for _, k := range sortedPairKeys(pairs) {
		g, ok := pairSeam(w, k[0], k[1])
		if !ok {
			continue
		}
		la, okA := waterLevel(w, z, g.a)
		lb, okB := waterLevel(w, z, g.b)
		if !okA || !okB {
			continue
		}
		wa, wb := 0, 0
		for s := g.s0; s <= g.s1; s++ {
			for t := g.t0; t <= g.t1; t++ {
				if g.wet(w, z, g.a, s, t) {
					wa++
				}
				if g.wet(w, z, g.b, s, t) {
					wb++
				}
			}
		}
		if fixed(g.a) && fixed(g.b) {
			continue
		}
		if wa < alignMinWet || wb < alignMinWet {
			// no shared water: the seam keeps its baseline step, weakly,
			// so a moved map carries its dry neighbours along instead of
			// leaving all of its offset as a ramp on their seams
			edges = append(edges, edge{g.a, g.b, 0, alignSoft})
			continue
		}
		edges = append(edges, edge{g.a, g.b, lb - la, alignW})
		res.Edges = append(res.Edges, WaterEdge{A: g.a, B: g.b, WetA: wa, WetB: wb, Before: round2(la - lb)})
	}
	d := map[string]float64{}
	nb := map[string][]int{}
	for i, e := range edges {
		nb[e.a] = append(nb[e.a], i)
		nb[e.b] = append(nb[e.b], i)
	}
	names := sortedKeys(nb)
	for _, n := range names {
		if fixed(n) {
			res.Fixed = append(res.Fixed, n)
		}
	}
	// only components that hold a shared body of water move
	wetComp := map[string]bool{}
	{
		seen := map[string]bool{}
		for _, start := range names {
			if seen[start] {
				continue
			}
			comp, wet := []string{}, false
			stack := []string{start}
			seen[start] = true
			for len(stack) > 0 {
				n := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				comp = append(comp, n)
				if fixed(n) {
					continue // a fixed map splits the graph
				}
				for _, i := range nb[n] {
					e := edges[i]
					if e.w == alignW {
						wet = true
					}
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
			if wet {
				for _, n := range comp {
					wetComp[n] = true
				}
			}
		}
	}
	// Gauss-Seidel on the normal equations (the graphs are a few maps)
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
	for i := range res.Edges {
		e := &res.Edges[i]
		la, _ := waterLevel(w, z, e.A)
		lb, _ := waterLevel(w, z, e.B)
		e.After = round2(la - lb)
		res.MaxLeft = math.Max(res.MaxLeft, math.Abs(e.After))
	}
	return res
}

func (r WaterAlign) summary() string {
	return fmt.Sprintf("%d shared water bodies, %d maps moved, largest level difference left %.2f", len(r.Edges), len(r.Offsets), r.MaxLeft)
}

func (r WaterAlign) markdown() string {
	var b strings.Builder
	b.WriteString("## Water alignment (t465u)\n\n" + r.summary() + "\n\n| seam | wet cells A/B | level A-B before | after |\n|---|---|---|---|\n")
	for _, e := range r.Edges {
		fmt.Fprintf(&b, "| %s / %s | %d/%d | %.2f | %.2f |\n", e.A, e.B, e.WetA, e.WetB, e.Before, e.After)
	}
	b.WriteString("\n| map | offset change |\n|---|---|\n")
	ns := make([]string, 0, len(r.Offsets))
	for n := range r.Offsets {
		ns = append(ns, n)
	}
	sort.Strings(ns)
	for _, n := range ns {
		fmt.Fprintf(&b, "| %s | %+.2f |\n", n, r.Offsets[n])
	}
	return b.String()
}
