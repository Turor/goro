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

// itemHoverPreviewRect anchors the pane's top-left corner to the owner
// window's top-right corner, plus the configured gap. It is not flipped
// to the left and is not clamped to the screen, so it may sit partly
// off-screen when the owner is at the right or bottom edge.
func itemHoverPreviewRect(w, h int, owner image.Rectangle) image.Rectangle {
	gap := itemHoverPreviewGap
	x := owner.Max.X + gap
	y := owner.Min.Y
	return image.Rect(x, y, x+w, y+h)
}
