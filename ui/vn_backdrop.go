package ui

import (
	"image"
	"image/color"
	"math"
	"strings"
	"sync"

	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"
)

// Backdrop pattern names for the vn_dialog backdrop_pattern token.
const (
	vnBackdropPatternNone    = "none"    // gradient only
	vnBackdropPatternLines   = "lines"   // diagonal lines
	vnBackdropPatternDots    = "dots"    // staggered dots
	vnBackdropPatternLattice = "lattice" // crossed diagonals: a diamond lattice
)

// vnBackdropPatternKind normalises the backdrop_pattern token. Anything it
// does not know draws no pattern.
func vnBackdropPatternKind(name string) string {
	switch kind := strings.ToLower(strings.TrimSpace(name)); kind {
	case vnBackdropPatternLines, vnBackdropPatternDots, vnBackdropPatternLattice:
		return kind
	}
	return vnBackdropPatternNone
}

// vnBackdropStyle is everything that shapes a generated backdrop. It is
// comparable and doubles as the cache key, so a theme change (new colours) or a
// token edit produces a new image and nothing else does.
type vnBackdropStyle struct {
	Top          color.RGBA // gradient colour at the top edge
	Bottom       color.RGBA // gradient colour at the bottom edge
	Pattern      string     // vnBackdropPattern* name
	PatternColor color.RGBA
	PatternAlpha float32 // pattern strength, 0..1
	PatternScale int     // pattern cell size in pixels
	Overlay      float32 // bottom darkening strength, 0..1
	Vignette     float32 // edge darkening strength, 0..1
}

func vnBackdropCurrentStyle() vnBackdropStyle {
	return vnBackdropStyle{
		Top:          vnBackdropGradientTop,
		Bottom:       vnBackdropGradientBottom,
		Pattern:      vnBackdropPatternKind(vnBackdropPattern),
		PatternColor: vnBackdropPatternColor,
		PatternAlpha: vnBackdropPatternAlpha,
		PatternScale: vnBackdropPatternScale,
		Overlay:      vnBackdropOverlay,
		Vignette:     vnBackdropVignette,
	}
}

type vnBackdropCacheKey struct {
	w, h  int
	style vnBackdropStyle
}

var vnBackdropCache = struct {
	sync.Mutex
	images map[vnBackdropCacheKey]*image.RGBA
}{images: map[vnBackdropCacheKey]*image.RGBA{}}

// vnBackdropCacheLimit bounds the cached images: a few frame sizes times a few
// themes. The cache is dropped when it fills up.
const vnBackdropCacheLimit = 24 // theme:ok cache size

// vnBackdropReset drops every cached backdrop (tests).
func vnBackdropReset() {
	vnBackdropCache.Lock()
	vnBackdropCache.images = map[vnBackdropCacheKey]*image.RGBA{}
	vnBackdropCache.Unlock()
}

// vnBackdropFrameImage returns the themed backdrop for one portrait frame
// interior of w x h pixels, generating it the first time a (size, style) pair
// is seen. The result is cached; callers must not modify it.
func vnBackdropFrameImage(w, h int) *image.RGBA {
	if w <= 0 || h <= 0 {
		return nil
	}
	id := vnBackdropCacheKey{w: w, h: h, style: vnBackdropCurrentStyle()}
	vnBackdropCache.Lock()
	img, ok := vnBackdropCache.images[id]
	vnBackdropCache.Unlock()
	if ok {
		return img
	}
	img = vnBackdropCompose(w, h, id.style)
	vnBackdropCache.Lock()
	if len(vnBackdropCache.images) >= vnBackdropCacheLimit {
		vnBackdropCache.images = map[vnBackdropCacheKey]*image.RGBA{}
	}
	vnBackdropCache.images[id] = img
	vnBackdropCache.Unlock()
	return img
}

// vnBackdropCompose draws the gradient, then the pattern, then the vignette and
// the bottom overlay.
func vnBackdropCompose(w, h int, style vnBackdropStyle) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	vnBackdropGradient(dst, style)
	vnBackdropDrawPattern(dst, style)
	vnBackdropShade(dst, style)
	return dst
}

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func vnMixChannel(a, b uint8, t float32) uint8 {
	return uint8(float32(a) + (float32(b)-float32(a))*clamp01(t) + 0.5) // theme:ok rounding
}

func vnMixColor(a, b color.RGBA, t float32) color.RGBA {
	return color.RGBA{R: vnMixChannel(a.R, b.R, t), G: vnMixChannel(a.G, b.G, t), B: vnMixChannel(a.B, b.B, t), A: 255} // theme:ok opaque
}

// vnBackdropGradient paints the vertical gradient from the top to the bottom
// colour. The backdrop is always opaque.
func vnBackdropGradient(dst *image.RGBA, style vnBackdropStyle) {
	b := dst.Bounds()
	for y := 0; y < b.Dy(); y++ {
		t := float32(0)
		if b.Dy() > 1 {
			t = float32(y) / float32(b.Dy()-1)
		}
		row := vnMixColor(style.Top, style.Bottom, t)
		for x := 0; x < b.Dx(); x++ {
			dst.SetRGBA(x, y, row)
		}
	}
}

