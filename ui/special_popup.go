package ui

import (
	"image"
	"time"

	"github.com/kivutar/goro/render"
)

// SpecialPopup is the official-client special popup overlay (ZC_SPECIALPOPUP).
// It shows the promotional image for the given popup id when the texture is
// present, and is otherwise a no-op so a missing asset does not invent text.
type SpecialPopup struct {
	id      int32
	texture *render.Image
	shownAt time.Time
	life    time.Duration
}

func (p *SpecialPopup) Clear() {
	if p == nil {
		return
	}
	p.id = 0
	p.texture = nil
	p.shownAt = time.Time{}
	p.life = 0
}

func (p *SpecialPopup) Show(id int32, texture *render.Image, now time.Time) {
	if p == nil {
		return
	}
	if id == 0 {
		p.Clear()
		return
	}
	if now.IsZero() {
		now = time.Now()
	}
	p.id = id
	p.texture = texture
	p.shownAt = now
	life := time.Duration(specialPopupLifeMS) * time.Millisecond
	if life <= 0 {
		life = 8 * time.Second
	}
	p.life = life
}

func (p *SpecialPopup) ID() int32 {
	if p == nil {
		return 0
	}
	return p.id
}

func (p *SpecialPopup) Visible(now time.Time) bool {
	if p == nil || p.id == 0 || p.shownAt.IsZero() {
		return false
	}
	if now.IsZero() {
		now = time.Now()
	}
	return now.Before(p.shownAt.Add(p.life))
}

func (p *SpecialPopup) Draw(screen *render.Frame, now time.Time) {
	if screen == nil || p == nil || p.texture == nil || !p.Visible(now) {
		return
	}
	bounds := specialPopupBounds(screen.Bounds(), p.texture)
	if bounds.Empty() {
		return
	}
	src := p.texture.Bounds()
	if src.Dx() <= 0 || src.Dy() <= 0 {
		return
	}
	var opts render.DrawImageOptions
	opts.GeoM.Scale(float64(bounds.Dx())/float64(src.Dx()), float64(bounds.Dy())/float64(src.Dy()))
	opts.GeoM.Translate(float64(bounds.Min.X), float64(bounds.Min.Y))
	opts.Filter = render.FilterLinear
	screen.DrawImage(p.texture, &opts)
}

func (p *SpecialPopup) PointerBlocked(screenWidth, screenHeight, x, y int, now time.Time) bool {
	if p == nil || p.texture == nil || !p.Visible(now) {
		return false
	}
	bounds := specialPopupBounds(image.Rect(0, 0, screenWidth, screenHeight), p.texture)
	return image.Pt(x, y).In(bounds)
}

func specialPopupBounds(screen image.Rectangle, texture *render.Image) image.Rectangle {
	if texture == nil {
		return image.Rectangle{}
	}
	img := texture.Bounds()
	w, h := img.Dx(), img.Dy()
	if w <= 0 || h <= 0 {
		return image.Rectangle{}
	}
	maxW := specialPopupMaxWidth
	maxH := specialPopupMaxHeight
	if maxW > screen.Dx()-specialPopupMargin*2 {
		maxW = screen.Dx() - specialPopupMargin*2
	}
	if maxH > screen.Dy()-specialPopupMargin*2 {
		maxH = screen.Dy() - specialPopupMargin*2
	}
	if maxW < 1 || maxH < 1 {
		return image.Rectangle{}
	}
	if w > maxW || h > maxH {
		scale := float64(maxW) / float64(w)
		if s := float64(maxH) / float64(h); s < scale {
			scale = s
		}
		w = int(float64(w) * scale)
		h = int(float64(h) * scale)
		if w < 1 {
			w = 1
		}
		if h < 1 {
			h = 1
		}
	}
	x := screen.Min.X + (screen.Dx()-w)/2
	y := screen.Min.Y + (screen.Dy()-h)/2
	return image.Rect(x, y, x+w, y+h)
}
