package render

import (
	_ "embed"
	"encoding/binary"
	"math"
	"os"

	"github.com/gogpu/gputypes"
	"github.com/gogpu/wgpu"
)

// Tiled point-light lists (Korangar port, milestone E3).
//
// Each framebuffer tile (LightTilePixels square) owns lightTileTexels texels
// of an r32uint texture: the light count, then four 8-bit light indices per
// texel. The lit shaders read it with textureLoad. Where the device has
// compute, a compute pass fills a storage buffer each frame (light_cull.wgsl,
// a port of Korangar's light_culling pass) that is then copied into the
// texture. Otherwise (GLES, or
// GORO_LIGHT_CULL=cpu) the CPU bins the lights with AssignTileLights and
// uploads the same layout.

//go:embed light_cull.wgsl
var lightCullShaderWGSL string

const (
	// lightTileTexels is one tile's texel run: count + MaxLightsPerTile/4 words.
	lightTileTexels       = 1 + MaxLightsPerTile/4
	lightCullUniformBytes = 96
	lightCullWorkgroup    = 8
)

type gpuLightTiles struct {
	tex    *wgpu.Texture
	view   *wgpu.TextureView
	width  int
	height int

	cullBuf  *wgpu.Buffer
	outBuf   *wgpu.Buffer
	outBytes int
	rowWords int
	bgl      *wgpu.BindGroupLayout
	layout   *wgpu.PipelineLayout
	pipeline *wgpu.ComputePipeline
	group    *wgpu.BindGroup

	tilesX, tilesY int
	// dispatch is set when this frame's tiles still need the compute pass.
	dispatch bool
	// empty is set while the whole tile texture holds empty lists, so frames
	// without point lights skip both the upload and the compute pass.
	empty bool
}

// gpuCull reports whether the compute pass produces the tile lists.
func (t *gpuLightTiles) gpuCull() bool {
	return t != nil && t.pipeline != nil
}

func lightCullForcedCPU() bool {
	return os.Getenv("GORO_LIGHT_CULL") == "cpu"
}

func (r *gpuRenderer) initLightTiles() error {
	if !lightCullForcedCPU() {
		r.initLightCullPipeline()
	}
	return r.ensureLightTileTexture(1, 1)
}

func (r *gpuRenderer) initLightCullPipeline() {
	t := &r.lightTiles
	if r.lightingBuf == nil {
		return
	}
	cullBuf, err := r.dev.CreateBuffer(&wgpu.BufferDescriptor{
		Label: "goro-light-cull-uniform",
		Size:  lightCullUniformBytes,
		Usage: wgpu.BufferUsageUniform | wgpu.BufferUsageCopyDst,
	})
	if err != nil {
		return
	}
	bgl, err := r.dev.CreateBindGroupLayout(&wgpu.BindGroupLayoutDescriptor{
		Label: "goro-light-cull-layout",
		Entries: []gputypes.BindGroupLayoutEntry{
			{Binding: 0, Visibility: wgpu.ShaderStageCompute, Buffer: &gputypes.BufferBindingLayout{Type: gputypes.BufferBindingTypeUniform, MinBindingSize: LightingUniformBytes}},
			{Binding: 1, Visibility: wgpu.ShaderStageCompute, Buffer: &gputypes.BufferBindingLayout{Type: gputypes.BufferBindingTypeUniform, MinBindingSize: lightCullUniformBytes}},
			{Binding: 2, Visibility: wgpu.ShaderStageCompute, Buffer: &gputypes.BufferBindingLayout{Type: gputypes.BufferBindingTypeStorage, MinBindingSize: 4}},
		},
	})
	if err != nil {
		cullBuf.Release()
		return
	}
	layout, err := r.dev.CreatePipelineLayout(&wgpu.PipelineLayoutDescriptor{
		Label:            "goro-light-cull-pipeline-layout",
		BindGroupLayouts: []*wgpu.BindGroupLayout{bgl},
	})
	if err != nil {
		bgl.Release()
		cullBuf.Release()
		return
	}
	shader, err := r.dev.CreateShaderModule(&wgpu.ShaderModuleDescriptor{Label: "goro-light-cull", WGSL: lightCullShaderWGSL})
	if err != nil {
		layout.Release()
		bgl.Release()
		cullBuf.Release()
		return
	}
	defer shader.Release()
	pipeline, err := r.dev.CreateComputePipeline(&wgpu.ComputePipelineDescriptor{
		Label:      "goro-light-cull-pipeline",
		Layout:     layout,
		Module:     shader,
		EntryPoint: "main",
	})
	if err != nil {
		layout.Release()
		bgl.Release()
		cullBuf.Release()
		return
	}
	t.cullBuf, t.bgl, t.layout, t.pipeline = cullBuf, bgl, layout, pipeline
}

