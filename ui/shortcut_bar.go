package ui

import (
	"fmt"
	"image"
	"time"

	"github.com/gogpu/gpucontext"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/config"
	"github.com/kivutar/goro/db"
	"github.com/kivutar/goro/glog"
	"github.com/kivutar/goro/input"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/res"
	"github.com/kivutar/goro/session"
	"github.com/kivutar/goro/ui/rotheme"
)

const (
	// shortcutTotalSlots is the 2008 hotkey list length; it sizes the slot array.
	shortcutTotalSlots = network.HotkeyListSlots2025
)

// shortcutMaxRows is the number of key rows the bar can show: F1-F9, 1-9,
// Q-O and A-L, limited by the hotkey list length.
var shortcutMaxRows = hotbarMaxRows(shortcutCols)

func hotbarMaxRows(cols int) int {
	if cols < 1 {
		cols = 1
	}
	rows := shortcutTotalSlots / cols
	if rows > len(shortcutRowLabels) {
		rows = len(shortcutRowLabels)
	}
	if rows < 1 {
		return 1
	}
	return rows
}

func recomputeHotbarRows() { shortcutMaxRows = hotbarMaxRows(shortcutCols) }

var shortcutFunctionKeys = [...]input.Key{
	input.KeyF1, input.KeyF2, input.KeyF3, input.KeyF4, input.KeyF5, input.KeyF6, input.KeyF7, input.KeyF8, input.KeyF9,
}

// shortcutRowKeys are the physical keys of each row. Row 0 (F1-F9) uses
// shortcutFunctionKeys; the rows added with + use the number row, then the
// top and home letter rows. They fire only while their row is shown and chat
// is not being typed in.
var shortcutRowKeys = [...][9]input.KeyCode{
	{},
	{gpucontext.Key1, gpucontext.Key2, gpucontext.Key3, gpucontext.Key4, gpucontext.Key5, gpucontext.Key6, gpucontext.Key7, gpucontext.Key8, gpucontext.Key9},
	{gpucontext.KeyQ, gpucontext.KeyW, gpucontext.KeyE, gpucontext.KeyR, gpucontext.KeyT, gpucontext.KeyY, gpucontext.KeyU, gpucontext.KeyI, gpucontext.KeyO},
	{gpucontext.KeyA, gpucontext.KeyS, gpucontext.KeyD, gpucontext.KeyF, gpucontext.KeyG, gpucontext.KeyH, gpucontext.KeyJ, gpucontext.KeyK, gpucontext.KeyL},
}

var shortcutRowLabels = [...][9]string{
	{"F1", "F2", "F3", "F4", "F5", "F6", "F7", "F8", "F9"},
	{"1", "2", "3", "4", "5", "6", "7", "8", "9"},
	{"Q", "W", "E", "R", "T", "Y", "U", "I", "O"},
	{"A", "S", "D", "F", "G", "H", "J", "K", "L"},
}

// Classic /bm keeps the bottom QWERTY row on the F-key row. These are
// physical positions, so they also work on AZERTY without Shift.
var shortcutBattleKeys = [...]input.KeyCode{
	gpucontext.KeyZ, gpucontext.KeyX, gpucontext.KeyC, gpucontext.KeyV, gpucontext.KeyB, gpucontext.KeyN, gpucontext.KeyM, gpucontext.KeyComma, gpucontext.KeyPeriod,
}

var shortcutBattleLabels = [...]string{"Z", "X", "C", "V", "B", "N", "M", ",", "."}

type shortcutKind int

const (
	shortcutEmpty shortcutKind = iota
	shortcutItem
	shortcutSkill
)

type shortcutSlotState struct {
	kind       shortcutKind
	itemIndex  uint16
	itemID     uint32
	identified bool
	skillID    uint16
	skillLevel int
}

// shortcutPress is a left press on a slot. It activates on release, or
// becomes a drag once the pointer leaves the slop.
type shortcutPress struct {
	active   bool
	slot     int
	x, y     int
	dragging bool
}

type ShortcutBar struct {
	layoutGen     uint64
	slots         [shortcutTotalSlots]shortcutSlotState
	visibleRows   int
	hotkeyTab     uint16
	hotkeyVersion int
	window        Window
	contentDirty  bool
	charID        uint32
	ctx           Context
	actions       GameActions
	assets        AssetProvider
	info          *ItemWindows
	icons         map[shortcutItemIconKey]image.Image
	iconMiss      map[shortcutItemIconKey]struct{}
	tooltip       tooltipState
	press         shortcutPress
	// cooldownShown is true while a slot draws a reuse-delay shade, so the
	// frame after the last delay ends still repaints the clean icon.
	cooldownShown  bool
	cooldownDrawAt time.Time
}

type shortcutItemIconKey struct {
	itemID     uint32
	identified bool
}

// SetInfoWindows is where a right-click opens the skill or item info.
func (b *ShortcutBar) SetInfoWindows(info *ItemWindows) { b.info = info }

func (b *ShortcutBar) Update(ctx Context, actions GameActions) bool {
	if ctx.Input == nil {
		return false
	}
	assets, _ := actions.(AssetProvider)
	b.Publish(ctx, actions, assets)
	if b.updatePress(ctx, actions) {
		return true
	}
	if blocker, ok := actions.(KeyboardShortcutBlocker); ok && blocker.KeyboardShortcutsBlocked(ctx) {
		return false
	}
	consumed := b.window.Update(ctx)
	if b.window.dragging || b.window.resizing {
		b.hideTooltip()
	}
	return consumed
}

