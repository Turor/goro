package ui

import (
	"image"

	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/res"
)

// ApplyIconUpscaling returns a 2x xBR copy of an item or skill icon when the
// texture-upscaling setting is on. The source is left unchanged and the result
// is cached on the resource manager, so windows can store the original and
// call this on every draw without a per-frame cost. Missing-texture
// placeholders are never upscaled.
func ApplyIconUpscaling(manager *res.Manager, img image.Image) image.Image {
	if img == nil || res.IsMissingCheckerboard(img) || manager == nil || !manager.IconUpscaling() {
		return img
	}
	return manager.CachedIconUpscale(img, render.UpscaleTexture2x)
}
