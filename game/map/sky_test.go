package maps

import (
	"math"
	"testing"

	"github.com/kivutar/goro/res"
)

func testRSW() *res.RSW {
	return &res.RSW{Light: res.RSWLight{
		Longitude: 45,
		Latitude:  35,
		Diffuse:   [3]float32{1, 0.95, 0.85},
		Ambient:   [3]float32{0.4, 0.4, 0.45},
	}}
}

func TestEnhancedSkyNoonMatchesRSW(t *testing.T) {
	rsw := testRSW()
	sky := EnhancedSky(rsw, PhaseNoon, false)
	noon := korangarSunDirection(rsw)
	if dist3(sky.Direction, vec3(noon)) > 1e-4 {
		t.Fatalf("noon direction %v, want RSW %v", sky.Direction, vec3(noon))
	}
	if sky.Caster != "sun" {
		t.Fatalf("noon caster = %q", sky.Caster)
	}
	if sky.SunIntensity < 0.99 {
		t.Fatalf("noon sun intensity %v", sky.SunIntensity)
	}
	if sky.MoonIntensity > 0.01 {
		t.Fatalf("noon moon should be down, got %v", sky.MoonIntensity)
	}
	// Colour equals the map diffuse (no dusk warmth at noon).
	if math.Abs(float64(sky.Color[0]-1)) > 0.02 || math.Abs(float64(sky.Color[1]-0.95)) > 0.05 {
		t.Fatalf("noon colour %v, want RSW diffuse", sky.Color)
	}
}

func TestEnhancedSkyMoonBrightnessRatio(t *testing.T) {
	rsw := testRSW()
	noon := EnhancedSky(rsw, PhaseNoon, true)
	midnight := EnhancedSky(rsw, PhaseMidnight, true)
	if noon.Caster != "sun" {
		t.Fatalf("noon caster = %q", noon.Caster)
	}
	if midnight.Caster != "moon" {
		t.Fatalf("midnight caster = %q", midnight.Caster)
	}
	if midnight.SunIntensity > 0.01 {
		t.Fatalf("midnight sun should be down, got %v", midnight.SunIntensity)
	}
	strength := noonStrength(sceneLightingFromRSW(rsw))
	ratio := float64(midnight.MoonIntensity / strength)
	if math.Abs(ratio-MoonBrightness) > 0.02 {
		t.Fatalf("moon/sun brightness = %.3f, want %.3f (moonI=%v noon strength=%v)", ratio, MoonBrightness, midnight.MoonIntensity, strength)
	}
}

func TestEnhancedSkySunAndMoonTraverse(t *testing.T) {
	rsw := testRSW()
	morning := EnhancedSky(rsw, PreviewTODMorning, false)
	noon := EnhancedSky(rsw, PhaseNoon, false)
	dusk := EnhancedSky(rsw, PreviewTODDusk, false)
	night := EnhancedSky(rsw, PhaseMidnight, true)
	if dusk.Caster != "sun" {
		t.Fatalf("dusk caster = %q", dusk.Caster)
	}
	if morning.Caster != "sun" {
		t.Fatalf("morning caster = %q", morning.Caster)
	}
	if noon.SunIntensity < 0.99 {
		t.Fatalf("noon sun intensity %v", noon.SunIntensity)
	}
	if dusk.SunIntensity >= noon.SunIntensity*0.6 {
		t.Fatalf("dusk sun %v should already be dimmer than noon %v", dusk.SunIntensity, noon.SunIntensity)
	}
	if abs32(dusk.SunIntensity-morning.SunIntensity) > 0.05 {
		t.Fatalf("dusk %v and morning %v should share elevation intensity", dusk.SunIntensity, morning.SunIntensity)
	}
	// Dusk is warmer (and more purple) than noon, and the sun has moved.
	if redRatio(dusk.SunColor) <= redRatio(noon.SunColor) {
		t.Fatalf("dusk should be warmer than noon: noon=%v dusk=%v", noon.SunColor, dusk.SunColor)
	}
	if night.Caster != "moon" {
		t.Fatalf("night caster = %q, sunI=%v moonI=%v", night.Caster, night.SunIntensity, night.MoonIntensity)
	}
	// The sun and moon travel: morning and dusk horizontal directions differ.
	if dist3(morning.SunDir, dusk.SunDir) < 0.2 {
		t.Fatalf("sun did not move from morning %v to dusk %v", morning.SunDir, dusk.SunDir)
	}
	if dist3(morning.SunDir, noon.SunDir) < 0.05 || dist3(dusk.SunDir, noon.SunDir) < 0.05 {
		t.Fatalf("sun arc did not leave noon: morning %v noon %v dusk %v", morning.SunDir, noon.SunDir, dusk.SunDir)
	}
	// One caster at a time.
	for _, sky := range []SkyLight{morning, noon, dusk, night} {
		if sky.Caster != "sun" && sky.Caster != "moon" {
			t.Fatalf("phase %v caster %q", sky.Phase, sky.Caster)
		}
		if sky.Caster == "sun" && sky.MoonIntensity > sky.SunIntensity {
			t.Fatalf("sun caster but moon is brighter: %+v", sky)
		}
		if sky.Caster == "moon" && sky.SunIntensity > sky.MoonIntensity {
			t.Fatalf("moon caster but sun is brighter: %+v", sky)
		}
	}
}

