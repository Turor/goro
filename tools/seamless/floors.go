package main

import (
	"fmt"
	"math"
	"strings"
)

// floorTiltMin is the smallest map-wide floor rise (cell units across the
// whole map) we treat as an unintended tilt to flatten.
const floorTiltMin = 4.0

// dryDropMin is the smallest mismatch between a dry map's floor and its
// neighbours' seam floors that we close with a whole-map offset.
const dryDropMin = 1.0

// FloorFix is one map whose floor was flattened or whose dry plane was
// fitted to its neighbours.
type FloorFix struct {
	Map    string  `json:"map"`
	Kind   string  `json:"kind"` // flatten, dry_offset
	TiltX  float64 `json:"tilt_x,omitempty"`
	TiltY  float64 `json:"tilt_y,omitempty"`
	Rise   float64 `json:"rise,omitempty"`
	Offset float64 `json:"offset,omitempty"`
	Seam   float64 `json:"neighbour_seam,omitempty"`
	Detail string  `json:"detail"`
}

// FloorReport is the flatten / dry-offset section of the plan.
type FloorReport struct {
	Flattened int        `json:"flattened"`
	DryMoved  int        `json:"dry_moved"`
	Fixes     []FloorFix `json:"fixes"`
	Skipped   []FloorFix `json:"audited_ok,omitempty"`
}

func (r FloorReport) summary() string {
	return fmt.Sprintf("%d floors flattened, %d dry maps moved to their neighbours", r.Flattened, r.DryMoved)
}

func (r FloorReport) markdown() string {
	var b strings.Builder
	b.WriteString("## Floors (t479u, t480u)\n\n" + r.summary() + "\n\n")
	b.WriteString("A map-wide diagonal or axial tilt on the walkable floor is removed so the floor stays flat at its aligned level; only a short seam band is then ramped to the neighbours. A dry map (no water plane) is offset as a whole to the least-squares fit of its neighbours' seam floor heights.\n\n")
	if len(r.Fixes) == 0 {
		b.WriteString("No map needed a floor flatten or a dry offset.\n")
		return b.String()
	}
	b.WriteString("| map | action | rise / offset | why |\n|---|---|---|---|\n")
	for _, f := range r.Fixes {
		v := f.Offset
		if f.Kind == "flatten" {
			v = f.Rise
		}
		b.WriteString(fmt.Sprintf("| %s | %s | %.2f | %s |\n", f.Map, f.Kind, v, f.Detail))
	}
	return b.String()
}

type floorPlane struct {
	ax, ay, c float64
	n         int
	rise      float64
	med       float64
	r2        float64
}

// applyFloorFixes flattens unintended map-wide floor tilts and drops dry
// maps that sit above (or below) their neighbours. z is updated in place.
func applyFloorFixes(w *World, z map[string]float64) FloorReport {
	rep := FloorReport{}
	if w == nil {
		return rep
	}
	for _, n := range sortedKeys(w.Maps) {
		m := w.Maps[n]
		if m == nil || m.Walk == nil || fixedTerrain(m) || m.Vanilla || m.Class == "fill" {
			continue
		}
		pl := fitFloorPlane(m, z[n])
		if pl.n < 50 {
			continue
		}
		dry := !hasWaterPlane(m)
		neigh, ok := neighbourSeamFloor(w, z, n)
		if pl.rise >= floorTiltMin && pl.r2 >= 0.80 {
			flattenFloor(m, pl)
			f := FloorFix{Map: n, Kind: "flatten", TiltX: round2(pl.ax * float64(m.W-1)), TiltY: round2(pl.ay * float64(m.H-1)), Rise: round2(pl.rise),
				Detail: fmt.Sprintf("removed a planar floor tilt of %.1f (R² %.2f; x %.1f, y %.1f); floor stays flat at %.1f", pl.rise, pl.r2, pl.ax*float64(m.W-1), pl.ay*float64(m.H-1), pl.med)}
			if ok {
				f.Seam = round2(neigh)
				f.Detail += fmt.Sprintf("; north/east-style seams sit at %.1f", neigh)
			}
			rep.Fixes = append(rep.Fixes, f)
			rep.Flattened++
		} else if pl.rise >= floorTiltMin {
			rep.Skipped = append(rep.Skipped, FloorFix{Map: n, Kind: "tilt_authored", Rise: round2(pl.rise), TiltX: round2(pl.ax * float64(m.W-1)), TiltY: round2(pl.ay * float64(m.H-1)),
				Detail: fmt.Sprintf("floor rise %.1f but R² %.2f is below 0.80, left as authored relief", pl.rise, pl.r2)})
		} else if !dry && pl.rise >= floorTiltMin/2 {
			rep.Skipped = append(rep.Skipped, FloorFix{Map: n, Kind: "tilt_ok", Rise: round2(pl.rise), Detail: "floor tilt under the flatten threshold"})
		}
		if dry && ok {
			// LS offset: move the map so its edge floor meets the neighbours
			cur := edgeFloorMean(m, z[n])
			d := neigh - cur
			if math.Abs(d) >= dryDropMin {
				z[n] += d
				if w.Z != nil {
					w.Z[n] = z[n]
				}
				rep.Fixes = append(rep.Fixes, FloorFix{Map: n, Kind: "dry_offset", Offset: round2(d), Seam: round2(neigh),
					Detail: fmt.Sprintf("no water plane; offset %+0.1f so the floor meets neighbour seams at %.1f", d, neigh)})
				rep.DryMoved++
			}
		}
	}
	// t479u: mjolnir_10's floor is a shallow diagonal (poor R²) from the
	// north/east seam blend. Flatten the interior to its median and fade
	// only a short edge band so those neighbours still meet it.
	for _, n := range []string{"mjolnir_10"} {
		m := w.Maps[n]
		if m == nil || m.Walk == nil || fixedTerrain(m) || m.Vanilla {
			continue
		}
		f, ok := flattenInteriorFloor(m, z[n], 16)
		if ok {
			f.Map = n
			rep.Fixes = append(rep.Fixes, f)
			rep.Flattened++
		}
	}
	return rep
}

