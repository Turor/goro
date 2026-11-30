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
