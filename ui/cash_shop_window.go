package ui

import (
	"fmt"
	"strconv"

	"github.com/gogpu/ui/core/textfield"
	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/ui/rotheme"
)

// CashShopWindow is the Hercules cash shop: open asks for the points
// (0x0B6D -> 0x0B6E) and the catalog (0x08C9 -> one 0x08CA per non-empty
// tab); Buy sends 0x0848 and each item gets a 0x0849 result.
type CashShopWindow struct {
	Window
	loaded  bool
	cash    uint32
	kafra   uint32
	tabs    [network.CashShopTabs][]network.CashShopItem
	tab     int
	page    int
	amounts map[uint32]string
	usePts  string
	message string
}

func (w *CashShopWindow) Toggle(ctx Context) {
	if w.IsOpen() {
		w.CloseShop(ctx)
		return
	}
	w.OpenShop(ctx)
}

func (w *CashShopWindow) OpenShop(ctx Context) {
	w.EnsureWindow(cashShopW, cashShopH)
	w.message = ""
	w.loaded = false
	w.tabs = [network.CashShopTabs][]network.CashShopItem{}
	w.amounts = map[uint32]string{}
	w.page = 0
	w.Window.Open(ctx, w.widgetTree(ctx))
	w.OnLayoutReload(func() {
		w.SetSize(cashShopW, cashShopH)
		w.SetContent(w.widgetTree(w.ctx))
	})
	if ctx.Network != nil {
		_ = ctx.Network.SendCashShopOpen(uint32(w.tab))
		_ = ctx.Network.SendCashShopSchedule()
	}
	w.Publish(ctx)
}

func (w *CashShopWindow) CloseShop(ctx Context) {
	if ctx.Network != nil {
		_ = ctx.Network.SendCashShopClose()
	}
	w.Close()
	w.Publish(ctx)
}

func (w *CashShopWindow) refresh(ctx Context) {
	if w.IsOpen() {
		w.SetContent(w.widgetTree(ctx))
		w.Publish(ctx)
	}
}

// ApplyOpen handles 0x0B6E (cash and free points).
func (w *CashShopWindow) ApplyOpen(ctx Context, o network.CashShopOpen) {
	w.cash, w.kafra = o.CashPoints, o.KafraPoints
	if int(o.Tab) < network.CashShopTabs {
		w.tab = int(o.Tab)
	}
	w.refresh(ctx)
}

// ApplySchedule stores one tab of the catalog (0x08CA).
func (w *CashShopWindow) ApplySchedule(ctx Context, s network.CashShopSchedule) {
	if int(s.Tab) >= network.CashShopTabs {
		return
	}
	w.tabs[s.Tab] = append([]network.CashShopItem(nil), s.Items...)
	if !w.loaded {
		w.loaded = true
		if len(w.tabs[w.tab]) == 0 {
			w.tab = int(s.Tab)
		}
	}
	w.refresh(ctx)
}

func (w *CashShopWindow) SelectTab(ctx Context, tab int) {
	if tab < 0 || tab >= network.CashShopTabs {
		return
	}
	w.tab, w.page = tab, 0
	w.refresh(ctx)
}

func (w *CashShopWindow) pageCount() int {
	rows := cashShopRows
	if rows < 1 {
		rows = 1
	}
	n := (len(w.tabs[w.tab]) + rows - 1) / rows
	if n < 1 {
		n = 1
	}
	return n
}

func (w *CashShopWindow) pageItems() []network.CashShopItem {
	items := w.tabs[w.tab]
	if w.page >= w.pageCount() {
		w.page = w.pageCount() - 1
	}
	start := w.page * cashShopRows
	end := start + cashShopRows
	if start > len(items) {
		start = len(items)
	}
	if end > len(items) {
		end = len(items)
	}
	return items[start:end]
}

// buyRequest checks the amount and the points before 0x0848; the server
// does the same check (cash + free points >= price * amount).
func (w *CashShopWindow) buyRequest(ctx Context, item network.CashShopItem) (uint32, network.CashShopBuyItem, string) {
	amount, _ := strconv.ParseUint(w.amountText(item.ItemID), 10, 32)
	if amount == 0 {
		return 0, network.CashShopBuyItem{}, "Enter how many to buy."
	}
	use, _ := strconv.ParseUint(w.usePts, 10, 32)
	if use > uint64(w.kafra) {
		return 0, network.CashShopBuyItem{}, fmt.Sprintf("You only have %d free points.", w.kafra)
	}
	total := uint64(item.Price) * amount
	if uint64(w.cash)+use < total {
		return 0, network.CashShopBuyItem{}, fmt.Sprintf("Not enough cash points: %s costs %d.", marketItemName(ctx, item.ItemID), total)
	}
	if use > total {
		use = total
	}
	return uint32(use), network.CashShopBuyItem{ItemID: item.ItemID, Amount: uint32(amount), Tab: uint16(w.tab)}, ""
}

func (w *CashShopWindow) amountText(itemID uint32) string {
	if v, ok := w.amounts[itemID]; ok {
		return v
	}
	return "1"
}

