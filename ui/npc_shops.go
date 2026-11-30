package ui

import (
	"fmt"

	"github.com/gogpu/ui/core/textfield"
	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/session"
	"github.com/kivutar/goro/ui/rotheme"
)

type MarketWindow struct {
	Window
	title   string
	items   []network.MarketItem
	message string
}

func (w *MarketWindow) OpenList(ctx Context, items []network.MarketItem) {
	w.title = "NPC Market"
	w.items = items
	w.message = ""
	w.EnsureWindow(marketWindowW, marketWindowH)
	w.Window.Open(ctx, w.widgetTree(ctx))
	w.OnLayoutReload(func() {
		w.SetSize(marketWindowW, marketWindowH)
		w.SetContent(w.widgetTree(w.ctx))
	})
	w.Publish(ctx)
}

func (w *MarketWindow) Update(ctx Context) bool {
	w.EnsureWindow(marketWindowW, marketWindowH)
	if !w.IsOpen() {
		return false
	}
	consumed := w.Window.Update(ctx)
	w.Publish(ctx)
	return consumed
}

// ApplyPurchaseResult handles ZC_NPC_MARKET_PURCHASE_RESULT. On success it
// takes the bought amounts off the shown stock, as Hercules does to the shop
// in npc_market_buylist, and reports the purchase. It returns the console
// line for the caller to print.
func (w *MarketWindow) ApplyPurchaseResult(ctx Context, res network.MarketPurchaseResult) string {
	msg := marketPurchaseMessage(ctx, res)
	if res.Success() {
		for _, bought := range res.Items {
			for i := range w.items {
				if w.items[i].ItemID != bought.ItemID {
					continue
				}
				if uint32(bought.Qty) >= w.items[i].Qty {
					w.items[i].Qty = 0
				} else {
					w.items[i].Qty -= uint32(bought.Qty)
				}
				break
			}
		}
	}
	w.message = msg
	if w.IsOpen() {
		w.SetContent(w.widgetTree(ctx))
		w.Publish(ctx)
	}
	return msg
}

func marketPurchaseMessage(ctx Context, res network.MarketPurchaseResult) string {
	if !res.Success() {
		return "Purchase failed: not enough zeny, too heavy, no inventory space, or out of stock."
	}
	if len(res.Items) == 1 {
		it := res.Items[0]
		return fmt.Sprintf("Bought %d x %s for %d z.", it.Qty, marketItemName(ctx, it.ItemID), uint64(it.Qty)*uint64(it.Price))
	}
	total := uint64(0)
	for _, it := range res.Items {
		total += uint64(it.Qty) * uint64(it.Price)
	}
	return fmt.Sprintf("Purchase complete (%d z).", total)
}

func marketItemName(ctx Context, itemID uint32) string {
	return inventoryItemDisplayName(ctx.Resources, session.InventoryItem{ItemID: itemID, Identified: true, Amount: 1})
}

func (w *MarketWindow) widgetTree(ctx Context) widget.Widget {
	rows := []widget.Widget{}
	if w.message != "" {
		rows = append(rows, rotheme.Label(w.message))
	}
	for _, item := range w.items {
		it := item
		rows = append(rows, primitives.HBox(
			primitives.Expanded(rotheme.Label(fmt.Sprintf("%s  %d z  x%d", marketItemName(ctx, it.ItemID), it.Price, it.Qty))),
			rotheme.Button("Buy", func() {
				if ctx.Network != nil {
					_ = ctx.Network.SendMarketPurchase(it.ItemID, 1)
				}
			}),
		).Height(float32(marketRowH)))
	}
	return Win(
		Title(w.title),
		CloseButton(true),
		OnClose(func() {
			if ctx.Network != nil {
				_ = ctx.Network.SendMarketClose()
			}
			w.Close()
			w.Publish(ctx)
		}),
		Size(float32(marketWindowW), float32(marketWindowH)),
		Content(primitives.Box(rows...).Padding(float32(marketPad)).Gap(float32(marketGap))),
	)
}

type BarterWindow struct {
	Window
	items    []network.BarterItem
	expanded bool
}

func (w *BarterWindow) OpenList(ctx Context, items []network.BarterItem) {
	w.items = items
	w.expanded = len(items) > 0 && items[0].Expanded
	w.EnsureWindow(marketWindowW, marketWindowH)
	w.Window.Open(ctx, w.widgetTree(ctx))
	w.OnLayoutReload(func() {
		w.SetSize(marketWindowW, marketWindowH)
		w.SetContent(w.widgetTree(w.ctx))
	})
	w.Publish(ctx)
}

