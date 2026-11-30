package ui

import (
	"image"
	"strings"
	"testing"

	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/input"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/res"
	"github.com/kivutar/goro/session"
)

type stylingTestAssets struct {
	previews []session.Character
}

func (*stylingTestAssets) DrawInventoryItemIcon(*render.Frame, *res.Manager, session.InventoryItem, int, int) {
}
func (*stylingTestAssets) DrawSkillIcon(*render.Frame, *res.Manager, session.Skill, int, int, int) {}
func (*stylingTestAssets) SkillIconImage(*res.Manager, session.Skill) image.Image                  { return nil }
func (*stylingTestAssets) ItemInfoIllustrationImage(*res.Manager, session.InventoryItem, int, int) image.Image {
	return nil
}
func (*stylingTestAssets) EquipmentPreviewImage(client.Context, int, int) image.Image { return nil }
func (a *stylingTestAssets) EquipmentPreviewImageForCharacter(_ client.Context, c session.Character, _ byte, w, h int) image.Image {
	a.previews = append(a.previews, c)
	return image.NewRGBA(image.Rect(0, 0, w, h))
}
func (*stylingTestAssets) CharacterPortraitImage(client.Context, int, int) image.Image { return nil }

func testStylingShop() res.StylingShopInfo {
	z := func(n int) res.StylingPayment { return res.StylingPayment{Zeny: n} }
	return res.StylingShopInfo{
		HeadPalette: []res.StylingGoods{{Goods: 1, Index: 1, Payment: z(100000)}, {Goods: 2, Index: 2, Payment: z(100000)}},
		HeadStyle: []res.StylingGoods{
			{Goods: 1, Index: 1, Payment: z(100000)}, {Goods: 7, Index: 7, Payment: z(100000)},
			{Goods: 24, Index: 24, Payment: res.StylingPayment{ItemID: 7622, BoxItemID: 16843}},
		},
		DoramHeadStyle: []res.StylingGoods{{Goods: 7, Index: 1, Payment: res.StylingPayment{ItemID: 25736, BoxItemID: 25736}}},
		BodyPalette:    []res.StylingGoods{{Goods: 0, Index: 1, Payment: res.StylingPayment{ItemID: 6047, BoxItemID: 16855}}, {Goods: 2, Index: 2, Payment: res.StylingPayment{ItemID: 6046, BoxItemID: 16854}}},
		TopAccessory:   []res.StylingGoods{{Goods: 2220, Index: 1, Payment: z(1000)}},
		MidAccessory:   []res.StylingGoods{{Goods: 2239, Index: 1, Payment: z(10000)}, {Goods: 2201, Index: 2, Payment: z(5000)}},
	}
}

func openTestStyling(t *testing.T, base session.Character, zeny int64, items ...session.InventoryItem) (*StylingWindow, client.Context, *stylingTestAssets) {
	t.Helper()
	sess := &session.Session{}
	sess.Inventory.Zeny = zeny
	sess.Inventory.Items = items
	ctx := client.Context{Input: input.NewState(), ScreenW: 1024, ScreenH: 768, UIManager: NewManager(), Session: sess}
	assets := &stylingTestAssets{}
	w := &StylingWindow{}
	w.Open(ctx, base, 0, assets)
	w.shop = testStylingShop()
	w.message = ""
	w.SetContent(w.widgetTree(ctx))
	return w, ctx, assets
}

func TestStylingOpenDefersPreview(t *testing.T) {
	w, ctx, assets := openTestStyling(t, session.Character{ID: 5, Job: 4008, Hair: 1, HeadPal: 1}, 0)
	if !w.IsOpen() {
		t.Fatal("not open")
	}
	if len(assets.previews) != 0 {
		t.Fatal("preview rendered on the open click")
	}
	w.Update(ctx, session.Character{ID: 5, Job: 4008, Hair: 1, HeadPal: 1})
	if len(assets.previews) != 1 || w.preview == nil {
		t.Fatalf("preview not rendered on update: %d", len(assets.previews))
	}
	w.Update(ctx, session.Character{ID: 5, Job: 4008, Hair: 1, HeadPal: 1})
	if len(assets.previews) != 1 {
		t.Fatal("preview re-rendered without a change")
	}
}

