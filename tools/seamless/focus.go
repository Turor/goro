package main

import (
	"fmt"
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
	colLink  = color.RGBA{255, 150, 30, 255}
	colFootp = color.RGBA{34, 37, 46, 255}
	focusPal = []color.RGBA{{88, 150, 96, 255}, {70, 122, 150, 255}, {150, 128, 80, 255}, {120, 96, 150, 255}, {80, 140, 130, 255}, {150, 100, 96, 255}}
)

// RenderFocus draws a close-up of some placed maps in world position:
// height-shaded walkable cells, seam overlaps yellow, overlaps between maps
// that are not neighbours red (the cells that conflict), crossings whose
// loop does not close as magenta error vectors, and plan links as orange
// lines between their closest walkable cells with their tile regions.
func RenderFocus(w *World, f PlanFocus, res []PlanResult, path string, maxPx int) error {
	comp := -1
	r := Rect{math.MaxInt32, math.MaxInt32, math.MinInt32, math.MinInt32}
	for _, n := range f.Maps {
		p, ok := w.Pos[n]
		if !ok {
			continue
		}
		if comp < 0 {
			comp = w.Component[n]
		}
		if w.Component[n] != comp {
			continue
		}
		m := w.Maps[n]
		r = Rect{min(r.X0, p.X), min(r.Y0, p.Y), max(r.X1, p.X+m.W-1), max(r.Y1, p.Y+m.H-1)}
	}
	if comp < 0 {
		return fmt.Errorf("none of %v is placed", f.Maps)
	}
	mg := f.Margin
	r = Rect{r.X0 - mg, r.Y0 - mg, r.X1 + mg, r.Y1 + mg}
	scale := math.Max(0.25, float64(max(r.X1-r.X0, r.Y1-r.Y0))/float64(maxPx))
	head := 56
	W, H := int(float64(r.X1-r.X0+1)/scale)+1, int(float64(r.Y1-r.Y0+1)/scale)+1+head
	img := image.NewRGBA(image.Rect(0, 0, W, H+20))
	draw.Draw(img, img.Bounds(), &image.Uniform{colBG}, image.Point{}, draw.Src)
	toPx := func(x, y float64) (int, int) {
		return int((x - float64(r.X0)) / scale), head + int((float64(r.Y1)-y)/scale)
	}
	adjacent := map[[2]string]bool{}
	for _, p := range w.Pairs {
		adjacent[pairKey(p.A, p.B)] = true
	}
	owner := make([]string, W*H)
	walkPx := make([]bool, W*H)
	conflicts := 0
	var names []string
	for _, n := range w.Components[comp] {
		m := w.Maps[n]
		p := w.Pos[n]
		if (Rect{p.X, p.Y, p.X + m.W - 1, p.Y + m.H - 1}).Intersect(r).Empty() {
			continue
		}
		names = append(names, n)
	}
	// footprints first, then walkable cells
	for _, n := range names {
		m, p := w.Maps[n], w.Pos[n]
		x0, y0 := toPx(float64(p.X), float64(p.Y+m.H-1))
		x1, y1 := toPx(float64(p.X+m.W-1), float64(p.Y))
		for y := max(head, y0); y <= min(H-1, y1); y++ {
			for x := max(0, x0); x <= min(W-1, x1); x++ {
				img.SetRGBA(x, y, colFootp)
			}
		}
	}
	for k, n := range names {
		m, p := w.Maps[n], w.Pos[n]
		base := focusPal[k%len(focusPal)]
		if m.Class == "town" {
			base = colTown
		}
		x0, y0 := toPx(float64(p.X), float64(p.Y+m.H))
		x1, y1 := toPx(float64(p.X+m.W), float64(p.Y))
		for py := max(head, y0); py <= min(H-1, y1); py++ {
			for px := max(0, x0); px <= min(W-1, x1); px++ {
				// pixel -> cell
				wx := int(math.Floor(float64(r.X0) + (float64(px)+0.5)*scale))
				wy := int(math.Floor(float64(r.Y1) - (float64(py-head)-0.5)*scale))
				x, y := wx-p.X, wy-p.Y
				if !m.walk(x, y) {
					continue
				}
				i := py*W + px
				c := shade(true, m.hgt(x, y)+w.Z[n], base)
				if walkPx[i] && owner[i] != n {
					if adjacent[pairKey(owner[i], n)] {
						c = colSeam
					} else {
						c = colOverlap
						conflicts++
					}
				}
				if img.RGBAAt(px, py) == colOverlap {
					c = colOverlap
				}
				walkPx[i], owner[i] = true, n
				img.SetRGBA(px, py, c)
			}
		}
	}
	face := basicfont.Face7x13
	label := func(x, y int, s string, c color.RGBA) {
		d := &font.Drawer{Dst: img, Src: &image.Uniform{c}, Face: face, Dot: fixed.P(x, y)}
		d.DrawString(s)
	}
	for _, n := range names {
		m, p := w.Maps[n], w.Pos[n]
		x0, y0 := toPx(float64(p.X), float64(p.Y+m.H-1))
		x1, y1 := toPx(float64(p.X+m.W-1), float64(p.Y))
		rectOutline(img, max(0, x0), max(head, y0), min(W-1, x1), min(H-1, y1), colOutline)
		label(max(2, x0+3), max(head+12, y0+13), n, colText)
	}
	bad := 0
	for _, c := range w.Crossings {
		_, okA := w.Pos[c.A]
		if !okA || w.Component[c.A] != comp {
			continue
		}
		pa := c.PortalA.Add(w.Pos[c.A])
		pb := c.PortalB.Add(w.Pos[c.B])
		if !inRect(r, pa) && !inRect(r, pb) {
			continue
		}
		ax, ay := toPx(float64(pa.X), float64(pa.Y))
		if abs(c.LateralErr) > 3 || abs(c.AxialErr) > 3 {
			bx, by := toPx(float64(pb.X), float64(pb.Y))
			line(img, ax, ay, bx, by, colBad, 2)
			cross(img, ax, ay, 4, colBad)
			label(ax+6, ay-4, fmt.Sprintf("%d", int(math.Round(dist(pa, pb)))), colBad)
			bad++
		} else {
			disc(img, ax, ay, 3, colClean)
		}
	}
	for _, e := range res {
		if len(e.Maps) < 2 || e.Status != "ok" {
			continue
		}
		var pts [][2]int
		for _, n := range e.Maps {
			p, ok := w.Pos[n]
			if !ok || w.Component[n] != comp {
				continue
			}
			if g, ok := e.Regions[n]; ok && !g.Empty() {
				x0, y0 := toPx(float64(g.X0+p.X), float64(g.Y1+p.Y))
				x1, y1 := toPx(float64(g.X1+p.X), float64(g.Y0+p.Y))
				rectOutline(img, x0, y0, max(x0+2, x1), max(y0+2, y1), colLink)
			}
			if a, ok := e.Anchors[n]; ok {
				x, y := toPx(float64(a.X+p.X), float64(a.Y+p.Y))
				pts = append(pts, [2]int{x, y})
			}
		}
		if len(pts) >= 2 && linkTypes[e.Type] {
			line(img, pts[0][0], pts[0][1], pts[1][0], pts[1][1], colLink, 3)
			disc(img, pts[0][0], pts[0][1], 4, colLink)
			disc(img, pts[1][0], pts[1][1], 4, colLink)
		}
		if len(pts) >= 1 {
			label(pts[0][0]+7, pts[0][1]+14, e.ID, colLink)
		}
	}
	title := f.Title
	if title == "" {
		title = f.Name
	}
	label(10, 18, title, colText)
	label(10, 36, fmt.Sprintf("red = walkable cells claimed by two maps that are not neighbours (%d px)  yellow = seam overlap  magenta = crossing whose loop does not close (cells)", conflicts), colText)
	label(10, 52, fmt.Sprintf("orange = plan link (closest walkable cells) and its tile regions  cyan = clean crossing  %.2f cells/px  %d crossings off", scale, bad), colText)
	fh, err := os.Create(path)
	if err != nil {
		return err
	}
	defer fh.Close()
	return png.Encode(fh, img)
}

func inRect(r Rect, p Pt) bool { return p.X >= r.X0 && p.X <= r.X1 && p.Y >= r.Y0 && p.Y <= r.Y1 }

func line(img *image.RGBA, x0, y0, x1, y1 int, c color.RGBA, wdt int) {
	n := max(abs(x1-x0), abs(y1-y0))
	for i := 0; i <= n; i++ {
		t := 0.0
		if n > 0 {
			t = float64(i) / float64(n)
		}
		x := int(math.Round(float64(x0) + t*float64(x1-x0)))
		y := int(math.Round(float64(y0) + t*float64(y1-y0)))
		for dy := -wdt / 2; dy <= wdt/2; dy++ {
			for dx := -wdt / 2; dx <= wdt/2; dx++ {
				img.SetRGBA(x+dx, y+dy, c)
			}
		}
	}
}
