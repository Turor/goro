package main

import (
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/kivutar/goro/res"
)

// gatEdit is a mutable raw GAT (14-byte header + 20 bytes per cell).
type gatEdit struct {
	name string
	w, h int
	raw  []byte
}

func newGATEdit(name string, raw []byte) (*gatEdit, error) {
	g, err := res.ParseGAT(raw)
	if err != nil {
		return nil, err
	}
	cp := append([]byte(nil), raw...)
	return &gatEdit{name, g.Width, g.Height, cp}, nil
}

func (g *gatEdit) in(x, y int) bool { return x >= 0 && y >= 0 && x < g.w && y < g.h }
func (g *gatEdit) off(x, y int) int { return 14 + (y*g.w+x)*20 }
func (g *gatEdit) typ(x, y int) uint32 {
	return binary.LittleEndian.Uint32(g.raw[g.off(x, y)+16:])
}
func (g *gatEdit) walk(x, y int) bool {
	return g.in(x, y) && res.GATCellType(g.typ(x, y))&res.GATTypeWalkable != 0
}
func (g *gatEdit) setType(x, y int, t uint32) {
	binary.LittleEndian.PutUint32(g.raw[g.off(x, y)+16:], t)
}

// height returns the mean corner height with up positive (same as res.GAT).
func (g *gatEdit) height(x, y int) float64 {
	o := g.off(x, y)
	var s float64
	for i := 0; i < 4; i++ {
		s += -float64(math.Float32frombits(binary.LittleEndian.Uint32(g.raw[o+4*i:]))) * 0.2
	}
	return s / 4
}

func (g *gatEdit) addHeight(x, y int, dh float64) {
	o := g.off(x, y)
	for i := 0; i < 4; i++ {
		v := math.Float32frombits(binary.LittleEndian.Uint32(g.raw[o+4*i:]))
		v -= float32(dh / 0.2)
		binary.LittleEndian.PutUint32(g.raw[o+4*i:], math.Float32bits(v))
	}
}

// seamGeom describes the cut between A and B in A's frame.
type seamGeom struct {
	alongX bool // seam line runs along x (crossing is north/south)
	line   int  // A-frame coordinate of the line (owned by A)
	sA     int  // +1 when A's interior lies toward increasing coordinate
	off    Pt   // B frame = A frame - off  (world(B origin) = world(A) + off)
}

func (s seamGeom) coord(p Pt) int {
	if s.alongX {
		return p.Y
	}
	return p.X
}

// ownedByA is evaluated in A's frame.
func (s seamGeom) ownedByA(p Pt) bool { return s.sA*(s.coord(p)-s.line) >= 0 }

func setCoord(g seamGeom, p Pt, v int) Pt {
	if g.alongX {
		p.Y = v
	} else {
		p.X = v
	}
	return p
}

