package ui

import (
	"testing"

	"github.com/gogpu/gpucontext"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/config"
	"github.com/kivutar/goro/db"
	"github.com/kivutar/goro/input"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/session"
)

func TestShortcutSlotHotkeyRoundTrip(t *testing.T) {
	item := shortcutSlotState{kind: shortcutItem, itemID: 601, identified: true}
	itemHotkey := item.hotkey()
	if itemHotkey.Type != network.HotkeyTypeItem || itemHotkey.ID != 601 || itemHotkey.Level != 0 {
		t.Fatalf("item hotkey = %+v", itemHotkey)
	}
	if got := shortcutSlotFromHotkey(session.HotkeySlot{Type: itemHotkey.Type, ID: itemHotkey.ID, Level: itemHotkey.Level}); got.kind != shortcutItem || got.itemID != 601 || !got.identified {
		t.Fatalf("item slot = %+v", got)
	}

	skill := shortcutSlotState{kind: shortcutSkill, skillID: 6, skillLevel: 2}
	skillHotkey := skill.hotkey()
	if skillHotkey.Type != network.HotkeyTypeSkill || skillHotkey.ID != 6 || skillHotkey.Level != 2 {
		t.Fatalf("skill hotkey = %+v", skillHotkey)
	}
	if got := shortcutSlotFromHotkey(session.HotkeySlot{Type: skillHotkey.Type, ID: skillHotkey.ID, Level: skillHotkey.Level}); got != skill {
		t.Fatalf("skill slot = %+v, want %+v", got, skill)
	}
}

func TestShortcutBarSyncsFromSessionHotkeys(t *testing.T) {
	slots := make([]session.HotkeySlot, shortcutTotalSlots)
	slots[0] = session.HotkeySlot{Type: network.HotkeyTypeSkill, ID: 6, Level: 2}
	slots[1] = session.HotkeySlot{Type: network.HotkeyTypeItem, ID: 501}
	slots[shortcutCols+1] = session.HotkeySlot{Type: network.HotkeyTypeSkill, ID: 28, Level: 4}
	slots[2*shortcutCols] = session.HotkeySlot{Type: network.HotkeyTypeSkill, ID: 29, Level: 5}
	ctx := Context{Session: &session.Session{Hotkeys: session.Hotkeys{
		Loaded:  true,
		Version: 3,
		Slots:   slots,
	}}}

	bar := &ShortcutBar{}
	bar.SyncFromSession(ctx)
	if bar.slots[0] != (shortcutSlotState{kind: shortcutSkill, skillID: 6, skillLevel: 2}) {
		t.Fatalf("slot 1 = %+v", bar.slots[0])
	}
	if bar.slots[1].kind != shortcutItem || bar.slots[1].itemID != 501 {
		t.Fatalf("slot 2 = %+v", bar.slots[1])
	}
	if bar.slots[shortcutCols+1] != (shortcutSlotState{kind: shortcutSkill, skillID: 28, skillLevel: 4}) {
		t.Fatalf("second-row slot = %+v", bar.slots[shortcutCols+1])
	}
	if bar.slots[2*shortcutCols] != (shortcutSlotState{kind: shortcutSkill, skillID: 29, skillLevel: 5}) {
		t.Fatalf("third-row slot = %+v", bar.slots[2*shortcutCols])
	}
	if bar.hotkeyVersion != 3 {
		t.Fatalf("hotkey version = %d, want 3", bar.hotkeyVersion)
	}
}

func TestShortcutDropMarksShortcutOverlayDirty(t *testing.T) {
	app := &shortcutInvalidatingApp{}
	ctx := Context{
		ScreenW:   800,
		ScreenH:   600,
		UIApp:     app,
		UIManager: &shortcutInvalidatingManager{},
		Session:   &session.Session{},
	}
	bar := &ShortcutBar{}
	bar.Publish(ctx, nil, nil)
	if bar.window.published == nil {
		t.Fatal("shortcut bar root was not published")
	}
	x, y := bar.slotBounds(ctx, 0)

	if !bar.AcceptSkillDrop(ctx, session.Skill{ID: 6, Level: 2, Type: 1}, x+1, y+1) {
		t.Fatal("skill drop was not accepted")
	}
	if app.invalidates != 1 {
		t.Fatalf("shortcut drop invalidates = %d, want 1", app.invalidates)
	}
	if got := bar.slots[0]; got.kind != shortcutSkill || got.skillID != 6 || got.skillLevel != 2 {
		t.Fatalf("slot = %+v", got)
	}
}

func TestShortcutDropRejectsPassiveSkill(t *testing.T) {
	app := &shortcutInvalidatingApp{}
	ctx := Context{
		ScreenW:   800,
		ScreenH:   600,
		UIApp:     app,
		UIManager: &shortcutInvalidatingManager{},
		Session:   &session.Session{},
	}
	bar := &ShortcutBar{}
	bar.Publish(ctx, nil, nil)
	x, y := bar.slotBounds(ctx, 0)
	original := shortcutSlotState{kind: shortcutItem, itemID: 501}
	bar.slots[0] = original

	if !bar.AcceptSkillDrop(ctx, session.Skill{ID: db.SkillALDemonbane, Level: 10, Type: 0}, x+1, y+1) {
		t.Fatal("passive skill drop over shortcut should be consumed")
	}
	if bar.slots[0] != original {
		t.Fatalf("slot = %+v, want unchanged %+v", bar.slots[0], original)
	}
	if app.invalidates != 0 {
		t.Fatalf("shortcut drop invalidates = %d, want 0", app.invalidates)
	}
}

