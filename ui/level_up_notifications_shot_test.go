//go:build shots

package ui

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/gogpu/ui/offscreen"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/ui/rotheme"
)

func TestRenderLevelUpNotificationResizeGripShot(t *testing.T) {
	out := os.Getenv("GORO_SHOT_OUT")
	if out == "" {
		t.Fatal("GORO_SHOT_OUT is required")
	}

	before := renderLevelUpOverlay(t, false)
	after := renderLevelUpOverlay(t, true)
	gap, pad, labelH := 24, 16, 8
	cell := before.Bounds().Dx()
	w := pad*2 + cell*2 + gap
	h := pad*2 + cell + labelH
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 46, G: 48, B: 56, A: 255})
		}
	}
	draw.Draw(img, before.Bounds().Add(image.Pt(pad, pad+labelH)), before, before.Bounds().Min, draw.Src)
	draw.Draw(img, after.Bounds().Add(image.Pt(pad+cell+gap, pad+labelH)), after, after.Bounds().Min, draw.Src)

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
	t.Logf("wrote %s %dx%d", out, img.Bounds().Dx(), img.Bounds().Dy())
}

func renderLevelUpOverlay(t *testing.T, hideGrip bool) *image.RGBA {
	t.Helper()
	icon := newLevelUpNotificationWidget(nil)
	var root widget.Widget
	if hideGrip {
		root = positionedFixedWidget(icon, 0, 0, levelUpNotificationDefaultSize, levelUpNotificationDefaultSize)
	} else {
		root = positionedWidget(icon, 0, 0, levelUpNotificationDefaultSize, levelUpNotificationDefaultSize)
	}
	size := levelUpNotificationDefaultSize
	r := offscreen.NewRenderer(size, size, offscreen.WithBackground(widget.Color{R: 0.18, G: 0.19, B: 0.22, A: 1}), offscreen.WithScale(1))
	r.Render(root)
	img := r.Image()
	if img == nil {
		t.Fatal("nil level-up shot")
	}
	out := image.NewRGBA(img.Bounds())
	draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
	grip := windowResizeGrip
	if grip < 1 {
		t.Fatal("resize grip size is zero")
	}
	sample := out.RGBAAt(out.Bounds().Max.X-grip/2, out.Bounds().Max.Y-grip/2)
	want := rotheme.Default.Colors.ButtonBorder
	gotGrip := colorsClose(sample, color.RGBA{
		R: uint8(want.R*255 + 0.5),
		G: uint8(want.G*255 + 0.5),
		B: uint8(want.B*255 + 0.5),
		A: 255,
	})
	if hideGrip && gotGrip {
		t.Fatalf("fixed icon still shows a resize grip at %+v", sample)
	}
	if !hideGrip && !gotGrip {
		t.Fatalf("resizable overlay is missing a resize grip at %+v, want button border", sample)
	}
	return out
}

func colorsClose(got, want color.RGBA) bool {
	dr := abs8(got.R, want.R)
	dg := abs8(got.G, want.G)
	db := abs8(got.B, want.B)
	return dr+dg+db < 80
}

func abs8(a, b uint8) int {
	d := int(a) - int(b)
	if d < 0 {
		return -d
	}
	return d
}
