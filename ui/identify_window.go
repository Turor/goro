package ui

import (
	"image"
	"slices"

	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/state"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/glog"
	"github.com/kivutar/goro/input"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/res"
	"github.com/kivutar/goro/session"
	"github.com/kivutar/goro/ui/rotheme"
)

const identifyCancelIndex = uint16(0xFFFF)

type IdentifyWindow struct {
	Window
	scrollY            state.Signal[float32]
	selected           session.InventoryItem
	indexes            []uint16
	snapshot           []session.InventoryItem
	itemList           itemDialogList
	icons              map[identifyItemIconKey]image.Image
	iconMiss           map[identifyItemIconKey]struct{}
	openedFrame        uint64
	ignoreMouseUntilUp bool
}

type identifyItemIconKey struct {
	itemID     uint32
	identified bool
}

func (w *IdentifyWindow) OpenList(ctx Context, list network.ItemIdentifyList) {
	w.armOpenInput(ctx)
	w.EnsureWindow(identifyWindowWidth, identifyWindowHeight)
	w.SetSize(identifyWindowWidth, identifyWindowHeight)
	w.indexes = append(w.indexes[:0], list.Indexes...)
	w.selected = session.InventoryItem{}
	w.ensureScrollSignal().Set(0)
	w.ClampScroll(ctx.Session)
	if len(w.items(ctx.Session)) == 0 {
		w.Close()
		w.Publish(ctx)
		return
	}
	w.snapshot = w.items(ctx.Session)
	w.Open(ctx, w.widgetTree(ctx))
	w.OnLayoutReload(func() {
		w.SetSize(identifyWindowWidth, identifyWindowHeight)
		w.SetContent(w.widgetTree(ctx))
	})
	w.Publish(ctx)
}

func (w *IdentifyWindow) Update(ctx Context) bool {
	w.EnsureWindow(identifyWindowWidth, identifyWindowHeight)
	if !w.IsOpen() {
		return false
	}
	if ctx.Input == nil {
		w.Publish(ctx)
		return true
	}
	w.ClampScroll(ctx.Session)
	snapshot := w.items(ctx.Session)
	if !slices.Equal(snapshot, w.snapshot) {
		w.snapshot = snapshot
		w.SetContent(w.widgetTree(ctx))
	}
	if w.suppressOpenInput(ctx) {
		w.Publish(ctx)
		return true
	}
	consumed := w.Window.Update(ctx)
	w.Publish(ctx)
	return consumed
}

func (w *IdentifyWindow) widgetTree(ctx Context) widget.Widget {
	return Win(
		Title("Item Appraisal"),
		CloseButton(true),
		OnClose(func() {
			if w.suppressOpenInput(ctx) {
				return
			}
			w.cancel(ctx)
			w.Publish(ctx)
		}),
		Size(float32(identifyWindowWidth), float32(identifyWindowHeight)),
		Content(
			primitives.Box(w.identifyTableWidget(ctx)).
				Height(identifyTableHeight()).
				Background(rotheme.Default.Colors.PanelBody),
		),
		Footer(
			primitives.Expanded(primitives.Box()),
			rotheme.Button("Cancel", func() {
				if w.suppressOpenInput(ctx) {
					return
				}
				w.cancel(ctx)
				w.Publish(ctx)
			}),
			rotheme.Button("OK", func() {
				if w.suppressOpenInput(ctx) {
					return
				}
				w.identifySelected(ctx)
				w.Publish(ctx)
			}),
		),
	)
}

func (w *IdentifyWindow) identifyTableWidget(ctx Context) *rotheme.TableViewWidget {
	items := w.items(ctx.Session)
	return itemTableView(
		w.identifyTableRows(ctx, items),
		"Item",
		float32(identifyRowH),
		float32(identifyTableHeaderH),
		"No unidentified equipment",
		w.ensureScrollSignal(),
		w.selectedRow(items),
		func(row int) {
			w.selected = items[row]
		},
	)
}

func (w *IdentifyWindow) ClampScroll(s *session.Session) {
	items := w.items(s)
	if w.selectedRow(items) < 0 {
		w.selected = session.InventoryItem{}
	}
	scroll := w.ensureScrollSignal()
	maxScroll := scaledScrollMax(maxInt(0, len(items)-identifyRows)*identifyRowH, 0, w.elementScale())
	switch value := scroll.Get(); {
	case value < 0:
		scroll.Set(0)
	case value > maxScroll:
		scroll.Set(maxScroll)
	}
}