func TestShortcutBarVisibleRowsClamp(t *testing.T) {
	bar := &ShortcutBar{}
	if got := bar.visibleRowCount(); got != shortcutMinRows {
		t.Fatalf("default visible rows = %d, want %d", got, shortcutMinRows)
	}
	bar.setVisibleRows(Context{}, shortcutMaxRows+3)
	if got := bar.visibleRowCount(); got != shortcutMaxRows {
		t.Fatalf("max visible rows = %d, want %d", got, shortcutMaxRows)
	}
	bar.setVisibleRows(Context{}, 0)
	if got := bar.visibleRowCount(); got != shortcutMinRows {
		t.Fatalf("min visible rows = %d, want %d", got, shortcutMinRows)
	}
}

func TestShortcutDropUsesVisibleAdditionalRows(t *testing.T) {
	app := &shortcutInvalidatingApp{}
	ctx := Context{
		ScreenW:   800,
		ScreenH:   600,
		UIApp:     app,
		UIManager: &shortcutInvalidatingManager{},
		Session:   &session.Session{},
	}
	bar := &ShortcutBar{}
	bar.setVisibleRows(ctx, 2)
	x, y := bar.slotBounds(ctx, shortcutCols)

	if !bar.AcceptSkillDrop(ctx, session.Skill{ID: 6, Level: 2, Type: 1}, x+1, y+1) {
		t.Fatal("second-row skill drop was not accepted")
	}
	if got := bar.slots[shortcutCols]; got.kind != shortcutSkill || got.skillID != 6 || got.skillLevel != 2 {
		t.Fatalf("second-row slot = %+v", got)
	}
	if len(ctx.Session.Hotkeys.Slots) <= shortcutCols || ctx.Session.Hotkeys.Slots[shortcutCols].ID != 6 {
		t.Fatalf("session hotkeys = %+v", ctx.Session.Hotkeys.Slots)
	}
}

func TestShortcutDropUsesThirdVisibleRow(t *testing.T) {
	ctx := Context{
		ScreenW: 800,
		ScreenH: 600,
		Session: &session.Session{},
	}
	bar := &ShortcutBar{}
	bar.setVisibleRows(ctx, 3)
	slot := 2 * shortcutCols
	x, y := bar.slotBounds(ctx, slot)

	if !bar.AcceptSkillDrop(ctx, session.Skill{ID: 6, Level: 2, Type: 1}, x+1, y+1) {
		t.Fatal("third-row skill drop was not accepted")
	}
	if got := bar.slots[slot]; got.kind != shortcutSkill || got.skillID != 6 || got.skillLevel != 2 {
		t.Fatalf("third-row slot = %+v", got)
	}
}

func TestShortcutDropIgnoresHiddenRows(t *testing.T) {
	ctx := Context{
		ScreenW: 800,
		ScreenH: 600,
		Session: &session.Session{},
	}
	bar := &ShortcutBar{}
	x, y := bar.slotBounds(ctx, shortcutCols)

	if bar.AcceptSkillDrop(ctx, session.Skill{ID: 6, Level: 2, Type: 1}, x+1, y+1) {
		t.Fatal("hidden-row skill drop was accepted")
	}
	if got := bar.slots[shortcutCols]; got.kind != shortcutEmpty {
		t.Fatalf("hidden-row slot = %+v", got)
	}
}

func TestShortcutBarClearsCachedSlotsOnCharacterChange(t *testing.T) {
	bar := &ShortcutBar{}
	bar.charID = 1
	bar.hotkeyVersion = 4
	bar.slots[0] = shortcutSlotState{kind: shortcutSkill, skillID: 6, skillLevel: 2}
	bar.slots[shortcutTotalSlots-1] = shortcutSlotState{kind: shortcutSkill, skillID: 28, skillLevel: 4}
	ctx := Context{Session: &session.Session{
		CharID: 2,
		Hotkeys: session.Hotkeys{
			Loaded:  true,
			Version: 5,
			Slots:   make([]session.HotkeySlot, network.HotkeyListSlots2008),
		},
	}}

	bar.SyncFromSession(ctx)
	if got := bar.slots[0]; got.kind != shortcutEmpty {
		t.Fatalf("first-row stale slot = %+v", got)
	}
	if got := bar.slots[shortcutTotalSlots-1]; got.kind != shortcutEmpty {
		t.Fatalf("last-row stale slot = %+v", got)
	}
	if bar.charID != 2 {
		t.Fatalf("bar charID = %d, want 2", bar.charID)
	}
}

