package ui

import (
	"fmt"
	"image"
	"sort"
	"strings"
	"time"

	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/res"
	"github.com/kivutar/goro/session"
)

// AchievementWindow is the achievement window of roBrowser
// (UI/Components/Achievement): a rank and score header, a category rail with
// subcategories, a summary pane, and a list with a detail pane where a
// completed reward is claimed. Every achievement in the client table is
// listed, whether or not the server has sent progress for it.
type AchievementWindow struct {
	Window
	List network.AchievementList

	status     map[uint32]network.Achievement
	major      int
	minorSel   int // 0 = whole category, n = minor n-1
	filter     achievementFilter
	selectedID uint32
	scroll     float32

	board *achievementBoard
	view  achievementView

	groupIcons    map[string]image.Image
	itemIcons     map[int]image.Image
	iconsLoaded   bool
	deferIcons    bool
	itemIconWant  int
	itemInfoWant  achievementItemRequest
	pendingRedraw bool
}

type achievementFilter int

// roBrowser starts on Complete (completed first); clicking the active radio
// turns sorting off.
const (
	achievementFilterComplete achievementFilter = iota
	achievementFilterIncomplete
	achievementFilterAll
)

type achievementItemRequest struct {
	itemID int
	x, y   int
}

// Message ids from msgstringtable used by the roBrowser window.
const (
	achievementMsgTitle      = 2646 // theme:ok msgstringtable id
	achievementMsgRecent     = 2651 // theme:ok msgstringtable id
	achievementMsgAchieved   = 2681 // theme:ok msgstringtable id
	achievementMsgComplete   = 3106 // theme:ok msgstringtable id
	achievementMsgIncomplete = 3107 // theme:ok msgstringtable id
)

type achievementMajor struct {
	id     int
	name   string
	minors []string
}

// achievementMajors is MAJOR_CATEGORIES from roBrowser: Summary, then the
// six categories and their subcategories (msgstringtable 2656-2678).
func achievementMajors(ctx Context) []achievementMajor {
	msg := func(id int, fallback string) string { return msgOr(ctx, id, fallback) }
	return []achievementMajor{
		{id: 0, name: msg(2656, "Summary")}, // theme:ok msgstringtable ids
		{id: 1, name: msg(2657, "General"), minors: []string{msg(2658, "Character"), msg(2659, "Action"), msg(2660, "Other")}},                                                                                         // theme:ok msgstringtable ids
		{id: 2, name: msg(2661, "Adventure"), minors: []string{msg(2662, "Rune Midgarts"), msg(2663, "Schwartzvald"), msg(2664, "Arunafeltz"), msg(2665, "New World"), msg(2666, "Localizing"), msg(2667, "Dungeon")}}, // theme:ok msgstringtable ids
		{id: 3, name: msg(2668, "Battle"), minors: []string{msg(2669, "Duel"), msg(2670, "Training")}},                                                                                                                 // theme:ok msgstringtable ids
		{id: 4, name: msg(2671, "Quest"), minors: []string{msg(2672, "Episode"), msg(2673, "General")}},                                                                                                                // theme:ok msgstringtable ids
		{id: 5, name: msg(2674, "Memorial"), minors: []string{msg(2675, "Midgard"), msg(2676, "New World"), msg(2677, "Other")}},                                                                                       // theme:ok msgstringtable ids
		{id: 6, name: msg(2678, "Feat")}, // theme:ok msgstringtable ids
	}
}

func (w *AchievementWindow) Open(ctx Context) {
	w.EnsureWindow(achievementWindowW, achievementWindowH)
	w.ctx = ctx
	if !w.iconsLoaded {
		w.deferIcons = true
	}
	w.Window.Open(ctx, w.widgetTree(ctx))
	w.OnLayoutReload(func() {
		w.SetSize(achievementWindowW, achievementWindowH)
		w.SetContent(w.widgetTree(w.ctx))
	})
	w.Publish(ctx)
}

// Toggle opens or closes the window, like the roBrowser shortcut.
func (w *AchievementWindow) Toggle(ctx Context) {
	if w.IsOpen() {
		w.Close()
		w.Publish(ctx)
		return
	}
	w.Open(ctx)
}

// SetList stores the full list (ZC_ALL_ACH_LIST). It refreshes an open window
// but never opens it: the server sends this list at every login.
func (w *AchievementWindow) SetList(ctx Context, list network.AchievementList) {
	w.List = list
	w.status = make(map[uint32]network.Achievement, len(list.Items))
	for _, a := range list.Items {
		if a.ID != 0 {
			w.status[a.ID] = a
		}
	}
	w.refresh(ctx)
}

