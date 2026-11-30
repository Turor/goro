package ui

import (
	"testing"

	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/network"
)

func TestTradePanelsSplitAvailableWidth(t *testing.T) {
	w := &TradeWindow{partnerName: "Zambla"}
	panels := w.tradePanels()
	availableWidth := float32(tradeWindowW - 2*tradePanelPad)
	panels.Layout(widget.NewContext(), geometry.Tight(geometry.Sz(availableWidth, float32(tradePanelH+tradePanelExtra))))

	children := panels.Children()
	if len(children) != 2 {
		t.Fatalf("trade panes = %d, want 2", len(children))
	}
	wantWidth := (availableWidth - float32(tradePanelGap)) / 2
	left := children[0].(interface{ Bounds() geometry.Rect }).Bounds()
	right := children[1].(interface{ Bounds() geometry.Rect }).Bounds()
	if left.Width() != wantWidth || right.Width() != wantWidth {
		t.Fatalf("trade pane widths = %.1f and %.1f, want %.1f each", left.Width(), right.Width(), wantWidth)
	}
	if right.Min.X != left.Max.X+float32(tradePanelGap) || right.Max.X != availableWidth {
		t.Fatalf("trade pane bounds leave unused space: left=%v right=%v available=%.1f", left, right, availableWidth)
	}
	if float32(tradePanelW) != wantWidth {
		t.Fatalf("trade drop target width = %d, want %.1f", tradePanelW, wantWidth)
	}
}

func TestTradeItemRowUsesFullPaneWidth(t *testing.T) {
	row := tradeItemRowWidget(tradeWindowItem{name: "Yggdrasil Leaf"})
	row.Layout(widget.NewContext(), geometry.Tight(geometry.Sz(float32(tradePanelW), float32(tradeRowH))))

	children := row.Children()
	if len(children) != 3 {
		t.Fatalf("trade row children = %d, want icon, name and quantity", len(children))
	}
	quantity := children[2].(interface{ Bounds() geometry.Rect }).Bounds()
	if quantity.Max.X != float32(tradePanelW) {
		t.Fatalf("trade quantity right edge = %.1f, want pane edge %d", quantity.Max.X, tradePanelW)
	}
}

func TestTradeSessionItemCopiesFullInfo(t *testing.T) {
	item := tradeSessionItem(network.TradeItem{
		Amount:       1,
		ItemID:       13413,
		Type:         4,
		Identified:   true,
		Refine:       7,
		Grade:        3,
		Cards:        [4]uint32{4001, 0, 0, 0},
		Location:     0x02,
		Options:      [5]network.ItemOption{{Index: 8, Value: 15, Param: 1}},
		ForgeOptions: [3]network.ItemOption{{Index: 3, Value: 7}},
	})
	if item.ItemID != 13413 || item.Type != 4 || item.Amount != 1 || !item.Identified {
		t.Fatalf("trade session item basic = %+v", item)
	}
	if item.Refine != 7 || item.Grade != 3 || item.Cards[0] != 4001 || item.Location != 0x02 {
		t.Fatalf("trade session item refine/grade/cards = %+v", item)
	}
	if item.Options[0].Index != 8 || item.Options[0].Value != 15 || item.Options[0].Param != 1 {
		t.Fatalf("trade session item options = %v", item.Options)
	}
	if item.ForgeOptions[0].Index != 3 || item.ForgeOptions[0].Value != 7 {
		t.Fatalf("trade session item forge = %v", item.ForgeOptions)
	}
}