func hasWaterPlane(m *MapInfo) bool { return hasVisibleWater(m) }

func isFloorCell(m *MapInfo, x, y int, z, med, band float64) bool {
	if !m.walk(x, y) {
		return false
	}
	if isWater(m, y*m.W+x) {
		return false
	}
	h := z + float64(m.height(x, y))
	return math.Abs(h-med) <= band
}

func walkableHeights(m *MapInfo, z float64) []float64 {
	var hs []float64
	for y := 0; y < m.H; y++ {
		for x := 0; x < m.W; x++ {
			if !m.walk(x, y) || isWater(m, y*m.W+x) {
				continue
			}
			hs = append(hs, z+float64(m.height(x, y)))
		}
	}
	return hs
}

func fitFloorPlane(m *MapInfo, z float64) floorPlane {
	hs := walkableHeights(m, z)
	pl := floorPlane{med: median(hs), n: len(hs)}
	if pl.n < 20 {
		return pl
	}
	// floor = walkable cells within 4 of the lower quartile / median
	band := 4.0
	var xs, ys, zs []float64
	for y := 0; y < m.H; y++ {
		for x := 0; x < m.W; x++ {
			if !isFloorCell(m, x, y, z, pl.med, band) {
				continue
			}
			xs = append(xs, float64(x))
			ys = append(ys, float64(y))
			zs = append(zs, z+float64(m.height(x, y)))
		}
	}
	pl.n = len(zs)
	if pl.n < 20 {
		return pl
	}
	// least-squares z = ax + ay y + c
	var sx, sy, sz, sxx, syy, sxy, sxz, syz float64
	n := float64(len(zs))
	for i := range zs {
		sx += xs[i]
		sy += ys[i]
		sz += zs[i]
		sxx += xs[i] * xs[i]
		syy += ys[i] * ys[i]
		sxy += xs[i] * ys[i]
		sxz += xs[i] * zs[i]
		syz += ys[i] * zs[i]
	}
	// normal equations for [sxx sxy sx; sxy syy sy; sx sy n] [ax; ay; c] = [sxz; syz; sz]
	ax, ay, c, ok := solve3(
		sxx, sxy, sx, sxz,
		sxy, syy, sy, syz,
		sx, sy, n, sz,
	)
	if !ok {
		return pl
	}
	pl.ax, pl.ay, pl.c = ax, ay, c
	rx := math.Abs(ax * float64(max(1, m.W-1)))
	ry := math.Abs(ay * float64(max(1, m.H-1)))
	pl.rise = math.Hypot(rx, ry)
	var ssRes, ssTot, mean float64
	for _, z := range zs {
		mean += z
	}
	mean /= float64(len(zs))
	for i, z := range zs {
		pred := ax*xs[i] + ay*ys[i] + c
		d, t := z-pred, z-mean
		ssRes += d * d
		ssTot += t * t
	}
	if ssTot > 1e-9 {
		pl.r2 = 1 - ssRes/ssTot
	}
	return pl
}

