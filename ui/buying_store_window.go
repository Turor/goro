package ui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/gogpu/ui/core/textfield"
	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/session"
	"github.com/kivutar/goro/ui/rotheme"
)

type buyingStoreMode int

const (
	buyingStoreClosed buyingStoreMode = iota
	buyingStoreSetup
	buyingStoreOwn
	buyingStoreSell
)

// buyingStoreRow is one wanted item in the setup form; amount and price
// are kept as typed text until Open.
type buyingStoreRow struct {
	ItemID uint32
	Amount string
	Price  string
}

// BuyingStoreWindow covers the three buying store screens: setting up a
// store after ALL_BUYING_STORE (0x0810 -> 0x0811), watching your own store
// (0x0813, 0x09E6, 0x081A) and selling to another player's store (0x0818 ->
// 0x0819, 0x081C, 0x0824).
type BuyingStoreWindow struct {
	Window
	mode    buyingStoreMode
	message string

	// setup
	slots     int
	name      string
	zenyLimit string
	rows      []buyingStoreRow
	pickPage  int
	pending   bool

	// own store / another player's store
	ownerAID uint32
	storeID  uint32
	limit    uint32
	items    []network.BuyingStoreItem
	sellQty  map[uint32]string
	sold     map[uint16]uint32 // wire index -> item id of the last sale offer
}

func (w *BuyingStoreWindow) Mode() buyingStoreMode { return w.mode }

// StoreName is the name sent with the last Open.
func (w *BuyingStoreWindow) StoreName() string { return strings.TrimSpace(w.name) }

func (w *BuyingStoreWindow) open(ctx Context, mode buyingStoreMode) {
	w.EnsureWindow(buyingStoreW, buyingStoreH)
	w.mode = mode
	if !w.IsOpen() {
		w.Window.Open(ctx, w.widgetTree(ctx))
		w.OnLayoutReload(func() {
			w.SetSize(buyingStoreW, buyingStoreH)
			w.SetContent(w.widgetTree(w.ctx))
		})
	}
	w.refresh(ctx)
}

func (w *BuyingStoreWindow) refresh(ctx Context) {
	if w.IsOpen() {
		w.SetContent(w.widgetTree(ctx))
		w.Publish(ctx)
	}
}

// OpenSetup answers 0x0810: the server allows a store with slots items.
func (w *BuyingStoreWindow) OpenSetup(ctx Context, slots uint8) {
	w.slots = int(slots)
	if w.slots <= 0 || w.slots > network.BuyingStoreMaxSlots {
		w.slots = network.BuyingStoreMaxSlots
	}
	w.rows = nil
	w.pickPage = 0
	w.pending = false
	w.message = ""
	if w.zenyLimit == "" && ctx.Session != nil {
		w.zenyLimit = strconv.FormatInt(ctx.Session.Inventory.Zeny, 10)
	}
	w.open(ctx, buyingStoreSetup)
}

// AddRow adds an inventory item to the wanted list; Hercules only accepts
// items the buyer already carries.
func (w *BuyingStoreWindow) AddRow(ctx Context, itemID uint32) {
	if w.mode != buyingStoreSetup || itemID == 0 {
		return
	}
	if len(w.rows) >= w.slots {
		w.message = fmt.Sprintf("A buying store holds at most %d items.", w.slots)
		w.refresh(ctx)
		return
	}
	for _, r := range w.rows {
		if r.ItemID == itemID {
			return
		}
	}
	w.rows = append(w.rows, buyingStoreRow{ItemID: itemID, Amount: "1", Price: "1"})
	w.message = ""
	w.refresh(ctx)
}

func (w *BuyingStoreWindow) RemoveRow(ctx Context, itemID uint32) {
	for i, r := range w.rows {
		if r.ItemID == itemID {
			w.rows = append(w.rows[:i], w.rows[i+1:]...)
			break
		}
	}
	w.refresh(ctx)
}

func (w *BuyingStoreWindow) setRow(itemID uint32, amount, price *string) {
	for i := range w.rows {
		if w.rows[i].ItemID != itemID {
			continue
		}
		if amount != nil {
			w.rows[i].Amount = *amount
		}
		if price != nil {
			w.rows[i].Price = *price
		}
	}
}

