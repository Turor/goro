package main

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

var (
	colBG       = color.RGBA{18, 20, 26, 255}
	colTown     = color.RGBA{214, 178, 92, 255}
	colField    = color.RGBA{88, 150, 96, 255}
	colField2   = color.RGBA{70, 122, 118, 255}
	colSeam     = color.RGBA{230, 220, 120, 255}
	colOverlap  = color.RGBA{235, 50, 50, 255}
	colOutline  = color.RGBA{90, 96, 110, 255}
	colConflict = color.RGBA{255, 70, 70, 255}
	colMinor    = color.RGBA{255, 160, 40, 255}
	colClean    = color.RGBA{80, 220, 255, 255}
	colBad      = color.RGBA{255, 60, 230, 255}
	colText     = color.RGBA{235, 238, 245, 255}
)

// RenderWorld draws every placed component. scale is cells per pixel.
func RenderWorld(w *World, path string, maxWidth int) error {
	type box struct {
		r      Rect
		ox, oy int // pixel origin of the component
	}
	boxes := make([]box, len(w.Components))
	for i, comp := range w.Components {
		r := Rect{math.MaxInt32, math.MaxInt32, math.MinInt32, math.MinInt32}
		for _, n := range comp {
			m := w.Maps[n]
			p := w.Pos[n]
			r.X0, r.Y0 = min(r.X0, p.X), min(r.Y0, p.Y)
			r.X1, r.Y1 = max(r.X1, p.X+m.W-1), max(r.Y1, p.Y+m.H-1)
		}
		boxes[i].r = r
	}
	// scale so the largest component is about maxWidth*0.75 wide
	big := boxes[0].r
	scale := math.Max(1, float64(max(big.X1-big.X0, big.Y1-big.Y0))/float64(maxWidth)*1.35)
	pw := func(c int) int { return int(float64(c) / scale) }
	// shelf-pack components: largest first on the left, the rest in columns
	pad := 30
	x0, y0, colW := pad, pad+40, 0
	height := 0
	boxes[0].ox, boxes[0].oy = x0, y0
	x0 += pw(big.X1-big.X0) + pad
	height = y0 + pw(big.Y1-big.Y0)
	cx, cy := x0, y0
	for i := 1; i < len(boxes); i++ {
		bw, bh := pw(boxes[i].r.X1-boxes[i].r.X0)+1, pw(boxes[i].r.Y1-boxes[i].r.Y0)+1
		if cy+bh > height && cy > y0 {
			cx += colW + pad
			cy = y0
			colW = 0
		}
		boxes[i].ox, boxes[i].oy = cx, cy
		cy += bh + pad + 14
		colW = max(colW, bw)
		height = max(height, cy)
	}
	width := cx + colW + pad
	img := image.NewRGBA(image.Rect(0, 0, width, height+pad+60))
	draw.Draw(img, img.Bounds(), &image.Uniform{colBG}, image.Point{}, draw.Src)

	toPx := func(ci int, wx, wy int) (int, int) {
		b := boxes[ci]
		// world +y is north: flip so north is up
		return b.ox + pw(wx-b.r.X0), b.oy + pw(b.r.Y1-wy)
	}
	owner := map[[2]int]string{}
	conflictCell := map[[2]int]bool{}
	adjacent := map[[2]string]bool{}
	for _, p := range w.Pairs {
		adjacent[pairKey(p.A, p.B)] = true
	}
	for ci, comp := range w.Components {
		for k, n := range comp {
			m := w.Maps[n]
			p := w.Pos[n]
			col := colField
			if k%2 == 1 {
				col = colField2
			}
			if m.Class == "town" {
				col = colTown
			}
			step := max(1, int(scale))
			for y := 0; y < m.H; y += step {
				for x := 0; x < m.W; x += step {
					if !m.walk(x, y) {
						continue
					}
					px, py := toPx(ci, p.X+x, p.Y+y)
					key := [2]int{px, py}
					c := col
					if prev, ok := owner[key]; ok && prev != n {
						if adjacent[pairKey(prev, n)] {
							c = colSeam
						} else {
							c = colOverlap
							conflictCell[key] = true
						}
					}
					if conflictCell[key] {
						c = colOverlap
					}
					owner[key] = n
					img.SetRGBA(px, py, c)
				}
			}
		}
	}
	face := basicfont.Face7x13
	label := func(x, y int, s string, c color.RGBA) {
		d := &font.Drawer{Dst: img, Src: &image.Uniform{c}, Face: face, Dot: fixed.P(x, y)}
		d.DrawString(s)
	}
	conflict := map[string]bool{}
	heavy := map[string]bool{}
	for _, s := range w.Scores {
		if s.Score >= 20 {
			conflict[s.Map] = true
		}
		if s.Score >= 100 {
			heavy[s.Map] = true
		}
	}
	for ci, comp := range w.Components {
		for _, n := range comp {
			m := w.Maps[n]
			p := w.Pos[n]
			bb := m.BBox.Add(p.X, p.Y)
			x0, y1 := toPx(ci, bb.X0, bb.Y0)
			x1, y0 := toPx(ci, bb.X1, bb.Y1)
			c := colOutline
			if conflict[n] {
				c = colMinor
			}
			if heavy[n] {
				c = colConflict
			}
			rectOutline(img, x0, y0, x1, y1, c)
			if heavy[n] {
				rectOutline(img, x0+1, y0+1, x1-1, y1-1, c)
			}
			label(x0+3, y0+12, n, colText)
		}
	}
	for _, c := range w.Crossings {
		ci := w.Component[c.A]
		pa := c.PortalA.Add(w.Pos[c.A])
		x, y := toPx(ci, pa.X, pa.Y)
		if len(c.Issues) == 0 {
			disc(img, x, y, 3, colClean)
		} else {
			cross(img, x, y, 5, colBad)
		}
	}
	label(pad, 24, "GoRO seamless overworld: stitched GAT walkability (north up). gold=town green/teal=field yellow=seam overlap red=overlap with a non-neighbour", colText)
	label(pad, 40, "outline: grey=clean orange=edits (score 20-99) red=heavy edits (score>=100)  cyan dot=clean crossing  magenta x=crossing with issues", colText)
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}

func rectOutline(img *image.RGBA, x0, y0, x1, y1 int, c color.RGBA) {
	for x := x0; x <= x1; x++ {
		img.SetRGBA(x, y0, c)
		img.SetRGBA(x, y1, c)
	}
	for y := y0; y <= y1; y++ {
		img.SetRGBA(x0, y, c)
		img.SetRGBA(x1, y, c)
	}
}

func disc(img *image.RGBA, cx, cy, r int, c color.RGBA) {
	for y := -r; y <= r; y++ {
		for x := -r; x <= r; x++ {
			if x*x+y*y <= r*r {
				img.SetRGBA(cx+x, cy+y, c)
			}
		}
	}
}

func cross(img *image.RGBA, cx, cy, r int, c color.RGBA) {
	for t := -r; t <= r; t++ {
		for k := -1; k <= 1; k++ {
			img.SetRGBA(cx+t, cy+t+k, c)
			img.SetRGBA(cx+t, cy-t+k, c)
		}
	}
}
