package maps

import (
	"math"

	"github.com/kivutar/goro/game/scene"
	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/res"
)

// MoonBrightness is the moon's directional intensity as a fraction of the
// map's noon sun, as requested: one fifth.
const MoonBrightness = 0.2

// twilightElev is how high above the horizon (0–1 of the noon elevation
// sine) a light fades in or out. Both lights are dim in this band, and only
// the brighter one casts the shadow.
const twilightElev = 0.20

// moonElevationScale lowers the moon's peak compared to the map noon sun.
const moonElevationScale = 0.65

var duskSunTint = [3]float32{1.00, 0.48, 0.18}

// SkyLight is the Enhanced directional lighting for one moment in the day.
type SkyLight struct {
	// Direction is the active shadow-casting light's downward ray.
	Direction [3]float32
	Color     [3]float32
	Ambient   [3]float32
	// SunDir and MoonDir are the downward rays, even when that light is below
	// the horizon or is not the shadow caster.
	SunDir        [3]float32
	MoonDir       [3]float32
	SunColor      [3]float32
	MoonColor     [3]float32
	SunIntensity  float32
	MoonIntensity float32
	// Caster is "sun" or "moon". Empty if neither light is up.
	Caster     string
	Phase      float64
	NightBlend float32
	Starlight  bool
}

// EnhancedSky is the Enhanced sun and moon for phase, using the map RSW as
// the noon orientation and colour. Classic lighting must not call this.
// Indoor maps (or maps whose noon sun is already dim) stay at noon.
func EnhancedSky(rsw *res.RSW, phase float64, starlight bool) SkyLight {
	noon := sceneLightingFromRSW(rsw)
	noon = Lighting{direction: korangarSunDirection(rsw), Diffuse: noon.Diffuse, ambient: noon.ambient, Env: noon.Env, unbaked: true}
	if !starlightOutdoor(noon) {
		return skyFromNoon(noon, phase, false)
	}
	return skyAt(noon, wrapPhase(phase), starlight)
}

func skyFromNoon(noon Lighting, phase float64, starlight bool) SkyLight {
	dir := vec3(noon.direction)
	return SkyLight{
		Direction:     dir,
		Color:         vec3c(noon.Diffuse),
		Ambient:       vec3c(noon.ambient),
		SunDir:        dir,
		MoonDir:       dir,
		SunColor:      vec3c(noon.Diffuse),
		MoonColor:     scale3f(starlightMoon, MoonBrightness*noonStrength(noon)),
		SunIntensity:  1,
		MoonIntensity: 0,
		Caster:        "sun",
		Phase:         PhaseNoon,
	}
}

func skyAt(noon Lighting, phase float64, starlight bool) SkyLight {
	sunDir, sunElev := bodyDirection(noon.direction, phase, false)
	moonDir, moonElev := bodyDirection(noon.direction, phase, true)
	sunI := fadeElevation(sunElev)
	moonI := fadeElevation(moonElev) * MoonBrightness * noonStrength(noon)
	sunCol := warmSun(vec3c(noon.Diffuse), sunElev)
	sunCol = scale3f(sunCol, sunI)
	moonCol := scale3f(starlightMoon, moonI)
	night := nightBlend(sunElev)

	out := SkyLight{
		SunDir:        sunDir,
		MoonDir:       moonDir,
		SunColor:      sunCol,
		MoonColor:     moonCol,
		SunIntensity:  sunI,
		MoonIntensity: moonI,
		Phase:         phase,
		NightBlend:    night,
	}
	if sunI >= moonI && sunI > 0 {
		out.Caster = "sun"
		out.Direction = sunDir
		out.Color = sunCol
	} else if moonI > 0 {
		out.Caster = "moon"
		out.Direction = moonDir
		out.Color = moonCol
	} else {
		out.Caster = "sun"
		out.Direction = sunDir
		out.Color = [3]float32{}
	}
	out.Ambient = mix3(vec3c(noon.ambient), nightAmbient(noon, starlight), night)
	out.Starlight = starlight && night > 0.5
	return out
}

