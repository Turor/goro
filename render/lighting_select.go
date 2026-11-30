package render

import (
	"math"
	"sort"
)

const (
	// LightTilePixels is the target edge of one light tile in framebuffer
	// pixels (Korangar's TILE_SIZE).
	LightTilePixels = 16
	// MaxLightTiles caps the tile grid. Tile lists live in a texture
	// (lightTileTexels texels per tile across), so the grid also keeps its
	// width under the 8192-texel 2D texture minimum.
	MaxLightTiles            = 1 << 16
	maxLightTileTextureWidth = 8192
)

// LightTileGrid returns the light tile grid for a framebuffer. Tiles start at
// LightTilePixels square and grow until the grid fits MaxLightTiles.
func LightTileGrid(width, height int) (tilesX, tilesY, tilePixels int) {
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	tilePixels = LightTilePixels
	for {
		tilesX = (width + tilePixels - 1) / tilePixels
		tilesY = (height + tilePixels - 1) / tilePixels
		if tilesX*tilesY <= MaxLightTiles && tilesX*lightTileTexels <= maxLightTileTextureWidth {
			return tilesX, tilesY, tilePixels
		}
		tilePixels += LightTilePixels / 2
	}
}

// lightClipRadius is the conservative clip-space radius of a world sphere on
// each screen axis: the range times the largest world-to-clip scale of that axis.
func lightClipRadius(viewProj [16]float32, worldRange float32) (rx, ry float32) {
	ax := float32(math.Sqrt(float64(viewProj[0]*viewProj[0] + viewProj[4]*viewProj[4] + viewProj[8]*viewProj[8])))
	ay := float32(math.Sqrt(float64(viewProj[1]*viewProj[1] + viewProj[5]*viewProj[5] + viewProj[9]*viewProj[9])))
	return worldRange * ax, worldRange * ay
}

// VisiblePointLight is a light that reaches the view, with its NDC centre.
type VisiblePointLight struct {
	Light  PointLight
	NDCX   float32
	NDCY   float32
	Radius float32 // NDC radius on the wider axis
	Score  float32
}

// SelectVisiblePointLights keeps at most cap lights whose range sphere reaches
// the screen. Lights rank by projected size times brightness, so a lamp beside
// the player beats a bigger one at the far edge of the view and a light behind
// the camera never takes a slot.
func SelectVisiblePointLights(lights []PointLight, viewProj [16]float32, cap int) []VisiblePointLight {
	if cap <= 0 || len(lights) == 0 {
		return nil
	}
	ranked := make([]VisiblePointLight, 0, len(lights))
	for _, light := range lights {
		if light.Range <= 0 || light.Intensity <= 0 {
			continue
		}
		ndcX, ndcY, clipW, ok := projectClip(viewProj, light.Position)
		if !ok {
			continue
		}
		rx, ry := lightClipRadius(viewProj, light.Range)
		rx /= clipW
		ry /= clipW
		if ndcX+rx < -1 || ndcX-rx > 1 || ndcY+ry < -1 || ndcY-ry > 1 {
			continue
		}
		radius := rx
		if ry > radius {
			radius = ry
		}
		luminance := 0.2126*light.Color[0] + 0.7152*light.Color[1] + 0.0722*light.Color[2]
		ranked = append(ranked, VisiblePointLight{
			Light:  light,
			NDCX:   ndcX,
			NDCY:   ndcY,
			Radius: radius,
			Score:  radius * luminance * light.Intensity,
		})
	}
	sort.SliceStable(ranked, func(i, j int) bool { return ranked[i].Score > ranked[j].Score })
	if len(ranked) > cap {
		ranked = ranked[:cap]
	}
	return ranked
}

// VisibleLights returns the plain light list of a selection.
func VisibleLights(selected []VisiblePointLight) []PointLight {
	out := make([]PointLight, len(selected))
	for i, item := range selected {
		out[i] = item.Light
	}
	return out
}
