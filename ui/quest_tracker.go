package ui

import (
	"fmt"
	"sort"
	"time"

	"github.com/gogpu/ui/core/scrollview"
	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/state"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/session"
	"github.com/kivutar/goro/ui/rotheme"
)

// QuestTracker is the HUD list of tracked active quests on the right edge,
// under the minimap: title, a one or two sentence brief, and each
// objective's progress. It only takes pointer input over its own frame.
type QuestTracker struct {
	Window
	version   uint64
	collapsed bool
	count     int
	title     state.Signal[string]
	scrollY   state.Signal[float32]
	timers    map[uint32]state.Signal[string]
	deadlines map[uint32]uint32
	second    int64
	builtW    int
	onOpen    func(uint32)
}

// questTrackerEntry is one tracked quest, flattened to display lines.
type questTrackerEntry struct {
	id         uint32
	title      string
	brief      []string
	objectives []questTrackerLine
	expiresAt  uint32
}

type questTrackerLine struct {
	text string
	done bool
}

// Rebind sets what clicking a quest title does (open it in the Quest Log).
func (t *QuestTracker) Rebind(ctx Context, onOpen func(uint32)) {
	t.onOpen = onOpen
	t.version = 0 // Rebuild with the new callback on the next update.
	t.ctx = ctx
}

func (t *QuestTracker) Collapsed() bool { return t.collapsed }

func (t *QuestTracker) SetCollapsed(collapsed bool) {
	if t.collapsed == collapsed {
		return
	}
	t.collapsed = collapsed
	t.version = 0
}

func (t *QuestTracker) toggleCollapsed() {
	t.SetCollapsed(!t.collapsed)
}

// UpdatePresentation rebuilds the tracker when the journal changed and ticks
// the time limits once a second. It runs before pointer dispatch so another
// window cannot hold up live progress.
func (t *QuestTracker) UpdatePresentation(ctx Context, now time.Time) {
	t.ctx = ctx
	if ctx.Session == nil {
		if t.IsOpen() {
			t.Close()
		}
		return
	}
	if t.title == nil {
		t.title = state.NewSignal("")
		t.scrollY = state.NewSignal[float32](0)
	}
	if t.version != ctx.Session.Quests.Version || t.version == 0 || (t.IsOpen() && !t.resizing && t.width != t.builtW) {
		t.rebuild(ctx, now)
	}
	if t.IsOpen() {
		screenW, screenH := ctx.ScreenSize()
		mapX, mapY, mapW, mapH := minimapBounds(screenW, screenH)
		t.SetAutoPosition(mapX+mapW-t.width, mapY+mapH+questTrackerTopGap)
	}
	if len(t.deadlines) > 0 && now.Unix() != t.second {
		t.second = now.Unix()
		for id, deadline := range t.deadlines {
			t.timers[id].Set(questTimeRemaining(deadline, now))
		}
	}
}

// Update handles dragging and reports whether the pointer is over the
// tracker, so world clicks only stop over its frame.
func (t *QuestTracker) Update(ctx Context) bool {
	if !t.IsOpen() {
		return false
	}
	consumed := t.Window.Update(ctx)
	t.Publish(ctx)
	return consumed
}

func (t *QuestTracker) rebuild(ctx Context, now time.Time) {
	t.version = ctx.Session.Quests.Version
	entries := questTrackerEntries(ctx)
	if len(entries) == 0 {
		if t.IsOpen() {
			t.Close()
		}
		t.count = 0
		return
	}
	t.count = len(entries)
	t.title.Set(fmt.Sprintf("Quests (%d)", len(entries)))
	height := questTrackerHeight(entries, t.collapsed)
	if _, screenH := ctx.ScreenSize(); screenH > 0 {
		height = min(height, max(ROWindowTitleHeight, screenH-windowScreenMargin*2))
	}
	t.EnsureWindow(questTrackerW, height)
	t.CloseOnEsc = false
	width := questTrackerW
	if t.userSized && t.userWidth > 0 {
		// A player may widen the tracker; its height always follows the rows.
		width = t.userWidth
		t.userHeight = height + t.heightDelta
	}
	t.SetSize(width, height)
	t.builtW = t.width
	content := t.widgetTree(entries, t.width, height, now)
	if t.IsOpen() {
		t.SetContent(content)
	} else {
		screenW, screenH := ctx.ScreenSize()
		mapX, mapY, mapW, mapH := minimapBounds(screenW, screenH)
		t.SetAutoPosition(mapX+mapW-t.width, mapY+mapH+questTrackerTopGap)
		t.Open(ctx, content)
		t.OnLayoutReload(func() { t.version = 0 })
	}
	t.Publish(ctx)
}