// setupItems validates the form the way buyingstore_create does and
// returns the packet rows.
func (w *BuyingStoreWindow) setupItems(ctx Context) (uint32, []network.BuyingStoreItem, string) {
	if w.StoreName() == "" {
		return 0, nil, "Enter a store name."
	}
	if len(w.rows) == 0 {
		return 0, nil, "Add at least one item to buy."
	}
	limit, _ := strconv.ParseUint(w.zenyLimit, 10, 32)
	if limit == 0 {
		return 0, nil, "Enter a zeny limit."
	}
	if ctx.Session != nil && int64(limit) > ctx.Session.Inventory.Zeny {
		return 0, nil, "The zeny limit is more than you carry."
	}
	items := make([]network.BuyingStoreItem, 0, len(w.rows))
	for _, r := range w.rows {
		amount, _ := strconv.ParseUint(r.Amount, 10, 16)
		price, _ := strconv.ParseUint(r.Price, 10, 32)
		if amount == 0 || price == 0 {
			return 0, nil, fmt.Sprintf("Set an amount and a price for %s.", marketItemName(ctx, r.ItemID))
		}
		items = append(items, network.BuyingStoreItem{ItemID: r.ItemID, Amount: uint16(amount), Price: uint32(price)})
	}
	return uint32(limit), items, ""
}

func (w *BuyingStoreWindow) SubmitOpen(ctx Context) {
	limit, items, problem := w.setupItems(ctx)
	if problem != "" {
		w.message = problem
		w.refresh(ctx)
		return
	}
	if ctx.Network != nil {
		_ = ctx.Network.SendBuyingStoreOpen(limit, true, w.StoreName(), items)
	}
	w.pending = true
	w.message = "Opening the store..."
	w.refresh(ctx)
}

func (w *BuyingStoreWindow) CancelSetup(ctx Context) {
	if ctx.Network != nil && w.mode == buyingStoreSetup {
		_ = ctx.Network.SendBuyingStoreOpen(0, false, "", nil)
	}
	w.closeWindow(ctx)
}

// ApplyOpenFailed handles 0x0812. Hercules drops the setup on failure, so
// the skill has to be used again.
func (w *BuyingStoreWindow) ApplyOpenFailed(ctx Context, f network.BuyingStoreOpenFailed) string {
	w.pending = false
	msg := buyingStoreOpenError(f)
	w.message = msg
	w.mode = buyingStoreClosed
	w.closeWindow(ctx)
	return msg
}

func buyingStoreOpenError(f network.BuyingStoreOpenFailed) string {
	switch f.Result {
	case 2:
		return fmt.Sprintf("Buying store not opened: the wanted items would weigh too much (%d).", f.Weight/10)
	case 9:
		return "Buying store not opened: nothing to buy."
	case 10:
		return "You can't open a buying store here."
	default:
		return "Failed to open the buying store."
	}
}

// ApplyList shows 0x0813 (own store opened) or 0x0818 (another store).
func (w *BuyingStoreWindow) ApplyList(ctx Context, list network.BuyingStoreList) {
	w.ownerAID = list.OwnerAID
	w.storeID = list.StoreID
	w.limit = list.ZenyLimit
	w.items = append([]network.BuyingStoreItem(nil), list.Items...)
	w.message = ""
	w.pending = false
	if list.Own {
		w.open(ctx, buyingStoreOwn)
		return
	}
	w.sellQty = map[uint32]string{}
	w.sold = map[uint16]uint32{}
	for _, it := range w.items {
		if have := w.carried(ctx, it.ItemID); have > 0 {
			n := have
			if int(it.Amount) < n {
				n = int(it.Amount)
			}
			w.sellQty[it.ItemID] = strconv.Itoa(n)
		}
	}
	w.open(ctx, buyingStoreSell)
}

// ApplyUpdate handles 0x09E6 on the buyer: Amount items were just bought
// for Zeny (buyingstore_trade passes the traded amount, not what is left).
func (w *BuyingStoreWindow) ApplyUpdate(ctx Context, u network.BuyingStoreUpdate) string {
	w.limit = u.ZenyLimit
	for i := range w.items {
		if w.items[i].ItemID != u.ItemID {
			continue
		}
		if w.items[i].Amount > u.Amount {
			w.items[i].Amount -= u.Amount
		} else {
			w.items[i].Amount = 0
		}
	}
	w.refresh(ctx)
	return fmt.Sprintf("Bought %d x %s for %d z.", u.Amount, marketItemName(ctx, u.ItemID), u.Zeny)
}

