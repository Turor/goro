package render

import (
	"encoding/binary"
	"math"
	"sync"
	"time"
)

// Lighting uniform layout (bytes). The world and billboard shaders declare
// the same struct in lightingShaderWGSL.
//
//	0    sun_dir        xyz downward ray, w enhanced flag
//	16   sun_color      rgb, w ambient blue
//	32   screen_tile    framebuffer w/h, tiles x/y
//	48   shadow rows    ShadowCascadeCount x 4 vec4 (one matrix per cascade)
//	240  shadow_params  x light count, y bias, zw ambient red/green
//	256  shadow_cascade xyz texel width per cascade, w cascade count
//	272  debug          x tile heatmap flag, y lightmap glow strength, z unbaked (Korangar) sprites, w starlight night
//	288  lights         MaxPointLights x 2 vec4 (pos+range, color+intensity)
//
// Per-tile light lists are not in the uniform: they live in the light tile
// texture (gpu_light_tiles.go), filled by compute or by the CPU.
const (
	lightingShadowOffset  = 48
	lightingParamsOffset  = lightingShadowOffset + ShadowCascadeCount*64
	lightingCascadeOffset = lightingParamsOffset + 16
	lightingDebugOffset   = lightingCascadeOffset + 16
	lightingLightsOffset  = lightingDebugOffset + 16
	// LightingUniformBytes is the size of LightingUniforms. It stays under
	// 16 KiB, the smallest uniform block OpenGL ES must support.
	LightingUniformBytes = lightingLightsOffset + MaxPointLights*32
)

// LightingStats describes the last lighting upload and the CPU time the
// renderer spent recording the lighting-related passes of that frame.
type LightingStats struct {
	Uploaded      int
	TilesX        int
	TilesY        int
	TilePixels    int
	BusiestTile   int
	ShadowPass    bool
	UploadTime    time.Duration
	ShadowTime    time.Duration
	WorldTime     time.Duration
	Enhanced      bool
	DebugHeatmap  bool
	FrameSequence uint64
	// Frustum culling in the last frame: sun shadow casters drawn and
	// skipped, and per-mesh world draws skipped.
	ShadowCasters int
	ShadowCulled  int
	ShadowBatches int
	WorldCulled   int
	// GPULightCull is true when the compute pass built the tile lists.
	GPULightCull bool
}

var lightingStats struct {
	sync.Mutex
	value LightingStats
}

// LastLightingStats returns the stats of the most recently recorded frame.
func LastLightingStats() LightingStats {
	lightingStats.Lock()
	defer lightingStats.Unlock()
	return lightingStats.value
}

func updateLightingStats(update func(*LightingStats)) {
	lightingStats.Lock()
	update(&lightingStats.value)
	lightingStats.Unlock()
}

// EncodeLightingUniform packs the sun, the capped point-light set, and each
// tile's light list for the shader. enhanced false clears the sun enable flag
// so the shader keeps the lightmap term (or the unlit sprite). debug turns on
// the tile heatmap, which works with enhanced lighting on or off.
func EncodeLightingUniform(sun SunLight, points []PointLight, viewProj, shadowVP [16]float32, width, height int, enhanced, debug bool) []byte {
	frame := encodeLightingUniform(sun, points, viewProj, shadowVP, width, height, enhanced, debug, false)
	return frame.uniform
}

// EncodeLightTiles returns the CPU-binned tile lists in the light tile
// texture layout, for the same light selection EncodeLightingUniform uploads.
func EncodeLightTiles(points []PointLight, viewProj [16]float32, width, height int) []uint32 {
	frame := encodeLightingUniform(SunLight{}, points, viewProj, IdentityViewProjection(), width, height, true, false, true)
	return frame.tiles
}

// lightingFrame is one frame's lighting upload.
type lightingFrame struct {
	uniform  []byte
	selected []PointLight
	// tiles is the CPU tile-list texture data, nil when not binned on the CPU.
	tiles []uint32
	stats LightingStats
}