// UpdateKeyboardInput is separate from pointer dispatch: F1-F9 must still work
// while chat has focus, and hovering another window must not eat shortcuts.
// The world excludes modals and other forms before calling this method.
func (b *ShortcutBar) UpdateKeyboardInput(ctx Context, actions GameActions, chatActive bool) bool {
	if ctx.Input == nil || ctx.Input.Pressed(input.KeyAlt) || ctx.Input.Pressed(input.KeyCtrl) ||
		ctx.Input.KeyCodeDown(gpucontext.KeyLeftSuper) || ctx.Input.KeyCodeDown(gpucontext.KeyRightSuper) {
		return false
	}
	b.SyncFromSession(ctx)
	for i, key := range shortcutFunctionKeys {
		if i < shortcutCols && ctx.Input.JustPressed(key) {
			b.activate(ctx, actions, i)
			b.redraw()
			return true
		}
	}
	if chatActive {
		return false
	}
	if ctx.Session != nil && ctx.Session.BattleMode {
		for i, key := range shortcutBattleKeys {
			if i < shortcutCols && ctx.Input.ConsumeKeyCodePress(key) {
				b.activate(ctx, actions, i)
				b.redraw()
				return true
			}
		}
	}
	for row := 1; row < b.visibleRowCount(); row++ {
		for i, key := range shortcutRowKeys[row] {
			if i < shortcutCols && ctx.Input.ConsumeKeyCodePress(key) {
				b.activate(ctx, actions, row*shortcutCols+i)
				b.redraw()
				return true
			}
		}
	}
	return false
}

// RowKeyBound reports whether code is a hotkey of a shown added row. The
// world uses it so that key does not also start typing in chat.
func (b *ShortcutBar) RowKeyBound(code input.KeyCode) bool {
	if code == gpucontext.KeyUnknown {
		return false
	}
	for row := 1; row < b.visibleRowCount(); row++ {
		for i, key := range shortcutRowKeys[row] {
			if i < shortcutCols && key == code {
				return true
			}
		}
	}
	return false
}

// barScale is the uniform scale of the bar: 1 at the token size, or the
// player's corner-drag size. Width alone carries it; height follows rows.
func (b *ShortcutBar) barScale() float32 {
	if !b.window.userSized || b.window.userWidth <= 0 {
		return 1
	}
	return shortcutScaleForWidth(b.window.userWidth)
}

// barSize is the window size for the shown rows at the current scale.
func (b *ShortcutBar) barSize() (int, int) {
	return shortcutBarSize(b.visibleRowCount(), b.barScale())
}

// constrainResize locks a corner drag to the grid aspect for the shown rows.
func (b *ShortcutBar) constrainResize(ctx Context, width, height int) (int, int) {
	maxW, maxH := 0, 0
	if ctx.ScreenW > 0 || ctx.ScreenH > 0 {
		screenW, screenH := ctx.ScreenSize()
		maxW = maxInt(1, screenW-windowScreenMargin-b.window.x)
		maxH = maxInt(1, screenH-windowScreenMargin-b.window.y)
	}
	startW, startH := b.window.resizeStartW, b.window.resizeStartH
	if startW <= 0 || startH <= 0 {
		startW, startH = b.window.width, b.window.height
	}
	scale := shortcutResizeScale(b.visibleRowCount(), startW, startH, width, height, maxW, maxH)
	return shortcutBarSize(b.visibleRowCount(), scale)
}

// syncUserSize keeps a player size on the locked aspect: a saved size or a
// row change keeps the button size (from width) and sets the height.
func (b *ShortcutBar) syncUserSize() {
	if !b.window.userSized || b.window.resizing {
		return
	}
	w, h := b.barSize()
	if b.window.userWidth == w && b.window.userHeight == h {
		return
	}
	b.window.rememberSize(w, h)
	b.window.applyUserFrame()
	if overlay := b.window.positionedOverlay(); overlay != nil {
		overlay.setFrame(b.window.x, b.window.y, b.window.width, b.window.height)
	}
	b.contentDirty = true
}

func (b *ShortcutBar) Publish(ctx Context, actions GameActions, assets AssetProvider) {
	if ctx.UIManager == nil {
		return
	}
	b.SyncFromSession(ctx)
	b.ctx = ctx
	b.actions = actions
	b.assets = assets
	b.tickCooldowns(ctx)
	if gen := rotheme.Generation(); gen != b.layoutGen {
		// A reloaded ui-layout.ini may resize slots: rebuild at the new size.
		b.layoutGen = gen
		b.contentDirty = true
	}
	b.ensureWindow()
	b.window.resizeConstrain = func(width, height int) (int, int) { return b.constrainResize(b.ctx, width, height) }
	if !b.window.dragging && !b.window.resizing {
		b.syncUserSize()
		w, h := shortcutBarWidth(), shortcutBarHeightForRows(b.visibleRowCount())
		x, y := b.bounds(ctx)
		b.window.SetAutoPosition(x, y)
		b.window.SetSize(w, h)
		b.window.dragBounds = geometry.NewRect(0, 0, float32(b.window.width), float32(b.window.height))
		b.window.dragAllowed = b.allowWindowDrag
		b.window.keepOnScreen(ctx)
		if !b.window.IsOpen() {
			b.window.Open(ctx, b.widgetTree())
			b.contentDirty = false
		} else if b.contentDirty {
			b.window.SetContent(b.widgetTree())
			b.contentDirty = false
		}
	}
	b.window.Publish(ctx)
}

func (b *ShortcutBar) ensureWindow() {
	if b.window.EnsureWindow(shortcutBarWidth(), shortcutBarHeightForRows(b.visibleRowCount())) {
		b.window.CloseOnEsc = false
		b.window.titleHeight = 0
		b.window.setTitleButtonCount(0)
	}
}

