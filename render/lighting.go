package render

import "math"

const (
	// MaxPointLights is how many on-screen point lights one frame uploads.
	MaxPointLights = 64
	// LightTileCount is the default tile grid along each axis when no
	// framebuffer size is known. Frames use LightTileGrid.
	LightTileCount = 16
	// MaxLightsPerTile is how many lights one tile's shade loop may see.
	// Tiles are 16 px (E3), so a tile rarely reaches it.
	MaxLightsPerTile = 32
	// ShadowBias is added to the shadow-map depth before the occlusion test.
	ShadowBias float32 = 0.002
	// ShadowDarken is the previous occluded-sun scale. Enhanced shading now
	// drops the sun term in shadow and keeps the ambient term.
	ShadowDarken float32 = 0.45
)

// PointLight is one map point light in world space.
type PointLight struct {
	Position  [3]float32
	Color     [3]float32
	Range     float32
	Intensity float32
}

// SunLight is the map sun. Direction is the downward ray, not the direction
// toward the sun. Ambient is packed into the lighting uniform and used only
// when enhanced shading replaces the baked lightmap.
type SunLight struct {
	Direction [3]float32
	Color     [3]float32
	Ambient   [3]float32
	// Unbaked is the Korangar lighting model: sprites are lit as upright
	// cylinders, receive the sun shadow, and do not cast into it.
	Unbaked bool
	// Starlight grades the lit colour for the stylised night (cool,
	// lifted shadows, gently desaturated).
	Starlight bool
	// LightmapGlow adds the GND lightmap colour (Classic's baked lamp glow,
	// colour only; the baked shadow alpha stays unused) to Enhanced ground
	// at this strength. 0 leaves the Korangar model as is.
	LightmapGlow float32
	// GlowMap is one texel per GND cell holding the cell's mean lightmap
	// colour. Enhanced sprites add LightmapGlow of it, sampled at their
	// feet, so actors pick up the lamp colour they stand in.
	GlowMap *Image
}

// SelectPointLights keeps at most cap of the strongest lights.
// Strength is sqrt(range) * intensity, matching a bounded enhanced-light set.
func SelectPointLights(lights []PointLight, cap int) []PointLight {
	if cap <= 0 || len(lights) == 0 {
		return nil
	}
	type scored struct {
		light PointLight
		score float32
		index int
	}
	ranked := make([]scored, 0, len(lights))
	for i, light := range lights {
		if light.Range <= 0 || light.Intensity <= 0 {
			continue
		}
		ranked = append(ranked, scored{
			light: light,
			score: float32(math.Sqrt(float64(light.Range))) * light.Intensity,
			index: i,
		})
	}
	for i := 1; i < len(ranked); i++ {
		item := ranked[i]
		j := i
		for j > 0 && (ranked[j-1].score < item.score || (ranked[j-1].score == item.score && ranked[j-1].index > item.index)) {
			ranked[j] = ranked[j-1]
			j--
		}
		ranked[j] = item
	}
	if len(ranked) > cap {
		ranked = ranked[:cap]
	}
	out := make([]PointLight, len(ranked))
	for i, item := range ranked {
		out[i] = item.light
	}
	return out
}

// ShaderFramebufferTile is the tile tile_point_term reads for a framebuffer
// pixel. The origin is the top-left, matching pixel.y / screen.y in the
// shader: pixel (0, 0) is tile (0, 0). NDC y +1 is that top row, and NDC y -1
// is the last row.
func ShaderFramebufferTile(pixelX, pixelY, screenW, screenH float32, tilesX, tilesY int) (int, int) {
	return shaderTileAxis(pixelX, screenW, tilesX), shaderTileAxis(pixelY, screenH, tilesY)
}

func shaderTileAxis(pixel, screen float32, tiles int) int {
	if tiles < 1 {
		tiles = 1
	}
	if screen < 1 {
		screen = 1
	}
	idx := int(pixel / screen * float32(tiles))
	if idx < 0 {
		idx = 0
	}
	if idx >= tiles {
		idx = tiles - 1
	}
	return idx
}

