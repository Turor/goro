package ui

import (
	"fmt"

	"github.com/gogpu/ui/core/listview"
	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/state"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/ui/rotheme"
)

const (
	edenTabMissions = 0
	edenTabShop     = 1
	// theme:ok tab index, not a size
	edenTabGear = 2
	// theme:ok tab index, not a size
	edenTabUpgrade = 3

	edenFilterAvailable = 0
	edenFilterActive    = 1
	// theme:ok tab index, not a size
	edenFilterTurnin = 2
	// theme:ok tab index, not a size
	edenFilterAll = 3
)

type EdenWindow struct {
	Window
	list       network.EdenList
	shop       network.EdenShop
	merit      int32
	message    string
	selected   uint32
	shopSlot   int
	tab        int
	filter     int
	scrollY    state.Signal[float32]
	shopScroll state.Signal[float32]
}

func (w *EdenWindow) Toggle(ctx Context) {
	if w.IsOpen() {
		w.Close()
		w.Publish(ctx)
		return
	}
	w.OpenWindow(ctx)
}

func (w *EdenWindow) OpenWindow(ctx Context) {
	w.ensureScroll()
	w.EnsureWindow(edenWindowW, edenWindowH)
	if !w.IsOpen() {
		w.Window.Open(ctx, w.widgetTree(ctx))
		w.OnLayoutReload(func() {
			w.SetSize(edenWindowW, edenWindowH)
			w.SetContent(w.widgetTree(w.ctx))
		})
	} else {
		w.SetContent(w.widgetTree(ctx))
	}
	w.Publish(ctx)
	if ctx.Network != nil {
		_ = ctx.Network.SendEdenReq(network.EdenActList, 0)
	}
}

func (w *EdenWindow) SetList(ctx Context, list network.EdenList) {
	w.list = list
	w.merit = list.Merit
	w.pickSelected()
	w.refreshIfOpen(ctx)
}

func (w *EdenWindow) SetShop(ctx Context, shop network.EdenShop) {
	w.shop = shop
	w.merit = shop.Merit
	if w.shopSlot >= 0 {
		found := false
		for _, it := range shop.Items {
			if int(it.Slot) == w.shopSlot {
				found = true
				break
			}
		}
		if !found {
			w.shopSlot = -1
		}
	}
	w.refreshIfOpen(ctx)
}

func (w *EdenWindow) SetResult(ctx Context, res network.EdenResult) {
	w.message = network.EdenResultMessage(res.Result)
	w.refreshIfOpen(ctx)
}

func (w *EdenWindow) refreshIfOpen(ctx Context) {
	if !w.IsOpen() {
		return
	}
	w.SetContent(w.widgetTree(ctx))
	w.Publish(ctx)
}

func (w *EdenWindow) pickSelected() {
	if w.selected != 0 {
		for _, q := range w.list.Quests {
			if q.QuestID == w.selected {
				return
			}
		}
		w.selected = 0
	}
	var fallback uint32
	for _, q := range w.list.Quests {
		if q.State == network.EdenStateTurnin {
			w.selected = q.QuestID
			return
		}
		if fallback == 0 && q.State == network.EdenStateActive {
			fallback = q.QuestID
		}
	}
	if fallback != 0 {
		w.selected = fallback
		return
	}
	if len(w.list.Quests) > 0 {
		w.selected = w.list.Quests[0].QuestID
	}
}

func (w *EdenWindow) ensureScroll() {
	if w.scrollY == nil {
		w.scrollY = state.NewSignal[float32](0)
	}
	if w.shopScroll == nil {
		w.shopScroll = state.NewSignal[float32](0)
	}
	if w.shopSlot == 0 && len(w.shop.Items) == 0 {
		w.shopSlot = -1
	}
}

func (w *EdenWindow) Update(ctx Context) bool {
	if !w.IsOpen() {
		return false
	}
	consumed := w.Window.Update(ctx)
	w.Publish(ctx)
	return consumed
}

func (w *EdenWindow) selectedQuest() (network.EdenQuest, bool) {
	for _, q := range w.list.Quests {
		if q.QuestID == w.selected {
			return q, true
		}
	}
	return network.EdenQuest{}, false
}

