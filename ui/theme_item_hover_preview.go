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
	s.Int("gap", &itemHoverPreviewGap, 0, 64, "gap between the description and the window")
}

// itemHoverPreviewRect places the description beside the window that asked
// for it: right of it if it fits, else left of it, so it never covers the
// window or the pointer. When neither side has room it is clamped on screen,
// still kept off the pointer where the screen allows.
func itemHoverPreviewRect(screenW, screenH, w, h int, owner image.Rectangle, mouseX, mouseY int) image.Rectangle {
	margin := windowScreenMargin
	gap := itemHoverPreviewGap
	y := clampWindowInt(mouseY-itemInfoOpenOffsetY, margin, maxInt(margin, screenH-h-margin))
	at := func(x int) image.Rectangle { return image.Rect(x, y, x+w, y+h) }
	for _, r := range []image.Rectangle{at(owner.Max.X + gap), at(owner.Min.X - gap - w)} {
		if r.Min.X >= margin && r.Max.X <= screenW-margin {
			return r
		}
	}
	x := clampWindowInt(owner.Max.X+gap, margin, maxInt(margin, screenW-w-margin))
	r := at(x)
	if image.Pt(mouseX, mouseY).In(r) {
		// Too narrow for either side: keep the pointer free by moving the
		// description below or above it.
		below := clampWindowInt(mouseY+gap, margin, maxInt(margin, screenH-h-margin))
		r = image.Rect(x, below, x+w, below+h)
		if image.Pt(mouseX, mouseY).In(r) {
			above := clampWindowInt(mouseY-gap-h, margin, maxInt(margin, screenH-h-margin))
			r = image.Rect(x, above, x+w, above+h)
		}
	}
	return r
}