func TestShortcutBarAddedRowKeysFireOnlyWhenShown(t *testing.T) {
	cases := []struct {
		key  input.KeyCode
		row  int
		slot int
	}{
		{gpucontext.Key1, 1, shortcutCols},
		{gpucontext.Key9, 1, 2*shortcutCols - 1},
		{gpucontext.KeyQ, 2, 2 * shortcutCols},
		{gpucontext.KeyO, 2, 3*shortcutCols - 1},
		{gpucontext.KeyA, 3, 3 * shortcutCols},
		{gpucontext.KeyL, 3, 4*shortcutCols - 1},
	}
	for _, tc := range cases {
		for rows := 1; rows <= shortcutMaxRows; rows++ {
			inputState := input.NewState()
			inputState.SetKeyCode(tc.key, true)
			actions := &skillWindowTestRenderer{}
			bar := &ShortcutBar{visibleRows: rows}
			bar.slots[tc.slot] = shortcutSlotState{kind: shortcutSkill, skillID: 28, skillLevel: 4}
			ctx := shortcutBarActionContext(inputState)
			if bar.RowKeyBound(tc.key) != (rows > tc.row) {
				t.Fatalf("key %v rows %d bound = %v", tc.key, rows, !(rows > tc.row))
			}
			if bar.UpdateKeyboardInput(ctx, actions, true) || actions.used.ID != 0 {
				t.Fatalf("key %v fired while typing in chat", tc.key)
			}
			fired := bar.UpdateKeyboardInput(ctx, actions, false)
			if fired != (rows > tc.row) || fired && actions.used.ID != 28 {
				t.Fatalf("key %v rows %d fired=%v used=%+v", tc.key, rows, fired, actions.used)
			}
		}
	}
}

func TestShortcutBarSkipsKeyActivationWhenKeyboardBlocked(t *testing.T) {
	inputState := input.NewState()
	inputState.SetKey(input.Key1, true)
	actions := &shortcutBlockingActions{blocked: true}
	bar := &ShortcutBar{}
	bar.visibleRows = 2
	bar.slots[shortcutCols] = shortcutSlotState{kind: shortcutSkill, skillID: 6, skillLevel: 2}

	if bar.Update(shortcutBarActionContext(inputState), actions) {
		t.Fatal("blocked shortcut key was consumed")
	}
	if actions.used.ID != 0 {
		t.Fatalf("used skill = %+v, want none", actions.used)
	}
}

func TestShortcutLabelsFollowKeyRows(t *testing.T) {
	tests := map[int]string{
		0:                  "F1 / Z",
		shortcutCols - 1:   "F9 / .",
		shortcutCols:       "1",
		2*shortcutCols - 1: "9",
		2 * shortcutCols:   "Q",
		3 * shortcutCols:   "A",
		35:                 "L",
	}
	for slot, want := range tests {
		if got := shortcutLabelForSlot(slot, true); got != want {
			t.Fatalf("slot %d label = %q, want %q", slot, got, want)
		}
	}
	if shortcutLabelForSlot(0, false) != "F1" || shortcutHintLabel(shortcutCols) != "1" || shortcutHintLabel(36) != "" {
		t.Fatal("normal-mode labels did not follow the key rows")
	}
}

func shortcutBarActionContext(inputState *input.State) Context {
	return Context{
		ScreenW: 800,
		ScreenH: 600,
		Input:   inputState,
		Session: &session.Session{
			Skills: session.Skills{
				List: []session.Skill{
					{ID: 6, Level: 8, Type: 1, Name: "Provoke"},
					{ID: 28, Level: 10, Type: 1, Name: "Cold Bolt"},
				},
			},
		},
	}
}

type shortcutInvalidatingManager struct {
	overlays []widget.Widget
}

func (m *shortcutInvalidatingManager) AddOverlay(root widget.Widget) {
	m.overlays = append(m.overlays, root)
}

func (m *shortcutInvalidatingManager) RemoveOverlay(root widget.Widget) {
	for i, overlay := range m.overlays {
		if overlay == root {
			m.overlays = append(m.overlays[:i], m.overlays[i+1:]...)
			return
		}
	}
}

func (m *shortcutInvalidatingManager) Clear() {
	m.overlays = nil
}

type shortcutInvalidatingApp struct {
	invalidates int
}

type shortcutBlockingActions struct {
	skillWindowTestRenderer
	blocked bool
}

func (a *shortcutBlockingActions) KeyboardShortcutsBlocked(Context) bool {
	return a.blocked
}

func (a *shortcutInvalidatingApp) SetUIRoot(widget.Widget) {}

func (a *shortcutInvalidatingApp) Frame() {}

func (a *shortcutInvalidatingApp) Invalidate() {
	a.invalidates++
}

func (a *shortcutInvalidatingApp) Cursor() widget.CursorType {
	return widget.CursorDefault
}

func (a *shortcutInvalidatingApp) HoveredWidget() widget.Widget {
	return nil
}

