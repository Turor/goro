//go:build shots

package game

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gogpu/ui/offscreen"
	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/db"
	"github.com/kivutar/goro/game/actors"
	"github.com/kivutar/goro/game/scene"
	"github.com/kivutar/goro/game/sprites"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/res"
	"github.com/kivutar/goro/session"
	gameui "github.com/kivutar/goro/ui"
	"github.com/kivutar/goro/ui/rotheme"
)

func TestRenderWindowShots(t *testing.T) {
	out := os.Getenv("GORO_SHOT_OUT")
	if out == "" {
		t.Fatal("GORO_SHOT_OUT is required")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	manager := shotResourceManager(t)
	assets := shotAssets{}
	ctx := client.Context{Session: shotSession(), Resources: manager, ScreenW: 1280, ScreenH: 720}

	gear := &gameui.EquipmentWindow{}
	gear.Toggle(ctx)
	gear.Update(ctx, nil, nil, assets)
	gear.Update(ctx, nil, nil, assets)
	gw, gh := gameui.GearWindowOuterSize()
	writeShot(t, filepath.Join(out, "gear-equip.png"), gear.ShotWidget(ctx), gw+48, gh+48)

	gear.ShowGearLeftTab(gameui.GearLeftTabCostume())
	writeShot(t, filepath.Join(out, "gear-costume.png"), gear.ShotWidget(ctx), gw+48, gh+48)

	gear.ShowGearLeftTab(gameui.GearLeftTabEquip())
	gear.ShowGearStatTab(gameui.GearStatTabTrait())
	writeShot(t, filepath.Join(out, "gear-4th.png"), gear.ShotWidget(ctx), gw+48, gh+48)

	styling := &gameui.StylingWindow{}
	styling.Open(ctx, ctx.Session.Selected, ctx.Session.Sex, assets)
	styling.ShotPick(ctx, gameui.StylingTabHairColor(), 4)
	styling.ShotPick(ctx, gameui.StylingTabHeadgear(), 4)
	styling.ShotPick(ctx, gameui.StylingTabHairStyle(), 11)
	sw, sh := gameui.StylingWindowOuterSize()
	writeShot(t, filepath.Join(out, "styling-shop.png"), styling.ShotWidget(ctx), sw+48, sh+48)

	writeAchievementShots(t, out, ctx, manager)

	hud := &gameui.CharacterWindow{}
	hud.Update(ctx, assets)
	hud.Update(ctx, assets)
	menu := &gameui.BasicMenu{}
	menu.FollowCharacterWindow(ctx, hud)
	menu.Update(ctx, gameui.BasicMenuCallbacks{})
	menu.SetCollapsed(true)
	menu.FollowCharacterWindow(ctx, hud)
	_, toggleH := gameui.BasicMenuOuterSize(true)
	writeShot(t, filepath.Join(out, "hud-expanded.png"), composeHUD(hud, menu, ctx), gameui.CharacterWindowWidth()+48, hud.ShotHeight()+gameui.BasicMenuFollowGapSize()+toggleH+48)

	menu.SetCollapsed(false)
	menu.FollowCharacterWindow(ctx, hud)
	_, menuH := gameui.BasicMenuOuterSize(false)
	writeShot(t, filepath.Join(out, "hud-menu.png"), composeHUD(hud, menu, ctx), gameui.CharacterWindowWidth()+48, hud.ShotHeight()+gameui.BasicMenuFollowGapSize()+menuH+48)

	hud.SetCompact(true)
	menu.SetCollapsed(true)
	menu.FollowCharacterWindow(ctx, hud)
	writeShot(t, filepath.Join(out, "hud-compact.png"), composeHUD(hud, menu, ctx), gameui.CharacterWindowWidth()+48, hud.ShotHeight()+gameui.BasicMenuFollowGapSize()+toggleH+48)
}

func composeHUD(hud *gameui.CharacterWindow, menu *gameui.BasicMenu, ctx client.Context) widget.Widget {
	return primitives.Box(hud.ShotWidget(ctx), menu.ShotWidget()).
		Gap(float32(gameui.BasicMenuFollowGapSize())).
		CrossAlign(primitives.CrossAxisStretch)
}

func shotResourceManager(t *testing.T) *res.Manager {
	t.Helper()
	root := os.Getenv("GORO_DATA_DIR")
	if root == "" {
		t.Fatal("GORO_DATA_DIR is required so shots load real item icons and portraits")
	}
	manager, err := res.NewManager(root)
	if err != nil {
		t.Fatal(err)
	}
	return manager
}

type shotAssets struct{}

func (shotAssets) DrawInventoryItemIcon(*render.Frame, *res.Manager, session.InventoryItem, int, int) {
}

func (shotAssets) DrawSkillIcon(*render.Frame, *res.Manager, session.Skill, int, int, int) {
}

func (shotAssets) SkillIconImage(*res.Manager, session.Skill) image.Image { return nil }

func (shotAssets) ItemInfoIllustrationImage(*res.Manager, session.InventoryItem, int, int) image.Image {
	return nil
}

func (shotAssets) EquipmentPreviewImage(ctx client.Context, width, height int) image.Image {
	return shotPlayerPreview(ctx, width, height)
}

func (shotAssets) EquipmentPreviewImageForCharacter(ctx client.Context, character session.Character, sex byte, width, height int) image.Image {
	return shotCharacterPreview(ctx, character, sex, width, height)
}

func (shotAssets) CharacterPortraitImage(ctx client.Context, width, height int) image.Image {
	if ctx.Resources == nil || ctx.Session == nil || width <= 0 || height <= 0 {
		return nil
	}
	size := width
	if height < size {
		size = height
	}
	character := actors.LocalPlayerVisualCharacter(ctx)
	upscale := false
	if ctx.Runtime != nil {
		upscale = ctx.Runtime.TextureUpscaling()
	} else {
		upscale = ctx.Config.Render.TextureUpscaling
	}
	return sprites.CharacterBustPortraitScaled(ctx.Resources, character, ctx.Session.Sex, actors.LocalPlayerIsAdmin(ctx), size, upscale)
}

func shotPlayerPreview(ctx client.Context, width, height int) image.Image {
	if ctx.Session == nil {
		return nil
	}
	return shotCharacterPreview(ctx, ctx.Session.Selected, ctx.Session.Sex, width, height)
}

func shotCharacterPreview(ctx client.Context, character session.Character, sex byte, width, height int) image.Image {
	if ctx.Resources == nil || width <= 0 || height <= 0 {
		return nil
	}
	view, _ := sprites.LoadPlayer(ctx.Resources, character, sex, false)
	if view == nil {
		return nil
	}
	billboard, ok := sprites.HumanoidBillboard(view, sprites.State{ActionFamily: scene.SpriteActionIdle, Direction: 4}, time.Now())
	if !ok || billboard == nil || billboard.Image == nil {
		return nil
	}
	upscale := ctx.Config.Render.TextureUpscaling
	if ctx.Runtime != nil {
		upscale = ctx.Runtime.TextureUpscaling()
	}
	if upscale {
		billboard = sprites.UpscaleBillboardStill(billboard)
	}
	img := render.NewImage(width, height)
	drawShotBillboard(img, billboard, width, height)
	return img.RGBA()
}

func drawShotBillboard(screen *render.Image, billboard *scene.Billboard, width, height int) {
	if screen == nil || billboard == nil || billboard.Image == nil {
		return
	}
	bounds := scene.VisibleImageBounds(billboard.Image)
	if bounds.Empty() {
		return
	}
	srcW, srcH := float64(bounds.Dx()), float64(bounds.Dy())
	if srcW <= 0 || srcH <= 0 {
		return
	}
	scale := float64(width-4) / srcW
	if v := float64(height-4) / srcH; v < scale {
		scale = v
	}
	if scale > 1.6 { // theme:ok preview scale cap, same as the live paperdoll
		scale = 1.6
	}
	if scale <= 0 {
		return
	}
	dstW, dstH := srcW*scale, srcH*scale
	dstX := (float64(width) - dstW) / 2
	dstY := (float64(height) - dstH) / 2
	vertices := []render.Vertex{
		{DstX: float32(dstX), DstY: float32(dstY), SrcX: float32(bounds.Min.X), SrcY: float32(bounds.Min.Y), ColorR: 1, ColorG: 1, ColorB: 1, ColorA: 1},
		{DstX: float32(dstX + dstW), DstY: float32(dstY), SrcX: float32(bounds.Max.X), SrcY: float32(bounds.Min.Y), ColorR: 1, ColorG: 1, ColorB: 1, ColorA: 1},
		{DstX: float32(dstX), DstY: float32(dstY + dstH), SrcX: float32(bounds.Min.X), SrcY: float32(bounds.Max.Y), ColorR: 1, ColorG: 1, ColorB: 1, ColorA: 1},
		{DstX: float32(dstX + dstW), DstY: float32(dstY + dstH), SrcX: float32(bounds.Max.X), SrcY: float32(bounds.Max.Y), ColorR: 1, ColorG: 1, ColorB: 1, ColorA: 1},
	}
	screen.DrawTrianglesOwned(vertices, scene.QuadIndices012213, billboard.Image, &render.DrawTrianglesOptions{Filter: scene.SpriteDrawFilter(), Address: render.AddressClampToZero})
}

func writeShot(t *testing.T, path string, root widget.Widget, width, height int) {
	t.Helper()
	bg := widget.Color{R: 0.18, G: 0.19, B: 0.22, A: 1}
	_ = rotheme.Default
	r := offscreen.NewRenderer(width, height, offscreen.WithBackground(bg), offscreen.WithScale(1))
	r.Render(root)
	img := r.Image()
	if img == nil {
		t.Fatalf("nil image for %s", path)
	}
	if err := writePNG(path, img); err != nil {
		t.Fatal(err)
	}
	if nearlyBlank(img) {
		t.Fatalf("shot %s looks blank", path)
	}
	t.Logf("wrote %s %dx%d", path, img.Bounds().Dx(), img.Bounds().Dy())
}

func writePNG(path string, img *image.RGBA) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}

