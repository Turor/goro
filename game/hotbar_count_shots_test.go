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
	"github.com/kivutar/goro/ui/rotheme"
)

func TestHotbarCountThemeShots(t *testing.T) {
	out := os.Getenv("GORO_SHOT_OUT")
	if out == "" {
		t.Fatal("GORO_SHOT_OUT is required")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := rotheme.SetTheme(rotheme.DefaultThemeID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := rotheme.SetTheme(rotheme.DefaultThemeID); err != nil {
			t.Errorf("restore default theme: %v", err)
		}
	})

	manager := shotResourceManager(t)
	world := NewWorldMode()
	sess := shotHotbarCountSession()
	ctx := client.Context{Session: sess, Resources: manager, ScreenW: 1920, ScreenH: 1080, UIManager: gameui.NewManager()}

	ids := rotheme.BuiltinThemeIDs()
	tag := os.Getenv("GORO_SHOT_TAG")
	if tag == "" {
		tag = "after"
	}
	images := make([]labeledDescShot, 0, len(ids))
	for _, id := range ids {
		if _, err := rotheme.SetTheme(id); err != nil {
			t.Fatalf("SetTheme(%s): %v", id, err)
		}
		for _, kind := range []struct {
			suffix string
			rows   int
			dx, dy int
		}{
			{suffix: "", rows: 2, dx: 0, dy: 0},
			{suffix: "-large", rows: 2, dx: 240, dy: 0},
		} {
			bar := &gameui.ShortcutBar{}
			bar.SetVisibleRows(ctx, kind.rows)
			bar.Publish(ctx, world, world)
			bar.Publish(ctx, world, world)
			if kind.dx != 0 || kind.dy != 0 {
				bar.ShotCornerDrag(ctx, kind.dx, kind.dy)
				bar.Publish(ctx, world, world)
			}
			w, h := bar.ShotSize()
			path := filepath.Join(out, tag+"-"+id+kind.suffix+".png")
			writeShot(t, path, bar.ShotWidget(), w+48, h+48)
			if kind.suffix == "" {
				images = append(images, labeledDescShot{label: id, img: loadPNG(t, path)})
			}
		}
	}
	sheet := composeDescContactSheet(images)
	sheetPath := filepath.Join(out, tag+"-contact.png")
	if err := writePNG(sheetPath, sheet); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s %dx%d", sheetPath, sheet.Bounds().Dx(), sheet.Bounds().Dy())
}

func shotHotbarCountSession() *session.Session {
	sess := shotSession()
	sess.Skills.List = []session.Skill{
		{ID: 5, Level: 10, Type: 1, MaxLevel: 10},
		{ID: 6, Level: 8, Type: 4, MaxLevel: 10},
		{ID: 28, Level: 10, Type: 16, MaxLevel: 10},
	}
	sess.Inventory.Items = append(sess.Inventory.Items,
		session.InventoryItem{Index: 90, ItemID: 501, Amount: 37, Identified: true},
		session.InventoryItem{Index: 91, ItemID: 502, Amount: 12, Identified: true},
		session.InventoryItem{Index: 92, ItemID: 505, Amount: 5, Identified: true},
		session.InventoryItem{Index: 93, ItemID: 601, Amount: 99, Identified: true},
	)
	slots := make([]session.HotkeySlot, network.HotkeyListSlots2025)
	put := func(slot int, kind uint8, id uint32, level uint16) {
		slots[slot] = session.HotkeySlot{Type: kind, ID: id, Level: level}
	}
	put(0, network.HotkeyTypeSkill, 5, 10)
	put(1, network.HotkeyTypeSkill, 6, 8)
	put(2, network.HotkeyTypeItem, 501, 0)
	put(3, network.HotkeyTypeItem, 502, 0)
	put(4, network.HotkeyTypeItem, 505, 0)
	put(5, network.HotkeyTypeItem, 601, 0)
	put(6, network.HotkeyTypeSkill, 28, 10)
	put(9, network.HotkeyTypeItem, 501, 0)
	put(10, network.HotkeyTypeItem, 502, 0)
	sess.Hotkeys = session.Hotkeys{Loaded: true, Version: 1, Slots: slots}
	return sess
}
