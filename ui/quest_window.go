package ui

import (
	"image"
	"sort"
	"strings"
	"time"

	"github.com/gogpu/ui/core/scrollview"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/state"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/res"
	"github.com/kivutar/goro/session"
	"github.com/kivutar/goro/ui/rotheme"
)

// Quest Log side tabs. All lists active quests first, then inactive ones.
const (
	questTabActive = iota
	questTabInactive
	questTabAll
)

func questBodyH() int {
	return questWindowH - ROWindowTitleHeight - ROWindowFooterHeight
}

// QuestWindow is the Quest Log: a list of quests on the left and the
// selected quest's details on the right. It displays session state; the
// activate toggle only requests a change from the server, while tracking is
// a client-side choice shown by the QuestTracker.
type QuestWindow struct {
	Window
	tab           int
	selectedID    uint32
	rows          []session.Quest
	listVersion   uint64
	dirty         bool
	scrollY       state.Signal[float32]
	detailScrollY state.Signal[float32]
	selectedRow   state.Signal[int]
	deadlineText  state.Signal[string]
	deadline      uint32
	lastSecond    int64
	images        map[string]image.Image
	onSetActive   func(uint32, bool)
}

func (w *QuestWindow) Toggle(ctx Context) {
	if w.IsOpen() {
		w.Close()
		return
	}
	w.OpenWindow(ctx)
}

func (w *QuestWindow) OpenWindow(ctx Context) {
	w.EnsureWindow(questWindowW, questWindowH)
	w.ensureSignals()
	w.refreshRows(ctx)
	w.Window.Open(ctx, w.widgetTree(ctx))
	w.OnLayoutReload(func() {
		w.SetSize(questWindowW, questWindowH)
		w.SetContent(w.widgetTree(w.ctx))
	})
	w.Publish(ctx)
}

// ShowQuest opens the log on one quest, switching to the tab that lists it.
func (w *QuestWindow) ShowQuest(ctx Context, id uint32) {
	if ctx.Session == nil {
		return
	}
	quest, ok := ctx.Session.Quests.Entries[id]
	if !ok {
		return
	}
	w.ensureSignals()
	if w.tab != questTabAll && quest.Active != (w.tab == questTabActive) {
		w.tab = questTabActive
		if !quest.Active {
			w.tab = questTabInactive
		}
		w.scrollY.Set(0)
	}
	w.selectedID = id
	if !w.IsOpen() {
		w.OpenWindow(ctx)
	} else {
		w.rebuild(ctx)
	}
	w.Raise(ctx)
}

func (w *QuestWindow) ensureSignals() {
	if w.scrollY == nil {
		w.scrollY = state.NewSignal[float32](0)
		w.selectedRow = state.NewSignal(-1)
	}
	if w.detailScrollY == nil {
		w.detailScrollY = state.NewSignal[float32](0)
	}
	if w.deadlineText == nil {
		w.deadlineText = state.NewSignal("")
	}
}

func (w *QuestWindow) Rebind(ctx Context, onSetActive func(uint32, bool)) {
	w.onSetActive = onSetActive
	if w.IsOpen() {
		w.refreshRows(ctx)
		w.RebindContent(ctx, w.widgetTree(ctx))
	}
}

// Called before pointer/modal dispatch, so hovering a different window cannot
// hold up quest updates. A closed log does no list or asset work.
func (w *QuestWindow) UpdatePresentation(ctx Context, now time.Time) {
	if !w.IsOpen() || ctx.Session == nil {
		return
	}
	if w.dirty || w.listVersion != ctx.Session.Quests.Version {
		w.rebuild(ctx)
	}
	if w.deadline != 0 && now.Unix() != w.lastSecond {
		w.lastSecond = now.Unix()
		w.deadlineText.Set(questTimeRemaining(w.deadline, now))
	}
}

func (w *QuestWindow) rebuild(ctx Context) {
	w.dirty = false
	w.refreshRows(ctx)
	w.SetContent(w.widgetTree(ctx))
	w.Publish(ctx)
}

func (w *QuestWindow) Update(ctx Context) bool {
	if !w.IsOpen() {
		return false
	}
	consumed := w.Window.Update(ctx)
	w.Publish(ctx)
	return consumed
}

func (w *QuestWindow) refreshRows(ctx Context) {
	w.ensureSignals()
	w.rows = w.rows[:0]
	if ctx.Session != nil {
		w.listVersion = ctx.Session.Quests.Version
		for _, quest := range ctx.Session.Quests.Entries {
			if w.tab == questTabAll || quest.Active == (w.tab == questTabActive) {
				w.rows = append(w.rows, quest)
			}
		}
	}
	sort.Slice(w.rows, func(i, j int) bool {
		if w.rows[i].Active != w.rows[j].Active {
			return w.rows[i].Active
		}
		return w.rows[i].ID < w.rows[j].ID
	})
	selected := -1
	for i, quest := range w.rows {
		if quest.ID == w.selectedID {
			selected = i
			break
		}
	}
	if selected < 0 && len(w.rows) > 0 {
		selected = 0
	}
	w.selectRow(selected)
}