// disableLightCull drops the compute producer; the CPU bins from then on.
func (t *gpuLightTiles) disableLightCull() {
	if t.group != nil {
		t.group.Release()
		t.group = nil
	}
	if t.pipeline != nil {
		t.pipeline.Release()
		t.pipeline = nil
	}
	if t.layout != nil {
		t.layout.Release()
		t.layout = nil
	}
	if t.bgl != nil {
		t.bgl.Release()
		t.bgl = nil
	}
	if t.cullBuf != nil {
		t.cullBuf.Release()
		t.cullBuf = nil
	}
	if t.outBuf != nil {
		t.outBuf.Release()
		t.outBuf = nil
	}
	t.outBytes, t.rowWords = 0, 0
	t.dispatch = false
}

// ensureLightTileTexture grows the tile texture to at least width x height
// texels. Bind groups holding the old view are dropped.
func (r *gpuRenderer) ensureLightTileTexture(width, height int) error {
	t := &r.lightTiles
	if t.tex != nil && t.width >= width && t.height >= height {
		return nil
	}
	if width < t.width {
		width = t.width
	}
	if height < t.height {
		height = t.height
	}
	usage := wgpu.TextureUsageTextureBinding | wgpu.TextureUsageCopyDst
	tex, err := r.dev.CreateTexture(&wgpu.TextureDescriptor{
		Label:         "goro-light-tiles",
		Size:          wgpu.Extent3D{Width: uint32(width), Height: uint32(height), DepthOrArrayLayers: 1},
		MipLevelCount: 1,
		SampleCount:   1,
		Dimension:     gputypes.TextureDimension2D,
		Format:        gputypes.TextureFormatR32Uint,
		Usage:         usage,
	})
	if err != nil {
		return err
	}
	view, err := r.dev.CreateTextureView(tex, nil)
	if err != nil {
		tex.Release()
		return err
	}
	// Start from empty lists so the first frame reads defined data.
	zero := make([]byte, width*height*4)
	if err := r.queue.WriteTexture(
		&wgpu.ImageCopyTexture{Texture: tex, Aspect: gputypes.TextureAspectAll},
		zero,
		&wgpu.ImageDataLayout{BytesPerRow: uint32(width * 4), RowsPerImage: uint32(height)},
		&wgpu.Extent3D{Width: uint32(width), Height: uint32(height), DepthOrArrayLayers: 1},
	); err != nil {
		view.Release()
		tex.Release()
		return err
	}
	r.releaseLightTileTexture()
	t.tex, t.view, t.width, t.height = tex, view, width, height
	return nil
}

// ensureLightCullOutput sizes the compute output buffer for width texels per
// row (padded to the 256-byte copy row pitch) and height rows.
func (r *gpuRenderer) ensureLightCullOutput(width, height int) error {
	t := &r.lightTiles
	rowWords := (width + 63) / 64 * 64
	size := rowWords * height * 4
	if t.outBuf != nil && t.group != nil && t.outBytes >= size {
		t.rowWords = rowWords
		return nil
	}
	if t.group != nil {
		t.group.Release()
		t.group = nil
	}
	if t.outBuf != nil {
		t.outBuf.Release()
		t.outBuf = nil
	}
	capacity := nextBufferCapacity(size)
	buf, err := r.dev.CreateBuffer(&wgpu.BufferDescriptor{
		Label: "goro-light-cull-output",
		Size:  uint64(capacity),
		Usage: wgpu.BufferUsageStorage | wgpu.BufferUsageCopySrc,
	})
	if err != nil {
		return err
	}
	group, err := r.dev.CreateBindGroup(&wgpu.BindGroupDescriptor{
		Label:  "goro-light-cull-bind",
		Layout: t.bgl,
		Entries: []wgpu.BindGroupEntry{
			{Binding: 0, Buffer: r.lightingBuf, Size: LightingUniformBytes},
			{Binding: 1, Buffer: t.cullBuf, Size: lightCullUniformBytes},
			{Binding: 2, Buffer: buf, Size: uint64(capacity)},
		},
	})
	if err != nil {
		buf.Release()
		return err
	}
	t.outBuf, t.outBytes, t.rowWords, t.group = buf, capacity, rowWords, group
	return nil
}

