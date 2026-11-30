package render

import (
	"github.com/gogpu/gputypes"
	"github.com/gogpu/wgpu"
)

// lightTilesLayoutEntry is binding 7 of every lit bind group: the per-tile
// light lists read with textureLoad (works on GLES 3.0 as usampler2D).
func lightTilesLayoutEntry() gputypes.BindGroupLayoutEntry {
	return gputypes.BindGroupLayoutEntry{
		Binding:    7,
		Visibility: wgpu.ShaderStageFragment,
		Texture:    &gputypes.TextureBindingLayout{SampleType: gputypes.TextureSampleTypeUint, ViewDimension: gputypes.TextureViewDimension2D},
	}
}

// shadowCascadeLayoutEntry is a sun shadow cascade after the first (binding
// 6 is cascade 0): bindings 8 and 9 of every lit bind group.
func shadowCascadeLayoutEntry(binding uint32) gputypes.BindGroupLayoutEntry {
	return gputypes.BindGroupLayoutEntry{
		Binding:    binding,
		Visibility: wgpu.ShaderStageFragment,
		Texture:    &gputypes.TextureBindingLayout{SampleType: gputypes.TextureSampleTypeDepth, ViewDimension: gputypes.TextureViewDimension2D},
	}
}
