package ui

import (
	"math"

	"github.com/gogpu/ui/widget"

	"github.com/kivutar/goro/ui/rotheme"
)

// [hotbar] defaults. slot_size, slot_gap, row_gap and padding are already
// registered in layout_tokens.go; this file adds the rest of the bar.
//
// The bar is one constrained unit: its design size is the token grid for
// the shown rows, and a corner drag scales that whole grid by one factor
// (the aspect stays locked). + and - add or remove a row at the current
// button size, so the bar grows or shrinks vertically by one row.
var (
	shortcutSlot                    = 34
	shortcutGap                     = 2
	shortcutRowGap                  = 2
	shortcutPad                     = 3
	shortcutCols                    = 9
	shortcutMinRows                 = 1
	shortcutControlGap              = 2
	shortcutControlPad              = 2
	shortcutGripWidth               = 10
	shortcutGripMarkW               = 2
	shortcutGripMarkH               = 24
	shortcutGripMarkRadius  float32 = 1
	shortcutIconInset               = 1
	shortcutLabelH                  = 16
	shortcutAmountBottom            = 18
	shortcutAmountInset             = 3
	shortcutSkillLabelX             = 3
	shortcutSkillLabelInset         = 6
	shortcutTooltipGap              = 2
	shortcutHintH                   = 11
	shortcutHintFont        float32 = 9
	shortcutDragSlop                = 4
	shortcutScaleMin        float32 = 0.6
	shortcutScaleMax        float32 = 2.5
	shortcutLevelOutline            = 1
	// slotOverlayFont is slightly larger than body text so stack counts
	// and skill levels stay readable in a slot corner.
	slotOverlayFont    float32 = 13
	slotOverlayMinFont float32 = 8
	slotOverlayOutline float32 = 1
	// Kept as layout tokens so existing ui-layout.ini keys still parse.
	// Draw uses rotheme.OverlayTextColor / OverlayOutlineColor instead:
	// these used to follow @background and vanished on dark themes.
	shortcutLevelText       = widget.RGBA8(255, 255, 255, 255)
	shortcutLevelOutlineCol = widget.RGBA8(0, 0, 0, 220)
)

func init() {
	rotheme.OnLayoutApplied(recomputeHotbarRows)
	s := rotheme.Section("hotbar", "skill and item hotbar")
	s.Int("columns", &shortcutCols, 1, 9, "hotbar columns")
	s.Int("min_rows", &shortcutMinRows, 1, 4, "minimum visible hotbar rows")
	s.Int("control_gap", &shortcutControlGap, 0, 32, "gap before the + and - row buttons")
	s.Int("control_padding", &shortcutControlPad, 0, 32, "padding after the row buttons")
	s.Int("grip_width", &shortcutGripWidth, 0, 48, "drag grip width")
	s.Int("grip_mark_width", &shortcutGripMarkW, 0, 24, "grip mark width")
	s.Int("grip_mark_height", &shortcutGripMarkH, 4, 96, "grip mark height")
	s.Float("grip_mark_radius", &shortcutGripMarkRadius, 0, 12, "grip mark corner radius")
	s.Int("icon_inset", &shortcutIconInset, 0, 32, "slot icon inset")
	s.Int("label_height", &shortcutLabelH, 6, 40, "slot label height")
	s.Int("amount_bottom", &shortcutAmountBottom, 0, 48, "item amount label offset from the slot bottom")
	s.Int("amount_inset", &shortcutAmountInset, 0, 24, "item amount label inset from the slot edges")
	s.Int("skill_label_x", &shortcutSkillLabelX, 0, 32, "skill level label inset from the slot left")
	s.Int("skill_label_inset", &shortcutSkillLabelInset, 0, 32, "skill level label inset from the slot edges")
	s.Int("tooltip_gap", &shortcutTooltipGap, 0, 32, "gap between the hotbar and its tooltip")
	s.Int("hint_height", &shortcutHintH, 0, 32, "hotkey strip height under each slot")
	s.Float("hint_font", &shortcutHintFont, 6, 24, "hotkey strip font size")
	s.Int("drag_slop", &shortcutDragSlop, 0, 32, "pointer travel before a slot press becomes a drag")
	s.Float("scale_min", &shortcutScaleMin, 0.25, 1, "smallest corner-drag scale")
	s.Float("scale_max", &shortcutScaleMax, 1, 6, "largest corner-drag scale")
	s.Int("level_outline", &shortcutLevelOutline, 0, 4, "skill level and item amount outline width")
	s.Color("level_text", &shortcutLevelText, "skill level and item amount text color (unused; draw uses contrast colours)")
	s.Color("level_outline_color", &shortcutLevelOutlineCol, "skill level and item amount outline color (unused; draw uses contrast colours)")
	s.Float("overlay_font", &slotOverlayFont, 8, 24, "stack count and skill level font size at a 34px slot")
	s.Float("overlay_min_font", &slotOverlayMinFont, 6, 16, "smallest stack count and skill level font size")
	s.Float("overlay_outline", &slotOverlayOutline, 0, 4, "stack count and skill level outline width")
}

