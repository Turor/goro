package ui

import (
	"testing"
	"time"

	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/session"
)

func pinSkillCooldownClock(t *testing.T, now time.Time) {
	t.Helper()
	prev := skillCooldownNow
	skillCooldownNow = func() time.Time { return now }
	t.Cleanup(func() { skillCooldownNow = prev })
}

func TestSkillCooldownForReportsFractionAndLabel(t *testing.T) {
	now := time.Unix(100, 0)
	pinSkillCooldownClock(t, now)
	s := &session.Session{}
	s.Skills.SetCooldown(28, 20*time.Second, 15*time.Second, now)
	cd, ok := skillCooldownFor(s, 28)
	if !ok || cd.fraction != 0.75 || cd.label != "15" {
		t.Fatalf("cooldown = %+v ok=%v", cd, ok)
	}
	if _, ok := skillCooldownFor(s, 29); ok {
		t.Fatal("skill without a delay reported a cooldown")
	}
	if !skillCooldownsRunning(s) {
		t.Fatal("expected a running cooldown")
	}
}

func TestSkillCooldownLabel(t *testing.T) {
	for _, tc := range []struct {
		d    time.Duration
		want string
	}{
		{2*time.Minute + time.Second, "3m"},
		{59 * time.Second, "59"},
		{10 * time.Second, "10"},
		{9*time.Second + 410*time.Millisecond, "9.5"},
		{50 * time.Millisecond, "0.1"},
	} {
		if got := skillCooldownLabel(tc.d); got != tc.want {
			t.Errorf("label(%v) = %q, want %q", tc.d, got, tc.want)
		}
	}
}

func TestShortcutBarRepaintsWhileCooldownRuns(t *testing.T) {
	now := time.Unix(100, 0)
	pinSkillCooldownClock(t, now)
	s := &session.Session{}
	bar := &ShortcutBar{}
	ctx := Context{Session: s}
	bar.tickCooldowns(ctx)
	if bar.cooldownShown {
		t.Fatal("no cooldown should not mark the bar")
	}
	s.Skills.SetCooldown(28, 2*time.Second, 2*time.Second, now)
	bar.tickCooldowns(ctx)
	if !bar.cooldownShown || !bar.cooldownDrawAt.Equal(now) {
		t.Fatal("running cooldown did not repaint the bar")
	}
	skillCooldownNow = func() time.Time { return now.Add(3 * time.Second) }
	bar.tickCooldowns(ctx)
	if bar.cooldownShown {
		t.Fatal("bar kept the shade after the delay ended")
	}
}

func TestAutoSpellWindowAnswersShadowSpellList(t *testing.T) {
	window := AutoSpellWindow{}
	ctx := Context{ScreenW: 800, ScreenH: 600}
	window.OpenList(ctx, network.AutoSpellList{SkillIDs: []uint16{19, 89}, ShadowSpell: true, Flag: 1}, nil)
	if window.title() != "Auto Shadow Spell" {
		t.Fatalf("title = %q", window.title())
	}
	window.selectedRow = 1
	window.confirm(ctx)
	skillID, ok := window.PopSelection()
	shadow, flag := window.SelectionTarget()
	if !ok || skillID != 89 || !shadow || flag != 1 {
		t.Fatalf("selection = %d %v shadow=%v flag=%d", skillID, ok, shadow, flag)
	}
	window.OpenList(ctx, network.AutoSpellList{SkillIDs: []uint16{14}}, nil)
	window.confirm(ctx)
	window.PopSelection()
	if shadow, _ := window.SelectionTarget(); shadow || window.title() != "Auto Spell" {
		t.Fatal("a Sage Auto Spell list kept the shadow target")
	}
}

func TestCharacterSpiritsLabel(t *testing.T) {
	s := &session.Session{}
	if characterSpiritsLabel(s) != "" {
		t.Fatal("no spirits should be empty")
	}
	s.Spirits = session.Spirits{SoulEnergy: 5, CharmType: network.CharmTypeFire, CharmCount: 3}
	if got := characterSpiritsLabel(s); got != "Souls 5 · Fire ×3" {
		t.Fatalf("label = %q", got)
	}
}
