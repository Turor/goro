package res

import (
	"bytes"
	"image"
	"image/color"
	"testing"
)

func TestIconUpscalingDefaultsOffAndLeavesSourceUnchanged(t *testing.T) {
	src := solidIcon(2, 2, color.NRGBA{R: 10, G: 20, B: 30, A: 255})
	before := bytes.Clone(src.Pix)
	manager := &Manager{}
	if manager.IconUpscaling() {
		t.Fatal("icon upscaling must default off")
	}
	calls := 0
	got := manager.CachedIconUpscale(src, func(img image.Image) image.Image {
		calls++
		return image.NewNRGBA(image.Rect(0, 0, 4, 4))
	})
	if calls != 1 || got == src || got.Bounds() != image.Rect(0, 0, 4, 4) {
		t.Fatalf("first cache fill failed: calls=%d bounds=%v", calls, got.Bounds())
	}
	if again := manager.CachedIconUpscale(src, func(image.Image) image.Image {
		t.Fatal("upscale ran again")
		return nil
	}); again != got {
		t.Fatal("cached result was not reused")
	}
	if !bytes.Equal(before, src.Pix) {
		t.Fatal("upscale modified the shared source")
	}
}

func TestSetIconUpscalingRoundTrip(t *testing.T) {
	var manager *Manager
	manager.SetIconUpscaling(true)
	if manager.IconUpscaling() {
		t.Fatal("nil manager must stay off")
	}
	manager = &Manager{}
	if manager.IconUpscaling() {
		t.Fatal("new manager must default off")
	}
	manager.SetIconUpscaling(true)
	if !manager.IconUpscaling() {
		t.Fatal("enabled flag was not stored")
	}
	manager.SetIconUpscaling(false)
	if manager.IconUpscaling() {
		t.Fatal("disabled flag was not stored")
	}
}

func TestCachedIconUpscaleNilArgs(t *testing.T) {
	src := solidIcon(1, 1, color.NRGBA{A: 255})
	if got := (*Manager)(nil).CachedIconUpscale(src, func(image.Image) image.Image {
		t.Fatal("nil manager must not upscale")
		return nil
	}); got != src {
		t.Fatal("nil manager changed the image")
	}
	manager := &Manager{}
	if got := manager.CachedIconUpscale(nil, func(image.Image) image.Image {
		t.Fatal("nil image must not upscale")
		return src
	}); got != nil {
		t.Fatal("nil image was upscaled")
	}
}

func solidIcon(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}
