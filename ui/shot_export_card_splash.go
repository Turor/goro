//go:build shots

package ui

import "image"

// CardHoverSplashShotRects is where the bag draws a card's splash for a
// pointer at (x, y): the frame with its border, and the illustration inside.
func CardHoverSplashShotRects(screenW, screenH, x, y int) (image.Rectangle, image.Rectangle, [4]uint8) {
	frame, art := cardHoverSplashRects(screenW, screenH, x, y)
	c := widgetColorRGBA(inventoryCardSplashBorder)
	return frame, art, [4]uint8{c.R, c.G, c.B, c.A}
}

func CardHoverSplashShotSize() (int, int) { return inventoryCardSplashW, inventoryCardSplashH }