func TestStylingPickPreviewsAndBuildsRequest(t *testing.T) {
	base := session.Character{ID: 5, Job: 4008, Hair: 1, HeadPal: 1, BodyPal: 0}
	w, ctx, assets := openTestStyling(t, base, 500000)
	w.toggle(ctx, w.rows(stylingTabHairStyle)[1]) // hairstyle 7
	w.toggle(ctx, w.rows(stylingTabHairColor)[1]) // colour 2
	w.toggle(ctx, w.rows(stylingTabHeadgear)[2])  // Middle 2201, index 2
	w.Update(ctx, base)
	if len(assets.previews) != 1 {
		t.Fatalf("previews %d", len(assets.previews))
	}
	p := assets.previews[0]
	if p.Hair != 7 || p.HeadPal != 2 || p.BodyPal != 0 {
		t.Fatalf("preview look %+v", p)
	}
	want := network.StyleChangeRequest{HeadStyle: 7, HeadPalette: 2, MidAccessory: 2}
	if got := w.request(); got != want {
		t.Fatalf("request %+v want %+v", got, want)
	}
	c := w.cost()
	if c.zeny != 205000 || len(c.coupons) != 0 {
		t.Fatalf("cost %+v", c)
	}
	if s := w.shortfall(ctx, c); s != "" {
		t.Fatalf("shortfall %q", s)
	}
	// Clicking the picked row again drops it.
	w.toggle(ctx, w.rows(stylingTabHeadgear)[2])
	if w.request().MidAccessory != 0 {
		t.Fatal("second click kept the pick")
	}
}

func TestStylingCurrentLookIsNotACharge(t *testing.T) {
	base := session.Character{ID: 5, Job: 4008, Hair: 7, HeadPal: 2}
	w, ctx, _ := openTestStyling(t, base, 0)
	w.toggle(ctx, w.rows(stylingTabHairStyle)[1])
	if len(w.picked) != 0 {
		t.Fatal("picked the current hairstyle")
	}
	if !strings.Contains(w.rowLabel(nil, w.rows(stylingTabHairStyle)[1]), "(current)") {
		t.Fatal("current style not marked")
	}
}

func TestStylingCouponShortfallAndBox(t *testing.T) {
	base := session.Character{ID: 5, Job: 4008, Hair: 1}
	w, ctx, _ := openTestStyling(t, base, 0)
	w.toggle(ctx, w.rows(stylingTabHairStyle)[2]) // coupon style 24
	if s := w.shortfall(ctx, w.cost()); !strings.Contains(s, "Missing") {
		t.Fatalf("no coupon shortfall: %q", s)
	}
	ctx.Session.Inventory.Items = []session.InventoryItem{{ItemID: 16843, Amount: 1}}
	if s := w.shortfall(ctx, w.cost()); s != "" {
		t.Fatalf("box item not accepted: %q", s)
	}
	if w.request().HeadStyle != 24 {
		t.Fatalf("request %+v", w.request())
	}
}

func TestStylingZenyShortfallBlocksApply(t *testing.T) {
	base := session.Character{ID: 5, Job: 4008, Hair: 1}
	w, ctx, _ := openTestStyling(t, base, 1000)
	w.toggle(ctx, w.rows(stylingTabHairStyle)[1])
	w.apply(ctx) // nil network: must not panic and must not go pending
	if w.pending || w.message != "Not enough zeny." {
		t.Fatalf("pending=%t message=%q", w.pending, w.message)
	}
}

func TestStylingDoramUsesDoramListWithMainIndex(t *testing.T) {
	base := session.Character{ID: 5, Job: 4218, Hair: 1}
	w, ctx, _ := openTestStyling(t, base, 0)
	w.doram = true
	rows := w.rows(stylingTabHairStyle)
	if len(rows) != 1 || rows[0].goods != 7 || rows[0].index != 7 || rows[0].payment.ItemID != 25736 {
		t.Fatalf("doram rows %+v", rows)
	}
	w.toggle(ctx, rows[0])
	if w.request().HeadStyle != 7 {
		t.Fatalf("request %+v", w.request())
	}
}

func TestStylingResultClearsPicks(t *testing.T) {
	base := session.Character{ID: 5, Job: 4008, Hair: 1}
	w, ctx, _ := openTestStyling(t, base, 500000)
	w.toggle(ctx, w.rows(stylingTabHeadgear)[0])
	w.pending = true
	w.SetResult(ctx, network.StyleChangeSuccess)
	if w.pending || len(w.picked) != 0 || !strings.Contains(w.message, "RODEX") {
		t.Fatalf("after result pending=%t picked=%d message=%q", w.pending, len(w.picked), w.message)
	}
	w.SetResult(ctx, network.StyleChangeFailure)
	if !strings.Contains(w.message, "could not") {
		t.Fatalf("failure message %q", w.message)
	}
}

func TestStylingCloseClearsPicks(t *testing.T) {
	w, ctx, _ := openTestStyling(t, session.Character{ID: 5, Job: 4008, Hair: 1}, 500000)
	w.toggle(ctx, w.rows(stylingTabHairStyle)[1])
	w.close(ctx)
	if w.IsOpen() || len(w.picked) != 0 {
		t.Fatal("close kept state")
	}
}
