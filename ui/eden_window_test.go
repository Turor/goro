package ui

import (
	"strings"
	"testing"

	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/input"
	"github.com/kivutar/goro/network"
)

func testEdenList() network.EdenList {
	return network.EdenList{
		Level: 20,
		Merit: 8,
		Quests: []network.EdenQuest{{
			QuestID: 11114, State: network.EdenStateActive, MinLv: 11, MaxLv: 25,
			MobID: 1004, HuntCount: 3, HuntMax: 10, Name: "Hornet Hunting",
			Hint: "Hunt 10 Hornets northwest of Prontera.", Map: "prt_fild08",
			BaseExp: 900, Merit: 4,
		}},
	}
}

func TestEdenSetListDoesNotOpenWindow(t *testing.T) {
	ctx := client.Context{Input: input.NewState(), ScreenW: 1024, ScreenH: 768}
	var w EdenWindow
	w.SetList(ctx, testEdenList())
	if w.IsOpen() {
		t.Fatal("list packet opened the Eden window")
	}
	if len(w.list.Quests) != 1 || w.list.Quests[0].Name != "Hornet Hunting" {
		t.Fatalf("list not kept %+v", w.list)
	}
}

func TestEdenSetShopDoesNotOpenWindow(t *testing.T) {
	ctx := client.Context{Input: input.NewState(), ScreenW: 1024, ScreenH: 768}
	var w EdenWindow
	w.SetShop(ctx, network.EdenShop{Merit: 5, Items: []network.EdenShopItem{{
		Slot: 0, Cat: network.EdenCatSupply, ItemID: 501, Amount: 10, PriceMerit: 2,
	}}})
	if w.IsOpen() {
		t.Fatal("shop packet opened the Eden window")
	}
}

func TestEdenToggleOpensAndListRefreshes(t *testing.T) {
	ctx := client.Context{Input: input.NewState(), ScreenW: 1024, ScreenH: 768, UIManager: NewManager()}
	var w EdenWindow
	w.Toggle(ctx)
	if !w.IsOpen() {
		t.Fatal("menu toggle did not open the Eden window")
	}
	w.SetList(ctx, testEdenList())
	if !w.IsOpen() {
		t.Fatal("list packet closed the open window")
	}
	if w.selected != 11114 {
		t.Fatalf("selected %d, want 11114", w.selected)
	}
	w.Toggle(ctx)
	if w.IsOpen() {
		t.Fatal("second toggle did not close the window")
	}
	w.SetList(ctx, testEdenList())
	if w.IsOpen() {
		t.Fatal("progress list reopened the closed window")
	}
}

func TestEdenQuestRowShowsLevelAndProgress(t *testing.T) {
	q := testEdenList().Quests[0]
	label := edenQuestRowLabel(q, true)
	for _, want := range []string{"Hornet Hunting", "Lv 11-25", "3/10"} {
		if !strings.Contains(label, want) {
			t.Fatalf("row %q missing %q", label, want)
		}
	}
}
