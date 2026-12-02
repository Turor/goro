package main

import "math"

// edgeProfile is one lateral lane of a map's edge facing a gap: the cell the
// strip repeats outward.
type edgeProfile struct {
	h      float64 // world height
	walk   bool
	water  bool
	lane   int // inward depth of the first walkable cell, -1 when the lane is blocked
	wallH  float64
	nonNil bool
}

// edgeLane reads lateral lane i of map m facing side: a walkable lane keeps
// the floor of its first walkable cell within seamDepth of the drawn edge (the
// blocked border band is not repeated), a blocked lane keeps its edge cell as
// a wall.
func edgeLane(w *World, m *MapInfo, pos Pt, zoff float64, side Side, gap Rect, i int, portals []int) edgeProfile {
	var out edgeProfile
	out.lane = -1
	if m == nil {
		return out
	}
	d, ok := w.Drawn[m.Name]
	horiz := side == East || side == West
	at := func(depth int) (int, int, bool) {
		var wx, wy int
		if horiz {
			wy = gap.Y0 + i
			switch side {
			case East:
				wx = pos.X + m.W - 1
				if ok {
					wx = pos.X + d.East
				}
				wx -= depth
			default:
				wx = pos.X
				if ok {
					wx = pos.X + d.West
				}
				wx += depth
			}
		} else {
			wx = gap.X0 + i
			switch side {
			case North:
				wy = pos.Y + m.H - 1
				if ok {
					wy = pos.Y + d.North
				}
				wy -= depth
			default:
				wy = pos.Y
				if ok {
					wy = pos.Y + d.South
				}
				wy += depth
			}
		}
		x, y := wx-pos.X, wy-pos.Y
		if x < 0 || y < 0 || x >= m.W || y >= m.H {
			return 0, 0, false
		}
		return x, y, true
	}
	x0, y0, ok0 := at(0)
	if !ok0 {
		x0, y0 = 0, 0
		// outside the map's span on this lane: use the nearest edge cell
		var wx, wy int
		if horiz {
			wy = gap.Y0 + i
			wx = pos.X
			if side == East {
				wx = pos.X + m.W - 1
			}
		} else {
			wx = gap.X0 + i
			wy = pos.Y
			if side == North {
				wy = pos.Y + m.H - 1
			}
		}
		x0, y0 = min(max(wx-pos.X, 0), m.W-1), min(max(wy-pos.Y, 0), m.H-1)
	}
	out.nonNil = true
	out.wallH = zoff + float64(m.height(x0, y0))
	out.h, out.walk = out.wallH, false
	if m.Water != nil && m.Water[y0*m.W+x0] != 0 {
		out.water = true
	}
	maxDep := laneDepth(gapLateral(gap, side, i), portals)
	for dep := 0; dep < maxDep; dep++ {
		x, y, ok := at(dep)
		if !ok {
			break
		}
		if m.walk(x, y) && !m.Hidden[y*m.W+x] {
			out.lane = dep
			out.h = zoff + float64(m.height(x, y))
			out.walk = true
			if m.Water != nil && m.Water[y*m.W+x] != 0 {
				out.water = true
			}
			break
		}
	}
	return out
}

func smooth01(u float64) float64 { return u * u * (3 - 2*u) }

