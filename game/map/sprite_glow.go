package maps

import (
	"image"
	"image/color"

	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/res"
)

const spriteGlowTextureKey = "\x00goro:sprite-lightmap-glow"

// spriteGlowMap returns the map's sprite glow texture, built once per map
// and released with the map's other images.
func (m *System) spriteGlowMap(gnd *res.GND) *render.Image {
	if gnd == nil || gnd.Width < 1 || gnd.Height < 1 {
		return nil
	}
	if m.Textures == nil {
		m.Textures = map[string]*render.Image{}
	}
	if img, ok := m.Textures[spriteGlowTextureKey]; ok {
		return img
	}
	img := m.Images.Own(render.NewImageFromImage(buildSpriteGlowImage(gnd)))
	m.Textures[spriteGlowTextureKey] = img
	return img
}

// buildSpriteGlowImage holds one texel per GND cell: the mean colour of the
// inner 6x6 of the cell's top lightmap (the outer ring is padding shared with
// neighbours). Cells without a top surface stay black.
func buildSpriteGlowImage(gnd *res.GND) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, gnd.Width, gnd.Height))
	for y := 0; y < gnd.Height; y++ {
		for x := 0; x < gnd.Width; x++ {
			img.SetRGBA(x, y, cellGlowColor(gnd, x, y))
		}
	}
	return img
}

func cellGlowColor(gnd *res.GND, x, y int) color.RGBA {
	black := color.RGBA{A: 255}
	cell, ok := gnd.Cell(x, y)
	if !ok || cell.Top < 0 {
		return black
	}
	surface, ok := gnd.Surface(cell.Top)
	if !ok {
		return black
	}
	lm, ok := gnd.Lightmap(surface.LightmapID)
	if !ok {
		return black
	}
	var r, g, b int
	for v := 1; v < 7; v++ {
		for u := 1; u < 7; u++ {
			c := lm.Color[v][u]
			r += int(c.R)
			g += int(c.G)
			b += int(c.B)
		}
	}
	return color.RGBA{R: uint8(r / 36), G: uint8(g / 36), B: uint8(b / 36), A: 255}
}
