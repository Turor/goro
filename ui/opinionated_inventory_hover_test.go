package ui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gogpu/gg"
	"github.com/gogpu/gpucontext"
	uiapp "github.com/gogpu/ui/app"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/input"
	"github.com/kivutar/goro/res"
	"github.com/kivutar/goro/session"
)

func newOpinionatedInventoryHoverFixture(tb testing.TB) *inventoryHoverFixture {
	tb.Helper()
	root := inventoryHoverData(tb)
	app := uiapp.New(uiapp.WithWindowProvider(gpucontext.NullWindowProvider{W: inventoryBenchW, H: inventoryBenchH}),
		uiapp.WithRenderMode(uiapp.RenderModeFrameworkManaged))
	bridge := worldMapTestApp{mailWindowTestApp{basicMenuTestApp{app: app}}}
	manager := NewManager()
	manager.SetUIApp(bridge)
	sess := inventoryHoverSession()
	sess.OpinionatedUI = true
	sess.Cart.MaxAmount = 100
	sess.Cart.MaxWeight = 80000
	if items := sess.Inventory.Items; len(items) >= 16 {
		sess.Cart.Items = append([]session.InventoryItem{}, items[:8]...)
		sess.Storage.Items = append([]session.InventoryItem{}, items[8:16]...)
	}
	ctx := Context{Resources: &res.Manager{Root: root}, Session: sess,
		Input: input.NewState(), UIManager: manager, UIApp: bridge, ScreenW: inventoryBenchW, ScreenH: inventoryBenchH}
	w := &InventoryBagWindow{}
	w.Toggle(ctx)
	fx := &inventoryHoverFixture{tb: tb, ctx: ctx, app: app, window: w, dc: gg.NewContext(inventoryBenchW, inventoryBenchH)}
	fx.items = &ItemWindows{}
	fx.now = time.Unix(1_000_000, 0)
	fx.tick = 16 * time.Millisecond
	fx.frame()
	if fx.window.bagGrid == nil || !fx.window.opinionated {
		tb.Fatal("opinionated bag grid not found")
	}
	fx.window.resources = ctx.Resources
	return fx
}

func (fx *inventoryHoverFixture) paneGrid(pane int) *inventoryGridWidget {
	if pane == opinionatedPaneOther {
		return fx.window.sideGrid
	}
	return fx.window.bagGrid
}

func (fx *inventoryHoverFixture) paneCellPoint(pane, index int) geometry.Point {
	g := fx.paneGrid(pane)
	if g == nil {
		fx.tb.Fatal("missing inventory pane")
	}
	cell := g.cellBounds(index)
	return g.ScreenBounds().Min.Add(cell.Min.Sub(g.Bounds().Min)).Add(geometry.Pt(cell.Width()/2, cell.Height()/2))
}

func (fx *inventoryHoverFixture) openSource(source int) {
	fx.window.source = source
	fx.window.refresh(fx.ctx, fx.items)
	fx.frame()
}

func (fx *inventoryHoverFixture) restOnPane(pane, index, extraMS int) {
	fx.move(fx.paneCellPoint(pane, index))
	fx.rest(time.Duration(itemHoverPreviewShowDelayMS+extraMS) * time.Millisecond)
}

