package ui

import (
	"testing"

	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/res"
)

type fakeCardArt struct {
	calls   int
	pending int
	missing bool
}

func (f *fakeCardArt) CardIllustrationTexture(_ *res.Manager, _ uint32, width, height int) (*render.Image, bool) {
	f.calls++
	if f.pending > 0 {
		f.pending--
		return nil, false
	}
	if f.missing {
		return nil, true
	}
	return render.NewImage(width, height), true
}

func TestCardSplashLoadsOnTheNextUpdateNotTheHover(t *testing.T) {
	fx := newInventoryHoverFixture(t)
	art := &fakeCardArt{pending: 1}
	card := fx.ctx.Session.Inventory.Items[0]
	fx.move(fx.cellPoint(0))
	fx.window.showTooltip(fx.ctx, card)
	if art.calls != 0 || fx.window.CardSplashItem() != 0 {
		t.Fatal("the hover loaded the illustration in the pointer handler")
	}
	fx.window.UpdateCardSplash(fx.ctx, art)
	if fx.window.CardSplashItem() != 0 {
		t.Fatal("a pending read showed a splash")
	}
	fx.window.UpdateCardSplash(fx.ctx, art)
	if got := fx.window.CardSplashItem(); got != card.ItemID {
		t.Fatalf("splash item = %d, want %d", got, card.ItemID)
	}
	calls := art.calls
	fx.window.showTooltip(fx.ctx, card) // a move inside the same cell
	fx.window.UpdateCardSplash(fx.ctx, art)
	if art.calls != calls || fx.window.CardSplashItem() != card.ItemID {
		t.Fatal("a move inside the cell reloaded or dropped the splash")
	}
	fx.window.hideTooltip()
	if fx.window.CardSplashItem() != 0 {
		t.Fatal("leaving the cell kept the splash")
	}
}

func TestCardSplashSkipsItemsWithoutArt(t *testing.T) {
	fx := newInventoryHoverFixture(t)
	art := &fakeCardArt{missing: true}
	fx.window.showTooltip(fx.ctx, fx.ctx.Session.Inventory.Items[1])
	fx.window.UpdateCardSplash(fx.ctx, art)
	if fx.window.CardSplashItem() != 0 {
		t.Fatal("missing art showed a splash")
	}
	// An item with no card illustration entry never asks for one.
	plain := fx.ctx.Session.Inventory.Items[2]
	plain.ItemID = 501
	art.calls = 0
	fx.window.showTooltip(fx.ctx, plain)
	fx.window.UpdateCardSplash(fx.ctx, art)
	if art.calls != 0 {
		t.Fatal("a non-card asked for a card illustration")
	}
	// Assets without the card source keep the plain tooltip.
	fx.window.showTooltip(fx.ctx, fx.ctx.Session.Inventory.Items[3])
	fx.window.UpdateCardSplash(fx.ctx, struct{}{})
	if fx.window.CardSplashItem() != 0 {
		t.Fatal("assets without card art showed a splash")
	}
}

func TestCardSplashStaysOnScreen(t *testing.T) {
	frame, art := cardHoverSplashRects(800, 600, 100, 300)
	if frame.Min.X <= 100 || art.Dx() != inventoryCardSplashW || art.Dy() != inventoryCardSplashH {
		t.Fatalf("splash %v art %v, want right of the pointer at token size", frame, art)
	}
	frame, _ = cardHoverSplashRects(800, 600, 780, 590)
	if frame.Max.X > 800 || frame.Max.Y > 600 || frame.Max.X > 780 {
		t.Fatalf("splash %v leaves the screen or covers the pointer", frame)
	}
	frame, _ = cardHoverSplashRects(800, 600, 10, 5)
	if frame.Min.Y < 0 || frame.Min.X < 0 {
		t.Fatalf("splash %v above or left of the screen", frame)
	}
}
