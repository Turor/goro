package ui

import (
	"image"
	"image/draw"
	"reflect"

	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"
	xdraw "golang.org/x/image/draw"
)

// drawFittedImage draws img inside dst. A resized window scales the cell, so
// the bitmap has to follow that rect instead of staying at its file size.
func drawFittedImage(canvas widget.Canvas, img image.Image, dst geometry.Rect) {
	if canvas == nil || img == nil || dst.Width() < 1 || dst.Height() < 1 {
		return
	}
	bounds := img.Bounds()
	width, height := int(dst.Width()), int(dst.Height())
	if width == bounds.Dx() && height == bounds.Dy() {
		canvas.DrawImage(img, dst.Min)
		return
	}
	fitted := image.NewRGBA(image.Rect(0, 0, width, height))
	xdraw.NearestNeighbor.Scale(fitted, fitted.Bounds(), img, bounds, draw.Over, nil)
	canvas.DrawImage(fitted, dst.Min)
}

// fittedImageCache keeps the scaled copies drawFittedImage makes, so a grid
// that repaints a cell does not resample and allocate its icon again. Keys are
// the source image pointer and the target size: sources must not be mutated
// in place, which holds for decoded item icons.
type fittedImageCache struct {
	images map[fittedImageKey]*image.RGBA
}

type fittedImageKey struct {
	src           image.Image
	width, height int
}

// fittedImageCacheLimit bounds the cache; past it the cache starts over, which
// only costs one resample per icon after a large resize sweep.
const fittedImageCacheLimit = 1024 // theme:ok cache entry bound, not a UI size

func (c *fittedImageCache) fitted(img image.Image, width, height int) image.Image {
	bounds := img.Bounds()
	if width == bounds.Dx() && height == bounds.Dy() {
		return img
	}
	t := reflect.TypeOf(img)
	cacheable := c != nil && t.Kind() == reflect.Pointer && t.Comparable()
	key := fittedImageKey{src: img, width: width, height: height}
	if cacheable {
		if out := c.images[key]; out != nil {
			return out
		}
	}
	out := image.NewRGBA(image.Rect(0, 0, width, height))
	xdraw.NearestNeighbor.Scale(out, out.Bounds(), img, bounds, draw.Over, nil)
	if cacheable {
		if c.images == nil || len(c.images) >= fittedImageCacheLimit {
			c.images = make(map[fittedImageKey]*image.RGBA)
		}
		c.images[key] = out
	}
	return out
}

// drawFittedImageCached is drawFittedImage with the scaled copy kept in cache.
func drawFittedImageCached(canvas widget.Canvas, img image.Image, dst geometry.Rect, cache *fittedImageCache) {
	if canvas == nil || img == nil || dst.Width() < 1 || dst.Height() < 1 {
		return
	}
	canvas.DrawImage(cache.fitted(img, int(dst.Width()), int(dst.Height())), dst.Min)
}
