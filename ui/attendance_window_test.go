package ui

import (
	"strings"
	"testing"

	"github.com/kivutar/goro/input"
	"github.com/kivutar/goro/res"
	"github.com/kivutar/goro/session"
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
	ctx := Context{Input: input.NewState(), UIManager: NewManager(), ScreenW: 1600, ScreenH: 1200, Session: &session.Session{}}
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
	ctx := Context{Input: input.NewState(), UIManager: NewManager(), ScreenW: 1600, ScreenH: 1200, Session: &session.Session{}}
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
