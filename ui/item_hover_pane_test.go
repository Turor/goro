package ui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gogpu/ui/geometry"
	"github.com/kivutar/goro/session"
)

func (fx *inventoryHoverFixture) pinHover(item session.InventoryItem) {
	fx.tb.Helper()
	fx.items.TogglePinHover(fx.ctx, ItemHoverRequest{
		Owner:  fx.window,
		Item:   item,
		Window: fx.bagRect(),
		MouseX: fx.ctx.Input.MouseX,
		MouseY: fx.ctx.Input.MouseY,
		Now:    fx.now,
	})
}

func (fx *inventoryHoverFixture) moveOffBag() {
	fx.move(geometry.Pt(float32(inventoryBenchW-10), float32(inventoryBenchH-10)))
}

func assertHoverPaneDocked(t *testing.T, pane, owner image.Rectangle) {
	t.Helper()
	if pane.Empty() {
		t.Fatal("pane is missing")
	}
	if pane.Overlaps(owner) {
		t.Fatalf("pane %v covers the window %v", pane, owner)
	}
	gap := itemHoverPreviewGap
	flushRight := pane.Min.X == owner.Max.X+gap
	flushLeft := pane.Max.X == owner.Min.X-gap
	if !flushRight && !flushLeft {
		t.Fatalf("pane %v is not flush to the window %v", pane, owner)
	}
}

func TestItemHoverPaneAbsentUntilHover(t *testing.T) {
	fx := newInventoryHoverPreviewFixture(t)
	fx.settle()
	if fx.items.hover.open() || !fx.items.HoverRect().Empty() || fx.items.HoverPinned() {
		t.Fatal("pane was present with no item hovered")
	}
	fx.move(fx.cellPoint(3))
	fx.frame()
	if fx.items.hover.open() {
		t.Fatal("pane opened before the hover delay")
	}
	fx.rest(time.Duration(itemHoverPreviewShowDelayMS+20) * time.Millisecond)
	if fx.items.HoverItem() != fx.item(3) {
		t.Fatalf("pane item = %+v, want %+v", fx.items.HoverItem(), fx.item(3))
	}
	assertHoverPaneDocked(t, fx.items.HoverRect(), fx.bagRect())
}

func TestItemHoverPaneHidesOnLeaveUnlessPinned(t *testing.T) {
	fx := newInventoryHoverPreviewFixture(t)
	fx.move(fx.cellPoint(3))
	fx.rest(time.Duration(itemHoverPreviewShowDelayMS+20) * time.Millisecond)
	if !fx.items.hover.open() {
		t.Fatal("pane did not open on hover")
	}
	fx.moveOffBag()
	fx.rest(time.Duration(itemHoverPreviewHideDelayMS+20) * time.Millisecond)
	if fx.items.hover.open() || fx.items.HoverPinned() {
		t.Fatal("unpinned pane stayed open after leave")
	}

	fx.move(fx.cellPoint(3))
	fx.rest(time.Duration(itemHoverPreviewShowDelayMS+20) * time.Millisecond)
	fx.pinHover(fx.item(3))
	fx.frame()
	if !fx.items.HoverPinned() {
		t.Fatal("right click did not pin the pane")
	}
	fx.moveOffBag()
	fx.rest(time.Duration(itemHoverPreviewHideDelayMS+40) * time.Millisecond)
	if !fx.items.HoverPinned() || fx.items.HoverItem() != fx.item(3) {
		t.Fatal("pinned pane closed on leave")
	}
}

func TestItemHoverPanePinStateMachine(t *testing.T) {
	fx := newInventoryHoverPreviewFixture(t)
	fx.move(fx.cellPoint(3))
	fx.rest(time.Duration(itemHoverPreviewShowDelayMS+20) * time.Millisecond)
	first := fx.item(3)
	fx.pinHover(first)
	fx.frame()
	if !fx.items.HoverPinned() || fx.items.HoverItem() != first {
		t.Fatal("first pin failed")
	}
	if len(fx.items.descriptions) != 0 {
		t.Fatal("pin opened a floating description")
	}

	// Hovering another item must not replace a pinned description.
	fx.move(fx.cellPoint(8))
	fx.rest(time.Duration(itemHoverPreviewSwitchDelayMS+itemHoverPreviewShowDelayMS+40) * time.Millisecond)
	if !fx.items.HoverPinned() || fx.items.HoverItem() != first {
		t.Fatalf("hover replaced the pinned item: %+v", fx.items.HoverItem())
	}

	// Right-clicking another item pins that one instead.
	second := fx.item(8)
	fx.pinHover(second)
	fx.frame()
	if !fx.items.HoverPinned() || fx.items.HoverItem() != second {
		t.Fatalf("pin did not switch to the new item: %+v", fx.items.HoverItem())
	}

	// Right-clicking the pinned item again unpins; the pointer is still on
	// it, so the pane stays as a regular hover.
	fx.pinHover(second)
	fx.frame()
	if fx.items.HoverPinned() {
		t.Fatal("second right click did not unpin")
	}
	if fx.items.HoverItem() != second {
		t.Fatal("unpin while hovering hid the pane")
	}
	fx.moveOffBag()
	fx.rest(time.Duration(itemHoverPreviewHideDelayMS+20) * time.Millisecond)
	if fx.items.hover.open() {
		t.Fatal("unpinned pane stayed open after leave")
	}
}