// ApplyUpdate merges one ZC_ACH_UPDATE and reports whether that achievement
// was completed by this update (it was not complete before).
func (w *AchievementWindow) ApplyUpdate(ctx Context, update network.AchievementList) (network.Achievement, bool) {
	list := w.List
	list.Points = update.Points
	list.Rank = update.Rank
	list.RankPoints = update.RankPoints
	list.NextPoints = update.NextPoints
	var changed network.Achievement
	newlyCompleted := false
	if len(update.Items) == 1 && update.Items[0].ID != 0 {
		changed = update.Items[0]
		old, had := w.status[changed.ID]
		newlyCompleted = changed.Completed && (!had || !old.Completed)
		items := make([]network.Achievement, 0, len(list.Items)+1)
		found := false
		for _, a := range list.Items {
			if a.ID == changed.ID {
				a = changed
				found = true
			}
			items = append(items, a)
		}
		if !found {
			items = append(items, changed)
		}
		list.Items = items
	}
	w.SetList(ctx, list)
	return changed, newlyCompleted
}

// MarkRewarded applies a successful ZC_REQ_ACH_REWARD_ACK.
func (w *AchievementWindow) MarkRewarded(ctx Context, id uint32) {
	for i := range w.List.Items {
		if w.List.Items[i].ID == id {
			w.List.Items[i].Rewarded = true
		}
	}
	if a, ok := w.status[id]; ok {
		a.Rewarded = true
		w.status[id] = a
	}
	w.refresh(ctx)
}

// AchievedMessage is "< %s > achieved." for a completed achievement.
func AchievedMessage(ctx Context, id uint32) string {
	title := achievementTitle(ctx, network.Achievement{ID: id})
	format := msgOr(ctx, achievementMsgAchieved, "< %s > achieved.")
	if !strings.Contains(format, "%s") {
		return format + " " + title
	}
	return strings.Replace(format, "%s", title, 1)
}

func (w *AchievementWindow) refresh(ctx Context) {
	if !w.IsOpen() {
		return
	}
	w.ctx = ctx
	w.SetContent(w.widgetTree(ctx))
	w.Publish(ctx)
}

func (w *AchievementWindow) Update(ctx Context, items *ItemWindows) bool {
	w.EnsureWindow(achievementWindowW, achievementWindowH)
	if !w.IsOpen() {
		return false
	}
	w.ctx = ctx
	if w.deferIcons {
		// Draw the first frame before reading icons.
		w.deferIcons = false
	} else if !w.iconsLoaded {
		w.loadGroupIcons(ctx)
		w.pendingRedraw = true
	}
	if w.itemIconWant != 0 {
		w.loadItemIcon(ctx, w.itemIconWant)
		w.itemIconWant = 0
		w.pendingRedraw = true
	}
	if req := w.itemInfoWant; req.itemID != 0 {
		w.itemInfoWant = achievementItemRequest{}
		if items != nil {
			items.openItem(ctx, session.InventoryItem{ItemID: uint32(req.itemID), Identified: true, Amount: 1}, req.x, req.y)
		}
	}
	if w.pendingRedraw {
		w.pendingRedraw = false
		w.redraw(ctx)
	}
	consumed := w.Window.Update(ctx)
	w.Publish(ctx)
	return consumed
}

func (w *AchievementWindow) redraw(ctx Context) {
	if w.board == nil {
		return
	}
	w.board.SetNeedsRedraw(true)
	if overlay := w.positionedOverlay(); overlay != nil {
		invalidateWindowRect(ctx, overlay.markFrameDirty())
	}
}

func (w *AchievementWindow) widgetTree(ctx Context) widget.Widget {
	w.view = w.buildView(ctx)
	w.board = newAchievementBoard(w)
	return Win(
		Title(msgOr(ctx, achievementMsgTitle, "Achievements")),
		CloseButton(true),
		OnClose(w.Close),
		Size(float32(achievementWindowW), float32(achievementWindowH)),
		Content(primitives.Box(w.board).Width(float32(achievementBodyW())).Height(float32(achievementBodyH()))),
	)
}

// rebuildView recomputes the view after a click in the board.
func (w *AchievementWindow) rebuildView() {
	w.view = w.buildView(w.ctx)
	if d := w.view.detail; d != nil && d.rewardItem != 0 {
		if _, ok := w.itemIcons[d.rewardItem]; !ok {
			w.itemIconWant = d.rewardItem
		}
	}
}

func (w *AchievementWindow) selectMajor(major int) {
	w.major = major
	w.minorSel = 0
	w.selectedID = 0
	w.scroll = 0
	w.rebuildView()
}

func (w *AchievementWindow) selectMinor(minor int) {
	w.minorSel = minor + 1
	w.selectedID = 0
	w.scroll = 0
	w.rebuildView()
}

func (w *AchievementWindow) toggleFilter(filter achievementFilter) {
	if w.filter == filter {
		w.filter = achievementFilterAll
	} else {
		w.filter = filter
	}
	w.scroll = 0
	w.rebuildView()
}

