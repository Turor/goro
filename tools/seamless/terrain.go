package main

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"math"

	"github.com/kivutar/goro/res"
)

// Terrain is the textured ground, water and simplified models of one map
// for the viewer.
type Terrain struct {
	Albedo *image.RGBA // TexPx pixels per GAT cell, row 0 = north
	Water  *float64    // water plane height (cells, up positive) when the map has water cells
	Models [][7]float32
	OnWalk [2]int // model centres on walkable cells for cy = H/2 + z and the mirrored H/2 - z
	// ZFit sums |model base - ground height| (clipped at 20 cells) at the
	// model centre for both cy signs; the right sign fits the ground.
	ZFit [2]float64
	gnd  *res.GND // the parsed ground, kept until the tile painter has read it
}

// TexPx is the baked ground texture resolution in pixels per GAT cell.
const TexPx = 2

type texCache struct {
	a    *Archive
	imgs map[string]image.Image
}

func (t *texCache) get(name string) image.Image {
	if img, ok := t.imgs[name]; ok {
		return img
	}
	var img image.Image
	for _, c := range res.GroundTextureCandidates(name) {
		if raw, err := t.a.Read(c); err == nil {
			if im, err := res.DecodeImageData(raw); err == nil {
				img = im
				break
			}
		}
	}
	t.imgs[name] = img
	return img
}

// BakeTerrain renders the GND top surfaces (texture x vertex colour x
// lightmap) into an albedo image, reads the water level and turns RSW
// models into boxes [cx, cy, z, w, d, h, rotY] in GAT cells. It marks cells
// under the water plane as water in m.Water.
func BakeTerrain(a *Archive, tc *texCache, m *MapInfo) *Terrain {
	t := &Terrain{}
	raw, err := a.Read("data/" + m.Name + ".gnd")
	if err != nil {
		return nil
	}
	g, err := res.ParseGND(raw)
	if err != nil {
		return nil
	}
	W, H := m.W*TexPx, m.H*TexPx
	img := image.NewRGBA(image.Rect(0, 0, W, H))
	draw.Draw(img, img.Bounds(), &image.Uniform{color.RGBA{60, 64, 70, 255}}, image.Point{}, draw.Src)
	per := 2 * TexPx // pixels per GND tile (a tile is 2x2 GAT cells)
	for gy := 0; gy < g.Height; gy++ {
		for gx := 0; gx < g.Width; gx++ {
			cell, ok := g.Cell(gx, gy)
			if !ok || cell.Top < 0 {
				continue
			}
			s, ok := g.Surface(cell.Top)
			if !ok {
				continue
			}
			var tex image.Image
			if s.TextureID >= 0 && s.TextureID < len(g.Textures) {
				tex = tc.get(g.Textures[s.TextureID])
			}
			lm, hasLM := g.Lightmap(s.LightmapID)
			for j := 0; j < per; j++ {
				for i := 0; i < per; i++ {
					fs, ft := (float32(i)+0.5)/float32(per), (float32(j)+0.5)/float32(per)
					u := lerp(lerp(s.U[0], s.U[1], fs), lerp(s.U[2], s.U[3], fs), ft)
					v := lerp(lerp(s.V[0], s.V[1], fs), lerp(s.V[2], s.V[3], fs), ft)
					r, gg, b := 150.0, 150.0, 150.0
					if tex != nil {
						bb := tex.Bounds()
						px := bb.Min.X + clampi(int(u*float32(bb.Dx())), 0, bb.Dx()-1)
						py := bb.Min.Y + clampi(int(v*float32(bb.Dy())), 0, bb.Dy()-1)
						cr, cg, cb, _ := tex.At(px, py).RGBA()
						r, gg, b = float64(cr>>8), float64(cg>>8), float64(cb>>8)
					}
					r, gg, b = r*float64(s.Color.R)/255, gg*float64(s.Color.G)/255, b*float64(s.Color.B)/255
					if hasLM {
						lx, ly := clampi(1+int(fs*6), 0, 7), clampi(1+int(ft*6), 0, 7)
						sh := float64(lm.Alpha[ly][lx]) / 255
						c := lm.Color[ly][lx]
						r = r*(0.35+0.65*sh) + float64(c.R)*0.5
						gg = gg*(0.35+0.65*sh) + float64(c.G)*0.5
						b = b*(0.35+0.65*sh) + float64(c.B)*0.5
					}
					X := gx*per + i
					Y := H - 1 - (gy*per + j)
					if X < W && Y >= 0 {
						img.SetRGBA(X, Y, color.RGBA{u8(r), u8(gg), u8(b), 255})
					}
				}
			}
		}
	}
	t.Albedo = img
	t.gnd = g
	var rsw *res.RSW
	if raw, err := a.Read("data/" + m.Name + ".rsw"); err == nil {
		rsw, _ = res.ParseRSW(raw)
	}
	// the water plane shows where GAT marks water or the ground lies under
	// the map's water level; those cells become water in the grid too
	lvl, ok := float64(g.Water.Level), g.Water.Present
	if !ok && rsw != nil {
		lvl, ok = float64(rsw.Water.Level), true
	}
	if ok {
		z := lvl // res: up-positive GAT cells already
		under := 0
		for i, hv := range m.Height {
			if m.Water != nil && (m.Water[i] != 0 || float64(hv) < z-0.2) {
				m.Water[i] = 1
				under++
			}
		}
		if under > 0 || m.HadWater {
			t.Water = &z
		}
	}
	if rsw != nil {
		models := map[string]*[6]float32{} // per RSM: minX, minY, minZ, maxX, maxY, maxZ
		for mi, md := range rsw.Models {
			if m.RemovedModels[mi] {
				continue // remove_walls
			}
			bb, ok := models[md.Filename]
			if !ok {
				bb = rsmBounds(a, md.Filename)
				models[md.Filename] = bb
			}
			if bb == nil {
				continue
			}
			sx, sy, sz := absf(md.Scale.X), absf(md.Scale.Y), absf(md.Scale.Z)
			w := (bb[3] - bb[0]) * sx / 5
			h := (bb[4] - bb[1]) * sy / 5
			d := (bb[5] - bb[2]) * sz / 5
			if w < 1 && d < 1 {
				continue
			}
			// res already divides RSW positions by 5 (GAT cells) and flips
			// Y to up-positive; the map is centred on the origin
			cx := md.Position.X + float32(m.W)/2
			// +Z is north: on the export run the model bases sat 1.65 cells
			// from the ground at the centre with +Z against 7.33 with -Z
			cy := md.Position.Z + float32(m.H)/2
			alt := -md.Position.Z + float32(m.H)/2
			if m.walk(int(cx), int(cy)) {
				t.OnWalk[0]++
			}
			if m.walk(int(cx), int(alt)) {
				t.OnWalk[1]++
			}
			zb := float64(md.Position.Y)
			t.ZFit[0] += math.Min(20, math.Abs(zb-m.hgt(int(cx), int(cy))))
			t.ZFit[1] += math.Min(20, math.Abs(zb-m.hgt(int(cx), int(alt))))
			z := md.Position.Y
			t.Models = append(t.Models, [7]float32{cx, cy, z, w, d, h, md.Rotation.Y})
			if len(t.Models) >= 4000 {
				break
			}
		}
	}
	return t
}

