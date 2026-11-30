package render

import (
	_ "embed"

	"github.com/gogpu/gputypes"
	"github.com/gogpu/wgpu"
)

// Weighted blended order-independent transparency for Enhanced (Korangar
// port E5). Translucent world geometry that would be drawn with source-over
// blending and no depth write (alpha RSM faces, translucent decals) goes into
// an accumulation and a revealage target instead of being blended in
// submission order, then one fullscreen pass composites it over the opaque
// scene. Additive and src-alpha/dst-alpha draws, geometry drawn after
// sprites, and sprites themselves keep the ordered path.
//
// It runs only with one sample per pixel and when the device has independent
// blend and WebGPU texture formats (RGBA16F colour targets); GLES 3.0 and
// MSAA keep the ordered path.

//go:embed wboit_resolve.wgsl
var wboitResolveShaderWGSL string

const (
	wboitAccumFormat  = gputypes.TextureFormatRGBA16Float
	wboitRevealFormat = gputypes.TextureFormatR8Unorm
)

type gpuWboit struct {
	// supported is set from the device before init; ready once the
	// pipelines exist.
	supported bool
	ready     bool
	pipelines map[bool]*wgpu.RenderPipeline
	resolve   *wgpu.RenderPipeline
	bgl       *wgpu.BindGroupLayout
	layout    *wgpu.PipelineLayout

	accumTex, revealTex   *wgpu.Texture
	accumView, revealView *wgpu.TextureView
	group                 *wgpu.BindGroup
	width, height         int
	// fresh targets have not been rendered yet (no transition needed).
	fresh bool

	// active: this frame draws its eligible alpha through WBOIT.
	active bool
	// drawing: the WBOIT pass is recording, so world pipelines resolve to
	// the accumulation pipelines.
	drawing bool
}

// wboitEligible reports whether a world draw with these options goes
// through WBOIT when it is active.
func wboitEligible(options DrawTrianglesOptions) bool {
	if options.DepthWrite || options.AfterBillboards {
		return false
	}
	return options.Blend != BlendLighter && options.Blend != BlendSrcAlphaDstAlpha
}

// wboitSkip reports whether drawWorldAlpha leaves this draw out of the
// current pass: eligible draws go only to the WBOIT pass, the rest only to
// the ordered passes.
func (r *gpuRenderer) wboitSkip(options DrawTrianglesOptions) bool {
	w := &r.wboit
	if !w.active {
		return false
	}
	return wboitEligible(options) != w.drawing
}

func wboitBlendStates() (accum, reveal gputypes.BlendState) {
	accum = gputypes.BlendState{
		Color: gputypes.BlendComponent{SrcFactor: gputypes.BlendFactorOne, DstFactor: gputypes.BlendFactorOne, Operation: gputypes.BlendOperationAdd},
		Alpha: gputypes.BlendComponent{SrcFactor: gputypes.BlendFactorOne, DstFactor: gputypes.BlendFactorOne, Operation: gputypes.BlendOperationAdd},
	}
	reveal = gputypes.BlendState{
		Color: gputypes.BlendComponent{SrcFactor: gputypes.BlendFactorZero, DstFactor: gputypes.BlendFactorOneMinusSrc, Operation: gputypes.BlendOperationAdd},
		Alpha: gputypes.BlendComponent{SrcFactor: gputypes.BlendFactorZero, DstFactor: gputypes.BlendFactorOneMinusSrc, Operation: gputypes.BlendOperationAdd},
	}
	return accum, reveal
}

// wboitResolveBlend composites the averaged colour by 1 - revealage and keeps
// the target's alpha.
func wboitResolveBlend() gputypes.BlendState {
	return gputypes.BlendState{
		Color: gputypes.BlendComponent{SrcFactor: gputypes.BlendFactorOneMinusSrcAlpha, DstFactor: gputypes.BlendFactorSrcAlpha, Operation: gputypes.BlendOperationAdd},
		Alpha: gputypes.BlendComponent{SrcFactor: gputypes.BlendFactorZero, DstFactor: gputypes.BlendFactorOne, Operation: gputypes.BlendOperationAdd},
	}
}

