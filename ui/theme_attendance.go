package ui

import (
	"github.com/gogpu/ui/geometry"
	"github.com/kivutar/goro/ui/rotheme"
)

var (
	attendanceWindowW         = 488
	attendanceWindowH         = 413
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
)

func init() {
	s := rotheme.Section("attendance", "attendance check window")
	s.Int("width", &attendanceWindowW, 180, 700, "window width")
	s.Int("height", &attendanceWindowH, 80, 600, "window height")
	s.Int("padding", &attendancePad, 0, 32, "content padding")
	s.Int("gap", &attendanceGap, 0, 24, "cell gap")
	s.Int("cell_width", &attendanceCellW, 48, 160, "day cell width")
	s.Int("cell_height", &attendanceCellH, 40, 140, "day cell height")
	s.Int("days", &attendanceDays, 1, 31, "calendar days")
	s.Int("columns", &attendanceCols, 1, 10, "calendar columns")
	s.Int("day_label_height", &attendanceDayLabelH, 8, 40, "day label row height")
	s.Int("icon_pad", &attendanceIconPad, 0, 16, "icon inset inside a day cell")
	s.Int("qty_width", &attendanceQtyW, 8, 64, "quantity label width")
	s.Int("qty_height", &attendanceQtyH, 8, 32, "quantity label height")
	s.Int("qty_inset_x", &attendanceQtyInsetX, 0, 24, "quantity label right inset")
	s.Int("qty_inset_y", &attendanceQtyInsetY, 0, 24, "quantity label bottom inset")
	s.Int("tooltip_below", &attendanceTooltipBelow, 0, 48, "tooltip offset below the pointer")
	s.Int("tooltip_above", &attendanceTooltipAbove, 0, 48, "tooltip offset above the pointer")
	s.Int("msg_title", &attendanceMsgTitle, 0, 10000, "msgstringtable title id")
	s.Float("claimed_overlay_alpha", &attendanceClaimedOverlayA, 0, 1, "icon dimming on claimed days")
}

func attendanceRows() int {
	if attendanceCols <= 0 {
		return 0
	}
	return attendanceDays / attendanceCols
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
	return rows*attendanceCellH + (rows-1)*attendanceGap
}

func attendanceCellOrigin(col, row int) (int, int) {
	return col * (attendanceCellW + attendanceGap), row * (attendanceCellH + attendanceGap)
}

func attendanceIconRect(cell geometry.Rect) geometry.Rect {
	if attendanceCellH <= 0 || attendanceCellW <= 0 {
		return cell
	}
	labelH := cell.Height() * float32(attendanceDayLabelH) / float32(attendanceCellH)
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
	if attendanceCellH <= 0 {
		return cell
	}
	labelH := cell.Height() * float32(attendanceDayLabelH) / float32(attendanceCellH)
	return geometry.NewRect(cell.Min.X, cell.Max.Y-labelH, cell.Width(), labelH)
}

func attendanceQtyRect(icon geometry.Rect) geometry.Rect {
	if attendanceCellW <= 0 || attendanceCellH <= 0 {
		return icon
	}
	w := icon.Width() * float32(attendanceQtyW) / float32(attendanceCellW)
	h := icon.Height() * float32(attendanceQtyH) / float32(attendanceCellH)
	if h <= 0 {
		h = icon.Height()
	}
	insetX := icon.Width() * float32(attendanceQtyInsetX) / float32(attendanceCellW)
	insetY := icon.Height() * float32(attendanceQtyInsetY) / float32(attendanceCellH)
	return geometry.NewRect(icon.Max.X-insetX-w, icon.Max.Y-insetY-h, w, h)
}