func TestShortcutPublishDoesNotKeepOverlayDirty(t *testing.T) {
	ctx := Context{
		ScreenW:   800,
		ScreenH:   600,
		UIManager: NewManager(),
		Session:   &session.Session{},
	}
	bar := &ShortcutBar{}
	bar.Publish(ctx, nil, nil)
	if clear, ok := bar.window.placed.(interface {
		ClearRedraw()
		ClearSceneDirty()
	}); ok {
		clear.ClearRedraw()
		clear.ClearSceneDirty()
	} else {
		t.Fatal("shortcut overlay cannot simulate clean boundary")
	}

	bar.Publish(ctx, nil, nil)
	if redraw, ok := bar.window.placed.(interface{ NeedsRedraw() bool }); !ok || redraw.NeedsRedraw() {
		t.Fatal("shortcut publish dirtied an unchanged overlay")
	}
}

func TestShortcutBarDragPreservesPositionAndSlotInteractions(t *testing.T) {
	app := &windowDragTestApp{}
	ctx := Context{Input: input.NewState(), UIApp: app, UIManager: NewManager(), ScreenW: 1000, ScreenH: 700, Session: &session.Session{}}
	bar := &ShortcutBar{}
	actions := &skillWindowTestRenderer{}
	bar.Publish(ctx, actions, nil)
	x, y := bar.bounds(ctx)
	if bar.SavedPosition().Set {
		t.Fatal("automatic placement was saved as a dragged position")
	}
	ctx.Input.SetMousePosition(x+5, y+20)
	ctx.Input.SetMouseButton(input.MouseButtonLeft, true)
	if !bar.Update(ctx, actions) {
		t.Fatal("shortcut grip press was not consumed")
	}
	dragPastGrace(ctx.Input)
	if !bar.Update(ctx, actions) || !app.WindowDragActive() {
		t.Fatal("shortcut grip did not start a captured drag")
	}
	ctx.Input.EndFrame()
	ctx.Input.SetMousePosition(x-95, y+220)
	bar.Update(ctx, actions)
	if bar.window.x != x-100 || bar.window.y != y+200 {
		t.Fatalf("shortcut position = %d,%d", bar.window.x, bar.window.y)
	}
	content := bar.window.content
	bar.setVisibleRows(ctx, 2)
	bar.Update(ctx, actions)
	if bar.window.content != content || app.cancelToken != nil || !app.WindowDragActive() {
		t.Fatal("changing shortcut row interrupted the drag")
	}
	ctx.Input.EndFrame()
	ctx.Input.SetMouseButton(input.MouseButtonLeft, false)
	bar.Update(ctx, actions)
	ctx.Input.EndFrame()
	bar.Update(ctx, actions)
	if app.WindowDragActive() || app.cancelToken != nil || bar.window.content == content {
		t.Fatal("release did not finish the drag and display the selected row")
	}
	x, y = bar.bounds(ctx)
	bar.ResetOverlay(ctx)
	bar.Publish(ctx, actions, nil)
	if gotX, gotY := bar.bounds(ctx); gotX != x || gotY != y {
		t.Fatal("overlay reset lost the shortcut position")
	}
	sx, sy := bar.slotBounds(ctx, shortcutCols)
	skill := session.Skill{ID: 6, Level: 2, Type: 1}
	ctx.Session.Skills.List = []session.Skill{skill}
	if !bar.AcceptSkillDrop(ctx, skill, sx+10, sy+10) {
		t.Fatal("skill drop missed the moved shortcut slot")
	}
	root := bar.window.Widget()
	root.Layout(widget.NewContext(), geometry.Constraints{})
	pos := geometry.Pt(float32(sx+10), float32(sy+10))
	root.Event(widget.NewContext(), event.NewMouseEvent(event.MousePress, event.ButtonLeft, event.ButtonStateLeft, pos, pos, event.ModNone))
	ctx.Input.SetMousePosition(sx+10, sy+10)
	ctx.Input.SetMouseButton(input.MouseButtonLeft, true)
	bar.Update(ctx, actions)
	if bar.window.dragging || actions.used.ID != 0 {
		t.Fatal("pressing the moved slot dragged the bar or fired before release")
	}
	ctx.Input.EndFrame()
	ctx.Input.SetMouseButton(input.MouseButtonLeft, false)
	bar.Update(ctx, actions)
	if actions.used.ID != skill.ID {
		t.Fatal("releasing on the moved slot did not activate the skill")
	}
	bar.setVisibleRows(ctx, 3)
	if gotX, gotY := bar.bounds(ctx); gotX != x || gotY != y {
		t.Fatal("expanding shortcut rows reset the position")
	}
	ctx.ScreenH = 300
	bar.Publish(ctx, actions, nil)
	if bar.window.y+bar.window.height > ctx.ScreenH-windowScreenMargin {
		t.Fatal("expanded shortcut bar was left off screen after resizing")
	}
	sx, sy = bar.slotBounds(ctx, shortcutCols)
	cover := NewWindow(100, 80)
	cover.OpenAt(sx, sy, Win(Size(100, 80)))
	cover.Publish(ctx)
	if bar.AcceptSkillDrop(ctx, skill, sx+10, sy+10) {
		t.Fatal("shortcut accepted a drop through the window above it")
	}
}

