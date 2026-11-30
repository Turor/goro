package render

import (
	"github.com/gogpu/gputypes"
	"github.com/gogpu/wgpu"
)

// Shadow-caster batching (Korangar port, milestone E4).
//
// The sun shadow pass only needs positions, so every identity-model,
// depth-writing world mesh of the current submission is packed once into a
// position-only vertex buffer plus one index buffer. Each frame the per-mesh
// bounds are still culled against the shadow volume (E0), and runs of
// neighbouring visible meshes are merged into a single DrawIndexed. On an
// unchanged submission nothing is rebuilt or uploaded.
//
// The vertex positions and the shader maths are the same as the per-mesh path
// (identity model slot), so the depth map is bit-identical; only the number of
// draws changes. Posed meshes (non-identity model) keep the per-mesh path.

const shadowCasterVertexStride = 12 // vec3<f32>

type shadowCasterRange struct {
	mesh       *WorldMesh
	firstIndex uint32
	indexCount uint32
}

type shadowCasterBatch struct {
	submission  worldMeshSubmissionCache
	ranges      []shadowCasterRange
	posed       []*WorldMesh
	positions   []float32
	indices     []uint32
	vertexBuf   dynamicGPUBuffer
	indexBuf    dynamicGPUBuffer
	uploaded    bool
	uploadCount int
}

// shadowCasterPackable reports whether mesh can join the packed shadow buffer.
func shadowCasterPackable(mesh *WorldMesh) bool {
	return mesh != nil && mesh.modelIsIdentity() && len(mesh.vertices) > 0 && len(mesh.indices) > 0
}

// shadowCasterMesh mirrors the filter of the per-mesh shadow loop.
func shadowCasterMesh(mesh *WorldMesh) bool {
	return mesh != nil && mesh.options.DepthWrite
}

// rebuild packs the submission's shadow casters. It reports whether the GPU
// buffers need a new upload.
func (b *shadowCasterBatch) rebuild(commands []WorldMeshCommand) bool {
	if b.submission.matches(commands) {
		return false
	}
	b.submission.remember(commands)
	clear(b.ranges)
	b.ranges = b.ranges[:0]
	clear(b.posed)
	b.posed = b.posed[:0]
	b.positions = b.positions[:0]
	b.indices = b.indices[:0]
	for _, cmd := range commands {
		mesh := cmd.Mesh
		if !shadowCasterMesh(mesh) {
			continue
		}
		if !shadowCasterPackable(mesh) {
			b.posed = append(b.posed, mesh)
			continue
		}
		base := uint32(len(b.positions) / 3)
		for _, v := range mesh.vertices {
			b.positions = append(b.positions, v.X, v.Y, v.Z)
		}
		first := uint32(len(b.indices))
		for _, idx := range mesh.indices {
			b.indices = append(b.indices, base+uint32(idx))
		}
		b.ranges = append(b.ranges, shadowCasterRange{mesh: mesh, firstIndex: first, indexCount: uint32(len(mesh.indices))})
	}
	b.uploaded = false
	return true
}

// shadowDrawRun is one merged DrawIndexed over neighbouring visible casters.
type shadowDrawRun struct {
	firstIndex uint32
	indexCount uint32
}

// mergeShadowRuns merges the visible ranges into as few draws as possible.
// visible is called once per range in submission order.
func mergeShadowRuns(dst []shadowDrawRun, ranges []shadowCasterRange, visible func(*WorldMesh) bool) []shadowDrawRun {
	dst = dst[:0]
	for _, rg := range ranges {
		if !visible(rg.mesh) {
			continue
		}
		if n := len(dst); n > 0 && dst[n-1].firstIndex+dst[n-1].indexCount == rg.firstIndex {
			dst[n-1].indexCount += rg.indexCount
			continue
		}
		dst = append(dst, shadowDrawRun{firstIndex: rg.firstIndex, indexCount: rg.indexCount})
	}
	return dst
}

