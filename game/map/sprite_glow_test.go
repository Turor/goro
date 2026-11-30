package maps

import (
	"image/color"
	"testing"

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
	img := buildSpriteGlowImage(gnd)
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
	a := m.spriteGlowMap(gnd)
	if a == nil || m.spriteGlowMap(gnd) != a {
		t.Fatal("sprite glow map not cached")
	}
	m.Images.Release()
}