func (w *BarterWindow) Update(ctx Context) bool {
	w.EnsureWindow(marketWindowW, marketWindowH)
	if !w.IsOpen() {
		return false
	}
	consumed := w.Window.Update(ctx)
	w.Publish(ctx)
	return consumed
}

func (w *BarterWindow) widgetTree(ctx Context) widget.Widget {
	rows := []widget.Widget{}
	for _, item := range w.items {
		it := item
		rows = append(rows, primitives.HBox(
			primitives.Expanded(rotheme.Label(barterRowLabel(it))),
			rotheme.Button("Trade", func() {
				if ctx.Network != nil {
					inv := uint16(0)
					if ctx.Session != nil {
						for _, item := range ctx.Session.Inventory.Items {
							if item.ItemID == it.Currency {
								inv = item.Index
								break
							}
						}
					}
					if it.Expanded {
						_ = ctx.Network.SendExpandedBarterPurchase(it.ItemID, 1, it.Index)
					} else {
						_ = ctx.Network.SendBarterPurchase(it.ItemID, 1, inv, it.Index)
					}
				}
			}),
		).Height(float32(marketRowH)))
	}
	return Win(
		Title("Barter"),
		CloseButton(true),
		OnClose(func() {
			if ctx.Network != nil {
				if w.expanded {
					_ = ctx.Network.SendExpandedBarterClose()
				} else {
					_ = ctx.Network.SendBarterClose()
				}
			}
			w.Close()
			w.Publish(ctx)
		}),
		Size(float32(marketWindowW), float32(marketWindowH)),
		Content(primitives.Box(rows...).Padding(float32(marketPad)).Gap(float32(marketGap))),
	)
}

func barterRowLabel(it network.BarterItem) string {
	if it.Currency == 0 {
		return fmt.Sprintf("#%d x%d for %d Z", it.ItemID, it.Amount, it.Cost)
	}
	return fmt.Sprintf("#%d x%d for #%d x%d", it.ItemID, it.Amount, it.Currency, it.Cost)
}

type ClanWindow struct {
	Window
	info network.ClanInfo
	chat string
}

func (w *ClanWindow) SetInfo(ctx Context, info network.ClanInfo) {
	if info.Name != "" {
		w.info.Name, w.info.Master, w.info.Map, w.info.ID = info.Name, info.Master, info.Map, info.ID
	}
	if info.Total != 0 || info.Online != 0 {
		w.info.Online, w.info.Total = info.Online, info.Total
	}
	w.EnsureWindow(clanWindowW, clanWindowH)
	if !w.IsOpen() {
		w.Window.Open(ctx, w.widgetTree(ctx))
		w.OnLayoutReload(func() {
			w.SetSize(clanWindowW, clanWindowH)
			w.SetContent(w.widgetTree(w.ctx))
		})
	} else {
		w.SetContent(w.widgetTree(ctx))
	}
	w.Publish(ctx)
}

func (w *ClanWindow) Update(ctx Context) bool {
	w.EnsureWindow(clanWindowW, clanWindowH)
	if !w.IsOpen() {
		return false
	}
	consumed := w.Window.Update(ctx)
	w.Publish(ctx)
	return consumed
}

func (w *ClanWindow) widgetTree(ctx Context) widget.Widget {
	field := rotheme.TextField(w.chat, textfield.TypeText, func(v string) { w.chat = v }, func(v string) {
		if ctx.Network != nil && v != "" {
			_ = ctx.Network.SendClanChat(v)
			w.chat = ""
		}
	}, textfield.MaxLength(60))
	return Win(
		Title("Clan"),
		CloseButton(true),
		OnClose(func() { w.Close(); w.Publish(ctx) }),
		Size(float32(clanWindowW), float32(clanWindowH)),
		Content(primitives.Box(
			rotheme.Label(w.info.Name),
			rotheme.Label(fmt.Sprintf("%s  %s", w.info.Master, w.info.Map)),
			rotheme.Label(fmt.Sprintf("%d / %d online", w.info.Online, w.info.Total)),
			primitives.Expanded(field),
		).Padding(float32(clanPad)).Gap(float32(clanGap))),
	)
}