func TestShortcutBarRestorePosition(t *testing.T) {
	ctx := Context{ScreenW: 1000, ScreenH: 700}
	bar := &ShortcutBar{}
	bar.SetVisibleRows(ctx, 3)
	want := config.WindowPosition{X: 100, Y: 200, Set: true}
	bar.RestorePosition(ctx, want)
	ctx.UIManager = NewManager()
	bar.Publish(ctx, nil, nil)
	bar.ResetOverlay(ctx)
	bar.Publish(ctx, nil, nil)
	if got := bar.SavedPosition(); got != want {
		t.Fatalf("published position = %+v, want %+v", got, want)
	}
	bar.RestorePosition(ctx, config.WindowPosition{X: 100000, Y: -100, Set: true})
	want = config.WindowPosition{X: ctx.ScreenW - bar.window.width - windowScreenMargin, Y: windowScreenMargin, Set: true}
	if got := bar.SavedPosition(); got != want {
		t.Fatalf("offscreen position = %+v, want %+v", got, want)
	}
}

func TestInventoryItemForShortcutFallsBackToItemID(t *testing.T) {
	s := &session.Session{
		Inventory: session.Inventory{
			Items: []session.InventoryItem{
				{Index: 8, ItemID: 501, Amount: 2},
				{Index: 14, ItemID: 601, Amount: 3},
			},
		},
	}

	item, ok := inventoryItemForShortcut(s, 99, 601)
	if !ok {
		t.Fatal("item not found")
	}
	if item.Index != 14 || item.ItemID != 601 {
		t.Fatalf("item = %+v", item)
	}
}

func TestInventoryItemForShortcutRejectsReusedIndexWithDifferentItem(t *testing.T) {
	s := &session.Session{
		Inventory: session.Inventory{
			Items: []session.InventoryItem{
				{Index: 12, ItemID: 602, Amount: 1},
			},
		},
	}

	item, ok := inventoryItemForShortcut(s, 12, 501)
	if ok {
		t.Fatalf("shortcut resolved reused index to wrong item: %+v", item)
	}
}

func TestShortcutBarClearsTotallyConsumedItem(t *testing.T) {
	app := &shortcutInvalidatingApp{}
	s := &session.Session{Hotkeys: session.Hotkeys{
		Loaded:  true,
		Version: 7,
		Slots: []session.HotkeySlot{
			{},
			{},
			{Type: network.HotkeyTypeItem, ID: 501},
			{Type: network.HotkeyTypeItem, ID: 602},
			{Type: network.HotkeyTypeItem, ID: 501},
		},
	}}
	ctx := Context{Session: s, UIApp: app}
	bar := &ShortcutBar{}
	bar.slots[2] = shortcutSlotState{kind: shortcutItem, itemIndex: 12, itemID: 501}
	bar.slots[3] = shortcutSlotState{kind: shortcutItem, itemIndex: 12, itemID: 602}
	bar.slots[4] = shortcutSlotState{kind: shortcutItem, itemIndex: 14, itemID: 501}

	if !bar.ClearDepletedItem(ctx, 12, 501) {
		t.Fatal("totally consumed item shortcuts were not cleared")
	}
	if bar.slots[2].kind != shortcutEmpty || bar.slots[4].kind != shortcutEmpty {
		t.Fatalf("consumed item shortcuts remain: slot3=%+v slot5=%+v", bar.slots[2], bar.slots[4])
	}
	if bar.slots[3].kind != shortcutItem || bar.slots[3].itemID != 602 {
		t.Fatalf("unrelated shortcut changed: slot4=%+v", bar.slots[3])
	}
	if s.Hotkeys.Slots[2].ID != 0 || s.Hotkeys.Slots[4].ID != 0 || s.Hotkeys.Slots[3].ID != 602 {
		t.Fatalf("session hotkeys = %+v", s.Hotkeys.Slots)
	}
	if app.invalidates != 1 {
		t.Fatalf("shortcut invalidates = %d, want 1", app.invalidates)
	}
}

func TestShortcutBarKeepsItemWhenAnotherStackRemains(t *testing.T) {
	s := &session.Session{Inventory: session.Inventory{Items: []session.InventoryItem{
		{Index: 14, ItemID: 501, Amount: 2},
	}}}
	bar := &ShortcutBar{}
	bar.slots[2] = shortcutSlotState{kind: shortcutItem, itemIndex: 12, itemID: 501}

	if bar.ClearDepletedItem(Context{Session: s}, 12, 501) {
		t.Fatal("item shortcut was cleared while another stack remained")
	}
	if bar.slots[2].kind != shortcutItem {
		t.Fatalf("item shortcut changed: %+v", bar.slots[2])
	}
}

func TestSkillForShortcutUsesSelectedLevel(t *testing.T) {
	s := &session.Session{
		Skills: session.Skills{
			List: []session.Skill{{ID: 6, Level: 8, Range: 9}},
		},
	}

	skill, ok := skillForShortcut(s, shortcutSlotState{kind: shortcutSkill, skillID: 6, skillLevel: 2})
	if !ok {
		t.Fatal("skill not found")
	}
	if skill.Level != 2 {
		t.Fatalf("shortcut skill level = %d, want selected level 2", skill.Level)
	}
}