// vnBackdropPatternCoverage returns how much of the pixel (x, y) the pattern
// covers, 0..1, with about one pixel of anti-aliasing. scale is the cell size.
func vnBackdropPatternCoverage(kind string, x, y, scale int) float32 {
	if scale < 1 {
		return 0
	}
	cell := float64(scale)
	px, py := float64(x)+0.5, float64(y)+0.5 // theme:ok pixel centre
	switch kind {
	case vnBackdropPatternLines:
		return vnBackdropLineCoverage(px+py, cell)
	case vnBackdropPatternLattice:
		return max(vnBackdropLineCoverage(px+py, cell), vnBackdropLineCoverage(px-py, cell))
	case vnBackdropPatternDots:
		row := math.Floor(py / cell)
		offset := 0.0
		if int(row)%2 != 0 { // theme:ok stagger odd rows
			offset = cell / 2 // theme:ok half a cell
		}
		cx := math.Floor((px-offset)/cell)*cell + offset + cell/2 // theme:ok cell centre
		cy := row*cell + cell/2                                   // theme:ok cell centre
		radius := math.Max(1, cell*vnBackdropDotRadius)
		dist := math.Hypot(px-cx, py-cy)
		return float32(math.Min(1, math.Max(0, radius+0.5-dist))) // theme:ok half-pixel edge
	}
	return 0
}

// vnBackdropDotRadius is the dot radius as a fraction of the cell size.
const vnBackdropDotRadius = 0.1 // theme:ok pattern proportion

// vnBackdropLineWidth is the stroke width of lines and lattice, in pixels
// measured across the line.
const vnBackdropLineWidth = 1.0 // theme:ok hairline

// vnBackdropLineCoverage is the coverage of a family of 45 degree lines where
// the diagonal coordinate d (x+y or x-y) is a multiple of cell. The distance
// to the nearest line across the line is that offset divided by sqrt(2).
func vnBackdropLineCoverage(d, cell float64) float32 {
	off := math.Mod(d, cell)
	if off < 0 {
		off += cell
	}
	off = math.Min(off, cell-off) / math.Sqrt2
	return float32(math.Min(1, math.Max(0, vnBackdropLineWidth/2+0.5-off))) // theme:ok half-pixel edge
}

// vnBackdropDrawPattern lays the repeating pattern over the gradient in the
// pattern colour at the configured strength.
func vnBackdropDrawPattern(dst *image.RGBA, style vnBackdropStyle) {
	if style.Pattern == vnBackdropPatternNone || style.PatternAlpha <= 0 || style.PatternColor.A == 0 {
		return
	}
	strength := clamp01(style.PatternAlpha) * float32(style.PatternColor.A) / 255 // theme:ok channel scale
	opaque := style.PatternColor
	opaque.A = 255 // theme:ok opaque
	b := dst.Bounds()
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			cov := vnBackdropPatternCoverage(style.Pattern, x, y, style.PatternScale)
			if cov <= 0 {
				continue
			}
			dst.SetRGBA(x, y, vnMixColor(dst.RGBAAt(x, y), opaque, strength*cov))
		}
	}
}

// vnBackdropShade applies the always-on legibility layers: a vignette toward
// the frame edges and a gradient that darkens the lower part of the frame
// where the sprite stands.
func vnBackdropShade(dst *image.RGBA, style vnBackdropStyle) {
	if style.Overlay <= 0 && style.Vignette <= 0 {
		return
	}
	shade := vnMixColor(style.Bottom, color.RGBA{A: 255}, vnBackdropShadeDepth) // theme:ok black
	b := dst.Bounds()
	w, h := b.Dx(), b.Dy()
	for y := 0; y < h; y++ {
		ty := float32(0)
		if h > 1 {
			ty = float32(y) / float32(h-1)
		}
		dy := ty*2 - 1 // theme:ok centre
		for x := 0; x < w; x++ {
			tx := float32(0)
			if w > 1 {
				tx = float32(x) / float32(w-1)
			}
			dx := tx*2 - 1 // theme:ok centre
			c := dst.RGBAAt(x, y)
			if style.Vignette > 0 {
				c = vnMixColor(c, shade, style.Vignette*(dx*dx+dy*dy)/2) // theme:ok mean of squares
			}
			if style.Overlay > 0 {
				c = vnMixColor(c, shade, style.Overlay*ty)
			}
			dst.SetRGBA(x, y, c)
		}
	}
}

// vnBackdropShadeDepth is how far the shade colour sits from the gradient's
// bottom colour toward black.
const vnBackdropShadeDepth float32 = 0.8 // theme:ok shade derived from the gradient

// drawBackdrop fills a portrait frame interior with the themed backdrop before
// the sprite is drawn on top.
func (w *vnBandWidget) drawBackdrop(canvas widget.Canvas, inner geometry.Rect) {
	if vnBackdropEnabled == 0 {
		return
	}
	img := vnBackdropFrameImage(int(inner.Width()), int(inner.Height()))
	if img == nil {
		return
	}
	canvas.DrawImage(img, inner.Min)
}