func (r *gpuRenderer) releaseLightTileTexture() {
	t := &r.lightTiles
	if t.view != nil {
		r.dropLightTileBindGroups(t.view)
		t.view.Release()
		t.view = nil
	}
	if t.tex != nil {
		t.tex.Release()
		t.tex = nil
	}
	t.width, t.height = 0, 0
}

func (r *gpuRenderer) dropLightTileBindGroups(view *wgpu.TextureView) {
	for key, group := range r.bindGroups {
		if key.lightTiles == view {
			group.Release()
			delete(r.bindGroups, key)
		}
	}
}

func (r *gpuRenderer) releaseLightTiles() {
	r.releaseLightTileTexture()
	r.lightTiles.disableLightCull()
	r.lightTiles = gpuLightTiles{}
}

// updateLightTiles prepares this frame's tile lists: the CPU path uploads
// packed lists now, the compute path uploads the cull uniform and records
// the dispatch later in the frame's encoder.
func (r *gpuRenderer) updateLightTiles(lights []PointLight, viewProj [16]float32, width, height int, cpuTiles []uint32) error {
	t := &r.lightTiles
	tilesX, tilesY, _ := LightTileGrid(width, height)
	if err := r.ensureLightTileTexture(tilesX*lightTileTexels, tilesY); err != nil {
		return err
	}
	t.tilesX, t.tilesY = tilesX, tilesY
	if len(lights) == 0 {
		t.dispatch = false
		if t.empty {
			return nil
		}
		if err := r.zeroLightTiles(); err != nil {
			return err
		}
		t.empty = true
		return nil
	}
	t.empty = false
	if t.gpuCull() {
		if err := r.ensureLightCullOutput(tilesX*lightTileTexels, tilesY); err != nil {
			t.disableLightCull()
		}
	}
	if t.gpuCull() && t.group != nil {
		inv, ok := invertMatrix4(viewProj)
		if ok {
			if err := r.queue.WriteBuffer(t.cullBuf, 0, lightCullUniform(inv, tilesX, tilesY, len(lights), t.rowWords)); err != nil {
				return err
			}
			t.dispatch = true
			return nil
		}
	}
	t.dispatch = false
	if cpuTiles == nil {
		cpuTiles = packLightTiles(AssignTileLights(lights, viewProj, tilesX, tilesY), tilesX, tilesY)
	}
	return r.queue.WriteTexture(
		&wgpu.ImageCopyTexture{Texture: t.tex, Aspect: gputypes.TextureAspectAll},
		u32Bytes(cpuTiles),
		&wgpu.ImageDataLayout{BytesPerRow: uint32(tilesX * lightTileTexels * 4), RowsPerImage: uint32(tilesY)},
		&wgpu.Extent3D{Width: uint32(tilesX * lightTileTexels), Height: uint32(tilesY), DepthOrArrayLayers: 1},
	)
}

// zeroLightTiles clears every tile list in the texture.
func (r *gpuRenderer) zeroLightTiles() error {
	t := &r.lightTiles
	zero := make([]byte, t.width*t.height*4)
	return r.queue.WriteTexture(
		&wgpu.ImageCopyTexture{Texture: t.tex, Aspect: gputypes.TextureAspectAll},
		zero,
		&wgpu.ImageDataLayout{BytesPerRow: uint32(t.width * 4), RowsPerImage: uint32(t.height)},
		&wgpu.Extent3D{Width: uint32(t.width), Height: uint32(t.height), DepthOrArrayLayers: 1},
	)
}

