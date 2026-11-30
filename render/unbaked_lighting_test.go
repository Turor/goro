package render

import (
	"encoding/binary"
	"math"
	"strings"
	"testing"
)

func TestLightingUniformFlagsUnbakedSprites(t *testing.T) {
	f := func(raw []byte, off int) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(raw[off:])) }
	baked := EncodeLightingUniform(SunLight{}, nil, IdentityViewProjection(), IdentityViewProjection(), 64, 64, true, false)
	unbaked := EncodeLightingUniform(SunLight{Unbaked: true}, nil, IdentityViewProjection(), IdentityViewProjection(), 64, 64, true, false)
	if f(baked, lightingDebugOffset+8) != 0 || f(unbaked, lightingDebugOffset+8) != 1 {
		t.Fatal("debug.z does not carry the unbaked sprite model")
	}
	for name, src := range map[string]string{"billboard": worldBillboardShaderWGSL, "array": worldBillboardArrayShaderWGSL} {
		if !strings.Contains(src, "billboard_light(") || !strings.Contains(src, "sprite_cylinder_normal(") {
			t.Fatalf("%s shader does not use the sprite lighting model", name)
		}
	}
}