// shortcutCellHeight is one slot plus the hotkey strip under it.
func shortcutCellHeight() int { return shortcutSlot + shortcutHintH }

func shortcutBarWidth() int {
	return shortcutGripWidth + shortcutGridWidth() + shortcutControlGap + shortcutControlColumnWidth()
}

// shortcutControlColumnWidth is the +/− column plus the trailing padding.
func shortcutControlColumnWidth() int {
	return int(rotheme.IconButtonSize) + shortcutControlPad
}

func shortcutControlColumnWidthAt(scale float32) int {
	return scaleInt(shortcutControlColumnWidth(), scale)
}

// shortcutRowControlRect is the +/− button stack in local window coordinates,
// including the trailing padding beside those buttons.
func shortcutRowControlRect(width, rows int, scale float32) (x, y, w, h int) {
	w = shortcutControlColumnWidthAt(scale)
	return width - w, scaleInt(shortcutControlTop(rows), scale), w,
		scaleInt(2*int(rotheme.IconButtonSize)+shortcutControlGap, scale)
}

func shortcutGridWidth() int {
	return shortcutCols*shortcutSlot + (shortcutCols-1)*shortcutGap + shortcutPad*2
}

// shortcutBarHeightForRows is the token (scale 1) height for rows.
func shortcutBarHeightForRows(rows int) int {
	rows = clampShortcutRows(rows)
	return shortcutPad*2 + rows*shortcutCellHeight() + maxInt(0, rows-1)*shortcutRowGap
}

// shortcutBarSize is the window size for rows at a uniform scale. Height
// follows width and rows only, so repeated layouts cannot creep.
func shortcutBarSize(rows int, scale float32) (int, int) {
	scale = clampShortcutScale(scale)
	return int(math.Round(float64(float32(shortcutBarWidth()) * scale))),
		int(math.Round(float64(float32(shortcutBarHeightForRows(rows)) * scale)))
}

func clampShortcutScale(scale float32) float32 {
	if scale <= 0 || math.IsNaN(float64(scale)) {
		return 1
	}
	if scale < shortcutScaleMin {
		return shortcutScaleMin
	}
	if scale > shortcutScaleMax {
		return shortcutScaleMax
	}
	return scale
}

// shortcutScaleForWidth recovers the scale from a saved or live width.
func shortcutScaleForWidth(width int) float32 {
	if width <= 0 {
		return 1
	}
	return clampShortcutScale(float32(width) / float32(shortcutBarWidth()))
}

// shortcutResizeScale is the aspect-locked corner drag: the axis that moved
// farther (relative to its design size) drives the scale; the other axis
// follows. maxW/maxH (zero for none) keep the bar on screen.
func shortcutResizeScale(rows, startW, startH, width, height, maxW, maxH int) float32 {
	designW := float32(shortcutBarWidth())
	designH := float32(shortcutBarHeightForRows(rows))
	dw := float32(width-startW) / designW
	dh := float32(height-startH) / designH
	start := float32(startW) / designW
	scale := start + dw
	if math.Abs(float64(dh)) > math.Abs(float64(dw)) {
		scale = float32(startH)/designH + dh
	}
	if maxW > 0 {
		scale = float32(math.Min(float64(scale), float64(float32(maxW)/designW)))
	}
	if maxH > 0 {
		scale = float32(math.Min(float64(scale), float64(float32(maxH)/designH)))
	}
	return clampShortcutScale(scale)
}

// shortcutSlotOrigin is a slot's token offset inside the bar. Row 0 is the
// F-key row at the top; added rows stack below it (1-9, Q-O, A-L).
func shortcutSlotOrigin(slot, rows int) (int, int) {
	row := slot / shortcutCols
	col := slot % shortcutCols
	fromTop := row // F row on top; hidden rows fall below the bar, outside it
	return shortcutGripWidth + shortcutPad + col*(shortcutSlot+shortcutGap),
		shortcutPad + fromTop*(shortcutCellHeight()+shortcutRowGap)
}

// shortcutControlTop centres the stacked + and - beside the F-key (top) row.
func shortcutControlTop(rows int) int {
	rows = clampShortcutRows(rows)
	rowTop := shortcutPad
	stack := 2*int(rotheme.IconButtonSize) + shortcutControlGap
	return rowTop + maxInt(0, (shortcutSlot-stack)/2)
}

// shortcutHintFontPx keeps the hotkey font proportional to the slot it sits
// under; DrawText multiplies by the content scale.
func shortcutHintFontPx() float32 { return shortcutHintFont }

func shortcutSlotSizeAt(scale float32) float32 { return float32(shortcutSlot) * scale }

func shortcutHintHeightAt(scale float32) float32 { return float32(shortcutHintH) * scale }

func shortcutDragMoved(dx, dy int) bool {
	return dx*dx+dy*dy > shortcutDragSlop*shortcutDragSlop
}
