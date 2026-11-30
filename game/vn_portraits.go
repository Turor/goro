package game

import (
	"fmt"
	"image"
	"time"

	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/game/actors"
	"github.com/kivutar/goro/game/scene"
	"github.com/kivutar/goro/game/sprites"
	"github.com/kivutar/goro/render"
	worldstate "github.com/kivutar/goro/world"
)

// VNPlayerPortrait is the composed body and head the visual-novel dialog
// draws on the left. The window loads it on a later frame so opening the
// dialog does not block on sprite I/O.
func (m *WorldMode) VNPlayerPortrait(ctx client.Context, width, height, direction int) image.Image {
	if width <= 0 || height <= 0 {
		return nil
	}
	img := render.NewImage(width, height)
	view := m.actorSystem.PlayerView
	if view == nil && ctx.Resources != nil && ctx.Session != nil {
		loaded, _ := sprites.LoadPlayer(ctx.Resources, actors.LocalPlayerVisualCharacter(ctx), ctx.Session.Sex, actors.LocalPlayerIsAdmin(ctx))
		view = loaded
		if loaded != nil {
			m.actorSystem.PlayerView = loaded
		}
	}
	drawVNHumanoidPreview(img, view, 0, 0, width, height, direction)
	return img.RGBA()
}

// VNActorPortrait is the idle sprite the visual-novel dialog draws on the
// right when no server cut-in is showing.
func (m *WorldMode) VNActorPortrait(ctx client.Context, actor worldstate.Actor, width, height, direction int) image.Image {
	if width <= 0 || height <= 0 || ctx.Resources == nil {
		return nil
	}
	if direction < 0 || direction > 7 {
		direction = 4
	}
	key := fmt.Sprintf("__vn_actor_%d_%d_%d_%dx%d_%d", actor.ID, actor.Job, actor.ObjectType, width, height, direction)
	if m.imageCache == nil {
		m.imageCache = make(map[string]image.Image)
	}
	if cached := m.imageCache[key]; cached != nil {
		return cached
	}
	target := render.NewImage(width, height)
	view := m.actors().NonPCSpriteView(ctx, actor)
	drawVNSpritePreview(target, view, 0, 0, width, height, direction)
	preview := target.RGBA()
	m.imageCache[key] = preview
	return preview
}

func drawVNHumanoidPreview(screen previewRenderTarget, view *sprites.Humanoid, x, y, width, height, direction int) {
	if view == nil || screen == nil || width <= 0 || height <= 0 {
		return
	}
	if direction < 0 || direction > 7 {
		direction = 4
	}
	state := sprites.State{
		ActionFamily: scene.SpriteActionIdle,
		Direction:    direction,
	}
	billboard, ok := sprites.HumanoidBillboard(view, state, time.Now())
	if !ok || billboard == nil || billboard.Image == nil {
		return
	}
	drawBillboardPreview(screen, billboard, x, y, width, height)
}

func drawVNSpritePreview(screen previewRenderTarget, view *scene.SpriteView, x, y, width, height, direction int) {
	if view == nil || screen == nil || width <= 0 || height <= 0 {
		return
	}
	if direction < 0 || direction > 7 {
		direction = 4
	}
	state := sprites.State{
		ActionFamily:   scene.SpriteActionIdle,
		Direction:      direction,
		FixedMotion:    0,
		HasFixedMotion: true,
	}
	billboard, ok := sprites.BillboardForState(view, state, time.Now())
	if !ok || billboard == nil {
		return
	}
	drawBillboardPreview(screen, billboard, x, y, width, height)
}
