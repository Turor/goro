package game

import (
	"testing"

	"github.com/gogpu/gpucontext"
	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/input"
	gameui "github.com/kivutar/goro/ui"
)

func TestOpeningStatOrSkillWindowsClearsLevelUpIcons(t *testing.T) {
	pressAlt := func(ctx *client.Context, key input.KeyCode) {
		ctx.Input.SetKeyCode(gpucontext.KeyLeftAlt, true)
		ctx.Input.SetKeyCode(key, true)
	}

	for _, tc := range []struct {
		name        string
		opinionated bool
		open        func(*WorldMode, client.Context)
		wantClear   string // "base", "job", or "none"
	}{
		{"alt-a classic", false, func(m *WorldMode, ctx client.Context) {
			pressAlt(&ctx, gpucontext.KeyA)
			if !m.toggleWindowFromInput(ctx) {
				t.Fatal("Alt+A did not toggle the gear window")
			}
		}, "base"},
		{"alt-q classic", false, func(m *WorldMode, ctx client.Context) {
			pressAlt(&ctx, gpucontext.KeyQ)
			if !m.toggleWindowFromInput(ctx) {
				t.Fatal("Alt+Q did not toggle the gear window")
			}
		}, "base"},
		{"alt-s classic", false, func(m *WorldMode, ctx client.Context) {
			pressAlt(&ctx, gpucontext.KeyS)
			if !m.toggleWindowFromInput(ctx) {
				t.Fatal("Alt+S did not toggle the skill window")
			}
		}, "job"},
		{"alt-a opinionated", true, func(m *WorldMode, ctx client.Context) {
			pressAlt(&ctx, gpucontext.KeyA)
			if !m.toggleWindowFromInput(ctx) {
				t.Fatal("Alt+A did not toggle the gear window")
			}
		}, "base"},
		{"alt-q opinionated", true, func(m *WorldMode, ctx client.Context) {
			pressAlt(&ctx, gpucontext.KeyQ)
			if !m.toggleWindowFromInput(ctx) {
				t.Fatal("Alt+Q did not toggle the gear window")
			}
		}, "base"},
		{"alt-s opinionated", true, func(m *WorldMode, ctx client.Context) {
			pressAlt(&ctx, gpucontext.KeyS)
			if !m.toggleWindowFromInput(ctx) {
				t.Fatal("Alt+S did not toggle the skill window")
			}
		}, "job"},
		{"status menu", false, func(m *WorldMode, ctx client.Context) {
			m.basicMenuCallbacks(ctx).OnStatus()
		}, "base"},
		{"equip menu", false, func(m *WorldMode, ctx client.Context) {
			m.basicMenuCallbacks(ctx).OnEquip()
		}, "base"},
		{"skill menu", false, func(m *WorldMode, ctx client.Context) {
			m.basicMenuCallbacks(ctx).OnSkill()
		}, "job"},
		{"status menu opinionated", true, func(m *WorldMode, ctx client.Context) {
			m.basicMenuCallbacks(ctx).OnStatus()
		}, "base"},
		{"skill menu opinionated", true, func(m *WorldMode, ctx client.Context) {
			m.basicMenuCallbacks(ctx).OnSkill()
		}, "job"},
		{"equipment open-if-closed", false, func(m *WorldMode, ctx client.Context) {
			m.ui.equipmentWindow.OpenIfClosed(ctx)
		}, "base"},
		{"stats window", false, func(m *WorldMode, ctx client.Context) {
			m.ui.statsWindow.OpenWindow(ctx)
		}, "base"},
		{"skill open window", false, func(m *WorldMode, ctx client.Context) {
			m.ui.skillWindow.OpenWindow(ctx)
		}, "job"},
		{"inventory alt-e", false, func(m *WorldMode, ctx client.Context) {
			pressAlt(&ctx, gpucontext.KeyE)
			if !m.toggleWindowFromInput(ctx) {
				t.Fatal("Alt+E did not toggle the inventory")
			}
		}, "none"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := chatShortcutTestContext(t)
			ctx.UIManager = gameui.NewManager()
			ctx.Session.OpinionatedUI = tc.opinionated
			m := &WorldMode{}
			m.ui.levelUpNotifications.NotifyBase()
			m.ui.levelUpNotifications.NotifyJob()
			m.ui.levelUpNotifications.Update(ctx)
			tc.open(m, ctx)
			m.syncLevelUpNotificationOverlays(ctx)
			switch tc.wantClear {
			case "base":
				if m.ui.levelUpNotifications.BaseVisible() {
					t.Fatal("base level-up icon stayed visible after opening a stats window")
				}
				if !m.ui.levelUpNotifications.JobVisible() {
					t.Fatal("opening a stats window cleared the job icon")
				}
			case "job":
				if m.ui.levelUpNotifications.JobVisible() {
					t.Fatal("job level-up icon stayed visible after opening the skill window")
				}
				if !m.ui.levelUpNotifications.BaseVisible() {
					t.Fatal("opening the skill window cleared the base icon")
				}
			case "none":
				if !m.ui.levelUpNotifications.BaseVisible() || !m.ui.levelUpNotifications.JobVisible() {
					t.Fatal("opening an unrelated window cleared a level-up icon")
				}
			default:
				t.Fatalf("unknown wantClear %q", tc.wantClear)
			}
		})
	}
}

func TestAlreadyOpenStatsWindowClearsBaseIcon(t *testing.T) {
	ctx := chatShortcutTestContext(t)
	ctx.UIManager = gameui.NewManager()
	m := &WorldMode{}
	m.ui.equipmentWindow.OpenIfClosed(ctx)
	m.ui.levelUpNotifications.NotifyBase()
	m.ui.levelUpNotifications.NotifyJob()
	m.syncLevelUpNotificationOverlays(ctx)
	if m.ui.levelUpNotifications.BaseVisible() {
		t.Fatal("base icon stayed visible while the gear window was already open")
	}
	if !m.ui.levelUpNotifications.JobVisible() {
		t.Fatal("already-open gear window cleared the job icon")
	}
}