func (b *ShortcutBar) SavedPosition() config.WindowPosition { return b.window.SavedPosition() }

func (b *ShortcutBar) Dragging() bool { return b.window.dragging || b.press.dragging }

func (b *ShortcutBar) Resizing() bool { return b.window.Resizing() }

func (b *ShortcutBar) RestorePosition(ctx Context, position config.WindowPosition) {
	if !position.Set {
		return
	}
	b.ensureWindow()
	b.window.RestorePosition(ctx, position)
	b.Publish(ctx, b.actions, b.assets)
}

func (b *ShortcutBar) ResetOverlay(ctx Context) {
	b.window.Unpublish(ctx)
	b.window.Close()
	b.hideTooltip()
	b.press = shortcutPress{}
}

func (b *ShortcutBar) visibleRowCount() int {
	if b.visibleRows <= 0 {
		return clampShortcutRows(shortcutMinRows)
	}
	return clampShortcutRows(b.visibleRows)
}

func (b *ShortcutBar) VisibleRows() int { return b.visibleRowCount() }

func (b *ShortcutBar) SetVisibleRows(ctx Context, rows int) {
	b.setVisibleRows(ctx, rows)
}

// setVisibleRows adds or removes rows at the current button size: the bar
// grows or shrinks vertically by whole rows.
func (b *ShortcutBar) setVisibleRows(ctx Context, rows int) {
	rows = clampShortcutRows(rows)
	if rows == b.visibleRowCount() {
		return
	}
	b.visibleRows = rows
	b.syncUserSize()
	b.rebuild(ctx)
}

func (b *ShortcutBar) rebuild(ctx Context) {
	b.contentDirty = true
	b.hideTooltip()
	b.Publish(ctx, b.actions, b.assets)
	b.redraw()
	b.invalidate(ctx)
}

func clampShortcutRows(rows int) int {
	low, high := shortcutMinRows, shortcutMaxRows
	if low < 1 {
		low = 1
	}
	if high < low {
		high = low
	}
	if rows < low {
		return low
	}
	if rows > high {
		return high
	}
	return rows
}

func (b *ShortcutBar) DrawTooltip(ctx Context, screen *render.Frame) {
	b.tooltip.Draw(ctx, screen)
}

func (b *ShortcutBar) AcceptItemDrop(ctx Context, item session.InventoryItem, mx, my int) bool {
	slot, ok := b.slotAt(ctx, mx, my)
	if !ok {
		return false
	}
	b.ctx = ctx
	b.slots[slot] = shortcutSlotState{
		kind:       shortcutItem,
		itemIndex:  item.Index,
		itemID:     item.ItemID,
		identified: item.Identified,
	}
	b.sendSlotChange(ctx, slot)
	b.redraw()
	b.invalidate(ctx)
	return true
}

func (b *ShortcutBar) AcceptSkillDrop(ctx Context, skill session.Skill, mx, my int) bool {
	slot, ok := b.slotAt(ctx, mx, my)
	if !ok {
		return false
	}
	if !skillCanUseShortcut(skill) {
		return true
	}
	b.ctx = ctx
	b.slots[slot] = shortcutSlotState{
		kind:       shortcutSkill,
		skillID:    skill.ID,
		skillLevel: skill.Level,
	}
	b.sendSlotChange(ctx, slot)
	b.redraw()
	b.invalidate(ctx)
	return true
}

func skillCanUseShortcut(skill session.Skill) bool {
	return skill.ID != 0 && skill.Level > 0 && skill.Type != 0
}

func (b *ShortcutBar) ClearDepletedItem(ctx Context, index uint16, itemID uint32) bool {
	if itemID != 0 {
		if _, ok := inventoryItemForShortcut(ctx.Session, 0, itemID); ok {
			b.redraw()
			return false
		}
	} else if index == 0 {
		return false
	}

	b.ctx = ctx
	changed := false
	for slot, entry := range b.slots {
		if entry.kind != shortcutItem {
			continue
		}
		if itemID != 0 {
			if entry.itemID != itemID {
				continue
			}
		} else if entry.itemIndex != index {
			continue
		}
		b.slots[slot] = shortcutSlotState{}
		b.sendSlotChange(ctx, slot)
		changed = true
	}
	if !changed {
		b.redraw()
		return false
	}
	b.hideTooltip()
	b.redraw()
	b.invalidate(ctx)
	return true
}

// ActivateSlot uses a one-based slot on the F-key row, just like F1-F9.
// It returns the skill ID (zero for an item) and whether activation succeeded.
func (b *ShortcutBar) ActivateSlot(ctx Context, actions GameActions, slot int) (uint16, bool) {
	if slot < 1 || slot > shortcutCols {
		return 0, false
	}
	b.SyncFromSession(ctx)
	index := slot - 1
	if !b.activate(ctx, actions, index) {
		return 0, false
	}
	return b.slots[index].skillID, true
}

func (b *ShortcutBar) activate(ctx Context, actions GameActions, slot int) bool {
	if slot < 0 || slot >= len(b.slots) {
		return false
	}
	entry := b.slots[slot]
	switch entry.kind {
	case shortcutItem:
		item, ok := inventoryItemForShortcut(ctx.Session, entry.itemIndex, entry.itemID)
		if !ok {
			return false
		}
		if err := UseInventoryItem(ctx, item); err != nil {
			return false
		}
		glog.Debugf("shortcut item use slot=%d index=%d item=%d", slot+1, item.Index, item.ItemID)
	case shortcutSkill:
		skill, ok := skillForShortcut(ctx.Session, entry)
		if !ok {
			return false
		}
		if actions == nil {
			return false
		}
		if err := actions.UseShortcutSkill(ctx, skill); err != nil {
			return false
		}
	default:
		return false
	}
	b.redraw()
	return true
}

