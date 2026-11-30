//go:build shots

package game

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	"github.com/kivutar/goro/client"
	gameui "github.com/kivutar/goro/ui"
)

// shotCardSplashOverlay composes the splash the bag draws on the frame over
// the shot, from the same fitted texture and the same placement.
func shotCardSplashOverlay(t *testing.T, m *WorldMode, ctx client.Context, img *image.RGBA, itemID uint32, mx, my int) {
	t.Helper()
	w, h := gameui.CardHoverSplashShotSize()
	tex, done := m.CardIllustrationTexture(ctx.Resources, itemID, w, h)
	if !done || tex == nil {
		t.Fatalf("card %d has no splash", itemID)
	}
	frame, art, c := gameui.CardHoverSplashShotRects(img.Bounds().Dx(), img.Bounds().Dy(), mx, my)
	draw.Draw(img, frame, image.NewUniform(color.RGBA{c[0], c[1], c[2], c[3]}), image.Point{}, draw.Src)
	draw.Draw(img, art, tex.RGBA(), image.Point{}, draw.Over)
}
