//go:build shots

package game

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/session"
	gameui "github.com/kivutar/goro/ui"
)

func TestRenderHotbarShots(t *testing.T) {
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
		{ID: 142, Level: 1, Type: 16, MaxLevel: 1},
		{ID: 28, Level: 10, Type: 16, MaxLevel: 10},
	}
	sess.Inventory.Items = append(sess.Inventory.Items,
		session.InventoryItem{Index: 90, ItemID: 501, Amount: 37, Identified: true},
		session.InventoryItem{Index: 91, ItemID: 502, Amount: 12, Identified: true},
		session.InventoryItem{Index: 92, ItemID: 505, Amount: 5, Identified: true},
		session.InventoryItem{Index: 93, ItemID: 601, Amount: 20, Identified: true},
	)
	slots := make([]session.HotkeySlot, network.HotkeyListSlots2025)
	put := func(slot int, kind uint8, id uint32, level uint16) {
		slots[slot] = session.HotkeySlot{Type: kind, ID: id, Level: level}
	}
	put(0, network.HotkeyTypeSkill, 5, 10)
	put(1, network.HotkeyTypeSkill, 6, 8)
	put(2, network.HotkeyTypeSkill, 7, 5)
	put(3, network.HotkeyTypeSkill, 142, 1)
	put(5, network.HotkeyTypeItem, 501, 0)
	put(6, network.HotkeyTypeItem, 502, 0)
	put(8, network.HotkeyTypeItem, 601, 0)
	put(9, network.HotkeyTypeSkill, 8, 3)
	put(10, network.HotkeyTypeItem, 505, 0)
	put(18, network.HotkeyTypeSkill, 28, 10)
	put(27, network.HotkeyTypeItem, 501, 0)
	sess.Hotkeys = session.Hotkeys{Loaded: true, Version: 1, Slots: slots}
	ctx := client.Context{Session: sess, Resources: manager, ScreenW: 1920, ScreenH: 1080, UIManager: gameui.NewManager()}

	shot := func(name string, rows, dx, dy int) {
		bar := &gameui.ShortcutBar{}
		bar.SetVisibleRows(ctx, rows)
		bar.Publish(ctx, world, world)
		bar.Publish(ctx, world, world)
		if dx != 0 || dy != 0 {
			bar.ShotCornerDrag(ctx, dx, dy)
			bar.Publish(ctx, world, world)
		}
		w, h := bar.ShotSize()
		writeShot(t, filepath.Join(out, name), bar.ShotWidget(), w+48, h+48)
		t.Logf("%s rows=%d size=%dx%d", name, rows, w, h)
	}
	shot("hotbar-1row.png", 1, 0, 0)
	shot("hotbar-4rows.png", 4, 0, 0)
	shot("hotbar-wide.png", 2, 160, 0)
	shot("hotbar-tall.png", 2, 0, 60)
	shot("hotbar-large.png", 4, 380, 0)
	shot("hotbar-small.png", 2, -120, 0)
}
