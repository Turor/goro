package ui

import (
	"fmt"
	"image"
	"sort"
	"strings"

	"github.com/gogpu/ui/core/listview"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/state"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/db"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/res"
	"github.com/kivutar/goro/session"
	"github.com/kivutar/goro/ui/rotheme"
)

// Styling Shop categories, in the order of the official window.
const (
	stylingTabHairStyle = iota
	stylingTabHairColor
	stylingTabClothColor
	stylingTabHeadgear
	stylingTabCount
)

// stylingSlot is one look the server can change in a single request.
type stylingSlot int

const (
	stylingSlotHairStyle stylingSlot = iota
	stylingSlotHairColor
	stylingSlotClothColor
	stylingSlotTop
	stylingSlotMid
	stylingSlotBottom
)

// stylingRow is one choice in a list. Index is the one-based stylist_db
// index the server expects; Goods is the style, palette, or headgear item id.
type stylingRow struct {
	slot    stylingSlot
	goods   int
	index   int
	payment res.StylingPayment
}

// StylingWindow is the renewal Styling Shop (ZC_UI_OPEN type 1). Hercules
// sends every stylist NPC here. Choices preview on the player sprite, are
// priced from the client StylingShopInfo table (the server stylist_db mirrors
// it), and are applied with CZ_REQ_STYLE_CHANGE2.
type StylingWindow struct {
	Window
	base       session.Character
	sex        byte
	doram      bool
	shop       res.StylingShopInfo
	tab        int
	picked     map[stylingSlot]stylingRow
	message    string
	pending    bool
	preview    image.Image
	previewKey string
	wantKey    string
	assets     AssetProvider
	scrollY    state.Signal[float32]
}

// Open shows the shop for the current look. The preview renders on the next
// Update, not on this click.
func (w *StylingWindow) Open(ctx Context, base session.Character, sex byte, assets AssetProvider) {
	w.base = base
	w.sex = sex
	w.doram = db.IsDoramJob(int(base.Job))
	w.assets = assets
	w.shop = res.StylingShopInfo{}
	if ctx.Resources != nil {
		w.shop = ctx.Resources.StylingShop()
	}
	w.tab = stylingTabHairStyle
	w.picked = map[stylingSlot]stylingRow{}
	w.message = ""
	w.pending = false
	w.preview = nil
	w.previewKey = ""
	w.wantKey = w.lookKey()
	if w.scrollY == nil {
		w.scrollY = state.NewSignal[float32](0)
	}
	w.scrollY.Set(0)
	if w.shop.Empty() {
		w.message = "Styling table missing from the client data."
	}
	w.EnsureWindow(stylingWindowW, stylingWindowH)
	if w.IsOpen() {
		w.SetContent(w.widgetTree(ctx))
	} else {
		w.Window.Open(ctx, w.widgetTree(ctx))
	}
	w.OnLayoutReload(func() {
		w.SetSize(stylingWindowW, stylingWindowH)
		w.SetContent(w.widgetTree(w.ctx))
	})
	w.Publish(ctx)
}

// Update keeps the current look in step with change-look packets and renders
// the preview off the click that changed it.
func (w *StylingWindow) Update(ctx Context, base session.Character) bool {
	w.EnsureWindow(stylingWindowW, stylingWindowH)
	if !w.IsOpen() {
		return false
	}
	if base.ID != 0 && stylingLookChanged(w.base, base) {
		w.base = base
		w.wantKey = w.lookKey()
		w.SetContent(w.widgetTree(ctx))
	}
	if w.wantKey != w.previewKey {
		w.renderPreview(ctx)
		w.SetContent(w.widgetTree(ctx))
	}
	consumed := w.Window.Update(ctx)
	w.Publish(ctx)
	return consumed
}

// SetResult handles ZC_STYLE_CHANGE_RES.
func (w *StylingWindow) SetResult(ctx Context, flag int8) {
	w.pending = false
	if flag == network.StyleChangeSuccess {
		mailed := w.picked[stylingSlotTop].index+w.picked[stylingSlotMid].index+w.picked[stylingSlotBottom].index > 0
		w.picked = map[stylingSlot]stylingRow{}
		w.wantKey = w.lookKey()
		w.message = "Style changed."
		if mailed {
			w.message = "Style changed. Headgear arrives by RODEX mail."
		}
	} else {
		w.message = "The stylist could not make that change."
	}
	if w.IsOpen() {
		w.SetContent(w.widgetTree(ctx))
		w.Publish(ctx)
	}
}

