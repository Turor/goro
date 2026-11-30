package ui

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gogpu/gg"
	"github.com/gogpu/gpucontext"
	uiapp "github.com/gogpu/ui/app"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	uirender "github.com/gogpu/ui/render"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/input"
	"github.com/kivutar/goro/res"
	"github.com/kivutar/goro/session"
	"github.com/kivutar/goro/world"
)

// worldMapRasterFixture renders the world map through the same incremental
// dirty-region path the client uses: one persistent pixmap, and each frame
// only repaints the regions the dirty collector reports.
type worldMapRasterFixture struct {
	t      *testing.T
	ctx    Context
	app    *uiapp.App
	window *WorldMapWindow
	dc     *gg.Context
}

const worldMapRasterW, worldMapRasterH = 1024, 768

func newWorldMapRasterFixture(t testing.TB) *worldMapRasterFixture {
	root := t.TempDir()
	// A large field, a neighbour, and a small town of a different size, so a
	// stale frame of the wrong size shows up as left-over highlight pixels.
	// The cells sit away from the preview panel in the top-right corner.
	table := "0#prontera.rsw#10#120#130#240#\n1#geffen.rsw#140#150#200#200#\n2#alberta.rsw#210#260#222#272#\n"
	if err := os.WriteFile(filepath.Join(root, "mapPosTable.txt"), []byte(table), 0600); err != nil {
		t.Fatal(err)
	}
	atlas := image.NewRGBA(image.Rect(0, 0, 640, 400))
	for i := 0; i < len(atlas.Pix); i += 4 {
		atlas.Pix[i+2], atlas.Pix[i+3] = 200, 255
	}
	writePNG := func(name string, img image.Image) {
		f, err := os.Create(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, img)
		_ = f.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	writePNG("worldmap.bmp", atlas)
	writePNG("prontera.bmp", image.NewRGBA(image.Rect(0, 0, 64, 64)))
	app := uiapp.New(uiapp.WithWindowProvider(gpucontext.NullWindowProvider{W: worldMapRasterW, H: worldMapRasterH}),
		uiapp.WithRenderMode(uiapp.RenderModeFrameworkManaged))
	bridge := worldMapTestApp{mailWindowTestApp{basicMenuTestApp{app: app}}}
	manager := NewManager()
	manager.SetUIApp(bridge)
	ctx := Context{Resources: &res.Manager{Root: root}, Session: &session.Session{AccountID: 1},
		Input: input.NewState(), UIManager: manager, UIApp: bridge, ScreenW: worldMapRasterW, ScreenH: worldMapRasterH,
		World: &world.World{MapName: "izlude.rsw", GAT: &res.GAT{Width: 200, Height: 200}}}
	w := &WorldMapWindow{}
	if err := w.OpenWindow(ctx); err != nil {
		t.Fatal(err)
	}
	f := &worldMapRasterFixture{ctx: ctx, app: app, window: w, dc: gg.NewContext(worldMapRasterW, worldMapRasterH)}
	if tt, ok := t.(*testing.T); ok {
		f.t = tt
	}
	f.frame()
	return f
}

// worldMapTestApp invalidates a rectangle the way the client bridge does:
// a redraw request with no layout pass. The plain test bridge falls back to a
// full invalidation, which would hide partial-repaint bugs.
type worldMapTestApp struct{ mailWindowTestApp }

func (a worldMapTestApp) InvalidateRect(rect geometry.Rect) {
	a.app.Window().Context().InvalidateRect(rect)
}

func (f *worldMapRasterFixture) frame() {
	f.window.Update(f.ctx)
	f.app.Frame()
	f.app.Window().DrawTo(uirender.NewCanvas(f.dc, worldMapRasterW, worldMapRasterH))
}

// cellPoint is the window-space centre of a map cell.
func (f *worldMapRasterFixture) cellPoint(index int) geometry.Point {
	b := f.window.board
	r := b.mapRect(b.entries[index])
	return b.ScreenBounds().Min.Add(r.Min.Sub(b.Bounds().Min)).Add(geometry.Pt(r.Width()/2, r.Height()/2))
}

func (f *worldMapRasterFixture) cellScreenRect(index int) geometry.Rect {
	b := f.window.board
	r := b.mapRect(b.entries[index])
	min := b.ScreenBounds().Min.Add(r.Min.Sub(b.Bounds().Min))
	return geometry.FromPointSize(min, r.Size())
}

func (f *worldMapRasterFixture) move(p geometry.Point) {
	f.app.Window().HandleEvent(event.NewMouseEvent(event.MouseMove, event.ButtonNone, 0, p, p, event.ModNone))
}

func (f *worldMapRasterFixture) pixels() *image.RGBA {
	src := f.dc.Image()
	dst := image.NewRGBA(src.Bounds())
	for y := src.Bounds().Min.Y; y < src.Bounds().Max.Y; y++ {
		for x := src.Bounds().Min.X; x < src.Bounds().Max.X; x++ {
			dst.Set(x, y, src.At(x, y))
		}
	}
	return dst
}

// fullRepaint renders the current UI state from scratch on a fresh pixmap.
func (f *worldMapRasterFixture) fullRepaint() *image.RGBA {
	dc := gg.NewContext(worldMapRasterW, worldMapRasterH)
	requestFullWorldMapRepaint(f.app)
	f.app.Frame()
	f.app.Window().DrawTo(uirender.NewCanvas(dc, worldMapRasterW, worldMapRasterH))
	saved := f.dc
	f.dc = dc
	img := f.pixels()
	f.dc = saved
	return img
}

func requestFullWorldMapRepaint(app *uiapp.App) {
	widget.MarkRedrawInTree(app.Window().Root())
	app.Window().Context().Invalidate()
}

func assertWorldMapMatchesFull(t *testing.T, f *worldMapRasterFixture, step string, region geometry.Rect) {
	t.Helper()
	got := f.pixels()
	want := f.fullRepaint()
	if dir := os.Getenv("GORO_WORLDMAP_DUMP"); dir != "" {
		for name, img := range map[string]image.Image{"inc": got, "full": want} {
			out, _ := os.Create(filepath.Join(dir, strings.ReplaceAll(step, " ", "_")+"-"+name+".png"))
			_ = png.Encode(out, img)
			_ = out.Close()
		}
	}
	r := image.Rect(int(region.Min.X), int(region.Min.Y), int(region.Max.X+0.999), int(region.Max.Y+0.999)).Intersect(got.Bounds())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if a, b := got.RGBAAt(x, y), want.RGBAAt(x, y); !closeRGBA(a, b) {
				t.Fatalf("%s: pixel (%d,%d) = %v, full repaint = %v", step, x, y, a, b)
			}
		}
	}
}