func TestOpinionatedInventoryHoverHitsEveryPane(t *testing.T) {
	fx := newOpinionatedInventoryHoverFixture(t)
	assertHoverHit := func(name string, pane, index int, grid *inventoryGridWidget) {
		t.Helper()
		if grid == nil || index < 0 || index >= len(grid.cfg.items) {
			t.Fatalf("%s: no item at %d", name, index)
		}
		fx.move(fx.paneCellPoint(pane, index))
		fx.frame()
		if grid.hovered != index {
			t.Fatalf("%s: hovered cell = %d, want %d", name, grid.hovered, index)
		}
		if got, want := fx.window.hoverItem, grid.cfg.items[index]; got != want {
			t.Fatalf("%s: hover item = %+v, want %+v", name, got, want)
		}
		fx.rest(time.Duration(itemHoverPreviewShowDelayMS+20) * time.Millisecond)
		if got, want := fx.items.HoverItem(), grid.cfg.items[index]; got != want {
			t.Fatalf("%s: description = %+v, want %+v", name, got, want)
		}
	}

	assertHoverHit("all tab", opinionatedPaneBag, 2, fx.window.bagGrid)
	writeInventoryHoverShot(t, "bag-hover.png", fx.pixels())

	fx.window.tab = opinionatedBagTabCard
	fx.window.refresh(fx.ctx, fx.items)
	fx.frame()
	assertHoverHit("cards tab", opinionatedPaneBag, 1, fx.window.bagGrid)

	sample := fx.window.bagGrid.cfg.items[3]
	fx.window.applySearch(fx.ctx, fx.window.itemName(sample))
	fx.frame()
	if len(fx.window.bagGrid.cfg.items) == 0 {
		t.Fatalf("search for %q found no items", fx.window.itemName(sample))
	}
	assertHoverHit("search results", opinionatedPaneBag, 0, fx.window.bagGrid)
	fx.window.applySearch(fx.ctx, "")
	fx.frame()

	fx.openSource(opinionatedSourceStorage)
	if fx.window.sideGrid == nil {
		t.Fatal("storage pane was not built")
	}
	assertHoverHit("storage bag pane", opinionatedPaneBag, 0, fx.window.bagGrid)
	assertHoverHit("storage side pane", opinionatedPaneOther, 1, fx.window.sideGrid)
	writeInventoryHoverShot(t, "storage-hover.png", fx.pixels())

	fx.openSource(opinionatedSourceCart)
	assertHoverHit("cart bag pane", opinionatedPaneBag, 1, fx.window.bagGrid)
	assertHoverHit("cart side pane", opinionatedPaneOther, 0, fx.window.sideGrid)
}

func TestOpinionatedInventoryHoverClearsOnTabScrollAndClose(t *testing.T) {
	fx := newOpinionatedInventoryHoverFixture(t)
	fx.restOnPane(opinionatedPaneBag, 2, 20)
	if !fx.items.hover.open() {
		t.Fatal("description did not open")
	}

	fx.window.tab = opinionatedBagTabUsable
	fx.window.refresh(fx.ctx, fx.items)
	fx.frame()
	if fx.window.hoverItem.ItemID != 0 {
		t.Fatal("tab switch left a hovered item")
	}
	if fx.items.hover.open() {
		t.Fatal("tab switch left the description open")
	}
	if fx.window.bagGrid != nil && fx.window.bagGrid.hovered != -1 {
		t.Fatalf("tab switch left cell highlight %d", fx.window.bagGrid.hovered)
	}

	fx.window.tab = opinionatedBagTabAll
	fx.window.refresh(fx.ctx, fx.items)
	fx.frame()
	fx.restOnPane(opinionatedPaneBag, 4, 20)
	if !fx.items.hover.open() {
		t.Fatal("description did not reopen")
	}
	fx.window.ensureScrollSignal().Set(float32(inventoryBagCell * 2))
	fx.window.UpdateHoverPreview(fx.ctx, fx.now)
	if fx.window.hoverItem.ItemID != 0 || fx.items.hover.open() {
		t.Fatal("scroll left the hover description up")
	}

	fx.restOnPane(opinionatedPaneBag, 0, 20)
	fx.window.Toggle(fx.ctx)
	fx.frame()
	if fx.items.hover.open() || fx.window.hoverItem.ItemID != 0 {
		t.Fatal("closing the bag left the hover description up")
	}
}

