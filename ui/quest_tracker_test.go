package ui

import (
	"testing"
	"time"

	"github.com/kivutar/goro/session"
)

func TestQuestTrackerShowsTrackedActiveQuestsUnderMinimap(t *testing.T) {
	ctx := questTestContext()
	tracker := &QuestTracker{}
	now := time.Unix(1800000000, 0)
	tracker.UpdatePresentation(ctx, now)
	if tracker.IsOpen() {
		t.Fatal("tracker opened with no quests")
	}
	ctx.Session.Quests.Replace([]session.Quest{
		{ID: 1001, Active: true, Objectives: []session.QuestObjective{{MonsterID: 1002, Name: "Poring", Current: 3, Required: 10}}},
		{ID: 1002},
		{ID: 1003, Active: true, ExpiresAt: uint32(now.Unix() + 60)},
	})
	tracker.UpdatePresentation(ctx, now)
	if !tracker.IsOpen() || tracker.count != 2 {
		t.Fatalf("open=%v count=%d", tracker.IsOpen(), tracker.count)
	}
	mapX, mapY, mapW, mapH := minimapBounds(ctx.ScreenW, ctx.ScreenH)
	if tracker.x+tracker.width != mapX+mapW || tracker.y != mapY+mapH+questTrackerTopGap {
		t.Fatalf("tracker at %d,%d %dx%d", tracker.x, tracker.y, tracker.width, tracker.height)
	}
	if tracker.timers[1003] == nil || tracker.timers[1003].Get() != "Time left: 00:01:00" {
		t.Fatal("time limit not shown")
	}
	content := tracker.content
	tracker.UpdatePresentation(ctx, now)
	if tracker.content != content {
		t.Fatal("idle tracker rebuilt")
	}
	tracker.UpdatePresentation(ctx, now.Add(time.Second))
	if tracker.content != content || tracker.timers[1003].Get() != "Time left: 00:00:59" {
		t.Fatal("timer tick rebuilt the tracker or did not tick")
	}
	ctx.Session.Quests.UpdateHuntIndex(1001, 0, 4, 10)
	tracker.UpdatePresentation(ctx, now)
	if tracker.content == content {
		t.Fatal("hunt progress did not refresh the tracker")
	}
	ctx.Session.Quests.SetTracked(1001, false)
	tracker.UpdatePresentation(ctx, now)
	if tracker.count != 1 {
		t.Fatalf("untracked quest still listed, count=%d", tracker.count)
	}
	ctx.Session.Quests.SetActive(1003, false)
	tracker.UpdatePresentation(ctx, now)
	if tracker.IsOpen() {
		t.Fatal("tracker stayed open with nothing tracked")
	}
}

func TestQuestTrackerCollapseMaxHeightAndPointer(t *testing.T) {
	ctx := questTestContext()
	var quests []session.Quest
	for id := uint32(1); id <= 30; id++ {
		quests = append(quests, session.Quest{ID: id, Active: true, Objectives: []session.QuestObjective{{Name: "Poring", Required: 5}, {Name: "Lunatic", Required: 5}}})
	}
	ctx.Session.Quests.Replace(quests)
	tracker := &QuestTracker{}
	tracker.UpdatePresentation(ctx, time.Now())
	if tracker.count != questTrackerMaxEntries || tracker.height != questTrackerMaxH {
		t.Fatalf("count=%d height=%d", tracker.count, tracker.height)
	}
	inside := [2]int{tracker.x + tracker.width/2, tracker.y + tracker.height/2}
	ctx.Input.SetMousePosition(inside[0], inside[1])
	if !tracker.Update(ctx) {
		t.Fatal("pointer over the tracker reached the world")
	}
	ctx.Input.SetMousePosition(tracker.x-questTrackerPad, tracker.y+tracker.height/2)
	if tracker.Update(ctx) {
		t.Fatal("tracker blocked a world click outside its frame")
	}
	tracker.toggleCollapsed()
	tracker.UpdatePresentation(ctx, time.Now())
	if tracker.height != ROWindowTitleHeight {
		t.Fatalf("collapsed height = %d", tracker.height)
	}
	if !tracker.Collapsed() {
		t.Fatal("collapse state lost")
	}
}

func TestQuestUntrackedListRoundTrip(t *testing.T) {
	var quests session.Quests
	quests.SetTracked(30, false)
	quests.SetTracked(7, false)
	if got := quests.UntrackedList(); got != "7,30" {
		t.Fatal(got)
	}
	var restored session.Quests
	restored.SetUntrackedList("30, 7,bad,0")
	if restored.Tracked(7) || restored.Tracked(30) || !restored.Tracked(1) {
		t.Fatalf("restored = %+v", restored.Untracked)
	}
}