// initWboit builds the accumulation and resolve pipelines. Any failure
// leaves WBOIT off and the ordered path in use.
func (r *gpuRenderer) initWboit() {
	w := &r.wboit
	if !w.supported || r.sampleCount != 1 || r.worldLayout == nil {
		return
	}
	shader, err := r.dev.CreateShaderModule(&wgpu.ShaderModuleDescriptor{Label: "goro-world-wboit", WGSL: worldShaderWGSL + wboitShaderWGSL})
	if err != nil {
		return
	}
	defer shader.Release()
	accum, reveal := wboitBlendStates()
	w.pipelines = map[bool]*wgpu.RenderPipeline{}
	for _, depthTest := range []bool{false, true} {
		desc := r.worldPipelineDescriptor(shader, accum, depthTest, false, "goro-world-wboit")
		desc.Fragment.EntryPoint = "fs_wboit"
		desc.Fragment.Targets = []gputypes.ColorTargetState{
			{Format: wboitAccumFormat, Blend: &accum, WriteMask: gputypes.ColorWriteMaskAll},
			{Format: wboitRevealFormat, Blend: &reveal, WriteMask: gputypes.ColorWriteMaskAll},
		}
		pipeline, err := r.dev.CreateRenderPipeline(desc)
		if err != nil {
			r.releaseWboit()
			return
		}
		w.pipelines[depthTest] = pipeline
	}
	w.bgl, err = r.dev.CreateBindGroupLayout(&wgpu.BindGroupLayoutDescriptor{
		Label: "goro-wboit-resolve-layout",
		Entries: []gputypes.BindGroupLayoutEntry{
			{Binding: 0, Visibility: wgpu.ShaderStageFragment, Texture: &gputypes.TextureBindingLayout{SampleType: gputypes.TextureSampleTypeUnfilterableFloat, ViewDimension: gputypes.TextureViewDimension2D}},
			{Binding: 1, Visibility: wgpu.ShaderStageFragment, Texture: &gputypes.TextureBindingLayout{SampleType: gputypes.TextureSampleTypeUnfilterableFloat, ViewDimension: gputypes.TextureViewDimension2D}},
		},
	})
	if err != nil {
		r.releaseWboit()
		return
	}
	w.layout, err = r.dev.CreatePipelineLayout(&wgpu.PipelineLayoutDescriptor{Label: "goro-wboit-resolve-pipeline-layout", BindGroupLayouts: []*wgpu.BindGroupLayout{w.bgl}})
	if err != nil {
		r.releaseWboit()
		return
	}
	resolveShader, err := r.dev.CreateShaderModule(&wgpu.ShaderModuleDescriptor{Label: "goro-wboit-resolve", WGSL: wboitResolveShaderWGSL})
	if err != nil {
		r.releaseWboit()
		return
	}
	defer resolveShader.Release()
	blend := wboitResolveBlend()
	w.resolve, err = r.dev.CreateRenderPipeline(&wgpu.RenderPipelineDescriptor{
		Label:       "goro-wboit-resolve",
		Layout:      w.layout,
		Vertex:      wgpu.VertexState{Module: resolveShader, EntryPoint: "vs_main"},
		Primitive:   gputypes.PrimitiveState{Topology: gputypes.PrimitiveTopologyTriangleList},
		Multisample: gputypes.MultisampleState{Count: 1, Mask: 0xFFFFFFFF},
		Fragment: &wgpu.FragmentState{
			Module:     resolveShader,
			EntryPoint: "fs_main",
			Targets:    []gputypes.ColorTargetState{{Format: r.format, Blend: &blend, WriteMask: gputypes.ColorWriteMaskAll}},
		},
	})
	if err != nil {
		r.releaseWboit()
		return
	}
	w.ready = true
}

func (r *gpuRenderer) releaseWboitTargets() {
	w := &r.wboit
	if w.group != nil {
		w.group.Release()
		w.group = nil
	}
	for _, view := range []*wgpu.TextureView{w.accumView, w.revealView} {
		if view != nil {
			view.Release()
		}
	}
	for _, tex := range []*wgpu.Texture{w.accumTex, w.revealTex} {
		if tex != nil {
			tex.Release()
		}
	}
	w.accumTex, w.revealTex, w.accumView, w.revealView = nil, nil, nil, nil
	w.width, w.height = 0, 0
}

func (r *gpuRenderer) releaseWboit() {
	w := &r.wboit
	r.releaseWboitTargets()
	for key, pipeline := range w.pipelines {
		if pipeline != nil {
			pipeline.Release()
		}
		delete(w.pipelines, key)
	}
	if w.resolve != nil {
		w.resolve.Release()
		w.resolve = nil
	}
	if w.layout != nil {
		w.layout.Release()
		w.layout = nil
	}
	if w.bgl != nil {
		w.bgl.Release()
		w.bgl = nil
	}
	w.ready, w.active, w.drawing = false, false, false
}

func (r *gpuRenderer) ensureWboitTargets(width, height int) error {
	w := &r.wboit
	if w.accumTex != nil && w.width == width && w.height == height {
		return nil
	}
	r.releaseWboitTargets()
	create := func(label string, format gputypes.TextureFormat) (*wgpu.Texture, *wgpu.TextureView, error) {
		tex, err := r.dev.CreateTexture(&wgpu.TextureDescriptor{
			Label:         label,
			Size:          wgpu.Extent3D{Width: uint32(width), Height: uint32(height), DepthOrArrayLayers: 1},
			MipLevelCount: 1,
			SampleCount:   1,
			Dimension:     gputypes.TextureDimension2D,
			Format:        format,
			Usage:         wgpu.TextureUsageRenderAttachment | wgpu.TextureUsageTextureBinding,
		})
		if err != nil {
			return nil, nil, err
		}
		view, err := r.dev.CreateTextureView(tex, nil)
		if err != nil {
			tex.Release()
			return nil, nil, err
		}
		return tex, view, nil
	}
	var err error
	if w.accumTex, w.accumView, err = create("goro-wboit-accum", wboitAccumFormat); err != nil {
		return err
	}
	if w.revealTex, w.revealView, err = create("goro-wboit-reveal", wboitRevealFormat); err != nil {
		r.releaseWboitTargets()
		return err
	}
	w.group, err = r.dev.CreateBindGroup(&wgpu.BindGroupDescriptor{
		Label:  "goro-wboit-resolve-bind",
		Layout: w.bgl,
		Entries: []wgpu.BindGroupEntry{
			{Binding: 0, TextureView: w.accumView},
			{Binding: 1, TextureView: w.revealView},
		},
	})
	if err != nil {
		r.releaseWboitTargets()
		return err
	}
	w.width, w.height, w.fresh = width, height, true
	return nil
}

