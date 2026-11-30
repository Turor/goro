package ui

import (
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/gogpu/ui/geometry"
	"github.com/kivutar/goro/session"
)

// newInventoryHoverPreviewFixture is the bag bench fixture with the hover
// description on and a 16 ms frame clock (60 fps).
func newInventoryHoverPreviewFixture(tb testing.TB) *inventoryHoverFixture {
	tb.Helper()
	fx := newInventoryHoverFixture(tb)
	fx.items = &ItemWindows{}
	fx.now = time.Unix(1_000_000, 0)
	fx.tick = 16 * time.Millisecond
	fx.frame()
	return fx
}

func (fx *inventoryHoverFixture) bagRect() image.Rectangle {
	w := fx.window
	width, height := w.currentSize(inventoryBagWidth, inventoryBagHeight)
	return image.Rect(w.x, w.y, w.x+width, w.y+height)
}

func (fx *inventoryHoverFixture) rest(d time.Duration) {
	for end := fx.now.Add(d); fx.now.Before(end); {
		fx.frame()
	}
}

func (fx *inventoryHoverFixture) item(index int) session.InventoryItem {
	return fx.grid().cfg.items[index]
}

func TestInventoryHoverOpensTheDescriptionAfterARest(t *testing.T) {
	fx := newInventoryHoverPreviewFixture(t)
	fx.move(fx.cellPoint(3))
	fx.frame()
	if got := fx.items.HoverItem(); got.ItemID != 0 {
		t.Fatalf("description opened on the first frame of a hover: %d", got.ItemID)
	}
	fx.rest(time.Duration(itemHoverPreviewShowDelayMS+20) * time.Millisecond)
	if got, want := fx.items.HoverItem(), fx.item(3); got != want {
		t.Fatalf("hover description = %+v, want %+v", got, want)
	}
	r := fx.items.HoverRect()
	if r.Overlaps(fx.bagRect()) {
		t.Fatalf("description %v covers the bag %v", r, fx.bagRect())
	}
	if !r.In(image.Rect(0, 0, inventoryBenchW, inventoryBenchH)) {
		t.Fatalf("description %v is off screen", r)
	}
	if len(fx.items.descriptions) != 0 {
		t.Fatalf("hover pinned a description")
	}
}

func TestInventoryHoverDescriptionFollowsThenHides(t *testing.T) {
	fx := newInventoryHoverPreviewFixture(t)
	fx.move(fx.cellPoint(3))
	fx.rest(time.Duration(itemHoverPreviewShowDelayMS+20) * time.Millisecond)
	fx.move(fx.cellPoint(4))
	fx.frame()
	if got := fx.items.HoverItem(); got != fx.item(3) {
		t.Fatalf("description switched before the pointer rested")
	}
	fx.rest(time.Duration(itemHoverPreviewSwitchDelayMS+20) * time.Millisecond)
	if got := fx.items.HoverItem(); got != fx.item(4) {
		t.Fatalf("description did not follow to the next item: %+v", got)
	}
	// Off the bag: kept briefly, so crossing a gap does not blink, then closed.
	fx.move(geometry.Pt(float32(inventoryBenchW-10), float32(inventoryBenchH-10)))
	fx.frame()
	if !fx.items.hover.open() {
		t.Fatal("description closed the instant the pointer left")
	}
	fx.rest(time.Duration(itemHoverPreviewHideDelayMS+20) * time.Millisecond)
	if fx.items.hover.open() {
		t.Fatal("description stayed open after the pointer left the bag")
	}
}

// A fast sweep at one cell per frame must neither blink the description nor
// rebuild it every frame: it stays on the first item until the pointer rests.
func TestInventoryFastSweepKeepsOneSteadyDescription(t *testing.T) {
	fx := newInventoryHoverPreviewFixture(t)
	fx.move(fx.cellPoint(0))
	fx.rest(time.Duration(itemHoverPreviewShowDelayMS+20) * time.Millisecond)
	shown := fx.items.HoverItem()
	switches := 0
	for i := 1; i < 30; i++ {
		fx.move(fx.cellPoint(i))
		fx.frame()
		if !fx.items.hover.open() {
			t.Fatalf("description blinked off at cell %d", i)
		}
		if got := fx.items.HoverItem(); got != shown {
			shown = got
			switches++
		}
	}
	if switches != 0 {
		t.Fatalf("description rebuilt %d times during a one-cell-per-frame sweep", switches)
	}
	fx.rest(time.Duration(itemHoverPreviewSwitchDelayMS+20) * time.Millisecond)
	if got := fx.items.HoverItem(); got != fx.item(29) {
		t.Fatalf("description did not settle on the rested item: %+v", got)
	}
}

