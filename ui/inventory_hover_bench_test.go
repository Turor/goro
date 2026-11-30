package ui

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gogpu/gg"
	"github.com/gogpu/gpucontext"
	uiapp "github.com/gogpu/ui/app"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	uirender "github.com/gogpu/ui/render"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/db"
	"github.com/kivutar/goro/input"
	"github.com/kivutar/goro/res"
	"github.com/kivutar/goro/session"
)

// The inventory bench mirrors the world map one: the bag on a 1920x1080
// screen through the client's incremental raster path, with a full Item tab
// of real-sized icons and a sweep that crosses one cell per frame.
const (
	inventoryBenchW, inventoryBenchH = 1920, 1080
	inventoryBenchItems              = 40
	inventoryBenchCardFirst          = 4001
)

type inventoryHoverFixture struct {
	tb     testing.TB
	ctx    Context
	app    *uiapp.App
	window *InventoryBagWindow
	dc     *gg.Context
	moves  []geometry.Point
	step   int
	// drew is whether the last frame painted anything. A skipped frame keeps
	// the previous dirty union, so the area metric only counts painted frames.
	drew bool
	// items, when set, turns on the hover description; each frame advances
	// the clock by tick.
	items *ItemWindows
	now   time.Time
	tick  time.Duration
}

func inventoryHoverData(tb testing.TB) string {
	tb.Helper()
	root := tb.TempDir()
	var names, res, illust strings.Builder
	icon := image.NewRGBA(image.Rect(0, 0, 24, 24))
	for i := 0; i < len(icon.Pix); i += 4 {
		icon.Pix[i], icon.Pix[i+1], icon.Pix[i+2], icon.Pix[i+3] = 220, uint8(i), 40, 255
	}
	art := image.NewRGBA(image.Rect(0, 0, 300, 400))
	for i := 0; i < len(art.Pix); i += 4 {
		art.Pix[i], art.Pix[i+1], art.Pix[i+2], art.Pix[i+3] = 40, uint8(i>>6), 200, 255
	}
	writePNG := func(name string, img image.Image) {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			tb.Fatal(err)
		}
		f, err := os.Create(path)
		if err != nil {
			tb.Fatal(err)
		}
		err = png.Encode(f, img)
		_ = f.Close()
		if err != nil {
			tb.Fatal(err)
		}
	}
	for i := range inventoryBenchItems {
		id := inventoryBenchCardFirst + i
		fmt.Fprintf(&names, "%d#Bench_Card_%d#\n", id, i)
		fmt.Fprintf(&res, "%d#bench_icon_%d#\n", id, i)
		fmt.Fprintf(&illust, "%d#bench_art_%d#\n", id, i)
		writePNG(fmt.Sprintf("item/bench_icon_%d.bmp", i), icon)
		writePNG(fmt.Sprintf("cardbmp/bench_art_%d.bmp", i), art)
	}
	for name, body := range map[string]string{
		"idnum2itemdisplaynametable.txt": names.String(),
		"idnum2itemresnametable.txt":     res.String(),
		"num2cardillustnametable.txt":    illust.String(),
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o600); err != nil {
			tb.Fatal(err)
		}
	}
	return root
}

func inventoryHoverSession() *session.Session {
	sess := &session.Session{AccountID: 1}
	for i := range inventoryBenchItems {
		sess.Inventory.Items = append(sess.Inventory.Items, session.InventoryItem{
			Index: uint16(2 + i), ItemID: uint32(inventoryBenchCardFirst + i), Type: db.ItemTypeCard,
			Identified: true, Amount: 1 + i%3,
		})
	}
	return sess
}

func newInventoryHoverFixture(tb testing.TB) *inventoryHoverFixture {
	tb.Helper()
	root := inventoryHoverData(tb)
	app := uiapp.New(uiapp.WithWindowProvider(gpucontext.NullWindowProvider{W: inventoryBenchW, H: inventoryBenchH}),
		uiapp.WithRenderMode(uiapp.RenderModeFrameworkManaged))
	bridge := worldMapTestApp{mailWindowTestApp{basicMenuTestApp{app: app}}}
	manager := NewManager()
	manager.SetUIApp(bridge)
	ctx := Context{Resources: &res.Manager{Root: root}, Session: inventoryHoverSession(),
		Input: input.NewState(), UIManager: manager, UIApp: bridge, ScreenW: inventoryBenchW, ScreenH: inventoryBenchH}
	w := &InventoryBagWindow{}
	w.Toggle(ctx)
	fx := &inventoryHoverFixture{tb: tb, ctx: ctx, app: app, window: w, dc: gg.NewContext(inventoryBenchW, inventoryBenchH)}
	fx.frame()
	grid := fx.grid()
	if grid == nil {
		tb.Fatal("inventory grid not found")
	}
	// Row-major sweep over every visible cell, then back: one cell per frame.
	visible := min(len(grid.cfg.items), grid.cols()*inventoryBagRows)
	for i := 0; i < visible; i++ {
		fx.moves = append(fx.moves, fx.cellPoint(i))
	}
	for i := visible - 2; i > 0; i-- {
		fx.moves = append(fx.moves, fx.cellPoint(i))
	}
	return fx
}