func (r *gpuRenderer) uploadShadowCasters(b *shadowCasterBatch) error {
	if b.uploaded || len(b.indices) == 0 {
		return nil
	}
	if _, err := r.dynamicBuffer(&b.vertexBuf, "goro-shadow-caster-positions", len(b.positions)*4, wgpu.BufferUsageVertex|wgpu.BufferUsageCopyDst, floatBytes(b.positions)); err != nil {
		return err
	}
	if _, err := r.dynamicBuffer(&b.indexBuf, "goro-shadow-caster-indices", len(b.indices)*4, wgpu.BufferUsageIndex|wgpu.BufferUsageCopyDst, u32Bytes(b.indices)); err != nil {
		return err
	}
	b.uploaded = true
	b.uploadCount++
	return nil
}

// drawShadowCastersPacked records the packed caster draws. It returns false
// when the packed path is unavailable and the caller must use the per-mesh loop.
func (r *gpuRenderer) drawShadowCastersPacked(pass *wgpu.RenderPassEncoder, screen *Frame) (bool, error) {
	if r.shadowPackedPipeline == nil || screen == nil {
		return false, nil
	}
	b := &r.shadowCasters
	b.rebuild(screen.worldMeshes)
	if err := r.uploadShadowCasters(b); err != nil {
		return false, err
	}
	r.shadowRuns = mergeShadowRuns(r.shadowRuns, b.ranges, func(mesh *WorldMesh) bool {
		if r.meshOutsideShadow(mesh) {
			r.frameCull.ShadowCulled++
			return false
		}
		r.frameCull.ShadowDrawn++
		return true
	})
	if len(r.shadowRuns) > 0 {
		pass.SetPipeline(r.shadowPackedPipeline)
		pass.SetBindGroup(0, r.shadowGroup, nil)
		r.bindModelGroup(pass, nil)
		pass.SetVertexBuffer(0, b.vertexBuf.buf, 0)
		pass.SetIndexBuffer(b.indexBuf.buf, gputypes.IndexFormatUint32, 0)
		for _, run := range r.shadowRuns {
			pass.DrawIndexed(gputypes.DrawIndexedArgs{IndexCount: run.indexCount, InstanceCount: 1, FirstIndex: run.firstIndex})
		}
		r.frameCull.ShadowBatches += len(r.shadowRuns)
	}
	if len(b.posed) > 0 {
		pass.SetPipeline(r.shadowPipeline)
		pass.SetBindGroup(0, r.shadowGroup, nil)
		for _, mesh := range b.posed {
			if err := r.drawShadowMesh(pass, mesh); err != nil {
				return true, err
			}
		}
	}
	return true, nil
}

// drawShadowMesh is the per-mesh shadow draw (posed meshes and the fallback).
func (r *gpuRenderer) drawShadowMesh(pass *wgpu.RenderPassEncoder, mesh *WorldMesh) error {
	if r.meshOutsideShadow(mesh) {
		r.frameCull.ShadowCulled++
		return nil
	}
	r.frameCull.ShadowDrawn++
	gpuMesh, err := r.ensureWorldMesh(mesh)
	if err != nil {
		return err
	}
	r.bindModelGroup(pass, mesh)
	pass.SetVertexBuffer(0, gpuMesh.vertexBuf, 0)
	pass.SetIndexBuffer(gpuMesh.indexBuf, gputypes.IndexFormatUint32, 0)
	pass.DrawIndexed(gputypes.DrawIndexedArgs{IndexCount: gpuMesh.indexCount, InstanceCount: 1})
	r.frameCull.ShadowBatches++
	return nil
}

func (r *gpuRenderer) releaseShadowCasters() {
	releaseDynamic(&r.shadowCasters.vertexBuf)
	releaseDynamic(&r.shadowCasters.indexBuf)
	r.shadowCasters = shadowCasterBatch{}
	if r.shadowPackedPipeline != nil {
		r.shadowPackedPipeline.Release()
		r.shadowPackedPipeline = nil
	}
}