func (w *EdenWindow) filteredQuests() []network.EdenQuest {
	out := make([]network.EdenQuest, 0, len(w.list.Quests))
	for _, q := range w.list.Quests {
		switch w.filter {
		case edenFilterAvailable:
			if q.State != network.EdenStateAvailable {
				continue
			}
		case edenFilterActive:
			if q.State != network.EdenStateActive {
				continue
			}
		case edenFilterTurnin:
			if q.State != network.EdenStateTurnin {
				continue
			}
		}
		out = append(out, q)
	}
	return out
}

func (w *EdenWindow) shopItems() []network.EdenShopItem {
	var cat uint8
	switch w.tab {
	case edenTabGear:
		cat = network.EdenCatGear
	case edenTabUpgrade:
		cat = network.EdenCatUpgrade
	default:
		cat = network.EdenCatSupply
	}
	out := make([]network.EdenShopItem, 0, len(w.shop.Items))
	for _, it := range w.shop.Items {
		if it.Cat == cat {
			out = append(out, it)
		}
	}
	return out
}

func (w *EdenWindow) widgetTree(ctx Context) widget.Widget {
	w.ensureScroll()
	header := primitives.HBox(
		primitives.Expanded(rotheme.Label(fmt.Sprintf("Merit %d   Base Lv %d", w.merit, w.list.Level))),
	)
	if w.message != "" {
		header = primitives.Box(header, rotheme.Label(w.message)).Gap(float32(leftoverGap))
	}
	intro := rotheme.Label("Hunts pay Eden Merit Badges. Spend them here on supplies, gear, and upgrades.")
	tabs := w.mainTabs(ctx)
	var body widget.Widget
	if w.tab == edenTabMissions {
		body = w.missionBody(ctx)
	} else {
		body = w.shopBody(ctx)
	}
	return Win(
		Title("Eden Group"),
		CloseButton(true),
		OnClose(func() { w.Close(); w.Publish(ctx) }),
		Size(float32(edenWindowW), float32(edenWindowH)),
		Content(primitives.Box(header, intro, tabs, body).Padding(float32(leftoverPad)).Gap(float32(leftoverGap))),
		Footer(rotheme.Button("Close", func() { w.Close(); w.Publish(ctx) })),
	)
}

func (w *EdenWindow) mainTabs(ctx Context) widget.Widget {
	tabs := []struct {
		label string
		id    int
	}{
		{"Missions", edenTabMissions},
		{"Shop", edenTabShop},
		{"Gear", edenTabGear},
		{"Upgrades", edenTabUpgrade},
	}
	row := make([]widget.Widget, 0, len(tabs))
	for _, tab := range tabs {
		id := tab.id
		row = append(row, newTabWidget(tabWidgetConfig{
			label: tab.label, active: w.tab == id, width: edenTabW, height: edenTabH,
			onClick: func() {
				w.tab = id
				w.scrollY.Set(0)
				w.shopScroll.Set(0)
				w.SetContent(w.widgetTree(ctx))
				w.Publish(ctx)
			},
		}))
	}
	return primitives.HBox(row...).Gap(float32(edenTabGap))
}

func (w *EdenWindow) filterTabs(ctx Context) widget.Widget {
	tabs := []struct {
		label string
		id    int
	}{
		{"Available", edenFilterAvailable},
		{"In Progress", edenFilterActive},
		{"Turn In", edenFilterTurnin},
		{"All", edenFilterAll},
	}
	row := make([]widget.Widget, 0, len(tabs))
	for _, tab := range tabs {
		id := tab.id
		row = append(row, newTabWidget(tabWidgetConfig{
			label: tab.label, active: w.filter == id, width: edenTabW, height: edenTabH,
			onClick: func() {
				w.filter = id
				w.scrollY.Set(0)
				w.SetContent(w.widgetTree(ctx))
				w.Publish(ctx)
			},
		}))
	}
	return primitives.HBox(row...).Gap(float32(edenTabGap))
}

