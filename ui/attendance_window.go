package ui

import (
	"fmt"
	"image"

	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/res"
	"github.com/kivutar/goro/session"
	"github.com/kivutar/goro/ui/rotheme"
)

type attendanceCellState int

const (
	attendanceUpcoming attendanceCellState = iota // theme:ok cell state enum
	attendanceToday                               // theme:ok cell state enum
	attendanceClaimed                             // theme:ok cell state enum
)

type attendanceItemRequest struct {
	itemID int
	amount int
	x, y   int
}

type AttendanceWindow struct {
	Window
	data          int64
	day           int
	claimed       bool
	deferIcons    bool
	pendingRedraw bool
	icons         map[int]image.Image
	iconMiss      map[int]struct{}
	tooltip       tooltipState
	itemInfoWant  attendanceItemRequest
	board         *attendanceBoard
}

func (w *AttendanceWindow) syncSize() {
	width, height := attendanceWindowSize()
	w.EnsureWindow(width, height)
	w.SetSize(width, height)
}

func (w *AttendanceWindow) Open(ctx Context, data int64) {
	w.syncSize()
	w.ctx = ctx
	w.applyData(data)
	w.deferIcons = true
	w.Window.Open(ctx, w.widgetTree(ctx))
	w.OnLayoutReload(func() {
		w.syncSize()
		w.SetContent(w.widgetTree(w.ctx))
	})
	w.Publish(ctx)
}

func (w *AttendanceWindow) SetProgress(ctx Context, count int) {
	// ZC_UI_ACTION after a claim is the raw post-increment attendance_count.
	// count*10+claimed is only the open-UI payload.
	if count < 0 {
		count = 0
	}
	w.syncSize()
	w.ctx = ctx
	w.day = count
	w.claimed = true
	w.data = int64(count)*10 + 1
	w.deferIcons = true
	if !w.IsOpen() {
		w.Window.Open(ctx, w.widgetTree(ctx))
		w.OnLayoutReload(func() {
			w.syncSize()
			w.SetContent(w.widgetTree(w.ctx))
		})
	} else {
		w.SetContent(w.widgetTree(ctx))
	}
	w.Publish(ctx)
}

func (w *AttendanceWindow) applyData(data int64) {
	w.data = data
	w.claimed = data%10 != 0 // theme:ok attendance wire encoding (count*10 + claimed)
	w.day = int(data / 10)   // theme:ok attendance wire encoding
}

func (w *AttendanceWindow) Update(ctx Context, items *ItemWindows) bool {
	w.syncSize()
	if !w.IsOpen() {
		return false
	}
	w.ctx = ctx
	if w.deferIcons {
		// Draw the first frame before reading item icons from the GRF.
		w.deferIcons = false
		w.pendingRedraw = true
	} else {
		w.loadIcons(ctx)
	}
	if req := w.itemInfoWant; req.itemID != 0 {
		w.itemInfoWant = attendanceItemRequest{}
		if items != nil {
			items.openItem(ctx, session.InventoryItem{ItemID: uint32(req.itemID), Identified: true, Amount: req.amount}, req.x, req.y)
		}
	}
	if w.pendingRedraw {
		w.pendingRedraw = false
		if w.board != nil {
			w.board.SetNeedsRedraw(true)
		}
		if overlay := w.positionedOverlay(); overlay != nil {
			invalidateWindowRect(ctx, overlay.markFrameDirty())
		}
	}
	consumed := w.Window.Update(ctx)
	w.Publish(ctx)
	return consumed
}

func (w *AttendanceWindow) DrawTooltip(ctx Context, screen *render.Frame) {
	w.tooltip.Draw(ctx, screen)
}

func (w *AttendanceWindow) widgetTree(ctx Context) widget.Widget {
	w.board = newAttendanceBoard(w)
	width, height := attendanceWindowSize()
	return Win(
		Title(msgOr(ctx, attendanceMsgTitle, "Attendance Check")),
		CloseButton(true),
		OnClose(func() { w.hideTooltip(); w.Close(); w.Publish(ctx) }),
		Size(float32(width), float32(height)),
		Content(w.content(ctx)),
		Footer(rotheme.Button("Check Reward", func() { w.claim(ctx) })),
	)
}

func (w *AttendanceWindow) content(ctx Context) widget.Widget {
	lineH := float32(attendanceLineH())
	innerW := float32(attendanceContentInnerW())
	header := primitives.Box(
		primitives.Box(rotheme.Label("Event Period: Ongoing (20-day cycle, repeats)").MaxLines(1)).Height(lineH),
		primitives.Box(rotheme.Label(w.statusText()).MaxLines(1)).Height(lineH),
		primitives.Box(rotheme.Label(fmt.Sprintf("Remaining days: %d", w.remainingDays())).MaxLines(1)).Height(lineH),
	).Gap(float32(attendanceGap)).Width(innerW)
	board := primitives.Box(w.board).Width(float32(attendanceBoardW())).Height(float32(attendanceBoardH()))
	return primitives.Box(header, board).Padding(float32(attendancePad)).Gap(float32(attendanceGap)).Width(float32(attendanceContentW()))
}

