package sprites

import (
	"github.com/kivutar/goro/game/scene"
	"github.com/kivutar/goro/render"
)

// UpscaleStill runs the same 2x xBR pass world sprites use, synchronously.
// UI paperdolls cache a still, so they cannot wait for the async worker.
func UpscaleStill(src *render.Image) *render.Image {
	if src == nil {
		return nil
	}
	return upscaleSpriteImage(src)
}

// UpscaleBillboardStill returns a copy of billboard whose image is xBR-scaled
// 2x and whose anchors are scaled to match. The source billboard is not
// modified. If the image is too large for xBR, the original billboard is
// returned unchanged.
func UpscaleBillboardStill(billboard *scene.Billboard) *scene.Billboard {
	if billboard == nil || billboard.Image == nil {
		return billboard
	}
	srcW, srcH := billboard.Image.Bounds().Dx(), billboard.Image.Bounds().Dy()
	if srcW <= 0 || srcH <= 0 {
		return billboard
	}
	scaled := UpscaleStill(billboard.Image)
	if scaled == nil || scaled == billboard.Image {
		return billboard
	}
	dstW, dstH := scaled.Bounds().Dx(), scaled.Bounds().Dy()
	if dstW == srcW && dstH == srcH {
		return billboard
	}
	out := *billboard
	out.Image = scaled
	out.AnchorX *= float64(dstW) / float64(srcW)
	out.AnchorY *= float64(dstH) / float64(srcH)
	return &out
}

// BillboardUpscaleFactors returns the scale applied to a billboard still
// relative to its original image, or 1,1 when the billboard is unchanged.
func BillboardUpscaleFactors(original, scaled *scene.Billboard) (float64, float64) {
	if original == nil || original.Image == nil || scaled == nil || scaled.Image == nil {
		return 1, 1
	}
	srcW, srcH := float64(original.Image.Bounds().Dx()), float64(original.Image.Bounds().Dy())
	if srcW <= 0 || srcH <= 0 {
		return 1, 1
	}
	return float64(scaled.Image.Bounds().Dx()) / srcW, float64(scaled.Image.Bounds().Dy()) / srcH
}