func (w *StylingWindow) close(ctx Context) {
	if ctx.Network != nil {
		_ = ctx.Network.SendStylingClose()
	}
	w.picked = map[stylingSlot]stylingRow{}
	w.Close()
	w.Publish(ctx)
}

func stylingLookChanged(a, b session.Character) bool {
	return a.Hair != b.Hair || a.HairColor != b.HairColor || a.HeadPal != b.HeadPal ||
		a.BodyPal != b.BodyPal || a.HeadTop != b.HeadTop || a.HeadMid != b.HeadMid ||
		a.HeadLow != b.HeadLow || a.Job != b.Job
}

// previewCharacter is the current look with every picked choice applied.
func (w *StylingWindow) previewCharacter(manager *res.Manager) session.Character {
	c := w.base
	for slot, row := range w.picked {
		switch slot {
		case stylingSlotHairStyle:
			c.Hair = int16(row.goods)
		case stylingSlotHairColor:
			c.HeadPal = int16(row.goods)
			c.HairColor = uint8(row.goods)
		case stylingSlotClothColor:
			c.BodyPal = int16(row.goods)
		case stylingSlotTop, stylingSlotMid, stylingSlotBottom:
			view := 0
			if manager != nil {
				view, _ = manager.ItemClassNum(row.goods)
			}
			switch slot {
			case stylingSlotTop:
				c.HeadTop = int16(view)
			case stylingSlotMid:
				c.HeadMid = int16(view)
			default:
				c.HeadLow = int16(view)
			}
		}
	}
	return c
}

func (w *StylingWindow) lookKey() string {
	c := w.previewCharacter(nil)
	keys := make([]string, 0, len(w.picked))
	for slot, row := range w.picked {
		keys = append(keys, fmt.Sprintf("%d:%d", slot, row.goods))
	}
	sort.Strings(keys)
	return fmt.Sprintf("%d/%d/%d/%d/%d/%d/%d|%s", c.Job, c.Hair, c.HeadPal, c.BodyPal, w.base.HeadTop, w.base.HeadMid, w.base.HeadLow, strings.Join(keys, ","))
}

func (w *StylingWindow) renderPreview(ctx Context) {
	w.previewKey = w.wantKey
	w.preview = nil
	if w.assets == nil {
		return
	}
	w.preview = w.assets.EquipmentPreviewImageForCharacter(ctx, w.previewCharacter(ctx.Resources), w.sex, stylingPreviewW, stylingPreviewH)
}

// rows lists the choices of the open tab. Doram characters see the Doram
// lists; their index is the matching goods in the main list, which is the
// order stylist_db follows.
func (w *StylingWindow) rows(tab int) []stylingRow {
	shop := w.shop
	build := func(slot stylingSlot, list []res.StylingGoods) []stylingRow {
		out := make([]stylingRow, 0, len(list))
		for _, g := range list {
			out = append(out, stylingRow{slot: slot, goods: g.Goods, index: g.Index, payment: g.Payment})
		}
		return out
	}
	doramRows := func(slot stylingSlot, doramList, main []res.StylingGoods) []stylingRow {
		out := make([]stylingRow, 0, len(doramList))
		for _, g := range doramList {
			for _, m := range main {
				if m.Goods == g.Goods {
					out = append(out, stylingRow{slot: slot, goods: g.Goods, index: m.Index, payment: g.Payment})
					break
				}
			}
		}
		return out
	}
	switch tab {
	case stylingTabHairStyle:
		if w.doram && len(shop.DoramHeadStyle) > 0 {
			return doramRows(stylingSlotHairStyle, shop.DoramHeadStyle, shop.HeadStyle)
		}
		return build(stylingSlotHairStyle, shop.HeadStyle)
	case stylingTabHairColor:
		return build(stylingSlotHairColor, shop.HeadPalette)
	case stylingTabClothColor:
		if w.doram && len(shop.DoramBodyPalette) > 0 {
			return doramRows(stylingSlotClothColor, shop.DoramBodyPalette, shop.BodyPalette)
		}
		return build(stylingSlotClothColor, shop.BodyPalette)
	case stylingTabHeadgear:
		out := build(stylingSlotTop, shop.TopAccessory)
		out = append(out, build(stylingSlotMid, shop.MidAccessory)...)
		return append(out, build(stylingSlotBottom, shop.BottomAccessory)...)
	}
	return nil
}

