//go:build shots

package game

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/gogpu/ui/offscreen"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/db"
	"github.com/kivutar/goro/input"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/session"
	gameui "github.com/kivutar/goro/ui"
	"github.com/kivutar/goro/ui/rotheme"
)

func TestRenderIconUpscaleBeforeAfterShot(t *testing.T) {
	out := os.Getenv("GORO_SHOT_OUT")
	if out == "" {
		t.Fatal("GORO_SHOT_OUT is required")
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		t.Fatal(err)
	}

	manager := shotResourceManager(t)
	world := NewWorldMode()
	sess := shotSession()
	sess.Inventory.Items = append(sess.Inventory.Items,
		session.InventoryItem{Index: 90, ItemID: 501, Type: db.ItemTypeHealing, Amount: 37, Identified: true},
		session.InventoryItem{Index: 91, ItemID: 502, Type: db.ItemTypeHealing, Amount: 12, Identified: true},
		session.InventoryItem{Index: 92, ItemID: 505, Type: db.ItemTypeHealing, Amount: 5, Identified: true},
		session.InventoryItem{Index: 93, ItemID: 601, Type: db.ItemTypeUsable, Amount: 20, Identified: true},
		session.InventoryItem{Index: 94, ItemID: 611, Type: db.ItemTypeUsable, Amount: 3, Identified: true},
		session.InventoryItem{Index: 95, ItemID: 525, Type: db.ItemTypeHealing, Amount: 8, Identified: true},
	)
	sess.Skills.List = []session.Skill{
		{ID: 5, Level: 10, Type: 1, MaxLevel: 10},
		{ID: 6, Level: 8, Type: 4, MaxLevel: 10},
		{ID: 7, Level: 5, Type: 2, MaxLevel: 10},
		{ID: 8, Level: 3, Type: 16, MaxLevel: 10},
		{ID: 28, Level: 10, Type: 16, MaxLevel: 10},
		{ID: 142, Level: 1, Type: 16, MaxLevel: 1},
	}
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
	sess.Hotkeys = session.Hotkeys{Loaded: true, Version: 1, Slots: slots}

	ctx := client.Context{
		Session:   sess,
		Resources: manager,
		ScreenW:   1920,
		ScreenH:   1080,
		UIManager: gameui.NewManager(),
		Input:     input.NewState(),
	}

	renderGroup := func(upscale bool) (inv, bar, skills image.Image) {
		manager.SetIconUpscaling(upscale)
		world.imageCache = nil
		world.imageMiss = nil
		world.mapScene.Textures = nil
		world.mapScene.TextureMiss = nil

		bag := &gameui.InventoryBagWindow{}
		bag.Toggle(ctx)
		bag.UpdatePresentation(ctx, nil)
		invW, invH := bag.ShotSize()
		inv = renderShotWidget(t, bag.ShotWidget(ctx), invW+48, invH+48)

		hotbar := &gameui.ShortcutBar{}
		hotbar.SetVisibleRows(ctx, 2)
		hotbar.Publish(ctx, world, world)
		hotbar.Publish(ctx, world, world)
		hotbar.ShotCornerDrag(ctx, 220, 0)
		hotbar.Publish(ctx, world, world)
		barW, barH := hotbar.ShotSize()
		bar = renderShotWidget(t, hotbar.ShotWidget(), barW+48, barH+48)

		skillWin := &gameui.SkillWindow{}
		skillWin.OpenWindow(ctx)
		skillWin.Update(ctx, nil, world)
		skillWin.Update(ctx, nil, world)
		skW, skH := skillWin.ShotSize()
		skills = renderShotWidget(t, skillWin.ShotWidget(ctx, world, world), skW+48, skH+48)
		return inv, bar, skills
	}

	beforeInv, beforeBar, beforeSkills := renderGroup(false)
	afterInv, afterBar, afterSkills := renderGroup(true)
	composed := composeBeforeAfter(
		[]labeledShot{
			{label: "inventory before", img: beforeInv},
			{label: "inventory after", img: afterInv},
			{label: "hotbar before", img: beforeBar},
			{label: "hotbar after", img: afterBar},
			{label: "skill tree before", img: beforeSkills},
			{label: "skill tree after", img: afterSkills},
		},
	)
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, composed); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s %dx%d", out, composed.Bounds().Dx(), composed.Bounds().Dy())
}

type labeledShot struct {
	label string
	img   image.Image
}

func renderShotWidget(t *testing.T, root widget.Widget, width, height int) image.Image {
	t.Helper()
	if root == nil {
		t.Fatal("nil shot widget")
	}
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	r := offscreen.NewRenderer(width, height, offscreen.WithBackground(rotheme.Default.Colors.PanelBody), offscreen.WithScale(1))
	r.Render(root)
	img := r.Image()
	if img == nil {
		t.Fatal("nil offscreen image")
	}
	return img
}

func composeBeforeAfter(shots []labeledShot) *image.RGBA {
	// Two columns (before/after) and three rows (inventory, hotbar, skills).
	const pad = 16
	const labelH = 22
	cols, rows := 2, 3
	cellW, cellH := 0, 0
	for _, shot := range shots {
		b := shot.img.Bounds()
		if b.Dx() > cellW {
			cellW = b.Dx()
		}
		if b.Dy() > cellH {
			cellH = b.Dy()
		}
	}
	out := image.NewRGBA(image.Rect(0, 0, cols*(cellW+pad)+pad, rows*(cellH+labelH+pad)+pad))
	draw.Draw(out, out.Bounds(), &image.Uniform{C: color.RGBA{R: 24, G: 24, B: 28, A: 255}}, image.Point{}, draw.Src)
	for i, shot := range shots {
		col, row := i%cols, i/cols
		x := pad + col*(cellW+pad)
		y := pad + row*(cellH+labelH+pad) + labelH
		b := shot.img.Bounds()
		dst := image.Rect(x, y, x+b.Dx(), y+b.Dy())
		draw.Draw(out, dst, shot.img, b.Min, draw.Src)
	}
	return out
}