func (fx *inventoryHoverFixture) grid() *inventoryGridWidget {
	var found *inventoryGridWidget
	walkWidgets(fx.app.Window().Root(), func(w widget.Widget) {
		if g, ok := w.(*inventoryGridWidget); ok && found == nil {
			found = g
		}
	})
	return found
}

func (fx *inventoryHoverFixture) cellPoint(index int) geometry.Point {
	g := fx.grid()
	cell := g.cellBounds(index)
	return g.ScreenBounds().Min.Add(cell.Min.Sub(g.Bounds().Min)).Add(geometry.Pt(cell.Width()/2, cell.Height()/2))
}

func (fx *inventoryHoverFixture) cellScreenRect(index int) geometry.Rect {
	g := fx.grid()
	cell := g.cellBounds(index)
	return geometry.FromPointSize(g.ScreenBounds().Min.Add(cell.Min.Sub(g.Bounds().Min)), cell.Size())
}

func (fx *inventoryHoverFixture) move(p geometry.Point) {
	if fx.ctx.Input != nil {
		fx.ctx.Input.MouseX, fx.ctx.Input.MouseY = int(p.X), int(p.Y)
	}
	fx.app.Window().HandleEvent(event.NewMouseEvent(event.MouseMove, event.ButtonNone, 0, p, p, event.ModNone))
}

func (fx *inventoryHoverFixture) frame() {
	fx.window.Update(fx.ctx, nil, nil, nil, nil, nil, fx.items)
	if fx.items != nil {
		fx.now = fx.now.Add(fx.tick)
		fx.window.UpdateHoverPreview(fx.ctx, fx.now)
		fx.items.Update(fx.ctx, nil)
	}
	fx.app.Frame()
	fx.drew = fx.app.Window().DrawTo(uirender.NewCanvas(fx.dc, inventoryBenchW, inventoryBenchH))
}

// paintedArea is the area the last frame repainted, 0 when it was skipped.
func (fx *inventoryHoverFixture) paintedArea() float64 {
	if !fx.drew {
		return 0
	}
	if fx.app.Window().WasFullRepaint() {
		return inventoryBenchW * inventoryBenchH
	}
	u := fx.app.Window().LastDirtyUnion()
	return float64(u.Width() * u.Height())
}

func (fx *inventoryHoverFixture) sweep() {
	p := fx.moves[fx.step%len(fx.moves)]
	fx.step++
	fx.move(p)
	fx.frame()
}

func BenchmarkInventoryHoverSweep(b *testing.B) {
	fx := newInventoryHoverFixture(b)
	b.ReportAllocs()
	b.ResetTimer()
	var area float64
	for i := 0; i < b.N; i++ {
		fx.sweep()
		area += fx.paintedArea()
	}
	b.ReportMetric(area/float64(b.N), "px²/frame")
}

// BenchmarkInventoryHoverIdle is a frame with the pointer resting on one cell.
func BenchmarkInventoryHoverIdle(b *testing.B) {
	fx := newInventoryHoverFixture(b)
	fx.sweep()
	b.ReportAllocs()
	b.ResetTimer()
	var area float64
	for i := 0; i < b.N; i++ {
		fx.move(fx.moves[0])
		fx.frame()
		area += fx.paintedArea()
	}
	b.ReportMetric(area/float64(b.N), "px²/frame")
}

func BenchmarkInventoryHitTest(b *testing.B) {
	fx := newInventoryHoverFixture(b)
	g := fx.grid()
	points := make([]geometry.Point, len(fx.moves))
	for i, p := range fx.moves {
		points[i] = p.Sub(g.ScreenBounds().Min).Add(g.Bounds().Min)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = g.indexAt(points[i%len(points)])
	}
}

// BenchmarkInventoryOpen closes and reopens the bag with warm icon caches.
func BenchmarkInventoryOpen(b *testing.B) {
	fx := newInventoryHoverFixture(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		fx.window.Toggle(fx.ctx)
		fx.window.Toggle(fx.ctx)
		fx.frame()
	}
}

// BenchmarkInventoryOpenCold opens a fresh bag: every icon is decoded again.
func BenchmarkInventoryOpenCold(b *testing.B) {
	fx := newInventoryHoverFixture(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		fx.window.Toggle(fx.ctx)
		fx.window = &InventoryBagWindow{}
		fx.window.Toggle(fx.ctx)
		fx.frame()
	}
}

// BenchmarkInventoryOpenLayout is a reopen without the raster: tree build,
// icon lookups and layout only.
func BenchmarkInventoryOpenLayout(b *testing.B) {
	fx := newInventoryHoverFixture(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		fx.window.Toggle(fx.ctx)
		fx.window.Toggle(fx.ctx)
		fx.app.Frame()
	}
}

// BenchmarkInventoryTooltipMove is the per-mouse-move tooltip work while the
// pointer stays inside one cell.
func BenchmarkInventoryTooltipMove(b *testing.B) {
	fx := newInventoryHoverFixture(b)
	item := fx.ctx.Session.Inventory.Items[3]
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		fx.ctx.Input.MouseX = 100 + i&7
		fx.window.showTooltip(fx.ctx, item)
	}
}