// AssignTileLights bins lights into a tilesX by tilesY grid. A light is absent
// from a tile its screen-space sphere misses. The returned lists are light
// indices into lights. Rows match ShaderFramebufferTile, so row 0 is the top
// of the framebuffer.
func AssignTileLights(lights []PointLight, viewProj [16]float32, tilesX, tilesY int) [][]int {
	if tilesX < 1 {
		tilesX = LightTileCount
	}
	if tilesY < 1 {
		tilesY = LightTileCount
	}
	tiles := make([][]int, tilesX*tilesY)
	for lightIndex, light := range lights {
		ndcX, ndcY, clipW, ok := projectClip(viewProj, light.Position)
		if !ok {
			continue
		}
		radiusX, radiusY := lightClipRadius(viewProj, light.Range)
		radiusX /= clipW
		radiusY /= clipW
		minX, maxX, okX := ndcSpanTiles(ndcX, radiusX, tilesX, false)
		minY, maxY, okY := ndcSpanTiles(ndcY, radiusY, tilesY, true)
		if !okX || !okY {
			continue
		}
		for y := minY; y <= maxY; y++ {
			for x := minX; x <= maxX; x++ {
				slot := y*tilesX + x
				if len(tiles[slot]) >= MaxLightsPerTile {
					continue
				}
				tiles[slot] = append(tiles[slot], lightIndex)
			}
		}
	}
	return tiles
}

// ndcSpanTiles maps a light's NDC extent onto shader tile indexes. yFromTop
// uses the framebuffer convention: NDC +1 is tile 0 and NDC -1 is the last tile.
func ndcSpanTiles(ndc, radius float32, tiles int, yFromTop bool) (int, int, bool) {
	lo := ndc - radius
	hi := ndc + radius
	if hi < -1 || lo > 1 {
		return 0, 0, false
	}
	screen := float32(tiles)
	var p0, p1 float32
	if yFromTop {
		p0 = (1 - hi) * 0.5 * screen
		p1 = (1 - lo) * 0.5 * screen
	} else {
		p0 = (lo + 1) * 0.5 * screen
		p1 = (hi + 1) * 0.5 * screen
	}
	a := shaderTileAxis(p0, screen, tiles)
	b := shaderTileAxis(p1, screen, tiles)
	if a > b {
		a, b = b, a
	}
	return a, b, true
}

func projectClip(viewProj [16]float32, p [3]float32) (ndcX, ndcY, clipW float32, ok bool) {
	clipX := viewProj[0]*p[0] + viewProj[4]*p[1] + viewProj[8]*p[2] + viewProj[12]
	clipY := viewProj[1]*p[0] + viewProj[5]*p[1] + viewProj[9]*p[2] + viewProj[13]
	clipW = viewProj[3]*p[0] + viewProj[7]*p[1] + viewProj[11]*p[2] + viewProj[15]
	if clipW <= 0.0001 || math.IsNaN(float64(clipW)) || math.IsInf(float64(clipW), 0) {
		return 0, 0, clipW, false
	}
	return clipX / clipW, clipY / clipW, clipW, true
}

// ShadowOccludes reports whether a receiver is past the shadow map depth.
func ShadowOccludes(receiverLightDepth, mapDepth, bias float32) bool {
	if bias <= 0 || math.IsNaN(float64(bias)) {
		bias = ShadowBias
	}
	return receiverLightDepth > mapDepth+bias
}

// Shade returns the lightmap term when enhanced is off. Enhanced on ignores
// the lightmap and returns base * saturate(ambient + sun·N·visibility + points).
// sun.Direction is the downward ray, so N·L faces the opposite way. Occlusion
// drops the sun term and leaves ambient. Ground vertices are still premultiplied
// by the map ground scale, so this multiply can darken them; it cannot exceed base.
func Shade(base [3]float32, lightmap [4]float32, normal [3]float32, sun SunLight, points []PointLight, worldPos [3]float32, occluded, enhanced bool) [3]float32 {
	if !enhanced {
		return lightmapTerm(base, lightmap)
	}
	n := normalize3(normal)
	sunDir := normalize3(sun.Direction)
	ndotl := dot3(n, scale3(sunDir, -1))
	if ndotl < 0 {
		ndotl = 0
	}
	visibility := float32(1)
	if occluded {
		visibility = 0
	}
	sum := add3(sun.Ambient, scale3(sun.Color, ndotl*visibility))
	for _, light := range points {
		sum = add3(sum, pointContribution(light, worldPos, n))
	}
	return mul3(base, saturate3(sum))
}