func runSeam(args []string) error {
	fs := flag.NewFlagSet("seam", flag.ExitOnError)
	var c common
	c.flags(fs)
	am := fs.String("a", "prontera", "first map")
	bm := fs.String("b", "prt_fild08", "second map")
	reach := fs.Int("reach", 60, "cells either side of the portal to stitch along the seam")
	blend := fs.Int("blend", 8, "cells either side of the seam over which heights are blended")
	fs.Parse(args)
	w, done, arc, err := c.load()
	if err != nil {
		return err
	}
	defer done()
	var cr *Crossing
	for _, x := range w.Crossings {
		if (x.A == *am && x.B == *bm) || (x.A == *bm && x.B == *am) {
			cr = x
			break
		}
	}
	if cr == nil {
		return fmt.Errorf("no seam crossing between %s and %s", *am, *bm)
	}
	if err := os.MkdirAll(c.out, 0o755); err != nil {
		return err
	}
	ra, err := arc.Read("data/" + cr.A + ".gat")
	if err != nil {
		return err
	}
	rb, err := arc.Read("data/" + cr.B + ".gat")
	if err != nil {
		return err
	}
	ga, err := newGATEdit(cr.A, ra)
	if err != nil {
		return err
	}
	gb, err := newGATEdit(cr.B, rb)
	if err != nil {
		return err
	}
	orig := [2]*gatEdit{{cr.A, ga.w, ga.h, append([]byte(nil), ga.raw...)}, {cr.B, gb.w, gb.h, append([]byte(nil), gb.raw...)}}
	g := seamGeom{alongX: cr.SideA == North || cr.SideA == South, off: cr.Offset}
	g.sA = 1
	if cr.SideA == North || cr.SideA == East {
		g.sA = -1
	}
	cut, atPortal := bestCut(ga, gb, g.alongX, g.sA, g.off, cr.PortalA, *reach, 40)
	g.line = cut.Line
	before := cut

	// 1. trim: each map keeps only its own side of the line
	trimA, trimB := 0, 0
	for y := 0; y < ga.h; y++ {
		for x := 0; x < ga.w; x++ {
			if !g.ownedByA(Pt{x, y}) && ga.walk(x, y) {
				ga.setType(x, y, 1)
				trimA++
			}
		}
	}
	for y := 0; y < gb.h; y++ {
		for x := 0; x < gb.w; x++ {
			if g.ownedByA(Pt{x, y}.Add(g.off)) && gb.walk(x, y) {
				gb.setType(x, y, 1)
				trimB++
			}
		}
	}
	// 2. dead ends on the seam (walkable on one map, wall on the other) are
	//    left alone: they are walls seen from one side. They are counted as
	//    hard edges, which are a cosmetic GND/RSW blend job, not a GAT edit.
	hardEdges := cut.Dead
	// 3. blend heights toward the mean step over -blend cells on each side
	maxAdj := 0.0
	for t := -*reach; t <= *reach; t++ {
		pa := cr.PortalA
		if g.alongX {
			pa.X += t
		} else {
			pa.Y += t
		}
		pa = setCoord(g, pa, g.line)
		pb := setCoord(g, pa, g.line-g.sA).Sub(g.off)
		if !ga.in(pa.X, pa.Y) || !gb.in(pb.X, pb.Y) {
			continue
		}
		// B is lifted by the constant map offset cut.MeanDZ at runtime, so
		// only the roughness around that offset is blended away here.
		ha, hb := ga.height(pa.X, pa.Y), gb.height(pb.X, pb.Y)+cut.MeanDZ
		mid := (ha + hb) / 2
		for d := 0; d < *blend; d++ {
			f := 1 - float64(d)/float64(*blend)
			qa := setCoord(g, pa, g.line+g.sA*d)
			if ga.in(qa.X, qa.Y) {
				ga.addHeight(qa.X, qa.Y, (mid-ha)*f)
			}
			qb := setCoord(g, pa, g.line-g.sA*(d+1)).Sub(g.off)
			if gb.in(qb.X, qb.Y) {
				gb.addHeight(qb.X, qb.Y, (mid-hb)*f)
			}
		}
		maxAdj = math.Max(maxAdj, math.Abs(mid-ha))
	}
	after := evalCut(ga, gb, g.alongX, g.sA, g.off, cr.PortalA, g.line, *reach)

	// 4. models beyond the line, and whether the neighbour has the same model
	modelsA, dupA := modelsBeyond(arc, cr.A, cr.B, g, false)
	modelsB, dupB := modelsBeyond(arc, cr.B, cr.A, g, true)

	for _, ge := range []*gatEdit{ga, gb} {
		if err := os.WriteFile(filepath.Join(c.out, ge.name+".gat"), ge.raw, 0o644); err != nil {
			return err
		}
	}
	if err := renderSeam(orig[0], orig[1], g, cr, filepath.Join(c.out, "seam-before.png")); err != nil {
		return err
	}
	if err := renderSeam(ga, gb, g, cr, filepath.Join(c.out, "seam-after.png")); err != nil {
		return err
	}
	tilesA := countGNDBeyond(ga, g, false)
	tilesB := countGNDBeyond(gb, g, true)
	wa, wb := w.Warps[cr.WarpA], w.Warps[cr.WarpB]
	var r strings.Builder
	fmt.Fprintf(&r, "# Seam prototype: %s <-> %s\n\n", cr.A, cr.B)
	fmt.Fprintf(&r, "- %s portal %v on its %s border, %s portal %v on its %s border\n", cr.A, cr.PortalA, cr.SideA, cr.B, cr.PortalB, cr.SideB)
	fmt.Fprintf(&r, "- Offset (origin of %s in %s cells): %v; seam line at %s=%d of %s\n", cr.B, cr.A, cr.Offset, map[bool]string{true: "y", false: "x"}[g.alongX], g.line, cr.A)
	fmt.Fprintf(&r, "- Cut exactly at the portal: %d seam cells, %d passable, %d hard-edge, mean step %.2f\n", atPortal.Cells, atPortal.Passable, atPortal.Dead, atPortal.MeanDH)
	fmt.Fprintf(&r, "- Best straight cut: %d cells from the portal toward %s. Before edits: %d seam cells, %d passable, %d hard-edge, map height offset %.2f, roughness %.2f, max raw step %.2f\n", cut.Dist, cr.B, before.Cells, before.Passable, before.Dead, before.MeanDZ, before.Rough, before.MaxDH)
	fmt.Fprintf(&r, "- Trimmed walkable cells: %s %d, %s %d; hard-edge columns left as walls %d; max height change %.2f (blend over %d cells)\n", cr.A, trimA, cr.B, trimB, hardEdges, maxAdj, *blend)
	fmt.Fprintf(&r, "- After: %d seam cells, %d passable, %d hard-edge, map height offset %.2f, roughness %.2f\n", after.Cells, after.Passable, after.Dead, after.MeanDZ, after.Rough)
	fmt.Fprintf(&r, "- GND tiles past the seam (clip at runtime or trim): %s %d, %s %d\n", cr.A, tilesA, cr.B, tilesB)
	fmt.Fprintf(&r, "- RSW models past the seam: %s %d (%d duplicated on %s), %s %d (%d duplicated on %s)\n", cr.A, modelsA, dupA, cr.B, cr.B, modelsB, dupB, cr.A)
	fmt.Fprintf(&r, "- Global layout error on this crossing: axial %d (pad/trim), lateral %d (move road/portal), height loop residual %.2f\n", cr.AxialErr, cr.LateralErr, cr.ZResidual)
	fmt.Fprintf(&r, "- Portals to retire (TEST copy only): %s:%d `%s`, %s:%d `%s`\n", wa.File, wa.Line, wa.Name, wb.File, wb.Line, wb.Name)
	fmt.Fprintf(&r, "\nEdited GATs: %s.gat, %s.gat in this directory (not packed into any GRF).\n", cr.A, cr.B)
	if err := os.WriteFile(filepath.Join(c.out, "seam-report.md"), []byte(r.String()), 0o644); err != nil {
		return err
	}
	fmt.Print(r.String())
	return nil
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// countGNDBeyond counts 2x2-cell GND tiles of a map that lie past the seam.
func countGNDBeyond(ge *gatEdit, g seamGeom, isB bool) int {
	n := 0
	for y := 0; y < ge.h; y += 2 {
		for x := 0; x < ge.w; x += 2 {
			p := Pt{x, y}
			if isB {
				p = p.Add(g.off)
				if g.ownedByA(p) {
					n++
				}
			} else if !g.ownedByA(p) {
				n++
			}
		}
	}
	return n
}

// modelsBeyond counts RSW models of m placed on the other map's side and how
// many of them the other map also has (same file within 4 cells).
func modelsBeyond(a *Archive, m, other string, g seamGeom, isB bool) (int, int) {
	load := func(name string) ([]res.RSWModel, int, int) {
		raw, err := a.Read("data/" + name + ".rsw")
		if err != nil {
			return nil, 0, 0
		}
		rsw, err := res.ParseRSW(raw)
		if err != nil {
			return nil, 0, 0
		}
		graw, err := a.Read("data/" + name + ".gnd")
		if err != nil {
			return nil, 0, 0
		}
		gnd, err := res.ParseGND(graw)
		if err != nil {
			return nil, 0, 0
		}
		return rsw.Models, gnd.Width, gnd.Height
	}
	ms, gw, gh := load(m)
	os2, ow, oh := load(other)
	cell := func(md res.RSWModel, w, h int) Pt {
		return Pt{int(math.Round(float64(md.Position.X) + float64(w))), int(math.Round(float64(md.Position.Z) + float64(h)))}
	}
	beyond, dup := 0, 0
	for _, md := range ms {
		p := cell(md, gw, gh)
		pa := p // in A frame
		if isB {
			pa = p.Add(g.off)
		}
		if g.ownedByA(pa) != isB {
			continue // on its own side
		}
		beyond++
		for _, od := range os2 {
			if !strings.EqualFold(od.Filename, md.Filename) {
				continue
			}
			q := cell(od, ow, oh)
			qa := q
			if !isB {
				qa = q.Add(g.off)
			}
			if dist(pa, qa) <= 4 {
				dup++
				break
			}
		}
	}
	return beyond, dup
}

// renderSeam draws a window around the portal: A cells blue-ish, B cells
// green-ish, brightness by height, unwalkable dark, seam line yellow.
func renderSeam(a, b *gatEdit, g seamGeom, cr *Crossing, path string) error {
	const half = 70
	const s = 4
	img := image.NewRGBA(image.Rect(0, 0, (2*half+1)*s, (2*half+1)*s))
	for wy := -half; wy <= half; wy++ {
		for wx := -half; wx <= half; wx++ {
			pa := cr.PortalA.Add(Pt{wx, wy})
			pb := pa.Sub(g.off)
			var c color.RGBA
			inA, inB := a.in(pa.X, pa.Y), b.in(pb.X, pb.Y)
			ownA := g.ownedByA(pa)
			switch {
			case ownA && inA:
				c = shade(a.walk(pa.X, pa.Y), a.height(pa.X, pa.Y), color.RGBA{90, 140, 230, 255})
			case !ownA && inB:
				c = shade(b.walk(pb.X, pb.Y), b.height(pb.X, pb.Y), color.RGBA{90, 210, 120, 255})
			default:
				c = color.RGBA{10, 10, 14, 255}
			}
			if g.coord(pa) == g.line {
				c = color.RGBA{255, 220, 60, 255}
				if inA && !a.walk(pa.X, pa.Y) {
					c = color.RGBA{140, 110, 30, 255}
				}
			}
			px, py := (wx+half)*s, (half-wy)*s
			for dy := 0; dy < s; dy++ {
				for dx := 0; dx < s; dx++ {
					img.SetRGBA(px+dx, py+dy, c)
				}
			}
		}
	}
	disc(img, half*s+s/2, half*s+s/2, 5, color.RGBA{255, 60, 230, 255})
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}

func shade(walk bool, h float64, base color.RGBA) color.RGBA {
	if !walk {
		return color.RGBA{base.R / 5, base.G / 5, base.B / 5, 255}
	}
	f := 0.75 + math.Max(-0.35, math.Min(0.25, h/40))
	return color.RGBA{uint8(float64(base.R) * f), uint8(float64(base.G) * f), uint8(float64(base.B) * f), 255}
}
