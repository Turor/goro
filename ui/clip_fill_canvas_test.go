package ui

import (
	"image"
	"testing"

	"github.com/gogpu/gg"
	"github.com/gogpu/ui/geometry"
	uirender "github.com/gogpu/ui/render"
	"github.com/gogpu/ui/uitest"
	"github.com/gogpu/ui/widget"
)

func TestClipFillCanvasInteriorMatchesFullRoundRect(t *testing.T) {
	const w, h = 200, 160
	bounds := geometry.NewRect(10, 8, 180, 144)
	const radius float32 = 6
	fill := widget.RGBA(0.2, 0.35, 0.5, 1)
	// Dirty patch well inside the rounded interior.
	clip := geometry.NewRect(40, 40, 36, 36)

	full := paintClipFill(w, h, bounds, radius, fill, clip, false)
	clipped := paintClipFill(w, h, bounds, radius, fill, clip, true)
	assertImagesEqual(t, clipped, full)
}

func TestClipFillCanvasCornerKeepsRoundedGeometry(t *testing.T) {
	const w, h = 200, 160
	bounds := geometry.NewRect(10, 8, 180, 144)
	const radius float32 = 6
	fill := widget.RGBA(0.2, 0.35, 0.5, 1)
	// Includes the top-left rounded corner.
	clip := geometry.NewRect(8, 6, 24, 24)

	full := paintClipFill(w, h, bounds, radius, fill, clip, false)
	clipped := paintClipFill(w, h, bounds, radius, fill, clip, true)
	assertImagesEqual(t, clipped, full)
}

func paintClipFill(w, h int, bounds geometry.Rect, radius float32, fill widget.Color, clip geometry.Rect, wrap bool) *image.RGBA {
	dc := gg.NewContext(w, h)
	dc.SetRGB(1, 1, 1)
	dc.Clear()
	c := uirender.NewCanvas(dc, w, h)
	c.PushClip(clip)
	if wrap {
		c = withClippedFills(c)
	}
	c.DrawRoundRect(bounds, fill, radius)
	c.PopClip()
	src := dc.Image()
	out := image.NewRGBA(src.Bounds())
	for y := src.Bounds().Min.Y; y < src.Bounds().Max.Y; y++ {
		for x := src.Bounds().Min.X; x < src.Bounds().Max.X; x++ {
			out.Set(x, y, src.At(x, y))
		}
	}
	return out
}

func assertImagesEqual(t *testing.T, got, want *image.RGBA) {
	t.Helper()
	if got.Bounds() != want.Bounds() {
		t.Fatalf("bounds %v vs %v", got.Bounds(), want.Bounds())
	}
	for y := got.Bounds().Min.Y; y < got.Bounds().Max.Y; y++ {
		for x := got.Bounds().Min.X; x < got.Bounds().Max.X; x++ {
			a, b := got.RGBAAt(x, y), want.RGBAAt(x, y)
			if a != b && !closeRGBA(a, b) {
				t.Fatalf("pixel (%d,%d) = %v, want %v", x, y, a, b)
			}
		}
	}
}

func TestFillIsInterior(t *testing.T) {
	bounds := geometry.NewRect(0, 0, 100, 80)
	if !fillIsInterior(bounds, geometry.NewRect(20, 20, 10, 10), 6) {
		t.Fatal("interior patch should be treated as sharp")
	}
	if fillIsInterior(bounds, geometry.NewRect(0, 0, 10, 10), 6) {
		t.Fatal("corner patch must keep rounded geometry")
	}
}

func TestClipFillCanvasPreservesStyledTextDrawer(t *testing.T) {
	var canvas widget.Canvas = withClippedFills(&uitest.MockCanvas{})
	if _, ok := canvas.(widget.StyledTextDrawer); !ok {
		t.Fatal("clipped canvas dropped StyledTextDrawer")
	}
}
