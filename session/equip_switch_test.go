package session

import "testing"

func slot(index uint16, position uint32) EquipLoadoutSlot {
	return EquipLoadoutSlot{Index: index, Position: position}
}

func TestSaveRenameReplaceAndDeleteLoadout(t *testing.T) {
	e := EquipSwitch{}
	e.SaveLoadout([]EquipLoadoutSlot{slot(3, 0x10)})
	if len(e.Loadouts) != 1 || e.Loadouts[0].Name != "Set 1" || len(e.Loadouts[0].Slots) != 1 {
		t.Fatalf("auto save = %+v", e.Loadouts)
	}

	e.Select(0)
	e.BeginRename()
	e.DraftName = "Town"
	e.RenameSelected()
	if e.Loadouts[0].Name != "Town" || e.Renaming {
		t.Fatalf("rename = %+v", e)
	}

	e.BeginRename()
	e.DraftName = "Discarded"
	e.CancelRename()
	if e.Loadouts[0].Name != "Town" || e.DraftName != "" || e.Renaming {
		t.Fatalf("cancel rename = %+v", e)
	}

	e.DraftName = "Town"
	e.SaveLoadout([]EquipLoadoutSlot{slot(9, 0x20)})
	if len(e.Loadouts) != 1 || e.Loadouts[0].Slots[0].Index != 9 {
		t.Fatalf("replace by name = %+v", e.Loadouts)
	}
	if !e.DeleteSelected() || len(e.Loadouts) != 0 {
		t.Fatalf("delete leftover = %+v", e.Loadouts)
	}
	if e.DeleteSelected() {
		t.Fatal("delete on empty should be a no-op")
	}
}

func TestAutomaticNameFillsSmallestGap(t *testing.T) {
	e := EquipSwitch{}
	e.SaveLoadout([]EquipLoadoutSlot{slot(1, 0x10)})
	e.SaveLoadout([]EquipLoadoutSlot{slot(1, 0x10)})
	if e.Loadouts[0].Name != "Set 1" || e.Loadouts[1].Name != "Set 2" {
		t.Fatalf("names = %+v", e.Loadouts)
	}
	e.Select(0)
	if !e.DeleteSelected() {
		t.Fatal("delete Set 1")
	}
	e.DraftName = ""
	e.SaveLoadout([]EquipLoadoutSlot{slot(4, 0x20)})
	if len(e.Loadouts) != 2 || e.Loadouts[0].Name != "Set 2" || e.Loadouts[1].Name != "Set 1" {
		t.Fatalf("gap fill = %+v", e.Loadouts)
	}
	if e.Loadouts[1].Slots[0].Index != 4 {
		t.Fatalf("new set slots = %+v", e.Loadouts[1])
	}
}

func TestSwitchDeltaRemovesExtrasAndAddsMissing(t *testing.T) {
	current := []EquipLoadoutSlot{slot(1, 0x10), slot(2, 0x02)}
	desired := []EquipLoadoutSlot{slot(2, 0x20), slot(4, 0x40)}
	delta := SwitchDeltaOf(current, desired)
	if len(delta.Remove) != 2 || delta.Remove[0] != 1 || delta.Remove[1] != 2 {
		t.Fatalf("remove = %+v", delta.Remove)
	}
	if len(delta.Add) != 2 || delta.Add[0] != slot(2, 0x20) || delta.Add[1] != slot(4, 0x40) {
		t.Fatalf("add = %+v", delta.Add)
	}
}

func TestLiveSwitchSlotsUsesSwitchLocation(t *testing.T) {
	s := &Session{Inventory: Inventory{Items: []InventoryItem{
		{Index: 4, SwitchLocation: 0x10},
		{Index: 5, WearLocation: 0x10},
	}}}
	got := LiveSwitchSlots(s)
	if len(got) != 1 || got[0] != slot(4, 0x10) {
		t.Fatalf("live = %+v", got)
	}
}