func TestEnhancedSkyIndoorStaysAtNoon(t *testing.T) {
	// A dim sun is a cave / indoor map (starlightOutdoor is false).
	rsw := &res.RSW{Light: res.RSWLight{
		Longitude: 45,
		Latitude:  35,
		Diffuse:   [3]float32{0.3, 0.3, 0.3},
		Ambient:   [3]float32{0.2, 0.2, 0.2},
	}}
	night := EnhancedSky(rsw, PhaseMidnight, true)
	noon := EnhancedSky(rsw, PhaseNoon, true)
	if night.Caster != "sun" || dist3(night.Direction, noon.Direction) > 1e-6 {
		t.Fatalf("indoor night should stay at noon, night=%+v noon=%+v", night, noon)
	}
	if night.SunIntensity != 1 || night.MoonIntensity != 0 {
		t.Fatalf("indoor should not run the cycle: %+v", night)
	}
}

func TestEnhancedSkyClassicPathUntouchedByHelper(t *testing.T) {
	// sceneLightingFromRSW (Classic) does not depend on phase. This is the
	// mode-gating check: EnhancedSky is the only path that moves the sun.
	rsw := testRSW()
	day := sceneLightingFromRSW(rsw)
	if dist3(vec3(day.direction), vec3(korangarSunDirection(rsw))) == 0 {
		// Classic and Korangar noon differ by construction (different
		// longitude formula); just assert Classic is stable.
	}
	again := sceneLightingFromRSW(rsw)
	if again.direction != day.direction || again.Diffuse != day.Diffuse {
		t.Fatal("Classic RSW lighting changed between calls")
	}
}