// StoreGone closes the sell window when the store being sold to closes.
func (w *BuyingStoreWindow) StoreGone(ctx Context, ownerAID uint32) string {
	if w.mode != buyingStoreSell || w.ownerAID != ownerAID || !w.IsOpen() {
		return ""
	}
	w.closeWindow(ctx)
	return "The buying store closed."
}

// ApplyClosed handles 0x081A: the store closed itself after a sale.
func (w *BuyingStoreWindow) ApplyClosed(ctx Context, result uint16) string {
	w.closeWindow(ctx)
	if result == 3 {
		return "Buying store closed: the zeny limit was reached."
	}
	return "Buying store closed: everything was bought."
}

func (w *BuyingStoreWindow) CloseOwnStore(ctx Context) {
	if ctx.Network != nil {
		_ = ctx.Network.SendBuyingStoreClose()
	}
	if ctx.World != nil && ctx.World.Player.BuyingStore {
		ctx.World.Player.Vending = false
		ctx.World.Player.VendingName = ""
		ctx.World.Player.BuyingStore = false
	}
	w.closeWindow(ctx)
}

// Sell offers one wanted item to the store.
func (w *BuyingStoreWindow) Sell(ctx Context, itemID uint32) {
	if w.mode != buyingStoreSell {
		return
	}
	amount, _ := strconv.Atoi(w.sellQty[itemID])
	if amount <= 0 {
		w.message = "Enter how many to sell."
		w.refresh(ctx)
		return
	}
	var offer []network.BuyingStoreSellItem
	left := amount
	for _, inv := range w.sellable(ctx, itemID) {
		if left <= 0 {
			break
		}
		n := inv.Amount
		if n > left {
			n = left
		}
		offer = append(offer, network.BuyingStoreSellItem{Index: inv.Index, ItemID: itemID, Amount: uint16(n)})
		w.sold[inv.Index] = itemID
		left -= n
	}
	if len(offer) == 0 {
		w.message = fmt.Sprintf("You don't carry any %s.", marketItemName(ctx, itemID))
		w.refresh(ctx)
		return
	}
	if ctx.Network != nil {
		_ = ctx.Network.SendBuyingStoreTrade(w.ownerAID, w.storeID, offer)
	}
	w.message = ""
	w.refresh(ctx)
}

// ApplySold handles 0x081C on the seller.
func (w *BuyingStoreWindow) ApplySold(ctx Context, s network.BuyingStoreSold) string {
	itemID := w.sold[s.Index]
	if itemID == 0 && ctx.Session != nil {
		for _, inv := range ctx.Session.Inventory.Items {
			if inv.Index == s.Index {
				itemID = inv.ItemID
			}
		}
	}
	for i := range w.items {
		if w.items[i].ItemID == itemID {
			if int(w.items[i].Amount) > int(s.Amount) {
				w.items[i].Amount -= s.Amount
			} else {
				w.items[i].Amount = 0
			}
			w.sellQty[itemID] = ""
		}
	}
	w.refresh(ctx)
	name := "item"
	if itemID != 0 {
		name = marketItemName(ctx, itemID)
	}
	return fmt.Sprintf("Sold %d x %s for %d z.", s.Amount, name, int64(s.Amount)*int64(s.Price))
}

// ApplySellFailed handles 0x0824.
func (w *BuyingStoreWindow) ApplySellFailed(ctx Context, f network.BuyingStoreSellFailed) string {
	var msg string
	switch f.Result {
	case 6:
		msg = fmt.Sprintf("The buyer doesn't want that many %s.", marketItemName(ctx, f.ItemID))
	case 7:
		msg = "The buyer can't pay for that."
	default:
		msg = "The deal failed."
	}
	w.message = msg
	w.refresh(ctx)
	return msg
}

func (w *BuyingStoreWindow) closeWindow(ctx Context) {
	w.mode = buyingStoreClosed
	w.pending = false
	w.Close()
	w.Publish(ctx)
}

func (w *BuyingStoreWindow) Update(ctx Context) bool {
	w.EnsureWindow(buyingStoreW, buyingStoreH)
	if !w.IsOpen() {
		return false
	}
	consumed := w.Window.Update(ctx)
	w.Publish(ctx)
	return consumed
}

