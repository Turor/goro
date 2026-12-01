package ui

import (
	"image"
	"time"

	"github.com/kivutar/goro/session"
)

// ItemHoverRequest is what a window with an item grid reports every update:
// the item under the pointer (zero when none) and the window's own rectangle,
// which the docked description pane sits flush against. Cancel closes an
// unpinned pane at once, e.g. on a drag. Unpin also releases a right-click
// pin, used when the inventory closes or its tab or search changes.
type ItemHoverRequest struct {
	Owner  any
	Item   session.InventoryItem
	Window image.Rectangle
	MouseX int
	MouseY int
	Cancel bool
	Unpin  bool
	Now    time.Time
}

// itemHoverPreview is the item description pane docked to the inventory
// (or cart). It is absent when nothing is hovered and nothing is pinned:
// not drawn, no empty frame, and it takes no input. Hovering an item
// shows it after a short rest; it follows the owner window as that window
// moves or is resized, and it is rebuilt only when the shown item changes.
// Leaving the item hides the pane unless it was pinned with a right-click.
// While pinned, hovering other items does not replace the description;
// right-clicking another item pins that one instead. Right-clicking the
// pinned item again, closing the pane, or closing the inventory unpins it.
type itemHoverPreview struct {
	info      *ItemInfoWindow
	owner     any
	item      session.InventoryItem
	pending   session.InventoryItem
	pendingAt time.Time
	seenAt    time.Time
	window    image.Rectangle
	pinned    bool
}

func (p *itemHoverPreview) open() bool {
	return p.info != nil && p.info.IsOpen() && !p.info.isOverlayHidden()
}

func (p *itemHoverPreview) rect() image.Rectangle {
	if !p.open() {
		return image.Rectangle{}
	}
	return image.Rect(p.info.x, p.info.y, p.info.x+p.info.width, p.info.y+p.info.height)
}

func (p *itemHoverPreview) close(ctx Context) {
	if p.info != nil && p.info.IsOpen() {
		p.info.tooltip.Hide()
		if p.info.positionedOverlay() != nil {
			p.info.HideOverlay(ctx)
		} else {
			p.info.Close()
			p.info.Publish(ctx)
		}
	}
	p.owner = nil
	p.item = session.InventoryItem{}
	p.pending = session.InventoryItem{}
	p.pinned = false
	p.window = image.Rectangle{}
}

// HideHover closes the docked item description so a modal picker such as
// item appraisal can receive the leftover click from using a Magnifier.
func (w *ItemWindows) HideHover(ctx Context) {
	if w == nil {
		return
	}
	w.hover.close(ctx)
}

// HideHoverFrom closes the docked pane when owner is the window that
// opened it, used when that inventory or cart is closed.
func (w *ItemWindows) HideHoverFrom(ctx Context, owner any) {
	if w == nil || w.hover.owner != owner {
		return
	}
	w.hover.close(ctx)
}

// HoverItem returns the item whose description is in the pane, or zero.
func (w *ItemWindows) HoverItem() session.InventoryItem {
	if !w.hover.open() {
		return session.InventoryItem{}
	}
	return w.hover.item
}

// HoverPinned reports whether the docked pane is held by a right-click.
func (w *ItemWindows) HoverPinned() bool {
	return w != nil && w.hover.pinned && w.hover.open()
}

// HoverRect is the docked description's screen rectangle, or empty.
func (w *ItemWindows) HoverRect() image.Rectangle { return w.hover.rect() }

// TogglePinHover pins the item's description in the docked pane, or unpins
// it when that same item is already pinned. Pinning a different item
// replaces the pinned description. The pane appears immediately, with no
// hover delay.
func (w *ItemWindows) TogglePinHover(ctx Context, r ItemHoverRequest) {
	if w == nil || r.Item.ItemID == 0 {
		return
	}
	p := &w.hover
	if p.pinned && p.item == r.Item && p.open() {
		p.pinned = false
		// The pointer is typically still on the item, so the pane stays up
		// as a regular hover and hides once the item is left.
		return
	}
	p.owner = r.Owner
	p.window = r.Window
	p.seenAt = r.Now
	p.pinned = true
	p.show(ctx, r)
}

// SyncHoverPane releases a pin if the player closed the pane with its
// close box, and keeps a visible pane docked to the last owner rectangle.
func (w *ItemWindows) SyncHoverPane(ctx Context) {
	if w == nil {
		return
	}
	p := &w.hover
	if p.pinned && p.info != nil && !p.open() {
		p.close(ctx)
	}
}

// UpdateHover applies one window's hover report.
func (w *ItemWindows) UpdateHover(ctx Context, r ItemHoverRequest) {
	if w == nil {
		return
	}
	p := &w.hover
	if p.owner != nil && r.Owner != nil && p.owner != r.Owner {
		return // another window's description
	}
	if p.pinned && p.info != nil && !p.open() {
		// The close box dismissed the pane.
		p.close(ctx)
	}
	if p.pinned {
		if r.Unpin {
			p.close(ctx)
			return
		}
		p.follow(ctx, r)
		return
	}
	if r.Unpin || r.Cancel || r.Item.ItemID == 0 || w.pinned(r.Item) {
		if !r.Cancel && !r.Unpin && r.Item.ItemID == 0 && p.open() {
			if r.Now.Sub(p.seenAt) < time.Duration(itemHoverPreviewHideDelayMS)*time.Millisecond {
				p.pending = session.InventoryItem{}
				return
			}
		}
		p.close(ctx)
		return
	}
	p.owner = r.Owner
	p.window = r.Window
	p.seenAt = r.Now
	if p.open() && r.Item == p.item {
		p.pending = session.InventoryItem{}
		p.follow(ctx, r)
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
		p.follow(ctx, r)
		return
	}
	p.show(ctx, r)
}

func (p *itemHoverPreview) show(ctx Context, r ItemHoverRequest) {
	if p.info == nil {
		p.info = &ItemInfoWindow{}
	}
	p.window = r.Window
	p.info.placeAt = func(width, height int) (int, int) {
		at := p.position(ctx, width, height)
		return at.Min.X, at.Min.Y
	}
	p.info.openItem(ctx, r.Item, r.MouseX, r.MouseY)
	p.item = r.Item
	p.pending = session.InventoryItem{}
	p.owner = r.Owner
}

func (p *itemHoverPreview) follow(ctx Context, r ItemHoverRequest) {
	if r.Window != (image.Rectangle{}) {
		p.window = r.Window
	}
	if !p.open() {
		return
	}
	at := p.position(ctx, p.info.width, p.info.height)
	p.info.setPosition(ctx, at.Min.X, at.Min.Y)
}

func (p *itemHoverPreview) position(ctx Context, width, height int) image.Rectangle {
	screenW, screenH := ctx.ScreenSize()
	return itemHoverPreviewRect(screenW, screenH, width, height, p.window)
}

func (w *ItemWindows) pinned(item session.InventoryItem) bool {
	for _, info := range w.descriptions {
		if info.IsOpen() && !info.skill && info.item == item {
			return true
		}
	}
	return false
}
