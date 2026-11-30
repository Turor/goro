package ui

import (
	"image"
	"image/color"
	"testing"

	"github.com/kivutar/goro/ui/rotheme"
)

func TestSharedFittedImageCacheReusesScaledIcon(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 24, 24))
	src.Set(0, 0, color.RGBA{R: 200, G: 10, B: 10, A: 255})
	a := rotheme.FittedImage(src, 48, 48)
	b := rotheme.FittedImage(src, 48, 48)
	if a != b {
		t.Fatal("expected inventory/storage/cart to share the same scaled icon")
	}
	if a.Bounds().Dx() != 48 || a.Bounds().Dy() != 48 {
		t.Fatalf("scaled size %v", a.Bounds())
	}
}