func (w *BuyingStoreWindow) carried(ctx Context, itemID uint32) int {
	n := 0
	for _, inv := range w.sellable(ctx, itemID) {
		n += inv.Amount
	}
	return n
}

// sellable lists carried, unequipped stacks of itemID.
func (w *BuyingStoreWindow) sellable(ctx Context, itemID uint32) []session.InventoryItem {
	if ctx.Session == nil {
		return nil
	}
	var out []session.InventoryItem
	for _, inv := range ctx.Session.Inventory.Items {
		if inv.ItemID == itemID && inv.Amount > 0 && !inv.Equipped && inv.WearLocation == 0 {
			out = append(out, inv)
		}
	}
	return out
}

// pickable lists distinct carried item ids not yet on the wanted list.
func (w *BuyingStoreWindow) pickable(ctx Context) []session.InventoryItem {
	if ctx.Session == nil {
		return nil
	}
	seen := map[uint32]struct{}{}
	for _, r := range w.rows {
		seen[r.ItemID] = struct{}{}
	}
	var out []session.InventoryItem
	for _, inv := range ctx.Session.Inventory.Items {
		if inv.ItemID == 0 || inv.Amount <= 0 || inv.Equipped || inv.WearLocation != 0 {
			continue
		}
		if _, ok := seen[inv.ItemID]; ok {
			continue
		}
		seen[inv.ItemID] = struct{}{}
		out = append(out, inv)
	}
	return out
}

func (w *BuyingStoreWindow) widgetTree(ctx Context) widget.Widget {
	title := "Buying Store"
	var content widget.Widget
	var footer []widget.Widget
	switch w.mode {
	case buyingStoreSetup:
		title = "Open Buying Store"
		content = w.setupForm(ctx)
		footer = []widget.Widget{
			rotheme.Button("Cancel", func() { w.CancelSetup(ctx) }),
			rotheme.Button("Open", func() { w.SubmitOpen(ctx) }),
		}
	case buyingStoreOwn:
		title = "My Buying Store"
		content = w.ownView(ctx)
		footer = []widget.Widget{rotheme.Button("Close store", func() { w.CloseOwnStore(ctx) })}
	default:
		content = w.sellView(ctx)
		footer = []widget.Widget{rotheme.Button("Close", func() { w.closeWindow(ctx) })}
	}
	onClose := func() { w.closeWindow(ctx) }
	if w.mode == buyingStoreSetup {
		onClose = func() { w.CancelSetup(ctx) }
	}
	return Win(
		Title(title),
		CloseButton(true),
		OnClose(onClose),
		Size(float32(buyingStoreW), float32(buyingStoreH)),
		Content(content),
		Footer(footer...),
	)
}

func (w *BuyingStoreWindow) labelled(label string, field widget.Widget) widget.Widget {
	return primitives.HBox(primitives.Box(rotheme.Label(label)).Width(float32(buyingStoreLabelW)), primitives.Expanded(field)).Height(float32(buyingStoreRowH))
}

