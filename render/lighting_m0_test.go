package render

import (
	"encoding/binary"
	"math"
	"strings"
	"testing"

	"github.com/gogpu/naga"
	"github.com/gogpu/naga/glsl"
)

func TestLightingUniformFitsGLESUniformBlock(t *testing.T) {
	// OpenGL ES 3.0 only promises 16 KiB per uniform block.
	if LightingUniformBytes > 16384 {
		t.Fatalf("lighting uniform is %d bytes, over the 16 KiB GLES minimum", LightingUniformBytes)
	}
	if !strings.Contains(lightingShaderWGSL, "lights: array<vec4<f32>, 128>") || MaxPointLights*2 != 128 {
		t.Fatal("WGSL light array does not hold MaxPointLights")
	}
	if !strings.Contains(lightingShaderWGSL, "@binding(7) var light_tiles: texture_2d<u32>") || !strings.Contains(lightingShaderWGSL, "LIGHT_TILE_TEXELS: u32 = 9u") || lightTileTexels != 9 {
		t.Fatal("WGSL light tile texture layout does not match lightTileTexels")
	}
	if !strings.Contains(lightingShaderWGSL, "MAX_LIGHTS_PER_TILE: u32 = 32u") || MaxLightsPerTile != 32 {
		t.Fatal("WGSL per-tile cap does not match MaxLightsPerTile")
	}
	if lightingLightsOffset%16 != 0 || LightingUniformBytes%16 != 0 {
		t.Fatalf("uniform arrays are misaligned: lights %d size %d", lightingLightsOffset, LightingUniformBytes)
	}
}

func TestLitShadersCompileToGLSLES300(t *testing.T) {
	for name, source := range map[string]string{
		"world":           worldShaderWGSL,
		"world-billboard": worldBillboardShaderWGSL,
		"billboard-array": worldBillboardArrayShaderWGSL,
	} {
		ast, err := naga.Parse(source)
		if err != nil {
			t.Fatalf("%s parse: %v", name, err)
		}
		module, err := naga.Lower(ast)
		if err != nil {
			t.Fatalf("%s lower: %v", name, err)
		}
		for _, entry := range []string{"vs_main", "fs_main"} {
			if _, _, err := glsl.Compile(module, glsl.Options{LangVersion: glsl.VersionES300, EntryPoint: entry}); err != nil {
				t.Fatalf("%s %s GLSL ES 3.0: %v", name, entry, err)
			}
		}
	}
}

func TestLightTileGridTracksResolution(t *testing.T) {
	cases := []struct{ w, h, tx, ty, px int }{
		{1024, 1024, 64, 64, 16},
		{1280, 720, 80, 45, 16},
		{1920, 1080, 120, 68, 16},
		{3840, 2160, 240, 135, 16},
		{7680, 4320, 320, 180, 24},
		{0, 0, 1, 1, 16},
	}
	for _, c := range cases {
		tx, ty, px := LightTileGrid(c.w, c.h)
		if tx != c.tx || ty != c.ty || px != c.px {
			t.Fatalf("%dx%d grid = %dx%d@%d, want %dx%d@%d", c.w, c.h, tx, ty, px, c.tx, c.ty, c.px)
		}
		if tx*ty > MaxLightTiles || tx*lightTileTexels > maxLightTileTextureWidth {
			t.Fatalf("%dx%d grid has %d tiles", c.w, c.h, tx*ty)
		}
	}
}

func TestSelectVisiblePointLightsPrefersOnScreen(t *testing.T) {
	vp := IdentityViewProjection()
	white := [3]float32{1, 1, 1}
	lights := []PointLight{
		{Position: [3]float32{5, 0, 0}, Color: white, Range: 100, Intensity: 10}, // centre off screen, range reaches it
		{Position: [3]float32{30, 0, 0}, Color: white, Range: 2, Intensity: 10},  // off screen
		{Position: [3]float32{0, 0, 0}, Color: white, Range: 0.5, Intensity: 10}, // centre
		{Position: [3]float32{0.5, 0.5, 0}, Color: [3]float32{0.1, 0.1, 0.1}, Range: 0.5, Intensity: 10},
		{Position: [3]float32{0, 0, 0}, Color: white, Range: 0, Intensity: 10}, // no range
	}
	got := SelectVisiblePointLights(lights, vp, 64)
	if len(got) != 3 {
		t.Fatalf("selected %d lights, want 3: %+v", len(got), got)
	}
	for _, v := range got {
		if v.Light.Position[0] == 30 {
			t.Fatal("an off-screen light took a slot")
		}
	}
	if got[0].Light.Range != 100 || got[1].Light.Range != 0.5 || got[1].Light.Color != white {
		t.Fatalf("ranking is not size x brightness: %+v", got)
	}
	capped := SelectVisiblePointLights(lights, vp, 1)
	if len(capped) != 1 || capped[0].Light.Range != 100 {
		t.Fatalf("cap kept %+v", capped)
	}
}