func TestOpinionatedInventoryHoverDirtyRect(t *testing.T) {
	grid := newInventoryGridWidget(inventoryGridConfig{
		items:     []session.InventoryItem{{Index: 1, ItemID: 501}, {Index: 2, ItemID: 502}, {Index: 3, ItemID: 503}, {Index: 4, ItemID: 504}},
		cols:      2,
		grid:      true,
		viewWidth: 2 * inventoryBagCell,
		cellSize:  inventoryBagCell,
	})
	grid.Layout(widget.NewContext(), geometry.Tight(geometry.Sz(float32(2*inventoryBagCell), float32(2*inventoryBagCell))))
	if !grid.damage[0].Bounds().IsEmpty() || !grid.damage[1].Bounds().IsEmpty() {
		t.Fatal("fresh grid already has hover damage")
	}
	grid.setHovered(0)
	if !grid.damage[1].NeedsRedraw() || grid.damage[1].Bounds() != grid.cellBounds(0) {
		t.Fatalf("entering a cell dirtied %v, want cell 0 %v", grid.damage[1].Bounds(), grid.cellBounds(0))
	}
	// A painted frame clears NeedsRedraw, so the next move replaces the
	// old cell instead of unioning with it.
	grid.damage[1].SetNeedsRedraw(false)
	grid.setHovered(3)
	if !grid.damage[0].NeedsRedraw() || grid.damage[0].Bounds() != grid.cellBounds(0) {
		t.Fatalf("leave damage = %v, want cell 0", grid.damage[0].Bounds())
	}
	if !grid.damage[1].NeedsRedraw() || grid.damage[1].Bounds() != grid.cellBounds(3) {
		t.Fatalf("enter damage = %v, want cell 3", grid.damage[1].Bounds())
	}
	grid.damage[0].SetNeedsRedraw(false)
	grid.damage[1].SetNeedsRedraw(false)
	grid.setHovered(-1)
	if !grid.damage[0].NeedsRedraw() || grid.damage[0].Bounds() != grid.cellBounds(3) {
		t.Fatalf("leave-all damage = %v, want cell 3", grid.damage[0].Bounds())
	}

	fx := newOpinionatedInventoryHoverFixture(t)
	fx.settle()
	for _, index := range []int{0, 1, 2, fx.window.bagGrid.cols()} {
		fx.move(fx.cellPoint(index))
		fx.frame()
		if fx.window.bagGrid.hovered != index {
			t.Fatalf("hover = %d, want %d", fx.window.bagGrid.hovered, index)
		}
	}
	fx.openSource(opinionatedSourceStorage)
	fx.settle()
	if fx.window.sideGrid == nil {
		t.Fatal("storage pane was not built")
	}
	for _, index := range []int{0, 1} {
		fx.move(fx.paneCellPoint(opinionatedPaneOther, index))
		fx.frame()
		if fx.window.sideGrid.hovered != index {
			t.Fatalf("storage hover = %d, want %d", fx.window.sideGrid.hovered, index)
		}
	}
}

func TestItemHoverClosesUnlessPinned(t *testing.T) {
	fx := newOpinionatedInventoryHoverFixture(t)
	fx.restOnPane(opinionatedPaneBag, 0, 20)
	if !fx.items.hover.open() {
		t.Fatal("hover did not open the item window")
	}
	fx.window.clearHover()
	fx.rest(time.Duration(itemHoverPreviewHideDelayMS+20) * time.Millisecond)
	if fx.items.hover.open() {
		t.Fatal("mouse off left the item window open")
	}

	fx.restOnPane(opinionatedPaneBag, 0, 20)
	item := fx.window.hoverItem
	fx.items.openItem(fx.ctx, item, fx.ctx.Input.MouseX, fx.ctx.Input.MouseY)
	fx.frame()
	if fx.items.hover.open() {
		t.Fatal("pinned window stayed on the hover slot")
	}
	if len(fx.items.descriptions) != 1 || !fx.items.descriptions[0].IsOpen() {
		t.Fatal("right click did not pin the item window")
	}
	fx.move(geometry.Pt(float32(inventoryBenchW-10), float32(inventoryBenchH-10)))
	fx.rest(time.Duration(itemHoverPreviewHideDelayMS+40) * time.Millisecond)
	if !fx.items.descriptions[0].IsOpen() {
		t.Fatal("mouse off closed the pinned item window")
	}
}

