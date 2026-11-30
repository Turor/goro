package maps

import (
	"testing"

	"github.com/kivutar/goro/game/scene"
	"github.com/kivutar/goro/render"
)

func TestStarlightSunIsCoolAndKeepsTheWorldReadable(t *testing.T) {
	dark := Lighting{Diffuse: scene.Point3{X: 0.3, Y: 0.3, Z: 0.3}}
	bright := Lighting{Diffuse: scene.Point3{X: 1, Y: 1, Z: 1}}
	in := render.SunLight{Direction: [3]float32{0, -1, 0}, Ambient: [3]float32{0.1, 0.1, 0.1}}
	d, b := starlightSun(in, dark), starlightSun(in, bright)
	if !d.Starlight || d.Direction != in.Direction {
		t.Fatalf("starlight sun %+v", d)
	}
	for i := range d.Ambient {
		if d.Ambient[i] < starlightAmbient[i] {
			t.Fatalf("night ambient %v below the moonlit floor", d.Ambient)
		}
	}
	if !(d.Color[2] > d.Color[0]) || !(b.Color[0] > d.Color[0]) {
		t.Fatalf("moon is not blue-silver or ignores the map sun: dark %v bright %v", d.Color, b.Color)
	}
	lit := starlightSun(render.SunLight{Ambient: [3]float32{0.9, 0.9, 0.9}}, bright)
	if lit.Ambient != [3]float32{0.9, 0.9, 0.9} {
		t.Fatalf("starlight darkened a bright ambient: %v", lit.Ambient)
	}
}

func TestWithIntensityCopiesOnlyOnChange(t *testing.T) {
	lights := []render.PointLight{{Intensity: 10}, {Intensity: 10}}
	if same := withIntensity(lights, 10); &same[0] != &lights[0] {
		t.Fatal("unchanged intensity copied the cached lights")
	}
	boosted := withIntensity(lights, 15)
	if boosted[1].Intensity != 15 || lights[1].Intensity != 10 {
		t.Fatal("boost changed the cached lights or missed one")
	}
}

func TestStarlightSkipsDimSunMaps(t *testing.T) {
	if starlightOutdoor(Lighting{Diffuse: scene.Point3{X: 0.3, Y: 0.3, Z: 0.3}}) {
		t.Fatal("a dungeon sun got moonlight")
	}
	if !starlightOutdoor(Lighting{Diffuse: scene.Point3{X: 1, Y: 1, Z: 1}}) {
		t.Fatal("an outdoor sun got no moonlight")
	}
}
