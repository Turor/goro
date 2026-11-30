package scene

import (
	"image/color"
	"testing"

	"github.com/kivutar/goro/render"
)

func TestFitSpritePortraitCentersAnchorAndKeepsTheFaceInFrame(t *testing.T) {
	const size = 64
	src := render.NewImage(80, 80)
	// Opaque 20x30 block whose ACT origin is at (40, 50): 10px left, 10px right,
	// 20px of head above the neck, 10px of chin below.
	for y := 30; y < 60; y++ {
		for x := 30; x < 50; x++ {
			src.RGBA().Set(x, y, color.RGBA{R: 200, G: 160, B: 80, A: 255})
		}
	}
	anchorX, anchorY := 40.0, 50.0
	out := FitSpritePortrait(src, anchorX, anchorY, size, headPortraitInset)
	if out == nil {
		t.Fatal("expected a portrait")
	}
	got := VisibleImageBounds(render.NewImageFromImage(out))
	if got.Empty() {
		t.Fatal("portrait has no visible pixels")
	}
	if got.Min.X < 0 || got.Min.Y < 0 || got.Max.X > size || got.Max.Y > size {
		t.Fatalf("visible bounds %v leave the frame", got)
	}
	// Horizontal centre of the neck should be near the frame centre.
	scale := float64(got.Dx()) / 20
	neckX := (float64(size)/2 - 40*scale) + 40*scale
	// After translation, source x=anchorX maps to dest x ≈ size/2 when room allows.
	// Recover dest neck from the visible box: 10 source px on each side of the neck.
	destNeckX := float64(got.Min.X) + float64(got.Dx())/2
	if diff := destNeckX - float64(size)/2; diff < -2 || diff > 2 {
		t.Fatalf("neck x = %.1f, want centred in %d (diff %.1f); bounds=%v", destNeckX, size, diff, got)
	}
	// Vertical: the chin sits on the bottom inset, not floating in the middle.
	if got.Max.Y < size-headPortraitInset-2 {
		t.Fatalf("visible bottom %d, want near the frame bottom %d", got.Max.Y, size-headPortraitInset)
	}
	_ = neckX
	_ = anchorY
}

func TestFitSpritePortraitUsesTheVisibleRegionNotTransparentPadding(t *testing.T) {
	src := render.NewImage(40, 40)
	for y := 20; y < 36; y++ {
		for x := 20; x < 36; x++ {
			src.RGBA().Set(x, y, color.RGBA{R: 10, G: 20, B: 30, A: 255})
		}
	}
	out := FitSpritePortrait(src, 28, 28, 32, 2)
	if out == nil {
		t.Fatal("expected a portrait")
	}
	got := VisibleImageBounds(render.NewImageFromImage(out))
	if got.Dx() < 20 || got.Dy() < 20 {
		t.Fatalf("visible size %v, want the 16px source block scaled up, not lost to padding", got)
	}
}
