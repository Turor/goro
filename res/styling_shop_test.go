package res

import (
	"os"
	"testing"
)

// The official stylingshopinfo.lub calls the adders from stylingshopinfo_f.lub.
// Both call styles must land in order, with the payment tables intact.
const stylingShopFixture = `
StylingShop.AddHeadPalette(1, {zeny = 100000}, true)
StylingShop.AddHeadPalette(2, {zeny = 100000}, true)
StylingShop:AddHeadStyle(1, {zeny = 100000})
StylingShop:AddHeadStyle(24, {itid = 7622, boxitid = 16843})
StylingShop.AddBodyPalette(0, {itid = 6047, boxitid = 16855})
StylingShop.AddBodyPalette(2, {itid = 6046, boxitid = 16854})
StylingShop.AddTopAccessory(2220, {zeny = 1000}, true)
StylingShop.AddMidAccessory(2239, {zeny = 10000}, true)
StylingShop.AddBottomAccessory(2241, {zeny = 5000}, true)
StylingShop.AddDoramHeadStyle(7, {itid = 25736, boxitid = 25736}, false)
StylingShop.AddSecondCostume(1, {itid = 6959, boxitid = 6959}, false)
StylingShop.AddCostumeChange(4252, 4060, {zeny = 1})
`

func TestParseStylingShopInfo(t *testing.T) {
	info, err := ParseStylingShopInfo([]byte(stylingShopFixture))
	if err != nil {
		t.Fatal(err)
	}
	if len(info.HeadPalette) != 2 || info.HeadPalette[1].Goods != 2 || info.HeadPalette[1].Index != 2 || !info.HeadPalette[1].IsDoram || info.HeadPalette[1].Payment.Zeny != 100000 {
		t.Fatalf("head palette %+v", info.HeadPalette)
	}
	if len(info.HeadStyle) != 2 || info.HeadStyle[1].Goods != 24 || info.HeadStyle[1].Index != 2 {
		t.Fatalf("head style %+v", info.HeadStyle)
	}
	if p := info.HeadStyle[1].Payment; p.ItemID != 7622 || p.BoxItemID != 16843 || p.Zeny != 0 {
		t.Fatalf("coupon payment %+v", p)
	}
	if len(info.BodyPalette) != 2 || info.BodyPalette[0].Goods != 0 || info.BodyPalette[0].Index != 1 {
		t.Fatalf("body palette %+v", info.BodyPalette)
	}
	if len(info.TopAccessory) != 1 || info.TopAccessory[0].Goods != 2220 || len(info.MidAccessory) != 1 || len(info.BottomAccessory) != 1 {
		t.Fatalf("accessories %+v %+v %+v", info.TopAccessory, info.MidAccessory, info.BottomAccessory)
	}
	if len(info.DoramHeadStyle) != 1 || info.DoramHeadStyle[0].Goods != 7 || info.DoramHeadStyle[0].IsColoring {
		t.Fatalf("doram %+v", info.DoramHeadStyle)
	}
	if len(info.BodyStyle) != 1 || info.Empty() {
		t.Fatalf("body style %+v", info.BodyStyle)
	}
}

func TestStylingShopNilManager(t *testing.T) {
	var m *Manager
	if !m.StylingShop().Empty() {
		t.Fatal("nil manager")
	}
}

func TestStylingShopRealDataWhenConfigured(t *testing.T) {
	root := os.Getenv("GORO_DATA_DIR")
	if root == "" {
		t.Skip("GORO_DATA_DIR not set")
	}
	m, err := NewManager(root)
	if err != nil {
		t.Fatal(err)
	}
	info := m.StylingShop()
	// stylist_db mirrors the client list: 8 hair colours, 42 hairstyles, 7 dyes.
	if len(info.HeadPalette) != 8 || len(info.HeadStyle) != 42 || len(info.BodyPalette) != 7 {
		t.Fatalf("lists %d/%d/%d", len(info.HeadPalette), len(info.HeadStyle), len(info.BodyPalette))
	}
}