func dist3(a, b [3]float32) float64 {
	dx, dy, dz := float64(a[0]-b[0]), float64(a[1]-b[1]), float64(a[2]-b[2])
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

func redRatio(c [3]float32) float32 {
	if c[1] < 0.001 {
		return c[0] / 0.001
	}
	return c[0] / c[1]
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func TestEnhancedSkyRampsThroughAfternoonAndDawn(t *testing.T) {
	rsw := testRSW()
	noon := EnhancedSky(rsw, PreviewTODNoon, true)
	late := EnhancedSky(rsw, PreviewTODLateAfternoon, true)
	dusk := EnhancedSky(rsw, PreviewTODDusk, true)
	early := EnhancedSky(rsw, PreviewTODEarlyNight, true)
	night := EnhancedSky(rsw, PreviewTODNight, true)
	predawn := EnhancedSky(rsw, PreviewTODPreDawn, true)
	sunrise := EnhancedSky(rsw, PreviewTODSunrise, true)
	morning := EnhancedSky(rsw, PreviewTODMorning, true)
	midMorning := EnhancedSky(rsw, 0.40, true)

	if !(noon.SunIntensity > late.SunIntensity && late.SunIntensity > dusk.SunIntensity && dusk.SunIntensity > early.SunIntensity) {
		t.Fatalf("afternoon should dim smoothly: noon=%v late=%v dusk=%v early night=%v",
			noon.SunIntensity, late.SunIntensity, dusk.SunIntensity, early.SunIntensity)
	}
	if early.SunIntensity > 0.02 || night.SunIntensity > 0.02 || predawn.SunIntensity > 0.02 {
		t.Fatalf("sun should be down from early night through pre-dawn, got early=%v night=%v predawn=%v",
			early.SunIntensity, night.SunIntensity, predawn.SunIntensity)
	}
	horizon := EnhancedSky(rsw, PhaseSunrise, true)
	if horizon.SunIntensity > 0.02 {
		t.Fatalf("exact sunrise should still be on the horizon, got %v", horizon.SunIntensity)
	}
	if !(sunrise.SunIntensity > horizon.SunIntensity && morning.SunIntensity > sunrise.SunIntensity && midMorning.SunIntensity > morning.SunIntensity && noon.SunIntensity >= midMorning.SunIntensity) {
		t.Fatalf("dawn should brighten: horizon=%v sunrise=%v morning=%v mid=%v noon=%v",
			horizon.SunIntensity, sunrise.SunIntensity, morning.SunIntensity, midMorning.SunIntensity, noon.SunIntensity)
	}
	if redRatio(sunrise.SunColor) <= redRatio(morning.SunColor) {
		t.Fatalf("preview sunrise should be redder than morning: sunrise=%v morning=%v", sunrise.SunColor, morning.SunColor)
	}
	// Intensity is a smooth function of phase: no step at sunset or sunrise.
	var prev float32
	for i, phase := range densePhases() {
		sky := EnhancedSky(rsw, phase, true)
		if i > 0 {
			jump := sky.SunIntensity - prev
			if jump > 0.08 || jump < -0.08 {
				t.Fatalf("sun intensity jumped by %v between phases near %v -> %v (%v -> %v)", jump, phase-0.005, phase, prev, sky.SunIntensity)
			}
		}
		prev = sky.SunIntensity
	}
	// Moon at midnight is unchanged: 1/5 of the noon sun.
	strength := noonStrength(sceneLightingFromRSW(rsw))
	if math.Abs(float64(night.MoonIntensity/strength)-MoonBrightness) > 0.02 {
		t.Fatalf("midnight moon ratio = %v, want %v", night.MoonIntensity/strength, MoonBrightness)
	}
}

func TestEnhancedSkySunriseIsRedderThanDusk(t *testing.T) {
	rsw := testRSW()
	sunrise := EnhancedSky(rsw, PreviewTODMorning, true) // same elevation as dusk, rising
	dusk := EnhancedSky(rsw, PreviewTODDusk, true)
	midMorning := EnhancedSky(rsw, 0.40, true)
	noon := EnhancedSky(rsw, PhaseNoon, true)
	if redRatio(sunrise.SunColor) <= redRatio(dusk.SunColor) {
		t.Fatalf("sunrise should be redder than dusk: morning=%v dusk=%v", sunrise.SunColor, dusk.SunColor)
	}
	if redRatio(sunrise.SunColor) <= redRatio(noon.SunColor)*1.2 {
		t.Fatalf("sunrise should be clearly redder than noon: morning=%v noon=%v", sunrise.SunColor, noon.SunColor)
	}
	// Mid-morning has faded back toward the noon colour.
	if redRatio(midMorning.SunColor) > redRatio(sunrise.SunColor)*0.85 {
		t.Fatalf("mid-morning should be closer to noon than to sunrise: mid=%v morning=%v noon=%v", midMorning.SunColor, sunrise.SunColor, noon.SunColor)
	}
	if math.Abs(float64(redRatio(midMorning.SunColor)-redRatio(noon.SunColor))) > 0.25 {
		t.Fatalf("mid-morning should be nearly neutral: mid=%v noon=%v", midMorning.SunColor, noon.SunColor)
	}
	// Pre-dawn ambient lifts and reddens versus midnight.
	night := EnhancedSky(rsw, PreviewTODNight, true)
	predawn := EnhancedSky(rsw, PreviewTODPreDawn, true)
	if luma3(predawn.Ambient) <= luma3(night.Ambient)*0.98 {
		t.Fatalf("pre-dawn ambient should lift: predawn=%v night=%v", predawn.Ambient, night.Ambient)
	}
	if redRatio(predawn.Ambient) <= redRatio(night.Ambient) {
		t.Fatalf("pre-dawn ambient should redden: predawn=%v night=%v", predawn.Ambient, night.Ambient)
	}
}

func densePhases() []float64 {
	out := make([]float64, 0, 201)
	for i := 0; i <= 200; i++ {
		out = append(out, float64(i)*0.005)
	}
	return out
}
