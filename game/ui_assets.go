package game

import (
	"errors"
	"fmt"
	"image"
	"math"
	"strings"
	"time"

	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/game/actors"
	"github.com/kivutar/goro/game/scene"
	"github.com/kivutar/goro/game/skills"
	"github.com/kivutar/goro/game/sprites"
	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/res"
	"github.com/kivutar/goro/session"
	gameui "github.com/kivutar/goro/ui"
	worldstate "github.com/kivutar/goro/world"
)

type previewRenderTarget interface {
	DrawImage(*render.Image, *render.DrawImageOptions)
	DrawTrianglesOwned([]render.Vertex, []uint16, *render.Image, *render.DrawTrianglesOptions)
}

func (m *WorldMode) DrawInventoryItemIcon(screen *render.Frame, manager *res.Manager, item session.InventoryItem, x, y int) {
	m.drawInventoryItemIcon(screen, manager, item, x, y)
}

func (m *WorldMode) DrawSkillIcon(screen *render.Frame, manager *res.Manager, skill session.Skill, x, y, size int) {
	m.drawSkillIcon(screen, manager, skill, x, y, size)
}

func (m *WorldMode) SkillIconImage(manager *res.Manager, skill session.Skill) image.Image {
	if manager == nil || skill.ID == 0 {
		return nil
	}
	resourceName, ok := manager.SkillResourceName(int(skill.ID))
	if !ok {
		resourceName = strings.ToUpper(strings.ReplaceAll(skills.SkillLabel(skill), " ", "_"))
	}
	key := fmt.Sprintf("__skill_icon_image_%d_%s_%t", skill.ID, resourceName, manager.IconUpscaling())
	if m.imageCache == nil {
		m.imageCache = make(map[string]image.Image)
	}
	if m.imageMiss == nil {
		m.imageMiss = make(map[string]struct{})
	}
	if img := m.imageCache[key]; img != nil {
		return img
	}
	img, _, err := res.LoadTextureExactWithin(manager, res.SkillIconTextureCandidates(resourceName, int(skill.ID)), scene.FrameRemoteBudget)
	if errors.Is(err, res.ErrRemotePending) {
		return nil
	}
	if err != nil {
		return nil
	}
	if res.IsMissingCheckerboard(img) {
		m.imageMiss[key] = struct{}{}
	} else {
		img = gameui.ApplyIconUpscaling(manager, img)
	}
	m.imageCache[key] = img
	return img
}

// drawItemInfoIllustration draws the item's artwork into the info pane. A card
// shows its own illustration (cardbmp); every card shares one collection
// picture, so that is only the fallback. It reports false while a remote read
// is still pending, so the caller can try again on a later frame.
func (m *WorldMode) drawItemInfoIllustration(screen previewRenderTarget, manager *res.Manager, item session.InventoryItem, x, y, width, height int) bool {
	if screen == nil || width <= 0 || height <= 0 {
		return true
	}
	if art, done := m.CardIllustrationTexture(manager, item.ItemID, width, height); art != nil {
		var opts render.DrawImageOptions
		opts.GeoM.Translate(float64(x), float64(y))
		opts.Filter = render.FilterNearest
		screen.DrawImage(art, &opts)
		return true
	} else if !done {
		return false
	}
	image := m.itemCollectionTexture(manager, item.ItemID, item.Identified)
	if image == nil {
		return manager == nil || item.ItemID == 0 || !m.itemCollectionPending(manager, item)
	}
	bounds := image.Bounds()
	srcW, srcH := float64(bounds.Dx()), float64(bounds.Dy())
	if srcW > 0 && srcH > 0 {
		scale := math.Min(float64(width)/srcW, float64(height)/srcH)
		dstW, dstH := srcW*scale, srcH*scale
		var opts render.DrawImageOptions
		opts.GeoM.Scale(scale, scale)
		opts.GeoM.Translate(float64(x)+(float64(width)-dstW)/2, float64(y)+(float64(height)-dstH)/2)
		opts.Filter = scene.SpriteDrawFilter()
		screen.DrawImage(image, &opts)
	}
	return true
}

// itemCollectionPending reports whether the collection picture is still being
// read (a remote read in flight) rather than resolved as present or missing.
func (m *WorldMode) itemCollectionPending(manager *res.Manager, item session.InventoryItem) bool {
	resourceName, ok := manager.ItemResourceName(int(item.ItemID), item.Identified)
	if !ok {
		return false
	}
	_, loaded := m.mapScene.Textures[fmt.Sprintf("__item_collection_%t_%s", item.Identified, resourceName)]
	return !loaded
}

