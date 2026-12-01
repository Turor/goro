package ui

import (
	"math"
	"testing"

	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/config"
	"github.com/kivutar/goro/input"
	"github.com/kivutar/goro/session"
	"github.com/kivutar/goro/ui/rotheme"
)

func hotbarTestContext() Context {
	return Context{ScreenW: 1600, ScreenH: 1200, UIManager: NewManager(), Input: input.NewState(), Session: &session.Session{}}
}

// cornerDrag drives the real grip: press on the bottom-right corner, move by
// dx,dy, release.
func cornerDrag(t *testing.T, bar *ShortcutBar, ctx Context, dx, dy int) {
	t.Helper()
	bar.Update(ctx, nil)
	gx, gy := bar.window.x+bar.window.width-2, bar.window.y+bar.window.height-2
	ctx.Input.SetMousePosition(gx, gy)
	ctx.Input.SetMouseButton(input.MouseButtonLeft, true)
	bar.Update(ctx, nil)
	if !bar.window.resizing {
		t.Fatal("corner press did not start a resize")
	}
	ctx.Input.EndFrame()
	ctx.Input.SetMousePosition(gx+dx, gy+dy)
	bar.Update(ctx, nil)
	ctx.Input.EndFrame()
	ctx.Input.SetMouseButton(input.MouseButtonLeft, false)
	bar.Update(ctx, nil)
	ctx.Input.EndFrame()
	bar.Update(ctx, nil)
}

func assertHotbarAspect(t *testing.T, bar *ShortcutBar) float32 {
	t.Helper()
	rows := bar.visibleRowCount()
	scale := bar.barScale()
	w, h := shortcutBarSize(rows, scale)
	if bar.window.width != w || bar.window.height != h {
		t.Fatalf("bar %dx%d is off the locked aspect for %d rows at %.3f (want %dx%d)", bar.window.width, bar.window.height, rows, scale, w, h)
	}
	return scale
}

func TestHotbarCornerDragScalesUniformly(t *testing.T) {
	for _, tc := range []struct {
		name   string
		dx, dy int
		grow   bool
	}{
		{"width only", 160, 0, true},
		{"height only", 0, 40, true},
		{"both", 120, 30, true},
		{"shrink width", -100, 0, false},
		{"shrink height", 0, -15, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := hotbarTestContext()
			bar := &ShortcutBar{}
			bar.Update(ctx, nil)
			w0, h0 := bar.window.width, bar.window.height
			cornerDrag(t, bar, ctx, tc.dx, tc.dy)
			scale := assertHotbarAspect(t, bar)
			if tc.grow != (scale > 1) || scale == 1 {
				t.Fatalf("scale %.3f after %+d,%+d", scale, tc.dx, tc.dy)
			}
			if (bar.window.width > w0) != (bar.window.height > h0) {
				t.Fatalf("one axis changed alone: %dx%d -> %dx%d", w0, h0, bar.window.width, bar.window.height)
			}
			if got := bar.window.elementScale(); math.Abs(float64(got-scale)) > 0.02 {
				t.Fatalf("elements scale %.3f, bar scale %.3f", got, scale)
			}
		})
	}
}

func TestHotbarDragFollowsTheAxisThatMovedFarther(t *testing.T) {
	rows := 2
	w, h := shortcutBarSize(rows, 1)
	if got := shortcutResizeScale(rows, w, h, w+w/2, h+1, 0, 0); math.Abs(float64(got-1.5)) > 0.01 {
		t.Fatalf("width-led drag scale %.3f, want 1.5", got)
	}
	if got := shortcutResizeScale(rows, w, h, w+1, h*2, 0, 0); math.Abs(float64(got-2)) > 0.01 {
		t.Fatalf("height-led drag scale %.3f, want 2", got)
	}
	if got := shortcutResizeScale(rows, w, h, w*10, h*10, 0, 0); got != shortcutScaleMax {
		t.Fatalf("scale %.3f not clamped to max", got)
	}
	if got := shortcutResizeScale(rows, w, h, 1, 1, 0, 0); got != shortcutScaleMin {
		t.Fatalf("scale %.3f not clamped to min", got)
	}
	if got := shortcutResizeScale(rows, w, h, w*3, h*3, w*2, 0); math.Abs(float64(got-2)) > 0.01 {
		t.Fatalf("scale %.3f did not stop at the screen edge", got)
	}
}

