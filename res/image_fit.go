package res

import (
	"image"

	xdraw "golang.org/x/image/draw"
)

// FitImage scales src into a width x height picture, keeping its aspect ratio
// and centring it on a transparent background. It resamples with Catmull-Rom,
// so a large illustration shrunk for a tooltip or a pane stays smooth instead
// of the aliasing a nearest or bilinear sample gives at a 2-4x reduction.
func FitImage(src image.Image, width, height int) *image.RGBA {
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	if src == nil {
		return dst
	}
	b := src.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		return dst
	}
	w, h := width, b.Dy()*width/b.Dx()
	if h > height {
		w, h = b.Dx()*height/b.Dy(), height
	}
	w, h = max(w, 1), max(h, 1)
	x, y := (width-w)/2, (height-h)/2
	xdraw.CatmullRom.Scale(dst, image.Rect(x, y, x+w, y+h), src, b, xdraw.Src, nil)
	return dst
}
