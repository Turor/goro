package ui

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"github.com/kivutar/goro/res"
)

func TestApplyIconUpscalingFollowsSettingAndCaches(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	want := color.NRGBA{R: 200, G: 80, B: 40, A: 255}
	for y := range 2 {
		for x := range 3 {
			src.SetNRGBA(x, y, want)
		}
	}
	before := bytes.Clone(src.Pix)
	manager := &res.Manager{}

	if got := ApplyIconUpscaling(manager, src); got != src {
		t.Fatal("disabled upscaling changed the icon")
	}

	manager.SetIconUpscaling(true)
	upscaled := ApplyIconUpscaling(manager, src)
	if upscaled == src || upscaled.Bounds() != image.Rect(0, 0, 6, 4) {
		t.Fatalf("upscaled bounds = %v", upscaled.Bounds())
	}
	if ApplyIconUpscaling(manager, src) != upscaled {
		t.Fatal("second draw did not reuse the cached icon")
	}
	if !bytes.Equal(before, src.Pix) {
		t.Fatal("upscaling modified the shared source")
	}

	manager.SetIconUpscaling(false)
	if got := ApplyIconUpscaling(manager, src); got != src {
		t.Fatal("disabling upscaling did not return the original icon")
	}

	if ApplyIconUpscaling(manager, res.MissingCheckerboard()).Bounds() != res.MissingCheckerboard().Bounds() {
		t.Fatal("missing placeholder must not be upscaled")
	}
	if ApplyIconUpscaling(nil, src) != src {
		t.Fatal("nil manager changed the icon")
	}
}
