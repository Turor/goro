package sprites

import (
	"image"
	"image/color"
	"testing"

	"github.com/kivutar/goro/game/scene"
	"github.com/kivutar/goro/render"
)

func TestUpscaleBillboardStillDoublesImageAndAnchors(t *testing.T) {
	src := render.NewImage(8, 8)
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			src.RGBA().Set(x, y, color.RGBA{R: 200, G: 40, B: 40, A: 255})
		}
	}
	src.RGBA().Set(3, 3, color.RGBA{R: 40, G: 200, B: 40, A: 255})
	billboard := &scene.Billboard{Image: src, AnchorX: 4, AnchorY: 7}
	got := UpscaleBillboardStill(billboard)
	if got == nil || got.Image == nil {
		t.Fatal("expected an upscaled billboard")
	}
	if got == billboard || got.Image == src {
		t.Fatal("upscale must not mutate the original billboard")
	}
	if got.Image.Bounds().Dx() != 16 || got.Image.Bounds().Dy() != 16 {
		t.Fatalf("upscaled bounds = %v, want 16x16", got.Image.Bounds())
	}
	if got.AnchorX != 8 || got.AnchorY != 14 {
		t.Fatalf("upscaled anchors = (%.1f,%.1f), want (8,14)", got.AnchorX, got.AnchorY)
	}
}

func TestFitSpriteBustUsesUpscaledSource(t *testing.T) {
	src := render.NewImage(40, 80)
	for y := 10; y < 30; y++ {
		for x := 15; x < 25; x++ {
			src.RGBA().Set(x, y, color.RGBA{R: 200, G: 160, B: 80, A: 255})
		}
	}
	for y := 30; y < 70; y++ {
		for x := 14; x < 26; x++ {
			src.RGBA().Set(x, y, color.RGBA{R: 40, G: 120, B: 60, A: 255})
		}
	}
	head := image.Rect(15, 10, 25, 30)
	plain := scene.FitSpriteBust(src, 20, 70, head, 64, scene.BustPortraitInset)
	billboard := UpscaleBillboardStill(&scene.Billboard{Image: src, AnchorX: 20, AnchorY: 70})
	sx, sy := BillboardUpscaleFactors(&scene.Billboard{Image: src}, billboard)
	upHead := image.Rect(int(float64(head.Min.X)*sx), int(float64(head.Min.Y)*sy), int(float64(head.Max.X)*sx), int(float64(head.Max.Y)*sy))
	up := scene.FitSpriteBust(billboard.Image, billboard.AnchorX, billboard.AnchorY, upHead, 64, scene.BustPortraitInset)
	if plain == nil || up == nil {
		t.Fatal("expected both busts")
	}
	if plain.Bounds() != image.Rect(0, 0, 64, 64) || up.Bounds() != image.Rect(0, 0, 64, 64) {
		t.Fatalf("bounds plain=%v up=%v, want 64x64", plain.Bounds(), up.Bounds())
	}
	if imagesEqual(plain, up) {
		t.Fatal("upscaling the source did not change the fitted bust")
	}
}

func imagesEqual(a, b image.Image) bool {
	if a == nil || b == nil || a.Bounds() != b.Bounds() {
		return false
	}
	bounds := a.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			ar, ag, ab, aa := a.At(x, y).RGBA()
			br, bg, bb, ba := b.At(x, y).RGBA()
			if ar != br || ag != bg || ab != bb || aa != ba {
				return false
			}
		}
	}
	return true
}