func lightmapTerm(base [3]float32, lightmap [4]float32) [3]float32 {
	return [3]float32{
		base[0]*lightmap[3] + clamp01(lightmap[0]),
		base[1]*lightmap[3] + clamp01(lightmap[1]),
		base[2]*lightmap[3] + clamp01(lightmap[2]),
	}
}

func pointContribution(light PointLight, worldPos, normal [3]float32) [3]float32 {
	if light.Range <= 0 || light.Intensity <= 0 {
		return [3]float32{}
	}
	toLight := sub3(light.Position, worldPos)
	dist := float32(math.Sqrt(float64(dot3(toLight, toLight))))
	if dist >= light.Range {
		return [3]float32{}
	}
	atten := 1 - dist/light.Range
	atten *= atten
	ndotl := dot3(normalize3(normal), normalize3(toLight))
	if ndotl < 0 {
		ndotl = 0
	}
	return scale3(light.Color, light.Intensity*atten*ndotl)
}

// SpritePointGain matches SPRITE_POINT_GAIN in the lighting shader: it
// scales the map-light intensity down so a painted sprite under a lamp is
// visibly warmer without washing out.
const SpritePointGain = float32(0.055)

// SpritePointTerm is the Enhanced sprite point-light contribution, matching
// sprite_point_term in the lighting shader: half-Lambert wrap plus an
// upward lobe so overhead street lamps still light a horizontal cylinder.
func SpritePointTerm(light PointLight, worldPos, normal [3]float32) [3]float32 {
	if light.Range <= 0 || light.Intensity <= 0 {
		return [3]float32{}
	}
	toLight := sub3(light.Position, worldPos)
	d2 := dot3(toLight, toLight)
	r2 := light.Range * light.Range
	if d2 >= r2 || d2 <= 1e-12 {
		return [3]float32{}
	}
	atten := 1 - d2/r2
	if atten < 0 {
		atten = 0
	}
	dir := normalize3(toLight)
	unit := normalize3(normal)
	wrap := float32(0.5) + 0.5*max32(dot3(unit, dir), 0)
	overhead := max32(dir[1], 0)
	lobe := wrap + (1-wrap)*overhead*0.7
	return scale3(light.Color, light.Intensity*atten*atten*lobe*SpritePointGain)
}

func max32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