func TestSkillForShortcutFallsBackAndClampsLevel(t *testing.T) {
	s := &session.Session{
		Skills: session.Skills{
			List: []session.Skill{{ID: 6, Level: 4, Range: 9}},
		},
	}

	skill, ok := skillForShortcut(s, shortcutSlotState{kind: shortcutSkill, skillID: 6})
	if !ok {
		t.Fatal("legacy skill shortcut not found")
	}
	if skill.Level != 4 {
		t.Fatalf("legacy shortcut level = %d, want learned level 4", skill.Level)
	}

	skill, ok = skillForShortcut(s, shortcutSlotState{kind: shortcutSkill, skillID: 6, skillLevel: 9})
	if !ok {
		t.Fatal("clamped skill shortcut not found")
	}
	if skill.Level != 4 {
		t.Fatalf("clamped shortcut level = %d, want learned level 4", skill.Level)
	}
}

func TestFixedLevelShortcutUsesLearnedLevel(t *testing.T) {
	s := &session.Session{Skills: session.Skills{List: []session.Skill{{
		ID: db.SkillCRShieldboomerang, Level: 5, Type: 1,
	}}}}

	skill, ok := skillForShortcut(s, shortcutSlotState{kind: shortcutSkill, skillID: db.SkillCRShieldboomerang, skillLevel: 2})
	if !ok {
		t.Fatal("Shield Boomerang shortcut skill not found")
	}
	if skill.Level != 5 {
		t.Fatalf("fixed-level Shield Boomerang shortcut level = %d, want learned level 5", skill.Level)
	}
}

func TestSkillForShortcutResolvesHomunculusSkills(t *testing.T) {
	s := &session.Session{
		Homunculus: session.Companion{
			Active: true,
			Skills: session.Skills{
				List: []session.Skill{{ID: db.SkillHvanCaprice, Level: 4, Type: 1, Name: "Caprice"}},
			},
		},
	}

	skill, ok := skillForShortcut(s, shortcutSlotState{kind: shortcutSkill, skillID: db.SkillHvanCaprice, skillLevel: 2})
	if !ok {
		t.Fatal("homunculus shortcut skill not found")
	}
	if skill.ID != db.SkillHvanCaprice || skill.Level != 2 || skill.Name != "Caprice" {
		t.Fatalf("homunculus shortcut skill = %+v", skill)
	}
}

func TestSkillForShortcutResolvesAndActivatesGuildSkills(t *testing.T) {
	skill := session.Skill{ID: db.SkillGdBattleorder, Level: 1, Type: 4, Name: "Battle Command"}
	s := &session.Session{Guild: session.Guild{Skills: []session.Skill{skill}}}
	entry := shortcutSlotState{kind: shortcutSkill, skillID: skill.ID, skillLevel: 1}

	resolved, ok := skillForShortcut(s, entry)
	if !ok {
		t.Fatal("guild shortcut skill not found")
	}
	if resolved.ID != skill.ID || resolved.Level != skill.Level || resolved.Name != skill.Name {
		t.Fatalf("guild shortcut skill = %+v, want %+v", resolved, skill)
	}

	actions := &skillWindowTestRenderer{}
	bar := &ShortcutBar{}
	bar.slots[0] = entry
	bar.activate(Context{Session: s}, actions, 0)
	if actions.used.ID != skill.ID || actions.used.Level != skill.Level {
		t.Fatalf("activated guild skill = %+v, want %+v", actions.used, skill)
	}
}

func TestSkillForShortcutPrefersMercenaryThenHomunculusBeforePlayer(t *testing.T) {
	s := &session.Session{
		Skills: session.Skills{
			List: []session.Skill{{ID: db.SkillMsBash, Level: 10, Type: 1, Name: "Player"}},
		},
		Homunculus: session.Companion{
			Active: true,
			Skills: session.Skills{
				List: []session.Skill{{ID: db.SkillMsBash, Level: 4, Type: 1, Name: "Homunculus"}},
			},
		},
		Mercenary: session.Companion{
			Active: true,
			Skills: session.Skills{
				List: []session.Skill{{ID: db.SkillMsBash, Level: 2, Type: 1, Name: "Mercenary"}},
			},
		},
	}

	skill, ok := skillForShortcut(s, shortcutSlotState{kind: shortcutSkill, skillID: db.SkillMsBash})
	if !ok {
		t.Fatal("shortcut skill not found")
	}
	if skill.Name != "Mercenary" || skill.Level != 2 {
		t.Fatalf("shortcut skill = %+v, want mercenary first", skill)
	}

	s.Mercenary.Active = false
	skill, ok = skillForShortcut(s, shortcutSlotState{kind: shortcutSkill, skillID: db.SkillMsBash})
	if !ok {
		t.Fatal("shortcut skill not found after mercenary deactivated")
	}
	if skill.Name != "Homunculus" || skill.Level != 4 {
		t.Fatalf("shortcut skill = %+v, want homunculus second", skill)
	}
}

