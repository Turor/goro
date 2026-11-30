package ui

import (
	"image/color"

	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/res"
	"github.com/kivutar/goro/session"
)

// CardIllustrationSource loads a card's own illustration (cardbmp) fitted into
// width x height. done is false while a remote read is pending; done with a
// nil image means the card has none, and the bag keeps the shared card icon.
type CardIllustrationSource interface {
	CardIllustrationTexture(manager *res.Manager, itemID uint32, width, height int) (*render.Image, bool)
}

// cardHoverSplash is the card illustration shown beside the pointer while it
// rests on a card in the bag. Every card item uses one shared icon, so this is
// how a player tells cards apart at a glance. It is armed in the pointer
// handler with only a table lookup; the image is loaded on the next update,
// so a fast sweep over a row of cards never blocks on a decode per cell.
type cardHoverSplash struct {
	itemID  uint32
	armed   bool
	texture *render.Image
	mouseX  int
	mouseY  int
}

// arm selects the card under the pointer. A non-card clears the splash.
func (s *cardHoverSplash) arm(ctx Context, item session.InventoryItem) {
	if s.itemID == item.ItemID && item.ItemID != 0 {
		return
	}
	s.clear()
	if ctx.Resources == nil || item.ItemID == 0 {
		return
	}
	if _, ok := ctx.Resources.ItemCardIllustrationName(int(item.ItemID)); !ok {
		return
	}
	s.itemID = item.ItemID
	s.armed = true
}

func (s *cardHoverSplash) follow(x, y int) {
	s.mouseX, s.mouseY = x, y
}

func (s *cardHoverSplash) clear() {
	*s = cardHoverSplash{}
}

// update loads the armed card's illustration. Missing art leaves the splash
// empty for that card instead of retrying every frame.
func (s *cardHoverSplash) update(ctx Context, assets any) {
	if !s.armed {
		return
	}
	source, ok := assets.(CardIllustrationSource)
	if !ok || ctx.Resources == nil {
		s.armed = false
		return
	}
	texture, done := source.CardIllustrationTexture(ctx.Resources, s.itemID, inventoryCardSplashW, inventoryCardSplashH)
	if !done {
		return
	}
	s.armed = false
	s.texture = texture
}

func (s *cardHoverSplash) visible() bool {
	return s != nil && s.texture != nil && s.itemID != 0
}

func (s *cardHoverSplash) draw(ctx Context, screen *render.Frame) {
	if !s.visible() || screen == nil || TooltipsSuppressed(ctx) {
		return
	}
	screenW, screenH := ctx.ScreenSize()
	frame, art := cardHoverSplashRects(screenW, screenH, s.mouseX, s.mouseY)
	render.FillRect(screen, float64(frame.Min.X), float64(frame.Min.Y), float64(frame.Dx()), float64(frame.Dy()), widgetColorRGBA(inventoryCardSplashBorder))
	var opts render.DrawImageOptions
	opts.GeoM.Translate(float64(art.Min.X), float64(art.Min.Y))
	opts.Filter = render.FilterNearest
	screen.DrawImage(s.texture, &opts)
}

func widgetColorRGBA(c widget.Color) color.RGBA {
	n := widgetColorNRGBA(c)
	return color.RGBA{R: n.R, G: n.G, B: n.B, A: n.A} // theme:ok converts a theme token
}
