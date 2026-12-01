package ui

import (
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"

	"github.com/kivutar/goro/ui/rotheme"
)

// slotOverlayOffsets are the 1px outline passes drawn behind overlay text.
func slotOverlayOffsets() [][2]float32 {
	d := slotOverlayOutline
	if d <= 0 {
		return nil
	}
	return [][2]float32{{-d, 0}, {d, 0}, {0, -d}, {0, d}, {-d, -d}, {d, d}, {-d, d}, {d, -d}}
}

// slotOverlayFontFor is the screen-pixel font for a slot or cell of the
// given height, matching slotOverlayFont at the token hotbar slot size.
func slotOverlayFontFor(height float32) float32 {
	if height <= 0 {
		return slotOverlayFont
	}
	px := slotOverlayFont * height / float32(shortcutSlot)
	if px < slotOverlayMinFont {
		px = slotOverlayMinFont
	}
	return px
}

// drawSlotOverlayText draws a bold numeral (or short label) in the current
// theme's overlay colours: a contrast-adjusted fill plus an inverse outline,
// so the text stays readable on any icon in every built-in theme.
//
// font is a screen-pixel size (already scaled with the slot or cell).
// DrawText multiplies by the live content scale, so this divides it back
// out. A font of 0 uses slotOverlayFontFor(rect.Height()), which is only
// right when rect is the slot or cell itself.
func drawSlotOverlayText(canvas widget.Canvas, text string, rect geometry.Rect, font float32, align widget.TextAlign) {
	if canvas == nil || text == "" || rect.Width() < 1 || rect.Height() < 1 {
		return
	}
	scale := rotheme.ContentScale()
	if scale <= 0 {
		scale = 1
	}
	if font <= 0 {
		font = slotOverlayFontFor(rect.Height())
	}
	px := font / scale
	outline := rotheme.OverlayOutlineColor()
	for _, off := range slotOverlayOffsets() {
		shifted := geometry.NewRect(rect.Min.X+off[0], rect.Min.Y+off[1], rect.Width(), rect.Height())
		rotheme.DrawText(canvas, text, shifted, px, outline, true, align)
	}
	rotheme.DrawText(canvas, text, rect, px, rotheme.OverlayTextColor(), true, align)
}