// pressSlot starts a left press on a slot. It activates on release unless
// the pointer leaves the slop first, which drags the icon instead.
func (b *ShortcutBar) pressSlot(slot, x, y int) {
	b.press = shortcutPress{active: true, slot: slot, x: x, y: y}
}

func (b *ShortcutBar) updatePress(ctx Context, actions GameActions) bool {
	if !b.press.active || ctx.Input == nil {
		return false
	}
	mx, my := ctx.Input.MouseX, ctx.Input.MouseY
	if ctx.Input.MousePressed(input.MouseButtonLeft) {
		if !b.press.dragging && shortcutDragMoved(mx-b.press.x, my-b.press.y) &&
			b.press.slot >= 0 && b.press.slot < shortcutTotalSlots && b.slots[b.press.slot].kind != shortcutEmpty {
			b.press.dragging = true
			b.hideTooltip()
		}
		return b.press.dragging
	}
	press := b.press
	b.press = shortcutPress{}
	if press.dragging {
		b.dropDragged(ctx, press.slot, mx, my)
		return true
	}
	if press.slot < 0 || press.slot >= shortcutTotalSlots || b.slots[press.slot].kind == shortcutEmpty {
		// An empty-slot click does nothing. A drag from that slot is a
		// window move, so leave this release for Window.Update.
		return false
	}
	b.activate(ctx, actions, press.slot)
	b.redraw()
	return true
}

// allowWindowDrag is the window-move hit test: empty slots, padding, gaps,
// the grip and other chrome start a drag, but filled slots keep their
// item/skill drag and the +/− column keeps its row buttons.
func (b *ShortcutBar) allowWindowDrag(localX, localY int) bool {
	cx, cy, cw, ch := shortcutRowControlRect(b.window.width, b.visibleRowCount(), b.barScale())
	if pointInRect(localX, localY, cx, cy, cw, ch) {
		return false
	}
	mx, my := b.window.x+localX, b.window.y+localY
	slot, ok := b.slotAt(b.ctx, mx, my)
	if !ok || slot < 0 || slot >= shortcutTotalSlots {
		return true
	}
	return b.slots[slot].kind == shortcutEmpty
}

// dropDragged moves a dragged slot: onto another slot it swaps, anywhere off
// the bar it clears the slot.
func (b *ShortcutBar) dropDragged(ctx Context, from, mx, my int) {
	if from < 0 || from >= shortcutTotalSlots {
		return
	}
	b.ctx = ctx
	if to, ok := b.slotAt(ctx, mx, my); ok {
		if to == from {
			return
		}
		b.slots[from], b.slots[to] = b.slots[to], b.slots[from]
		b.sendSlotChange(ctx, from)
		b.sendSlotChange(ctx, to)
	} else if b.window.IsOpen() && pointInRect(mx, my, b.window.x, b.window.y, b.window.width, b.window.height) {
		// Released on the bar chrome (grip, gaps, row buttons): keep it.
		return
	} else {
		b.slots[from] = shortcutSlotState{}
		b.sendSlotChange(ctx, from)
	}
	b.hideTooltip()
	b.redraw()
	b.invalidate(ctx)
}

// DrawDragGhost draws the icon under the pointer while a slot is dragged.
func (b *ShortcutBar) DrawDragGhost(screen *render.Frame, ctx Context, assets AssetProvider) {
	if !b.press.dragging || screen == nil || ctx.Input == nil || assets == nil {
		return
	}
	entry := b.slots[b.press.slot]
	size := scaleInt(shortcutSlot, b.barScale())
	x, y := ctx.Input.MouseX-size/2, ctx.Input.MouseY-size/2
	switch entry.kind {
	case shortcutItem:
		item := session.InventoryItem{ItemID: entry.itemID, Index: entry.itemIndex, Identified: entry.identified, Amount: 1}
		assets.DrawInventoryItemIcon(screen, ctx.Resources, item, x, y)
	case shortcutSkill:
		assets.DrawSkillIcon(screen, ctx.Resources, session.Skill{ID: entry.skillID, Level: entry.skillLevel}, x, y, size)
	}
}

// openInfo opens the skill description or item details for a filled slot.
func (b *ShortcutBar) openInfo(slot, mx, my int) {
	if b.info == nil || slot < 0 || slot >= shortcutTotalSlots {
		return
	}
	entry := b.slots[slot]
	switch entry.kind {
	case shortcutItem:
		item := session.InventoryItem{ItemID: entry.itemID, Index: entry.itemIndex, Identified: entry.identified, Amount: 1}
		if live, ok := inventoryItemForShortcut(b.ctx.Session, entry.itemIndex, entry.itemID); ok {
			item = live
		}
		b.info.openItem(b.ctx, item, mx, my)
	case shortcutSkill:
		skill, ok := skillForShortcut(b.ctx.Session, entry)
		if !ok {
			skill = session.Skill{ID: entry.skillID, Level: entry.skillLevel}
		}
		var icon image.Image
		if b.assets != nil {
			icon = b.assets.SkillIconImage(b.ctx.Resources, skill)
		}
		b.info.openSkill(b.ctx, skill, icon, mx, my)
	}
}

func (b *ShortcutBar) slotAt(ctx Context, mx, my int) (int, bool) {
	if b.window.IsOpen() && !b.window.pointInside(ctx, mx, my) {
		return 0, false
	}
	scale := b.barScale()
	slotW := scaleInt(shortcutSlot, scale)
	cellH := scaleInt(shortcutCellHeight(), scale)
	for i := 0; i < b.visibleRowCount()*shortcutCols && i < shortcutTotalSlots; i++ {
		x, y := b.slotBounds(ctx, i)
		if pointInRect(mx, my, x, y, slotW, cellH) {
			return i, true
		}
	}
	return 0, false
}