func nearlyBlank(img *image.RGBA) bool {
	b := img.Bounds()
	if b.Dx() < 40 || b.Dy() < 40 {
		return true
	}
	var colored int
	step := 4
	for y := b.Min.Y; y < b.Max.Y; y += step {
		for x := b.Min.X; x < b.Max.X; x += step {
			c := img.RGBAAt(x, y)
			if !flat(c) {
				colored++
			}
		}
	}
	return colored < 30
}

func flat(c color.RGBA) bool {
	if c.A < 16 {
		return true
	}
	return absu(c.R, 40) < 18 && absu(c.G, 42) < 18 && absu(c.B, 48) < 18
}

func absu(a, b uint8) int {
	d := int(a) - int(b)
	if d < 0 {
		return -d
	}
	return d
}

func shotSession() *session.Session {
	equip := func(index uint16, id uint32, loc uint32) session.InventoryItem {
		return session.InventoryItem{
			Index: index, ItemID: id, Type: db.ItemTypeArmor,
			Location: loc, WearLocation: loc, Identified: true,
			Amount: 1, Equip: true, Equipped: true,
		}
	}
	return &session.Session{
		Sex: 1,
		Selected: session.Character{
			ID: 2000102, Name: "Kgap02", Job: 4004,
			Level: 48, JobLevel: 27, Hair: 1,
			HP: 2400, MaxHP: 9800, SP: 180, MaxSP: 720,
		},
		Vitals: session.Vitals{HP: 2400, MaxHP: 9800, SP: 180, MaxSP: 720, AP: 40, MaxAP: 200},
		Progress: session.Progress{
			BaseLevel: 48, JobLevel: 27,
			BaseExp: 6320, NextBaseExp: 10000,
			JobExp: 2100, NextJobExp: 8000,
		},
		Inventory: session.Inventory{
			Zeny: 1250000, Weight: 4200, MaxWeight: 8000,
			Items: []session.InventoryItem{
				equip(1, 2220, db.EquipHeadTop),
				equip(2, 2209, db.EquipHeadMid),
				equip(3, 2211, db.EquipHeadBottom),
				equip(4, 2304, db.EquipArmor),
				{Index: 5, ItemID: 1207, Type: db.ItemTypeWeapon, Location: db.EquipWeapon, WearLocation: db.EquipWeapon, Identified: true, Amount: 1, Equip: true, Equipped: true},
				equip(6, 2104, db.EquipShield),
				equip(7, 2504, db.EquipGarment),
				equip(8, 2404, db.EquipShoes),
				equip(9, 2607, db.EquipAccessory1),
				equip(10, 2608, db.EquipAccessory2),
				{Index: 11, ItemID: 1750, Type: db.ItemTypeAmmo, Location: db.EquipAmmo, WearLocation: db.EquipAmmo, Identified: true, Amount: 500, Equip: true, Equipped: true},
				equip(12, 19600, db.EquipCostumeHeadTop),
				equip(13, 19601, db.EquipCostumeHeadMid),
				equip(14, 19602, db.EquipCostumeHeadBottom),
				equip(15, 20500, db.EquipCostumeRobe),
				equip(16, 24250, db.EquipShadowWeapon),
				equip(17, 24251, db.EquipShadowArmor),
				equip(18, 24252, db.EquipShadowShield),
				equip(19, 24253, db.EquipShadowShoes),
				equip(20, 24254, db.EquipShadowLeftAccessory),
				equip(21, 24255, db.EquipShadowRightAccessory),
			},
		},
		Stats: session.Stats{
			Points: 12, TraitPoints: 8,
			Str: 80, Agi: 40, Vit: 55, Int: 30, Dex: 72, Luk: 20,
			StrBonus: 8, AgiBonus: 2, VitBonus: 5, IntBonus: 0, DexBonus: 11, LukBonus: 3,
			StrCost: 17, AgiCost: 5, VitCost: 7, IntCost: 4, DexCost: 16, LukCost: 3,
			Pow: 40, Sta: 22, Wis: 18, Spl: 15, Con: 28, Crt: 12,
			PowBonus: 4, StaBonus: 1, WisBonus: 0, SplBonus: 2, ConBonus: 3, CrtBonus: 1,
			PowCost: 6, StaCost: 3, WisCost: 3, SplCost: 2, ConCost: 4, CrtCost: 2,
			Attack: 180, AttackBonus: 45, MatkMin: 40, MatkMax: 90,
			Defense: 80, DefenseBonus: 20, MDefense: 30, MDefenseBonus: 8,
			Hit: 210, Flee: 95, FleeBonus: 12, Critical: 18,
			ASPD: 640, ASPDBonus: 0,
			PAtk: 14, SMatk: 9, Res: 22, MRes: 11, HPlus: 7, CRate: 3,
		},
	}
}

