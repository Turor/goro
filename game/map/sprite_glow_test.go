package maps

import (
	"image/color"
	"testing"

	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/res"
)

func TestSpriteGlowImageAveragesInnerLightmap(t *testing.T) {
	var lit res.GNDLightmap
	for v := 0; v < 8; v++ {
		for u := 0; u < 8; u++ {
			lit.Color[v][u] = color.RGBA{R: 255, G: 255, B: 255}
		}
	}
	for v := 1; v < 7; v++ {
		for u := 1; u < 7; u++ {
			lit.Color[v][u] = color.RGBA{R: 200, G: 120, B: 40}
		}
	}
	gnd := &res.GND{
		Width: 2, Height: 1,
		Lightmaps: []res.GNDLightmap{{}, lit},
		Surfaces:  []res.GNDSurface{{LightmapID: 1}},
		Cells:     []res.GNDCell{{Top: 0}, {Top: -1}},
	}
	img := buildSpriteGlowImage(gnd, nil)
	if got := img.RGBAAt(0, 0); got != (color.RGBA{R: 200, G: 120, B: 40, A: 255}) {
		t.Fatalf("lit cell glow = %v, want the inner 6x6 mean", got)
	}
	if got := img.RGBAAt(1, 0); got != (color.RGBA{A: 255}) {
		t.Fatalf("cell without a top surface = %v, want black", got)
	}
}

func TestSpriteGlowMapCachedPerMap(t *testing.T) {
	gnd := &res.GND{Width: 1, Height: 1, Cells: []res.GNDCell{{Top: -1}}}
	m := &System{}
	a := m.spriteGlowMap(gnd, nil)
	if a == nil || m.spriteGlowMap(gnd, nil) != a {
		t.Fatal("sprite glow map not cached")
	}
	m.Images.Release()
}

func TestSpriteGlowAddsModelLampColour(t *testing.T) {
	gnd := &res.GND{Width: 4, Height: 4, Cells: make([]res.GNDCell, 16)}
	for i := range gnd.Cells {
		gnd.Cells[i].Top = -1
	}
	// A lamp hanging over the centre of cell (1,1), which is world (3, 2, 3).
	lamps := []render.PointLight{{
		Position: [3]float32{3, 2, 3},
		Color:    [3]float32{1, 0.5, 0},
		Range:    4,
	}}
	img := buildSpriteGlowImage(gnd, lamps)
	under := img.RGBAAt(1, 1)
	// The lamp is 2 units above the cell centre (range 4), so the squared
	// falloff is (1 - 4/16)^2 = 0.5625: orange (1, 0.5, 0) becomes (144, 72, 0).
	if under.R < 130 || under.R > 160 || under.G < 60 || under.G > 90 || under.B != 0 || under.A != 255 {
		t.Fatalf("cell under the lamp = %v, want ~orange 144,72,0", under)
	}
	far := img.RGBAAt(3, 3)
	if far.R >= under.R || far.R == 0 && far.G != 0 {
		t.Fatalf("far cell %v should be dimmer than the cell under the lamp %v", far, under)
	}
	if far.A != 255 {
		t.Fatalf("far cell alpha %v", far)
	}
	plain := buildSpriteGlowImage(gnd, nil)
	if got := plain.RGBAAt(1, 1); got != (color.RGBA{A: 255}) {
		t.Fatalf("no lamps but glow = %v", got)
	}
}