func (b *ShortcutBar) bounds(ctx Context) (int, int) {
	if b.window.userMoved {
		return b.window.x, b.window.y
	}
	width, _ := ctx.ScreenSize()
	barW, _ := b.barSize()
	return maxInt(windowScreenMargin, (width-barW)/2), windowScreenMargin
}

func (b *ShortcutBar) slotBounds(ctx Context, slot int) (int, int) {
	x, y := b.bounds(ctx)
	scale := b.barScale()
	ox, oy := shortcutSlotOrigin(slot, b.visibleRowCount())
	return x + scaleInt(ox, scale), y + scaleInt(oy, scale)
}

// widgetTree lays the rows out top to bottom: the F-key row on top with the
// stacked + and - beside it, then 1-9, Q-O and A-L below. The top edge stays
// put, so + extends the bar downward. The tree
// is the token size; the frame scales it uniformly after a corner drag.
func (b *ShortcutBar) widgetTree() widget.Widget {
	visibleRows := b.visibleRowCount()
	rows := make([]widget.Widget, 0, visibleRows)
	for row := 0; row < visibleRows; row++ {
		columns := make([]widget.Widget, 0, shortcutCols)
		for col := 0; col < shortcutCols; col++ {
			columns = append(columns, b.slotColumn(row*shortcutCols+col))
		}
		rows = append(rows, primitives.HBox(columns...).
			Gap(float32(shortcutGap)).
			CrossAlign(primitives.CrossAxisStart))
	}
	height := shortcutBarHeightForRows(visibleRows)
	return Win(
		TitleBar(false),
		Radius(0),
		Size(float32(shortcutBarWidth()), float32(height)),
		Content(
			primitives.HBox(
				primitives.Box(
					primitives.Expanded(primitives.Box()),
					primitives.Box().Width(float32(shortcutGripMarkW)).Height(float32(shortcutGripMarkH)).Background(rotheme.Default.Colors.ButtonBorder).Rounded(shortcutGripMarkRadius),
					primitives.Expanded(primitives.Box()),
				).
					Width(float32(shortcutGripWidth)).
					Height(float32(height)).
					CrossAlign(primitives.CrossAxisCenter),
				primitives.Box(rows...).
					Width(float32(shortcutGridWidth())).
					Gap(float32(shortcutRowGap)).
					Padding(float32(shortcutPad)).
					CrossAlign(primitives.CrossAxisStretch),
				b.rowControls(visibleRows),
			).
				Gap(float32(shortcutControlGap)).
				CrossAlign(primitives.CrossAxisStart),
		),
	)
}

// rowControls is the vertical + / - pair on the right of the F-key row.
func (b *ShortcutBar) rowControls(visibleRows int) widget.Widget {
	return primitives.Box(
		rotheme.IconButtonDisabled(rotheme.IconButtonPlus, visibleRows >= shortcutMaxRows, func() {
			b.setVisibleRows(b.ctx, b.visibleRowCount()+1)
		}),
		rotheme.IconButtonDisabled(rotheme.IconButtonMinus, visibleRows <= clampShortcutRows(shortcutMinRows), func() {
			b.setVisibleRows(b.ctx, b.visibleRowCount()-1)
		}),
	).
		Width(rotheme.IconButtonSize).
		Gap(float32(shortcutControlGap)).
		PaddingTop(float32(shortcutControlTop(visibleRows)))
}

func (b *ShortcutBar) slotColumn(slot int) widget.Widget {
	return newShortcutSlotButton(b, slot)
}

// shortcutSlotButton is one slot plus the hotkey strip under it.
type shortcutSlotButton struct {
	widget.WidgetBase
	bar     *ShortcutBar
	slot    int
	hovered bool
	scale   float32
}

func newShortcutSlotButton(bar *ShortcutBar, slot int) *shortcutSlotButton {
	w := &shortcutSlotButton{bar: bar, slot: slot, scale: 1}
	w.SetVisible(true)
	w.SetEnabled(true)
	return w
}

func (w *shortcutSlotButton) Layout(ctx widget.Context, constraints geometry.Constraints) geometry.Size {
	w.scale = rotheme.ContentScale()
	size := constraints.Constrain(geometry.Sz(shortcutSlotSizeAt(w.scale), shortcutSlotSizeAt(w.scale)+shortcutHintHeightAt(w.scale)))
	w.SetBounds(geometry.FromPointSize(w.Position(), size))
	return size
}

// slotRect is the square slot; the hotkey strip is the rest of the bounds.
func (w *shortcutSlotButton) slotRect() geometry.Rect {
	bounds := w.Bounds()
	side := bounds.Width()
	if hint := shortcutHintHeightAt(w.scale); bounds.Height()-hint < side {
		side = bounds.Height() - hint
	}
	if side < 0 {
		side = 0
	}
	return geometry.NewRect(bounds.Min.X, bounds.Min.Y, bounds.Width(), side)
}