func (w *CashShopWindow) Buy(ctx Context, item network.CashShopItem) {
	use, req, problem := w.buyRequest(ctx, item)
	if problem != "" {
		w.message = problem
		w.refresh(ctx)
		return
	}
	if ctx.Network != nil {
		_ = ctx.Network.SendCashShopBuy(use, []network.CashShopBuyItem{req})
	}
	w.message = ""
	w.refresh(ctx)
}

// ApplyBuyAck handles 0x0849 and returns the chat line.
func (w *CashShopWindow) ApplyBuyAck(ctx Context, a network.CashShopBuyAck) string {
	w.cash, w.kafra = a.CashPoints, a.KafraPoints
	if v, _ := strconv.ParseUint(w.usePts, 10, 32); v > uint64(w.kafra) {
		w.usePts = ""
	}
	w.message = cashShopBuyMessage(ctx, a)
	w.refresh(ctx)
	return w.message
}

func cashShopBuyMessage(ctx Context, a network.CashShopBuyAck) string {
	name := marketItemName(ctx, a.ItemID)
	switch a.Result {
	case network.CashShopBuySuccess:
		return fmt.Sprintf("Bought %s. Cash points left: %d.", name, a.CashPoints)
	case network.CashShopBuyShortCash:
		return "Not enough cash points."
	case network.CashShopBuyUnknownItem:
		return "That item is not sold here."
	case network.CashShopBuyWeight:
		return "You can't carry that much weight."
	case network.CashShopBuyItemCount:
		return "Your inventory is full."
	case network.CashShopBuyRuneOvercount, network.CashShopBuyEachOvercount:
		return fmt.Sprintf("You can't hold any more %s.", name)
	case network.CashShopBuyBusy:
		return "The cash shop is busy. Try again."
	default:
		return "The purchase failed."
	}
}

func (w *CashShopWindow) Update(ctx Context) bool {
	w.EnsureWindow(cashShopW, cashShopH)
	if !w.IsOpen() {
		return false
	}
	consumed := w.Window.Update(ctx)
	w.Publish(ctx)
	return consumed
}

func (w *CashShopWindow) widgetTree(ctx Context) widget.Widget {
	return Win(
		Title("Cash Shop"),
		CloseButton(true),
		OnClose(func() { w.CloseShop(ctx) }),
		Size(float32(cashShopW), float32(cashShopH)),
		Content(w.content(ctx)),
		Footer(rotheme.Button("Close", func() { w.CloseShop(ctx) })),
	)
}

func (w *CashShopWindow) content(ctx Context) widget.Widget {
	tabs := make([]widget.Widget, 0, network.CashShopTabs)
	for i, name := range network.CashShopTabNames {
		i := i
		label := name
		if i == w.tab {
			label = "[" + name + "]"
		}
		tabs = append(tabs, primitives.Expanded(rotheme.Button(label, func() { w.SelectTab(ctx, i) })))
	}
	use := rotheme.TextField(w.usePts, textfield.TypeText, func(v string) { w.usePts = filterDigits(v, 9) }, func(string) {}, textfield.MaxLength(9))
	rows := []widget.Widget{
		primitives.HBox(tabs...).Height(float32(cashShopRowH)).Gap(float32(cashShopGap)),
		primitives.HBox(
			primitives.Expanded(rotheme.Label(fmt.Sprintf("Cash points: %d   Free points: %d", w.cash, w.kafra))),
			primitives.Box(rotheme.Label("Use free points")).Width(float32(cashShopLabelW)),
			primitives.Box(use).Width(float32(cashShopFieldW)),
		).Height(float32(cashShopRowH)).Gap(float32(cashShopGap)),
	}
	if w.message != "" {
		rows = append(rows, rotheme.Label(w.message))
	}
	items := w.pageItems()
	switch {
	case !w.loaded:
		rows = append(rows, rotheme.Label("Loading the catalog..."))
	case len(items) == 0:
		rows = append(rows, rotheme.Label("Nothing in this tab."))
	}
	for _, it := range items {
		it := it
		amount := rotheme.TextField(w.amountText(it.ItemID), textfield.TypeText, func(v string) { w.amounts[it.ItemID] = filterDigits(v, 5) }, func(string) {}, textfield.MaxLength(5))
		rows = append(rows, primitives.HBox(
			primitives.Expanded(rotheme.Label(fmt.Sprintf("%s  %d cash", marketItemName(ctx, it.ItemID), it.Price))),
			primitives.Box(amount).Width(float32(cashShopFieldW)),
			rotheme.Button("Buy", func() { w.Buy(ctx, it) }),
		).Height(float32(cashShopRowH)).Gap(float32(cashShopGap)))
	}
	rows = append(rows, primitives.HBox(
		rotheme.Button("<", func() {
			if w.page > 0 {
				w.page--
				w.refresh(ctx)
			}
		}),
		primitives.Expanded(rotheme.Label(fmt.Sprintf("Page %d/%d", w.page+1, w.pageCount()))),
		rotheme.Button(">", func() {
			if w.page+1 < w.pageCount() {
				w.page++
				w.refresh(ctx)
			}
		}),
	).Height(float32(cashShopRowH)))
	return primitives.Box(rows...).Padding(float32(cashShopPad)).Gap(float32(cashShopGap))
}