func writeAchievementShots(t *testing.T, out string, ctx client.Context, manager *res.Manager) {
	t.Helper()
	ids := manager.AchievementIDs()
	if len(ids) == 0 {
		t.Fatal("GORO_DATA_DIR has no System/achievement table")
	}
	var major1 []uint32
	for _, id := range ids {
		if info, ok := manager.AchievementInfo(id); ok && info.Major == 1 {
			major1 = append(major1, id)
		}
	}
	list := network.AchievementList{Total: 12, Points: 260, Rank: 2, RankPoints: 60, NextPoints: 100}
	var claim uint32
	for i, id := range major1 {
		if i >= 8 {
			break
		}
		a := network.Achievement{ID: id, Completed: i < 5, CompletedAt: uint32(1795000000 + i*86400), Rewarded: i < 2}
		if info, ok := manager.AchievementInfo(id); ok && claim == 0 && a.Completed && !a.Rewarded && !info.Reward.Empty() {
			claim = id
		}
		list.Items = append(list.Items, a)
	}
	if claim == 0 && len(major1) > 0 {
		claim = major1[0]
	}
	w := &gameui.AchievementWindow{}
	w.Open(ctx)
	w.SetList(ctx, list)
	aw, ah := gameui.AchievementWindowOuterSize()
	writeShot(t, filepath.Join(out, "achieve-summary.png"), w.ShotWidget(ctx), aw+48, ah+48)
	w.ShotSelect(1, claim)
	writeShot(t, filepath.Join(out, "achieve-list.png"), w.ShotWidget(ctx), aw+48, ah+48)
}