func (w *IdentifyWindow) selectedRow(items []session.InventoryItem) int {
	if w.selected.Index == 0 {
		return -1
	}
	for row, item := range items {
		// The displayed item may have been identified, removed or replaced.
		if item == w.selected {
			return row
		}
	}
	return -1
}

func (w *IdentifyWindow) identifyTableRows(ctx Context, items []session.InventoryItem) []itemTableRow {
	rows := make([]itemTableRow, len(items))
	for i, item := range items {
		name := ItemDisplayName(ctx.Resources, item)
		rows[i] = itemTableRow{
			name: name,
			icon: w.itemIconImage(ctx.Resources, item),
		}
	}
	return rows
}

func (w *IdentifyWindow) itemIconImage(manager *res.Manager, item session.InventoryItem) image.Image {
	if manager == nil || item.ItemID == 0 {
		return nil
	}
	key := identifyItemIconKey{itemID: item.ItemID, identified: item.Identified}
	if w.icons != nil {
		if img := w.icons[key]; img != nil {
			return ApplyIconUpscaling(manager, img)
		}
	}
	if _, ok := w.iconMiss[key]; ok {
		return nil
	}
	resourceName, ok := manager.ItemResourceName(int(item.ItemID), item.Identified)
	if !ok {
		w.markIconMiss(key)
		return nil
	}
	img, _, err := res.LoadImageExact(manager, res.ItemIconTextureCandidates(resourceName))
	if err != nil {
		w.markIconMiss(key)
		return nil
	}
	if w.icons == nil {
		w.icons = make(map[identifyItemIconKey]image.Image)
	}
	w.icons[key] = img
	return ApplyIconUpscaling(manager, img)
}

func (w *IdentifyWindow) markIconMiss(key identifyItemIconKey) {
	if w.iconMiss == nil {
		w.iconMiss = make(map[identifyItemIconKey]struct{})
	}
	w.iconMiss[key] = struct{}{}
}

func (w *IdentifyWindow) items(s *session.Session) []session.InventoryItem {
	return w.itemList.get(s, w.indexes, true)
}

func (w *IdentifyWindow) identifySelected(ctx Context) {
	if !w.IsOpen() {
		return
	}
	items := w.items(ctx.Session)
	if w.selectedRow(items) < 0 {
		w.selected = session.InventoryItem{}
		return
	}
	item := w.selected
	if ctx.Network == nil {
		glog.Warnf("identify failed: not connected")
		return
	}
	if err := ctx.Network.SendItemIdentify(item.Index); err != nil {
		glog.Warnf("identify failed: %v", err)
		return
	}
	w.Close()
	glog.Debugf("identify requested index=%d item=%d", item.Index, item.ItemID)
}

func (w *IdentifyWindow) cancel(ctx Context) {
	if !w.IsOpen() {
		return
	}
	if ctx.Network != nil {
		if err := ctx.Network.SendItemIdentify(identifyCancelIndex); err != nil {
			glog.Warnf("identify cancel failed: %v", err)
			return
		}
	}
	w.Close()
}

func (w *IdentifyWindow) armOpenInput(ctx Context) {
	w.openedFrame = 0
	w.ignoreMouseUntilUp = false
	if ctx.Input == nil {
		return
	}
	w.openedFrame = ctx.Input.FrameID()
	if ctx.Input.MousePressed(input.MouseButtonLeft) {
		w.ignoreMouseUntilUp = true
	}
}

// suppressOpenInput ignores the click or key that used a Magnifier (or the
// Identify skill) so that leftover mouse-up cannot cancel or confirm the
// picker on the frame it opens, including a following release after a
// double-click.
func (w *IdentifyWindow) suppressOpenInput(ctx Context) bool {
	if ctx.Input == nil {
		return false
	}
	if ctx.Input.FrameID() == w.openedFrame {
		return true
	}
	if !w.ignoreMouseUntilUp {
		return false
	}
	if ctx.Input.MousePressed(input.MouseButtonLeft) || ctx.Input.MouseJustReleased(input.MouseButtonLeft) {
		return true
	}
	w.ignoreMouseUntilUp = false
	return false
}

func (w *IdentifyWindow) ensureScrollSignal() state.Signal[float32] {
	if w.scrollY == nil {
		w.scrollY = state.NewSignal[float32](0)
	}
	return w.scrollY
}

func identifyTableHeight() float32 {
	return float32(identifyTableHeaderH + identifyRows*identifyRowH)
}

func findInventoryItemByIndex(s *session.Session, index uint16) (session.InventoryItem, bool) {
	if s == nil {
		return session.InventoryItem{}, false
	}
	for _, item := range s.Inventory.Items {
		if item.Index == index {
			return item, true
		}
	}
	return session.InventoryItem{}, false
}
