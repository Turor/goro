package ui

import (
	"image"

	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/ui/rotheme"
)

// drawFittedImage draws img inside dst. A resized window scales the cell, so
// the bitmap has to follow that rect instead of staying at its file size.
func drawFittedImage(canvas widget.Canvas, img image.Image, dst geometry.Rect) {
	rotheme.DrawFittedImage(canvas, img, dst)
}

// fittedImageCache is kept so existing grid config fields compile. The scaled
// copies themselves live in the shared rotheme cache used by inventory,
// storage, and cart.
type fittedImageCache struct{}

func sharedFittedImageCache() *fittedImageCache {
	return &sharedFittedIcons
}

var sharedFittedIcons fittedImageCache

func (c *fittedImageCache) fitted(img image.Image, width, height int) image.Image {
	return rotheme.FittedImage(img, width, height)
}

// drawFittedImageCached is drawFittedImage with the scaled copy kept in the
// shared icon cache. The cache argument is accepted for call-site compatibility
// and is not required; a nil cache still shares the process-wide store.
func drawFittedImageCached(canvas widget.Canvas, img image.Image, dst geometry.Rect, cache *fittedImageCache) {
	_ = cache
	drawFittedImage(canvas, img, dst)
}
