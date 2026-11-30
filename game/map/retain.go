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
	Wave     render.WaterWaveParams
}

// WaterChunk is one retained water mesh plus the animation for this frame.
type WaterChunk struct {
	Vertices []render.Vertex3D
	Indices  []uint16
	Anim     WaterAnim
	Water    res.RSWWater
}

type waterRetainPart struct {
	water    res.RSWWater
	vertices []render.Vertex3D
	indices  []uint16
	mesh     *render.WorldMesh
}

type waterRetainCache struct {
	gnd            *res.GND
	x0, x1, y0, y1 int
	levelKey       float32
	enhanced       bool
	parts          []waterRetainPart
}

// BuildWaterChunks returns retained water for the visible cells. A later frame
// of the same map reuses the vertex payload and changes only WaterAnim.
func (m *System) BuildWaterChunks(gnd *res.GND, rsw *res.RSW, projection scene.Projection, now time.Time, screenW, screenH int) []WaterChunk {
	return m.buildWaterChunks(gnd, rsw, projection, now, screenW, screenH, false)
}

func (m *System) buildWaterChunks(gnd *res.GND, rsw *res.RSW, projection scene.Projection, now time.Time, screenW, screenH int, enhanced bool) []WaterChunk {
	if m == nil {
		return nil
	}
	if !m.prepareWaterRetain(gnd, rsw, projection, screenW, screenH, enhanced) {
		return nil
	}
	chunks := make([]WaterChunk, 0, len(m.waterRetain.parts))
	for _, part := range m.waterRetain.parts {
		if len(part.vertices) == 0 {
			continue
		}
		chunks = append(chunks, WaterChunk{
			Vertices: part.vertices,
			Indices:  part.indices,
			Anim:     waterAnimFor(part.water, now, enhanced),
			Water:    part.water,
		})
	}
	if len(chunks) == 0 {
		return nil
	}
	return chunks
}

func waterAnimFor(water res.RSWWater, now time.Time, enhanced bool) WaterAnim {
	anim := WaterAnim{Frame: waterFrameForTime(water, now), UVOffset: waterOffsetForTime(water, now)}
	if enhanced {
		anim.Wave = WaterWaveUniforms(water, now)
	}
	return anim
}

func (m *System) prepareWaterRetain(gnd *res.GND, rsw *res.RSW, projection scene.Projection, screenW, screenH int, enhanced bool) bool {
	planes := mapWaterPlanes(gnd, rsw)
	if len(planes) == 0 || gnd == nil {
		return false
	}
	x0, x1, y0, y1, ok := gndDrawBoundsWithMargin(gnd, projection, screenW, screenH, 4)
	if !ok {
		return false
	}
	levelKey := planes[0].water.Level
	if len(planes) > 1 {
		levelKey = planes[0].water.Level + float32(len(planes)) + planes[len(planes)-1].water.Level
	}
	cache := m.waterRetain
	if cache == nil || cache.gnd != gnd || cache.x0 != x0 || cache.x1 != x1 || cache.y0 != y0 || cache.y1 != y1 || cache.levelKey != levelKey || cache.enhanced != enhanced {
		cache = m.buildWaterCache(gnd, planes, x0, x1, y0, y1, rsw, enhanced)
		m.waterRetain = cache
	}
	if cache == nil || len(cache.parts) == 0 {
		return false
	}
	for _, part := range cache.parts {
		if len(part.vertices) > 0 {
			return true
		}
	}
	return false
}

func (m *System) buildWaterCache(gnd *res.GND, planes []waterPlane, x0, x1, y0, y1 int, rsw *res.RSW, enhanced bool) *waterRetainCache {
	cache := &waterRetainCache{
		gnd:      gnd,
		x0:       x0,
		x1:       x1,
		y0:       y0,
		y1:       y1,
		enhanced: enhanced,
	}
	if len(planes) > 0 {
		cache.levelKey = planes[0].water.Level
		if len(planes) > 1 {
			cache.levelKey = planes[0].water.Level + float32(len(planes)) + planes[len(planes)-1].water.Level
		}
	}
	for _, plane := range planes {
		part := buildWaterPart(gnd, plane, x0, x1, y0, y1, rsw, enhanced)
		if part == nil {
			continue
		}
		cache.parts = append(cache.parts, *part)
	}
	return cache
}

func buildWaterPart(gnd *res.GND, plane waterPlane, x0, x1, y0, y1 int, rsw *res.RSW, enhanced bool) *waterRetainPart {
	tint := waterTint(plane.water, rsw, enhanced)
	drawWater := plane.water
	if enhanced {
		// Shader waves start from a flat plane at water.Level.
		drawWater.WaveHeight = 0
	}
	px0, px1, py0, py1 := x0, x1, y0, y1
	if plane.x1 >= plane.x0 {
		if px0 < plane.x0 {
			px0 = plane.x0
		}
		if px1 > plane.x1 {
			px1 = plane.x1
		}
		if py0 < plane.y0 {
			py0 = plane.y0
		}
		if py1 > plane.y1 {
			py1 = plane.y1
		}
		if px1 < px0 || py1 < py0 {
			return nil
		}
	}
	var vertices []render.Vertex3D
	var indices []uint16
	for y := py0; y <= py1; y++ {
		for x := px0; x <= px1; x++ {
			if !plane.covers(x, y) {
				continue
			}
			cell, ok := gnd.Cell(x, y)
			if !ok || cell.Top < 0 {
				continue
			}
			if !waterVisibleForCell(cell, plane.water) {
				continue
			}
			// Offset 0 keeps the wave phase out of the vertex buffer.
			draw, ok := newGNDWaterDraw(x, y, cell, drawWater, tint, 0)
			if !ok {
				continue
			}
			base := uint16(len(vertices))
			uvs := draw.uvs
			if enhanced {
				uvs = waterUVsRepeat(x, y, WaterTextureRepeat(plane.water.Type))
			}
			for i, vert := range draw.verts {
				vertices = append(vertices, waterRetainVertex(vert, uvs[i], tint))
			}
			for _, index := range draw.indices {
				indices = append(indices, base+index)
			}
		}
	}
	if len(vertices) == 0 {
		return nil
	}
	return &waterRetainPart{
		water:    plane.water,
		vertices: vertices,
		indices:  indices,
	}
}

func waterUVsRepeat(x, y int, repeat float32) [4]scene.UV {
	if repeat < 1 {
		repeat = 4
	}
	scale := 1 / repeat
	baseU := float32(x) * scale
	baseV := float32(y) * scale
	return [4]scene.UV{
		{U: baseU, V: baseV},
		{U: baseU + scale, V: baseV},
		{U: baseU + scale, V: baseV + scale},
		{U: baseU, V: baseV + scale},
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
