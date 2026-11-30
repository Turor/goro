package scene

import (
	"image"
	"math"

	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/res"
)

// Inset kept around the fitted head so the frame does not clip hair or chin.
const headPortraitInset = 2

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
	return FitSpritePortrait(portrait.Image, portrait.AnchorX, portrait.AnchorY, size, headPortraitInset)
}

// FitSpritePortrait scales a composed sprite into a square frame. Horizontal
// placement centres the sprite's ACT origin (anchorX). Vertical placement puts
// that origin as low as possible without cropping the visible pixels, which is
// the classic headshot sit: neck on the lower edge, face fully in frame.
func FitSpritePortrait(src *render.Image, anchorX, anchorY float64, size, inset int) image.Image {
	if src == nil || src.RGBA() == nil || size <= 0 {
		return nil
	}
	if inset < 0 {
		inset = 0
	}
	if inset*2 >= size {
		inset = 0
	}
	bounds := VisibleImageBounds(src)
	if bounds.Empty() {
		bounds = src.Bounds()
	}
	srcW, srcH := float64(bounds.Dx()), float64(bounds.Dy())
	if srcW <= 0 || srcH <= 0 {
		return nil
	}
	avail := float64(size - inset*2)
	if avail <= 0 {
		return nil
	}
	scale := math.Min(avail/srcW, avail/srcH)
	if scale <= 0 || math.IsNaN(scale) || math.IsInf(scale, 0) {
		return nil
	}
	tx, ty := portraitTranslation(bounds, anchorX, anchorY, scale, size, inset)
	img := render.NewImage(size, size)
	var opts render.DrawImageOptions
	opts.GeoM.Scale(scale, scale)
	opts.GeoM.Translate(tx, ty)
	opts.Filter = render.FilterLinear
	img.DrawImage(src, &opts)
	return img.RGBA()
}

func portraitTranslation(visible image.Rectangle, anchorX, anchorY, scale float64, size, inset int) (float64, float64) {
	avail := float64(size - inset*2)
	visMinX := float64(visible.Min.X) * scale
	visMinY := float64(visible.Min.Y) * scale
	visW := float64(visible.Dx()) * scale
	visH := float64(visible.Dy()) * scale
	minTX := float64(inset) - visMinX
	maxTX := float64(inset) + avail - visW - visMinX
	minTY := float64(inset) - visMinY
	maxTY := float64(inset) + avail - visH - visMinY
	// Centre the ACT origin horizontally when the leftover room allows it.
	tx := float64(size)/2 - anchorX*scale
	tx = clampFloat(tx, math.Min(minTX, maxTX), math.Max(minTX, maxTX))
	// Sit the origin (neck) as low as the fitted sprite allows.
	ty := maxTY
	ty = clampFloat(ty, math.Min(minTY, maxTY), math.Max(minTY, maxTY))
	_ = anchorY // typ uses the same origin; vertical room is spent below the neck.
	return tx, ty
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