// rsmBounds is a simplified model box: every node's vertices through its
// own matrix, offset and scale (no hierarchy, no animation).
func rsmBounds(a *Archive, name string) *[6]float32 {
	var raw []byte
	for _, c := range res.RSMModelCandidates(name) {
		if b, err := a.Read(c); err == nil {
			raw = b
			break
		}
	}
	if raw == nil {
		return nil
	}
	r, err := res.ParseRSM(raw)
	if err != nil {
		return nil
	}
	b := [6]float32{math.MaxFloat32, math.MaxFloat32, math.MaxFloat32, -math.MaxFloat32, -math.MaxFloat32, -math.MaxFloat32}
	for _, n := range r.Nodes {
		sc := n.Scale
		if sc.X == 0 && sc.Y == 0 && sc.Z == 0 {
			sc = res.RSMVector3{X: 1, Y: 1, Z: 1}
		}
		for _, v := range n.Vertices {
			x := n.Matrix[0]*v.X + n.Matrix[3]*v.Y + n.Matrix[6]*v.Z + n.Offset.X
			y := n.Matrix[1]*v.X + n.Matrix[4]*v.Y + n.Matrix[7]*v.Z + n.Offset.Y
			z := n.Matrix[2]*v.X + n.Matrix[5]*v.Y + n.Matrix[8]*v.Z + n.Offset.Z
			x, y, z = x*sc.X, y*sc.Y, z*sc.Z
			b[0], b[1], b[2] = min(b[0], x), min(b[1], y), min(b[2], z)
			b[3], b[4], b[5] = max(b[3], x), max(b[4], y), max(b[5], z)
		}
	}
	if b[0] > b[3] {
		return nil
	}
	return &b
}

func encodeJPEG(img image.Image) []byte {
	var buf bytes.Buffer
	_ = jpeg.Encode(&buf, img, &jpeg.Options{Quality: 78})
	return buf.Bytes()
}

func lerp(a, b, t float32) float32 { return a + (b-a)*t }
func clampi(v, lo, hi int) int     { return max(lo, min(hi, v)) }
func absf(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
func u8(v float64) uint8 { return uint8(math.Max(0, math.Min(255, v))) }
