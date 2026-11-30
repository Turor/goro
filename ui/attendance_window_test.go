package ui

import (
	"strings"
	"testing"

	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"

	"github.com/kivutar/goro/input"
	"github.com/kivutar/goro/res"
	"github.com/kivutar/goro/session"
	"github.com/kivutar/goro/ui/rotheme"
)

func TestAttendanceCellStates(t *testing.T) {
	w := &AttendanceWindow{}
	w.applyData(30) // 3 days claimed, today not yet requested
	if w.cellState(1) != attendanceClaimed || w.cellState(3) != attendanceClaimed {
		t.Fatalf("days 1-3 should be claimed: day=%d claimed=%t", w.day, w.claimed)
	}
	if w.cellState(4) != attendanceToday {
		t.Fatalf("day 4 should be today, got %v", w.cellState(4))
	}
	if w.cellState(5) != attendanceUpcoming || w.cellState(20) != attendanceUpcoming {
		t.Fatalf("later days should be upcoming")
	}
	w.applyData(31)
	if w.cellState(3) != attendanceClaimed {
		t.Fatal("claimed days should stay claimed after today's request")
	}
	if w.cellState(4) != attendanceUpcoming {
		t.Fatalf("day 4 should not stay today once already requested, got %v", w.cellState(4))
	}
}

func TestAttendanceOpenDefersIconLoad(t *testing.T) {
	w := &AttendanceWindow{}
	ctx := attendanceTestContext()
	w.Open(ctx, 30)
	if !w.IsOpen() {
		t.Fatal("expected open window")
	}
	if !w.deferIcons {
		t.Fatal("Open should defer GRF icon loads")
	}
	if w.icons != nil {
		t.Fatal("Open must not load item icons")
	}
	w.Update(ctx, nil)
	if w.deferIcons {
		t.Fatal("first Update should consume the defer flag without loading")
	}
	w.Update(ctx, nil)
	if w.deferIcons {
		t.Fatal("defer flag should stay clear")
	}
}

func TestAttendanceTooltipAndRightClick(t *testing.T) {
	w := &AttendanceWindow{}
	ctx := attendanceTestContext()
	ctx.Input.MouseX = 40
	ctx.Input.MouseY = 80
	w.ctx = ctx
	w.applyData(30)
	reward := res.AttendanceReward{Day: 4, ItemID: 501, Quantity: 5}
	if got := w.tooltipText(ctx, reward); got != "Item 501 x5" {
		t.Fatalf("tooltip = %q", got)
	}
	w.showTooltip(ctx, reward)
	if !w.tooltip.Open() || w.tooltip.Text() != "Item 501 x5" {
		t.Fatalf("tooltip state %+v", w.tooltip)
	}
	w.requestItemInfo(reward, 40, 80)
	if w.tooltip.Open() {
		t.Fatal("right-click should hide the tooltip")
	}
	if w.itemInfoWant.itemID != 501 || w.itemInfoWant.amount != 5 || w.itemInfoWant.x != 40 || w.itemInfoWant.y != 80 {
		t.Fatalf("item info request %+v", w.itemInfoWant)
	}
	w.Open(ctx, 30)
	w.Update(ctx, nil)
	if w.itemInfoWant.itemID != 0 {
		t.Fatal("Update should consume the item-info request")
	}
}

func TestAttendanceStatusMatchesRoBrowser(t *testing.T) {
	w := &AttendanceWindow{}
	w.applyData(30)
	if !strings.Contains(w.statusText(), "day 4") {
		t.Fatalf("status = %q", w.statusText())
	}
	if w.remainingDays() != 17 {
		t.Fatalf("remaining = %d", w.remainingDays())
	}
	w.applyData(31)
	if !strings.Contains(w.statusText(), "3 Day attendance success") {
		t.Fatalf("claimed status = %q", w.statusText())
	}
}