func TestItemHoverPaneClosesWithInventoryTabAndSearch(t *testing.T) {
	fx := newInventoryHoverPreviewFixture(t)
	fx.move(fx.cellPoint(2))
	fx.rest(time.Duration(itemHoverPreviewShowDelayMS+20) * time.Millisecond)
	fx.pinHover(fx.item(2))
	fx.frame()
	if !fx.items.HoverPinned() {
		t.Fatal("not pinned")
	}

	fx.window.dismissPinnedHover()
	fx.window.UpdateHoverPreview(fx.ctx, fx.now)
	if fx.items.hover.open() || fx.items.HoverPinned() {
		t.Fatal("tab/search unpin left the pane open")
	}

	fx.move(fx.cellPoint(2))
	fx.rest(time.Duration(itemHoverPreviewShowDelayMS+20) * time.Millisecond)
	fx.pinHover(fx.item(2))
	fx.frame()
	fx.window.Toggle(fx.ctx)
	fx.window.UpdateHoverPreview(fx.ctx, fx.now)
	if fx.items.hover.open() || fx.items.HoverPinned() {
		t.Fatal("closing the inventory left the pane open")
	}
}

func TestItemHoverPaneCloseBoxUnpins(t *testing.T) {
	fx := newInventoryHoverPreviewFixture(t)
	fx.move(fx.cellPoint(4))
	fx.rest(time.Duration(itemHoverPreviewShowDelayMS+20) * time.Millisecond)
	fx.pinHover(fx.item(4))
	fx.frame()
	if fx.items.hover.info == nil || !fx.items.HoverPinned() {
		t.Fatal("pane was not pinned")
	}
	fx.items.hover.info.Close()
	fx.items.SyncHoverPane(fx.ctx)
	if fx.items.hover.open() || fx.items.HoverPinned() {
		t.Fatal("closing the pane did not unpin it")
	}
}

func TestItemHoverPaneFollowsMovedWindow(t *testing.T) {
	fx := newInventoryHoverPreviewFixture(t)
	fx.move(fx.cellPoint(1))
	fx.rest(time.Duration(itemHoverPreviewShowDelayMS+20) * time.Millisecond)
	before := fx.items.HoverRect()
	assertHoverPaneDocked(t, before, fx.bagRect())
	fx.window.x += 80
	fx.window.y += 40
	fx.window.UpdateHoverPreview(fx.ctx, fx.now)
	after := fx.items.HoverRect()
	if after == before {
		t.Fatal("pane did not follow the moved inventory")
	}
	assertHoverPaneDocked(t, after, fx.bagRect())
	if after.Min.X-before.Min.X != 80 || after.Min.Y-before.Min.Y != 40 {
		t.Fatalf("pane moved from %v to %v, want +80,+40", before, after)
	}
}

func TestItemHoverPaneFlipsWhenTheRightSideIsBlocked(t *testing.T) {
	fx := newInventoryHoverPreviewFixture(t)
	width, height := fx.window.currentSize(inventoryBagWidth, inventoryBagHeight)
	fx.window.SetSize(width, height)
	fx.window.setPosition(fx.ctx, inventoryBenchW-windowScreenMargin-width, 200)
	fx.settle()
	fx.move(fx.cellPoint(1))
	fx.rest(time.Duration(itemHoverPreviewShowDelayMS+20) * time.Millisecond)
	pane := fx.items.HoverRect()
	owner := fx.bagRect()
	assertHoverPaneDocked(t, pane, owner)
	if pane.Max.X != owner.Min.X-itemHoverPreviewGap {
		t.Fatalf("pane %v was not flipped to the left of %v", pane, owner)
	}
}

func writeHoverPaneShot(t *testing.T, fx *inventoryHoverFixture, name string) {
	t.Helper()
	img := fx.pixels()
	if img == nil {
		return
	}
	region := fx.bagRect()
	if r := fx.items.HoverRect(); !r.Empty() {
		region = region.Union(r)
	}
	pad := 32
	crop := image.Rect(region.Min.X-pad, region.Min.Y-pad, region.Max.X+pad, region.Max.Y+pad).Intersect(img.Bounds())
	out := img.SubImage(crop)
	dir := "/tmp/goro-shots/hover-pane"
	if env := os.Getenv("GORO_SHOT_OUT"); env != "" {
		dir = env
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	err = png.Encode(f, out)
	_ = f.Close()
	if err != nil {
		t.Fatal(err)
	}
}

func TestItemHoverPaneShots(t *testing.T) {
	fx := newOpinionatedInventoryHoverFixture(t)
	fx.settle()
	if fx.items.hover.open() {
		t.Fatal("pane present with no hover")
	}
	writeHoverPaneShot(t, fx, "none-hovered.png")

	fx.restOnPane(opinionatedPaneBag, 2, 20)
	if !fx.items.hover.open() {
		t.Fatal("pane missing on hover")
	}
	assertHoverPaneDocked(t, fx.items.HoverRect(), fx.bagRect())
	writeHoverPaneShot(t, fx, "hovered.png")

	fx.pinHover(fx.items.HoverItem())
	fx.frame()
	fx.moveOffBag()
	fx.rest(time.Duration(itemHoverPreviewHideDelayMS+40) * time.Millisecond)
	if !fx.items.HoverPinned() {
		t.Fatal("pin was lost before the pinned shot")
	}
	writeHoverPaneShot(t, fx, "pinned.png")
}
