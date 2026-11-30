package ui

import (
	"testing"

	"github.com/kivutar/goro/network"
)

func TestCashShopCatalogAndPaging(t *testing.T) {
	old := cashShopRows
	cashShopRows = 2
	defer func() { cashShopRows = old }()
	w := &CashShopWindow{amounts: map[uint32]string{}}
	w.ApplyOpen(Context{}, network.CashShopOpen{CashPoints: 1000, KafraPoints: 50})
	// Tab 0 is empty on the server; the first tab that arrives is shown.
	w.ApplySchedule(Context{}, network.CashShopSchedule{Tab: 1, Items: []network.CashShopItem{{ItemID: 501, Price: 1}, {ItemID: 502, Price: 2}, {ItemID: 503, Price: 3}}})
	w.ApplySchedule(Context{}, network.CashShopSchedule{Tab: 7, Items: []network.CashShopItem{{ItemID: 909, Price: 400}}})
	if w.tab != 1 || w.pageCount() != 2 || len(w.pageItems()) != 2 {
		t.Fatalf("tab %d pages %d", w.tab, w.pageCount())
	}
	w.page = 1
	if got := w.pageItems(); len(got) != 1 || got[0].ItemID != 503 {
		t.Fatalf("page 2 %+v", got)
	}
	w.SelectTab(Context{}, 7)
	if w.page != 0 || len(w.pageItems()) != 1 {
		t.Fatalf("tab 7 page %d items %d", w.page, len(w.pageItems()))
	}
	w.ApplySchedule(Context{}, network.CashShopSchedule{Tab: 9})
	w.SelectTab(Context{}, 8)
	if w.tab != 7 {
		t.Fatalf("out of range tab accepted: %d", w.tab)
	}
}

func TestCashShopBuyChecks(t *testing.T) {
	w := &CashShopWindow{amounts: map[uint32]string{}, cash: 1000, kafra: 50, tab: 7}
	item := network.CashShopItem{ItemID: 909, Price: 400}
	w.amounts[909] = "3"
	if _, _, problem := w.buyRequest(Context{}, item); problem == "" {
		t.Fatal("1200 cash accepted with 1000 + 0 points")
	}
	w.usePts = "60"
	if _, _, problem := w.buyRequest(Context{}, item); problem != "You only have 50 free points." {
		t.Fatalf("free points %q", problem)
	}
	w.amounts[909] = "2"
	w.usePts = "50"
	use, req, problem := w.buyRequest(Context{}, item)
	if problem != "" || use != 50 || req != (network.CashShopBuyItem{ItemID: 909, Amount: 2, Tab: 7}) {
		t.Fatalf("buy %d %+v %q", use, req, problem)
	}
	w.amounts[909] = "0"
	if _, _, problem := w.buyRequest(Context{}, item); problem != "Enter how many to buy." {
		t.Fatalf("zero amount %q", problem)
	}
	msg := w.ApplyBuyAck(Context{}, network.CashShopBuyAck{ItemID: 909, Result: network.CashShopBuySuccess, CashPoints: 250, KafraPoints: 0})
	if w.cash != 250 || w.kafra != 0 || w.usePts != "" || msg != "Bought item 909. Cash points left: 250." {
		t.Fatalf("after ack cash %d kafra %d use %q msg %q", w.cash, w.kafra, w.usePts, msg)
	}
	if msg := w.ApplyBuyAck(Context{}, network.CashShopBuyAck{ItemID: 909, Result: network.CashShopBuyShortCash, CashPoints: 250}); msg != "Not enough cash points." {
		t.Fatalf("short cash %q", msg)
	}
}