// planWboit decides whether this frame's eligible alpha goes through WBOIT:
// Enhanced world pass, single sample, and at least one eligible draw.
func (r *gpuRenderer) planWboit(screen *Frame, world worldFrame) bool {
	w := &r.wboit
	w.active, w.drawing = false, false
	if !w.ready || r.sampleCount != 1 || screen == nil || r.depthTarget.view == nil {
		return false
	}
	if _, ok := PassByName(r.framePasses, "directional-shadow"); !ok {
		return false
	}
	for _, batch := range world.batches {
		if batch.indexCount > 0 && wboitEligible(batch.key.options) {
			w.active = true
			return true
		}
	}
	for _, cmd := range screen.worldMeshes {
		if cmd.Mesh != nil && wboitEligible(cmd.Mesh.options) {
			w.active = true
			return true
		}
	}
	return false
}

// drawWboit draws the eligible alpha into the accumulation targets, testing
// against the opaque depth, then composites it onto target.
func (r *gpuRenderer) drawWboit(enc *wgpu.CommandEncoder, screen *Frame, world worldFrame, worldVertexBuf, worldIndexBuf *wgpu.Buffer, target *wgpu.TextureView) error {
	w := &r.wboit
	if err := r.ensureWboitTargets(r.depthTarget.width, r.depthTarget.height); err != nil {
		w.active = false
		return nil
	}
	if !w.fresh {
		enc.TransitionTextures([]wgpu.TextureBarrier{
			{Texture: w.accumTex, Usage: wgpu.TextureUsageTransition{OldUsage: wgpu.TextureUsageTextureBinding, NewUsage: wgpu.TextureUsageRenderAttachment}},
			{Texture: w.revealTex, Usage: wgpu.TextureUsageTransition{OldUsage: wgpu.TextureUsageTextureBinding, NewUsage: wgpu.TextureUsageRenderAttachment}},
		})
	}
	w.fresh = false
	pass, err := enc.BeginRenderPass(&wgpu.RenderPassDescriptor{
		ColorAttachments: []wgpu.RenderPassColorAttachment{
			{View: w.accumView, LoadOp: gputypes.LoadOpClear, StoreOp: gputypes.StoreOpStore, ClearValue: gputypes.Color{}},
			{View: w.revealView, LoadOp: gputypes.LoadOpClear, StoreOp: gputypes.StoreOpStore, ClearValue: gputypes.Color{R: 1, G: 1, B: 1, A: 1}},
		},
		DepthStencilAttachment: &wgpu.RenderPassDepthStencilAttachment{
			View: r.depthTarget.view, DepthLoadOp: gputypes.LoadOpLoad, DepthStoreOp: gputypes.StoreOpStore,
		},
	})
	if err != nil {
		return err
	}
	w.drawing = true
	_, err = r.drawWorldAlpha(pass, world, screen.worldMeshes, worldVertexBuf, worldIndexBuf, false)
	w.drawing = false
	if err != nil {
		_ = pass.End()
		return err
	}
	if err := pass.End(); err != nil {
		return err
	}
	enc.TransitionTextures([]wgpu.TextureBarrier{
		{Texture: w.accumTex, Usage: wgpu.TextureUsageTransition{OldUsage: wgpu.TextureUsageRenderAttachment, NewUsage: wgpu.TextureUsageTextureBinding}},
		{Texture: w.revealTex, Usage: wgpu.TextureUsageTransition{OldUsage: wgpu.TextureUsageRenderAttachment, NewUsage: wgpu.TextureUsageTextureBinding}},
	})
	resolve, err := enc.BeginRenderPass(&wgpu.RenderPassDescriptor{
		ColorAttachments: []wgpu.RenderPassColorAttachment{{View: target, LoadOp: gputypes.LoadOpLoad, StoreOp: gputypes.StoreOpStore}},
	})
	if err != nil {
		return err
	}
	resolve.SetPipeline(w.resolve)
	resolve.SetBindGroup(0, w.group, nil)
	resolve.Draw(gputypes.DrawArgs{VertexCount: 3, InstanceCount: 1})
	return resolve.End()
}