func questTrackerEntries(ctx Context) []questTrackerEntry {
	quests := make([]session.Quest, 0, len(ctx.Session.Quests.Entries))
	for _, quest := range ctx.Session.Quests.Entries {
		if quest.Active && ctx.Session.Quests.Tracked(quest.ID) {
			quests = append(quests, quest)
		}
	}
	sort.Slice(quests, func(i, j int) bool { return quests[i].ID < quests[j].ID })
	if len(quests) > questTrackerMaxEntries {
		quests = quests[:questTrackerMaxEntries]
	}
	entries := make([]questTrackerEntry, len(quests))
	for i, quest := range quests {
		meta := questMetadata(ctx, quest.ID)
		entry := questTrackerEntry{id: quest.ID, title: meta.Title, expiresAt: quest.ExpiresAt}
		if brief := questBrief(meta, questTrackerSummaryMax); brief != "" {
			entry.brief = wrapItemInfoLines([]string{brief}, questTrackerSummaryRunes)
		}
		for _, objective := range quest.Objectives {
			entry.objectives = append(entry.objectives, questTrackerLine{text: questObjectiveText(objective), done: objective.Done()})
		}
		// A talk-to or delivery quest has no counter; its summary is the goal.
		if len(entry.objectives) == 0 && meta.Summary != "" {
			entry.objectives = append(entry.objectives, questTrackerLine{text: stripItemInfoColorCodes(meta.Summary)})
		}
		entries[i] = entry
	}
	return entries
}

func (e questTrackerEntry) lineCount() int {
	lines := len(e.brief) + len(e.objectives)
	if e.expiresAt != 0 {
		lines++
	}
	return lines
}

// questTrackerHeight sizes the frame to its rows, up to max_height; the
// list scrolls past that.
func questTrackerHeight(entries []questTrackerEntry, collapsed bool) int {
	if collapsed {
		return ROWindowTitleHeight
	}
	height := ROWindowTitleHeight + questTrackerPad*2
	for i, entry := range entries {
		if i > 0 {
			height += questTrackerEntryGap
		}
		height += questTrackerTitleH + entry.lineCount()*questTrackerLineH
	}
	return min(height, max(ROWindowTitleHeight, questTrackerMaxH))
}

func (t *QuestTracker) widgetTree(entries []questTrackerEntry, width, height int, now time.Time) widget.Widget {
	kind := rotheme.IconButtonMinus
	if t.collapsed {
		kind = rotheme.IconButtonPlus
	}
	options := []WindowOption{
		TitleSignal(t.title),
		TitleButton(kind, t.toggleCollapsed),
		CloseButton(false),
		Size(float32(width), float32(height)),
	}
	t.timers, t.deadlines = map[uint32]state.Signal[string]{}, map[uint32]uint32{}
	if t.collapsed {
		return Win(append(options, Content(primitives.Box()))...)
	}
	lineW := float32(width - questTrackerPad*2 - ROScrollbarGutter)
	titleRunes := questTrackerSummaryRunes * width / max(1, questTrackerW)
	rows := make([]widget.Widget, 0, len(entries))
	for _, entry := range entries {
		id := entry.id
		title := rotheme.ContextMenuItem(trimRunes(entry.title, titleRunes), func() {
			if t.onOpen != nil {
				t.onOpen(id)
			}
		}).Height(float32(questTrackerTitleH))
		lines := []widget.Widget{title}
		for _, line := range entry.brief {
			lines = append(lines, questTrackerText(line, rotheme.Default.Colors.MutedText, lineW, 0))
		}
		for _, objective := range entry.objectives {
			color := rotheme.Default.Colors.Text
			text := "- " + objective.text
			if objective.done {
				color, text = rotheme.Default.Colors.LabelText, "- "+objective.text+" (Done)"
			}
			lines = append(lines, questTrackerText(text, color, lineW, questTrackerIndent))
		}
		if entry.expiresAt != 0 {
			timer := state.NewSignal(questTimeRemaining(entry.expiresAt, now))
			t.timers[id], t.deadlines[id] = timer, entry.expiresAt
			lines = append(lines, primitives.Box(rotheme.Text("").ContentSignal(timer).Color(rotheme.Default.Colors.MutedText).MaxLines(1)).
				Height(float32(questTrackerLineH)).PaddingLeft(float32(questTrackerIndent)))
		}
		rows = append(rows, primitives.Box(lines...).CrossAlign(primitives.CrossAxisStretch))
	}
	list := primitives.Box(rows...).Gap(float32(questTrackerEntryGap)).CrossAlign(primitives.CrossAxisStretch).PaddingRight(float32(ROScrollbarGutter))
	return Win(append(options, Content(primitives.Box(scrollview.New(list,
		scrollview.DirectionOpt(scrollview.Vertical), scrollview.ScrollbarOpt(scrollview.ScrollbarAuto),
		scrollview.ScrollYSignal(t.scrollY),
	)).Padding(float32(questTrackerPad))))...)
}

func questTrackerText(text string, color widget.Color, width float32, indent int) widget.Widget {
	return primitives.Box(rotheme.Text(text).Color(color).MaxLines(1).Ellipsis()).
		Width(width).Height(float32(questTrackerLineH)).PaddingLeft(float32(indent))
}