func TestAttendanceWindowSizeFitsAllDays(t *testing.T) {
	restore := rotheme.Default.Typography.TextSize
	t.Cleanup(func() { rotheme.Default.Typography.TextSize = restore })

	for _, size := range []float32{11, 16, 22} {
		t.Run(textSizeName(size), func(t *testing.T) {
			rotheme.Default.Typography.TextSize = size
			width, height := attendanceWindowSize()
			if width < attendanceContentW() || height < attendanceContentH()+ROWindowTitleHeight+ROWindowFooterHeight {
				t.Fatalf("window %dx%d is smaller than content %dx%d plus chrome", width, height, attendanceContentW(), attendanceContentH())
			}
			content := height - ROWindowTitleHeight - ROWindowFooterHeight
			if content < attendanceContentH() {
				t.Fatalf("content area %d < needed %d at text size %v", content, attendanceContentH(), size)
			}
			if attendanceRows()*attendanceUsedCellH()+(attendanceRows()-1)*attendanceGap != attendanceBoardH() {
				t.Fatalf("board height %d does not match %d rows of cell %d", attendanceBoardH(), attendanceRows(), attendanceUsedCellH())
			}
			if attendanceUsedDayLabelH() < attendanceLineH() {
				t.Fatalf("day label %d is shorter than the text line %d", attendanceUsedDayLabelH(), attendanceLineH())
			}

			w := &AttendanceWindow{}
			ctx := attendanceTestContext()
			w.Open(ctx, 30)
			if w.width != width || w.height != height+w.heightDelta {
				t.Fatalf("open size %dx%d, want %dx%d (delta %d)", w.width, w.height, width, height+w.heightDelta, w.heightDelta)
			}
			root := w.widgetTree(ctx)
			layoutWidget(root, w.width, w.height)
			if w.board == nil {
				t.Fatal("missing board")
			}
			assertAttendanceCellsFit(t, w.board, size)
		})
	}
}

func textSizeName(size float32) string {
	switch size {
	case 11:
		return "default"
	case 16:
		return "medium"
	case 22:
		return "large"
	default:
		return "custom"
	}
}

func attendanceTestContext() Context {
	return Context{Input: input.NewState(), UIManager: NewManager(), ScreenW: 1600, ScreenH: 1200, Session: &session.Session{}}
}

func assertAttendanceCellsFit(t *testing.T, board *attendanceBoard, textSize float32) {
	t.Helper()
	ctx := widget.NewContext()
	prefW := float32(attendanceBoardW())
	prefH := float32(attendanceBoardH())
	size := board.Layout(ctx, geometry.Constraints{MinWidth: prefW, MaxWidth: prefW, MinHeight: prefH, MaxHeight: prefH})
	if size.Width+1 < prefW || size.Height+1 < prefH {
		t.Fatalf("board laid out at %v, want at least %gx%g (text %v)", size, prefW, prefH, textSize)
	}
	bounds := board.Bounds()
	if bounds.Width() <= 0 || bounds.Height() <= 0 {
		t.Fatalf("empty board bounds %v", bounds)
	}
	rows := attendanceRows()
	cols := attendanceCols
	seen := 0
	for row := 0; row < rows; row++ {
		for col := 0; col < cols; col++ {
			day := row*cols + col + 1
			if day > attendanceDays {
				continue
			}
			seen++
			cell := board.cellBounds(col, row)
			if cell.Min.X < bounds.Min.X-1 || cell.Max.X > bounds.Max.X+1 || cell.Min.Y < bounds.Min.Y-1 || cell.Max.Y > bounds.Max.Y+1 {
				t.Fatalf("day %d cell %v overflows board %v at text size %v", day, cell, bounds, textSize)
			}
			label := attendanceDayRect(cell)
			if label.Min.Y < cell.Min.Y-1 || label.Max.Y > cell.Max.Y+1 {
				t.Fatalf("day %d label %v overflows cell %v", day, label, cell)
			}
			icon := attendanceIconRect(cell)
			if icon.Max.Y > label.Min.Y+1 {
				t.Fatalf("day %d icon %v overlaps label %v", day, icon, label)
			}
		}
	}
	if seen != attendanceDays {
		t.Fatalf("laid out %d days, want %d", seen, attendanceDays)
	}
}
