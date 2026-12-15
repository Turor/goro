package maps

import (
	"image"
	"image/color"
	"math"

	"github.com/kivutar/goro/game/scene"
	"github.com/kivutar/goro/render"
	worldstate "github.com/kivutar/goro/world"
)

// The ground marker replaces the whole-cell highlight on servers that move and
// target in 1/256 cell. A highlighted cell implies the click lands anywhere in
// it; the marker shows the exact point that will be sent.
const (
	// GroundMarkerRadius is the half-size, in cells, of the quad the marker is
	// drawn on. It is small enough that two neighbouring cells can each hold one.
	GroundMarkerRadius = 0.32
	// GroundMarkerHoverAlpha dims the marker that follows the mouse so the
	// destination marker, drawn at full strength, stays readable under it.
	GroundMarkerHoverAlpha = 0.8
	// GroundMarkerDestinationAlpha is the walk destination marker.
	GroundMarkerDestinationAlpha = 1.0

	// groundMarkerMaxRise bounds how far a marker vertex may sit above or below
	// the point it marks. Across a cliff edge the terrain jumps by far more
	// than the marker is wide, and following it would stretch the marker into
	// a streak; past this rise it is held flat instead.
	groundMarkerMaxRise = 0.6

	groundMarkerSegments = 4
	groundMarkerTexSize  = 64
)

// GroundMarkerPoint converts a fixed-point (1/256 cell) coordinate pair to the
// cell units the renderer uses.
func GroundMarkerPoint(fx, fy int32) (float64, float64) {
	return float64(fx) / 256, float64(fy) / 256
}

// DrawGroundMarker draws the marker centred on the ground point px, pz (cell
// units) at the given opacity. The quad is tessellated and each vertex sits on
// the terrain, so the marker follows slopes instead of floating or sinking.
func (m *System) DrawGroundMarker(screen *render.Frame, world *worldstate.World, projection scene.Projection, px, pz, alpha float64) {
	if world == nil || alpha <= 0 || !scene.IsFinite(px) || !scene.IsFinite(pz) {
		return
	}
	verts := groundMarkerVerts(world, px, pz)
	centre := projection.Project(px, pz, scene.TerrainHeightAtRenderPoint(world, px, pz))
	if !scene.IsFinite(float64(centre.X)) || !scene.IsFinite(float64(centre.Y)) ||
		float64(centre.X) < -64 || float64(centre.Y) < -64 ||
		float64(centre.X) > float64(screen.Bounds().Dx())+64 || float64(centre.Y) > float64(screen.Bounds().Dy())+64 {
		return
	}
	tint := color.RGBA{R: 255, G: 255, B: 255, A: uint8(math.Round(255 * math.Min(alpha, 1)))}
	n := groundMarkerSegments
	texture := m.groundMarkerTexture()
	bounds := texture.Bounds()
	w, h := float32(bounds.Dx()), float32(bounds.Dy())
	vertices := make([]render.Vertex3D, 0, len(verts))
	for i, v := range verts {
		u := float32(i%(n+1)) / float32(n)
		t := float32(i/(n+1)) / float32(n)
		vertices = append(vertices, scene.TexturedSurfaceVertex3D(v, scene.UV{U: u, V: t}, tint, w, h))
	}
	options := scene.TriangleDrawOptions(render.FilterLinear, render.AddressClampToZero)
	options.DepthBias = TileCursorDepthBias
	screen.DrawTriangles3DOwned(vertices, groundMarkerIndices(), texture, options)
}

// groundMarkerVerts lays an (n+1)x(n+1) grid of vertices over the marker quad,
// row by row, each lifted to the terrain height under it (within
// groundMarkerMaxRise of the height at the marked point).
func groundMarkerVerts(world *worldstate.World, px, pz float64) []scene.Point3 {
	n := groundMarkerSegments
	centre := scene.TerrainHeightAtRenderPoint(world, px, pz)
	verts := make([]scene.Point3, 0, (n+1)*(n+1))
	for row := 0; row <= n; row++ {
		z := pz - GroundMarkerRadius + 2*GroundMarkerRadius*float64(row)/float64(n)
		for col := 0; col <= n; col++ {
			x := px - GroundMarkerRadius + 2*GroundMarkerRadius*float64(col)/float64(n)
			y := math.Max(centre-groundMarkerMaxRise, math.Min(centre+groundMarkerMaxRise, scene.TerrainHeightAtRenderPoint(world, x, z)))
			verts = append(verts, scene.Point3{X: x, Y: y, Z: z})
		}
	}
	return verts
}

func groundMarkerIndices() []uint16 {
	n := groundMarkerSegments
	indices := make([]uint16, 0, n*n*6)
	for row := 0; row < n; row++ {
		for col := 0; col < n; col++ {
			a := uint16(row*(n+1) + col)
			b := a + 1
			c := a + uint16(n+1)
			d := c + 1
			// The same winding as scene.QuadIndices012213.
			indices = append(indices, a, b, c, c, b, d)
		}
	}
	return indices
}

func (m *System) groundMarkerTexture() *render.Image {
	if m.groundMarker == nil {
		m.groundMarker = render.NewImageFromImage(groundMarkerImage())
	}
	return m.groundMarker
}

// groundMarkerImage is a thin ring around a dot in the tile cursor's green,
// with a dark keyline on both sides so it reads on bright and dark ground.
func groundMarkerImage() *image.NRGBA {
	const size = groundMarkerTexSize
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	centre := float64(size-1) / 2
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			r := math.Hypot(float64(x)-centre, float64(y)-centre)
			ink := groundMarkerBand(r, 19, 23) // ring
			if dot := groundMarkerBand(r, 0, 5); dot > ink {
				ink = dot
			}
			keyline := math.Max(groundMarkerBand(r, 16, 26), groundMarkerBand(r, 0, 7.5)) * 0.55
			alpha := ink + (1-ink)*keyline
			if alpha <= 0 {
				continue
			}
			// Keyline is black, ink is green; blend by their share of the alpha.
			share := ink / alpha
			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Round(50 * share)),
				G: uint8(math.Round(240 * share)),
				B: uint8(math.Round(160 * share)),
				A: uint8(math.Round(255 * alpha)),
			})
		}
	}
	return img
}

// groundMarkerBand is 1 for radii in [lo, hi], fading to 0 over one pixel at
// each edge.
func groundMarkerBand(r, lo, hi float64) float64 {
	return clamp01(r-lo+0.5) * clamp01(hi-r+0.5)
}