// ItemInfoIllustrationImage is the info pane picture. It is composed once per
// item and size, and is nil while a remote read is pending.
func (m *WorldMode) ItemInfoIllustrationImage(manager *res.Manager, item session.InventoryItem, width, height int) image.Image {
	if width <= 0 || height <= 0 {
		return nil
	}
	key := fmt.Sprintf("__item_info_illustration_%d_%t_%dx%d", item.ItemID, item.Identified, width, height)
	if img := m.imageCache[key]; img != nil {
		return img
	}
	img := render.NewImage(width, height)
	if !m.drawItemInfoIllustration(img, manager, item, 0, 0, width, height) {
		return nil
	}
	if m.imageCache == nil {
		m.imageCache = make(map[string]image.Image)
	}
	m.imageCache[key] = img.RGBA()
	return img.RGBA()
}

// CardIllustrationTexture is a card's own illustration fitted into width x
// height, resampled once with a filter and cached. done is false while a
// remote read is pending; done with a nil image means the item has no
// illustration of its own, and the caller keeps the shared card picture.
func (m *WorldMode) CardIllustrationTexture(manager *res.Manager, itemID uint32, width, height int) (*render.Image, bool) {
	if manager == nil || itemID == 0 || width <= 0 || height <= 0 {
		return nil, true
	}
	resource, ok := manager.ItemCardIllustrationName(int(itemID))
	if !ok {
		return nil, true
	}
	key := fmt.Sprintf("__card_illustration_%dx%d_%s", width, height, resource)
	if texture, ok := m.mapScene.Textures[key]; ok {
		return texture, true
	}
	sourceKey := "__card_illustration_" + resource
	if _, miss := m.mapScene.TextureMiss[sourceKey]; miss {
		return nil, true
	}
	source := m.loadSceneTextureWithin(sourceKey, manager, res.CardIllustrationTextureCandidates(resource), false, true)
	if source == nil {
		return nil, false
	}
	if _, miss := m.mapScene.TextureMiss[sourceKey]; miss {
		return nil, true
	}
	texture := render.NewImageFromImage(res.FitImage(source.RGBA(), width, height))
	m.mapScene.Textures[key] = texture
	return texture, true
}

func (m *WorldMode) drawEquipmentPreview(screen previewRenderTarget, ctx client.Context, x, y, width, height int) {
	if screen == nil || width <= 0 || height <= 0 {
		return
	}
	view := m.actorSystem.PlayerView
	if view == nil && ctx.Resources != nil && ctx.Session != nil {
		loaded, _ := sprites.LoadPlayer(ctx.Resources, actors.LocalPlayerVisualCharacter(ctx), ctx.Session.Sex, actors.LocalPlayerIsAdmin(ctx))
		view = loaded
		if loaded != nil {
			m.actorSystem.PlayerView = loaded
		}
	}
	m.drawHumanoidPreview(screen, view, x, y, width, height, textureUpscalingEnabled(ctx))
}

func (m *WorldMode) drawEquipmentPreviewForCharacter(screen previewRenderTarget, ctx client.Context, character session.Character, sex byte, x, y, width, height int) {
	if screen == nil || width <= 0 || height <= 0 || ctx.Resources == nil {
		return
	}
	view, _ := sprites.LoadPlayer(ctx.Resources, character, sex, false)
	m.drawHumanoidPreview(screen, view, x, y, width, height, textureUpscalingEnabled(ctx))
}

func (m *WorldMode) drawHumanoidPreview(screen previewRenderTarget, view *sprites.Humanoid, x, y, width, height int, upscale bool) {
	state := sprites.State{
		ActionFamily: scene.SpriteActionIdle,
		Direction:    4,
	}
	billboard, ok := sprites.HumanoidBillboard(view, state, time.Now())
	if !ok || billboard == nil || billboard.Image == nil {
		return
	}
	if upscale {
		billboard = sprites.UpscaleBillboardStill(billboard)
	}
	drawBillboardPreview(screen, billboard, x, y, width, height)
}