func (w *AttendanceWindow) statusText() string {
	current := w.currentDay()
	if w.claimed || w.day >= attendanceDays {
		return fmt.Sprintf("%d Day attendance success", w.day)
	}
	return fmt.Sprintf("Click the item to claim day %d reward", current)
}

func (w *AttendanceWindow) remainingDays() int {
	remaining := attendanceDays - w.day
	if remaining < 0 {
		return 0
	}
	return remaining
}

func (w *AttendanceWindow) currentDay() int {
	current := w.day + 1
	if current > attendanceDays {
		return attendanceDays
	}
	return current
}

func (w *AttendanceWindow) cellState(day int) attendanceCellState {
	if day <= w.day {
		return attendanceClaimed
	}
	if day == w.currentDay() && !w.claimed {
		return attendanceToday
	}
	return attendanceUpcoming
}

func (w *AttendanceWindow) rewardFor(ctx Context, day int) res.AttendanceReward {
	for _, reward := range attendanceRewards(ctx) {
		if reward.Day == day {
			return reward
		}
	}
	return res.AttendanceReward{Day: day}
}

func (w *AttendanceWindow) itemName(ctx Context, itemID int) string {
	if itemID == 0 {
		return ""
	}
	if ctx.Resources != nil {
		if name, ok := ctx.Resources.ItemDisplayName(itemID, true); ok && name != "" {
			return name
		}
	}
	return fmt.Sprintf("Item %d", itemID)
}

func (w *AttendanceWindow) tooltipText(ctx Context, reward res.AttendanceReward) string {
	if reward.ItemID == 0 {
		return ""
	}
	name := w.itemName(ctx, reward.ItemID)
	if reward.Quantity > 0 {
		return fmt.Sprintf("%s x%d", name, reward.Quantity)
	}
	return name
}

func (w *AttendanceWindow) showTooltip(ctx Context, reward res.AttendanceReward) {
	text := w.tooltipText(ctx, reward)
	if text == "" || ctx.Input == nil {
		w.hideTooltip()
		return
	}
	w.tooltip.Show(ctx, text, ctx.Input.MouseX, ctx.Input.MouseY+attendanceTooltipBelow, ctx.Input.MouseY-attendanceTooltipAbove)
}

func (w *AttendanceWindow) hideTooltip() {
	w.tooltip.Hide()
}

func (w *AttendanceWindow) requestItemInfo(reward res.AttendanceReward, x, y int) {
	if reward.ItemID == 0 {
		return
	}
	w.hideTooltip()
	w.itemInfoWant = attendanceItemRequest{itemID: reward.ItemID, amount: reward.Quantity, x: x, y: y}
}

func (w *AttendanceWindow) claim(ctx Context) {
	if ctx.Network != nil && !w.claimed {
		_ = ctx.Network.SendAttendanceReward()
	}
}

func (w *AttendanceWindow) loadIcons(ctx Context) {
	if ctx.Resources == nil {
		return
	}
	loaded := false
	for _, reward := range attendanceRewards(ctx) {
		if reward.ItemID == 0 {
			continue
		}
		if _, ok := w.icons[reward.ItemID]; ok {
			continue
		}
		if _, miss := w.iconMiss[reward.ItemID]; miss {
			continue
		}
		w.loadItemIcon(ctx, reward.ItemID)
		loaded = true
	}
	if loaded {
		w.pendingRedraw = true
	}
}

func (w *AttendanceWindow) loadItemIcon(ctx Context, itemID int) {
	if w.icons == nil {
		w.icons = map[int]image.Image{}
	}
	if ctx.Resources == nil || itemID == 0 {
		w.markIconMiss(itemID)
		return
	}
	name, ok := ctx.Resources.ItemResourceName(itemID, true)
	if !ok {
		w.markIconMiss(itemID)
		return
	}
	img, _, err := res.LoadImageExact(ctx.Resources, res.ItemIconTextureCandidates(name))
	if err != nil || img == nil {
		w.markIconMiss(itemID)
		return
	}
	w.icons[itemID] = img
}

func (w *AttendanceWindow) markIconMiss(itemID int) {
	if w.iconMiss == nil {
		w.iconMiss = map[int]struct{}{}
	}
	w.iconMiss[itemID] = struct{}{}
	if w.icons == nil {
		w.icons = map[int]image.Image{}
	}
	w.icons[itemID] = nil
}

func (w *AttendanceWindow) iconFor(itemID int) image.Image {
	if w.icons == nil || itemID == 0 {
		return nil
	}
	return ApplyIconUpscaling(w.ctx.Resources, w.icons[itemID])
}

func attendanceRewards(ctx Context) []res.AttendanceReward {
	if ctx.Resources == nil {
		return nil
	}
	return ctx.Resources.AttendanceRewards()
}
