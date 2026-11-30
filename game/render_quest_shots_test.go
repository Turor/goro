//go:build shots

package game

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/input"
	"github.com/kivutar/goro/session"
	gameui "github.com/kivutar/goro/ui"
)

// TestRenderQuestShots renders the Quest Log and the tracker with real GRF
// text (GORO_DATA_DIR) and a fake quest journal.
func TestRenderQuestShots(t *testing.T) {
	out := os.Getenv("GORO_SHOT_OUT")
	if out == "" {
		t.Fatal("GORO_SHOT_OUT is required")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	s := &session.Session{}
	s.Quests.Replace([]session.Quest{
		{ID: 3209, Active: true, Objectives: []session.QuestObjective{{MonsterID: 1504, Name: "Dullahan", Current: 6, Required: 10}}},
		{ID: 5095, Active: true, Objectives: []session.QuestObjective{{MonsterID: 1063, Name: "Lunatic", Current: 412, Required: 1000}}},
		{ID: 1001, Active: true},
		{ID: 2235, Active: true, ExpiresAt: uint32(now.Unix() + 2*3600 + 15*60), Objectives: []session.QuestObjective{{MonsterID: 1248, Name: "Cruiser", Current: 10, Required: 10}}},
		{ID: 7120},
		{ID: 60200, Active: true},
	})
	s.Quests.SetTracked(60200, false)
	ctx := client.Context{Session: s, Resources: shotResourceManager(t), Input: input.NewState(), ScreenW: 1280, ScreenH: 720}

	log := &gameui.QuestWindow{}
	log.OpenWindow(ctx)
	log.ShowQuest(ctx, 3209)
	lw, lh := gameui.QuestWindowOuterSize()
	writeShot(t, filepath.Join(out, "quest-log.png"), log.ShotWidget(ctx), lw+48, lh+48)

	tracker := &gameui.QuestTracker{}
	tracker.UpdatePresentation(ctx, now)
	tw, th := tracker.ShotSize()
	writeShot(t, filepath.Join(out, "quest-tracker.png"), tracker.ShotWidget(now), tw+48, th+48)
}