// projectStrip (t506u) fills a gap by extruding the parent map's edge terrain
// across it: every lateral lane repeats its edge cell (floor height, walk flag,
// water) outward, so floors, blocked banks and cliff walls run the length of
// the strip. Over the last blend cells before the far map the lane eases onto
// the far map's own edge lane, so heights, walk flags and walls meet it at the
// seam. Textures follow the parent's class (paint pass).
func projectStrip(w *World, z map[string]float64, p *Pair, parent string, side Side, r, full Rect, nm *MapInfo) *MapInfo {
	ww, hh := nm.W, nm.H
	pm := w.Maps[parent]
	omName := p.B
	if parent == p.B {
		omName = p.A
	}
	om := w.Maps[omName]
	pz, oz := z[parent], z[omName]
	horiz := side == East || side == West
	along := hh
	if !horiz {
		along = ww
	}
	pls := portalLaterals(w, p.A, p.B, horiz)
	src := make([]edgeProfile, along)
	dst := make([]edgeProfile, along)
	read := func(m *MapInfo, zoff float64, sd Side) []edgeProfile {
		out := make([]edgeProfile, along)
		lanes := 0
		for i := range out {
			out[i] = edgeLane(w, m, w.Pos[m.Name], zoff, sd, r, i, nil)
			if out[i].lane >= 0 {
				lanes++
			}
		}
		// an edge with almost no walkable lane keeps its entrance further in,
		// at the classic portal
		if lanes < 3 {
			for i := range out {
				out[i] = edgeLane(w, m, w.Pos[m.Name], zoff, sd, r, i, pls)
			}
		}
		return out
	}
	src = read(pm, pz, side)
	if om != nil {
		dst = read(om, oz, opposite(side))
	} else {
		dst = src
	}
	depth := ww
	if !horiz {
		depth = hh
	}
	blend := min(max(8, depth/4), 24)
	if blend > depth {
		blend = depth
	}
	for y := 0; y < hh; y++ {
		for x := 0; x < ww; x++ {
			i := y*ww + x
			wx, wy := r.X0+x, r.Y0+y
			var k, idx int // k = cells from the parent's edge
			switch side {
			case East:
				k, idx = wx-r.X0, y
			case West:
				k, idx = r.X1-wx, y
			case North:
				k, idx = wy-r.Y0, x
			default:
				k, idx = r.Y1-wy, x
			}
			idx = min(max(idx, 0), along-1)
			s, d := src[idx], dst[idx]
			u := 0.0
			if k >= depth-blend {
				u = float64(k-(depth-blend)+1) / float64(blend)
				u = math.Min(1, math.Max(0, u))
			}
			us := smooth01(u)
			from, walk := s, s.walk
			if u > 0.5 {
				walk = d.walk
				from = d
			}
			hs, hd := s.h, d.h
			if !s.walk {
				hs = s.wallH
			}
			if !d.walk {
				hd = d.wallH
			}
			if !d.nonNil {
				hd = hs
				walk = s.walk
			}
			nm.Height[i] = float32(hs*(1-us) + hd*us)
			if walk {
				nm.Walk[i] = 1
			}
			if s.water && u <= 0.5 || (d.water && u > 0.5) || (s.water && d.water) {
				nm.Water[i] = 1
			}
			_ = from
		}
	}
	raiseStripCliffs(nm, side, pm, om)
	rampSteepFaces(nm, side)
	if pm != nil && pm.WaterLevel != nil {
		lvl := *pm.WaterLevel + pz
		nm.WaterLevel = &lvl
	}
	sparseDecor(pm, nm, side)
	nm.Walkable = 0
	for _, v := range nm.Walk {
		if v != 0 {
			nm.Walkable++
		}
	}
	nm.BBox = Rect{0, 0, ww - 1, hh - 1}
	return nm
}

// extPortalDepth is how far in from a drawn edge a classic portal's entrance
// is still looked for (moc_fild11 keeps its west entrance 26 cells in).
const extPortalDepth = 48

// portalLaterals are the lateral world coordinates (y for an east-west gap,
// x for north-south) of the classic portals between a and b on both maps.
func portalLaterals(w *World, a, b string, horiz bool) []int {
	var out []int
	for _, c := range w.Crossings {
		if !(c.A == a && c.B == b || c.A == b && c.B == a) {
			continue
		}
		for _, e := range []struct {
			n string
			p Pt
		}{{c.A, c.PortalA}, {c.B, c.PortalB}} {
			pp, ok := w.Pos[e.n]
			if !ok {
				continue
			}
			if horiz {
				out = append(out, pp.Y+e.p.Y)
			} else {
				out = append(out, pp.X+e.p.X)
			}
		}
	}
	return out
}

func gapLateral(gap Rect, side Side, i int) int {
	if side == East || side == West {
		return gap.Y0 + i
	}
	return gap.X0 + i
}

// laneDepth is how deep a lane is scanned for its first walkable cell: the
// usual border band, or further within a few cells of a classic portal.
func laneDepth(t int, portals []int) int {
	for _, p := range portals {
		if abs(t-p) <= 8 {
			return extPortalDepth
		}
	}
	return seamDepth
}
