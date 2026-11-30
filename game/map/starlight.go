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
	starlightMoon    = [3]float32{0.62, 0.70, 0.92}
	starlightAmbient = [3]float32{0.42, 0.47, 0.62}
)

// starlightLampBoost brightens RSW point lights at night so torches and
// lamps glow against the moonlight.
const starlightLampBoost = 1.5

// starlightSun replaces the map sun for the starlight night. day is the map
// lighting without the night cap, so dark maps stay darker than bright ones.
func starlightSun(sun render.SunLight, day Lighting) render.SunLight {
	strength := float32(math.Max(day.Diffuse.X, math.Max(day.Diffuse.Y, day.Diffuse.Z)))
	moon := 0.35 + 0.35*strength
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