func solve3(a11, a12, a13, b1, a21, a22, a23, b2, a31, a32, a33, b3 float64) (x, y, z float64, ok bool) {
	det := a11*(a22*a33-a23*a32) - a12*(a21*a33-a23*a31) + a13*(a21*a32-a22*a31)
	if math.Abs(det) < 1e-9 {
		return 0, 0, 0, false
	}
	x = (b1*(a22*a33-a23*a32) - a12*(b2*a33-a23*b3) + a13*(b2*a32-a22*b3)) / det
	y = (a11*(b2*a33-a23*b3) - b1*(a21*a33-a23*a31) + a13*(a21*b3-b2*a31)) / det
	z = (a11*(a22*b3-b2*a32) - a12*(a21*b3-b2*a31) + b1*(a21*a32-a22*a31)) / det
	return x, y, z, true
}

func flattenFloor(m *MapInfo, pl floorPlane) {
	// subtract the plane, then add back the median so the aligned
	// level (and any water plane) stays where it is
	for y := 0; y < m.H; y++ {
		for x := 0; x < m.W; x++ {
			want := pl.ax*float64(x) + pl.ay*float64(y) + pl.c
			m.Height[y*m.W+x] += float32(pl.med - want)
		}
	}
}

func edgeFloorMean(m *MapInfo, z float64) float64 {
	hs := walkableHeights(m, z)
	if len(hs) == 0 {
		return z
	}
	return median(hs)
}

func neighbourSeamFloor(w *World, z map[string]float64, n string) (float64, bool) {
	var hs []float64
	for _, p := range w.Pairs {
		other := ""
		var side Side
		if p.A == n {
			other = p.B
			if s, _, ok := pairFacing(w, p); ok {
				side = s
			}
		} else if p.B == n {
			other = p.A
			if _, s, ok := pairFacing(w, p); ok {
				side = s
			}
		} else {
			continue
		}
		om := w.Maps[other]
		if om == nil || om.Walk == nil {
			continue
		}
		// only wet (or otherwise water-aligned) neighbours set the target,
		// so a cluster of dry maps does not drag itself around
		if !hasWaterPlane(om) {
			continue
		}
		// sample the neighbour's facing edge (opposite of our side)
		face := opposite(side)
		if side == "" {
			continue
		}
		lim := om.H
		if face == North || face == South {
			lim = om.W
		}
		for i := 0; i < lim; i++ {
			x, y := drawnEdgeCell(w, other, face, i)
			if x < 0 || !om.walk(x, y) {
				continue
			}
			if isWater(om, y*om.W+x) {
				continue
			}
			hs = append(hs, z[other]+float64(om.height(x, y)))
		}
	}
	if len(hs) < 8 {
		return 0, false
	}
	return median(hs), true
}

func flattenInteriorFloor(m *MapInfo, z float64, fade int) (FloorFix, bool) {
	var hs []float64
	for y := fade; y < m.H-fade; y++ {
		for x := fade; x < m.W-fade; x++ {
			if !m.walk(x, y) || isWater(m, y*m.W+x) {
				continue
			}
			hs = append(hs, z+float64(m.height(x, y)))
		}
	}
	if len(hs) < 50 {
		return FloorFix{}, false
	}
	med := median(hs)
	band := 8.0 // mild floor ramps (the mjolnir_10 diagonal is ~5)
	n := 0
	var maxd float64
	for y := 0; y < m.H; y++ {
		for x := 0; x < m.W; x++ {
			if !m.walk(x, y) || isWater(m, y*m.W+x) {
				continue
			}
			h := z + float64(m.height(x, y))
			if math.Abs(h-med) > band {
				continue // leave cliffs and real hills
			}
			edge := min(x, y, m.W-1-x, m.H-1-y)
			t := 0.0
			if fade > 0 && edge < fade {
				t = 1 - float64(edge)/float64(fade)
			}
			want := med*(1-t) + h*t
			d := want - h
			if math.Abs(d) < 0.01 {
				continue
			}
			m.Height[y*m.W+x] += float32(d)
			n++
			if math.Abs(d) > maxd {
				maxd = math.Abs(d)
			}
		}
	}
	if n == 0 {
		return FloorFix{}, false
	}
	return FloorFix{Kind: "flatten_interior", Rise: round2(maxd),
		Detail: fmt.Sprintf("interior floor flattened to %.1f (%d cells, max shift %.1f, %d-cell edge fade)", med, n, maxd, fade)}, true
}
