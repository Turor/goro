package ui

import (
	"fmt"
	"image"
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
	"github.com/kivutar/goro/input"
	"github.com/kivutar/goro/res"
	"github.com/kivutar/goro/session"
	"github.com/kivutar/goro/world"
)

// The bench atlas matches the client's: a 1280x1024 picture with a grid of
// map cells, shown on a 1920x1080 screen through the incremental raster path.
const (
	worldMapBenchW, worldMapBenchH = 1920, 1080
	worldMapBenchCols              = 14
	worldMapBenchRows              = 11
)

type worldMapBenchFixture struct {
	ctx    Context
	app    *uiapp.App
	window *WorldMapWindow
	canvas func()
	moves  []geometry.Point
	step   int
}

func worldMapBenchData(tb testing.TB) string {
	tb.Helper()
	root := tb.TempDir()
	var table strings.Builder
	cellW, cellH := 1280/worldMapBenchCols, 1024/worldMapBenchRows
	for row := range worldMapBenchRows {
		for col := range worldMapBenchCols {
			i := row*worldMapBenchCols + col
			x, y := col*cellW+4, row*cellH+4
			fmt.Fprintf(&table, "%d#map%03d.rsw#%d#%d#%d#%d#\n", i, i, x, y, x+cellW-8, y+cellH-8)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "mapPosTable.txt"), []byte(table.String()), 0600); err != nil {
		tb.Fatal(err)
	}
	atlas := image.NewRGBA(image.Rect(0, 0, 1280, 1024))
	for i := 0; i < len(atlas.Pix); i += 4 {
		atlas.Pix[i], atlas.Pix[i+1], atlas.Pix[i+2], atlas.Pix[i+3] = uint8(i>>4), uint8(i>>10), 160, 255
	}
	f, err := os.Create(filepath.Join(root, "worldmap.bmp"))
	if err != nil {
		tb.Fatal(err)
	}
	err = png.Encode(f, atlas)
	_ = f.Close()
	if err != nil {
		tb.Fatal(err)
	}
	return root
}

func newWorldMapBenchFixture(tb testing.TB, names bool) *worldMapBenchFixture {
	root := worldMapBenchData(tb)
	app := uiapp.New(uiapp.WithWindowProvider(gpucontext.NullWindowProvider{W: worldMapBenchW, H: worldMapBenchH}),
		uiapp.WithRenderMode(uiapp.RenderModeFrameworkManaged))
	bridge := worldMapTestApp{mailWindowTestApp{basicMenuTestApp{app: app}}}
	manager := NewManager()
	manager.SetUIApp(bridge)
	sess := &session.Session{AccountID: 1}
	for i := range 6 {
		sess.Party.Members = append(sess.Party.Members, session.PartyMember{AccountID: uint32(10 + i), Name: fmt.Sprintf("Member%d", i), MapName: fmt.Sprintf("map%03d.rsw", i*7)})
	}
	ctx := Context{Resources: &res.Manager{Root: root}, Session: sess,
		Input: input.NewState(), UIManager: manager, UIApp: bridge, ScreenW: worldMapBenchW, ScreenH: worldMapBenchH,
		World: &world.World{MapName: "map020.rsw", GAT: &res.GAT{Width: 200, Height: 200}}}
	w := &WorldMapWindow{showNames: names}
	if err := w.OpenWindow(ctx); err != nil {
		tb.Fatal(err)
	}
	dc := gg.NewContext(worldMapBenchW, worldMapBenchH)
	fx := &worldMapBenchFixture{ctx: ctx, app: app, window: w}
	fx.canvas = func() {
		app.Window().DrawTo(uirender.NewCanvas(dc, worldMapBenchW, worldMapBenchH))
	}
	app.Frame()
	fx.canvas()
	// A fast diagonal roll: one cell per frame across the whole atlas and back.
	b := w.board
	for i := range b.entries {
		r := b.mapRect(b.entries[(i*(worldMapBenchCols+1))%len(b.entries)])
		p := b.ScreenBounds().Min.Add(r.Min.Sub(b.Bounds().Min)).Add(geometry.Pt(r.Width()/2, r.Height()/2))
		fx.moves = append(fx.moves, p)
	}
	return fx
}

func (fx *worldMapBenchFixture) roll() {
	p := fx.moves[fx.step%len(fx.moves)]
	fx.step++
	fx.app.Window().HandleEvent(event.NewMouseEvent(event.MouseMove, event.ButtonNone, 0, p, p, event.ModNone))
	fx.window.Update(fx.ctx)
	fx.app.Frame()
	fx.canvas()
}

func BenchmarkWorldMapHoverRoll(b *testing.B) {
	for _, names := range []bool{false, true} {
		b.Run(fmt.Sprintf("names=%t", names), func(b *testing.B) {
			fx := newWorldMapBenchFixture(b, names)
			b.ReportAllocs()
			b.ResetTimer()
			var area float64
			for i := 0; i < b.N; i++ {
				fx.roll()
				u := fx.app.Window().LastDirtyUnion()
				area += float64(u.Width() * u.Height())
			}
			b.ReportMetric(area/float64(b.N), "px²/frame")
		})
	}
}

func BenchmarkWorldMapHitTest(b *testing.B) {
	fx := newWorldMapBenchFixture(b, false)
	board := fx.window.board
	points := make([]geometry.Point, len(fx.moves))
	for i, p := range fx.moves {
		points[i] = p.Sub(board.ScreenBounds().Min).Add(board.Bounds().Min)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = board.mapAt(points[i%len(points)])
	}
}

func BenchmarkWorldMapOpen(b *testing.B) {
	for _, names := range []bool{false, true} {
		b.Run(fmt.Sprintf("names=%t", names), func(b *testing.B) {
			fx := newWorldMapBenchFixture(b, names)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				fx.window.Close()
				if err := fx.window.OpenWindow(fx.ctx); err != nil {
					b.Fatal(err)
				}
				fx.app.Frame()
				fx.canvas()
			}
		})
	}
}

func BenchmarkWorldMapPresentationIdle(b *testing.B) {
	fx := newWorldMapBenchFixture(b, false)
	fx.roll()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		fx.ctx.World.Player.X = i & 63
		fx.window.UpdatePresentation(fx.ctx)
		fx.window.Update(fx.ctx)
		fx.app.Frame()
		fx.canvas()
	}
}
