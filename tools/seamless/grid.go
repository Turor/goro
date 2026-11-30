package main

import (
	"hash/fnv"
	"image"
	"image/color"
)

// Grid overlay colours (one pixel per GAT cell, row 0 = north).
var (
	gridBlocked  = color.NRGBA{30, 30, 38, 200}
	gridWater    = color.NRGBA{40, 110, 230, 190}
	gridDouble   = color.NRGBA{235, 35, 35, 230}  // walkable in a map that is not a neighbour too
	gridSeam     = color.NRGBA{250, 215, 40, 220} // walkable on both sides of a neighbour seam
	gridSeamWall = color.NRGBA{255, 120, 0, 235}  // walkable here, the neighbour's cell at the same spot is not
	gridEdge     = color.NRGBA{225, 60, 225, 220} // border wall flattened as an artifact
	gridPlan     = color.NRGBA{255, 255, 255, 255}
	gridValley   = color.NRGBA{90, 255, 140, 235} // blocked cell carved walkable by a valley
)

func ownerColour(n string) color.NRGBA {
	h := fnv.New32a()
	h.Write([]byte(n))
	v := h.Sum32()
	hue := float64(v%360) / 60
	c := 0.55
	x := c * (1 - absF(mod2(hue)-1))
	var r, g, b float64
	switch int(hue) {
	case 0:
		r, g = c, x
	case 1:
		r, g = x, c
	case 2:
		g, b = c, x
	case 3:
		g, b = x, c
	case 4:
		r, b = x, c
	default:
		r, b = c, x
	}
	m := 0.3
	return color.NRGBA{uint8((r + m) * 255), uint8((g + m) * 255), uint8((b + m) * 255), 110}
}

func absF(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

func mod2(v float64) float64 {
	for v >= 2 {
		v -= 2
	}
	return v
}

// GridStats counts the overlay classes of one map.
type GridStats struct {
	Double, Seam, SeamWall, Edge, Valley int
}

// GridOverlay paints map n's GAT cells: walkable in its owner colour,
// blocked, water, cells claimed by a non-neighbour too (red), seam cells
// shared with a neighbour (yellow), seam cells the neighbour blocks
// (orange), flattened border walls (magenta), cells a valley carved
// walkable (green) and plan regions (white box).
func GridOverlay(w *World, plan []PlanResult, n string) (*image.NRGBA, GridStats) {
	m := w.Maps[n]
	img := image.NewNRGBA(image.Rect(0, 0, m.W, m.H))
	var st GridStats
	nbr := map[string]bool{}
	for _, p := range w.Pairs {
		if p.A == n {
			nbr[p.B] = true
		} else if p.B == n {
			nbr[p.A] = true
		}
	}
	type other struct {
		m   *MapInfo
		off Pt // other's origin in n's frame
		nbr bool
	}
	var others []other
	me := w.Maps[n].BBox.Add(w.Pos[n].X, w.Pos[n].Y)
	for o, p := range w.Pos {
		if o == n || w.Component[o] != w.Component[n] {
			continue
		}
		om := w.Maps[o]
		if om.Walk == nil || me.Intersect(Rect{p.X, p.Y, p.X + om.W - 1, p.Y + om.H - 1}).Empty() {
			continue
		}
		others = append(others, other{om, p.Sub(w.Pos[n]), nbr[o]})
	}
	own := ownerColour(n)
	for y := 0; y < m.H; y++ {
		for x := 0; x < m.W; x++ {
			i := y*m.W + x
			c := gridBlocked
			switch {
			case m.Water != nil && m.Water[i] != 0:
				c = gridWater
			case m.Walk[i] != 0:
				c = own
				for _, o := range others {
					ox, oy := x-o.off.X, y-o.off.Y
					if ox < 0 || oy < 0 || ox >= o.m.W || oy >= o.m.H {
						continue
					}
					ow := o.m.walk(ox, oy)
					switch {
					case !o.nbr && ow:
						c = gridDouble
					case o.nbr && ow && c != gridDouble:
						c = gridSeam
					case o.nbr && !ow && c == own:
						c = gridSeamWall
					}
				}
			}
			if _, ok := m.Flattened[i]; ok {
				c = gridEdge
			}
			if _, ok := m.Carved[i]; ok && m.Walk[i] != 0 && c != gridDouble {
				c = gridValley
			}
			switch c {
			case gridDouble:
				st.Double++
			case gridSeam:
				st.Seam++
			case gridSeamWall:
				st.SeamWall++
			case gridEdge:
				st.Edge++
			case gridValley:
				st.Valley++
			}
			img.SetNRGBA(x, m.H-1-y, c)
		}
	}
	for _, r := range plan {
		g, ok := r.Regions[n]
		if !ok || g.Empty() {
			continue
		}
		for x := g.X0; x <= g.X1; x++ {
			setIn(img, m, x, g.Y0)
			setIn(img, m, x, g.Y1)
		}
		for y := g.Y0; y <= g.Y1; y++ {
			setIn(img, m, g.X0, y)
			setIn(img, m, g.X1, y)
		}
	}
	return img, st
}

func setIn(img *image.NRGBA, m *MapInfo, x, y int) {
	if x >= 0 && y >= 0 && x < m.W && y < m.H {
		img.SetNRGBA(x, m.H-1-y, gridPlan)
	}
}
