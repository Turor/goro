package maps

import (
	"fmt"
	"image/color"
	"time"

	"github.com/kivutar/goro/game/scene"
	"github.com/kivutar/goro/render"
)

// Light debug overlay sizes in screen pixels.
const (
	lightMarkerShaded = 7
	lightMarkerCulled = 3
	lightDebugTextX   = 8
	lightDebugTextY   = 96
	lightDebugLineGap = 14
)

// lightDebugRefresh is how often the stats text changes. Each distinct line
// is a cached text image, so the timings must not be redrawn every frame.
const lightDebugRefresh = 500 * time.Millisecond

// DrawLightDebug marks the map's point lights on screen and prints the light
// and pass-timing stats. Shaded lights are filled squares in the light's
// color; on-screen lights past the shader cap are small grey squares. The
// tile heatmap itself is drawn by the world shaders.
func (m *System) DrawLightDebug(screen *render.Frame, projection scene.Projection) {
	if m == nil || screen == nil {
		return
	}
	stats := m.lightStats
	for i, light := range stats.OnScreen {
		p := light.Light.Position
		point, ok := projection.ProjectPoint(float64(p[0]), float64(p[2]), float64(p[1]))
		if !ok {
			continue
		}
		size := float64(lightMarkerCulled)
		fill := color.RGBA{R: 140, G: 140, B: 140, A: 255}
		if i < stats.Shaded {
			size = lightMarkerShaded
			fill = color.RGBA{R: unitByte(light.Light.Color[0]), G: unitByte(light.Light.Color[1]), B: unitByte(light.Light.Color[2]), A: 255}
		}
		x, y := float64(point.X)-size/2, float64(point.Y)-size/2
		render.FillRect(screen, x-1, y-1, size+2, size+2, color.RGBA{A: 255})
		render.FillRect(screen, x, y, size, size, fill)
	}
	if now := time.Now(); m.lightDebugLines == nil || now.Sub(m.lightDebugAt) >= lightDebugRefresh {
		m.lightDebugLines = lightDebugText(stats, render.LastLightingStats())
		m.lightDebugAt = now
	}
	lines := m.lightDebugLines
	for i, line := range lines {
		y := lightDebugTextY + i*lightDebugLineGap
		render.DrawOutlinedTextAt(screen, line, lightDebugTextX, y, color.RGBA{R: 255, G: 255, B: 255, A: 255}, color.RGBA{A: 255})
	}
}

func lightDebugText(stats LightStats, rs render.LightingStats) []string {
	mode := "classic"
	if rs.Enhanced {
		mode = "enhanced"
	}
	tiles := fmt.Sprintf("tiles %dx%d @ %dpx, busiest tile %d/%d", rs.TilesX, rs.TilesY, rs.TilePixels, rs.BusiestTile, render.MaxLightsPerTile)
	if rs.GPULightCull {
		// The compute cull does not read its lists back, so there is no busiest count.
		tiles = fmt.Sprintf("tiles %dx%d @ %dpx, culled on the GPU (cap %d)", rs.TilesX, rs.TilesY, rs.TilePixels, render.MaxLightsPerTile)
	}
	return []string{
		fmt.Sprintf("lighting %s: map lights %d, on screen %d, shaded %d (cap %d)", mode, stats.MapLights, len(stats.OnScreen), stats.Shaded, render.MaxPointLights),
		tiles,
		fmt.Sprintf("cpu record: lighting %.2fms, shadow %.2fms, world %.2fms", ms(rs.UploadTime), ms(rs.ShadowTime), ms(rs.WorldTime)),
	}
}

func ms(d time.Duration) float64 {
	return d.Seconds() * 1000
}

func unitByte(v float32) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	return uint8(v*255 + 0.5)
}
