package render

import (
	"encoding/binary"

	"github.com/gogpu/gputypes"
	"github.com/gogpu/wgpu"
)

// shadowCascadeTarget is one sun shadow cascade's depth map and the camera
// uniform its depth pass draws with.
type shadowCascadeTarget struct {
	tex     *wgpu.Texture
	view    *wgpu.TextureView
	uniform *wgpu.Buffer
	group   *wgpu.BindGroup
}

func (r *gpuRenderer) initShadowCascade(c *shadowCascadeTarget, index int) error {
	var err error
	c.uniform, err = r.dev.CreateBuffer(&wgpu.BufferDescriptor{
		Label: "goro-shadow-uniform",
		Size:  shadowUniformBytes,
		Usage: wgpu.BufferUsageUniform | wgpu.BufferUsageCopyDst,
	})
	if err != nil {
		return err
	}
	c.tex, err = r.dev.CreateTexture(&wgpu.TextureDescriptor{
		Label:         "goro-shadow-map",
		Size:          wgpu.Extent3D{Width: shadowCascadeSize, Height: shadowCascadeSize, DepthOrArrayLayers: 1},
		MipLevelCount: 1,
		SampleCount:   1,
		Dimension:     gputypes.TextureDimension2D,
		Format:        depthFormat,
		Usage:         wgpu.TextureUsageRenderAttachment | wgpu.TextureUsageTextureBinding,
	})
	if err != nil {
		return err
	}
	c.view, err = r.dev.CreateTextureView(c.tex, nil)
	if err != nil {
		c.tex.Release()
		c.tex = nil
		return err
	}
	return nil
}

// useShadowCascade points the shadow pass state at cascade i.
func (r *gpuRenderer) useShadowCascade(i int) {
	c := &r.shadowCascades[i]
	r.shadowTex, r.shadowView, r.shadowUniform, r.shadowGroup = c.tex, c.view, c.uniform, c.group
}

func (r *gpuRenderer) releaseShadowCascades() {
	for i := range r.shadowCascades {
		c := &r.shadowCascades[i]
		if c.group != nil {
			c.group.Release()
		}
		if c.view != nil {
			c.view.Release()
		}
		if c.tex != nil {
			c.tex.Release()
		}
		if c.uniform != nil {
			c.uniform.Release()
		}
		*c = shadowCascadeTarget{}
	}
	r.shadowTex, r.shadowView, r.shadowUniform, r.shadowGroup = nil, nil, nil, nil
	r.frameCascadesValid = false
}

// shadowCamRecord is a cascade's depth-pass uniform: the matrix, then the
// sun ray that light-facing sprite casters turn toward.
func shadowCamRecord(vp [16]float32, sunDir [3]float32) []byte {
	raw := make([]byte, shadowUniformBytes)
	for i, value := range vp {
		binary.LittleEndian.PutUint32(raw[i*4:], binaryFloat32(value))
	}
	for i, value := range sunDir {
		binary.LittleEndian.PutUint32(raw[64+i*4:], binaryFloat32(value))
	}
	return raw
}