func (w *shortcutSlotButton) Draw(ctx widget.Context, canvas widget.Canvas) {
	if !w.IsVisible() || w.bar == nil {
		return
	}
	bounds := w.Bounds()
	slot := w.slotRect()
	fill := rotheme.Default.Colors.Button
	if w.hovered {
		fill = rotheme.Default.Colors.ButtonHover
	}
	canvas.DrawRect(slot, fill)
	canvas.StrokeRect(slot, rotheme.Default.Colors.ButtonBorder, 1)
	if !(w.bar.press.dragging && w.bar.press.slot == w.slot) {
		w.drawContent(canvas, slot)
	}
	hint := geometry.NewRect(bounds.Min.X, slot.Max.Y, bounds.Width(), bounds.Max.Y-slot.Max.Y)
	rotheme.DrawText(canvas, shortcutHintLabel(w.slot), hint, shortcutHintFontPx(), rotheme.Default.Colors.MutedText, false, widget.TextAlignCenter)
}

func (w *shortcutSlotButton) drawContent(canvas widget.Canvas, bounds geometry.Rect) {
	entry := w.bar.slots[w.slot]
	padX := bounds.Width() * float32(shortcutIconInset) / float32(shortcutSlot)
	padY := bounds.Height() * float32(shortcutIconInset) / float32(shortcutSlot)
	iconRect := geometry.NewRect(bounds.Min.X+padX, bounds.Min.Y+padY, bounds.Width()-padX*2, bounds.Height()-padY*2)
	labelH := bounds.Height() * float32(shortcutLabelH) / float32(shortcutSlot)
	switch entry.kind {
	case shortcutItem:
		item := session.InventoryItem{ItemID: entry.itemID, Index: entry.itemIndex, Identified: entry.identified, Amount: 1}
		if live, ok := inventoryItemForShortcut(w.bar.ctx.Session, entry.itemIndex, entry.itemID); ok {
			item = live
		}
		if icon := w.bar.itemIconImage(w.bar.ctx.Resources, item); icon != nil {
			drawFittedImage(canvas, icon, iconRect)
		}
		if item.Amount > 1 {
			inset := bounds.Width() * float32(shortcutAmountInset) / float32(shortcutSlot)
			bottom := bounds.Height() * float32(shortcutAmountBottom) / float32(shortcutSlot)
			drawShortcutOutlinedText(canvas, fmt.Sprintf("%d", item.Amount),
				geometry.NewRect(bounds.Min.X+inset, bounds.Max.Y-bottom, bounds.Width()-inset*2, labelH), widget.TextAlignRight)
		}
	case shortcutSkill:
		skill, _ := skillForShortcut(w.bar.ctx.Session, entry)
		if skill.ID == 0 {
			skill = session.Skill{ID: entry.skillID, Level: entry.skillLevel}
		}
		if w.bar.assets != nil {
			if icon := w.bar.assets.SkillIconImage(w.bar.ctx.Resources, skill); icon != nil {
				drawFittedImage(canvas, icon, iconRect)
			}
		}
		if cd, ok := skillCooldownFor(w.bar.ctx.Session, skill.ID); ok {
			drawSkillCooldownOverlay(canvas, iconRect, cd)
		}
		if skill.Level > 0 && shortcutShowsSkillLevel(shortcutSkillMaxLevel(w.bar.ctx.Resources, skill)) {
			labelX := bounds.Width() * float32(shortcutSkillLabelX) / float32(shortcutSlot)
			labelInset := bounds.Width() * float32(shortcutSkillLabelInset) / float32(shortcutSlot)
			drawShortcutOutlinedText(canvas, shortcutLevelLabel(skill.Level),
				geometry.NewRect(bounds.Min.X+labelX, bounds.Min.Y, bounds.Width()-labelInset, labelH), widget.TextAlignLeft)
		}
	}
}

// drawShortcutOutlinedText draws light text with a dark outline (skill level
// and item amount) so it reads over any icon.
func drawShortcutOutlinedText(canvas widget.Canvas, text string, rect geometry.Rect, align widget.TextAlign) {
	for _, off := range shortcutLevelOffsets() {
		shifted := geometry.NewRect(rect.Min.X+off[0], rect.Min.Y+off[1], rect.Width(), rect.Height())
		rotheme.DrawText(canvas, text, shifted, rotheme.Default.Typography.TextSize, shortcutLevelOutlineCol, true, align)
	}
	rotheme.DrawText(canvas, text, rect, rotheme.Default.Typography.TextSize, shortcutLevelText, true, align)
}

// shortcutShowsSkillLevel hides the level on single-level skills.
func shortcutShowsSkillLevel(maxLevel int) bool { return maxLevel > 1 }

func shortcutSkillMaxLevel(manager *res.Manager, skill session.Skill) int {
	if maxLevel, ok := db.SkillMaxLevel(skill.ID); ok {
		return maxLevel
	}
	if skill.MaxLevel > 0 {
		return skill.MaxLevel
	}
	if manager != nil {
		if maxLevel, ok := manager.SkillMaxLevel(int(skill.ID)); ok {
			return maxLevel
		}
	}
	return 0
}

func (w *shortcutSlotButton) Event(ctx widget.Context, e event.Event) bool {
	mouse, ok := e.(*event.MouseEvent)
	if !ok || w.bar == nil {
		return false
	}
	switch mouse.MouseType {
	case event.MouseEnter, event.MouseMove:
		if !w.hovered {
			w.hovered = true
			w.bar.redraw()
		}
		ctx.SetCursor(widget.CursorPointer)
		if !w.bar.press.dragging {
			w.bar.showTooltip(w.slot)
		}
		return true
	case event.MouseLeave:
		if w.hovered {
			w.hovered = false
			w.bar.redraw()
		}
		ctx.SetCursor(widget.CursorDefault)
		w.bar.hideTooltip()
	case event.MousePress:
		switch mouse.Button {
		case event.ButtonLeft:
			if w.slot >= 0 && w.slot < shortcutTotalSlots && w.bar.slots[w.slot].kind != shortcutEmpty {
				w.bar.pressSlot(w.slot, int(mouse.GlobalPosition.X), int(mouse.GlobalPosition.Y))
			}
			return true
		case event.ButtonRight:
			w.bar.hideTooltip()
			w.bar.openInfo(w.slot, int(mouse.GlobalPosition.X), int(mouse.GlobalPosition.Y))
			return true
		}
	}
	return true
}