func (w *QuestWindow) selectRow(row int) {
	previous := w.selectedID
	w.selectedID = 0
	if row >= 0 && row < len(w.rows) {
		w.selectedID = w.rows[row].ID
	}
	w.selectedRow.Set(row)
	if previous != w.selectedID {
		w.detailScrollY.Set(0)
	}
}

// clickRow selects a row from a pointer event. The detail pane is rebuilt on
// the next presentation update, not inside the table's event dispatch.
func (w *QuestWindow) clickRow(row int) {
	previous := w.selectedID
	w.selectRow(row)
	if w.selectedID != previous {
		w.dirty = true
	}
}

func (w *QuestWindow) selectedQuest(ctx Context) (session.Quest, bool) {
	if ctx.Session == nil || w.selectedID == 0 {
		return session.Quest{}, false
	}
	quest, ok := ctx.Session.Quests.Entries[w.selectedID]
	return quest, ok
}

func (w *QuestWindow) toggleTracked(ctx Context, id uint32) {
	if ctx.Session == nil {
		return
	}
	ctx.Session.Quests.SetTracked(id, !ctx.Session.Quests.Tracked(id))
	w.dirty = true
}

func (w *QuestWindow) widgetTree(ctx Context) widget.Widget {
	tabs := make([]widget.Widget, 0, 3)
	for tab, label := range []string{"Active", "Inactive", "All"} {
		tabs = append(tabs, newTabWidget(tabWidgetConfig{
			label: label, labelRotation: rotheme.TextRotationCounterClockwise,
			active: tab == w.tab, width: questTabW, height: questTabH,
			onClick: func() {
				if w.tab == tab {
					return
				}
				w.tab = tab
				w.scrollY.Set(0)
				w.rebuild(ctx)
			},
		}))
	}
	quest, hasQuest := w.selectedQuest(ctx)
	trackLabel, activeLabel := "Track", "Activate"
	if hasQuest && ctx.Session.Quests.Tracked(quest.ID) {
		trackLabel = "Untrack"
	}
	if hasQuest && quest.Active {
		activeLabel = "Deactivate"
	}
	contentW := questWindowW - questTabW - verticalTabDividerW
	return Win(Title("Quest Log"), CloseButton(true), OnClose(w.Close), Size(float32(questWindowW), float32(questWindowH)),
		Content(verticalTabFrame(
			primitives.Box(tabs...).Width(float32(questTabW)).Height(float32(questBodyH())).Gap(float32(questTabOverlap)),
			primitives.HBox(
				primitives.Box(w.questTable(ctx)).Width(float32(questListW)).Height(float32(questBodyH())),
				primitives.Box().Width(verticalTabDividerW).Background(rotheme.Default.Colors.WindowBorder),
				primitives.Box(w.detailPane(ctx, quest, hasQuest)).
					Width(float32(contentW-questListW)-verticalTabDividerW).Height(float32(questBodyH())),
			).Gap(0).CrossAlign(primitives.CrossAxisStretch),
		)),
		Footer(
			rotheme.ButtonDisabled(trackLabel, !hasQuest, func() { w.toggleTracked(ctx, w.selectedID) }),
			rotheme.ButtonDisabled(activeLabel, !hasQuest, func() {
				if current, ok := w.selectedQuest(ctx); ok && w.onSetActive != nil {
					w.onSetActive(current.ID, !current.Active)
				}
			}),
			primitives.Expanded(primitives.Box()),
			rotheme.Button("Close", w.Close),
		),
	)
}

func (w *QuestWindow) questTable(ctx Context) widget.Widget {
	// Capture immutable display rows, not the live session, for widget callbacks.
	rows := append([]session.Quest(nil), w.rows...)
	titles := make([]string, len(rows))
	marks := make([]string, len(rows))
	icons := make([]image.Image, len(rows))
	for i, quest := range rows {
		meta := questMetadata(ctx, quest.ID)
		titles[i] = trimRunes(meta.Title, questListTitleRunes)
		icons[i] = w.questImage(ctx, meta.Icon)
		switch {
		case !quest.Active:
			marks[i] = "Inactive"
		case ctx.Session.Quests.Tracked(quest.ID):
			marks[i] = "Tracked"
		}
	}
	return rotheme.TableView(
		rotheme.TableViewColumns([]rotheme.TableViewColumn{
			{Key: "quest", Flex: 1},
			{Key: "track", Width: float32(questTrackColW), Align: widget.TextAlignRight},
		}),
		rotheme.TableViewShowHeader(false), rotheme.TableViewRowCount(len(rows)), rotheme.TableViewRowHeight(float32(questRowH)),
		rotheme.TableViewEmptyText("No quests"), rotheme.TableViewScrollYSignal(w.scrollY), rotheme.TableViewSelectedRow(w.selectedRow),
		rotheme.TableViewDispatchHoverToCells(false),
		rotheme.TableViewBuildSimpleCell(func(cell rotheme.TableViewCellContext) rotheme.TableViewSimpleCell {
			if cell.ColumnIndex == 1 {
				color := rotheme.Default.Colors.LabelText
				if !rows[cell.Row].Active {
					color = rotheme.Default.Colors.MutedText
				}
				return rotheme.TableViewSimpleCell{Text: marks[cell.Row], Align: widget.TextAlignRight, Color: color}
			}
			return rotheme.TableViewSimpleCell{Icon: icons[cell.Row], Text: titles[cell.Row]}
		}),
		rotheme.TableViewOnRowClick(w.clickRow),
		rotheme.TableViewOnRowEvent(func(row int, e event.Event) bool {
			mouse, ok := e.(*event.MouseEvent)
			if !ok {
				return false
			}
			if mouse.MouseType == event.MousePress && mouse.Button == event.ButtonRight {
				quest := rows[row]
				if w.onSetActive != nil {
					w.onSetActive(quest.ID, !quest.Active)
				}
				return true
			}
			if mouse.MouseType == event.MouseDoubleClick && mouse.Button == event.ButtonLeft {
				w.clickRow(row)
				w.toggleTracked(ctx, rows[row].ID)
				return true
			}
			return false
		}),
	)
}

