package rotheme

import (
	"image"
	"image/draw"
	"reflect"
	"sync"

	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"
	xdraw "golang.org/x/image/draw"
)

// fittedImageCacheLimit bounds the shared scaled-icon cache. Past it the
// cache starts over, which only costs one resample per icon after a large
// resize sweep.
const fittedImageCacheLimit = 1024 // theme:ok cache entry bound, not a UI size

type fittedImageKey struct {
	src           image.Image
	width, height int
}

var (
	fittedImageMu     sync.Mutex
	fittedImageImages = map[fittedImageKey]*image.RGBA{}
)

// FittedImage returns img scaled to width x height, reusing a process-wide
// cache so inventory, storage, and cart do not resample the same icon.
func FittedImage(img image.Image, width, height int) image.Image {
	if img == nil || width < 1 || height < 1 {
		return img
	}
	bounds := img.Bounds()
	if width == bounds.Dx() && height == bounds.Dy() {
		return img
	}
	t := reflect.TypeOf(img)
	cacheable := t.Kind() == reflect.Pointer && t.Comparable()
	key := fittedImageKey{src: img, width: width, height: height}
	if cacheable {
		fittedImageMu.Lock()
		if out := fittedImageImages[key]; out != nil {
			fittedImageMu.Unlock()
			return out
		}
		fittedImageMu.Unlock()
	}
	out := image.NewRGBA(image.Rect(0, 0, width, height))
	xdraw.NearestNeighbor.Scale(out, out.Bounds(), img, bounds, draw.Over, nil)
	if cacheable {
		fittedImageMu.Lock()
		if fittedImageImages == nil || len(fittedImageImages) >= fittedImageCacheLimit {
			fittedImageImages = make(map[fittedImageKey]*image.RGBA)
		}
		fittedImageImages[key] = out
		fittedImageMu.Unlock()
	}
	return out
}

// DrawFittedImage draws img inside dst. A resized window scales the cell, so
// the bitmap has to follow that rect instead of staying at its file size.
func DrawFittedImage(canvas widget.Canvas, img image.Image, dst geometry.Rect) {
	if canvas == nil || img == nil || dst.Width() < 1 || dst.Height() < 1 {
		return
	}
	canvas.DrawImage(FittedImage(img, int(dst.Width()), int(dst.Height())), dst.Min)
}