func (w *EdenWindow) missionBody(ctx Context) widget.Widget {
	rows := w.filteredQuests()
	lv := listview.New(
		listview.ItemCount(len(rows)),
		listview.FixedItemHeight(float32(edenRowH)),
		listview.ScrollYSignal(w.scrollY),
		listview.SelectionModeOpt(listview.SelectionNone),
		listview.PainterOpt(rotheme.SelectListPainter{EmptyText: w.emptyMissionText()}),
		listview.BuildItem(func(item listview.ItemContext) widget.Widget {
			if item.Index < 0 || item.Index >= len(rows) {
				return rotheme.SelectListRow("", false, float32(edenRowH))
			}
			q := rows[item.Index]
			return rotheme.SelectListRow(edenQuestRowLabel(q, q.QuestID == w.selected), true, float32(edenRowH))
		}),
		listview.OnItemClick(func(index int) {
			if index < 0 || index >= len(rows) {
				return
			}
			w.selected = rows[index].QuestID
			w.SetContent(w.widgetTree(ctx))
			w.Publish(ctx)
		}),
	)
	return primitives.Box(
		w.filterTabs(ctx),
		primitives.HBox(
			primitives.Expanded(primitives.Box(lv).Height(float32(edenListH)).CrossAlign(primitives.CrossAxisStretch)),
			primitives.Box(w.detailPane(ctx)).Width(float32(edenDetailW)),
		).Gap(float32(leftoverGap)).CrossAlign(primitives.CrossAxisStretch),
	).Gap(float32(leftoverGap))
}

func (w *EdenWindow) emptyMissionText() string {
	lv := w.list.Level
	switch w.filter {
	case edenFilterTurnin:
		return "No missions ready to turn in."
	case edenFilterActive:
		return "No mission in progress."
	case edenFilterAvailable:
		if lv > 0 && lv < 11 {
			return fmt.Sprintf("No hunts for base level %d. Eden hunting starts at level 11.", lv)
		}
		if lv > 0 {
			return fmt.Sprintf("No available hunts for base level %d.", lv)
		}
		return "No available hunts."
	default:
		return "No Eden missions for this filter."
	}
}

func (w *EdenWindow) detailPane(ctx Context) widget.Widget {
	q, ok := w.selectedQuest()
	if !ok {
		return primitives.Box(rotheme.Label("Select a mission.")).Padding(float32(leftoverGap))
	}
	lines := []widget.Widget{
		rotheme.Label(q.Name),
		rotheme.Label(edenStateLabel(q.State)),
		rotheme.Label(fmt.Sprintf("Lv %d-%d", q.MinLv, q.MaxLv)),
	}
	if q.Hint != "" {
		lines = append(lines, rotheme.Label(q.Hint))
	}
	if q.Map != "" {
		where := fmt.Sprintf("Best spawn: %s", q.Map)
		if q.SpawnCount > 0 {
			where = fmt.Sprintf("%s (%d)", where, q.SpawnCount)
		}
		lines = append(lines, rotheme.Label(where))
	}
	if q.HuntMax > 0 {
		hunt := fmt.Sprintf("Hunt %d/%d", q.HuntCount, q.HuntMax)
		if q.MobID != 0 {
			hunt = fmt.Sprintf("%s  #%d", hunt, q.MobID)
		}
		lines = append(lines, rotheme.Label(hunt))
	}
	if q.ItemNeed > 0 {
		lines = append(lines, rotheme.Label(fmt.Sprintf("Items %d/%d  #%d", q.ItemHave, q.ItemNeed, q.ItemID)))
	}
	reward := fmt.Sprintf("Reward  %d base / %d job  +%d merit", q.BaseExp, q.JobExp, q.Merit)
	if q.RewardItem != 0 {
		reward = fmt.Sprintf("%s, item #%d x%d", reward, q.RewardItem, q.RewardItemAmount)
	}
	lines = append(lines, rotheme.Label(reward))
	lines = append(lines, w.missionActions(ctx, q))
	return primitives.Box(lines...).Gap(float32(leftoverGap))
}