func (w *StylingWindow) isCurrent(row stylingRow) bool {
	switch row.slot {
	case stylingSlotHairStyle:
		return int(w.base.Hair) == row.goods
	case stylingSlotHairColor:
		pal := int(w.base.HeadPal)
		if pal == 0 {
			pal = int(w.base.HairColor)
		}
		return pal == row.goods
	case stylingSlotClothColor:
		return int(w.base.BodyPal) == row.goods
	}
	return false
}

func (w *StylingWindow) toggle(ctx Context, row stylingRow) {
	if w.pending {
		return
	}
	if cur, ok := w.picked[row.slot]; ok && cur.index == row.index {
		delete(w.picked, row.slot)
	} else if w.isCurrent(row) {
		delete(w.picked, row.slot)
	} else {
		w.picked[row.slot] = row
	}
	w.message = ""
	w.wantKey = w.lookKey()
	w.SetContent(w.widgetTree(ctx))
	w.Publish(ctx)
}

// request is the CZ_REQ_STYLE_CHANGE2 body for the picked choices.
func (w *StylingWindow) request() network.StyleChangeRequest {
	var r network.StyleChangeRequest
	for slot, row := range w.picked {
		idx := int16(row.index)
		switch slot {
		case stylingSlotHairStyle:
			r.HeadStyle = idx
		case stylingSlotHairColor:
			r.HeadPalette = idx
		case stylingSlotClothColor:
			r.BodyPalette = idx
		case stylingSlotTop:
			r.TopAccessory = idx
		case stylingSlotMid:
			r.MidAccessory = idx
		case stylingSlotBottom:
			r.BottomAccessory = idx
		}
	}
	return r
}

// stylingCost sums the zeny and the coupons the picked choices take.
type stylingCost struct {
	zeny    int64
	coupons map[int]int // coupon item id -> count
	boxes   map[int]int // coupon item id -> box item the server also takes
}

func (w *StylingWindow) cost() stylingCost {
	c := stylingCost{coupons: map[int]int{}, boxes: map[int]int{}}
	for _, row := range w.picked {
		p := row.payment
		switch {
		case p.Zeny > 0:
			c.zeny += int64(p.Zeny)
		case p.ItemID > 0:
			c.coupons[p.ItemID]++
			if p.BoxItemID > 0 && p.BoxItemID != p.ItemID {
				c.boxes[p.ItemID] = p.BoxItemID
			}
		case p.BoxItemID > 0:
			c.coupons[p.BoxItemID]++
		}
	}
	return c
}

