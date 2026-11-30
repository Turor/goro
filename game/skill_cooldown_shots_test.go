//go:build shots

package game

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/session"
	gameui "github.com/kivutar/goro/ui"
)

// TestRenderSkillCooldownShots renders the hotbar with running reuse delays
// (ZC_SKILL_POSTDELAY), the Auto Shadow Spell chooser and the soul/charm
// label on the HP/SP window.
func TestRenderSkillCooldownShots(t *testing.T) {
	out := os.Getenv("GORO_SHOT_OUT")
	if out == "" {
		t.Fatal("GORO_SHOT_OUT is required")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	manager := shotResourceManager(t)
	world := NewWorldMode()
	sess := shotSession()
	sess.Skills.List = []session.Skill{
		{ID: 5, Level: 10, Type: 1, MaxLevel: 10},
		{ID: 6, Level: 8, Type: 4, MaxLevel: 10},
		{ID: 7, Level: 5, Type: 2, MaxLevel: 10},
		{ID: 8, Level: 3, Type: 16, MaxLevel: 10},
		{ID: 28, Level: 10, Type: 16, MaxLevel: 10},
		{ID: 29, Level: 10, Type: 16, MaxLevel: 10},
		{ID: 34, Level: 10, Type: 16, MaxLevel: 10},
		{ID: 142, Level: 1, Type: 16, MaxLevel: 1},
	}
	sess.Inventory.Items = append(sess.Inventory.Items,
		session.InventoryItem{Index: 90, ItemID: 501, Amount: 37, Identified: true},
		session.InventoryItem{Index: 91, ItemID: 505, Amount: 5, Identified: true},
	)
	slots := make([]session.HotkeySlot, network.HotkeyListSlots2025)
	put := func(slot int, kind uint8, id uint32, level uint16) {
		slots[slot] = session.HotkeySlot{Type: kind, ID: id, Level: level}
	}
	put(0, network.HotkeyTypeSkill, 5, 10)
	put(1, network.HotkeyTypeSkill, 6, 8)
	put(2, network.HotkeyTypeSkill, 7, 5)
	put(3, network.HotkeyTypeSkill, 28, 10)
	put(4, network.HotkeyTypeSkill, 29, 10)
	put(5, network.HotkeyTypeItem, 501, 0)
	put(6, network.HotkeyTypeSkill, 34, 10)
	put(9, network.HotkeyTypeSkill, 8, 3)
	put(10, network.HotkeyTypeItem, 505, 0)
	put(18, network.HotkeyTypeSkill, 142, 1)
	sess.Hotkeys = session.Hotkeys{Loaded: true, Version: 1, Slots: slots}

	now := time.Now()
	ms := func(d time.Duration) uint32 { return uint32(d / time.Millisecond) }
	// The same packets the server sends: one 0x043D and the 0x0985 login list.
	ctx := client.Context{Session: sess, Resources: manager, ScreenW: 1920, ScreenH: 1080, UIManager: gameui.NewManager()}
	applySkillCooldown(ctx, network.SkillCooldown{SkillID: 5, Total: ms(10 * time.Second), Remaining: ms(7500 * time.Millisecond)}, now)
	applySkillCooldown(ctx, network.SkillCooldown{SkillID: 7, Total: ms(5 * time.Second), Remaining: ms(1200 * time.Millisecond)}, now)
	applySkillCooldown(ctx, network.SkillCooldown{SkillID: 28, Total: ms(60 * time.Second), Remaining: ms(42 * time.Second)}, now)
	applySkillCooldown(ctx, network.SkillCooldown{SkillID: 8, Total: ms(5 * time.Minute), Remaining: ms(4 * time.Minute)}, now)
	applySkillCooldown(ctx, network.SkillCooldown{SkillID: 142, Total: ms(30 * time.Second), Remaining: ms(25 * time.Second)}, now)

	shot := func(name string, rows, dx int) {
		bar := &gameui.ShortcutBar{}
		bar.SetVisibleRows(ctx, rows)
		bar.Publish(ctx, world, world)
		bar.Publish(ctx, world, world)
		if dx != 0 {
			bar.ShotCornerDrag(ctx, dx, 0)
			bar.Publish(ctx, world, world)
		}
		w, h := bar.ShotSize()
		writeShot(t, filepath.Join(out, name), bar.ShotWidget(), w+48, h+48)
		t.Logf("%s rows=%d size=%dx%d", name, rows, w, h)
	}
	shot("skill-cooldowns.png", 3, 0)
	shot("skill-cooldowns-large.png", 3, 380)

	spell := &gameui.AutoSpellWindow{}
	spell.OpenList(ctx, network.AutoSpellList{SkillIDs: []uint16{19, 20, 83}, ShadowSpell: true, Flag: 1}, world)
	w, h := gameui.AutoSpellWindowOuterSize()
	writeShot(t, filepath.Join(out, "auto-shadow-spell.png"), spell.ShotWidget(ctx), w+48, h+48)

	sess.Spirits = session.Spirits{SoulEnergy: 12, CharmType: network.CharmTypeFire, CharmCount: 3}
	char := &gameui.CharacterWindow{}
	writeShot(t, filepath.Join(out, "hpsp-souls-charm.png"), char.ShotWidget(ctx), gameui.CharacterWindowWidth()+48, char.ShotHeight()+48)
}
