package ui

import (
	"image"

	"github.com/kivutar/goro/ui/rotheme"
)

// [item_hover_preview] defaults: the item description pane docked flush
// to the inventory (or cart) while an item is hovered or the pane is pinned.
var (
	itemHoverPreviewShowDelayMS   = 120
	itemHoverPreviewSwitchDelayMS = 60
	itemHoverPreviewHideDelayMS   = 150
	itemHoverPreviewGap           = 0
)

func init() {
	s := rotheme.Section("item_hover_preview", "item description pane docked to the inventory while hovering or pinned")
	s.Int("show_delay_ms", &itemHoverPreviewShowDelayMS, 0, 2000, "rest time before the description appears")
	s.Int("switch_delay_ms", &itemHoverPreviewSwitchDelayMS, 0, 2000, "rest time on another item before the description follows it")
	s.Int("hide_delay_ms", &itemHoverPreviewHideDelayMS, 0, 2000, "time off an item before an unpinned description closes")
	s.Int("gap", &itemHoverPreviewGap, 0, 64, "gap between the description and the window; 0 is flush")
}

// itemHoverPreviewRect docks the description flush against the owner
// window: immediately to the right if it fits, otherwise to the left.
// Vertically it lines up with the owner's top and is clamped on screen.
func itemHoverPreviewRect(screenW, screenH, w, h int, owner image.Rectangle) image.Rectangle {
	margin := windowScreenMargin
	gap := itemHoverPreviewGap
	y := clampWindowInt(owner.Min.Y, margin, maxInt(margin, screenH-h-margin))
	right := image.Rect(owner.Max.X+gap, y, owner.Max.X+gap+w, y+h)
	left := image.Rect(owner.Min.X-gap-w, y, owner.Min.X-gap, y+h)
	if right.Min.X >= margin && right.Max.X <= screenW-margin {
		return right
	}
	if left.Min.X >= margin && left.Max.X <= screenW-margin {
		return left
	}
	spaceRight := (screenW - margin) - (owner.Max.X + gap)
	spaceLeft := (owner.Min.X - gap) - margin
	x := owner.Max.X + gap
	if spaceLeft > spaceRight {
		x = owner.Min.X - gap - w
	}
	x = clampWindowInt(x, margin, maxInt(margin, screenW-w-margin))
	return image.Rect(x, y, x+w, y+h)
}
