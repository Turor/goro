package ui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gogpu/gg"
	"github.com/gogpu/ui/geometry"
	uirender "github.com/gogpu/ui/render"
)

func (fx *inventoryHoverFixture) pixels() *image.RGBA {
	src := fx.dc.Image()
	dst := image.NewRGBA(src.Bounds())
	for y := src.Bounds().Min.Y; y < src.Bounds().Max.Y; y++ {
		for x := src.Bounds().Min.X; x < src.Bounds().Max.X; x++ {
			dst.Set(x, y, src.At(x, y))
		}
	}
	return dst
}

func (fx *inventoryHoverFixture) fullRepaint() *image.RGBA {
	dc := gg.NewContext(inventoryBenchW, inventoryBenchH)
	requestFullWorldMapRepaint(fx.app)
	fx.app.Frame()
	fx.app.Window().DrawTo(uirender.NewCanvas(dc, inventoryBenchW, inventoryBenchH))
	saved := fx.dc
	fx.dc = dc
	img := fx.pixels()
	fx.dc = saved
	return img
}

func assertInventoryMatchesFull(t *testing.T, fx *inventoryHoverFixture, step string, region geometry.Rect) {
	t.Helper()
	got := fx.pixels()
	want := fx.fullRepaint()
	if dir := os.Getenv("GORO_INVENTORY_DUMP"); dir != "" {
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

// cellsRect is the screen area of the visible cells: the part a hover repaints.
func (fx *inventoryHoverFixture) cellsRect() geometry.Rect {
	g := fx.grid()
	last := min(len(g.cfg.items), g.cols()*inventoryBagRows) - 1
	return fx.cellScreenRect(0).Union(fx.cellScreenRect(last))
}

// settle paints one full frame into the persistent pixmap so the comparison
// starts from what the client shows once the bag has finished opening.
func (fx *inventoryHoverFixture) settle() {
	requestFullWorldMapRepaint(fx.app)
	fx.frame()
}

func TestInventoryHoverLeavesNoStaleHighlight(t *testing.T) {
	fx := newInventoryHoverFixture(t)
	fx.settle()
	grid := fx.cellsRect()
	steps := []struct {
		name string
		at   geometry.Point
	}{
		{"enter first", fx.cellPoint(0)},
		{"next cell", fx.cellPoint(1)},
		{"next row", fx.cellPoint(9)},
		{"far cell", fx.cellPoint(30)},
		{"back to first", fx.cellPoint(0)},
		{"off the bag", geometry.Pt(grid.Max.X+300, grid.Max.Y+300)},
	}
	for _, step := range steps {
		fx.move(step.at)
		fx.frame()
		assertInventoryMatchesFull(t, fx, step.name, grid)
	}
	if fx.grid().hovered != -1 {
		t.Fatalf("hover = %d after leaving the bag", fx.grid().hovered)
	}
}

func TestInventoryFastSweepPaintsEveryCell(t *testing.T) {
	fx := newInventoryHoverFixture(t)
	fx.settle()
	for _, index := range []int{0, 1, 2, 10, 11, 3, 0} {
		fx.move(fx.cellPoint(index))
		fx.frame()
		assertInventoryMatchesFull(t, fx, "sweep", fx.cellsRect())
		if fx.grid().hovered != index {
			t.Fatalf("hover = %d, want %d", fx.grid().hovered, index)
		}
	}
}

func TestInventorySeveralMovesInOneFrame(t *testing.T) {
	fx := newInventoryHoverFixture(t)
	fx.settle()
	fx.move(fx.cellPoint(0))
	fx.frame()
	fx.move(fx.cellPoint(5))
	fx.move(fx.cellPoint(12))
	fx.frame()
	assertInventoryMatchesFull(t, fx, "two moves one frame", fx.cellsRect())
}
