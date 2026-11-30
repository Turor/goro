package maps

import (
	"math"

	"github.com/kivutar/goro/render"
)

// Starlight night (Enhanced): instead of halving the sun, night is lit by a
// cool blue-silver moon from the same direction, a raised moonlit ambient so
// the world stays readable, and brighter lamps. The shader adds a moonlit
// colour grade (render night_grade).
var (
	starlightMoon    = [3]float32{0.70, 0.78, 1.00}
	starlightAmbient = [3]float32{0.48, 0.54, 0.70}
)

// starlightLampBoost brightens RSW point lights at night so torches and
// lamps glow against the moonlight.
const starlightLampBoost = 1.5

// starlightSun replaces the map sun for the starlight night. day is the map
// lighting without the night cap, so dark maps stay darker than bright ones.
func starlightSun(sun render.SunLight, day Lighting) render.SunLight {
	strength := float32(math.Max(day.Diffuse.X, math.Max(day.Diffuse.Y, day.Diffuse.Z)))
	moon := 0.5 + 0.3*strength
	for i := range sun.Color {
		sun.Color[i] = starlightMoon[i] * moon
		amb := starlightAmbient[i]
		if sun.Ambient[i] > amb {
			amb = sun.Ambient[i]
		}
		sun.Ambient[i] = amb
	}
	sun.Starlight = true
	return sun
}

// starlightOutdoor reports whether the night changes this map at all: the
// plain night only caps a sun brighter than 0.5, so caves and dungeons with
// a dim sun keep their day look and get no moonlight either.
func starlightOutdoor(day Lighting) bool {
	return day.Diffuse.X > 0.5 || day.Diffuse.Y > 0.5
}

// withIntensity returns lights with the shader intensity set; the cached
// slice is copied only when the intensity changes.
func withIntensity(lights []render.PointLight, intensity float32) []render.PointLight {
	if len(lights) == 0 || lights[0].Intensity == intensity {
		return lights
	}
	out := make([]render.PointLight, len(lights))
	for i, light := range lights {
		light.Intensity = intensity
		out[i] = light
	}
	return out
}