// bodyDirection is the downward ray and 0–1 elevation (1 at the body's peak)
// of the sun (moon=false) or moon (moon=true) at phase.
func bodyDirection(noon scene.Point3, phase float64, moon bool) ([3]float32, float32) {
	progress, elevScale := dayProgress(phase), 1.0
	if moon {
		progress, elevScale = nightProgress(phase), moonElevationScale
	}
	peak := math.Asin(clampUnit(math.Max(-noon.Y, 0)))
	if peak < 1e-4 {
		peak = math.Pi / 4
	}
	theta := peak * elevScale * math.Sin(math.Pi*progress)
	south := scene.Point3{X: noon.X, Z: noon.Z}
	if scene.Dot3(south, south) < 1e-10 {
		south = scene.Point3{Z: 1}
	}
	south = scene.Normalize3(south)
	east := scene.Normalize3(scene.Cross3(scene.Point3{Y: 1}, south))
	if east == (scene.Point3{}) {
		east = scene.Point3{X: 1}
	}
	horiz := scene.Normalize3(scene.Add3(
		scene.Mul3(east, math.Cos(math.Pi*progress)),
		scene.Mul3(south, math.Sin(math.Pi*progress)),
	))
	if horiz == (scene.Point3{}) {
		horiz = east
	}
	cosT, sinT := math.Cos(theta), math.Sin(theta)
	dir := scene.Normalize3(scene.Point3{
		X: horiz.X * cosT,
		Y: -sinT,
		Z: horiz.Z * cosT,
	})
	if dir == (scene.Point3{}) {
		dir = scene.Point3{Y: -1}
	}
	// 0 at rise/set, 1 at the body's peak, independent of the map latitude.
	elev := float32(math.Max(math.Sin(math.Pi*progress), 0))
	if sinT <= 0 {
		elev = 0
	}
	return vec3(dir), elev
}

func dayProgress(phase float64) float64 {
	// 0 at sunrise, 1 at sunset. Outside the day it is clamped so the
	// elevation formula goes to 0.
	return clamp01((phase - PhaseSunrise) / (PhaseSunset - PhaseSunrise))
}

func nightProgress(phase float64) float64 {
	if phase >= PhaseSunset {
		return (phase - PhaseSunset) / (1 - PhaseSunset + PhaseSunrise)
	}
	return (phase + (1 - PhaseSunset)) / (1 - PhaseSunset + PhaseSunrise)
}

func fadeElevation(elev float32) float32 {
	return smoothstep(0, twilightElev, elev)
}

func nightBlend(sunElev float32) float32 {
	return 1 - smoothstep(-0.08, 0.15, sunElev)
}

func warmSun(noon [3]float32, elev float32) [3]float32 {
	warmth := 1 - smoothstep(0.06, 0.38, elev)
	luma := 0.2126*noon[0] + 0.7152*noon[1] + 0.0722*noon[2]
	if luma < 0.001 {
		luma = 1
	}
	warm := scale3f(duskSunTint, luma)
	return mix3(noon, warm, warmth)
}

func nightAmbient(noon Lighting, starlight bool) [3]float32 {
	if starlight {
		amb := starlightAmbient
		day := vec3c(noon.ambient)
		for i := range amb {
			if day[i] > amb[i] {
				amb[i] = day[i]
			}
		}
		return amb
	}
	return scale3f(vec3c(noon.ambient), 0.45)
}

func noonStrength(noon Lighting) float32 {
	s := float32(math.Max(noon.Diffuse.X, math.Max(noon.Diffuse.Y, noon.Diffuse.Z)))
	if s < 0.001 {
		return 1
	}
	return s
}

func applySky(sun render.SunLight, sky SkyLight) render.SunLight {
	sun.Direction = sky.Direction
	sun.Color = sky.Color
	sun.Ambient = sky.Ambient
	sun.Starlight = sky.Starlight
	return sun
}

func vec3(p scene.Point3) [3]float32 {
	return [3]float32{float32(p.X), float32(p.Y), float32(p.Z)}
}

func vec3c(p scene.Point3) [3]float32 {
	return [3]float32{float32(p.X), float32(p.Y), float32(p.Z)}
}

func scale3f(v [3]float32, s float32) [3]float32 {
	return [3]float32{v[0] * s, v[1] * s, v[2] * s}
}

func mix3(a, b [3]float32, t float32) [3]float32 {
	if t <= 0 {
		return a
	}
	if t >= 1 {
		return b
	}
	return [3]float32{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func clamp01(v float64) float64 {
	return scene.ClampUnit(v)
}

func smoothstep(edge0, edge1, x float32) float32 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := float32(clamp01(float64((x - edge0) / (edge1 - edge0))))
	return t * t * (3 - 2*t)
}
