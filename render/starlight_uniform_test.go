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
	if strings.Count(lightingShaderWGSL, "night_grade(srgb_to_linear(base)") != 2 {
		t.Fatal("world and sprite lighting are not both graded at night")
	}
	if !strings.Contains(lightingShaderWGSL, "clamp(1.0 - d2 / (range * range), 0.0, 1.0)") {
		t.Fatal("point lights do not use the Korangar falloff")
	}
}