func TestSelectVisiblePointLightsBeatsGlobalStrength(t *testing.T) {
	// 100 strong lights off screen and 8 weak ones on screen: the old global
	// strength pick kept none of the visible lamps.
	var lights []PointLight
	for i := 0; i < 100; i++ {
		lights = append(lights, PointLight{Position: [3]float32{50 + float32(i), 0, 0}, Color: [3]float32{1, 1, 1}, Range: 20, Intensity: 10})
	}
	for i := 0; i < 8; i++ {
		lights = append(lights, PointLight{Position: [3]float32{-0.8 + 0.2*float32(i), 0, 0}, Color: [3]float32{1, 0.8, 0.5}, Range: 0.3, Intensity: 10})
	}
	got := SelectVisiblePointLights(lights, IdentityViewProjection(), MaxPointLights)
	if len(got) != 8 {
		t.Fatalf("kept %d lights, want the 8 on screen", len(got))
	}
}

func TestEncodeLightingUniformPacksTilesAndDebug(t *testing.T) {
	light := PointLight{Position: [3]float32{0, 0, 0}, Color: [3]float32{0.5, 0.25, 1}, Range: 0.01, Intensity: 10}
	raw := EncodeLightingUniform(SunLight{}, []PointLight{light}, IdentityViewProjection(), IdentityViewProjection(), 1920, 1080, true, true)
	f := func(off int) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(raw[off:])) }
	if f(40) != 120 || f(44) != 68 {
		t.Fatalf("tile grid %vx%v, want 120x68", f(40), f(44))
	}
	if f(lightingDebugOffset) != 1 || f(lightingDebugOffset+4) != MaxLightsPerTile {
		t.Fatal("debug heatmap flag or scale not packed")
	}
	if f(lightingLightsOffset+12) != 0.01 || f(lightingLightsOffset+20) != srgbToLinear(0.25) || f(lightingLightsOffset+28) != 10 {
		t.Fatal("light record not packed at the lights offset")
	}
	tiles := EncodeLightTiles([]PointLight{light}, IdentityViewProjection(), 1920, 1080)
	col, row := ShaderFramebufferTile(960, 540, 1920, 1080, 120, 68)
	tile := row*120 + col
	if packedTileCount(tiles, tile) != 1 || packedTileLight(tiles, tile, 0) != 0 {
		t.Fatalf("centre tile %d does not carry light 0", tile)
	}
	if packedTileCount(tiles, 0) != 0 {
		t.Fatal("corner tile carries the centre light")
	}
	stats := encodeLightingUniform(SunLight{}, []PointLight{light}, IdentityViewProjection(), IdentityViewProjection(), 1920, 1080, false, false, true).stats
	if stats.Uploaded != 1 || stats.TilesX != 120 || stats.TilesY != 68 || stats.BusiestTile != 1 || stats.DebugHeatmap || stats.Enhanced {
		t.Fatalf("stats %+v", stats)
	}
	off := EncodeLightingUniform(SunLight{}, nil, IdentityViewProjection(), IdentityViewProjection(), 64, 64, false, false)
	if math.Float32frombits(binary.LittleEndian.Uint32(off[lightingDebugOffset:])) != 0 {
		t.Fatal("debug flag set while off")
	}
}

func TestEncodeLightingUniformCapsAtMaxPointLights(t *testing.T) {
	lights := make([]PointLight, MaxPointLights+20)
	for i := range lights {
		lights[i] = PointLight{Color: [3]float32{1, 1, 1}, Range: 0.01, Intensity: float32(i + 1)}
	}
	raw := EncodeLightingUniform(SunLight{}, lights, IdentityViewProjection(), IdentityViewProjection(), 640, 480, true, false)
	if got := math.Float32frombits(binary.LittleEndian.Uint32(raw[lightingParamsOffset:])); got != MaxPointLights {
		t.Fatalf("uploaded %v lights, cap %d", got, MaxPointLights)
	}
}

func TestLitShadersApplyDebugTint(t *testing.T) {
	for name, source := range map[string]string{"world": worldShaderWGSL, "billboard": worldBillboardShaderWGSL, "array": worldBillboardArrayShaderWGSL} {
		if !strings.Contains(source, "light_debug_tint(color.rgb, input.clip.xy)") {
			t.Fatalf("%s shader does not apply the light debug tint", name)
		}
	}
}