func TestOpinionatedStorageOpensFullWidthWithoutResize(t *testing.T) {
	fx := newOpinionatedInventoryHoverFixture(t)
	// A restored or previously resized frame keeps a user size. Switching
	// to storage used to recompute scale from the taller footer design
	// against the shorter bag height, shrinking the panes until a resize.
	designW, designH := fx.window.frameSize()
	fx.window.rememberSize(designW, designH)
	fx.window.applyUserFrame()
	fx.frame()
	before := captureOpinionatedSplit(t, fx, false)
	after := captureOpinionatedSplit(t, fx, true)
	writeInventoryHoverShot(t, "storage-split-before.png", before)
	writeInventoryHoverShot(t, "storage-split-after.png", after)

	left, mid, right, total, span := storageSplitMetrics(t, fx)
	if left <= 0 || right <= 0 {
		t.Fatalf("pane widths = %v and %v", left, right)
	}
	if left != right {
		t.Fatalf("pane widths = %v and %v, want an even split", left, right)
	}
	if mid <= 0 {
		t.Fatal("missing divider column")
	}
	if span != total {
		t.Fatalf("split covers %v, want the full row width %v", span, total)
	}
	minWidth := float32(fx.window.width) - 2*windowBorderWidth
	if total+1 < minWidth && total+1 < float32(opinionatedFrameW()) {
		t.Fatalf("split width %v is short of the window %d (frame %d)", total, fx.window.width, opinionatedFrameW())
	}
}

func captureOpinionatedSplit(t *testing.T, fx *inventoryHoverFixture, applyFix bool) *image.RGBA {
	t.Helper()
	fx.window.source = opinionatedSourceBag
	if applyFix {
		fx.window.refresh(fx.ctx, fx.items)
	} else {
		// Keep the bag's user height so the broken path is the one a tab
		// click used: replace the tree without applyFrameSize.
		fx.window.SetContent(fx.window.widgetTree(fx.ctx, fx.items))
		fx.window.Publish(fx.ctx)
	}
	fx.settle()
	designW, _ := fx.window.frameSize()
	fx.window.rememberSize(designW, fx.window.height)
	fx.window.source = opinionatedSourceStorage
	if applyFix {
		fx.window.refresh(fx.ctx, fx.items)
	} else {
		fx.window.SetContent(fx.window.widgetTree(fx.ctx, fx.items))
		fx.window.Publish(fx.ctx)
	}
	fx.frame()
	return fx.pixels()
}

func storageSplitMetrics(t *testing.T, fx *inventoryHoverFixture) (left, mid, right, total, span float32) {
	t.Helper()
	row := findOpinionatedSplitRow(fx)
	if row == nil {
		t.Fatal("storage split row not found")
	}
	lb, ok := row.left.(interface{ Bounds() geometry.Rect })
	mb, mok := row.mid.(interface{ Bounds() geometry.Rect })
	rb, rok := row.right.(interface{ Bounds() geometry.Rect })
	if !ok || !mok || !rok {
		t.Fatal("split children have no bounds")
	}
	l, m, r := lb.Bounds(), mb.Bounds(), rb.Bounds()
	covered := l.Union(m).Union(r)
	return l.Width(), m.Width(), r.Width(), row.Bounds().Width(), covered.Width()
}

func findOpinionatedSplitRow(fx *inventoryHoverFixture) *opinionatedSplitRow {
	var found *opinionatedSplitRow
	root := fx.window.Widget()
	if root == nil && fx.app != nil {
		root = fx.app.Window().Root()
	}
	walkWidgets(root, func(w widget.Widget) {
		if row, ok := w.(*opinionatedSplitRow); ok && found == nil {
			found = row
		}
	})
	return found
}

func writeInventoryHoverShot(t *testing.T, name string, img image.Image) {
	t.Helper()
	if img == nil {
		return
	}
	dir := "/workspace/goro-shots/inventory-hover"
	if out := os.Getenv("GORO_SHOT_OUT"); out != "" {
		dir = out
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Logf("skip screenshot %s: %v", name, err)
		return
	}
	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		t.Logf("skip screenshot %s: %v", name, err)
		return
	}
	err = png.Encode(f, img)
	_ = f.Close()
	if err != nil {
		t.Logf("skip screenshot %s: %v", name, err)
	}
}
