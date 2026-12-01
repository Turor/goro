package maps

import (
	"image"
	"image/color"

	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/res"
)

const (
	spriteGlowTextureKey = "\x00goro:sprite-lightmap-glow"
	spriteGlowBaseKey    = "\x00goro:sprite-lightmap-glow-base"
	spriteGlowMixKey     = "\x00goro:sprite-lightmap-glow-mix"
)

// spriteGlowMap returns the map's sprite glow texture, released with the
// map's other images. Model lamps that have no nearby RSW light add their
// colour so actors pick up a pool of light at their feet in towns whose
// lightmaps never baked those lamps. lampFactor (0 by day, 1 at night,
// fading through dusk and dawn) scales only that model-lamp contribution;
// the baked lightmap glow stays.
func (m *System) spriteGlowMap(gnd *res.GND, rsw *res.RSW, lampFactor float32) *render.Image {
	if gnd == nil || gnd.Width < 1 || gnd.Height < 1 {
		return nil
	}
	base, lit := m.ensureSpriteGlow(gnd, rsw)
	if lampFactor <= 0 || base == lit {
		return base
	}
	if lampFactor >= 1 {
		return lit
	}
	return m.blendSpriteGlow(base, lit, lampFactor)
}

func (m *System) ensureSpriteGlow(gnd *res.GND, rsw *res.RSW) (base, lit *render.Image) {
	if m.Textures == nil {
		m.Textures = map[string]*render.Image{}
	}
	if base, ok := m.Textures[spriteGlowBaseKey]; ok {
		return base, m.Textures[spriteGlowTextureKey]
	}
	baseImg := buildSpriteGlowImage(gnd, nil)
	base = m.Images.Own(render.NewImageFromImage(baseImg))
	existing := rswMapPointLights(gnd, rsw)
	lamps := modelLampLights(gnd, rsw, existing)
	if len(lamps) == 0 {
		m.Textures[spriteGlowBaseKey] = base
		m.Textures[spriteGlowTextureKey] = base
		return base, base
	}
	lit = m.Images.Own(render.NewImageFromImage(buildSpriteGlowImage(gnd, lamps)))
	m.Textures[spriteGlowBaseKey] = base
	m.Textures[spriteGlowTextureKey] = lit
	return base, lit
}

func (m *System) blendSpriteGlow(base, lit *render.Image, factor float32) *render.Image {
	if base == nil {
		return nil
	}
	src := base.RGBA()
	litPix := lit.RGBA()
	if src == nil || litPix == nil {
		return base
	}
	mix, ok := m.Textures[spriteGlowMixKey]
	if !ok || mix == nil || mix.Bounds() != base.Bounds() {
		mix = m.Images.Own(render.NewImage(base.Bounds().Dx(), base.Bounds().Dy()))
		m.Textures[spriteGlowMixKey] = mix
	}
	dst := mix.RGBA()
	for i := 0; i < len(src.Pix) && i < len(litPix.Pix) && i < len(dst.Pix); i += 4 {
		dst.Pix[i+0] = lerpByte(src.Pix[i+0], litPix.Pix[i+0], factor)
		dst.Pix[i+1] = lerpByte(src.Pix[i+1], litPix.Pix[i+1], factor)
		dst.Pix[i+2] = lerpByte(src.Pix[i+2], litPix.Pix[i+2], factor)
		dst.Pix[i+3] = 255
	}
	mix.MarkModified()
	return mix
}

func lerpByte(a, b uint8, t float32) uint8 {
	return uint8(float32(a) + (float32(b)-float32(a))*t + 0.5)
}

// buildSpriteGlowImage holds one texel per GND cell: the mean colour of the
// inner 6x6 of the cell's top lightmap (the outer ring is padding shared with
// neighbours), plus the falloff of any model-lamp lights. Cells without a
// top surface start black and can still receive lamp glow.
func buildSpriteGlowImage(gnd *res.GND, lamps []render.PointLight) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, gnd.Width, gnd.Height))
	for y := 0; y < gnd.Height; y++ {
		for x := 0; x < gnd.Width; x++ {
			img.SetRGBA(x, y, addLampGlowColor(cellGlowColor(gnd, x, y), lamps, x, y))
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

// addLampGlowColor adds each lamp's colour at the cell centre (world
// (2x+1, 0, 2y+1)), using the same squared attenuation as the enhanced
// point lights. The shader later scales the texel by LightmapGlow.
func addLampGlowColor(base color.RGBA, lamps []render.PointLight, cellX, cellY int) color.RGBA {
	if len(lamps) == 0 {
		return base
	}
	r := float32(base.R) / 255
	g := float32(base.G) / 255
	b := float32(base.B) / 255
	worldX := float32(cellX*2 + 1)
	worldZ := float32(cellY*2 + 1)
	for _, light := range lamps {
		atten := lampGlowAttenuation(light, worldX, 0, worldZ)
		if atten <= 0 {
			continue
		}
		r += light.Color[0] * atten
		g += light.Color[1] * atten
		b += light.Color[2] * atten
	}
	return color.RGBA{
		R: uint8(clamp01ToByte(r)),
		G: uint8(clamp01ToByte(g)),
		B: uint8(clamp01ToByte(b)),
		A: 255,
	}
}

func lampGlowAttenuation(light render.PointLight, worldX, worldY, worldZ float32) float32 {
	if light.Range <= 0 {
		return 0
	}
	dx := light.Position[0] - worldX
	dy := light.Position[1] - worldY
	dz := light.Position[2] - worldZ
	d2 := dx*dx + dy*dy + dz*dz
	r2 := light.Range * light.Range
	if d2 >= r2 {
		return 0
	}
	atten := 1 - d2/r2
	return atten * atten
}

func clamp01ToByte(v float32) int {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	return int(v*255 + 0.5)
}
