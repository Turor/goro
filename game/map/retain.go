package maps

import (
	"image/color"
	"time"

	"github.com/kivutar/goro/game/scene"
	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/res"
)

// WaterAnim is the per-frame water animation. Vertices stay fixed.
type WaterAnim struct {
	Frame    int
	UVOffset float64
}

// WaterChunk is one retained water mesh plus the animation for this frame.
type WaterChunk struct {
	Vertices []render.Vertex3D
	Indices  []uint16
	Anim     WaterAnim
}

type waterRetainCache struct {
	gnd            *res.GND
	x0, x1, y0, y1 int
	level          float32
	vertices       []render.Vertex3D
	indices        []uint16
	mesh           *render.WorldMesh
}

// BuildWaterChunks returns retained water for the visible cells. A later frame
// of the same map reuses the vertex payload and changes only WaterAnim.
func (m *System) BuildWaterChunks(gnd *res.GND, rsw *res.RSW, projection scene.Projection, now time.Time, screenW, screenH int) []WaterChunk {
	if m == nil {
		return nil
	}
	water, ok := mapWater(gnd, rsw)
	if !ok || gnd == nil {
		return nil
	}
	x0, x1, y0, y1, ok := gndDrawBoundsWithMargin(gnd, projection, screenW, screenH, 4)
	if !ok {
		return nil
	}
	anim := WaterAnim{Frame: waterFrameForTime(water, now), UVOffset: waterOffsetForTime(water, now)}
	cache := m.waterRetain
	if cache == nil || cache.gnd != gnd || cache.x0 != x0 || cache.x1 != x1 || cache.y0 != y0 || cache.y1 != y1 || cache.level != water.Level {
		cache = m.buildWaterCache(gnd, water, x0, x1, y0, y1, rsw)
		m.waterRetain = cache
	}
	if cache == nil || len(cache.vertices) == 0 {
		return nil
	}
	return []WaterChunk{{
		Vertices: cache.vertices,
		Indices:  cache.indices,
		Anim:     anim,
	}}
}

func (m *System) buildWaterCache(gnd *res.GND, water res.RSWWater, x0, x1, y0, y1 int, rsw *res.RSW) *waterRetainCache {
	tint := waterTint(water, rsw)
	var vertices []render.Vertex3D
	var indices []uint16
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			cell, ok := gnd.Cell(x, y)
			if !ok || cell.Top < 0 {
				continue
			}
			// Offset 0 keeps the wave phase out of the vertex buffer.
			draw, ok := newGNDWaterDraw(x, y, cell, water, tint, 0)
			if !ok {
				continue
			}
			base := uint16(len(vertices))
			uvs := draw.uvs
			for i, vert := range draw.verts {
				vertices = append(vertices, waterRetainVertex(vert, uvs[i], tint))
			}
			for _, index := range draw.indices {
				indices = append(indices, base+index)
			}
		}
	}
	if len(vertices) == 0 {
		return &waterRetainCache{gnd: gnd, x0: x0, x1: x1, y0: y0, y1: y1, level: water.Level}
	}
	return &waterRetainCache{
		gnd:      gnd,
		x0:       x0,
		x1:       x1,
		y0:       y0,
		y1:       y1,
		level:    water.Level,
		vertices: vertices,
		indices:  indices,
	}
}

func waterRetainVertex(vert scene.Point3, uv scene.UV, tint color.RGBA) render.Vertex3D {
	return render.Vertex3D{
		X:      float32(vert.X),
		Y:      float32(vert.Y),
		Z:      float32(vert.Z),
		SrcX:   uv.U,
		SrcY:   uv.V,
		ColorR: float32(tint.R) / 255,
		ColorG: float32(tint.G) / 255,
		ColorB: float32(tint.B) / 255,
		ColorA: float32(tint.A) / 255,
		DepthX: float32(vert.X),
		DepthY: float32(vert.Y),
		DepthZ: float32(vert.Z),
	}
}
