package maps

import (
	"testing"

	"github.com/kivutar/goro/game/scene"
	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/res"
)

func outdoorRSW() *res.RSW {
	return &res.RSW{Light: res.RSWLight{
		Longitude: 45,
		Latitude:  35,
		Diffuse:   [3]float32{1, 1, 1},
		Ambient:   [3]float32{0.4, 0.4, 0.4},
	}}
}

func TestModelLampNightFactorFollowsSun(t *testing.T) {
	rsw := outdoorRSW()
	if got := modelLampNightFactor(rsw, PhaseNoon, false); got != 0 {
		t.Fatalf("noon factor = %v, want 0", got)
	}
	if got := modelLampNightFactor(rsw, PhaseMidnight, false); got != 1 {
		t.Fatalf("midnight factor = %v, want 1", got)
	}
	if got := modelLampNightFactor(rsw, PhaseSunset, false); got != 1 {
		t.Fatalf("sunset factor = %v, want 1 (sun on the horizon)", got)
	}
	if got := modelLampNightFactor(rsw, PhaseSunrise, false); got != 1 {
		t.Fatalf("sunrise factor = %v, want 1 (sun on the horizon)", got)
	}
	if got := modelLampNightFactor(rsw, PreviewTODMorning, false); got != 0 {
		t.Fatalf("morning (sun already up) factor = %v, want 0", got)
	}
	dusk := modelLampNightFactor(rsw, 0.74, false)
	if dusk <= 0.15 || dusk >= 0.95 {
		t.Fatalf("late dusk factor = %v, want a mid-to-high fade", dusk)
	}
	dawn := modelLampNightFactor(rsw, 0.26, false)
	if dawn <= 0.15 || dawn >= 0.95 {
		t.Fatalf("early dawn factor = %v, want a mid-to-high fade", dawn)
	}
	if got := modelLampNightFactor(rsw, PhaseNoon, true); got != 1 {
		t.Fatalf("indoor noon factor = %v, want 1", got)
	}
	if got := modelLampNightFactor(nil, PhaseNoon, true); got != 1 {
		t.Fatalf("indoor nil-map factor = %v, want 1", got)
	}
}

func TestAssembleFrameLightsOmitsDaytimeModelLamps(t *testing.T) {
	rsw := []render.PointLight{{
		Position:  [3]float32{1, 2, 3},
		Color:     [3]float32{0.2, 0.2, 0.2},
		Range:     8,
		Intensity: pointLightIntensity,
	}}
	lamps := []render.PointLight{{
		Position:  [3]float32{4, 5, 6},
		Color:     lampWarm,
		Range:     16,
		Intensity: pointLightIntensity,
	}}
	day := assembleFrameLights(rsw, lamps, 10, 0)
	if len(day) != 1 || day[0].Position != rsw[0].Position || day[0].Intensity != 10 {
		t.Fatalf("day lights = %+v, want only the RSW light", day)
	}
	night := assembleFrameLights(rsw, lamps, 15, 1)
	if len(night) != 2 || night[0].Intensity != 15 || night[1].Intensity != 15 || night[1].Range != 16 {
		t.Fatalf("night lights = %+v, want RSW + lamp at night intensity 15", night)
	}
	dusk := assembleFrameLights(rsw, lamps, 15, 0.5)
	if len(dusk) != 2 || dusk[0].Intensity != 15 || dusk[1].Intensity != 7.5 {
		t.Fatalf("dusk lights = %+v, want lamp at half of night intensity", dusk)
	}
	if got := assembleFrameLights(rsw, lamps, 15, modelLampMinFactor/2); len(got) != 1 {
		t.Fatalf("near-zero factor still submitted a lamp: %+v", got)
	}
	only := assembleFrameLights(nil, lamps, 10, 0)
	if only != nil {
		t.Fatalf("day with no RSW lights = %+v, want none", only)
	}
	// The cached slices must not be mutated.
	if rsw[0].Intensity != pointLightIntensity || lamps[0].Intensity != pointLightIntensity {
		t.Fatal("assembleFrameLights mutated the cached lights")
	}
}

func TestSubmitMapLightingOmitsDaytimeModelLamps(t *testing.T) {
	rsw := outdoorRSW()
	rsw.Models = []res.RSWModel{{
		Filename: `외부소품\가로등01.rsm`,
		Position: res.RSWVector3{X: 8, Y: 0, Z: 8},
		Scale:    res.RSWVector3{X: 0.2, Y: 0.2, Z: 0.2},
	}}
	rsw.Lights = []res.RSWObjectLight{{
		Position: res.RSWVector3{X: 0, Y: 1, Z: 0},
		ColorF:   [3]float32{0.1, 0.1, 0.1},
		Range:    50,
	}}
	gnd := &res.GND{Width: 20, Height: 20}
	proj := scene.Projection{PlayerX: 10, PlayerY: 10, PlayerZ: 0}
	t.Setenv("GORO_DEV_LIGHTMAP_GLOW", "0")

	day := &System{unbakedLighting: true, StarlightNight: true}
	day.SetPreviewTOD("noon")
	day.SubmitMapLighting(render.NewFrame(64, 64), gnd, rsw, proj, true, render.ShadowQualityOff)
	if got := day.LastLightStats().MapLights; got != 1 {
		t.Fatalf("enhanced noon map lights = %d, want 1 (RSW only)", got)
	}

	night := &System{unbakedLighting: true, StarlightNight: true}
	night.SetPreviewTOD("night")
	night.SubmitMapLighting(render.NewFrame(64, 64), gnd, rsw, proj, true, render.ShadowQualityOff)
	if got := night.LastLightStats().MapLights; got != 2 {
		t.Fatalf("enhanced night map lights = %d, want 2 (RSW + lamp)", got)
	}

	classic := &System{unbakedLighting: true}
	classic.SetPreviewTOD("noon")
	classic.SubmitMapLighting(render.NewFrame(64, 64), gnd, rsw, proj, false, render.ShadowQualityOff)
	if got := classic.LastLightStats().MapLights; got != 2 {
		t.Fatalf("classic noon map lights = %d, want 2 (unchanged)", got)
	}

	indoorRSW := &res.RSW{
		Light:  res.RSWLight{Longitude: 45, Latitude: 35, Diffuse: [3]float32{0.2, 0.2, 0.2}},
		Models: rsw.Models,
	}
	indoor := &System{unbakedLighting: true}
	indoor.SetPreviewTOD("noon")
	indoor.SubmitMapLighting(render.NewFrame(64, 64), gnd, indoorRSW, proj, true, render.ShadowQualityOff)
	if got := indoor.LastLightStats().MapLights; got != 1 {
		t.Fatalf("indoor noon map lights = %d, want 1 (model lamp stays on)", got)
	}
}