func TestHotbarRowsGrowAndShrinkTheBarAtTheSameButtonSize(t *testing.T) {
	for _, userSized := range []bool{false, true} {
		ctx := hotbarTestContext()
		bar := &ShortcutBar{}
		bar.Update(ctx, nil)
		if userSized {
			cornerDrag(t, bar, ctx, 150, 0)
		}
		scale := bar.barScale()
		width := bar.window.width
		top := bar.window.y
		heights := []int{bar.window.height}
		for rows := 2; rows <= shortcutMaxRows; rows++ {
			bar.setVisibleRows(ctx, rows)
			bar.Update(ctx, nil)
			if bar.barScale() != scale || bar.window.width != width {
				t.Fatalf("adding row %d changed the button size: scale %.3f->%.3f width %d->%d", rows, scale, bar.barScale(), width, bar.window.width)
			}
			assertHotbarAspect(t, bar)
			if bar.window.y != top {
				t.Fatalf("adding row %d moved the top edge %d -> %d", rows, top, bar.window.y)
			}
			grew := bar.window.height - heights[len(heights)-1]
			want := float64(shortcutCellHeight()+shortcutRowGap) * float64(scale)
			if math.Abs(float64(grew)-want) > 1.5 {
				t.Fatalf("row %d grew the bar by %d, want one row (%.1f)", rows, grew, want)
			}
			heights = append(heights, bar.window.height)
		}
		for rows := shortcutMaxRows - 1; rows >= 1; rows-- {
			bar.setVisibleRows(ctx, rows)
			bar.Update(ctx, nil)
			if bar.window.height != heights[rows-1] || bar.window.width != width {
				t.Fatalf("removing to %d rows: %dx%d, want %dx%d", rows, bar.window.width, bar.window.height, width, heights[rows-1])
			}
		}
	}
}

func TestHotbarHeightNeverCreeps(t *testing.T) {
	ctx := hotbarTestContext()
	bar := &ShortcutBar{}
	bar.setVisibleRows(ctx, 3)
	bar.Update(ctx, nil)
	cornerDrag(t, bar, ctx, 37, 11)
	w, h := bar.window.width, bar.window.height
	for i := 0; i < 300; i++ {
		bar.Publish(ctx, nil, nil)
		bar.Update(ctx, nil)
		layoutWidget(bar.window.content, bar.window.width, bar.window.height)
	}
	if bar.window.width != w || bar.window.height != h {
		t.Fatalf("bar crept from %dx%d to %dx%d", w, h, bar.window.width, bar.window.height)
	}
}

func TestHotbarSavedSizeRestoresScaleAndRows(t *testing.T) {
	ctx := hotbarTestContext()
	bar := &ShortcutBar{}
	bar.setVisibleRows(ctx, 2)
	bar.Update(ctx, nil)
	cornerDrag(t, bar, ctx, 90, 0)
	saved := bar.SavedPosition()
	scale := bar.barScale()
	if saved.Width != bar.window.width || saved.Height != bar.window.height {
		t.Fatalf("saved %+v, window %dx%d", saved, bar.window.width, bar.window.height)
	}
	next := &ShortcutBar{}
	next.RestorePosition(ctx, saved)
	next.SetVisibleRows(ctx, 2)
	next.Update(ctx, nil)
	if math.Abs(float64(next.barScale()-scale)) > 0.01 {
		t.Fatalf("restored scale %.3f, want %.3f", next.barScale(), scale)
	}
	assertHotbarAspect(t, next)
	// An old free-form saved size snaps onto the locked aspect.
	odd := &ShortcutBar{}
	odd.RestorePosition(ctx, config.WindowPosition{X: 10, Y: 10, Width: 500, Height: 300, Set: true})
	odd.Update(ctx, nil)
	assertHotbarAspect(t, odd)
}

