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
	a := m.spriteGlowMap(gnd, nil, 1)
	if a == nil || m.spriteGlowMap(gnd, nil, 1) != a {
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

func TestSpriteGlowScalesModelLampsByNightFactor(t *testing.T) {
	gnd := &res.GND{Width: 4, Height: 4, Cells: make([]res.GNDCell, 16)}
	for i := range gnd.Cells {
		gnd.Cells[i].Top = -1
	}
	rsw := &res.RSW{Models: []res.RSWModel{{
		Filename: `외부소품\가로등01.rsm`,
		Position: res.RSWVector3{X: 3 - 4, Y: 2, Z: 3 - 4}, // lampWorldPosition adds gnd size
		Scale:    res.RSWVector3{X: 1, Y: 1, Z: 1},
		// Offset is (0, 36.5, 0) in model space; with scale 1 that puts the
		// light far above the cell. Place the model so the light head sits
		// at world (3, 2, 3) — cell (1,1) centre — by putting the placement
		// at (3, 2-36.5, 3) minus the gnd origin (Width, 0, Height)=(4,0,4).
	}}}
	// lampWorldPosition: baseX = pos.X + gnd.Width, so pos.X = 3-4 = -1,
	// pos.Y = 2 - 36.5, pos.Z = 3-4 = -1, scale 1, offset (0,36.5,0).
	rsw.Models[0].Position = res.RSWVector3{X: -1, Y: 2 - 36.5, Z: -1}

	m := &System{}
	day := m.spriteGlowMap(gnd, rsw, 0)
	night := m.spriteGlowMap(gnd, rsw, 1)
	if day == nil || night == nil {
		t.Fatal("glow maps missing")
	}
	if day == night {
		t.Fatal("day and night glow should be different when lamps are present")
	}
	if m.spriteGlowMap(gnd, rsw, 0) != day {
		t.Fatal("day glow not cached")
	}
	if m.spriteGlowMap(gnd, rsw, 1) != night {
		t.Fatal("night glow not cached")
	}
	underDay := day.RGBA().RGBAAt(1, 1)
	underNight := night.RGBA().RGBAAt(1, 1)
	if underDay != (color.RGBA{A: 255}) {
		t.Fatalf("day glow under the lamp = %v, want no lamp contribution", underDay)
	}
	if underNight.R <= underDay.R || underNight.A != 255 {
		t.Fatalf("night glow under the lamp = %v, want warmer than day %v", underNight, underDay)
	}
	dusk := m.spriteGlowMap(gnd, rsw, 0.5)
	if dusk == nil || dusk == day || dusk == night {
		t.Fatal("dusk glow should be a blended texture")
	}
	underDusk := dusk.RGBA().RGBAAt(1, 1)
	if underDusk.R <= underDay.R || underDusk.R >= underNight.R {
		t.Fatalf("dusk glow %v should sit between day %v and night %v", underDusk, underDay, underNight)
	}
	m.Images.Release()
}
