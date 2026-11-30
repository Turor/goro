package ui

import (
	"testing"

	"github.com/kivutar/goro/db"
	"github.com/kivutar/goro/session"
)

type fakeSwitchSender struct {
	remove []uint16
	add    []session.EquipLoadoutSlot
	wear   int
}

func (f *fakeSwitchSender) SendEquipSwitchRemove(index uint16) error {
	f.remove = append(f.remove, index)
	return nil
}

func (f *fakeSwitchSender) SendEquipSwitchAdd(index uint16, position uint32) error {
	f.add = append(f.add, session.EquipLoadoutSlot{Index: index, Position: position})
	return nil
}

func (f *fakeSwitchSender) SendEquipSwitchAll() error {
	f.wear++
	return nil
}

func TestSendLoadoutChangesOrder(t *testing.T) {
	sender := &fakeSwitchSender{}
	live := []session.EquipLoadoutSlot{{Index: 1, Position: 0x10}, {Index: 2, Position: 0x02}}
	desired := []session.EquipLoadoutSlot{{Index: 2, Position: 0x20}, {Index: 4, Position: 0x40}}
	sendLoadoutChanges(sender, live, desired, true)
	if len(sender.remove) != 2 || sender.remove[0] != 1 || sender.remove[1] != 2 {
		t.Fatalf("remove = %+v", sender.remove)
	}
	if len(sender.add) != 2 || sender.add[0].Index != 2 || sender.add[1].Index != 4 {
		t.Fatalf("add = %+v", sender.add)
	}
	if sender.wear != 1 {
		t.Fatalf("wear count = %d", sender.wear)
	}
}

func TestGearWindowIncludesShadowAccessoriesAndLoadoutBar(t *testing.T) {
	window := &EquipmentWindow{}
	ctx := Context{
		Session: &session.Session{
			Inventory: session.Inventory{Items: []session.InventoryItem{
				{Index: 20, ItemID: 24254, Location: db.EquipShadowLeftAccessory, WearLocation: db.EquipShadowLeftAccessory, Equip: true, Equipped: true},
				{Index: 21, ItemID: 24255, Location: db.EquipShadowRightAccessory, WearLocation: db.EquipShadowRightAccessory, Equip: true, Equipped: true},
				{Index: 30, ItemID: 2304, Location: db.EquipArmor, SwitchLocation: db.EquipArmor},
			}},
		},
		ScreenW: 1280,
		ScreenH: 720,
	}
	window.Toggle(ctx)
	if equipmentSlotShadowAccL.label != "S. Acc L" || equipmentSlotShadowAccR.label != "S. Acc R" {
		t.Fatalf("shadow accessory labels = %q / %q", equipmentSlotShadowAccL.label, equipmentSlotShadowAccR.label)
	}
	if _, ok := equippedItemForSlot(ctx.Session, db.EquipShadowLeftAccessory); !ok {
		t.Fatal("left shadow accessory not in its slot")
	}
	if _, ok := equippedItemForSlot(ctx.Session, db.EquipShadowRightAccessory); !ok {
		t.Fatal("right shadow accessory not in its slot")
	}
	if got, ok := equippedItemForSlot(ctx.Session, db.EquipShadowLeftAccessory); !ok || got.Index != 20 {
		t.Fatalf("left acc slot = %+v %v", got, ok)
	}
	if got, ok := equippedItemForSlot(ctx.Session, db.EquipShadowRightAccessory); !ok || got.Index != 21 {
		t.Fatalf("right acc slot = %+v %v", got, ok)
	}
	ctx.Session.EquipSwitch.SaveLoadout(session.LiveSwitchSlots(ctx.Session))
	if ctx.Session.EquipSwitch.SelectedName() != "Set 1" {
		t.Fatalf("saved name = %q", ctx.Session.EquipSwitch.SelectedName())
	}
	if len(session.LiveSwitchSlots(ctx.Session)) != 1 {
		t.Fatalf("live switch slots = %+v", session.LiveSwitchSlots(ctx.Session))
	}
	_ = window.widgetTree(ctx, nil, nil)
	_ = window.loadoutBar(ctx)
}

func TestViewedEquipmentStaysNarrowerThanGear(t *testing.T) {
	if equipmentWindowWidth >= gearWindowSizeWidth() {
		t.Fatal("viewed equipment width must stay the paperdoll width")
	}
}
