package ui

import (
	"image"
	"time"

	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/state"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/input"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/session"
	"github.com/kivutar/goro/ui/rotheme"
)

type autoSpellChoice struct {
	skillID uint16
	name    string
	icon    image.Image
}

type AutoSpellWindow struct {
	Window
	scrollY      state.Signal[float32]
	selectedRow  int
	choices      []autoSpellChoice
	lastClickAt  time.Time
	lastClickRow int
	selection    uint16
	selectionSet bool
	// shadow/flag describe the open list; selShadow/selFlag the list the
	// last selection answered, so a reply goes back as the right packet.
	shadow    bool
	flag      uint32
	selShadow bool
	selFlag   uint32
}

func (w *AutoSpellWindow) OpenList(ctx Context, list network.AutoSpellList, assets AssetProvider) {
	w.EnsureWindow(autoSpellWindowWidth, autoSpellWindowHeight)
	w.SetSize(autoSpellWindowWidth, autoSpellWindowHeight)
	w.shadow = list.ShadowSpell
	w.flag = list.Flag
	w.choices = make([]autoSpellChoice, 0, len(list.SkillIDs))
	for _, skillID := range list.SkillIDs {
		skill := session.Skill{ID: skillID}
		choice := autoSpellChoice{
			skillID: skillID,
			name:    skillDisplayName(ctx.Resources, skill),
		}
		if assets != nil {
			choice.icon = assets.SkillIconImage(ctx.Resources, skill)
		}
		w.choices = append(w.choices, choice)
	}
	w.selectedRow = 0
	w.lastClickRow = -1
	w.lastClickAt = time.Time{}
	w.selection = 0
	w.selectionSet = false
	w.ensureScrollSignal().Set(0)
	if len(w.choices) == 0 {
		w.Close()
		w.Publish(ctx)
		return
	}
	w.Open(ctx, w.widgetTree(ctx))
	w.OnLayoutReload(func() {
		w.SetSize(autoSpellWindowWidth, autoSpellWindowHeight)
		w.SetContent(w.widgetTree(ctx))
	})
	w.Publish(ctx)
}

func (w *AutoSpellWindow) Update(ctx Context) bool {
	w.EnsureWindow(autoSpellWindowWidth, autoSpellWindowHeight)
	if !w.IsOpen() {
		return false
	}
	if ctx.Input != nil && ctx.Input.JustPressed(input.KeyEscape) {
		w.cancel(ctx)
		return true
	}
	consumed := w.Window.Update(ctx)
	keyboardConsumed := false
	if w.IsOpen() {
		keyboardConsumed = updateSelectionTableKeyboard(ctx, &w.selectedRow, len(w.choices), autoSpellRows, float32(autoSpellRowH), w.ensureScrollSignal(), func() {
			w.confirm(ctx)
		})
		if keyboardConsumed && w.IsOpen() {
			w.RebindContent(ctx, w.widgetTree(ctx))
		}
	}
	if w.IsOpen() {
		w.updateDoubleClick(ctx)
	}
	w.Publish(ctx)
	return consumed || keyboardConsumed
}

func (w *AutoSpellWindow) PopSelection() (uint16, bool) {
	if !w.selectionSet {
		return 0, false
	}
	skillID := w.selection
	w.selection = 0
	w.selectionSet = false
	return skillID, true
}

func (w *AutoSpellWindow) Reset(ctx Context) {
	w.selection = 0
	w.selectionSet = false
	w.choices = nil
	if w.IsOpen() {
		w.Close()
	}
	w.Publish(ctx)
}

func (w *AutoSpellWindow) widgetTree(ctx Context) widget.Widget {
	return Win(
		Title(w.title()),
		CloseButton(true),
		OnClose(func() {
			w.cancel(ctx)
		}),
		Size(float32(autoSpellWindowWidth), float32(autoSpellWindowHeight)),
		Content(
			primitives.Box(w.tableWidget()).
				Height(autoSpellTableHeight()).
				Background(rotheme.Default.Colors.PanelBody),
		),
		Footer(
			primitives.Expanded(primitives.Box()),
			rotheme.Button("Cancel", func() {
				w.cancel(ctx)
			}),
			rotheme.Button("OK", func() {
				w.confirm(ctx)
			}),
		),
	)
}

func (w *AutoSpellWindow) tableWidget() *rotheme.TableViewWidget {
	rows := make([]itemTableRow, len(w.choices))
	for i, choice := range w.choices {
		rows[i] = itemTableRow{name: choice.name, icon: choice.icon}
	}
	return itemTableView(
		rows,
		"Skill",
		float32(autoSpellRowH),
		float32(autoSpellTableHeaderH),
		"No spells available",
		w.ensureScrollSignal(),
		w.selectedRow,
		func(row int) {
			w.selectedRow = row
		},
	)
}

func (w *AutoSpellWindow) confirm(ctx Context) {
	if w.selectedRow < 0 || w.selectedRow >= len(w.choices) {
		return
	}
	w.selectAndClose(ctx, w.choices[w.selectedRow].skillID)
}

func (w *AutoSpellWindow) cancel(ctx Context) {
	w.selectAndClose(ctx, 0)
}

// SelectionTarget reports whether the last popped selection answers an Auto
// Shadow Spell list, and the flag to echo back.
func (w *AutoSpellWindow) SelectionTarget() (bool, uint32) { return w.selShadow, w.selFlag }

func (w *AutoSpellWindow) title() string {
	if w.shadow {
		return "Auto Shadow Spell"
	}
	return "Auto Spell"
}

func (w *AutoSpellWindow) selectAndClose(ctx Context, skillID uint16) {
	w.selection = skillID
	w.selectionSet = true
	w.selShadow = w.shadow
	w.selFlag = w.flag
	w.Close()
	w.Publish(ctx)
}

func (w *AutoSpellWindow) updateDoubleClick(ctx Context) {
	if ctx.Input == nil || !ctx.Input.MouseJustPressed(input.MouseButtonLeft) {
		return
	}
	row, ok := w.rowAtMouse(ctx.Input.MouseX, ctx.Input.MouseY)
	if !ok {
		return
	}
	now := time.Now()
	if w.lastClickRow == row && now.Sub(w.lastClickAt) <= 360*time.Millisecond {
		w.selectedRow = row
		w.lastClickRow = -1
		w.lastClickAt = time.Time{}
		w.confirm(ctx)
		return
	}
	w.lastClickRow = row
	w.lastClickAt = now
}

func (w *AutoSpellWindow) rowAtMouse(mouseX, mouseY int) (int, bool) {
	scale := w.elementScale()
	tableX := w.x
	tableY := w.y + scaleInt(ROWindowTitleHeight, scale)
	rowY := tableY + scaleInt(autoSpellTableHeaderH, scale)
	if !pointInRect(mouseX, mouseY, tableX, rowY, scaleInt(scrollbarSafeIntWidth(autoSpellWindowWidth), scale), scaleInt(autoSpellRows*autoSpellRowH, scale)) {
		return 0, false
	}
	row := int((float32(mouseY-rowY) + w.ensureScrollSignal().Get()) / scaleF(float32(autoSpellRowH), scale))
	if row < 0 || row >= len(w.choices) {
		return 0, false
	}
	return row, true
}

func (w *AutoSpellWindow) ensureScrollSignal() state.Signal[float32] {
	if w.scrollY == nil {
		w.scrollY = state.NewSignal[float32](0)
	}
	return w.scrollY
}

func autoSpellTableHeight() float32 {
	return float32(autoSpellTableHeaderH + autoSpellRows*autoSpellRowH)
}
