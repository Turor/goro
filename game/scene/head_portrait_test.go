package scene

import (
	"image"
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

func TestFitSpriteBustKeepsHeadInFrameAndClipsTheTorso(t *testing.T) {
	const size = 64
	src := render.NewImage(80, 120)
	// Head 20x20 at y=10..30, torso 24x50 at y=30..80, feet origin at y=80.
	// A tall hat sits at y=0..10 above the head.
	for y := 0; y < 10; y++ {
		for x := 36; x < 44; x++ {
			src.RGBA().Set(x, y, color.RGBA{R: 40, G: 80, B: 200, A: 255})
		}
	}
	for y := 10; y < 30; y++ {
		for x := 30; x < 50; x++ {
			src.RGBA().Set(x, y, color.RGBA{R: 200, G: 160, B: 80, A: 255})
		}
	}
	for y := 30; y < 80; y++ {
		for x := 28; x < 52; x++ {
			src.RGBA().Set(x, y, color.RGBA{R: 40, G: 120, B: 60, A: 255})
		}
	}
	head := image.Rect(30, 0, 50, 30) // hat + head
	out := FitSpriteBust(src, 40, 80, head, size, BustPortraitInset)
	if out == nil {
		t.Fatal("expected a bust portrait")
	}
	img := render.NewImageFromImage(out)
	got := VisibleImageBounds(img)
	if got.Empty() {
		t.Fatal("bust portrait has no visible pixels")
	}
	if got.Min.Y > BustPortraitInset+1 {
		t.Fatalf("head/hat top = %d, want near the top inset %d", got.Min.Y, BustPortraitInset)
	}
	// The hat is blue; it must appear near the top of the frame (not clipped away).
	if !colorPresent(img, color.RGBA{R: 40, G: 80, B: 200, A: 255}) {
		t.Fatal("tall headgear is missing from the bust")
	}
	if !colorPresent(img, color.RGBA{R: 200, G: 160, B: 80, A: 255}) {
		t.Fatal("head is missing from the bust")
	}
	if !colorPresent(img, color.RGBA{R: 40, G: 120, B: 60, A: 255}) {
		t.Fatal("torso is not visible in the bust")
	}
	// The source sprite is taller than a head-scaled frame, so the feet are clipped.
	// Destination y of source y=80 (feet) must fall at or past the frame bottom.
	// Recover scale from the fitted head height (30px into avail).
	if got.Max.Y < size-2 {
		t.Fatalf("visible bottom %d, want the torso to reach the frame edge so it can clip", got.Max.Y)
	}
	rgba := img.RGBA()
	// Pixels at the very bottom of the frame should be torso (green), not empty padding.
	bottomFilled := false
	for x := 0; x < size; x++ {
		if rgba.RGBAAt(x, size-1).A != 0 || (size > 1 && rgba.RGBAAt(x, size-2).A != 0) {
			bottomFilled = true
			break
		}
	}
	if !bottomFilled {
		t.Fatal("frame bottom is empty; the torso should be clipped by the bottom edge")
	}
}

func TestFitSpriteBustScalesDownSoTallHeadgearFits(t *testing.T) {
	const size = 32
	src := render.NewImage(40, 80)
	// Short head without a hat.
	for y := 30; y < 45; y++ {
		for x := 15; x < 25; x++ {
			src.RGBA().Set(x, y, color.RGBA{R: 200, G: 160, B: 80, A: 255})
		}
	}
	for y := 45; y < 70; y++ {
		for x := 14; x < 26; x++ {
			src.RGBA().Set(x, y, color.RGBA{R: 40, G: 120, B: 60, A: 255})
		}
	}
	plain := FitSpriteBust(src, 20, 70, image.Rect(15, 30, 25, 45), size, BustPortraitInset)
	// Add a tall hat above the head.
	for y := 0; y < 30; y++ {
		for x := 17; x < 23; x++ {
			src.RGBA().Set(x, y, color.RGBA{R: 40, G: 80, B: 200, A: 255})
		}
	}
	tall := FitSpriteBust(src, 20, 70, image.Rect(15, 0, 25, 45), size, BustPortraitInset)
	if plain == nil || tall == nil {
		t.Fatal("expected both portraits")
	}
	tallImg := render.NewImageFromImage(tall)
	got := VisibleImageBounds(tallImg)
	if got.Min.Y > BustPortraitInset+1 {
		t.Fatalf("tall headgear top = %d, want in frame near inset %d", got.Min.Y, BustPortraitInset)
	}
	if !colorPresent(tallImg, color.RGBA{R: 40, G: 80, B: 200, A: 255}) {
		t.Fatal("tall headgear was clipped out of the frame")
	}
	if !colorPresent(tallImg, color.RGBA{R: 200, G: 160, B: 80, A: 255}) {
		t.Fatal("face is missing under the tall headgear")
	}
	// The taller hat must shrink the scale, so the unhatted face fills more of the frame
	// vertically than the hatted face.
	plainHead := countApprox(render.NewImageFromImage(plain), color.RGBA{R: 200, G: 160, B: 80, A: 255})
	tallHead := countApprox(tallImg, color.RGBA{R: 200, G: 160, B: 80, A: 255})
	if tallHead >= plainHead {
		t.Fatalf("tall headgear did not shrink the face (plain=%d tall=%d)", plainHead, tallHead)
	}
}

func TestFitSpriteBustEstimatesHeadBoundsWhenEmpty(t *testing.T) {
	src := render.NewImage(40, 80)
	for y := 20; y < 70; y++ {
		for x := 15; x < 25; x++ {
			src.RGBA().Set(x, y, color.RGBA{R: 10, G: 20, B: 30, A: 255})
		}
	}
	out := FitSpriteBust(src, 20, 70, image.Rectangle{}, 32, 2)
	if out == nil {
		t.Fatal("expected a bust from estimated head bounds")
	}
	got := VisibleImageBounds(render.NewImageFromImage(out))
	if got.Empty() || got.Dx() < 8 || got.Dy() < 8 {
		t.Fatalf("estimated bust is empty or tiny: %v", got)
	}
}

func colorPresent(img *render.Image, want color.RGBA) bool {
	rgba := img.RGBA()
	if rgba == nil {
		return false
	}
	bounds := rgba.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			got := rgba.RGBAAt(x, y)
			if similarRGBA(got, want) {
				return true
			}
		}
	}
	return false
}

func countApprox(img *render.Image, want color.RGBA) int {
	rgba := img.RGBA()
	if rgba == nil {
		return 0
	}
	n := 0
	bounds := rgba.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if similarRGBA(rgba.RGBAAt(x, y), want) {
				n++
			}
		}
	}
	return n
}

func similarRGBA(got, want color.RGBA) bool {
	if got.A == 0 || want.A == 0 {
		return got.A == 0 && want.A == 0
	}
	return abs8(got.R, want.R) <= 40 && abs8(got.G, want.G) <= 40 && abs8(got.B, want.B) <= 40
}

func abs8(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}
