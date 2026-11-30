package ui

import (
	"image"
	"time"

	"github.com/kivutar/goro/session"
)

// ItemHoverRequest is what a window with an item grid reports every update:
// the item under the pointer (zero when none), the window's own rectangle and
// any overlay beside the pointer the description must not cover, such as
// the card splash. Cancel closes the description at once, e.g. on a drag.
type ItemHoverRequest struct {
	Owner  any
	Item   session.InventoryItem
	Window image.Rectangle
	Avoid  image.Rectangle
	MouseX int
	MouseY int
	Cancel bool
	Now    time.Time
}

// itemHoverPreview is the unpinned description: one ItemInfoWindow reused
// for every hovered item. It appears after a short rest, follows the hovered
// item after a shorter one, stays up across the gaps between cells and while
// the pointer is on it, and closes shortly after the pointer leaves. The
// description is built only when the shown item changes, so moving inside a
// cell costs nothing. Right-click still opens a pinned copy as before.
type itemHoverPreview struct {
	info      *ItemInfoWindow
	owner     any
	item      session.InventoryItem
	pending   session.InventoryItem
	pendingAt time.Time
	seenAt    time.Time
}

func (p *itemHoverPreview) open() bool { return p.info != nil && p.info.IsOpen() }

func (p *itemHoverPreview) rect() image.Rectangle {
	if !p.open() {
		return image.Rectangle{}
	}
	return image.Rect(p.info.x, p.info.y, p.info.x+p.info.width, p.info.y+p.info.height)
}

func (p *itemHoverPreview) close(ctx Context) {
	if p.open() {
		p.info.tooltip.Hide()
		p.info.Close()
		p.info.Publish(ctx)
	}
	p.owner = nil
	p.item = session.InventoryItem{}
	p.pending = session.InventoryItem{}
}

// HoverItem returns the item whose description is popped up, or zero.
func (w *ItemWindows) HoverItem() session.InventoryItem {
	if !w.hover.open() {
		return session.InventoryItem{}
	}
	return w.hover.item
}

// HoverRect is the popped-up description's screen rectangle, or empty.
func (w *ItemWindows) HoverRect() image.Rectangle { return w.hover.rect() }

// UpdateHover applies one window's hover report.
func (w *ItemWindows) UpdateHover(ctx Context, r ItemHoverRequest) {
	if w == nil {
		return
	}
	p := &w.hover
	if r.Cancel || r.Item.ItemID == 0 || w.pinned(r.Item) {
		if p.owner != nil && p.owner != r.Owner {
			return // another window's description
		}
		if !r.Cancel && r.Item.ItemID == 0 && p.open() {
			if ctx.Input != nil && pointInRect(ctx.Input.MouseX, ctx.Input.MouseY, p.info.x, p.info.y, p.info.width, p.info.height) {
				p.seenAt = r.Now
				return
			}
			if r.Now.Sub(p.seenAt) < time.Duration(itemHoverPreviewHideDelayMS)*time.Millisecond {
				p.pending = session.InventoryItem{}
				return
			}
		}
		p.close(ctx)
		return
	}
	p.owner = r.Owner
	p.seenAt = r.Now
	if p.open() && r.Item == p.item {
		p.pending = session.InventoryItem{}
		p.keepClear(ctx, r)
		return
	}
	if r.Item != p.pending {
		p.pending = r.Item
		p.pendingAt = r.Now
	}
	delay := itemHoverPreviewShowDelayMS
	if p.open() {
		delay = itemHoverPreviewSwitchDelayMS
	}
	if r.Now.Sub(p.pendingAt) < time.Duration(delay)*time.Millisecond {
		return
	}
	p.show(ctx, r)
}

func (p *itemHoverPreview) show(ctx Context, r ItemHoverRequest) {
	if p.info == nil {
		p.info = &ItemInfoWindow{}
	}
	p.info.placeAt = func(width, height int) (int, int) {
		at := p.position(ctx, r, width, height)
		return at.Min.X, at.Min.Y
	}
	p.info.openItem(ctx, r.Item, r.MouseX, r.MouseY)
	p.item = r.Item
	p.pending = session.InventoryItem{}
}

func (p *itemHoverPreview) position(ctx Context, r ItemHoverRequest, width, height int) image.Rectangle {
	screenW, screenH := ctx.ScreenSize()
	return itemHoverPreviewRect(screenW, screenH, width, height, r.Window, hoverAvoidRect(r.Avoid), r.MouseX, r.MouseY)
}

func (p *itemHoverPreview) place(ctx Context, r ItemHoverRequest) {
	at := p.position(ctx, r, p.info.width, p.info.height)
	p.info.setPosition(ctx, at.Min.X, at.Min.Y)
	p.info.Publish(ctx)
}

// keepClear moves the description only when the splash, which follows the
// pointer inside a cell, has slid under it.
func (p *itemHoverPreview) keepClear(ctx Context, r ItemHoverRequest) {
	if r.Avoid.Empty() || !p.rect().Overlaps(r.Avoid) {
		return
	}
	p.place(ctx, r)
}

// hoverAvoidRect widens the splash by one cell each way, since the splash
// follows the pointer across the cell while the description stays put.
func hoverAvoidRect(r image.Rectangle) image.Rectangle {
	if r.Empty() {
		return r
	}
	return image.Rect(r.Min.X-inventoryBagCell, r.Min.Y, r.Max.X+inventoryBagCell, r.Max.Y)
}

func (w *ItemWindows) pinned(item session.InventoryItem) bool {
	for _, info := range w.descriptions {
		if info.IsOpen() && !info.skill && info.item == item {
			return true
		}
	}
	return false
}
