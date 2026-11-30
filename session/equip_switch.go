package session

import (
	"encoding/json"
	"fmt"
)

// EquipLoadoutSlot is one item in the server's alternate equipment set.
type EquipLoadoutSlot struct {
	Index    uint16
	Position uint32
}

// EquipLoadout is a client-side named snapshot of the live switch set.
type EquipLoadout struct {
	Name  string
	Slots []EquipLoadoutSlot
}

// EquipSwitch holds the player's locally named switch-set copies.
// The server still has a single live alternate set, derived from inventory
// SwitchLocation flags.
type EquipSwitch struct {
	Loadouts  []EquipLoadout
	DraftName string
	Selected  int
	SetsOpen  bool
	Renaming  bool
}

func (e EquipSwitch) SelectedIndex() int {
	if e.Selected < 0 || e.Selected >= len(e.Loadouts) {
		return 0
	}
	return e.Selected
}

func (e EquipSwitch) SelectedName() string {
	if len(e.Loadouts) == 0 {
		return "Sets"
	}
	i := e.SelectedIndex()
	if i >= len(e.Loadouts) {
		return "Sets"
	}
	return e.Loadouts[i].Name
}

func (e *EquipSwitch) ToggleSetsMenu() {
	e.SetsOpen = !e.SetsOpen
}

func (e *EquipSwitch) nextAutomaticName() string {
	for number := 1; ; number++ {
		candidate := fmt.Sprintf("Set %d", number)
		used := false
		for _, set := range e.Loadouts {
			if set.Name == candidate {
				used = true
				break
			}
		}
		if !used {
			return candidate
		}
	}
}

// SaveLoadout stores the live switch set under the draft name.
// A blank draft takes the smallest unused "Set N" and never replaces a set.
// A name the user typed replaces a set that already has that name.
func (e *EquipSwitch) SaveLoadout(live []EquipLoadoutSlot) {
	trimmed := trimName(e.DraftName)
	explicit := trimmed != ""
	name := trimmed
	if !explicit {
		name = e.nextAutomaticName()
	}
	slots := cloneSlots(live)
	if explicit {
		for i := range e.Loadouts {
			if e.Loadouts[i].Name == name {
				e.Loadouts[i].Slots = slots
				e.Selected = i
				e.DraftName = ""
				e.Renaming = false
				e.SetsOpen = false
				return
			}
		}
	}
	e.Loadouts = append(e.Loadouts, EquipLoadout{Name: name, Slots: slots})
	e.Selected = len(e.Loadouts) - 1
	e.DraftName = ""
	e.Renaming = false
	e.SetsOpen = false
}

func (e *EquipSwitch) DeleteSelected() bool {
	if e.Selected < 0 || e.Selected >= len(e.Loadouts) {
		return false
	}
	e.Loadouts = append(e.Loadouts[:e.Selected], e.Loadouts[e.Selected+1:]...)
	if e.Selected >= len(e.Loadouts) {
		e.Selected = len(e.Loadouts) - 1
		if e.Selected < 0 {
			e.Selected = 0
		}
	}
	e.Renaming = false
	e.SetsOpen = false
	return true
}

func (e *EquipSwitch) Select(index int) {
	if index >= 0 && index < len(e.Loadouts) {
		e.Selected = index
		e.DraftName = e.Loadouts[index].Name
	}
}

func (e *EquipSwitch) BeginRename() {
	if e.Renaming || e.Selected < 0 || e.Selected >= len(e.Loadouts) {
		return
	}
	e.DraftName = e.Loadouts[e.Selected].Name
	e.Renaming = true
	e.SetsOpen = false
}

func (e *EquipSwitch) CancelRename() {
	e.Renaming = false
	e.DraftName = ""
}

func (e *EquipSwitch) RenameSelected() {
	trimmed := trimName(e.DraftName)
	if trimmed != "" && e.Selected >= 0 && e.Selected < len(e.Loadouts) {
		e.Loadouts[e.Selected].Name = trimmed
	}
	e.Renaming = false
	e.DraftName = ""
}

// SwitchDelta is the packet work needed to make the live set match desired.
type SwitchDelta struct {
	Remove []uint16
	Add    []EquipLoadoutSlot
}

func SwitchDeltaOf(current, desired []EquipLoadoutSlot) SwitchDelta {
	var delta SwitchDelta
	for _, slot := range current {
		if !containsSlot(desired, slot) {
			delta.Remove = append(delta.Remove, slot.Index)
		}
	}
	for _, slot := range desired {
		if !containsSlot(current, slot) {
			delta.Add = append(delta.Add, slot)
		}
	}
	return delta
}

func containsSlot(slots []EquipLoadoutSlot, want EquipLoadoutSlot) bool {
	for _, slot := range slots {
		if slot.Index == want.Index && slot.Position == want.Position {
			return true
		}
	}
	return false
}

// LiveSwitchSlots reads the server's current alternate set from inventory.
func LiveSwitchSlots(s *Session) []EquipLoadoutSlot {
	if s == nil {
		return nil
	}
	var slots []EquipLoadoutSlot
	for _, item := range s.Inventory.Items {
		if item.SwitchLocation == 0 {
			continue
		}
		slots = append(slots, EquipLoadoutSlot{Index: item.Index, Position: item.SwitchLocation})
	}
	return slots
}

func cloneSlots(slots []EquipLoadoutSlot) []EquipLoadoutSlot {
	if len(slots) == 0 {
		return nil
	}
	out := make([]EquipLoadoutSlot, len(slots))
	copy(out, slots)
	return out
}

func trimName(name string) string {
	start, end := 0, len(name)
	for start < end && (name[start] == ' ' || name[start] == '\t') {
		start++
	}
	for end > start && (name[end-1] == ' ' || name[end-1] == '\t') {
		end--
	}
	return name[start:end]
}

type persistEquipSwitch struct {
	Loadouts []EquipLoadout `json:"loadouts"`
	Selected int            `json:"selected"`
}

func EncodeEquipLoadouts(e EquipSwitch) string {
	if len(e.Loadouts) == 0 {
		return ""
	}
	data, err := json.Marshal(persistEquipSwitch{Loadouts: e.Loadouts, Selected: e.SelectedIndex()})
	if err != nil {
		return ""
	}
	return string(data)
}

func DecodeEquipLoadouts(raw string) EquipSwitch {
	if raw == "" {
		return EquipSwitch{}
	}
	var persisted persistEquipSwitch
	if err := json.Unmarshal([]byte(raw), &persisted); err != nil {
		return EquipSwitch{}
	}
	e := EquipSwitch{Loadouts: persisted.Loadouts, Selected: persisted.Selected}
	if e.Selected < 0 || e.Selected >= len(e.Loadouts) {
		e.Selected = 0
	}
	return e
}
