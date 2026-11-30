package main

import "math"

// cells is a read-only view of a map's GAT used by the seam cut search.
type cells interface {
	walk(x, y int) bool
	hgt(x, y int) float64
	size() (int, int)
}

func (m *MapInfo) hgt(x, y int) float64 { return float64(m.height(x, y)) }
func (m *MapInfo) size() (int, int)     { return m.W, m.H }
func (g *gatEdit) hgt(x, y int) float64 { return g.height(x, y) }
func (g *gatEdit) size() (int, int)     { return g.w, g.h }

func inside(c cells, x, y int) bool {
	w, h := c.size()
	return x >= 0 && y >= 0 && x < w && y < h
}

// cutResult is the quality of one straight seam line.
type cutResult struct {
	Line     int     // A-frame coordinate of the line; A owns it
	Dist     int     // signed cells from the portal; + is toward B
	Cells    int     // columns where either side is walkable
	Passable int     // columns walkable on both sides
	Dead     int     // columns walkable on one side only (a wall on the other map)
	MeanDH   float64 // mean |height step| over passable columns
	MaxDH    float64
	MeanDZ   float64 // signed mean height of A minus B (a constant map offset)
	Rough    float64 // mean |step - MeanDZ|: the step a map height offset cannot fix
}

func (r cutResult) mismatch() float64 {
	if r.Cells == 0 {
		return 1
	}
	return float64(r.Dead) / float64(r.Cells)
}

// evalCut compares A's cells on line L with B's cells one step past it.
// alongX: the line runs along x (north/south crossing). sA is +1 when A's
// interior is toward increasing coordinate. off is B's origin in A's frame.
func evalCut(a, b cells, alongX bool, sA int, off, portal Pt, L, reach int) cutResult {
	r := cutResult{Line: L}
	pc := portal.Y
	if !alongX {
		pc = portal.X
	}
	r.Dist = -sA * (L - pc)
	var sum, signed float64
	var steps []float64
	for t := -reach; t <= reach; t++ {
		var pa, pb Pt
		if alongX {
			pa = Pt{portal.X + t, L}
			pb = Pt{portal.X + t, L - sA}.Sub(off)
		} else {
			pa = Pt{L, portal.Y + t}
			pb = Pt{L - sA, portal.Y + t}.Sub(off)
		}
		if !inside(a, pa.X, pa.Y) || !inside(b, pb.X, pb.Y) {
			continue
		}
		wa, wb := a.walk(pa.X, pa.Y), b.walk(pb.X, pb.Y)
		if !wa && !wb {
			continue
		}
		r.Cells++
		if wa && wb {
			r.Passable++
			d := a.hgt(pa.X, pa.Y) - b.hgt(pb.X, pb.Y)
			dh := math.Abs(d)
			signed += d
			steps = append(steps, d)
			sum += dh
			r.MaxDH = math.Max(r.MaxDH, dh)
		} else {
			r.Dead++
		}
	}
	if r.Passable > 0 {
		r.MeanDH = sum / float64(r.Passable)
		r.MeanDZ = signed / float64(r.Passable)
		for _, d := range steps {
			r.Rough += math.Abs(d - r.MeanDZ)
		}
		r.Rough /= float64(r.Passable)
	}
	return r
}

const edgeGuard = 4

// bestCut searches every line within band cells of the portal for the one
// with the fewest dead ends (then smallest height roughness, then nearest the
// portal). The cut must keep at least one passable column.
func bestCut(a, b cells, alongX bool, sA int, off, portal Pt, reach, band int) (cutResult, cutResult) {
	pc := portal.Y
	if !alongX {
		pc = portal.X
	}
	atPortal := evalCut(a, b, alongX, sA, off, portal, pc, reach)
	best := cutResult{Cells: -1}
	bestScore := math.MaxFloat64
	aw, ah := a.size()
	bw, bh := b.size()
	for d := -band; d <= band; d++ {
		L := pc + d
		// never cut on the outermost rows: map edges often carry a walkable
		// artifact row that would make a fake "clean" seam
		la, lb := L, L-sA-off.Y
		lenA, lenB := ah, bh
		if !alongX {
			lb, lenA, lenB = L-sA-off.X, aw, bw
		}
		if la < edgeGuard || la >= lenA-edgeGuard || lb < edgeGuard || lb >= lenB-edgeGuard {
			continue
		}
		r := evalCut(a, b, alongX, sA, off, portal, L, reach)
		if r.Passable == 0 {
			continue
		}
		// fewest cells to edit, then smoothest, then nearest the portal
		score := float64(r.Dead) + math.Min(r.Rough, 20)*0.5 + float64(abs(d))*0.05
		if score < bestScore {
			best, bestScore = r, score
		}
	}
	if best.Cells < 0 {
		best = atPortal
	}
	return best, atPortal
}
