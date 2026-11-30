package ui

import (
	"strings"
	"testing"
	"time"

	uiapp "github.com/gogpu/ui/app"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/uitest"
	"github.com/kivutar/goro/input"
	"github.com/kivutar/goro/res"
	"github.com/kivutar/goro/session"
)

func questTestContext() Context {
	return Context{Session: &session.Session{}, Input: input.NewState(), UIManager: NewManager(), ScreenW: 1024, ScreenH: 768}
}

func TestQuestLogTabsUpdatesAndIdle(t *testing.T) {
	ctx := questTestContext()
	ctx.Session.Quests.Replace([]session.Quest{{ID: 3, Active: true}, {ID: 1}, {ID: 2, Active: true}})
	w := &QuestWindow{}
	w.OpenWindow(ctx)
	if len(w.rows) != 2 || w.rows[0].ID != 2 || w.rows[1].ID != 3 {
		t.Fatalf("active rows = %+v", w.rows)
	}
	w.clickRow(1)
	w.UpdatePresentation(ctx, time.Now())
	ctx.Session.Quests.Set(session.Quest{ID: 4, Active: true})
	w.UpdatePresentation(ctx, time.Now())
	if w.selectedID != 3 || w.selectedRow.Get() != 1 {
		t.Fatal("update lost selection")
	}
	content := w.content
	w.UpdatePresentation(ctx, time.Now())
	if w.content != content {
		t.Fatal("idle log rebuilt content")
	}
	w.tab = questTabInactive
	w.refreshRows(ctx)
	if len(w.rows) != 1 || w.rows[0].ID != 1 {
		t.Fatalf("inactive rows = %+v", w.rows)
	}
	w.tab = questTabAll
	w.refreshRows(ctx)
	// All groups active quests before inactive ones.
	if len(w.rows) != 4 || !w.rows[0].Active || w.rows[3].ID != 1 {
		t.Fatalf("all rows = %+v", w.rows)
	}
	w.Close()
	version := w.listVersion
	ctx.Session.Quests.Set(session.Quest{ID: 10, Active: true})
	w.UpdatePresentation(ctx, time.Now())
	if w.listVersion != version {
		t.Fatal("closed log did list work")
	}
	w.OpenWindow(ctx)
	if len(w.rows) != 5 {
		t.Fatal("reopening did not refresh the log")
	}
}

func TestQuestLogDetailPaneTimerAndRemoval(t *testing.T) {
	ctx := questTestContext()
	now := time.Unix(1800000000, 0)
	ctx.Session.Quests.Set(session.Quest{ID: 1001, Active: true, ExpiresAt: uint32(now.Unix() + 90), Objectives: []session.QuestObjective{{MonsterID: 1002, Name: "Poring", Required: 10}}})
	ctx.Session.Quests.Set(session.Quest{ID: 1002, Active: true})
	w := &QuestWindow{}
	w.OpenWindow(ctx)
	if w.selectedID != 1001 || w.deadline == 0 {
		t.Fatalf("selected %d deadline %d", w.selectedID, w.deadline)
	}
	content := w.content
	w.UpdatePresentation(ctx, now)
	if w.deadlineText.Get() != "Time left: 00:01:30" || w.content != content {
		t.Fatal("timer rebuilt the log or showed the wrong deadline")
	}
	ctx.Session.Quests.UpdateHunt(1001, 1002, 1, 10)
	w.UpdatePresentation(ctx, now.Add(time.Second))
	if w.content == content {
		t.Fatal("hunt progress did not refresh the detail pane")
	}
	w.UpdatePresentation(ctx, now.Add(90*time.Second))
	if w.deadlineText.Get() != "Time limit expired" {
		t.Fatal("expired timer not displayed")
	}
	if _, ok := ctx.Session.Quests.Entries[1001]; !ok {
		t.Fatal("timer removed a server-owned quest")
	}
	ctx.Session.Quests.Remove(1001)
	w.UpdatePresentation(ctx, now)
	if w.selectedID != 1002 || w.deadline != 0 {
		t.Fatalf("removal left selection %d deadline %d", w.selectedID, w.deadline)
	}
}

func TestQuestLogTrackButtonAndShowQuest(t *testing.T) {
	ctx := questTestContext()
	ctx.Session.Quests.Replace([]session.Quest{{ID: 1, Active: true}, {ID: 2}})
	w := &QuestWindow{}
	w.OpenWindow(ctx)
	w.toggleTracked(ctx, 1)
	if ctx.Session.Quests.Tracked(1) {
		t.Fatal("track toggle did not untrack")
	}
	w.UpdatePresentation(ctx, time.Now())
	w.toggleTracked(ctx, 1)
	if !ctx.Session.Quests.Tracked(1) {
		t.Fatal("track toggle did not retrack")
	}
	w.ShowQuest(ctx, 2)
	if w.tab != questTabInactive || w.selectedID != 2 {
		t.Fatalf("show quest tab=%d selected=%d", w.tab, w.selectedID)
	}
	w.Close()
	w.ShowQuest(ctx, 1)
	if !w.IsOpen() || w.tab != questTabActive || w.selectedID != 1 {
		t.Fatalf("show quest reopen tab=%d selected=%d", w.tab, w.selectedID)
	}
}