func (w *BuyingStoreWindow) setupForm(ctx Context) widget.Widget {
	name := rotheme.TextField(w.name, textfield.TypeText, func(v string) { w.name = v }, func(string) {}, textfield.MaxLength(79))
	limit := rotheme.TextField(w.zenyLimit, textfield.TypeText, func(v string) { w.zenyLimit = filterDigits(v, 10) }, func(string) {}, textfield.MaxLength(10))
	left := []widget.Widget{}
	if w.message != "" {
		left = append(left, rotheme.Label(w.message))
	}
	left = append(left,
		w.labelled("Name", name),
		w.labelled("Zeny limit", limit),
		rotheme.Label(fmt.Sprintf("Buying %d/%d  (amount, price each)", len(w.rows), w.slots)),
	)
	for _, r := range w.rows {
		r := r
		amount := rotheme.TextField(r.Amount, textfield.TypeText, func(v string) {
			v = filterDigits(v, 5)
			w.setRow(r.ItemID, &v, nil)
		}, func(string) {}, textfield.MaxLength(5))
		price := rotheme.TextField(r.Price, textfield.TypeText, func(v string) {
			v = filterDigits(v, 9)
			w.setRow(r.ItemID, nil, &v)
		}, func(string) {}, textfield.MaxLength(9))
		left = append(left, primitives.HBox(
			primitives.Expanded(rotheme.Label(marketItemName(ctx, r.ItemID))),
			primitives.Box(amount).Width(float32(buyingStoreFieldW)),
			primitives.Box(price).Width(float32(buyingStoreFieldW)),
			rotheme.Button("x", func() { w.RemoveRow(ctx, r.ItemID) }),
		).Height(float32(buyingStoreRowH)).Gap(float32(buyingStoreGap)))
	}
	pick := w.pickable(ctx)
	rows := buyingStorePick
	pages := (len(pick) + rows - 1) / rows
	if pages < 1 {
		pages = 1
	}
	if w.pickPage >= pages {
		w.pickPage = pages - 1
	}
	start := w.pickPage * rows
	end := start + rows
	if end > len(pick) {
		end = len(pick)
	}
	right := []widget.Widget{rotheme.Label("Your items")}
	for _, inv := range pick[start:end] {
		inv := inv
		right = append(right, primitives.HBox(
			primitives.Expanded(rotheme.Label(inventoryItemDisplayName(ctx.Resources, inv))),
			rotheme.Button("Add", func() { w.AddRow(ctx, inv.ItemID) }),
		).Height(float32(buyingStoreRowH)))
	}
	right = append(right, primitives.HBox(
		rotheme.Button("<", func() {
			if w.pickPage > 0 {
				w.pickPage--
				w.refresh(ctx)
			}
		}),
		primitives.Expanded(rotheme.Label(fmt.Sprintf("Page %d/%d", w.pickPage+1, pages))),
		rotheme.Button(">", func() {
			if w.pickPage+1 < pages {
				w.pickPage++
				w.refresh(ctx)
			}
		}),
	).Height(float32(buyingStoreRowH)))
	return primitives.HBox(
		primitives.Expanded(primitives.Box(left...).Gap(float32(buyingStoreGap))),
		primitives.Expanded(primitives.Box(right...).Gap(float32(buyingStoreGap))),
	).Padding(float32(buyingStorePad)).Gap(float32(buyingStoreGap))
}

func (w *BuyingStoreWindow) ownView(ctx Context) widget.Widget {
	rows := []widget.Widget{}
	if w.message != "" {
		rows = append(rows, rotheme.Label(w.message))
	}
	rows = append(rows,
		rotheme.Label(w.StoreName()),
		rotheme.Label(fmt.Sprintf("Zeny limit left: %d z", w.limit)),
	)
	for _, it := range w.items {
		rows = append(rows, rotheme.Label(fmt.Sprintf("%s  x%d  at %d z", marketItemName(ctx, it.ItemID), it.Amount, it.Price)))
	}
	return primitives.Box(rows...).Padding(float32(buyingStorePad)).Gap(float32(buyingStoreGap))
}

func (w *BuyingStoreWindow) sellView(ctx Context) widget.Widget {
	rows := []widget.Widget{}
	if w.message != "" {
		rows = append(rows, rotheme.Label(w.message))
	}
	rows = append(rows, rotheme.Label(fmt.Sprintf("The buyer can spend up to %d z.", w.limit)))
	for _, it := range w.items {
		it := it
		have := w.carried(ctx, it.ItemID)
		label := rotheme.Label(fmt.Sprintf("%s  wants %d at %d z  (you have %d)", marketItemName(ctx, it.ItemID), it.Amount, it.Price, have))
		if have == 0 || it.Amount == 0 {
			rows = append(rows, primitives.HBox(primitives.Expanded(label)).Height(float32(buyingStoreRowH)))
			continue
		}
		qty := rotheme.TextField(w.sellQty[it.ItemID], textfield.TypeText, func(v string) { w.sellQty[it.ItemID] = filterDigits(v, 5) }, func(string) {}, textfield.MaxLength(5))
		rows = append(rows, primitives.HBox(
			primitives.Expanded(label),
			primitives.Box(qty).Width(float32(buyingStoreFieldW)),
			rotheme.Button("Sell", func() { w.Sell(ctx, it.ItemID) }),
		).Height(float32(buyingStoreRowH)).Gap(float32(buyingStoreGap)))
	}
	return primitives.Box(rows...).Padding(float32(buyingStorePad)).Gap(float32(buyingStoreGap))
}
