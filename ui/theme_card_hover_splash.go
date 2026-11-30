package ui

import (
	"image"

	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/ui/rotheme"
)

// [card_hover_splash] defaults: the card illustration shown beside the pointer
// over a card in the bag. Illustrations are 300x400; half size keeps them sharp.
var (
	inventoryCardSplashW      = 150
	inventoryCardSplashH      = 200
	inventoryCardSplashOffset = 18
	inventoryCardSplashFrame  = 1
	inventoryCardSplashBorder = widget.RGBA8(24, 24, 28, 255)
	inventoryCardSplashMargin = 4
)

func init() {
	s := rotheme.Section("card_hover_splash", "card illustration beside the pointer in the bag")
	s.Int("width", &inventoryCardSplashW, 40, 300, "card splash width")
	s.Int("height", &inventoryCardSplashH, 52, 400, "card splash height")
	s.Int("offset", &inventoryCardSplashOffset, 0, 64, "gap between the pointer and the card splash")
	s.Int("frame", &inventoryCardSplashFrame, 0, 6, "card splash frame width")
	s.Color("frame_color", &inventoryCardSplashBorder, "card splash frame colour")
	s.Int("margin", &inventoryCardSplashMargin, 0, 32, "card splash distance from the screen edge")
}

// cardHoverSplashRects places the splash right of the pointer, vertically
// centred on it, and flips it to the left when it would leave the screen.
// frame includes the border; art is where the illustration is drawn.
func cardHoverSplashRects(screenW, screenH, mouseX, mouseY int) (image.Rectangle, image.Rectangle) {
	pad := inventoryCardSplashFrame
	w, h := inventoryCardSplashW+pad*2, inventoryCardSplashH+pad*2
	x := mouseX + inventoryCardSplashOffset
	if x+w > screenW-inventoryCardSplashMargin {
		x = mouseX - inventoryCardSplashOffset - w
	}
	y := mouseY - h/2
	x = clampWindowInt(x, inventoryCardSplashMargin, maxInt(inventoryCardSplashMargin, screenW-w-inventoryCardSplashMargin))
	y = clampWindowInt(y, inventoryCardSplashMargin, maxInt(inventoryCardSplashMargin, screenH-h-inventoryCardSplashMargin))
	frame := image.Rect(x, y, x+w, y+h)
	return frame, frame.Inset(pad)
}
