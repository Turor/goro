package scene

import (
	"image"
	"math"

	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/res"
)

// Inset kept around the fitted head so the frame does not clip hair or chin.
const headPortraitInset = 2

// BustPortraitInset is the padding around a head-and-shoulders paperdoll
// portrait so tall headgear is not clipped at the top of the frame.
const BustPortraitInset = 2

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

// FitSpriteBust scales a composed body-and-head sprite into a square
// head-and-shoulders frame. Head and headgear (head bounds) are scaled to fit
// fully inside the frame with inset and aligned to the top. The torso is drawn
// below them and clipped by the bottom edge of the frame.
func FitSpriteBust(src *render.Image, anchorX, anchorY float64, head image.Rectangle, size, inset int) image.Image {
	if src == nil || src.RGBA() == nil || size <= 0 {
		return nil
	}
	if inset < 0 {
		inset = 0
	}
	if inset*2 >= size {
		inset = 0
	}
	visible := VisibleImageBounds(src)
	if visible.Empty() {
		visible = src.Bounds()
	}
	if visible.Empty() {
		return nil
	}
	if head.Empty() {
		head = estimateBustHeadBounds(visible, anchorY)
	} else {
		head = head.Intersect(image.Rect(visible.Min.X, visible.Min.Y, visible.Max.X, visible.Max.Y))
		if head.Empty() {
			head = estimateBustHeadBounds(visible, anchorY)
		}
	}
	headW, headH := float64(head.Dx()), float64(head.Dy())
	if headW <= 0 || headH <= 0 {
		return nil
	}
	avail := float64(size - inset*2)
	if avail <= 0 {
		return nil
	}
	// A little horizontal slack so shoulders near the head are not clipped as
	// tightly as the hat. Do not expand to the full sprite width: a mount body
	// is much wider than the rider and would shrink the face.
	neededW := headW * 1.2
	if visW := float64(visible.Dx()); visW > 0 && neededW > visW {
		neededW = visW
	}
	scale := math.Min(avail/neededW, avail/headH)
	if scale <= 0 || math.IsNaN(scale) || math.IsInf(scale, 0) {
		return nil
	}
	headMinX := float64(head.Min.X) * scale
	scaledHeadW := headW * scale
	minTX := float64(inset) - headMinX
	maxTX := float64(inset) + avail - scaledHeadW - headMinX
	// Centre the ACT origin (body midline) horizontally when the leftover room allows it.
	tx := float64(size)/2 - anchorX*scale
	tx = clampFloat(tx, math.Min(minTX, maxTX), math.Max(minTX, maxTX))
	// Sit the top of the head/headgear at the top inset so the torso hangs off the bottom.
	ty := float64(inset) - float64(head.Min.Y)*scale
	img := render.NewImage(size, size)
	var opts render.DrawImageOptions
	opts.GeoM.Scale(scale, scale)
	opts.GeoM.Translate(tx, ty)
	opts.Filter = render.FilterLinear
	img.DrawImage(src, &opts)
	return img.RGBA()
}

func estimateBustHeadBounds(visible image.Rectangle, anchorY float64) image.Rectangle {
	top := float64(visible.Min.Y)
	feet := anchorY
	if feet <= top {
		feet = float64(visible.Max.Y)
	}
	span := feet - top
	headH := math.Max(16, span*0.42)
	bottom := top + headH
	if bottom > float64(visible.Max.Y) {
		bottom = float64(visible.Max.Y)
	}
	return image.Rect(visible.Min.X, visible.Min.Y, visible.Max.X, int(math.Ceil(bottom)))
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
