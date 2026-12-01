package sprites

import (
	"image"
	"math"
	"time"

	"github.com/kivutar/goro/game/scene"
	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/res"
	"github.com/kivutar/goro/session"
)

// PortraitFacingDirection is the idle facing used by the Gear window
// paperdoll and the character HP portrait: the sprite looks at the viewer.
const PortraitFacingDirection = 4

// CharacterBustPortrait composes the player's body, head, and worn headgear
// (the same humanoid layers as the Gear window and the in-world character)
// and frames them as a head-and-shoulders portrait.
//
// Mounted visual jobs keep the mounted body sprite. The bust is framed around
// the rider's head and headgear, so the rider torso stays visible and the
// mount is clipped by the bottom of the frame.
func CharacterBustPortrait(manager *res.Manager, character session.Character, sex byte, admin bool, size int) image.Image {
	return CharacterBustPortraitScaled(manager, character, sex, admin, size, false)
}

// CharacterBustPortraitScaled is CharacterBustPortrait with optional 2x xBR
// upscaling of the composed sprite, matching in-world characters when the
// texture-upscaling setting is on.
func CharacterBustPortraitScaled(manager *res.Manager, character session.Character, sex byte, admin bool, size int, upscale bool) image.Image {
	if manager == nil || size <= 0 {
		return nil
	}
	view, _ := LoadPlayer(manager, character, sex, admin)
	return BustPortraitImageScaled(view, size, upscale)
}

// BustPortraitImage renders a facing idle paperdoll cropped as a
// head-and-shoulders portrait. The first idle frame is used so a cached still
// does not change from animation.
func BustPortraitImage(view *Humanoid, size int) image.Image {
	return BustPortraitImageScaled(view, size, false)
}

// BustPortraitImageScaled is BustPortraitImage with optional 2x xBR upscaling.
func BustPortraitImageScaled(view *Humanoid, size int, upscale bool) image.Image {
	if view == nil || size <= 0 {
		return nil
	}
	state := State{
		ActionFamily:   scene.SpriteActionIdle,
		Direction:      PortraitFacingDirection,
		FixedMotion:    0,
		HasFixedMotion: true,
	}
	billboard, ok := HumanoidBillboard(view, state, time.Time{})
	if !ok || billboard == nil || billboard.Image == nil {
		return nil
	}
	head := humanoidHeadBoundsInBillboard(view, state, billboard)
	if upscale {
		original := billboard
		billboard = UpscaleBillboardStill(billboard)
		sx, sy := BillboardUpscaleFactors(original, billboard)
		head = image.Rect(
			int(float64(head.Min.X)*sx+0.5),
			int(float64(head.Min.Y)*sy+0.5),
			int(float64(head.Max.X)*sx+0.5),
			int(float64(head.Max.Y)*sy+0.5),
		)
	}
	return scene.FitSpriteBust(billboard.Image, billboard.AnchorX, billboard.AnchorY, head, size, scene.BustPortraitInset)
}

func humanoidHeadBoundsInBillboard(view *Humanoid, state State, billboard *scene.Billboard) image.Rectangle {
	if view == nil || view.Body == nil || view.Body.Act == nil || billboard == nil {
		return image.Rectangle{}
	}
	state.Direction = DirectionForCamera(state.Direction, state.CameraYaw)
	actionIndex, bodyAction, ok := ResolveAction(view.Body.Act, state.ActionFamily, state.Direction)
	if !ok || len(bodyAction.Animations) == 0 {
		return image.Rectangle{}
	}
	bodyMotion := BodyMotionForState(bodyAction, state, view.Started, time.Time{})
	headMotion := 0
	if view.head != nil {
		if _, headAction, headOK := ResolveAction(view.head.Act, state.ActionFamily, state.Direction); headOK && len(headAction.Animations) > 0 {
			headMotion = selectHeadMotion(state, bodyMotion, headAction)
		}
	}
	union := humanoidHeadUnionBounds(view, actionIndex/8, actionIndex%8, bodyMotion, headMotion)
	if union.Empty() {
		return image.Rectangle{}
	}
	cropMinX := int(math.Round(humanoidCompositionAnchorX - billboard.AnchorX))
	cropMinY := int(math.Round(humanoidCompositionAnchorY - billboard.AnchorY))
	return union.Sub(image.Pt(cropMinX, cropMinY))
}

func humanoidHeadUnionBounds(view *Humanoid, actionFamily, direction, bodyMotion, headMotion int) image.Rectangle {
	if view == nil || view.Body == nil || view.Body.Act == nil {
		return image.Rectangle{}
	}
	bodyActionIndex := actionFamily*8 + direction
	if bodyActionIndex < 0 || bodyActionIndex >= len(view.Body.Act.Actions) {
		return image.Rectangle{}
	}
	bodyAction := view.Body.Act.Actions[bodyActionIndex]
	if bodyMotion < 0 || bodyMotion >= len(bodyAction.Animations) {
		return image.Rectangle{}
	}
	order := playerRenderLayerOrder(view.imf, bodyActionIndex, bodyMotion)
	headOrder := make([]int, 0, 4)
	for _, layer := range order {
		if layer == humanoidLayerHead || isHeadAccessoryLayer(layer) {
			headOrder = append(headOrder, layer)
		}
	}
	if len(headOrder) == 0 {
		return image.Rectangle{}
	}
	target := render.NewImage(humanoidCompositionWidth, humanoidCompositionHeight)
	drawn := false
	if view.imf != nil {
		drawn = drawPlayerIMFLayers(target, view, bodyActionIndex, bodyMotion, headMotion, headOrder)
	} else {
		drawn = drawFallbackHumanoidLayers(target, view, actionFamily, direction, bodyAction, bodyMotion, headMotion, headOrder)
	}
	if !drawn {
		return image.Rectangle{}
	}
	minX, minY, maxX, maxY, ok := renderImageOpaqueBounds(target)
	if !ok {
		return image.Rectangle{}
	}
	return image.Rect(minX, minY, maxX+1, maxY+1)
}