func closeRGBA(a, b color.RGBA) bool {
	d := func(x, y uint8) bool { return int(x)+2 >= int(y) && int(y)+2 >= int(x) }
	return d(a.R, b.R) && d(a.G, b.G) && d(a.B, b.B) && d(a.A, b.A)
}

func TestWorldMapHoverLeavesNoStaleHighlight(t *testing.T) {
	f := newWorldMapRasterFixture(t)
	atlas := f.window.board.ScreenBounds()
	steps := []struct {
		name string
		at   geometry.Point
	}{
		{"enter field", f.cellPoint(0)},
		{"roll to neighbour", f.cellPoint(1)},
		{"roll to small town", f.cellPoint(2)},
		{"back to field", f.cellPoint(0)},
		{"off every cell", atlas.Min.Add(geometry.Pt(2, atlas.Height()-2))},
	}
	for _, step := range steps {
		f.move(step.at)
		f.frame()
		assertWorldMapMatchesFull(t, f, step.name, atlas)
	}
	if f.window.board.hovered != -1 {
		t.Fatalf("hover = %d after leaving every cell", f.window.board.hovered)
	}
}

func TestWorldMapFastRollPaintsEveryCell(t *testing.T) {
	f := newWorldMapRasterFixture(t)
	// One move per frame across the cells: each frame must show the cell under
	// the pointer, not the previous one.
	for _, index := range []int{0, 1, 2, 1, 0} {
		f.move(f.cellPoint(index))
		f.frame()
		cell := f.cellScreenRect(index)
		assertWorldMapMatchesFull(t, f, "roll", cell)
		img := f.pixels()
		c := img.RGBAAt(int(cell.Min.X+cell.Width()/2), int(cell.Min.Y+cell.Height()/2))
		if c.R < 20 {
			t.Fatalf("cell %d centre %v is not highlighted", index, c)
		}
	}
}

// paintFull repaints everything into the persistent pixmap, as the client
// does whenever another window or the HUD forces a full frame.
func (f *worldMapRasterFixture) paintFull() {
	requestFullWorldMapRepaint(f.app)
	f.frame()
}

func TestWorldMapMouseLeaveClearsPaintedHighlight(t *testing.T) {
	f := newWorldMapRasterFixture(t)
	atlas := f.window.board.ScreenBounds()
	f.move(f.cellPoint(0))
	f.frame()
	f.window.Update(f.ctx) // let the preview settle and paint
	f.paintFull()
	f.move(geometry.Pt(atlas.Max.X+40, atlas.Max.Y+40))
	f.frame()
	if f.window.board.hovered != -1 {
		t.Fatalf("hover = %d after leaving the atlas", f.window.board.hovered)
	}
	assertWorldMapMatchesFull(t, f, "leave", atlas)
}

func TestWorldMapMovesAfterFullFrameClearOldCell(t *testing.T) {
	f := newWorldMapRasterFixture(t)
	atlas := f.window.board.ScreenBounds()
	// The large field is painted by a full frame, then the pointer moves to the
	// small town: the field must clear completely, not just a town-sized corner.
	f.move(f.cellPoint(0))
	f.paintFull()
	f.move(f.cellPoint(2))
	f.frame()
	assertWorldMapMatchesFull(t, f, "field to town", atlas)
}

func TestWorldMapSeveralMovesInOneFrame(t *testing.T) {
	f := newWorldMapRasterFixture(t)
	atlas := f.window.board.ScreenBounds()
	f.move(f.cellPoint(0))
	f.frame()
	// A fast roll can deliver several moves before the next frame.
	f.move(f.cellPoint(1))
	f.move(f.cellPoint(2))
	f.frame()
	assertWorldMapMatchesFull(t, f, "two moves, one frame", atlas)
	if f.window.board.hovered != 2 {
		t.Fatalf("hover = %d, want the last cell", f.window.board.hovered)
	}
}

func TestWorldMapCloseClearsHover(t *testing.T) {
	f := newWorldMapRasterFixture(t)
	frame := windowFrameRect(f.window.x, f.window.y, f.window.width, f.window.height)
	f.move(f.cellPoint(0))
	f.frame()
	f.window.Close()
	if f.window.board.hovered != -1 || !f.window.board.highlight.Bounds().IsEmpty() {
		t.Fatal("closing kept the hovered cell")
	}
	f.frame()
	assertWorldMapMatchesFull(t, f, "close", frame)
	if err := f.window.OpenWindow(f.ctx); err != nil {
		t.Fatal(err)
	}
	f.frame()
	if f.window.board.hovered != -1 {
		t.Fatal("reopened with a stale hover")
	}
	assertWorldMapMatchesFull(t, f, "reopen", f.window.board.ScreenBounds())
}
