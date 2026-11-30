package ui

import (
	"github.com/gogpu/ui/geometry"
	"github.com/kivutar/goro/ui/rotheme"
)

var (
	attendancePad             = 12
	attendanceGap             = 6
	attendanceCellW           = 88
	attendanceCellH           = 72
	attendanceDays            = 20
	attendanceCols            = 5
	attendanceDayLabelH       = 16
	attendanceIconPad         = 4
	attendanceQtyW            = 28
	attendanceQtyH            = 14
	attendanceQtyInsetX       = 4
	attendanceQtyInsetY       = 4
	attendanceTooltipBelow    = 18
	attendanceTooltipAbove    = 8
	attendanceMsgTitle        = 3473
	attendanceClaimedOverlayA = float32(0.55)
	attendanceLineLeading     = 5
	attendanceHeaderLines     = 3
	attendanceHeaderChars     = 48
	attendanceCharWidth       = float32(0.55)
)

func init() {
	s := rotheme.Section("attendance", "attendance check window")
	s.Int("padding", &attendancePad, 0, 32, "content padding")
	s.Int("gap", &attendanceGap, 0, 24, "cell gap")
	s.Int("cell_width", &attendanceCellW, 48, 160, "day cell width")
	s.Int("cell_height", &attendanceCellH, 40, 200, "day cell height at the default day-label size")
	s.Int("days", &attendanceDays, 1, 31, "calendar days")
	s.Int("columns", &attendanceCols, 1, 10, "calendar columns")
	s.Int("day_label_height", &attendanceDayLabelH, 8, 48, "minimum day label row height")
	s.Int("icon_pad", &attendanceIconPad, 0, 16, "icon inset inside a day cell")
	s.Int("qty_width", &attendanceQtyW, 8, 64, "quantity label width")
	s.Int("qty_height", &attendanceQtyH, 8, 32, "quantity label height")
	s.Int("qty_inset_x", &attendanceQtyInsetX, 0, 24, "quantity label right inset")
	s.Int("qty_inset_y", &attendanceQtyInsetY, 0, 24, "quantity label bottom inset")
	s.Int("tooltip_below", &attendanceTooltipBelow, 0, 48, "tooltip offset below the pointer")
	s.Int("tooltip_above", &attendanceTooltipAbove, 0, 48, "tooltip offset above the pointer")
	s.Int("msg_title", &attendanceMsgTitle, 0, 10000, "msgstringtable title id")
	s.Float("claimed_overlay_alpha", &attendanceClaimedOverlayA, 0, 1, "icon dimming on claimed days")
	s.Int("line_leading", &attendanceLineLeading, 0, 16, "extra pixels above the text size for a header or day label line")
	s.Int("header_lines", &attendanceHeaderLines, 1, 8, "header text lines")
	s.Int("header_chars", &attendanceHeaderChars, 8, 80, "widest header line in characters, used to size the window at large text scales")
	s.Float("char_width", &attendanceCharWidth, 0.4, 1.2, "average glyph width as a multiple of text size")
}

func attendanceLineH() int {
	h := int(rotheme.Default.Typography.TextSize) + attendanceLineLeading
	if h < 1 {
		return 1
	}
	return h
}

func attendanceUsedDayLabelH() int {
	h := attendanceLineH()
	if h < attendanceDayLabelH {
		return attendanceDayLabelH
	}
	return h
}

func attendanceUsedCellH() int {
	extra := attendanceUsedDayLabelH() - attendanceDayLabelH
	if extra < 0 {
		extra = 0
	}
	return attendanceCellH + extra
}

func attendanceRows() int {
	if attendanceCols <= 0 {
		return 0
	}
	return (attendanceDays + attendanceCols - 1) / attendanceCols
}

func attendanceBoardW() int {
	cols := attendanceCols
	if cols <= 0 {
		return 0
	}
	return cols*attendanceCellW + (cols-1)*attendanceGap
}

func attendanceBoardH() int {
	rows := attendanceRows()
	if rows <= 0 {
		return 0
	}
	return rows*attendanceUsedCellH() + (rows-1)*attendanceGap
}

func attendanceHeaderH() int {
	lines := attendanceHeaderLines
	if lines < 1 {
		lines = 1
	}
	return lines*attendanceLineH() + (lines-1)*attendanceGap
}

func attendanceHeaderTextW() int {
	size := rotheme.Default.Typography.TextSize
	if size < 1 {
		size = 1
	}
	w := int(size*attendanceCharWidth+0.5) * attendanceHeaderChars
	if w < 0 {
		return 0
	}
	return w
}

func attendanceContentInnerW() int {
	w := attendanceBoardW()
	if hw := attendanceHeaderTextW(); hw > w {
		w = hw
	}
	return w
}

func attendanceContentW() int {
	return attendanceContentInnerW() + attendancePad*2
}

func attendanceContentH() int {
	return attendancePad*2 + attendanceHeaderH() + attendanceGap + attendanceBoardH()
}

func attendanceWindowSize() (int, int) {
	border := int(windowBorderWidth) * 2
	if border < 0 {
		border = 0
	}
	return attendanceContentW() + border, ROWindowTitleHeight + attendanceContentH() + ROWindowFooterHeight + border
}

func attendanceCellOrigin(col, row int) (int, int) {
	return col * (attendanceCellW + attendanceGap), row * (attendanceUsedCellH() + attendanceGap)
}

func attendanceIconRect(cell geometry.Rect) geometry.Rect {
	cellH := attendanceUsedCellH()
	if cellH <= 0 || attendanceCellW <= 0 {
		return cell
	}
	labelH := cell.Height() * float32(attendanceUsedDayLabelH()) / float32(cellH)
	pad := cell.Width() * float32(attendanceIconPad) / float32(attendanceCellW)
	availW := cell.Width() - pad*2
	availH := cell.Height() - labelH - pad*2
	side := availW
	if availH < side {
		side = availH
	}
	if side < 0 {
		side = 0
	}
	x := cell.Min.X + (cell.Width()-side)/2
	y := cell.Min.Y + pad
	return geometry.NewRect(x, y, side, side)
}

func attendanceDayRect(cell geometry.Rect) geometry.Rect {
	cellH := attendanceUsedCellH()
	if cellH <= 0 {
		return cell
	}
	labelH := cell.Height() * float32(attendanceUsedDayLabelH()) / float32(cellH)
	return geometry.NewRect(cell.Min.X, cell.Max.Y-labelH, cell.Width(), labelH)
}

func attendanceQtyRect(icon geometry.Rect) geometry.Rect {
	cellH := attendanceUsedCellH()
	if attendanceCellW <= 0 || cellH <= 0 {
		return icon
	}
	w := icon.Width() * float32(attendanceQtyW) / float32(attendanceCellW)
	h := icon.Height() * float32(attendanceQtyH) / float32(cellH)
	if h <= 0 {
		h = icon.Height()
	}
	insetX := icon.Width() * float32(attendanceQtyInsetX) / float32(attendanceCellW)
	insetY := icon.Height() * float32(attendanceQtyInsetY) / float32(cellH)
	return geometry.NewRect(icon.Max.X-insetX-w, icon.Max.Y-insetY-h, w, h)
}