func (w *AchievementWindow) selectRow(id uint32) {
	w.selectedID = id
	w.rebuildView()
}

func (w *AchievementWindow) claimSelected() {
	d := w.view.detail
	if d == nil || !d.canClaim || w.ctx.Network == nil {
		return
	}
	_ = w.ctx.Network.SendAchievementReward(d.row.id)
}

func (w *AchievementWindow) requestItemInfo(itemID, x, y int) {
	w.itemInfoWant = achievementItemRequest{itemID: itemID, x: x, y: y}
}

// --- view model -------------------------------------------------------------

type achievementView struct {
	majors []achievementMajor
	major  int
	minor  int // -1 = whole category
	filter achievementFilter

	rank             uint16
	points           uint32
	rankCur, rankMax uint32

	// Summary pane.
	totalDone, total int
	cats             []achievementCount
	recent           []achievementRowView

	// List pane.
	catName           string
	catDone, catTotal int
	rows              []achievementRowView
	selected          int
	detail            *achievementDetailView
}

type achievementCount struct {
	name        string
	done, total int
}

type achievementRowView struct {
	id        uint32
	title     string
	summary   string
	group     string
	score     int
	completed bool
	rewarded  bool
	hasReward bool
	date      string
}

type achievementDetailView struct {
	row         achievementRowView
	details     string
	goals       []string
	rewardTitle string
	rewardBuff  string
	rewardItem  int
	rewardName  string
	canClaim    bool
}

func (w *AchievementWindow) buildView(ctx Context) achievementView {
	v := achievementView{
		majors:  achievementMajors(ctx),
		major:   w.major,
		minor:   w.minorSel - 1,
		filter:  w.filter,
		rank:    w.List.Rank,
		points:  w.List.Points,
		rankCur: w.List.RankPoints,
		rankMax: w.List.NextPoints,
	}
	ids := achievementTableIDs(ctx, w.List.Items)
	if v.major == 0 {
		w.buildSummary(ctx, &v, ids)
		return v
	}
	for _, id := range ids {
		info := achievementMeta(ctx, id)
		if info.Major != v.major || (v.minor >= 0 && info.Minor != v.minor) {
			continue
		}
		row := w.rowView(ctx, id, info)
		v.catTotal++
		if row.completed {
			v.catDone++
		}
		v.rows = append(v.rows, row)
	}
	major := v.majors[clampInt(v.major, 0, len(v.majors)-1)]
	v.catName = major.name
	if v.minor >= 0 && v.minor < len(major.minors) {
		v.catName = major.minors[v.minor]
	}
	sortAchievementRows(v.rows, v.filter)
	v.selected = -1
	if w.selectedID == 0 && len(v.rows) > 0 {
		w.selectedID = v.rows[0].id
	}
	for i, row := range v.rows {
		if row.id == w.selectedID {
			v.selected = i
		}
	}
	if v.selected >= 0 {
		v.detail = w.detailView(ctx, v.rows[v.selected])
	}
	return v
}

func (w *AchievementWindow) buildSummary(ctx Context, v *achievementView, ids []uint32) {
	v.cats = make([]achievementCount, len(v.majors)-1)
	for i := range v.cats {
		v.cats[i].name = v.majors[i+1].name
	}
	for _, id := range ids {
		info := achievementMeta(ctx, id)
		if info.Major < 1 || info.Major > len(v.cats) {
			continue
		}
		v.total++
		c := &v.cats[info.Major-1]
		c.total++
		if w.status[id].Completed {
			c.done++
			v.totalDone++
		}
	}
	var done []network.Achievement
	for _, a := range w.List.Items {
		if a.Completed {
			done = append(done, a)
		}
	}
	sort.SliceStable(done, func(i, j int) bool { return done[i].CompletedAt > done[j].CompletedAt })
	for i := 0; i < len(done) && i < achievementRecentCount; i++ {
		v.recent = append(v.recent, w.rowView(ctx, done[i].ID, achievementMeta(ctx, done[i].ID)))
	}
}

// theme:ok roBrowser shows the two most recent completions
const achievementRecentCount = 2

func (w *AchievementWindow) rowView(ctx Context, id uint32, info res.AchievementInfo) achievementRowView {
	state := w.status[id]
	row := achievementRowView{
		id:        id,
		title:     achievementTitle(ctx, network.Achievement{ID: id}),
		summary:   info.Summary,
		group:     strings.ToLower(info.Group),
		score:     info.Score,
		completed: state.Completed,
		rewarded:  state.Rewarded,
		hasReward: !info.Reward.Empty(),
	}
	if state.Completed && state.CompletedAt != 0 {
		row.date = achievementDate(state.CompletedAt)
	}
	return row
}