// shortfall explains what the player lacks, or "" when they can pay.
func (w *StylingWindow) shortfall(ctx Context, c stylingCost) string {
	if ctx.Session == nil {
		return ""
	}
	if c.zeny > ctx.Session.Inventory.Zeny {
		return "Not enough zeny."
	}
	have := map[int]int{}
	for _, item := range ctx.Session.Inventory.Items {
		have[int(item.ItemID)] += item.Amount
	}
	ids := make([]int, 0, len(c.coupons))
	for id := range c.coupons {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	for _, id := range ids {
		if have[id]+have[c.boxes[id]] < c.coupons[id] {
			return fmt.Sprintf("Missing %s.", stylingItemName(ctx.Resources, id))
		}
	}
	return ""
}

func stylingItemName(manager *res.Manager, id int) string {
	if manager != nil {
		if name, ok := manager.ItemDisplayName(id, true); ok && strings.TrimSpace(name) != "" {
			return name
		}
	}
	return fmt.Sprintf("item %d", id)
}

func stylingPriceLabel(manager *res.Manager, p res.StylingPayment) string {
	switch {
	case p.Zeny > 0:
		return formatWarpraZeny(uint32(p.Zeny)) + " z"
	case p.ItemID > 0:
		return stylingItemName(manager, p.ItemID)
	case p.BoxItemID > 0:
		return stylingItemName(manager, p.BoxItemID)
	}
	return "Free"
}

func (w *StylingWindow) rowLabel(manager *res.Manager, row stylingRow) string {
	mark := "  "
	if cur, ok := w.picked[row.slot]; ok && cur.index == row.index {
		mark = "* "
	}
	var name string
	switch row.slot {
	case stylingSlotHairStyle:
		name = fmt.Sprintf("Hairstyle %d", row.goods)
	case stylingSlotHairColor:
		name = fmt.Sprintf("Hair colour %d", row.goods)
	case stylingSlotClothColor:
		name = fmt.Sprintf("Clothes colour %d", row.goods)
		if row.goods == 0 {
			name = "Original clothes"
		}
	case stylingSlotTop:
		name = "Upper: " + stylingItemName(manager, row.goods)
	case stylingSlotMid:
		name = "Middle: " + stylingItemName(manager, row.goods)
	case stylingSlotBottom:
		name = "Lower: " + stylingItemName(manager, row.goods)
	}
	if w.isCurrent(row) {
		name += " (current)"
	}
	return trimRunes(mark+name, stylingNameRunes)
}

func (w *StylingWindow) summaryLines(ctx Context) []widget.Widget {
	slots := []stylingSlot{stylingSlotHairStyle, stylingSlotHairColor, stylingSlotClothColor, stylingSlotTop, stylingSlotMid, stylingSlotBottom}
	var lines []widget.Widget
	for _, slot := range slots {
		row, ok := w.picked[slot]
		if !ok {
			continue
		}
		label := strings.TrimSpace(strings.TrimPrefix(w.rowLabel(ctx.Resources, row), "* "))
		lines = append(lines, rotheme.Text(label))
	}
	if len(lines) == 0 {
		lines = append(lines, rotheme.Text("Pick a style to preview it."))
	}
	return lines
}

func (w *StylingWindow) totalLabel(ctx Context, c stylingCost) string {
	parts := []string{}
	if c.zeny > 0 {
		parts = append(parts, formatWarpraZeny(uint32(c.zeny))+" z")
	}
	ids := make([]int, 0, len(c.coupons))
	for id := range c.coupons {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	for _, id := range ids {
		parts = append(parts, fmt.Sprintf("%d x %s", c.coupons[id], stylingItemName(ctx.Resources, id)))
	}
	if len(parts) == 0 {
		return "Total: nothing"
	}
	return "Total: " + strings.Join(parts, " + ")
}

func (w *StylingWindow) tabs(ctx Context) widget.Widget {
	labels := []string{"Hairstyle", "Hair Colour", "Clothes Colour", "Headgear"}
	row := make([]widget.Widget, 0, stylingTabCount)
	for id := 0; id < stylingTabCount; id++ {
		id := id
		count := len(w.rows(id))
		row = append(row, newTabWidget(tabWidgetConfig{
			label: labels[id], active: w.tab == id, disabled: count == 0, width: stylingTabW, height: stylingTabH,
			onClick: func() {
				if count == 0 {
					return
				}
				w.tab = id
				w.scrollY.Set(0)
				w.SetContent(w.widgetTree(ctx))
				w.Publish(ctx)
			},
		}))
	}
	return primitives.HBox(row...).Gap(float32(stylingTabGap))
}

func (w *StylingWindow) list(ctx Context) widget.Widget {
	rows := w.rows(w.tab)
	return listview.New(
		listview.ItemCount(len(rows)),
		listview.FixedItemHeight(float32(stylingRowH)),
		listview.ScrollYSignal(w.scrollY),
		listview.SelectionModeOpt(listview.SelectionNone),
		listview.PainterOpt(rotheme.SelectListPainter{EmptyText: "No styles in this category."}),
		listview.BuildItem(func(item listview.ItemContext) widget.Widget {
			if item.Index < 0 || item.Index >= len(rows) {
				return rotheme.SelectListRow("", false, float32(stylingRowH))
			}
			row := rows[item.Index]
			return newStylingRowWidget(w.rowLabel(ctx.Resources, row), stylingPriceLabel(ctx.Resources, row.payment), !w.pending, stylingRowH)
		}),
		listview.OnItemClick(func(index int) {
			if index < 0 || index >= len(rows) {
				return
			}
			w.toggle(ctx, rows[index])
		}),
	)
}

func (w *StylingWindow) apply(ctx Context) {
	if w.pending || len(w.picked) == 0 {
		return
	}
	if short := w.shortfall(ctx, w.cost()); short != "" {
		w.message = short
		w.SetContent(w.widgetTree(ctx))
		w.Publish(ctx)
		return
	}
	req := w.request()
	if req.Empty() || ctx.Network == nil {
		return
	}
	if err := ctx.Network.SendStyleChange(req); err != nil {
		w.message = "Could not reach the stylist."
	} else {
		w.pending = true
		w.message = "Styling..."
	}
	w.SetContent(w.widgetTree(ctx))
	w.Publish(ctx)
}

func (w *StylingWindow) reset(ctx Context) {
	if w.pending {
		return
	}
	w.picked = map[stylingSlot]stylingRow{}
	w.message = ""
	w.wantKey = w.lookKey()
	w.SetContent(w.widgetTree(ctx))
	w.Publish(ctx)
}

func (w *StylingWindow) widgetTree(ctx Context) widget.Widget {
	if w.picked == nil {
		w.picked = map[stylingSlot]stylingRow{}
	}
	if w.scrollY == nil {
		w.scrollY = state.NewSignal[float32](0)
	}
	cost := w.cost()
	status := w.message
	if status == "" && len(w.picked) > 0 {
		status = w.shortfall(ctx, cost)
	}
	left := []widget.Widget{
		primitives.Box(newStaticImageWidget(w.preview, stylingPreviewW, stylingPreviewH)).
			Width(float32(stylingPreviewW)).Height(float32(stylingPreviewH)).
			Background(rotheme.Default.Colors.PanelBody),
	}
	left = append(left, w.summaryLines(ctx)...)
	body := primitives.HBox(
		primitives.Box(left...).Width(float32(stylingPreviewW)).Gap(float32(stylingGap)),
		primitives.Expanded(primitives.Box(w.list(ctx)).Height(float32(stylingListH)).CrossAlign(primitives.CrossAxisStretch)),
	).Gap(float32(stylingGap)).CrossAlign(primitives.CrossAxisStart)
	content := []widget.Widget{w.tabs(ctx), body, rotheme.Label(w.totalLabel(ctx, cost))}
	if status != "" {
		content = append(content, rotheme.Text(status))
	}
	return Win(
		Title("Styling Shop"),
		CloseButton(true),
		OnClose(func() { w.close(ctx) }),
		Size(float32(stylingWindowW), float32(stylingWindowH)),
		Content(primitives.Box(content...).Padding(float32(stylingPad)).Gap(float32(stylingGap))),
		Footer(
			rotheme.Button("Reset", func() { w.reset(ctx) }),
			rotheme.Button("Apply", func() { w.apply(ctx) }),
			rotheme.Button("Close", func() { w.close(ctx) }),
		),
	)
}

// stylingRowWidget is a list row with the style on the left and its price
// right aligned, drawn into the laid-out bounds.
type stylingRowWidget struct {
	widget.WidgetBase
	name   string
	price  string
	color  widget.Color
	height int
}

func newStylingRowWidget(name, price string, enabled bool, height int) *stylingRowWidget {
	color := rotheme.Default.Colors.Text
	if !enabled {
		color = rotheme.Default.Colors.MutedText
	}
	w := &stylingRowWidget{name: name, price: price, color: color, height: height}
	w.SetVisible(true)
	w.SetEnabled(enabled)
	return w
}

func (w *stylingRowWidget) Layout(_ widget.Context, constraints geometry.Constraints) geometry.Size {
	size := constraints.BiggestFinite(0, float32(w.height))
	size.Height = constraints.ConstrainHeight(float32(w.height))
	w.SetBounds(geometry.FromPointSize(w.Position(), size))
	return size
}

func (w *stylingRowWidget) Draw(_ widget.Context, canvas widget.Canvas) {
	bounds := w.Bounds()
	inner := bounds.Width() - 2*rotheme.SelectListRowPadX
	if inner < 0 {
		inner = 0
	}
	left := bounds.Min.X + rotheme.SelectListRowPadX
	text := geometry.NewRect(left, bounds.Min.Y, inner, bounds.Height())
	rotheme.DrawText(canvas, w.name, text, rotheme.Default.Typography.TextSize, w.color, false, widget.TextAlignLeft)
	rotheme.DrawText(canvas, w.price, text, rotheme.Default.Typography.TextSize, w.color, false, widget.TextAlignRight)
}

func (w *stylingRowWidget) Children() []widget.Widget { return nil }

func (w *stylingRowWidget) Event(widget.Context, event.Event) bool { return false }