func TestHotbarSlotButtonsFollowTheScale(t *testing.T) {
	ctx := hotbarTestContext()
	bar := &ShortcutBar{}
	bar.setVisibleRows(ctx, 2)
	bar.Update(ctx, nil)
	cornerDrag(t, bar, ctx, 200, 0)
	layoutWidget(bar.window.content, bar.window.width, bar.window.height)
	scale := bar.barScale()
	var slots []*shortcutSlotButton
	var walk func(widget.Widget)
	walk = func(w widget.Widget) {
		if w == nil {
			return
		}
		if s, ok := w.(*shortcutSlotButton); ok {
			slots = append(slots, s)
		}
		for _, c := range w.Children() {
			walk(c)
		}
	}
	walk(bar.window.content)
	if len(slots) != 2*shortcutCols {
		t.Fatalf("found %d slots, want %d", len(slots), 2*shortcutCols)
	}
	for _, s := range slots {
		want := float32(shortcutSlot) * scale
		if r := s.slotRect(); math.Abs(float64(r.Width()-want)) > 1 || math.Abs(float64(r.Height()-want)) > 1 {
			t.Fatalf("slot %d is %.1fx%.1f, want %.1f square", s.slot, r.Width(), r.Height(), want)
		}
	}
	// Screen-space hit tests use the same scaled geometry after layout.
	for _, slot := range []int{0, shortcutCols - 1, shortcutCols, 2*shortcutCols - 1} {
		x, y := bar.slotBounds(ctx, slot)
		if got, ok := bar.slotAt(ctx, x+2, y+2); !ok || got != slot {
			t.Fatalf("slot %d hit (%d,%v)", slot, got, ok)
		}
	}
	// The F-key row is the top row; the number row sits below it.
	_, fy := bar.slotBounds(ctx, 0)
	_, ny := bar.slotBounds(ctx, shortcutCols)
	if ny <= fy {
		t.Fatalf("number row y %d is not below the F row y %d", ny, fy)
	}
}

func TestHotbarHasNoTabOrRotateControls(t *testing.T) {
	ctx := hotbarTestContext()
	bar := &ShortcutBar{}
	bar.Update(ctx, nil)
	for _, label := range widgetLabels(bar.window.content) {
		t.Fatalf("hotbar shows a label %q; it should only have slots and + / -", label)
	}
	ctx.Input.SetKey(input.KeyF12, true)
	if bar.UpdateKeyboardInput(ctx, nil, false) {
		t.Fatal("F12 still rotates the bar")
	}
}

func widgetLabels(root widget.Widget) []string {
	var out []string
	var walk func(widget.Widget)
	walk = func(w widget.Widget) {
		if w == nil {
			return
		}
		if text, ok := w.(interface{ Content() string }); ok && text.Content() != "" {
			out = append(out, text.Content())
		}
		for _, c := range w.Children() {
			walk(c)
		}
	}
	walk(root)
	return out
}

func pressSlotWidget(bar *ShortcutBar, ctx Context, slot int, button event.Button) {
	x, y := bar.slotBounds(ctx, slot)
	root := bar.window.Widget()
	root.Layout(widget.NewContext(), geometry.Constraints{})
	pos := geometry.Pt(float32(x+4), float32(y+4))
	state := event.ButtonStateLeft
	if button == event.ButtonRight {
		state = event.ButtonStateRight
	}
	root.Event(widget.NewContext(), event.NewMouseEvent(event.MousePress, button, state, pos, pos, event.ModNone))
	ctx.Input.SetMousePosition(x+4, y+4)
}

func TestHotbarDragOffRemovesAndDragOntoSlotSwaps(t *testing.T) {
	ctx := hotbarTestContext()
	actions := &skillWindowTestRenderer{}
	bar := &ShortcutBar{}
	bar.setVisibleRows(ctx, 2)
	bar.slots[0] = shortcutSlotState{kind: shortcutSkill, skillID: 6, skillLevel: 2}
	bar.slots[shortcutCols+3] = shortcutSlotState{kind: shortcutItem, itemID: 501, identified: true}
	bar.Update(ctx, actions)

	// Swap: drag slot 0 onto the number-row slot 4.
	pressSlotWidget(bar, ctx, 0, event.ButtonLeft)
	ctx.Input.SetMouseButton(input.MouseButtonLeft, true)
	bar.Update(ctx, actions)
	tx, ty := bar.slotBounds(ctx, shortcutCols+3)
	ctx.Input.EndFrame()
	ctx.Input.SetMousePosition(tx+5, ty+5)
	bar.Update(ctx, actions)
	if !bar.press.dragging {
		t.Fatal("moving past the slop did not start a slot drag")
	}
	ctx.Input.EndFrame()
	ctx.Input.SetMouseButton(input.MouseButtonLeft, false)
	bar.Update(ctx, actions)
	if bar.slots[shortcutCols+3].skillID != 6 || bar.slots[0].itemID != 501 || actions.used.ID != 0 {
		t.Fatalf("swap failed: %+v / %+v used=%+v", bar.slots[0], bar.slots[shortcutCols+3], actions.used)
	}
	if ctx.Session.Hotkeys.Slots[shortcutCols+3].ID != 6 || ctx.Session.Hotkeys.Slots[0].ID != 501 {
		t.Fatal("swap did not save both hotkeys")
	}

	// Remove: drag the item off the bar into the world.
	ctx.Input.EndFrame()
	pressSlotWidget(bar, ctx, 0, event.ButtonLeft)
	ctx.Input.SetMouseButton(input.MouseButtonLeft, true)
	bar.Update(ctx, actions)
	ctx.Input.EndFrame()
	ctx.Input.SetMousePosition(bar.window.x+20, bar.window.y+bar.window.height+200)
	bar.Update(ctx, actions)
	ctx.Input.EndFrame()
	ctx.Input.SetMouseButton(input.MouseButtonLeft, false)
	bar.Update(ctx, actions)
	if bar.slots[0].kind != shortcutEmpty || ctx.Session.Hotkeys.Slots[0].ID != 0 {
		t.Fatalf("drag off the bar kept the slot: %+v", bar.slots[0])
	}
}