func encodeLightingUniform(sun SunLight, points []PointLight, viewProj, shadowVP [16]float32, width, height int, enhanced, debug, binTiles bool) lightingFrame {
	buf := make([]byte, LightingUniformBytes)
	selected := points
	if len(selected) > MaxPointLights {
		selected = SelectPointLights(points, MaxPointLights)
	}
	tilesX, tilesY, tilePixels := LightTileGrid(width, height)
	var tiles [][]int
	if binTiles {
		tiles = AssignTileLights(selected, viewProj, tilesX, tilesY)
	}
	enabled := float32(0)
	if enhanced {
		enabled = 1
	}
	putF32(buf, 0, sun.Direction[0])
	putF32(buf, 4, sun.Direction[1])
	putF32(buf, 8, sun.Direction[2])
	putF32(buf, 12, enabled)
	// Colours are uploaded linear, as Korangar does (components_linear);
	// the shader sums light in linear space (E2).
	putF32(buf, 16, srgbToLinear(sun.Color[0]))
	putF32(buf, 20, srgbToLinear(sun.Color[1]))
	putF32(buf, 24, srgbToLinear(sun.Color[2]))
	putF32(buf, 28, srgbToLinear(sun.Ambient[2]))
	screenW, screenH := float32(width), float32(height)
	if screenW < 1 {
		screenW = 1
	}
	if screenH < 1 {
		screenH = 1
	}
	putF32(buf, 32, screenW)
	putF32(buf, 36, screenH)
	putF32(buf, 40, float32(tilesX))
	putF32(buf, 44, float32(tilesY))
	for i, value := range shadowVP {
		putF32(buf, lightingShadowOffset+i*4, value)
	}
	putF32(buf, lightingParamsOffset, float32(len(selected)))
	putF32(buf, lightingParamsOffset+4, shadowCascadeBias)
	putF32(buf, lightingParamsOffset+8, srgbToLinear(sun.Ambient[0]))
	putF32(buf, lightingParamsOffset+12, srgbToLinear(sun.Ambient[1]))
	if debug {
		putF32(buf, lightingDebugOffset, 1)
	}
	putF32(buf, lightingDebugOffset+4, sun.LightmapGlow)
	if sun.Unbaked {
		putF32(buf, lightingDebugOffset+8, 1)
	}
	if sun.Starlight {
		putF32(buf, lightingDebugOffset+12, 1)
	}
	for i, light := range selected {
		base := lightingLightsOffset + i*32
		putF32(buf, base, light.Position[0])
		putF32(buf, base+4, light.Position[1])
		putF32(buf, base+8, light.Position[2])
		putF32(buf, base+12, light.Range)
		putF32(buf, base+16, srgbToLinear(light.Color[0]))
		putF32(buf, base+20, srgbToLinear(light.Color[1]))
		putF32(buf, base+24, srgbToLinear(light.Color[2]))
		putF32(buf, base+28, light.Intensity)
	}
	busiest := 0
	for _, list := range tiles {
		count := len(list)
		if count > MaxLightsPerTile {
			count = MaxLightsPerTile
		}
		if count > busiest {
			busiest = count
		}
	}
	var packed []uint32
	if binTiles {
		packed = packLightTiles(tiles, tilesX, tilesY)
	}
	return lightingFrame{uniform: buf, selected: selected, tiles: packed, stats: LightingStats{
		Uploaded:     len(selected),
		TilesX:       tilesX,
		TilesY:       tilesY,
		TilePixels:   tilePixels,
		BusiestTile:  busiest,
		Enhanced:     enhanced,
		DebugHeatmap: debug,
	}}
}

// putShadowCascades writes the cascade matrices and texel sizes into an
// encoded lighting uniform and turns the sun shadow on (cascade count).
func putShadowCascades(buf []byte, c ShadowCascades) {
	if len(buf) < LightingUniformBytes {
		return
	}
	for i, m := range c.ViewProj {
		for j, value := range m {
			putF32(buf, lightingShadowOffset+i*64+j*4, value)
		}
		putF32(buf, lightingCascadeOffset+i*4, c.TexelWorld[i])
	}
	putF32(buf, lightingCascadeOffset+12, float32(c.ActiveCount()))
}

// srgbToLinear decodes one sRGB channel (0-1) to linear light.
func srgbToLinear(v float32) float32 {
	if v <= 0 {
		return 0
	}
	if v <= 0.04045 {
		return v / 12.92
	}
	return float32(math.Pow((float64(v)+0.055)/1.055, 2.4))
}

func putF32(buf []byte, offset int, value float32) {
	binary.LittleEndian.PutUint32(buf[offset:offset+4], binaryFloat32(value))
}

func putU32(buf []byte, offset int, value uint32) {
	binary.LittleEndian.PutUint32(buf[offset:offset+4], value)
}

func binaryFloat32(value float32) uint32 {
	return math.Float32bits(value)
}
