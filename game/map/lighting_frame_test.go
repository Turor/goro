package maps

import (
	"fmt"
	"strings"
	"testing"

	"github.com/kivutar/goro/game/scene"
	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/res"
)

func TestMapPointLightsUseFileColorAndSceneRange(t *testing.T) {
	gnd := &res.GND{Width: 100, Height: 80}
	rsw := &res.RSW{Lights: []res.RSWObjectLight{{
		Position: res.RSWVector3{X: 3, Y: -4, Z: 5},
		ColorF:   [3]float32{0.7, 0.7, 0.5},
		Range:    100,
	}}}
	m := &System{}
	lights := m.mapPointLights(gnd, rsw)
	if len(lights) != 1 {
		t.Fatalf("got %d lights", len(lights))
	}
	l := lights[0]
	if l.Position != [3]float32{103, -4, 85} {
		t.Fatalf("position %v", l.Position)
	}
	if l.Color != [3]float32{0.7, 0.7, 0.5} {
		t.Fatalf("color %v is not the file color", l.Color)
	}
	if l.Range != 20 {
		t.Fatalf("range %v, want 100 RO units / 5", l.Range)
	}
	if again := m.mapPointLights(gnd, rsw); &again[0] != &lights[0] {
		t.Fatal("map lights were rebuilt for the same map")
	}
	if m.mapPointLights(nil, rsw) != nil {
		t.Fatal("lights without a ground")
	}
}

func TestLightDebugTextNamesModeAndCounts(t *testing.T) {
	lines := lightDebugText(LightStats{MapLights: 67, Shaded: 9}, render.LightingStats{Enhanced: true, TilesX: 80, TilesY: 45, TilePixels: 16, BusiestTile: 3})
	if len(lines) != 3 || !strings.Contains(lines[0], "enhanced: map lights 67") || !strings.Contains(lines[1], fmt.Sprintf("tiles 80x45 @ 16px, busiest tile 3/%d", render.MaxLightsPerTile)) {
		t.Fatalf("debug text %q", lines)
	}
	gpu := lightDebugText(LightStats{}, render.LightingStats{TilesX: 80, TilesY: 45, TilePixels: 16, GPULightCull: true})
	if !strings.Contains(gpu[1], "culled on the GPU") {
		t.Fatalf("gpu cull debug text %q", gpu)
	}
}

func TestSubmitMapLightingEnhancedUsesSkyClock(t *testing.T) {
	rsw := &res.RSW{Light: res.RSWLight{
		Longitude: 45,
		Latitude:  35,
		Diffuse:   [3]float32{1, 1, 1},
		Ambient:   [3]float32{0.4, 0.4, 0.4},
	}}
	m := &System{unbakedLighting: true, StarlightNight: true}
	m.SetPreviewTOD("night")
	t.Setenv("GORO_DEV_LIGHTMAP_GLOW", "0")
	screen := render.NewFrame(64, 64)
	proj := scene.Projection{PlayerX: 10, PlayerY: 10, PlayerZ: 0}
	m.SubmitMapLighting(screen, &res.GND{Width: 20, Height: 20}, rsw, proj, true, render.ShadowQualityHigh)
	// Classic / un-enhanced keeps the static RSW sun even at night preview
	// and must not panic when the sky clock is unused.
	classic := render.NewFrame(64, 64)
	day := &System{Night: true}
	day.SubmitMapLighting(classic, &res.GND{Width: 20, Height: 20}, rsw, proj, false, render.ShadowQualityHigh)
}

func TestSubmitMapLightingOffQualityHasNoCascades(t *testing.T) {
	rsw := &res.RSW{Light: res.RSWLight{Longitude: 45, Latitude: 35, Diffuse: [3]float32{1, 1, 1}}}
	m := &System{unbakedLighting: true}
	t.Setenv("GORO_DEV_LIGHTMAP_GLOW", "0")
	screen := render.NewFrame(64, 64)
	m.SubmitMapLighting(screen, &res.GND{Width: 20, Height: 20}, rsw, scene.Projection{}, true, render.ShadowQualityOff)
}
