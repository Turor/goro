package main

import (
	"fmt"
	"math"
	"math/rand"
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
	// t488u: mjolnir_10's diagonal tilt is removed by its plan entry
	// (type level, mode untilt), which keeps terraces and hills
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

// fitRobustFloorPlane fits z = ax + ay y + c to the largest set of
// walkable dry cells that lie on one plane (RANSAC, then least-squares
// on the inliers). Hills, terrace steps and a flat plain that does not
// continue the slope are outliers, so a map-wide diagonal (mjolnir_10)
// is found without being pulled by them.
func fitRobustFloorPlane(m *MapInfo, z float64) floorPlane {
	var xs, ys, zs []float64
	for y := 0; y < m.H; y++ {
		for x := 0; x < m.W; x++ {
			if !m.walk(x, y) || isWater(m, y*m.W+x) {
				continue
			}
			xs = append(xs, float64(x))
			ys = append(ys, float64(y))
			zs = append(zs, z+float64(m.height(x, y)))
		}
	}
	pl := floorPlane{n: len(zs), med: median(zs)}
	if pl.n < 50 {
		return pl
	}
	const band, tries = 1.0, 600
	rng := rand.New(rand.NewSource(1))
	bestN := 0
	var bax, bay, bc float64
	for try := 0; try < tries; try++ {
		i, j, k := rng.Intn(len(zs)), rng.Intn(len(zs)), rng.Intn(len(zs))
		if i == j || j == k || i == k {
			continue
		}
		ax, ay, c, ok := solve3(
			xs[i], ys[i], 1, zs[i],
			xs[j], ys[j], 1, zs[j],
			xs[k], ys[k], 1, zs[k],
		)
		if !ok {
			continue
		}
		n := 0
		for t := range zs {
			if math.Abs(zs[t]-(ax*xs[t]+ay*ys[t]+c)) < band {
				n++
			}
		}
		if n > bestN {
			bestN, bax, bay, bc = n, ax, ay, c
		}
	}
	if bestN < 50 {
		return pl
	}
	var sx, sy, sz, sxx, syy, sxy, sxz, syz float64
	var in []int
	for t := range zs {
		if math.Abs(zs[t]-(bax*xs[t]+bay*ys[t]+bc)) < band {
			in = append(in, t)
			sx += xs[t]
			sy += ys[t]
			sz += zs[t]
			sxx += xs[t] * xs[t]
			syy += ys[t] * ys[t]
			sxy += xs[t] * ys[t]
			sxz += xs[t] * zs[t]
			syz += ys[t] * zs[t]
		}
	}
	n := float64(len(in))
	if ax, ay, c, ok := solve3(sxx, sxy, sx, sxz, sxy, syy, sy, syz, sx, sy, n, sz); ok {
		pl.ax, pl.ay, pl.c, pl.n = ax, ay, c, len(in)
	} else {
		pl.ax, pl.ay, pl.c, pl.n = bax, bay, bc, bestN
	}
	pl.rise = math.Hypot(math.Abs(pl.ax*float64(max(1, m.W-1))), math.Abs(pl.ay*float64(max(1, m.H-1))))
	var ssRes, ssTot, mean float64
	for _, t := range in {
		mean += zs[t]
	}
	mean /= float64(len(in))
	for _, t := range in {
		d, u := zs[t]-(pl.ax*xs[t]+pl.ay*ys[t]+pl.c), zs[t]-mean
		ssRes += d * d
		ssTot += u * u
	}
	if ssTot > 1e-9 {
		pl.r2 = 1 - ssRes/ssTot
	}
	return pl
}

// tiltDir is the compass point the plane rises toward (x east, y north).
func tiltDir(dx, dy float64) string {
	if math.Hypot(dx, dy) < 1 {
		return ""
	}
	// 8-wind, 0 = east, 90 = north
	deg := math.Atan2(dy, dx) * 180 / math.Pi
	if deg < 0 {
		deg += 360
	}
	names := []string{"east", "north-east", "north", "north-west", "west", "south-west", "south", "south-east"}
	return names[int(math.Round(deg/45))%8]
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