func drawBillboardPreview(screen previewRenderTarget, billboard *scene.Billboard, x, y, width, height int) {
	if screen == nil || billboard == nil || billboard.Image == nil || width <= 0 || height <= 0 {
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
	scale := math.Min(float64(width-4)/srcW, float64(height-4)/srcH)
	scale = math.Min(scale, 1.6)
	if scale <= 0 || math.IsNaN(scale) || math.IsInf(scale, 0) {
		scale = 1
	}
	dstW, dstH := srcW*scale, srcH*scale
	dstX := float64(x) + (float64(width)-dstW)/2
	dstY := float64(y) + (float64(height)-dstH)/2
	vertices := []render.Vertex{
		{DstX: float32(dstX), DstY: float32(dstY), SrcX: float32(bounds.Min.X), SrcY: float32(bounds.Min.Y), ColorR: 1, ColorG: 1, ColorB: 1, ColorA: 1},
		{DstX: float32(dstX + dstW), DstY: float32(dstY), SrcX: float32(bounds.Max.X), SrcY: float32(bounds.Min.Y), ColorR: 1, ColorG: 1, ColorB: 1, ColorA: 1},
		{DstX: float32(dstX), DstY: float32(dstY + dstH), SrcX: float32(bounds.Min.X), SrcY: float32(bounds.Max.Y), ColorR: 1, ColorG: 1, ColorB: 1, ColorA: 1},
		{DstX: float32(dstX + dstW), DstY: float32(dstY + dstH), SrcX: float32(bounds.Max.X), SrcY: float32(bounds.Max.Y), ColorR: 1, ColorG: 1, ColorB: 1, ColorA: 1},
	}
	screen.DrawTrianglesOwned(vertices, scene.QuadIndices012213, billboard.Image, &render.DrawTrianglesOptions{Filter: scene.SpriteDrawFilter(), Address: render.AddressClampToZero})
}

func (m *WorldMode) monsterInfoPreviewImage(ctx client.Context, class uint16, width, height int) image.Image {
	if width <= 0 || height <= 0 || ctx.Resources == nil {
		return nil
	}
	key := fmt.Sprintf("__monster_info_preview_%d_%dx%d", class, width, height)
	if m.imageCache == nil {
		m.imageCache = make(map[string]image.Image)
	}
	if cached := m.imageCache[key]; cached != nil {
		return cached
	}
	actor := worldstate.Actor{
		Job:           int16(class),
		HasObjectType: true,
		ObjectType:    scene.ActorObjectTypeMob,
	}
	view := m.actors().NonPCSpriteView(ctx, actor)
	state := sprites.State{
		ActionFamily:   scene.SpriteActionIdle,
		Direction:      4,
		FixedMotion:    0,
		HasFixedMotion: true,
	}
	billboard, ok := sprites.BillboardForState(view, state, time.Now())
	if !ok {
		return nil
	}
	target := render.NewImage(width, height)
	drawBillboardPreview(target, billboard, 0, 0, width, height)
	preview := target.RGBA()
	m.imageCache[key] = preview
	return preview
}

func (m *WorldMode) EquipmentPreviewImage(ctx client.Context, width, height int) image.Image {
	if width <= 0 || height <= 0 {
		return nil
	}
	img := render.NewImage(width, height)
	m.drawEquipmentPreview(img, ctx, 0, 0, width, height)
	return img.RGBA()
}

func (m *WorldMode) EquipmentPreviewImageForCharacter(ctx client.Context, character session.Character, sex byte, width, height int) image.Image {
	if width <= 0 || height <= 0 {
		return nil
	}
	img := render.NewImage(width, height)
	m.drawEquipmentPreviewForCharacter(img, ctx, character, sex, 0, 0, width, height)
	return img.RGBA()
}

func textureUpscalingEnabled(ctx client.Context) bool {
	if ctx.Runtime != nil {
		return ctx.Runtime.TextureUpscaling()
	}
	return ctx.Config.Render.TextureUpscaling
}

func (m *WorldMode) CharacterPortraitImage(ctx client.Context, width, height int) image.Image {
	if ctx.Resources == nil || ctx.Session == nil || width <= 0 || height <= 0 {
		return nil
	}
	size := width
	if height < size {
		size = height
	}
	character := actors.LocalPlayerVisualCharacter(ctx)
	admin := actors.LocalPlayerIsAdmin(ctx)
	upscale := textureUpscalingEnabled(ctx)
	key := characterBustCacheKey(ctx.Resources, character, ctx.Session.Sex, admin, size, upscale)
	if m.imageCache == nil {
		m.imageCache = make(map[string]image.Image)
	}
	if cached := m.imageCache[key]; cached != nil {
		return cached
	}
	preview := sprites.CharacterBustPortraitScaled(ctx.Resources, character, ctx.Session.Sex, admin, size, upscale)
	if preview != nil {
		m.imageCache[key] = preview
	}
	return preview
}

func characterBustCacheKey(manager *res.Manager, character session.Character, sex byte, admin bool, size int, upscale bool) string {
	palette := int(character.HeadPal)
	if palette == 0 {
		palette = int(character.HairColor)
	}
	return fmt.Sprintf("__char_bust_%p_%d_%d_%d_%t_%d_%d_%d_%d_%d_%d_%d_%d_%t",
		manager,
		character.Job,
		character.Hair,
		sex,
		admin,
		character.BodyPal,
		palette,
		character.Weapon,
		character.Shield,
		character.HeadTop,
		character.HeadMid,
		character.HeadLow,
		size,
		upscale,
	)
}
