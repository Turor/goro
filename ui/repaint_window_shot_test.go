package ui

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/gogpu/gg"
	"github.com/gogpu/gpucontext"
	uiapp "github.com/gogpu/ui/app"
	uirender "github.com/gogpu/ui/render"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/input"
	"github.com/kivutar/goro/session"
)

// TestRepaintWindowShots paints several windows through the same incremental
// offscreen path and writes them when GORO_SHOT_OUT is set. A second run with
// GORO_SHOT_BEFORE pointing at the first set reports a pixel diff.
func TestRepaintWindowShots(t *testing.T) {
	out := os.Getenv("GORO_SHOT_OUT")
	before := os.Getenv("GORO_SHOT_BEFORE")
	if out == "" && before == "" {
		t.Skip("set GORO_SHOT_OUT to write shots, or GORO_SHOT_BEFORE to compare")
	}
	if out != "" {
		if err := os.MkdirAll(out, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	type shot struct {
		name string
		open func(ctx Context) (widget.Widget, int, int)
		w, h int
	}

	shots := []shot{
		{
			name: "inventory",
			w:    480, h: 360,
			open: func(ctx Context) (widget.Widget, int, int) {
				w := &InventoryBagWindow{}
				w.Toggle(ctx)
				return w.Widget(), w.width, w.height
			},
		},
		{
			name: "storage",
			w:    520, h: 400,
			open: func(ctx Context) (widget.Widget, int, int) {
				if ctx.Session != nil {
					ctx.Session.Storage.Open = true
				}
				w := &StorageWindow{}
				w.OpenWindow(ctx)
				return w.Widget(), w.width, w.height
			},
		},
		{
			name: "skill",
			w:    560, h: 480,
			open: func(ctx Context) (widget.Widget, int, int) {
				w := &SkillWindow{}
				w.Toggle(ctx)
				return w.Widget(), w.width, w.height
			},
		},
		{
			name: "guild",
			w:    520, h: 480,
			open: func(ctx Context) (widget.Widget, int, int) {
				w := &GuildWindow{}
				w.OpenWindow(ctx)
				return w.Widget(), w.width, w.height
			},
		},
		{
			name: "chat",
			w:    640, h: 320,
			open: func(ctx Context) (widget.Widget, int, int) {
				c := &ChatConsole{}
				c.AddMessage("Welcome to the chat.")
				c.Publish(ctx)
				return c.window.Widget(), c.window.width, c.window.height
			},
		},
	}

	for _, s := range shots {
		s := s
		t.Run(s.name, func(t *testing.T) {
			app := uiapp.New(uiapp.WithWindowProvider(gpucontext.NullWindowProvider{W: s.w, H: s.h}),
				uiapp.WithRenderMode(uiapp.RenderModeFrameworkManaged))
			bridge := worldMapTestApp{mailWindowTestApp{basicMenuTestApp{app: app}}}
			manager := NewManager()
			manager.SetUIApp(bridge)
			ctx := Context{Session: session.New(), Input: input.NewState(), UIManager: manager, UIApp: bridge, ScreenW: s.w, ScreenH: s.h}
			root, winW, winH := s.open(ctx)
			if root == nil {
				t.Fatal("window widget is nil")
			}
			app.Frame()
			dc := gg.NewContext(s.w, s.h)
			dc.SetRGB(0.18, 0.19, 0.22)
			dc.Clear()
			app.Window().DrawTo(uirender.NewCanvas(dc, s.w, s.h))
			src := dc.Image()
			img := image.NewRGBA(src.Bounds())
			for y := src.Bounds().Min.Y; y < src.Bounds().Max.Y; y++ {
				for x := src.Bounds().Min.X; x < src.Bounds().Max.X; x++ {
					img.Set(x, y, src.At(x, y))
				}
			}
			if out != "" {
				path := filepath.Join(out, s.name+".png")
				f, err := os.Create(path)
				if err != nil {
					t.Fatal(err)
				}
				err = png.Encode(f, img)
				_ = f.Close()
				if err != nil {
					t.Fatal(err)
				}
			}
			if before != "" {
				path := filepath.Join(before, s.name+".png")
				f, err := os.Open(path)
				if err != nil {
					t.Fatal(err)
				}
				old, err := png.Decode(f)
				_ = f.Close()
				if err != nil {
					t.Fatal(err)
				}
				diff, first := countImageDiff(img, old)
				t.Logf("%s: %d differing pixels (window %dx%d)", s.name, diff, winW, winH)
				if diff > 0 {
					t.Fatalf("%s is not pixel-identical to the baseline (%d pixels, first %s)", s.name, diff, first)
				}
			}
		})
	}
}

func countImageDiff(got image.Image, want image.Image) (int, string) {
	gb, wb := got.Bounds(), want.Bounds()
	if gb.Dx() != wb.Dx() || gb.Dy() != wb.Dy() {
		return gb.Dx()*gb.Dy() + wb.Dx()*wb.Dy(), fmt.Sprintf("bounds %v vs %v", gb, wb)
	}
	var n int
	var first string
	for y := 0; y < gb.Dy(); y++ {
		for x := 0; x < gb.Dx(); x++ {
			a := colorAt(got, gb.Min.X+x, gb.Min.Y+y)
			b := colorAt(want, wb.Min.X+x, wb.Min.Y+y)
			if a != b {
				n++
				if first == "" {
					first = fmt.Sprintf("(%d,%d) %v vs %v", x, y, a, b)
				}
			}
		}
	}
	return n, first
}

func colorAt(img image.Image, x, y int) color.RGBA {
	r, g, b, a := img.At(x, y).RGBA()
	return color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), uint8(a >> 8)}
}
