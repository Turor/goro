//go:build shots

package ui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/gogpu/ui/offscreen"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/ui/rotheme"
)

func TestRenderLoginRememberShot(t *testing.T) {
	out := os.Getenv("GORO_SHOT_OUT")
	if out == "" {
		t.Fatal("GORO_SHOT_OUT is required")
	}
	_ = rotheme.Default
	ctx := client.Context{ScreenW: 1280, ScreenH: 720}
	window := NewLoginWindow(ctx, "hero", "secret-pass", true, true, LoginWindowCallbacks{})
	w, h := loginWindowSize()
	root := window.widgetTree()
	r := offscreen.NewRenderer(w+48, h+48, offscreen.WithBackground(widget.Color{R: 0.18, G: 0.19, B: 0.22, A: 1}), offscreen.WithScale(1))
	r.Render(root)
	img := r.Image()
	if img == nil {
		t.Fatal("nil login shot")
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	if nearlyBlankRGBA(img) {
		t.Fatal("login shot looks blank")
	}
	t.Logf("wrote %s %dx%d", out, img.Bounds().Dx(), img.Bounds().Dy())
}

func nearlyBlankRGBA(img *image.RGBA) bool {
	b := img.Bounds()
	if b.Dx() < 40 || b.Dy() < 40 {
		return true
	}
	var colored int
	for y := b.Min.Y; y < b.Max.Y; y += 4 {
		for x := b.Min.X; x < b.Max.X; x += 4 {
			c := img.RGBAAt(x, y)
			if c.A > 8 && (c.R < 40 || c.G < 40 || c.B < 40 || c.R > 80 || c.G > 80 || c.B > 80) {
				colored++
			}
		}
	}
	return colored < 20
}
