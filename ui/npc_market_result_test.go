package ui

import (
	"strings"
	"testing"

	"github.com/kivutar/goro/network"
)

func TestMarketPurchaseResultUpdatesStock(t *testing.T) {
	w := &MarketWindow{items: []network.MarketItem{{ItemID: 501, Price: 50, Qty: 10}, {ItemID: 502, Price: 200, Qty: 2}}}
	msg := w.ApplyPurchaseResult(Context{}, network.MarketPurchaseResult{Result: network.MarketBuyResultSuccess, Items: []network.MarketPurchased{{ItemID: 501, Qty: 3, Price: 50}}})
	if w.items[0].Qty != 7 || w.items[1].Qty != 2 {
		t.Fatalf("stock %+v", w.items)
	}
	if !strings.Contains(msg, "Bought 3") || !strings.Contains(msg, "150 z") {
		t.Fatalf("message %q", msg)
	}
	msg = w.ApplyPurchaseResult(Context{}, network.MarketPurchaseResult{Result: network.MarketBuyResultError})
	if w.items[0].Qty != 7 || !strings.Contains(msg, "failed") || w.message != msg {
		t.Fatalf("failure changed stock %+v msg %q", w.items, msg)
	}
	w.ApplyPurchaseResult(Context{}, network.MarketPurchaseResult{Result: 1, Items: []network.MarketPurchased{{ItemID: 502, Qty: 5, Price: 200}}})
	if w.items[1].Qty != 0 {
		t.Fatalf("over-buy should clamp to 0, got %d", w.items[1].Qty)
	}
}