func clamp01(v float32) float32 {
	if v < 0 || math.IsNaN(float64(v)) {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func dot3(a, b [3]float32) float32 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func scale3(v [3]float32, s float32) [3]float32 {
	return [3]float32{v[0] * s, v[1] * s, v[2] * s}
}

func add3(a, b [3]float32) [3]float32 {
	return [3]float32{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mul3(a, b [3]float32) [3]float32 {
	return [3]float32{a[0] * b[0], a[1] * b[1], a[2] * b[2]}
}

func saturate3(v [3]float32) [3]float32 {
	return [3]float32{clamp01(v[0]), clamp01(v[1]), clamp01(v[2])}
}

// LightFacingAxes is the shadow-sprite pixel basis. axisScale is the world
// length of one sprite pixel. sunRay is the stored downward ray. cameraRight
// is the visible sprite's right axis; the shadow right is flipped so it
// points to the same side. Without that, a sun in front of the camera
// mirrors the pose. A zero ray or scale returns zero axes so the shader can
// keep the stored camera basis. Up is negated shadow-camera up, because
// texture y=0 is a negative pixel and that pixel is the head.
func LightFacingAxes(axisScale float32, sunRay, cameraRight [3]float32) (right, up [3]float32) {
	if axisScale == 0 || math.IsNaN(float64(axisScale)) || math.IsInf(float64(axisScale), 0) {
		return [3]float32{}, [3]float32{}
	}
	ray := normalize3(sunRay)
	if ray == ([3]float32{}) {
		return [3]float32{}, [3]float32{}
	}
	worldUp := [3]float32{0, 1, 0}
	if math.Abs(float64(dot3(ray, worldUp))) > 0.95 {
		worldUp = [3]float32{0, 0, 1}
	}
	side := normalize3(cross3(worldUp, ray))
	if side == ([3]float32{}) {
		return [3]float32{}, [3]float32{}
	}
	lift := normalize3(cross3(ray, side))
	right = scale3(side, -axisScale)
	up = scale3(lift, -axisScale)
	if dot3(right, cameraRight) < 0 {
		right = scale3(right, -1)
	}
	return right, up
}

func normalize3(v [3]float32) [3]float32 {
	length := float32(math.Sqrt(float64(dot3(v, v))))
	if length <= 0.000001 || math.IsNaN(float64(length)) {
		return [3]float32{}
	}
	return scale3(v, 1/length)
}

// IdentityViewProjection projects world coordinates that are already clip coordinates.
func IdentityViewProjection() [16]float32 {
	return [16]float32{
		1, 0, 0, 0,
		0, 1, 0, 0,
		0, 0, 1, 0,
		0, 0, 0, 1,
	}
}

// DirectionalShadowMatrix is an orthographic light matrix centered on the
// receiver. Direction is the sun ray direction used by Shade.
func DirectionalShadowMatrix(center, direction [3]float32, extent float32) [16]float32 {
	if extent <= 1 {
		extent = 64
	}
	dir := normalize3(direction)
	if dir == ([3]float32{}) {
		dir = normalize3([3]float32{-0.5, -0.7, -0.5})
	}
	eye := add3(center, scale3(dir, -extent))
	up := [3]float32{0, 1, 0}
	if math.Abs(float64(dot3(dir, up))) > 0.95 {
		up = [3]float32{0, 0, 1}
	}
	view := lookAt(eye, center, up)
	projection := ortho(extent, 0.1, extent*2)
	return mulMat4(projection, view)
}

func lookAt(eye, target, up [3]float32) [16]float32 {
	forward := normalize3(sub3(target, eye))
	side := normalize3(cross3(forward, up))
	if side == ([3]float32{}) {
		side = [3]float32{1, 0, 0}
	}
	newUp := cross3(side, forward)
	return [16]float32{
		side[0], newUp[0], -forward[0], 0,
		side[1], newUp[1], -forward[1], 0,
		side[2], newUp[2], -forward[2], 0,
		-dot3(side, eye), -dot3(newUp, eye), dot3(forward, eye), 1,
	}
}

func ortho(extent, near, far float32) [16]float32 {
	if extent <= 0.001 {
		extent = 1
	}
	span := far - near
	if span <= 0.001 {
		span = 1
	}
	return [16]float32{
		1 / extent, 0, 0, 0,
		0, 1 / extent, 0, 0,
		0, 0, 1 / span, 0,
		0, 0, -near / span, 1,
	}
}

func mulMat4(a, b [16]float32) [16]float32 {
	var out [16]float32
	for col := 0; col < 4; col++ {
		for row := 0; row < 4; row++ {
			out[col*4+row] = a[row]*b[col*4] + a[4+row]*b[col*4+1] + a[8+row]*b[col*4+2] + a[12+row]*b[col*4+3]
		}
	}
	return out
}

func sub3(a, b [3]float32) [3]float32 {
	return [3]float32{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func cross3(a, b [3]float32) [3]float32 {
	return [3]float32{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

// SunViewYaw is the camera yaw, in degrees, of a scene camera looking along
// the horizontal part of the downward sun ray, with that camera's right axis
// (scene.Projection.CameraBasis: forward (-sin yaw, 0, cos yaw), right
// (cos yaw, 0, sin yaw)). Drawing an actor's sprite with this yaw gives the
// frame the sun sees, and that right axis is the shadow_sprite.wgsl side
// axis, cross(up, ray). ok is false for a zero ray or a sun within about 18
// degrees of straight up or down, where the shader picks another basis and
// the horizontal direction is meaningless.
func SunViewYaw(sunRay [3]float32) (yawDeg float64, right [3]float32, ok bool) {
	ray := normalize3(sunRay)
	if ray == ([3]float32{}) || math.Abs(float64(ray[1])) > 0.95 {
		return 0, [3]float32{}, false
	}
	h := normalize3([3]float32{ray[0], 0, ray[2]})
	if h == ([3]float32{}) {
		return 0, [3]float32{}, false
	}
	yawDeg = math.Atan2(-float64(h[0]), float64(h[2])) * 180 / math.Pi
	if yawDeg < 0 {
		yawDeg += 360
	}
	return yawDeg, [3]float32{h[2], 0, -h[0]}, true
}
