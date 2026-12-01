package render

import "math"

// Sun shadow cascades (Korangar port E2). Korangar fits three SDSM partitions
// to last frame's depth (passes/directional_shadow, passes/sdsm). GoRO starts
// with fixed splits: three nested boxes centred on the player, each with its
// own 2048² depth map, sampled with a 3×3 PCF and a normal-offset bias.
const (
	// ShadowCascadeCount is the number of sun shadow maps.
	ShadowCascadeCount = 3
	// shadowCascadeSize is the width and height of each cascade's depth map.
	shadowCascadeSize = 2048
	// shadowDepthReach is how far toward the sun (scene units) a caster may
	// sit above the receiver centre and still be drawn into the map. The far
	// plane sits the same distance below it.
	shadowDepthReach float32 = 160
	// shadowCascadeBias is the depth bias (map depth units) on top of the
	// normal offset.
	shadowCascadeBias float32 = 0.0004
)

// ShadowCascadeExtents are each cascade's half width in scene units (one
// ground tile is two units).
var ShadowCascadeExtents = [ShadowCascadeCount]float32{10, 28, 64}

// ShadowCascades are this frame's sun shadow matrices. ViewProj maps world
// positions to clip space with z in [0, 1] (0 toward the sun), as the depth
// pass writes it. TexelWorld is one map texel's width in scene units.
type ShadowCascades struct {
	ViewProj   [ShadowCascadeCount][16]float32
	TexelWorld [ShadowCascadeCount]float32
	// Count is how many cascades to draw and sample this frame (0, 1, or 3).
	Count int
}

// DirectionalShadowCascades fits the cascades around center for a sun whose
// downward ray is direction.
func DirectionalShadowCascades(center, direction [3]float32) ShadowCascades {
	return DirectionalShadowCascadesFor(center, direction, ShadowQualityHigh)
}

// DirectionalShadowCascadesFor fits the cascades for a shadow quality:
// off returns a zero Count, low one mid-range map, high the three splits.
func DirectionalShadowCascadesFor(center, direction [3]float32, quality string) ShadowCascades {
	var out ShadowCascades
	n := ShadowCascadeCountFor(quality)
	out.Count = n
	if n <= 0 {
		return out
	}
	if n == 1 {
		out.ViewProj[0] = shadowCascadeMatrix(center, direction, ShadowLowExtent, shadowDepthReach, shadowCascadeSize)
		out.TexelWorld[0] = 2 * ShadowLowExtent / shadowCascadeSize
		return out
	}
	for i, extent := range ShadowCascadeExtents {
		out.ViewProj[i] = shadowCascadeMatrix(center, direction, extent, shadowDepthReach, shadowCascadeSize)
		out.TexelWorld[i] = 2 * extent / shadowCascadeSize
	}
	return out
}

// ActiveCount is how many cascades this set should draw and sample.
func (c ShadowCascades) ActiveCount() int {
	if c.Count < 0 {
		return 0
	}
	if c.Count == 0 {
		// Older callers left Count unset after filling all three maps.
		if c.TexelWorld[0] == 0 && c.ViewProj[0] == ([16]float32{}) {
			return 0
		}
		return ShadowCascadeCount
	}
	if c.Count > ShadowCascadeCount {
		return ShadowCascadeCount
	}
	return c.Count
}

// shadowCascadeMatrix is an orthographic sun matrix of half width extent
// around center, with depth 0 at reach toward the sun and 1 at reach beyond
// center. The projection is shifted so world texels stay fixed as center
// moves (texel snapping), which keeps shadow edges from shimmering.
func shadowCascadeMatrix(center, direction [3]float32, extent, reach float32, size int) [16]float32 {
	if extent <= 0.001 {
		extent = 1
	}
	if reach <= 0.001 {
		reach = 1
	}
	dir := normalize3(direction)
	if dir == ([3]float32{}) {
		dir = normalize3([3]float32{-0.5, -0.7, -0.5})
	}
	eye := add3(center, scale3(dir, -reach))
	up := [3]float32{0, 1, 0}
	if math.Abs(float64(dot3(dir, up))) > 0.95 {
		up = [3]float32{0, 0, 1}
	}
	view := lookAt(eye, center, up)
	// View z is minus the distance from eye along the ray.
	span := 2 * reach
	projection := [16]float32{
		1 / extent, 0, 0, 0,
		0, 1 / extent, 0, 0,
		0, 0, -1 / span, 0,
		0, 0, 0, 1,
	}
	m := mulMat4(projection, view)
	if size > 0 {
		half := float64(size) / 2
		for _, i := range []int{12, 13} {
			texels := float64(m[i]) * half
			m[i] += float32((math.Round(texels) - texels) / half)
		}
	}
	return m
}