func TestShortcutSkillTooltipUsesHotkeyAndName(t *testing.T) {
	bar := &ShortcutBar{}
	bar.slots[1] = shortcutSlotState{kind: shortcutSkill, skillID: 6, skillLevel: 2}
	bar.ctx = Context{
		ScreenW:   800,
		ScreenH:   600,
		UIManager: NewManager(),
		Session: &session.Session{
			Skills: session.Skills{
				List: []session.Skill{{ID: 6, Level: 8, Name: "Provoke"}},
			},
		},
	}

	bar.showTooltip(1)
	if !bar.tooltip.Open() {
		t.Fatal("tooltip should be open")
	}
	if got := bar.tooltipText(1); got != "[ F2 ] Provoke" {
		t.Fatalf("tooltip text = %q", got)
	}
	if got := bar.tooltip.Text(); got != "[ F2 ] Provoke" {
		t.Fatalf("published tooltip text = %q", got)
	}
}

func TestShortcutTooltipShowsHotkeyForEmptySlot(t *testing.T) {
	bar := &ShortcutBar{}
	bar.slots[0] = shortcutSlotState{kind: shortcutSkill, skillID: 6, skillLevel: 2}
	bar.ctx = Context{
		ScreenW:   800,
		ScreenH:   600,
		UIManager: NewManager(),
		Session: &session.Session{
			Skills: session.Skills{
				List: []session.Skill{{ID: 6, Level: 2, Name: "Provoke"}},
			},
		},
	}

	bar.showTooltip(0)
	if !bar.tooltip.Open() {
		t.Fatal("tooltip did not open")
	}
	bar.showTooltip(1)
	if !bar.tooltip.Open() {
		t.Fatal("tooltip closed after hovering empty slot")
	}
	if got := bar.tooltipText(1); got != "F2" {
		t.Fatalf("empty tooltip text = %q, want F2", got)
	}
	if got := bar.tooltip.Text(); got != "F2" {
		t.Fatalf("published empty tooltip text = %q, want F2", got)
	}
}

func TestShortcutBarEmptySlotDragMovesTheBar(t *testing.T) {
	app := &windowDragTestApp{}
	ctx := Context{Input: input.NewState(), UIApp: app, UIManager: NewManager(), ScreenW: 1000, ScreenH: 700, Session: &session.Session{}}
	bar := &ShortcutBar{}
	actions := &skillWindowTestRenderer{}
	bar.setVisibleRows(ctx, 2)
	bar.Publish(ctx, actions, nil)
	startX, startY := bar.bounds(ctx)
	sx, sy := bar.slotBounds(ctx, 0)
	pressSlotWidget(bar, ctx, 0, event.ButtonLeft)
	ctx.Input.SetMouseButton(input.MouseButtonLeft, true)
	if !bar.Update(ctx, actions) {
		t.Fatal("empty slot press was not consumed")
	}
	if bar.press.active {
		t.Fatal("empty slot press started a slot drag")
	}
	if bar.window.dragging || app.WindowDragActive() {
		t.Fatal("a press inside the drag grace started a window drag")
	}
	dragPastGrace(ctx.Input)
	if !bar.Update(ctx, actions) || !app.WindowDragActive() {
		t.Fatal("empty slot drag did not move the bar")
	}
	ctx.Input.EndFrame()
	ctx.Input.SetMousePosition(sx+4-80, sy+4+120)
	bar.Update(ctx, actions)
	if bar.window.x != startX-80 || bar.window.y != startY+120 {
		t.Fatalf("shortcut position = %d,%d, want %d,%d", bar.window.x, bar.window.y, startX-80, startY+120)
	}
	if !bar.SavedPosition().Set {
		t.Fatal("empty slot drag did not persist the position")
	}
	ctx.Input.EndFrame()
	ctx.Input.SetMouseButton(input.MouseButtonLeft, false)
	bar.Update(ctx, actions)
	ctx.Input.EndFrame()
	bar.Update(ctx, actions)
	if app.WindowDragActive() || bar.window.dragging {
		t.Fatal("release did not finish the window drag")
	}
	want := bar.SavedPosition()
	bar.ResetOverlay(ctx)
	bar.Publish(ctx, actions, nil)
	if got := bar.SavedPosition(); got.X != want.X || got.Y != want.Y || !got.Set {
		t.Fatalf("overlay reset lost position %+v, want %+v", got, want)
	}

	// An empty slot on an added row moves the same window.
	ctx.Input.EndFrame()
	rowX, rowY := bar.slotBounds(ctx, shortcutCols)
	pressSlotWidget(bar, ctx, shortcutCols, event.ButtonLeft)
	ctx.Input.SetMouseButton(input.MouseButtonLeft, true)
	bar.Update(ctx, actions)
	dragPastGrace(ctx.Input)
	if !bar.Update(ctx, actions) || !app.WindowDragActive() {
		t.Fatal("empty slot on the added row did not move the bar")
	}
	ctx.Input.EndFrame()
	ctx.Input.SetMousePosition(rowX+4+40, rowY+4+30)
	bar.Update(ctx, actions)
	if bar.window.x != want.X+40 || bar.window.y != want.Y+30 {
		t.Fatalf("added-row drag position = %d,%d, want %d,%d", bar.window.x, bar.window.y, want.X+40, want.Y+30)
	}
	ctx.Input.EndFrame()
	ctx.Input.SetMouseButton(input.MouseButtonLeft, false)
	bar.Update(ctx, actions)
}

