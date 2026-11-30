package ui

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"

	"github.com/kivutar/goro/input"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/res"
	"github.com/kivutar/goro/session"
)

func TestAchievementTitleUsesEnglishMetadata(t *testing.T) {
	title := achievementTitle(Context{Resources: &res.Manager{}}, network.Achievement{ID: 7})
	if !strings.Contains(title, "7") {
		t.Fatalf("fallback title = %q", title)
	}
}

func TestAttendanceStatusEnglish(t *testing.T) {
	w := &AttendanceWindow{}
	w.applyData(30) // 3 days claimed, not yet requested today
	if w.day != 3 || w.claimed {
		t.Fatalf("day=%d claimed=%t", w.day, w.claimed)
	}
	w.applyData(31)
	if !w.claimed {
		t.Fatal("expected claimed")
	}
}

func TestAttendanceClaimAckIsRawCount(t *testing.T) {
	w := &AttendanceWindow{}
	w.SetProgress(Context{}, 4)
	if w.day != 4 || !w.claimed {
		t.Fatalf("claim ack decoded as open encoding: day=%d claimed=%t", w.day, w.claimed)
	}
}

const achievementTestTable = `
achievement_tbl = {
	[100] = { group = "GOAL_LEVEL", major = 1, minor = 0, title = "Level A", content = { summary = "sa", details = "da" }, resource = { [1] = { text = "Reach 10", count = 10 } }, reward = { item = 501 }, score = 10 },
	[101] = { group = "GOAL_LEVEL", major = 1, minor = 1, title = "Level B", content = { summary = "sb", details = "db" }, resource = { [1] = { text = "Act" } }, reward = {}, score = 20 },
	[102] = { group = "BATTLE", major = 1, minor = 0, title = "Level C", content = { summary = "sc", details = "dc" }, resource = {}, reward = { title = 1000 }, score = 30 },
	[200] = { group = "ADVENTURE", major = 2, minor = 0, title = "Adv A", content = { summary = "x", details = "y" }, resource = {}, reward = {}, score = 10 },
}
`

func achievementTestContext(t *testing.T) Context {
	t.Helper()
	manager, err := res.NewManagerFS(fstest.MapFS{
		"System/achievements.lub": &fstest.MapFile{Data: []byte(achievementTestTable)},
	})
	if err != nil {
		t.Fatal(err)
	}
	return Context{Resources: manager, Input: input.NewState(), UIManager: NewManager(), ScreenW: 1600, ScreenH: 1200, Session: &session.Session{}}
}

func achievementRowIDs(v achievementView) []uint32 {
	var ids []uint32
	for _, r := range v.rows {
		ids = append(ids, r.id)
	}
	return ids
}

func TestAchievementMajorsMatchRoBrowser(t *testing.T) {
	majors := achievementMajors(Context{})
	want := []int{0, 3, 6, 2, 2, 3, 0}
	if len(majors) != len(want) {
		t.Fatalf("majors = %d, want Summary plus six categories", len(majors))
	}
	for i, m := range majors {
		if m.id != i || len(m.minors) != want[i] {
			t.Fatalf("major %d = %+v, want %d minors", i, m, want[i])
		}
	}
	if majors[0].name != "Summary" || majors[6].name != "Feat" {
		t.Fatalf("names = %q .. %q", majors[0].name, majors[6].name)
	}
}

func TestAchievementListsClientTableWithFilters(t *testing.T) {
	ctx := achievementTestContext(t)
	w := &AchievementWindow{}
	w.SetList(ctx, network.AchievementList{Items: []network.Achievement{
		{ID: 102, Completed: true, CompletedAt: 1700000000},
	}})
	w.major = 1
	v := w.buildView(ctx)
	// Rows come from the table even without server progress; Complete
	// (the default) lists completed first.
	if got := achievementRowIDs(v); len(got) != 3 || got[0] != 102 || got[1] != 100 || got[2] != 101 {
		t.Fatalf("complete order = %v", got)
	}
	if v.catDone != 1 || v.catTotal != 3 || v.selected != 0 {
		t.Fatalf("category %d/%d selected %d", v.catDone, v.catTotal, v.selected)
	}
	w.ctx = ctx
	w.toggleFilter(achievementFilterIncomplete)
	if got := achievementRowIDs(w.view); got[2] != 102 {
		t.Fatalf("incomplete order = %v", got)
	}
	w.toggleFilter(achievementFilterIncomplete)
	if w.filter != achievementFilterAll {
		t.Fatalf("clicking the active radio should turn sorting off, filter = %d", w.filter)
	}
	if got := achievementRowIDs(w.view); got[0] != 100 || got[1] != 101 || got[2] != 102 {
		t.Fatalf("all order = %v", got)
	}
	w.selectMinor(1)
	if got := achievementRowIDs(w.view); len(got) != 1 || got[0] != 101 || w.view.catName != "Action" {
		t.Fatalf("minor 1 rows = %v name %q", got, w.view.catName)
	}
}