func TestInventoryHoverDescriptionClosesWhenPinned(t *testing.T) {
	fx := newInventoryHoverPreviewFixture(t)
	fx.move(fx.cellPoint(5))
	fx.rest(time.Duration(itemHoverPreviewShowDelayMS+20) * time.Millisecond)
	if !fx.items.hover.open() {
		t.Fatal("no hover description")
	}
	// Right-click pins a copy, as before; the hover one gives way to it.
	fx.items.openItem(fx.ctx, fx.item(5), fx.ctx.Input.MouseX, fx.ctx.Input.MouseY)
	fx.frame()
	if fx.items.hover.open() {
		t.Fatal("hover description stayed up beside the pinned one")
	}
	if len(fx.items.descriptions) != 1 || !fx.items.descriptions[0].IsOpen() {
		t.Fatal("pinned description is not open")
	}
	// Leaving does not close the pinned one.
	fx.move(geometry.Pt(float32(inventoryBenchW-10), float32(inventoryBenchH-10)))
	fx.rest(time.Duration(itemHoverPreviewHideDelayMS+40) * time.Millisecond)
	if !fx.items.descriptions[0].IsOpen() {
		t.Fatal("pinned description closed on leave")
	}
}

func TestInventoryDragClosesTheHoverDescription(t *testing.T) {
	fx := newInventoryHoverPreviewFixture(t)
	fx.move(fx.cellPoint(2))
	fx.rest(time.Duration(itemHoverPreviewShowDelayMS+20) * time.Millisecond)
	if !fx.items.hover.open() {
		t.Fatal("no hover description")
	}
	fx.window.dragActive = true
	fx.window.UpdateHoverPreview(fx.ctx, fx.now)
	fx.window.dragActive = false
	if fx.items.hover.open() {
		t.Fatal("description stayed up during a drag")
	}
}

// assertRegionsMatchFull compares the incremental picture with a full
// repaint inside rects. Where the full repaint shows bare screen, the
// incremental one must too: a closed description must leave nothing behind.
func assertRegionsMatchFull(t *testing.T, fx *inventoryHoverFixture, step string, rects ...image.Rectangle) {
	t.Helper()
	got, want := fx.pixels(), fx.fullRepaint()
	white := color.RGBA{255, 255, 255, 255}
	for _, r := range rects {
		r = r.Intersect(got.Bounds())
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				a, b := got.RGBAAt(x, y), want.RGBAAt(x, y)
				if b.A == 0 {
					if a.A != 0 && a != white {
						t.Fatalf("%s: pixel (%d,%d) = %v left over, full repaint is empty", step, x, y, a)
					}
					continue
				}
				if !closeRGBA(a, b) {
					t.Fatalf("%s: pixel (%d,%d) = %v, full repaint = %v", step, x, y, a, b)
				}
			}
		}
	}
}

// Each step starts from a settled full repaint and is compared once: the
// offscreen full repaint used for the comparison disturbs the window's
// incremental state, so it cannot be chained.
func TestInventoryHoverDescriptionRepaintsCleanly(t *testing.T) {
	rest := func(ms int) time.Duration { return time.Duration(ms+40) * time.Millisecond }
	out := geometry.Pt(float32(inventoryBenchW-10), float32(inventoryBenchH-10))
	// The bag is compared over its cells, as in the #88 hover tests: its
	// frame settles a few pixels narrower after the first frame, and its
	// title text is drawn past the dirty clip on partial repaints with or
	// without the description (see the PR).
	body := func(fx *inventoryHoverFixture) image.Rectangle {
		c := fx.cellsRect()
		return image.Rect(int(c.Min.X), int(c.Min.Y), int(c.Max.X), int(c.Max.Y))
	}
	t.Run("open", func(t *testing.T) {
		fx := newInventoryHoverPreviewFixture(t)
		fx.settle()
		fx.move(fx.cellPoint(1))
		fx.rest(rest(itemHoverPreviewShowDelayMS))
		if !fx.items.hover.open() {
			t.Fatal("no hover description")
		}
		assertRegionsMatchFull(t, fx, "open", body(fx), fx.items.HoverRect())
	})
	t.Run("switch", func(t *testing.T) {
		fx := newInventoryHoverPreviewFixture(t)
		fx.move(fx.cellPoint(1))
		fx.rest(rest(itemHoverPreviewShowDelayMS))
		first := fx.items.HoverRect()
		fx.settle()
		fx.move(fx.cellPoint(9))
		fx.rest(rest(itemHoverPreviewSwitchDelayMS))
		second := fx.items.HoverRect()
		if second == first || fx.items.HoverItem() != fx.item(9) {
			t.Fatal("description did not follow the hovered row")
		}
		assertRegionsMatchFull(t, fx, "switch", body(fx), first, second)
	})
	t.Run("close", func(t *testing.T) {
		fx := newInventoryHoverPreviewFixture(t)
		fx.move(fx.cellPoint(9))
		fx.rest(rest(itemHoverPreviewShowDelayMS))
		last := fx.items.HoverRect()
		fx.settle()
		fx.move(out)
		fx.rest(rest(itemHoverPreviewHideDelayMS))
		if fx.items.hover.open() {
			t.Fatal("description still open")
		}
		assertRegionsMatchFull(t, fx, "close", body(fx), last)
	})
}