func (b *ShortcutBar) showTooltip(slot int) {
	if slot < 0 || slot >= shortcutTotalSlots {
		return
	}
	text := b.tooltipText(slot)
	if text == "" {
		b.hideTooltip()
		return
	}
	barX, barY := b.bounds(b.ctx)
	barW, barH := b.barSize()
	b.tooltip.Show(b.ctx, text, barX+barW/2, barY+barH+shortcutTooltipGap, barY-shortcutTooltipGap)
}

func (b *ShortcutBar) tooltipText(slot int) string {
	if slot < 0 || slot >= shortcutTotalSlots {
		return ""
	}
	label := shortcutLabelForSlot(slot, b.ctx.Session != nil && b.ctx.Session.BattleMode)
	entry := b.slots[slot]
	if entry.kind == shortcutEmpty {
		return label
	}
	name := ""
	switch entry.kind {
	case shortcutSkill:
		skill, ok := skillForShortcut(b.ctx.Session, entry)
		if !ok {
			skill = session.Skill{ID: entry.skillID, Level: entry.skillLevel}
		}
		if skill.ID == 0 {
			return label
		}
		name = skillDisplayName(b.ctx.Resources, skill)
	case shortcutItem:
		item := session.InventoryItem{ItemID: entry.itemID, Index: entry.itemIndex, Identified: entry.identified, Amount: 1}
		if live, ok := inventoryItemForShortcut(b.ctx.Session, entry.itemIndex, entry.itemID); ok {
			item = live
		}
		if item.ItemID != 0 {
			name = inventoryItemDisplayName(b.ctx.Resources, item)
		}
	}
	name = trimRunes(name, 38)
	if name == "" {
		return label
	}
	if label != "" {
		return fmt.Sprintf("[ %s ] %s", label, name)
	}
	return name
}

// shortcutHintLabel is the key printed under a slot.
func shortcutHintLabel(slot int) string {
	row, col := slot/shortcutCols, slot%shortcutCols
	if slot < 0 || row >= len(shortcutRowLabels) || col >= len(shortcutRowLabels[row]) {
		return ""
	}
	return shortcutRowLabels[row][col]
}

func shortcutLabelForSlot(slot int, battle bool) string {
	if slot < 0 || slot >= shortcutTotalSlots {
		return ""
	}
	label := shortcutHintLabel(slot)
	if battle && slot < shortcutCols && slot < len(shortcutBattleLabels) {
		if label != "" {
			label += " / "
		}
		label += shortcutBattleLabels[slot]
	}
	return label
}

func (b *ShortcutBar) hideTooltip() {
	b.tooltip.Hide()
}

// tickCooldowns repaints the bar while a reuse delay is running, at most
// every skillCooldownRedrawEvery, plus once after the last delay ends.
func (b *ShortcutBar) tickCooldowns(ctx Context) {
	running := skillCooldownsRunning(ctx.Session)
	if !running && !b.cooldownShown {
		return
	}
	now := skillCooldownNow()
	if running && b.cooldownShown && now.Sub(b.cooldownDrawAt) < skillCooldownRedrawEvery {
		return
	}
	b.cooldownShown = running
	b.cooldownDrawAt = now
	b.redraw()
	b.invalidate(ctx)
}

func (b *ShortcutBar) redraw() {
	if redraw, ok := b.window.content.(interface{ SetNeedsRedraw(bool) }); ok {
		redraw.SetNeedsRedraw(true)
	}
	if redraw, ok := b.window.placed.(interface{ SetNeedsRedraw(bool) }); ok {
		redraw.SetNeedsRedraw(true)
	}
}

func (b *ShortcutBar) invalidate(ctx Context) {
	if ctx.UIApp == nil {
		return
	}
	ctx.UIApp.Invalidate()
}

func (b *ShortcutBar) itemIconImage(manager *res.Manager, item session.InventoryItem) image.Image {
	if manager == nil || item.ItemID == 0 {
		return nil
	}
	key := shortcutItemIconKey{itemID: item.ItemID, identified: item.Identified}
	if b.icons != nil {
		if img := b.icons[key]; img != nil {
			return ApplyIconUpscaling(manager, img)
		}
	}
	if _, ok := b.iconMiss[key]; ok {
		return nil
	}
	resourceName, ok := manager.ItemResourceName(int(item.ItemID), item.Identified)
	if !ok {
		b.markIconMiss(key)
		return nil
	}
	img, _, err := res.LoadImageExact(manager, res.ItemIconTextureCandidates(resourceName))
	if err != nil {
		b.markIconMiss(key)
		return nil
	}
	if b.icons == nil {
		b.icons = make(map[shortcutItemIconKey]image.Image)
	}
	b.icons[key] = img
	return ApplyIconUpscaling(manager, img)
}

func (b *ShortcutBar) markIconMiss(key shortcutItemIconKey) {
	if b.iconMiss == nil {
		b.iconMiss = make(map[shortcutItemIconKey]struct{})
	}
	b.iconMiss[key] = struct{}{}
}

