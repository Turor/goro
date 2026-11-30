//go:build shots

package game

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/kivutar/goro/client"
	gameui "github.com/kivutar/goro/ui"
	"github.com/kivutar/goro/ui/rotheme"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

func TestDescContrastContactSheet(t *testing.T) {
	out := os.Getenv("GORO_SHOT_OUT")
	if out == "" {
		t.Fatal("GORO_SHOT_OUT is required")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := rotheme.SetTheme(rotheme.DefaultThemeID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := rotheme.SetTheme(rotheme.DefaultThemeID); err != nil {
			t.Errorf("restore default theme: %v", err)
		}
	})

	ctx := client.Context{Session: shotSession(), ScreenW: 1280, ScreenH: 720}
	ids := rotheme.BuiltinThemeIDs()
	tag := os.Getenv("GORO_SHOT_TAG")
	if tag == "" {
		tag = "after"
	}
	images := make([]labeledDescShot, 0, len(ids))
	for _, id := range ids {
		if _, err := rotheme.SetTheme(id); err != nil {
			t.Fatalf("SetTheme(%s): %v", id, err)
		}
		info := &gameui.ItemInfoWindow{}
		info.ShotOpenDescription(ctx, "Red Potion", gameui.ShotItemInfoSample())
		iw, ih := info.ShotItemInfoSize()
		path := filepath.Join(out, tag+"-"+id+".png")
		writeShot(t, path, info.ShotWidget(ctx), iw+48, ih+48)
		images = append(images, labeledDescShot{label: id, img: loadPNG(t, path)})
	}
	sheet := composeDescContactSheet(images)
	sheetPath := filepath.Join(out, tag+"-contact.png")
	if err := writePNG(sheetPath, sheet); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s %dx%d", sheetPath, sheet.Bounds().Dx(), sheet.Bounds().Dy())
}

func loadPNG(t *testing.T, path string) *image.RGBA {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if rgba, ok := img.(*image.RGBA); ok {
		return rgba
	}
	b := img.Bounds()
	out := image.NewRGBA(b)
	draw.Draw(out, b, img, b.Min, draw.Src)
	return out
}

type labeledDescShot struct {
	label string
	img   *image.RGBA
}

func composeDescContactSheet(shots []labeledDescShot) *image.RGBA {
	const pad = 16
	const labelH = 22
	n := len(shots)
	cols := n
	if cols > 5 {
		cols = 5
	}
	rows := (n + cols - 1) / cols
	cellW, cellH := 0, 0
	for _, shot := range shots {
		b := shot.img.Bounds()
		if b.Dx() > cellW {
			cellW = b.Dx()
		}
		if b.Dy() > cellH {
			cellH = b.Dy()
		}
	}
	out := image.NewRGBA(image.Rect(0, 0, cols*(cellW+pad)+pad, rows*(cellH+labelH+pad)+pad))
	draw.Draw(out, out.Bounds(), &image.Uniform{C: color.RGBA{R: 24, G: 24, B: 28, A: 255}}, image.Point{}, draw.Src)
	for i, shot := range shots {
		col, row := i%cols, i/cols
		x := pad + col*(cellW+pad)
		y := pad + row*(cellH+labelH+pad)
		drawDescLabel(out, shot.label, x, y+16)
		b := shot.img.Bounds()
		dst := image.Rect(x, y+labelH, x+b.Dx(), y+labelH+b.Dy())
		draw.Draw(out, dst, shot.img, b.Min, draw.Src)
	}
	return out
}

func drawDescLabel(dst *image.RGBA, s string, x, y int) {
	d := &font.Drawer{
		Dst:  dst,
		Src:  image.NewUniform(color.RGBA{R: 230, G: 230, B: 230, A: 255}),
		Face: basicfont.Face7x13,
		Dot:  fixed.P(x, y),
	}
	d.DrawString(s)
}