// Another window's empty report must not close the bag's description.
func TestItemHoverOwnersDoNotCloseEachOther(t *testing.T) {
	fx := newInventoryHoverPreviewFixture(t)
	fx.move(fx.cellPoint(3))
	fx.rest(time.Duration(itemHoverPreviewShowDelayMS+20) * time.Millisecond)
	cart := &CartWindow{}
	for range 20 {
		fx.items.UpdateHover(fx.ctx, ItemHoverRequest{Owner: cart, Now: fx.now.Add(time.Second), Cancel: true})
	}
	if !fx.items.hover.open() {
		t.Fatal("the closed cart closed the bag's description")
	}
}

func TestItemHoverPreviewRectStaysClearAndOnScreen(t *testing.T) {
	const sw, sh, w, h = 1920, 1080, 340, 260
	screen := image.Rect(0, 0, sw, sh)
	for _, tc := range []struct {
		name  string
		owner image.Rectangle
		mx    int
	}{
		{"bag left", image.Rect(20, 300, 300, 560), 150},
		{"bag middle", image.Rect(800, 300, 1080, 560), 1000},
		{"bag right edge", image.Rect(1620, 300, 1900, 560), 1880},
		{"bag top", image.Rect(20, 0, 300, 260), 150},
		{"bag bottom", image.Rect(20, 820, 300, 1080), 150},
		{"cart right", image.Rect(1640, 118, 1916, 300), 1700},
	} {
		for my := tc.owner.Min.Y + 10; my < tc.owner.Max.Y; my += 60 {
			r := itemHoverPreviewRect(sw, sh, w, h, tc.owner, tc.mx, my)
			if !r.In(screen) {
				t.Errorf("%s y=%d: %v off screen", tc.name, my, r)
			}
			if r.Overlaps(tc.owner) {
				t.Errorf("%s y=%d: %v covers the window %v", tc.name, my, r, tc.owner)
			}
		}
	}
	// A window as wide as the screen leaves no side free: the description
	// still stays on screen and off the pointer.
	r := itemHoverPreviewRect(800, 600, w, h, image.Rect(0, 100, 800, 300), 400, 200)
	if !r.In(image.Rect(0, 0, 800, 600)) || image.Pt(400, 200).In(r) {
		t.Fatalf("narrow screen: %v off screen or under the pointer", r)
	}
}

func BenchmarkInventoryHoverSweepWithDescription(b *testing.B) {
	fx := newInventoryHoverPreviewFixture(b)
	fx.move(fx.moves[0])
	fx.rest(time.Second)
	b.ReportAllocs()
	b.ResetTimer()
	var area float64
	for i := 0; i < b.N; i++ {
		fx.sweep()
		area += fx.paintedArea()
	}
	b.ReportMetric(area/float64(b.N), "px²/frame")
}

// BenchmarkInventoryHoverDescriptionSwitch is the worst case: every frame
// the pointer has rested long enough on a new item, so the description is
// rebuilt and repainted each frame.
func BenchmarkInventoryHoverDescriptionSwitch(b *testing.B) {
	fx := newInventoryHoverPreviewFixture(b)
	fx.tick = time.Duration(itemHoverPreviewSwitchDelayMS+1) * time.Millisecond
	fx.move(fx.moves[0])
	fx.rest(time.Second)
	b.ReportAllocs()
	b.ResetTimer()
	var area float64
	for i := 0; i < b.N; i++ {
		fx.move(fx.cellPoint(i % 2))
		fx.frame() // pending
		fx.frame() // switched
		area += fx.paintedArea()
	}
	b.ReportMetric(area/float64(b.N), "px²/switch")
}

// The cart goes through the same path: hovering a cart item shows only the
// description, beside the cart.
func TestCartHoverOpensOnlyTheDescription(t *testing.T) {
	fx := newInventoryHoverPreviewFixture(t)
	fx.ctx.Session.Cart.Items = append([]session.InventoryItem(nil), fx.ctx.Session.Inventory.Items[:4]...)
	cart := &CartWindow{}
	cart.OpenWindow(fx.ctx)
	item := fx.ctx.Session.Cart.Items[2]
	fx.ctx.Input.MouseX, fx.ctx.Input.MouseY = cart.x+cart.width/2, cart.y+cart.height/2
	cart.setHover(item)
	now := fx.now
	for range 10 {
		now = now.Add(16 * time.Millisecond)
		cart.UpdateHoverPreview(fx.ctx, fx.items, now)
	}
	if got := fx.items.HoverItem(); got != item {
		t.Fatalf("cart hover description = %+v, want %+v", got, item)
	}
	owner := image.Rect(cart.x, cart.y, cart.x+cart.width, cart.y+cart.height)
	if fx.items.HoverRect().Overlaps(owner) {
		t.Fatalf("description %v covers the cart %v", fx.items.HoverRect(), owner)
	}
	cart.clearHover()
	for range 15 {
		now = now.Add(16 * time.Millisecond)
		cart.UpdateHoverPreview(fx.ctx, fx.items, now)
	}
	if fx.items.hover.open() {
		t.Fatal("cart description stayed open after leaving")
	}
}
