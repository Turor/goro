package ui

import (
	"testing"

	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/input"
	"github.com/kivutar/goro/session"
)

func TestInventoryBagSnapshotChangesWhenItemIsIdentified(t *testing.T) {
	ctx := client.Context{
		Input:     input.NewState(),
		UIManager: NewManager(),
		ScreenW:   800,
		ScreenH:   600,
		Session: &session.Session{Inventory: session.Inventory{
			Items: []session.InventoryItem{{
				Index: 7, ItemID: 1201, Type: 5, Amount: 1, Equip: true, Identified: false,
			}},
		}},
	}
	bag := &InventoryBagWindow{}
	before := bag.inventorySnapshot(ctx.Session)
	ctx.Session.Inventory.Items[0].Identified = true
	after := bag.inventorySnapshot(ctx.Session)
	if before == after {
		t.Fatal("inventory snapshot ignored the identified flag, so appraisal would not refresh the bag")
	}
	ctx.Session.Inventory.Items[0].Identified = false
	ctx.Session.Inventory.Items[0].Refine = 4
	if bag.inventorySnapshot(ctx.Session) == before {
		t.Fatal("inventory snapshot ignored refine")
	}
}
