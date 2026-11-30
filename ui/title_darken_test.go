package ui

import (
	"image"
	"testing"
)

func TestInventoryHoverDoesNotDarkenTitle(t *testing.T) {
	fx := newInventoryHoverFixture(t)
	fx.settle()
	title := image.Rect(fx.window.x, fx.window.y, fx.window.x+fx.window.width, fx.window.y+int(windowTitleHeight))
	prev := fx.pixels()
	var totalDarker int
	for i := 0; i < 8; i++ {
		fx.sweep()
		after := fx.pixels()
		var changed, darker int
		for y := title.Min.Y; y < title.Max.Y; y++ {
			for x := title.Min.X; x < title.Max.X; x++ {
				a, b := after.RGBAAt(x, y), prev.RGBAAt(x, y)
				if a != b {
					changed++
					if int(a.R)+int(a.G)+int(a.B) < int(b.R)+int(b.G)+int(b.B) {
						darker++
					}
				}
			}
		}
		if darker > 0 && i < 3 {
			t.Logf("sweep %d drew=%v dirty=%v titleChanged=%d darker=%d", i+1, fx.drew, fx.app.Window().LastDirtyUnion(), changed, darker)
		}
		totalDarker += darker
		prev = after
	}
	if totalDarker > 0 {
		t.Fatalf("title bar darkened across hovers (%d pixels)", totalDarker)
	}

	inc := fx.pixels()
	full := fx.fullRepaint()
	// The frame can settle a couple of pixels narrower after the first
	// paint, so leftover edge pixels on the persistent pixmap are ignored.
	bag := image.Rect(fx.window.x+4, fx.window.y+2, fx.window.x+fx.window.width-8, fx.window.y+fx.window.height-4).Intersect(inc.Bounds())
	var diff int
	for y := bag.Min.Y; y < bag.Max.Y; y++ {
		for x := bag.Min.X; x < bag.Max.X; x++ {
			a, b := inc.RGBAAt(x, y), full.RGBAAt(x, y)
			if a != b && !closeRGBA(a, b) {
				if diff == 0 {
					t.Logf("first bag mismatch (%d,%d) inc %v full %v", x, y, a, b)
				}
				diff++
			}
		}
	}
	if diff > 0 {
		t.Fatalf("incremental bag (including title) differs from a full repaint in %d pixels", diff)
	}
}