func (b *ShortcutBar) SyncFromSession(ctx Context) {
	if ctx.Session == nil {
		return
	}
	if b.charID != ctx.Session.CharID {
		for i := range b.slots {
			b.slots[i] = shortcutSlotState{}
		}
		b.hotkeyVersion = 0
		b.charID = ctx.Session.CharID
	}
	if !ctx.Session.Hotkeys.Loaded || b.hotkeyVersion == ctx.Session.Hotkeys.Version {
		return
	}
	src := ctx.Session.Hotkeys.Slots
	if b.hotkeyTab != 0 && ctx.Session.Hotkeys.Extra != nil {
		if extra, ok := ctx.Session.Hotkeys.Extra[b.hotkeyTab]; ok {
			src = extra
		} else {
			src = nil
		}
	}
	for i := range b.slots {
		if i < len(src) {
			b.slots[i] = shortcutSlotFromHotkey(src[i])
			continue
		}
		b.slots[i] = shortcutSlotState{}
	}
	b.hotkeyVersion = ctx.Session.Hotkeys.Version
	b.redraw()
	b.invalidate(ctx)
}

func shortcutSlotFromHotkey(h session.HotkeySlot) shortcutSlotState {
	switch h.Type {
	case network.HotkeyTypeItem:
		if h.ID == 0 {
			return shortcutSlotState{}
		}
		return shortcutSlotState{
			kind:       shortcutItem,
			itemID:     uint32(h.ID),
			identified: true,
		}
	case network.HotkeyTypeSkill:
		if h.ID == 0 {
			return shortcutSlotState{}
		}
		return shortcutSlotState{
			kind:       shortcutSkill,
			skillID:    uint16(h.ID),
			skillLevel: int(h.Level),
		}
	default:
		return shortcutSlotState{}
	}
}

func (b *ShortcutBar) sendSlotChange(ctx Context, slot int) {
	if slot < 0 || slot >= shortcutTotalSlots {
		return
	}
	hotkey := b.slots[slot].hotkey()
	if ctx.Network != nil && slot < shortcutTotalSlots {
		if err := ctx.Network.SendHotkeyTab(b.hotkeyTab, uint16(slot), hotkey); err != nil {
			glog.Warnf("shortcut hotkey save failed slot=%d tab=%d: %v", slot+1, b.hotkeyTab, err)
		}
	}
	if ctx.Session != nil {
		setSessionHotkey(ctx.Session, slot, hotkey)
		b.hotkeyVersion = ctx.Session.Hotkeys.Version
	}
}

func setSessionHotkey(s *session.Session, slot int, hotkey network.HotkeySlot) {
	if s == nil || slot < 0 {
		return
	}
	if len(s.Hotkeys.Slots) <= slot {
		next := make([]session.HotkeySlot, slot+1)
		copy(next, s.Hotkeys.Slots)
		s.Hotkeys.Slots = next
	}
	s.Hotkeys.Slots[slot] = session.HotkeySlot{Type: hotkey.Type, ID: hotkey.ID, Level: hotkey.Level}
	s.Hotkeys.Loaded = true
	s.Hotkeys.Version++
}

func (s shortcutSlotState) hotkey() network.HotkeySlot {
	switch s.kind {
	case shortcutItem:
		return network.HotkeySlot{Type: network.HotkeyTypeItem, ID: uint32(s.itemID)}
	case shortcutSkill:
		return network.HotkeySlot{Type: network.HotkeyTypeSkill, ID: uint32(s.skillID), Level: uint16(maxInt(0, s.skillLevel))}
	default:
		return network.HotkeySlot{}
	}
}

func inventoryItemByIndex(s *session.Session, index uint16) (session.InventoryItem, bool) {
	if s == nil {
		return session.InventoryItem{}, false
	}
	for _, item := range s.Inventory.Items {
		if item.Index != index || item.Amount == 0 {
			continue
		}
		return item, true
	}
	return session.InventoryItem{}, false
}

func inventoryItemForShortcut(s *session.Session, index uint16, itemID uint32) (session.InventoryItem, bool) {
	if item, ok := inventoryItemByIndex(s, index); ok {
		if itemID == 0 || item.ItemID == itemID {
			return item, true
		}
	}
	if s == nil || itemID == 0 {
		return session.InventoryItem{}, false
	}
	for _, item := range s.Inventory.Items {
		if item.ItemID != itemID || item.Amount == 0 {
			continue
		}
		return item, true
	}
	return session.InventoryItem{}, false
}

func skillForShortcut(s *session.Session, entry shortcutSlotState) (session.Skill, bool) {
	if entry.kind != shortcutSkill {
		return session.Skill{}, false
	}
	skill, ok := shortcutSkillByID(s, entry.skillID)
	if !ok || skill.Level <= 0 {
		return session.Skill{}, false
	}
	level := entry.skillLevel
	if selectable, known := db.SkillLevelSelectable(entry.skillID); known && !selectable {
		level = skill.Level
	}
	if level <= 0 || level > skill.Level {
		level = skill.Level
	}
	skill.Level = level
	return skill, true
}

func shortcutSkillByID(s *session.Session, skillID uint16) (session.Skill, bool) {
	if s == nil {
		return session.Skill{}, false
	}
	for _, skill := range s.Guild.Skills {
		if skill.ID == skillID {
			return skill, true
		}
	}
	if s.Mercenary.Active {
		if skill, ok := companionSkillByID(s.Mercenary, skillID); ok {
			return skill, true
		}
	}
	if s.Homunculus.Active {
		if skill, ok := companionSkillByID(s.Homunculus, skillID); ok {
			return skill, true
		}
	}
	if skill, ok := skillByID(s, skillID); ok {
		return skill, true
	}
	return session.Skill{}, false
}

// shortcutLevelLabel is the bare level number drawn in the slot's top-left
// corner; the item stack count uses the bottom-right corner.
func shortcutLevelLabel(level int) string { return fmt.Sprintf("%d", level) }
