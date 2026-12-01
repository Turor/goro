package render

import (
	"strings"
	"testing"
)

func TestSpriteLightmapGlowShader(t *testing.T) {
	if !strings.Contains(lightingShaderWGSL, "return sprite_light(base, sprite_normal, world_pos, pixel, feet) + sprite_lightmap_glow(feet);") {
		t.Fatal("unbaked sprites do not add the lightmap glow")
	}
	glow := lightingShaderWGSL[strings.Index(lightingShaderWGSL, "fn sprite_lightmap_glow"):]
	glow = glow[:strings.Index(glow, "\n}\n")]
	if strings.Contains(glow, ".a") || strings.Contains(glow, "* base") {
		t.Fatal("sprite glow must add colour only")
	}
	for name, src := range map[string]string{"billboard": worldBillboardShaderWGSL, "array": worldBillboardArrayShaderWGSL} {
		if !strings.Contains(src, "out.feet = input.center;") {
			t.Fatalf("%s billboard shader does not pass the feet position", name)
		}
	}
}

func TestBillboardGlowMapOnlyInEnhanced(t *testing.T) {
	glow := NewImage(2, 2)
	f := &Frame{}
	f.SetMapLighting(SunLight{LightmapGlow: 0.3, GlowMap: glow}, nil, [16]float32{}, [16]float32{}, true)
	if billboardGlowMap(f) != glow {
		t.Fatal("Enhanced frame does not bind the glow map")
	}
	f.SetMapLighting(SunLight{LightmapGlow: 0.3, GlowMap: glow}, nil, [16]float32{}, [16]float32{}, false)
	if billboardGlowMap(f) != nil {
		t.Fatal("Classic frame binds the glow map")
	}
	f.SetMapLighting(SunLight{GlowMap: glow}, nil, [16]float32{}, [16]float32{}, true)
	if billboardGlowMap(f) != nil {
		t.Fatal("glow 0 still binds the glow map")
	}
}