func TestHotbarRightClickOpensInfoAndKeepsTheSlot(t *testing.T) {
	ctx := hotbarTestContext()
	actions := &skillWindowTestRenderer{}
	bar := &ShortcutBar{}
	info := &ItemWindows{}
	bar.SetInfoWindows(info)
	bar.slots[0] = shortcutSlotState{kind: shortcutItem, itemID: 501, identified: true}
	bar.slots[1] = shortcutSlotState{kind: shortcutSkill, skillID: 6, skillLevel: 2}
	bar.Update(ctx, actions)
	pressSlotWidget(bar, ctx, 0, event.ButtonRight)
	pressSlotWidget(bar, ctx, 1, event.ButtonRight)
	if len(info.descriptions) != 2 || info.descriptions[0].item.ItemID != 501 || !info.descriptions[1].skill || !info.descriptions[1].IsOpen() {
		t.Fatalf("right-click did not open item and skill info: %d windows", len(info.descriptions))
	}
	if bar.slots[0].kind != shortcutItem || bar.slots[1].kind != shortcutSkill {
		t.Fatal("right-click cleared a slot")
	}
	// An empty slot opens nothing.
	pressSlotWidget(bar, ctx, 2, event.ButtonRight)
	if len(info.descriptions) != 2 {
		t.Fatal("right-click on an empty slot opened a window")
	}
}

func TestHotbarShowsLevelOnlyForMultiLevelSkills(t *testing.T) {
	if shortcutShowsSkillLevel(1) || shortcutShowsSkillLevel(0) || !shortcutShowsSkillLevel(10) {
		t.Fatal("skill level visibility is wrong")
	}
}

func TestHotbarRowsRunTopToBottom(t *testing.T) {
	ctx := hotbarTestContext()
	bar := &ShortcutBar{}
	bar.setVisibleRows(ctx, shortcutMaxRows)
	bar.Update(ctx, nil)
	prev := -1
	for row := 0; row < shortcutMaxRows; row++ {
		_, y := bar.slotBounds(ctx, row*shortcutCols)
		if y <= prev {
			t.Fatalf("row %d (y %d) is not below row %d (y %d)", row, y, row-1, prev)
		}
		prev = y
	}
	_, fy := bar.slotBounds(ctx, 0)
	if fy-bar.window.y > shortcutPad+1 {
		t.Fatalf("F row is not the top row: y %d, bar top %d", fy, bar.window.y)
	}
	// - removes the bottom-most row: the A row disappears, F stays on top.
	bar.setVisibleRows(ctx, shortcutMaxRows-1)
	bar.Update(ctx, nil)
	x, y := bar.slotBounds(ctx, 3*shortcutCols)
	if got, ok := bar.slotAt(ctx, x+2, y+2); ok && got == 3*shortcutCols {
		t.Fatal("removed A row still takes hits")
	}
	if _, y0 := bar.slotBounds(ctx, 0); y0 != fy {
		t.Fatal("removing a row moved the F row")
	}
}

func TestHotbarLevelTextHasAnOutline(t *testing.T) {
	if len(slotOverlayOffsets()) == 0 || rotheme.OverlayText() == rotheme.OverlayOutline() {
		t.Fatal("skill level text has no contrasting outline")
	}
}

func TestHotbarLevelIsABareNumber(t *testing.T) {
	if got := shortcutLevelLabel(10); got != "10" {
		t.Fatalf("level label = %q, want the bare number", got)
	}
}
