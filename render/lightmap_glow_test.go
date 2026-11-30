package render

import (
	"encoding/binary"
	"math"
	"strings"
	"testing"
)

func TestLightmapGlowIsUploadedAndAddsColourOnly(t *testing.T) {
	raw := EncodeLightingUniform(SunLight{LightmapGlow: 0.3}, nil, IdentityViewProjection(), IdentityViewProjection(), 64, 64, true, false)
	if got := math.Float32frombits(binary.LittleEndian.Uint32(raw[lightingDebugOffset+4:])); got != 0.3 {
		t.Fatalf("glow strength uploaded as %v", got)
	}
	if !strings.Contains(worldShaderWGSL, "lit = lit + lighting.debug.y * clamp(baked.rgb") {
		t.Fatal("world shader does not add the lightmap colour")
	}
	if strings.Contains(worldShaderWGSL, "lighting.debug.y * baked.a") || strings.Contains(worldShaderWGSL, "max(lighting.debug.y - 1.0") {
		t.Fatal("glow uses the baked shadow alpha, or the heatmap still reads debug.y")
	}
}