// dispatchLightCull records the compute pass when this frame needs one.
func (r *gpuRenderer) dispatchLightCull(enc *wgpu.CommandEncoder) error {
	t := &r.lightTiles
	if !t.dispatch || t.pipeline == nil || t.group == nil || t.tex == nil {
		return nil
	}
	t.dispatch = false
	enc.TransitionTextures([]wgpu.TextureBarrier{{
		Texture: t.tex,
		Usage:   wgpu.TextureUsageTransition{OldUsage: wgpu.TextureUsageTextureBinding, NewUsage: wgpu.TextureUsageCopyDst},
	}})
	pass, err := enc.BeginComputePass(&wgpu.ComputePassDescriptor{Label: "goro-light-cull"})
	if err != nil {
		return err
	}
	pass.SetPipeline(t.pipeline)
	pass.SetBindGroup(0, t.group, nil)
	pass.Dispatch(uint32((t.tilesX+lightCullWorkgroup-1)/lightCullWorkgroup), uint32((t.tilesY+lightCullWorkgroup-1)/lightCullWorkgroup), 1)
	if err := pass.End(); err != nil {
		return err
	}
	enc.CopyBufferToTexture(t.outBuf, t.tex, []wgpu.BufferTextureCopy{{
		BufferLayout: wgpu.ImageDataLayout{BytesPerRow: uint32(t.rowWords * 4), RowsPerImage: uint32(t.tilesY)},
		TextureBase:  wgpu.ImageCopyTexture{Texture: t.tex, Aspect: gputypes.TextureAspectAll},
		Size:         wgpu.Extent3D{Width: uint32(t.tilesX * lightTileTexels), Height: uint32(t.tilesY), DepthOrArrayLayers: 1},
	}})
	enc.TransitionTextures([]wgpu.TextureBarrier{{
		Texture: t.tex,
		Usage:   wgpu.TextureUsageTransition{OldUsage: wgpu.TextureUsageCopyDst, NewUsage: wgpu.TextureUsageTextureBinding},
	}})
	return nil
}

func lightCullUniform(inv [16]float32, tilesX, tilesY, lights, rowWords int) []byte {
	buf := make([]byte, lightCullUniformBytes)
	for i, v := range inv {
		binary.LittleEndian.PutUint32(buf[i*4:], math.Float32bits(v))
	}
	if lights > MaxPointLights {
		lights = MaxPointLights
	}
	for i, v := range []float32{float32(tilesX), float32(tilesY), MaxLightsPerTile, float32(lights)} {
		binary.LittleEndian.PutUint32(buf[64+i*4:], math.Float32bits(v))
	}
	binary.LittleEndian.PutUint32(buf[80:], uint32(rowWords))
	return buf
}

// packLightTiles lays tile light lists out as the shader reads them.
func packLightTiles(tiles [][]int, tilesX, tilesY int) []uint32 {
	out := make([]uint32, tilesX*tilesY*lightTileTexels)
	for tile, list := range tiles {
		if tile >= tilesX*tilesY {
			break
		}
		count := len(list)
		if count > MaxLightsPerTile {
			count = MaxLightsPerTile
		}
		base := tile * lightTileTexels
		out[base] = uint32(count)
		for slot := 0; slot < count; slot++ {
			out[base+1+slot/4] |= uint32(list[slot]&0xff) << (uint(slot%4) * 8)
		}
	}
	return out
}

// packedTileCount and packedTileLight read packLightTiles output (tests).
func packedTileCount(data []uint32, tile int) uint32 {
	return data[tile*lightTileTexels]
}

func packedTileLight(data []uint32, tile, slot int) int {
	return int(data[tile*lightTileTexels+1+slot/4]>>(uint(slot%4)*8)) & 0xff
}

