package render

import (
	"encoding/binary"
	"math"
	"strings"
	"testing"
)

func TestLightingUniformFlagsStarlightNight(t *testing.T) {
	f := func(raw []byte, off int) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(raw[off:])) }
	day := EncodeLightingUniform(SunLight{}, nil, IdentityViewProjection(), IdentityViewProjection(), 64, 64, true, false)
	night := EncodeLightingUniform(SunLight{Starlight: true}, nil, IdentityViewProjection(), IdentityViewProjection(), 64, 64, true, false)
	if f(day, lightingDebugOffset+12) != 0 || f(night, lightingDebugOffset+12) != 1 {
		t.Fatal("debug.w does not carry the starlight night")
	}
	if strings.Count(lightingShaderWGSL, "lit_color(base,") != 2 {
		t.Fatal("world and sprite lighting do not share lit_color")
	}
	if !strings.Contains(lightingShaderWGSL, "soft_limit(point_halo, STARLIGHT_HALO)") {
		t.Fatal("starlight lamps have no halo")
	}
	if strings.Contains(lightingShaderWGSL, "vec3<f32>(0.008, 0.010, 0.020)") {
		t.Fatal("starlight still adds a haze")
	}
}

func TestSpritesAreBrightAndCastSunShadows(t *testing.T) {
	if !strings.Contains(lightingShaderWGSL, "let wrap = 0.5 + 0.5 * sun_ndotl(normal);") || !strings.Contains(lightingShaderWGSL, "max(lit, floor_light)") {
		t.Fatal("sprites lost the wrapped sun or the exposure floor")
	}
	if !strings.Contains(lightingShaderWGSL, "toward_sun * 0.6") {
		t.Fatal("sprites sample the sun shadow where their own shadow falls")
	}
	if !strings.Contains(lightingShaderWGSL, "clamp(1.0 - d2 / (range * range), 0.0, 1.0)") {
		t.Fatal("point lights do not use the Korangar falloff")
	}
}