func TestShortcutBarBlankSpaceDragMovesTheBar(t *testing.T) {
	app := &windowDragTestApp{}
	ctx := Context{Input: input.NewState(), UIApp: app, UIManager: NewManager(), ScreenW: 1000, ScreenH: 700, Session: &session.Session{}}
	bar := &ShortcutBar{}
	actions := &skillWindowTestRenderer{}
	bar.Publish(ctx, actions, nil)
	startX, startY := bar.bounds(ctx)
	// Padding just inside the slot grid, past the grip and above the first row.
	pressX := startX + shortcutGripWidth + 1
	pressY := startY + 1
	ctx.Input.SetMousePosition(pressX, pressY)
	ctx.Input.SetMouseButton(input.MouseButtonLeft, true)
	if !bar.Update(ctx, actions) {
		t.Fatal("blank space press was not consumed")
	}
	if bar.window.dragging || app.WindowDragActive() {
		t.Fatal("a press inside the drag grace started a window drag")
	}
	dragPastGrace(ctx.Input)
	if !bar.Update(ctx, actions) || !app.WindowDragActive() {
		t.Fatal("blank space drag did not move the bar")
	}
	ctx.Input.EndFrame()
	ctx.Input.SetMousePosition(pressX-50, pressY+80)
	bar.Update(ctx, actions)
	if bar.window.x != startX-50 || bar.window.y != startY+80 {
		t.Fatalf("blank space position = %d,%d, want %d,%d", bar.window.x, bar.window.y, startX-50, startY+80)
	}
}

func TestShortcutBarEmptySlotClickDoesNotMoveTheBar(t *testing.T) {
	app := &windowDragTestApp{}
	ctx := Context{Input: input.NewState(), UIApp: app, UIManager: NewManager(), ScreenW: 1000, ScreenH: 700, Session: &session.Session{}}
	bar := &ShortcutBar{}
	actions := &skillWindowTestRenderer{}
	bar.Publish(ctx, actions, nil)
	startX, startY := bar.bounds(ctx)
	pressSlotWidget(bar, ctx, 1, event.ButtonLeft)
	ctx.Input.SetMouseButton(input.MouseButtonLeft, true)
	if !bar.Update(ctx, actions) {
		t.Fatal("empty slot press was not consumed")
	}
	ctx.Input.EndFrame()
	ctx.Input.SetMouseButton(input.MouseButtonLeft, false)
	bar.Update(ctx, actions)
	ctx.Input.EndFrame()
	bar.Update(ctx, actions)
	if bar.window.x != startX || bar.window.y != startY {
		t.Fatalf("empty slot click moved the bar to %d,%d", bar.window.x, bar.window.y)
	}
	if bar.SavedPosition().Set {
		t.Fatal("empty slot click was saved as a dragged position")
	}
	if bar.window.dragging || app.WindowDragActive() || bar.press.active {
		t.Fatal("empty slot click left a drag active")
	}
	if actions.used.ID != 0 {
		t.Fatal("empty slot click activated a skill")
	}
}

func TestShortcutBarFilledSlotDragStillMovesTheItem(t *testing.T) {
	app := &windowDragTestApp{}
	ctx := Context{Input: input.NewState(), UIApp: app, UIManager: NewManager(), ScreenW: 1000, ScreenH: 700, Session: &session.Session{}}
	bar := &ShortcutBar{}
	actions := &skillWindowTestRenderer{}
	bar.slots[0] = shortcutSlotState{kind: shortcutSkill, skillID: 6, skillLevel: 2}
	bar.slots[1] = shortcutSlotState{kind: shortcutItem, itemID: 501, identified: true}
	bar.Publish(ctx, actions, nil)
	startX, startY := bar.bounds(ctx)
	pressSlotWidget(bar, ctx, 0, event.ButtonLeft)
	ctx.Input.SetMouseButton(input.MouseButtonLeft, true)
	bar.Update(ctx, actions)
	tx, ty := bar.slotBounds(ctx, 1)
	ctx.Input.EndFrame()
	ctx.Input.SetMousePosition(tx+5, ty+5)
	bar.Update(ctx, actions)
	if !bar.press.dragging {
		t.Fatal("moving past the slop did not start a slot drag")
	}
	if bar.window.dragging || app.WindowDragActive() {
		t.Fatal("filled slot drag moved the bar")
	}
	ctx.Input.EndFrame()
	ctx.Input.SetMouseButton(input.MouseButtonLeft, false)
	bar.Update(ctx, actions)
	if bar.slots[1].skillID != 6 || bar.slots[0].itemID != 501 || actions.used.ID != 0 {
		t.Fatalf("swap failed: %+v / %+v used=%+v", bar.slots[0], bar.slots[1], actions.used)
	}
	if bar.window.x != startX || bar.window.y != startY {
		t.Fatalf("filled slot drag moved the bar to %d,%d", bar.window.x, bar.window.y)
	}
	if bar.SavedPosition().Set {
		t.Fatal("filled slot drag was saved as a window position")
	}
}