func TestQuestRightClickUsesPublishedInputAndWaitsForAck(t *testing.T) {
	ctx := questTestContext()
	a := uiapp.New()
	bridge := mailWindowTestApp{basicMenuTestApp{app: a}}
	ctx.UIManager.(*Manager).SetUIApp(bridge)
	ctx.UIApp = bridge
	ctx.Session.Quests.Set(session.Quest{ID: 1001, Active: true})
	w := &QuestWindow{}
	requests := 0
	w.Rebind(ctx, func(id uint32, active bool) {
		if id != 1001 || active {
			t.Fatalf("toggle = %d, %v", id, active)
		}
		requests++
	})
	w.OpenWindow(ctx)
	a.Frame()
	a.Window().DrawTo(&uitest.MockCanvas{})
	p := geometry.Pt(float32(w.x+questTabW+50), float32(w.y+ROWindowTitleHeight+16))
	a.Window().HandleEvent(event.NewMouseEvent(event.MousePress, event.ButtonRight, event.ButtonStateRight, p, p, event.ModNone))
	a.Window().HandleEvent(event.NewMouseEvent(event.MouseRelease, event.ButtonRight, 0, p, p, event.ModNone))
	if requests != 1 || !ctx.Session.Quests.Entries[1001].Active {
		t.Fatalf("requests = %d, active = %v", requests, ctx.Session.Quests.Entries[1001].Active)
	}
	ctx.Input.SetMousePosition(int(p.X), int(p.Y))
	if !w.Update(ctx) {
		t.Fatal("log click leaked to map input")
	}
	ctx.Session.Quests.SetActive(1001, false)
	w.UpdatePresentation(ctx, time.Now())
	if len(w.rows) != 0 {
		t.Fatal("ACK did not remove quest from active tab")
	}
	a.Frame()
	a.Window().DrawTo(&uitest.MockCanvas{})
	tab := geometry.Pt(float32(w.x+questTabW/2), float32(w.y+ROWindowTitleHeight+105))
	a.Window().HandleEvent(event.NewMouseEvent(event.MousePress, event.ButtonLeft, event.ButtonStateLeft, tab, tab, event.ModNone))
	a.Window().HandleEvent(event.NewMouseEvent(event.MouseRelease, event.ButtonLeft, 0, tab, tab, event.ModNone))
	if w.tab != questTabInactive || len(w.rows) != 1 || w.rows[0].ID != 1001 {
		t.Fatal("inactive tab did not show the deactivated quest")
	}
	a.Frame()
	a.Window().DrawTo(&uitest.MockCanvas{})
	a.Window().HandleEvent(event.NewMouseEvent(event.MouseDoubleClick, event.ButtonLeft, 0, p, p, event.ModNone))
	if ctx.Session.Quests.Tracked(1001) {
		t.Fatal("double click did not toggle tracking")
	}
}

func TestQuestMetadataFallbackAndObjectiveDisplay(t *testing.T) {
	meta := questMetadata(Context{}, 12345)
	if meta.Title != "Quest #12345" || meta.Description == "" {
		t.Fatalf("fallback = %+v", meta)
	}
	objective := session.QuestObjective{Name: "Poring", Current: 0, Required: 10}
	if got := questObjectiveText(objective); got != "Poring: 0 / 10" {
		t.Fatal(got)
	}
	objective.Required = 0
	if got := questObjectiveText(objective); got != "Poring: 0" {
		t.Fatal(got)
	}
	mapWide := session.QuestObjective{MonsterID: session.QuestMapWideMonsterID, Name: "prt_fild08", Current: 2, Required: 5}
	if got := questObjectiveText(mapWide); got != "Monsters in prt_fild08: 2 / 5" {
		t.Fatal(got)
	}
	typed := session.QuestObjective{MonsterID: session.QuestMobTypeMonsterID, LevelMin: 10, LevelMax: 20, Required: 3}
	if got := questObjectiveText(typed); got != "Monsters (Lv. 10-20): 0 / 3" {
		t.Fatal(got)
	}
	if !(session.QuestObjective{Current: 3, Required: 3}).Done() || (session.QuestObjective{Current: 3}).Done() {
		t.Fatal("objective Done")
	}
}

func TestQuestBriefKeepsTwoSentences(t *testing.T) {
	meta := res.QuestMetadata{Description: "Spoke with Father Mareusis to become an Acolyte. He ordered you to visit ^000077Father Rubalkabara^000000, who is near the Relics. Then return."}
	got := questBrief(meta, 200)
	if got != "Spoke with Father Mareusis to become an Acolyte. He ordered you to visit Father Rubalkabara, who is near the Relics." {
		t.Fatal(got)
	}
	if got := questBrief(meta, 30); !strings.HasSuffix(got, "…") || len([]rune(got)) > 30 {
		t.Fatalf("cut brief = %q", got)
	}
	if got := questBrief(res.QuestMetadata{Summary: "Talk with Father Rubalkabara"}, 200); got != "Talk with Father Rubalkabara" {
		t.Fatal(got)
	}
	if got := questBrief(res.QuestMetadata{Description: "Talk to the NPC. Then go. Extra."}, 200); got != "Talk to the NPC. Then go." {
		t.Fatal(got)
	}
	if got := questBrief(res.QuestMetadata{Description: "Visit St. Capitolina Abbey... then report. Done here. Extra."}, 200); got != "Visit St. Capitolina Abbey... then report. Done here." {
		t.Fatal(got)
	}
}
