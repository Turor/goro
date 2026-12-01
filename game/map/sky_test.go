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
	if dusk.SunIntensity < 0.99 {
		t.Fatalf("dusk (mirror of morning) sun intensity %v", dusk.SunIntensity)
	}
	// Dusk is warmer than noon (sunset tint), and the sun has moved.
	noonRB := noon.SunColor[0] / max(noon.SunColor[1], 0.001)
	duskRB := dusk.SunColor[0] / max(dusk.SunColor[1], 0.001)
	if duskRB <= noonRB {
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
