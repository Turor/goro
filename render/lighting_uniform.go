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
//	48   shadow rows    4 x vec4
//	112  shadow_params  x light count, y bias, zw ambient red/green
//	128  debug          x tile heatmap flag, y lights-per-tile scale
//	144  lights         MaxPointLights x 2 vec4 (pos+range, color+intensity)
//	2192 tile words     3 u32 per tile: count, then 8 one-byte light indices
const (
	lightingDebugOffset  = 128
	lightingLightsOffset = 144
	lightingTilesOffset  = lightingLightsOffset + MaxPointLights*32
	lightingTileWords    = 3
	// LightingUniformBytes is the size of LightingUniforms. It stays under
	// 16 KiB, the smallest uniform block OpenGL ES must support.
	LightingUniformBytes = lightingTilesOffset + MaxLightTiles*lightingTileWords*4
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
	buf, _ := encodeLightingUniform(sun, points, viewProj, shadowVP, width, height, enhanced, debug)
	return buf
}

func encodeLightingUniform(sun SunLight, points []PointLight, viewProj, shadowVP [16]float32, width, height int, enhanced, debug bool) ([]byte, LightingStats) {
	buf := make([]byte, LightingUniformBytes)
	selected := points
	if len(selected) > MaxPointLights {
		selected = SelectPointLights(points, MaxPointLights)
	}
	tilesX, tilesY, tilePixels := LightTileGrid(width, height)
	tiles := AssignTileLights(selected, viewProj, tilesX, tilesY)
	enabled := float32(0)
	if enhanced {
		enabled = 1
	}
	putF32(buf, 0, sun.Direction[0])
	putF32(buf, 4, sun.Direction[1])
	putF32(buf, 8, sun.Direction[2])
	putF32(buf, 12, enabled)
	putF32(buf, 16, sun.Color[0])
	putF32(buf, 20, sun.Color[1])
	putF32(buf, 24, sun.Color[2])
	putF32(buf, 28, sun.Ambient[2])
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
		putF32(buf, 48+i*4, value)
	}
	putF32(buf, 112, float32(len(selected)))
	putF32(buf, 116, ShadowBias)
	putF32(buf, 120, sun.Ambient[0])
	putF32(buf, 124, sun.Ambient[1])
	if debug {
		putF32(buf, lightingDebugOffset, 1)
	}
	putF32(buf, lightingDebugOffset+4, MaxLightsPerTile)
	for i, light := range selected {
		base := lightingLightsOffset + i*32
		putF32(buf, base, light.Position[0])
		putF32(buf, base+4, light.Position[1])
		putF32(buf, base+8, light.Position[2])
		putF32(buf, base+12, light.Range)
		putF32(buf, base+16, light.Color[0])
		putF32(buf, base+20, light.Color[1])
		putF32(buf, base+24, light.Color[2])
		putF32(buf, base+28, light.Intensity)
	}
	busiest := 0
	for tile, list := range tiles {
		count := len(list)
		if count > MaxLightsPerTile {
			count = MaxLightsPerTile
		}
		if count > busiest {
			busiest = count
		}
		word := lightingTilesOffset + tile*lightingTileWords*4
		putU32(buf, word, uint32(count))
		for slot := 0; slot < count; slot++ {
			buf[word+4+slot] = byte(list[slot])
		}
	}
	return buf, LightingStats{
		Uploaded:     len(selected),
		TilesX:       tilesX,
		TilesY:       tilesY,
		TilePixels:   tilePixels,
		BusiestTile:  busiest,
		Enhanced:     enhanced,
		DebugHeatmap: debug,
	}
}

// uniformTileCount reads tile's light count back from an encoded uniform.
func uniformTileCount(buf []byte, tile int) uint32 {
	offset := lightingTilesOffset + tile*lightingTileWords*4
	return binary.LittleEndian.Uint32(buf[offset : offset+4])
}

// uniformTileLight reads one light index of tile back from an encoded uniform.
func uniformTileLight(buf []byte, tile, slot int) int {
	return int(buf[lightingTilesOffset+tile*lightingTileWords*4+4+slot])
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
