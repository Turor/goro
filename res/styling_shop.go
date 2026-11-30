package res

import (
	glua "github.com/yuin/gopher-lua"
)

// StylingPayment is one StylingShopInfo price: zeny, or one coupon (ItemID)
// with a box item (BoxItemID) the server also accepts when the coupon is missing.
type StylingPayment struct {
	Zeny      int
	ItemID    int
	BoxItemID int
}

// StylingGoods is one row of a StylingShopInfo list. Goods is the hair style,
// palette, or accessory item id. Index is the one-based position in that
// list, which is the index Hercules stylist_db expects in CZ_REQ_STYLE_CHANGE2.
type StylingGoods struct {
	Goods      int
	Index      int
	Payment    StylingPayment
	IsDoram    bool
	IsColoring bool
}

// StylingShopInfo is the kRO client StylingShop table
// (luafiles514/lua files/stylingshop/stylingshopinfo.lub).
type StylingShopInfo struct {
	HeadPalette      []StylingGoods
	HeadStyle        []StylingGoods
	DoramHeadStyle   []StylingGoods
	BodyPalette      []StylingGoods
	DoramBodyPalette []StylingGoods
	TopAccessory     []StylingGoods
	MidAccessory     []StylingGoods
	BottomAccessory  []StylingGoods
	BodyStyle        []StylingGoods
	DoramBodyStyle   []StylingGoods
}

// Empty reports whether no list loaded.
func (s StylingShopInfo) Empty() bool {
	return len(s.HeadPalette)+len(s.HeadStyle)+len(s.BodyPalette)+len(s.TopAccessory)+len(s.MidAccessory)+len(s.BottomAccessory) == 0
}

var stylingShopLuaCandidates = []string{
	"data/luafiles514/lua files/stylingshop/stylingshopinfo.lub",
	"luafiles514/lua files/stylingshop/stylingshopinfo.lub",
	"data/lua files/stylingshop/stylingshopinfo.lub",
}

// StylingShop returns the client styling table. It loads once with exact
// lookups only, so a client without the table pays no archive scan.
func (m *Manager) StylingShop() StylingShopInfo {
	if m == nil {
		return StylingShopInfo{}
	}
	if !m.stylingShopLoaded {
		m.stylingShopLoaded = true
		for _, name := range stylingShopLuaCandidates {
			if !m.HasFileExact(name) {
				continue
			}
			data, err := m.ReadFileExact(name)
			if err != nil {
				continue
			}
			if info, err := ParseStylingShopInfo(data); err == nil && !info.Empty() {
				m.stylingShop = info
				break
			}
		}
	}
	return m.stylingShop
}

// ParseStylingShopInfo runs stylingshopinfo.lub (bytecode or source). The
// official file calls StylingShop.AddHeadStyle and friends, which live in
// stylingshopinfo_f.lub; GoRO installs Go versions of those adders instead
// of running the helper file.
func ParseStylingShopInfo(data []byte) (StylingShopInfo, error) {
	var info StylingShopInfo
	lists := map[string]*[]StylingGoods{
		"AddHeadPalette":        &info.HeadPalette,
		"AddHeadStyle":          &info.HeadStyle,
		"AddDoramHeadStyle":     &info.DoramHeadStyle,
		"AddBodyPalette":        &info.BodyPalette,
		"AddDoramBodyPalette":   &info.DoramBodyPalette,
		"AddTopAccessory":       &info.TopAccessory,
		"AddMidAccessory":       &info.MidAccessory,
		"AddBottomAccessory":    &info.BottomAccessory,
		"AddSecondCostume":      &info.BodyStyle,
		"AddDoramSecondCostume": &info.DoramBodyStyle,
	}
	globals := map[string]luaValue{}
	err := executeLuaChunkWithSetup(data, globals, func(state *glua.LState) {
		shop := state.NewTable()
		for name, list := range lists {
			list := list
			coloring := name == "AddDoramHeadStyle"
			shop.RawSetString(name, state.NewFunction(func(state *glua.LState) int {
				args := stylingAdderArgs(state, shop)
				if len(args) < 2 {
					return 0
				}
				goods, ok := args[0].(glua.LNumber)
				if !ok {
					return 0
				}
				row := StylingGoods{Goods: int(goods), Index: len(*list) + 1, Payment: stylingPayment(args[1])}
				if len(args) > 2 {
					flag := glua.LVAsBool(args[2])
					if coloring {
						row.IsColoring = flag
					} else {
						row.IsDoram = flag
					}
				}
				*list = append(*list, row)
				return 0
			}))
		}
		shop.RawSetString("AddCostumeChange", state.NewFunction(func(*glua.LState) int { return 0 }))
		state.SetGlobal("StylingShop", shop)
	})
	return info, err
}

// stylingAdderArgs drops the receiver when the chunk calls StylingShop:Add...
func stylingAdderArgs(state *glua.LState, shop *glua.LTable) []glua.LValue {
	args := make([]glua.LValue, 0, state.GetTop())
	for i := 1; i <= state.GetTop(); i++ {
		args = append(args, state.Get(i))
	}
	if len(args) > 0 && args[0] == shop {
		args = args[1:]
	}
	return args
}

func stylingPayment(value glua.LValue) StylingPayment {
	tbl, ok := value.(*glua.LTable)
	if !ok {
		return StylingPayment{}
	}
	num := func(key string) int {
		if n, ok := tbl.RawGetString(key).(glua.LNumber); ok {
			return int(n)
		}
		return 0
	}
	return StylingPayment{Zeny: num("zeny"), ItemID: num("itid"), BoxItemID: num("boxitid")}
}