func (w *EdenWindow) missionActions(ctx Context, q network.EdenQuest) widget.Widget {
	var buttons []widget.Widget
	add := func(label string, action uint16) {
		buttons = append(buttons, rotheme.Button(label, func() {
			if ctx.Network != nil {
				_ = ctx.Network.SendEdenReq(action, q.QuestID)
			}
		}))
	}
	switch q.State {
	case network.EdenStateAvailable:
		add("Accept", network.EdenActAccept)
	case network.EdenStateTurnin:
		add("Turn in", network.EdenActComplete)
		add("Abandon", network.EdenActAbandon)
	case network.EdenStateActive:
		add("Abandon", network.EdenActAbandon)
	}
	if len(buttons) == 0 {
		return primitives.Box()
	}
	return primitives.HBox(buttons...).Gap(float32(leftoverGap))
}

func (w *EdenWindow) shopBody(ctx Context) widget.Widget {
	hint := "Potions, wings, and field supplies. Prices are Merit Badges."
	switch w.tab {
	case edenTabGear:
		hint = "Eden Group uniforms, boots, and weapons. Equip level still applies."
	case edenTabUpgrade:
		hint = "Late-game Eden sets and manuals. Same Merit Badge currency."
	}
	items := w.shopItems()
	lv := listview.New(
		listview.ItemCount(len(items)),
		listview.FixedItemHeight(float32(edenRowH)),
		listview.ScrollYSignal(w.shopScroll),
		listview.SelectionModeOpt(listview.SelectionNone),
		listview.PainterOpt(rotheme.SelectListPainter{EmptyText: "No shop items in this category."}),
		listview.BuildItem(func(item listview.ItemContext) widget.Widget {
			if item.Index < 0 || item.Index >= len(items) {
				return rotheme.SelectListRow("", false, float32(edenRowH))
			}
			it := items[item.Index]
			return rotheme.SelectListRow(edenShopRowLabel(it, int(it.Slot) == w.shopSlot), true, float32(edenRowH))
		}),
		listview.OnItemClick(func(index int) {
			if index < 0 || index >= len(items) {
				return
			}
			w.shopSlot = int(items[index].Slot)
			w.SetContent(w.widgetTree(ctx))
			w.Publish(ctx)
		}),
	)
	footer := primitives.HBox()
	for _, it := range items {
		if int(it.Slot) == w.shopSlot {
			item := it
			footer = primitives.HBox(
				primitives.Expanded(rotheme.Label(fmt.Sprintf("Lv %d  %d merit / %d zeny", item.MinLv, item.PriceMerit, item.PriceZeny))),
				rotheme.Button("Buy", func() {
					if ctx.Network != nil {
						_ = ctx.Network.SendEdenReq(network.EdenActBuy, uint32(item.Slot))
					}
				}),
			).Gap(float32(leftoverGap))
			break
		}
	}
	return primitives.Box(
		rotheme.Label(hint),
		primitives.Box(lv).Height(float32(edenListH)).CrossAlign(primitives.CrossAxisStretch),
		footer,
	).Gap(float32(leftoverGap))
}

func edenStateLabel(state uint8) string {
	switch state {
	case network.EdenStateActive:
		return "In progress"
	case network.EdenStateTurnin:
		return "Ready"
	case network.EdenStateCooldown:
		return "Cooldown"
	default:
		return "Available"
	}
}

func edenQuestRowLabel(q network.EdenQuest, selected bool) string {
	mark := "  "
	if selected {
		mark = "* "
	}
	extra := edenStateLabel(q.State)
	if q.HuntMax > 0 && (q.State == network.EdenStateActive || q.State == network.EdenStateTurnin) {
		extra = fmt.Sprintf("%s %d/%d", extra, q.HuntCount, q.HuntMax)
	}
	name := q.Name
	if name == "" {
		name = fmt.Sprintf("Mission #%d", q.QuestID)
	}
	return trimRunes(fmt.Sprintf("%s%s  Lv %d-%d  %s", mark, name, q.MinLv, q.MaxLv, extra), 52)
}

func edenShopRowLabel(it network.EdenShopItem, selected bool) string {
	mark := "  "
	if selected {
		mark = "* "
	}
	return trimRunes(fmt.Sprintf("%s#%d x%d  %d m / %d z", mark, it.ItemID, it.Amount, it.PriceMerit, it.PriceZeny), 52)
}
