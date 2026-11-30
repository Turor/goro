package ui

import (
	"testing"

	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/session"
)

func buyingStoreCtx(zeny int64, items ...session.InventoryItem) Context {
	s := &session.Session{}
	s.Inventory.Zeny = zeny
	s.Inventory.Items = items
	return Context{Session: s}
}

func TestBuyingStoreSetupValidates(t *testing.T) {
	ctx := buyingStoreCtx(1000,
		session.InventoryItem{Index: 2, ItemID: 909, Amount: 1},
		session.InventoryItem{Index: 3, ItemID: 909, Amount: 4},
		session.InventoryItem{Index: 4, ItemID: 2301, Amount: 1, Equipped: true},
	)
	w := &BuyingStoreWindow{}
	w.slots = 2
	w.mode = buyingStoreSetup
	if got := w.pickable(ctx); len(got) != 1 || got[0].ItemID != 909 {
		t.Fatalf("pickable %+v", got)
	}
	if _, _, problem := w.setupItems(ctx); problem == "" {
		t.Fatal("empty form accepted")
	}
	w.name = "Buying jellopy"
	w.AddRow(ctx, 909)
	w.AddRow(ctx, 909) // duplicates are ignored
	if len(w.rows) != 1 || len(w.pickable(ctx)) != 0 {
		t.Fatalf("rows %+v", w.rows)
	}
	w.zenyLimit = "5000"
	if _, _, problem := w.setupItems(ctx); problem != "The zeny limit is more than you carry." {
		t.Fatalf("over-zeny problem %q", problem)
	}
	w.zenyLimit = "800"
	a, p := "20", "15"
	w.setRow(909, &a, &p)
	limit, items, problem := w.setupItems(ctx)
	if problem != "" || limit != 800 || len(items) != 1 || items[0] != (network.BuyingStoreItem{ItemID: 909, Amount: 20, Price: 15}) {
		t.Fatalf("setup %d %+v %q", limit, items, problem)
	}
	w.AddRow(ctx, 1)
	w.AddRow(ctx, 2)
	if len(w.rows) != 2 {
		t.Fatalf("slot limit not kept: %d rows", len(w.rows))
	}
}

func TestBuyingStoreOwnUpdates(t *testing.T) {
	w := &BuyingStoreWindow{}
	w.ApplyList(Context{}, network.BuyingStoreList{Own: true, OwnerAID: 1, ZenyLimit: 800, Items: []network.BuyingStoreItem{{ItemID: 909, Amount: 20, Price: 15}}})
	if w.mode != buyingStoreOwn {
		t.Fatalf("mode %d", w.mode)
	}
	msg := w.ApplyUpdate(Context{}, network.BuyingStoreUpdate{ItemID: 909, Amount: 3, Zeny: 45, ZenyLimit: 755})
	if w.items[0].Amount != 17 || w.limit != 755 || msg != "Bought 3 x item 909 for 45 z." {
		t.Fatalf("after update %+v limit %d msg %q", w.items, w.limit, msg)
	}
	if msg := w.ApplyClosed(Context{}, 4); w.mode != buyingStoreClosed || msg != "Buying store closed: everything was bought." {
		t.Fatalf("closed mode %d %q", w.mode, msg)
	}
}

func TestBuyingStoreSellSplitsStacks(t *testing.T) {
	ctx := buyingStoreCtx(0,
		session.InventoryItem{Index: 5, ItemID: 909, Amount: 2},
		session.InventoryItem{Index: 9, ItemID: 909, Amount: 6},
	)
	w := &BuyingStoreWindow{}
	w.ApplyList(ctx, network.BuyingStoreList{OwnerAID: 7, StoreID: 3, ZenyLimit: 800, Items: []network.BuyingStoreItem{{ItemID: 909, Amount: 5, Price: 15}, {ItemID: 938, Amount: 1, Price: 40}}})
	if w.mode != buyingStoreSell || w.sellQty[909] != "5" || w.sellQty[938] != "" {
		t.Fatalf("sell defaults %+v", w.sellQty)
	}
	w.Sell(ctx, 909) // no network: only bookkeeping
	if w.sold[5] != 909 || w.sold[9] != 909 {
		t.Fatalf("sold map %+v", w.sold)
	}
	msg := w.ApplySold(ctx, network.BuyingStoreSold{Index: 9, Amount: 3, Price: 15})
	if w.items[0].Amount != 2 || msg != "Sold 3 x item 909 for 45 z." {
		t.Fatalf("after sold %+v %q", w.items, msg)
	}
	if msg := w.ApplySellFailed(ctx, network.BuyingStoreSellFailed{Result: 7, ItemID: 909}); msg != "The buyer can't pay for that." {
		t.Fatalf("sell failed %q", msg)
	}
	if msg := w.StoreGone(ctx, 99); msg != "" || w.mode != buyingStoreSell {
		t.Fatalf("other store closed the window: %q", msg)
	}
}

func TestBuyingStoreOpenFailedCloses(t *testing.T) {
	w := &BuyingStoreWindow{}
	w.OpenSetup(Context{}, 5)
	msg := w.ApplyOpenFailed(Context{}, network.BuyingStoreOpenFailed{Result: 2, Weight: 25000})
	if w.mode != buyingStoreClosed || msg != "Buying store not opened: the wanted items would weigh too much (2500)." {
		t.Fatalf("mode %d %q", w.mode, msg)
	}
}
