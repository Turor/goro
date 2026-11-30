package ui

import (
	"image"

	"github.com/kivutar/goro/ui/rotheme"
)

// [item_hover_preview] defaults: the item description that pops up while the
// pointer rests on an item in the bag or cart, without pinning it.
var (
	itemHoverPreviewShowDelayMS   = 120
	itemHoverPreviewSwitchDelayMS = 60
	itemHoverPreviewHideDelayMS   = 150
	itemHoverPreviewGap           = 8
)

func init() {
	s := rotheme.Section("item_hover_preview", "item description shown while hovering a bag or cart item")
	s.Int("show_delay_ms", &itemHoverPreviewShowDelayMS, 0, 2000, "rest time before the description appears")
	s.Int("switch_delay_ms", &itemHoverPreviewSwitchDelayMS, 0, 2000, "rest time on another item before the description follows it")
	s.Int("hide_delay_ms", &itemHoverPreviewHideDelayMS, 0, 2000, "time off an item before the description closes")
	s.Int("gap", &itemHoverPreviewGap, 0, 64, "gap between the description and the window or card splash")
}

// itemHoverPreviewRect places the description beside the window that asked
// for it, clear of the card splash: right of both if it fits, else left of
// both. When neither side has room it keeps clear of the splash and the
// pointer beside the window alone, and as a last resort clamps on screen.
func itemHoverPreviewRect(screenW, screenH, w, h int, owner, avoid image.Rectangle, mouseX, mouseY int) image.Rectangle {
	margin := windowScreenMargin
	gap := itemHoverPreviewGap
	y := clampWindowInt(mouseY-itemInfoOpenOffsetY, margin, maxInt(margin, screenH-h-margin))
	at := func(x int) image.Rectangle { return image.Rect(x, y, x+w, y+h) }
	fits := func(r image.Rectangle) bool { return r.Min.X >= margin && r.Max.X <= screenW-margin }
	pointer := image.Rect(mouseX, mouseY, mouseX+1, mouseY+1)
	clear := owner
	if !avoid.Empty() {
		clear = clear.Union(avoid)
	}
	for _, r := range []image.Rectangle{at(clear.Max.X + gap), at(clear.Min.X - gap - w)} {
		if fits(r) {
			return r
		}
	}
	for _, r := range []image.Rectangle{at(owner.Max.X + gap), at(owner.Min.X - gap - w)} {
		if fits(r) && !r.Overlaps(avoid) && !r.Overlaps(pointer) {
			return r
		}
	}
	x := clampWindowInt(owner.Max.X+gap, margin, maxInt(margin, screenW-w-margin))
	return at(x)
}