// invertMatrix4 inverts a column-major 4x4 matrix in float64.
func invertMatrix4(m [16]float32) ([16]float32, bool) {
	var a [16]float64
	for i, v := range m {
		a[i] = float64(v)
	}
	var inv [16]float64
	inv[0] = a[5]*a[10]*a[15] - a[5]*a[11]*a[14] - a[9]*a[6]*a[15] + a[9]*a[7]*a[14] + a[13]*a[6]*a[11] - a[13]*a[7]*a[10]
	inv[4] = -a[4]*a[10]*a[15] + a[4]*a[11]*a[14] + a[8]*a[6]*a[15] - a[8]*a[7]*a[14] - a[12]*a[6]*a[11] + a[12]*a[7]*a[10]
	inv[8] = a[4]*a[9]*a[15] - a[4]*a[11]*a[13] - a[8]*a[5]*a[15] + a[8]*a[7]*a[13] + a[12]*a[5]*a[11] - a[12]*a[7]*a[9]
	inv[12] = -a[4]*a[9]*a[14] + a[4]*a[10]*a[13] + a[8]*a[5]*a[14] - a[8]*a[6]*a[13] - a[12]*a[5]*a[10] + a[12]*a[6]*a[9]
	inv[1] = -a[1]*a[10]*a[15] + a[1]*a[11]*a[14] + a[9]*a[2]*a[15] - a[9]*a[3]*a[14] - a[13]*a[2]*a[11] + a[13]*a[3]*a[10]
	inv[5] = a[0]*a[10]*a[15] - a[0]*a[11]*a[14] - a[8]*a[2]*a[15] + a[8]*a[3]*a[14] + a[12]*a[2]*a[11] - a[12]*a[3]*a[10]
	inv[9] = -a[0]*a[9]*a[15] + a[0]*a[11]*a[13] + a[8]*a[1]*a[15] - a[8]*a[3]*a[13] - a[12]*a[1]*a[11] + a[12]*a[3]*a[9]
	inv[13] = a[0]*a[9]*a[14] - a[0]*a[10]*a[13] - a[8]*a[1]*a[14] + a[8]*a[2]*a[13] + a[12]*a[1]*a[10] - a[12]*a[2]*a[9]
	inv[2] = a[1]*a[6]*a[15] - a[1]*a[7]*a[14] - a[5]*a[2]*a[15] + a[5]*a[3]*a[14] + a[13]*a[2]*a[7] - a[13]*a[3]*a[6]
	inv[6] = -a[0]*a[6]*a[15] + a[0]*a[7]*a[14] + a[4]*a[2]*a[15] - a[4]*a[3]*a[14] - a[12]*a[2]*a[7] + a[12]*a[3]*a[6]
	inv[10] = a[0]*a[5]*a[15] - a[0]*a[7]*a[13] - a[4]*a[1]*a[15] + a[4]*a[3]*a[13] + a[12]*a[1]*a[7] - a[12]*a[3]*a[5]
	inv[14] = -a[0]*a[5]*a[14] + a[0]*a[6]*a[13] + a[4]*a[1]*a[14] - a[4]*a[2]*a[13] - a[12]*a[1]*a[6] + a[12]*a[2]*a[5]
	inv[3] = -a[1]*a[6]*a[11] + a[1]*a[7]*a[10] + a[5]*a[2]*a[11] - a[5]*a[3]*a[10] - a[9]*a[2]*a[7] + a[9]*a[3]*a[6]
	inv[7] = a[0]*a[6]*a[11] - a[0]*a[7]*a[10] - a[4]*a[2]*a[11] + a[4]*a[3]*a[10] + a[8]*a[2]*a[7] - a[8]*a[3]*a[6]
	inv[11] = -a[0]*a[5]*a[11] + a[0]*a[7]*a[9] + a[4]*a[1]*a[11] - a[4]*a[3]*a[9] - a[8]*a[1]*a[7] + a[8]*a[3]*a[5]
	inv[15] = a[0]*a[5]*a[10] - a[0]*a[6]*a[9] - a[4]*a[1]*a[10] + a[4]*a[2]*a[9] + a[8]*a[1]*a[6] - a[8]*a[2]*a[5]
	det := a[0]*inv[0] + a[1]*inv[4] + a[2]*inv[8] + a[3]*inv[12]
	var out [16]float32
	if det == 0 || math.IsNaN(det) || math.IsInf(det, 0) {
		return out, false
	}
	for i := range inv {
		v := inv[i] / det
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return out, false
		}
		out[i] = float32(v)
	}
	return out, true
}
