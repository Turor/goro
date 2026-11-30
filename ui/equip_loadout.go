package ui

import (
	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/session"
	"github.com/kivutar/goro/ui/rotheme"
)

type switchSetSender interface {
	SendEquipSwitchRemove(index uint16) error
	SendEquipSwitchAdd(index uint16, position uint32) error
	SendEquipSwitchAll() error
}

func (w *EquipmentWindow) loadoutBar(ctx Context) widget.Widget {
	if ctx.Session == nil {
		ctx.Session = &session.Session{}
	}
	es := ctx.Session.EquipSwitch
	children := []widget.Widget{
		primitives.Expanded(rotheme.Button(es.SelectedName(), func() {
			if ctx.Session != nil {
				ctx.Session.EquipSwitch.ToggleSetsMenu()
				w.refresh(ctx, nil, nil)
			}
		})),
		rotheme.Button("+", func() {
			if ctx.Session == nil {
				return
			}
			ctx.Session.EquipSwitch.SaveLoadout(session.LiveSwitchSlots(ctx.Session))
			persistEquipLoadouts(ctx)
			w.refresh(ctx, nil, nil)
		}),
		rotheme.Button("-", func() {
			if ctx.Session == nil {
				return
			}
			if ctx.Session.EquipSwitch.DeleteSelected() {
				persistEquipLoadouts(ctx)
				w.refresh(ctx, nil, nil)
			}
		}),
	}
	bar := primitives.HBox(children...).
		Height(float32(equipmentLoadoutH)).
		Gap(rotheme.TableGap).
		CrossAlign(primitives.CrossAxisCenter)
	if !es.SetsOpen || len(es.Loadouts) == 0 {
		return bar
	}
	rows := make([]widget.Widget, 0, len(es.Loadouts))
	for i, set := range es.Loadouts {
		i := i
		label := set.Name
		btn := rotheme.Button(label, func() {
			applyEquipLoadout(ctx, i, true)
			w.refresh(ctx, nil, nil)
		})
		if i == es.SelectedIndex() {
			btn.Background(rotheme.Default.Colors.ButtonHover)
		}
		rows = append(rows, btn)
	}
	return primitives.Box(append([]widget.Widget{bar}, rows...)...).Gap(rotheme.TableGap)
}

func applyEquipLoadout(ctx Context, index int, wear bool) {
	if ctx.Session == nil {
		return
	}
	ctx.Session.EquipSwitch.Select(index)
	ctx.Session.EquipSwitch.SetsOpen = false
	if index < 0 || index >= len(ctx.Session.EquipSwitch.Loadouts) {
		return
	}
	desired := ctx.Session.EquipSwitch.Loadouts[index].Slots
	sendLoadoutChanges(ctx.Network, session.LiveSwitchSlots(ctx.Session), desired, wear)
	persistEquipLoadouts(ctx)
}

func sendLoadoutChanges(sender switchSetSender, live, desired []session.EquipLoadoutSlot, wear bool) {
	if sender == nil {
		return
	}
	delta := session.SwitchDeltaOf(live, desired)
	for _, index := range delta.Remove {
		_ = sender.SendEquipSwitchRemove(index)
	}
	for _, slot := range delta.Add {
		_ = sender.SendEquipSwitchAdd(slot.Index, slot.Position)
	}
	if wear {
		_ = sender.SendEquipSwitchAll()
	}
}

func persistEquipLoadouts(ctx Context) {
	// Loadouts live on the session. WorldMode.uiSettings snapshots them
	// into local UI settings on the regular save path.
}

func (w *EquipmentWindow) refresh(ctx Context, itemInfo *ItemWindows, cart *CartWindow) {
	if w == nil || !w.IsOpen() {
		return
	}
	if itemInfo == nil {
		itemInfo = w.itemInfo
	}
	if cart == nil {
		cart = w.cart
	}
	w.SetSize(gearWindowSize())
	w.SetContent(w.widgetTree(ctx, itemInfo, cart))
	w.Publish(ctx)
}
