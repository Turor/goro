package scene

import (
	"image"
	"math"

	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/res"
)

// HeadPortraitImage composes the player's head sprite into a square portrait.
// Paths come from the exact job/head/sex/palette candidate lists, not a suffix walk.
func HeadPortraitImage(manager *res.Manager, job, head int, sex byte, palette, size int) image.Image {
	if manager == nil || size <= 0 {
		return nil
	}
	view, _ := LoadSpriteView(manager,
		res.PlayerHeadResourceCandidates(job, head, sex, "act"),
		res.PlayerHeadResourceCandidates(job, head, sex, "spr"),
		res.PlayerHeadPaletteResourceCandidates(job, head, sex, palette, "pal"),
		"character portrait")
	if view == nil || view.Act == nil || len(view.Act.Actions) == 0 || len(view.Act.Actions[0].Animations) == 0 {
		return nil
	}
	portrait, ok := ComposeSingleSpriteBillboard(view, view.Act.Actions[0].Animations[0])
	if !ok || portrait == nil || portrait.Image == nil {
		return nil
	}
	bounds := VisibleImageBounds(portrait.Image)
	if bounds.Empty() {
		bounds = portrait.Image.Bounds()
	}
	srcW, srcH := float64(bounds.Dx()), float64(bounds.Dy())
	if srcW <= 0 || srcH <= 0 {
		return nil
	}
	scale := math.Min(float64(size)/srcW, float64(size)/srcH)
	if scale <= 0 || math.IsNaN(scale) || math.IsInf(scale, 0) {
		return nil
	}
	img := render.NewImage(size, size)
	var opts render.DrawImageOptions
	opts.GeoM.Scale(scale, scale)
	opts.GeoM.Translate((float64(size)-srcW*scale)/2, (float64(size)-srcH*scale)/2)
	opts.Filter = render.FilterLinear
	img.DrawImage(portrait.Image, &opts)
	return img.RGBA()
}
