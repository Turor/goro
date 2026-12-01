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
// sine) the moon fades in or out. The sun uses the slower sunFadeElev curve.
const twilightElev = 0.20

// sunFadeElev is the elevation (0 at the horizon, 1 at noon) at which the
// daytime sun and ambient reach full strength. A high value starts the
// darkening in late afternoon and the brightening after sunrise, instead
// of only in a short twilight band.
const sunFadeElev float32 = 0.82

// moonElevationScale lowers the moon's peak compared to the map noon sun.
const moonElevationScale = 0.65

// sunriseTint is a strong red-orange at the horizon, fading to the map's
// noon colour by mid-morning.
var sunriseTint = [3]float32{1.00, 0.22, 0.08}

// duskSunTint is a warm orange with a hint of purple, so dusk does not
// read as the same colour as sunrise.
var duskSunTint = [3]float32{1.00, 0.40, 0.32}

// predawnStart is when the night ambient begins to lift and redden.
const predawnStart = 0.16

// afterglowEnd is when the purple dusk afterglow has faded after sunset.
const afterglowEnd = 0.82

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
	sunI := sunIntensity(sunElev)
	moonI := fadeElevation(moonElev) * MoonBrightness * noonStrength(noon)
	sunCol := warmSun(vec3c(noon.Diffuse), sunElev, sunIsRising(phase))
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
	out.Ambient = twilightAmbient(
		mix3(vec3c(noon.ambient), nightAmbient(noon, starlight), night),
		noon, phase, starlight)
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

// sunIntensity ramps the sun and daytime ambient with elevation: full
// around noon, already falling through late afternoon, and down to zero
// at the horizon. It does not use the binary night flag.
func sunIntensity(elev float32) float32 {
	if elev <= 0 {
		return 0
	}
	return smoothstep(0, sunFadeElev, elev)
}

func nightBlend(sunElev float32) float32 {
	return 1 - sunIntensity(sunElev)
}

func sunIsRising(phase float64) bool {
	return wrapPhase(phase) < PhaseNoon
}

func warmSun(noon [3]float32, elev float32, rising bool) [3]float32 {
	var warmth float32
	var tint [3]float32
	// Same elevation curve for both twilights; rising vs setting only
	// picks the tint, so sunrise can be redder and dusk more purple.
	warmth = 1 - smoothstep(0.02, 0.55, elev)
	tint = duskSunTint
	if rising {
		tint = sunriseTint
	}
	luma := luma3(noon)
	if luma < 0.001 {
		luma = 1
	}
	warm := scale3f(tint, luma)
	return mix3(noon, warm, warmth)
}

func twilightAmbient(base [3]float32, noon Lighting, phase float64, starlight bool) [3]float32 {
	phase = wrapPhase(phase)
	// Red ambient lift peaks at sunrise and fades by early morning, so
	// the horizon is not a dark dip between pre-dawn and the rising sun.
	if phase >= predawnStart && phase < 0.34 {
		var t float32
		if phase < PhaseSunrise {
			t = smoothstep(float32(predawnStart), float32(PhaseSunrise), float32(phase))
		} else {
			t = 1 - smoothstep(float32(PhaseSunrise), 0.34, float32(phase))
		}
		return add3(base, scale3f(sunriseTint, 0.45*t))
	}
	if phase > PhaseSunset && phase <= afterglowEnd {
		t := 1 - smoothstep(float32(PhaseSunset), float32(afterglowEnd), float32(phase))
		return add3(base, scale3f(duskSunTint, 0.3*t))
	}
	return base
}

func add3(a, b [3]float32) [3]float32 {
	return [3]float32{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func luma3(c [3]float32) float32 {
	return 0.2126*c[0] + 0.7152*c[1] + 0.0722*c[2]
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