func achievementDate(unix uint32) string {
	t := time.Unix(int64(unix), 0)
	return fmt.Sprintf("%d.%d.%d", t.Year(), int(t.Month()), t.Day())
}

func (w *AchievementWindow) detailView(ctx Context, row achievementRowView) *achievementDetailView {
	info := achievementMeta(ctx, row.id)
	state := w.status[row.id]
	d := &achievementDetailView{row: row, details: info.Details}
	for i, goal := range info.Goals {
		text := goal.Text
		if goal.Count > 0 && i < len(state.Objectives) {
			done := min(int(state.Objectives[i]), goal.Count)
			if state.Completed {
				done = goal.Count
			}
			text = fmt.Sprintf("%s (%d/%d)", text, done, goal.Count)
		}
		d.goals = append(d.goals, text)
	}
	if id := info.Reward.Title; id != 0 {
		d.rewardTitle = fmt.Sprintf("Title %d", id)
		if ctx.Resources != nil {
			if name, ok := ctx.Resources.TitleName(id); ok {
				d.rewardTitle = name
			}
		}
	}
	if id := info.Reward.Buff; id != 0 {
		// roBrowser labels the buff with DB.getSkillName(buff).
		d.rewardBuff = fmt.Sprintf("Buff %d", id)
		if ctx.Resources != nil {
			if name, ok := ctx.Resources.SkillDisplayName(id); ok && name != "" {
				d.rewardBuff = name
			}
		}
	}
	if id := info.Reward.Item; id != 0 {
		d.rewardItem = id
		d.rewardName = ItemDisplayName(ctx.Resources, session.InventoryItem{ItemID: uint32(id), Identified: true})
	}
	d.canClaim = row.hasReward && row.completed && !row.rewarded
	return d
}

// sortAchievementRows follows renderList: Complete puts completed rows
// first, Incomplete puts them last, and All keeps id order.
func sortAchievementRows(rows []achievementRowView, filter achievementFilter) {
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if filter != achievementFilterAll && a.completed != b.completed {
			if filter == achievementFilterComplete {
				return a.completed
			}
			return b.completed
		}
		return a.id < b.id
	})
}

// achievementTableIDs is every id in the client table plus any the server
// sent that the table does not know.
func achievementTableIDs(ctx Context, items []network.Achievement) []uint32 {
	var ids []uint32
	if ctx.Resources != nil {
		ids = append(ids, ctx.Resources.AchievementIDs()...)
	}
	known := make(map[uint32]bool, len(ids))
	for _, id := range ids {
		known[id] = true
	}
	added := false
	for _, a := range items {
		if a.ID != 0 && !known[a.ID] {
			known[a.ID] = true
			ids = append(ids, a.ID)
			added = true
		}
	}
	if added {
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	}
	return ids
}

// --- icons ------------------------------------------------------------------

func (w *AchievementWindow) loadGroupIcons(ctx Context) {
	w.iconsLoaded = true
	if w.groupIcons == nil {
		w.groupIcons = map[string]image.Image{}
	}
	if ctx.Resources == nil {
		return
	}
	seen := map[string]bool{}
	for _, id := range ctx.Resources.AchievementIDs() {
		info, _ := ctx.Resources.AchievementInfo(id)
		group := strings.ToLower(info.Group)
		if group == "" || seen[group] {
			continue
		}
		seen[group] = true
		img, _, err := res.LoadImageExact(ctx.Resources, res.InterfaceTextureCandidates("achievement_re\\icon_"+group))
		if err == nil {
			w.groupIcons[group] = img
		}
	}
}

func (w *AchievementWindow) loadItemIcon(ctx Context, itemID int) {
	if w.itemIcons == nil {
		w.itemIcons = map[int]image.Image{}
	}
	w.itemIcons[itemID] = nil
	if ctx.Resources == nil {
		return
	}
	name, ok := ctx.Resources.ItemResourceName(itemID, true)
	if !ok {
		return
	}
	if img, _, err := res.LoadImageExact(ctx.Resources, res.ItemIconTextureCandidates(name)); err == nil {
		w.itemIcons[itemID] = img
	}
}

// --- shared helpers ---------------------------------------------------------

func achievementMeta(ctx Context, id uint32) res.AchievementInfo {
	if ctx.Resources == nil {
		return res.AchievementInfo{}
	}
	info, _ := ctx.Resources.AchievementInfo(id)
	return info
}

func achievementTitle(ctx Context, a network.Achievement) string {
	info := achievementMeta(ctx, a.ID)
	if info.Title != "" {
		return info.Title
	}
	return fmt.Sprintf("Achievement %d", a.ID)
}

func msgOr(ctx Context, id int, fallback string) string {
	if ctx.Resources == nil {
		return fallback
	}
	if s, ok := ctx.Resources.MsgString(id); ok && s != "" {
		return s
	}
	return fallback
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