func TestAchievementSummaryCountsAndRecent(t *testing.T) {
	ctx := achievementTestContext(t)
	w := &AchievementWindow{}
	w.SetList(ctx, network.AchievementList{Items: []network.Achievement{
		{ID: 100, Completed: true, CompletedAt: 10},
		{ID: 200, Completed: true, CompletedAt: 30},
		{ID: 101, Completed: false},
	}})
	v := w.buildView(ctx)
	if v.total != 4 || v.totalDone != 2 {
		t.Fatalf("total %d/%d", v.totalDone, v.total)
	}
	if v.cats[0].done != 1 || v.cats[0].total != 3 || v.cats[1].done != 1 || v.cats[1].total != 1 {
		t.Fatalf("cats = %+v", v.cats)
	}
	if len(v.recent) != 2 || v.recent[0].id != 200 || v.recent[1].id != 100 {
		t.Fatalf("recent = %+v", v.recent)
	}
}

func TestAchievementListNeverOpensWindow(t *testing.T) {
	ctx := achievementTestContext(t)
	w := &AchievementWindow{}
	w.SetList(ctx, network.AchievementList{Items: []network.Achievement{{ID: 100}}})
	if w.IsOpen() {
		t.Fatal("the login list opened the achievement window")
	}
	if _, completed := w.ApplyUpdate(ctx, network.AchievementList{Items: []network.Achievement{{ID: 100, Completed: true}}}); !completed || w.IsOpen() {
		t.Fatalf("update completed=%v open=%v", completed, w.IsOpen())
	}
	if _, completed := w.ApplyUpdate(ctx, network.AchievementList{Items: []network.Achievement{{ID: 100, Completed: true}}}); completed {
		t.Fatal("a repeated update announced the completion again")
	}
	if !strings.Contains(AchievedMessage(ctx, 100), "Level A") {
		t.Fatalf("message = %q", AchievedMessage(ctx, 100))
	}
}

func TestAchievementClaimOnlyForCompletedUnclaimedReward(t *testing.T) {
	ctx := achievementTestContext(t)
	w := &AchievementWindow{}
	w.SetList(ctx, network.AchievementList{Items: []network.Achievement{
		{ID: 100, Completed: true, Objectives: [10]uint32{4}},
		{ID: 101, Completed: true},
	}})
	w.major = 1
	w.filter = achievementFilterAll
	w.selectedID = 100
	v := w.buildView(ctx)
	if v.detail == nil || !v.detail.canClaim || v.detail.rewardItem != 501 {
		t.Fatalf("detail = %+v", v.detail)
	}
	if len(v.detail.goals) != 1 || v.detail.goals[0] != "Reach 10 (10/10)" {
		t.Fatalf("goals = %q", v.detail.goals)
	}
	w.MarkRewarded(ctx, 100)
	if v := w.buildView(ctx); v.detail.canClaim {
		t.Fatal("claim still offered after the reward ack")
	}
	w.selectedID = 101
	if v := w.buildView(ctx); v.detail.canClaim {
		t.Fatal("claim offered for an achievement without a reward")
	}
}

func TestAchievementBoardHitsAfterResize(t *testing.T) {
	ctx := achievementTestContext(t)
	w := &AchievementWindow{}
	w.Open(ctx)
	w.SetList(ctx, network.AchievementList{})
	board := w.board
	half := geometry.Sz(float32(achievementBodyW())/2, float32(achievementBodyH())/2)
	board.Layout(widget.NewContext(), geometry.Tight(half))
	if board.scale > 0.51 || board.scale < 0.49 {
		t.Fatalf("scale = %v", board.scale)
	}
	tabs := w.view.sidebarTabs()
	target := tabs[2].rect // Adventure
	center := geometry.Pt((target.Min.X+target.Width()/2)*board.scale, (target.Min.Y+target.Height()/2)*board.scale)
	board.Event(widget.NewContext(), event.NewMouseEvent(event.MousePress, event.ButtonLeft, event.ButtonStateLeft, center, center, event.ModNone))
	if w.major != 2 {
		t.Fatalf("press at the scaled Adventure tab selected major %d", w.major)
	}
	if !strings.Contains(board.Content(), "Adventure") {
		t.Fatalf("content = %q", board.Content())
	}
}