func (w *QuestWindow) detailPane(ctx Context, quest session.Quest, ok bool) widget.Widget {
	w.deadline = 0
	if !ok {
		w.deadlineText.Set("")
		return primitives.Box(rotheme.Text("Select a quest to see its details.").Color(rotheme.Default.Colors.MutedText)).
			Padding(float32(questDetailPad))
	}
	text := questDisplayText(ctx, quest.ID)
	state := "Inactive"
	if quest.Active {
		state = "Active, not tracked"
		if ctx.Session.Quests.Tracked(quest.ID) {
			state = "Active, tracked"
		}
	}
	content := []widget.Widget{
		rotheme.Label(text.Title).MaxLines(1).Ellipsis(),
		rotheme.Text(state).Color(rotheme.Default.Colors.MutedText).MaxLines(1),
	}
	if img := w.questImage(ctx, text.Image); img != nil && text.Image != "QUE_NOIMAGE" {
		content = append(content, newStaticImageWidget(img, img.Bounds().Dx(), img.Bounds().Dy()))
	}
	if text.Summary != "" {
		content = append(content, rotheme.Label("Objective"), questDescription(text.Summary))
	}
	content = append(content, rotheme.Label("Description"), questDescription(text.Description))
	content = append(content, rotheme.Label("Progress"))
	if len(quest.Objectives) == 0 {
		content = append(content, rotheme.Text("No hunting objectives.").Color(rotheme.Default.Colors.MutedText))
	}
	for _, objective := range quest.Objectives {
		line := rotheme.Text(questObjectiveText(objective)).MaxLines(1).Ellipsis()
		if objective.Done() {
			line = rotheme.Text(questObjectiveText(objective) + " (Done)").Color(rotheme.Default.Colors.MutedText).MaxLines(1).Ellipsis()
		}
		content = append(content, line)
	}
	content = append(content, rotheme.Label("Rewards"))
	if len(text.Rewards) == 0 {
		content = append(content, rotheme.Text("Not listed in the client data.").Color(rotheme.Default.Colors.MutedText))
	}
	for _, reward := range text.Rewards {
		content = append(content, rotheme.Text(reward).MaxLines(1).Ellipsis())
	}
	content = append(content, rotheme.Label("Time limit"))
	w.deadline = quest.ExpiresAt
	if w.deadline != 0 {
		w.deadlineText.Set(questTimeRemaining(w.deadline, time.Now()))
		content = append(content, rotheme.Text("").ContentSignal(w.deadlineText))
	} else {
		w.deadlineText.Set("")
		content = append(content, rotheme.Text("None").Color(rotheme.Default.Colors.MutedText))
	}
	return primitives.Box(scrollview.New(
		primitives.Box(content...).Gap(float32(questDetailGap)).PaddingRight(float32(ROScrollbarGutter)),
		scrollview.DirectionOpt(scrollview.Vertical), scrollview.ScrollbarOpt(scrollview.ScrollbarAuto),
		scrollview.ScrollYSignal(w.detailScrollY),
	)).Padding(float32(questDetailPad))
}

func (w *QuestWindow) questImage(ctx Context, name string) image.Image {
	if ctx.Resources == nil {
		return nil
	}
	if img, ok := w.images[name]; ok {
		return ApplyIconUpscaling(ctx.Resources, img)
	}
	if w.images == nil {
		w.images = make(map[string]image.Image)
	}
	img, _, _ := res.LoadImageExact(ctx.Resources, res.ItemIconTextureCandidates(name))
	w.images[name] = img // Cache missing optional artwork too.
	return ApplyIconUpscaling(ctx.Resources, img)
}

func questDescription(text string) widget.Widget {
	var lines []itemInfoTextLine
	for _, line := range strings.Split(text, "\n") {
		lines = append(lines, parseItemInfoTextLine(line))
	}
	var children []widget.Widget
	for _, line := range wrapItemInfoTextLines(lines, questDescriptionRunes) {
		children = append(children, itemInfoTextLineWidget(line))
	}
	return primitives.Box(children...)
}
