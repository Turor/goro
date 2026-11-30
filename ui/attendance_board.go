package ui

import (
	"fmt"

	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/ui/rotheme"
)

type attendanceBoard struct {
	widget.WidgetBase
	win   *AttendanceWindow
	hover int
	cellW float32
	cellH float32
	gap   float32
}

func newAttendanceBoard(win *AttendanceWindow) *attendanceBoard {
	b := &attendanceBoard{win: win}
	b.SetVisible(true)
	b.SetEnabled(true)
	return b
}

func (b *attendanceBoard) Layout(ctx widget.Context, constraints geometry.Constraints) geometry.Size {
	scale := rotheme.ContentScale()
	b.cellW = float32(attendanceCellW) * scale
	b.cellH = float32(attendanceUsedCellH()) * scale
	b.gap = float32(attendanceGap) * scale
	pref := geometry.Sz(float32(attendanceBoardW())*scale, float32(attendanceBoardH())*scale)
	size := constraints.Constrain(pref)
	b.SetBounds(geometry.FromPointSize(b.Position(), size))
	return size
}

func (b *attendanceBoard) Draw(ctx widget.Context, canvas widget.Canvas) {
	if b.win == nil {
		return
	}
	uiCtx := b.win.ctx
	colors := rotheme.Default.Colors
	textSize := rotheme.Default.Typography.TextSize
	rows := attendanceRows()
	cols := attendanceCols
	for row := 0; row < rows; row++ {
		for col := 0; col < cols; col++ {
			day := row*cols + col + 1
			if day > attendanceDays {
				continue
			}
			cell := b.cellBounds(col, row)
			state := b.win.cellState(day)
			hovered := b.hover == day
			fill := attendanceFill(state, hovered)
			canvas.DrawRoundRect(cell, fill, rotheme.ButtonRadius)
			canvas.StrokeRoundRect(cell, colors.ButtonBorder, rotheme.ButtonRadius, 1)
			if state == attendanceToday {
				canvas.StrokeRoundRect(cell, colors.WindowBorder, rotheme.ButtonRadius, 1)
			}
			reward := b.win.rewardFor(uiCtx, day)
			icon := attendanceIconRect(cell)
			if img := b.win.iconFor(reward.ItemID); img != nil {
				drawFittedImage(canvas, img, icon)
				if state == attendanceClaimed {
					overlay := colors.Disabled
					overlay.A = attendanceClaimedOverlayA
					canvas.DrawRect(icon, overlay)
				}
			}
			if reward.Quantity > 0 {
				rotheme.DrawText(canvas, fmt.Sprintf("%d", reward.Quantity), attendanceQtyRect(icon), textSize, colors.TitleText, true, widget.TextAlignRight)
			}
			labelColor := colors.LabelText
			if state == attendanceClaimed {
				labelColor = colors.MutedText
			} else if state == attendanceToday {
				labelColor = colors.TitleText
			}
			rotheme.DrawText(canvas, fmt.Sprintf("%d Day", day), attendanceDayRect(cell), textSize, labelColor, state == attendanceToday, widget.TextAlignCenter)
		}
	}
}

func (b *attendanceBoard) Event(ctx widget.Context, e event.Event) bool {
	if b.win == nil {
		return false
	}
	switch ev := e.(type) {
	case *event.MouseEvent:
		day := b.dayAt(ev.Position)
		switch ev.MouseType {
		case event.MouseEnter, event.MouseMove:
			b.hover = day
			if day > 0 {
				reward := b.win.rewardFor(b.win.ctx, day)
				if reward.ItemID != 0 {
					b.win.showTooltip(b.win.ctx, reward)
				} else {
					b.win.hideTooltip()
				}
				ctx.SetCursor(widget.CursorPointer)
			} else {
				b.win.hideTooltip()
				ctx.SetCursor(widget.CursorDefault)
			}
			b.SetNeedsRedraw(true)
			return true
		case event.MouseLeave:
			b.hover = 0
			b.win.hideTooltip()
			ctx.SetCursor(widget.CursorDefault)
			b.SetNeedsRedraw(true)
			return false
		case event.MousePress:
			if day <= 0 {
				return true
			}
			reward := b.win.rewardFor(b.win.ctx, day)
			switch ev.Button {
			case event.ButtonLeft:
				if b.win.cellState(day) == attendanceToday {
					b.win.claim(b.win.ctx)
				}
			case event.ButtonRight:
				b.win.requestItemInfo(reward, int(ev.GlobalPosition.X), int(ev.GlobalPosition.Y))
			}
			return true
		}
		return true
	}
	return false
}

func (b *attendanceBoard) cellBounds(col, row int) geometry.Rect {
	bounds := b.Bounds()
	return geometry.NewRect(
		bounds.Min.X+float32(col)*(b.cellW+b.gap),
		bounds.Min.Y+float32(row)*(b.cellH+b.gap),
		b.cellW,
		b.cellH,
	)
}

func (b *attendanceBoard) dayAt(point geometry.Point) int {
	rows := attendanceRows()
	cols := attendanceCols
	for row := 0; row < rows; row++ {
		for col := 0; col < cols; col++ {
			day := row*cols + col + 1
			if day > attendanceDays {
				continue
			}
			if b.cellBounds(col, row).Contains(point) {
				return day
			}
		}
	}
	return 0
}

func attendanceFill(state attendanceCellState, hovered bool) widget.Color {
	colors := rotheme.Default.Colors
	switch state {
	case attendanceClaimed:
		return colors.Disabled
	case attendanceToday:
		return colors.ButtonHover
	default:
		if hovered {
			return colors.ButtonHover
		}
		return colors.Button
	}
}
