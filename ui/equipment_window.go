package ui

import (
	"fmt"
	"image"
	"strings"
	"time"

	"github.com/gogpu/ui/core/checkbox"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/db"
	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/res"
	"github.com/kivutar/goro/session"
	"github.com/kivutar/goro/ui/rotheme"
)

type EquipmentWindow struct {
	Window
	snapshot       string
	itemInfo       *ItemWindows
	cart           *CartWindow
	hasCart        bool
	hasPeco        bool
	preview        image.Image
	previewUpscale bool
	deferPreview   bool
	tooltip        tooltipState
	statTab        int
	leftTab        int
	lastClickItem  uint16
	lastClickAt    time.Time
	icons          map[equipmentItemIconKey]image.Image
	iconMiss       map[equipmentItemIconKey]struct{}
}

type equipmentItemIconKey struct {
	itemID     uint32
	identified bool
}

type equipmentSlotDef struct {
	label    string
	location uint32
	side     equipmentSlotSide
}

type equipmentSlotSide int

const (
	equipmentSlotLeft equipmentSlotSide = iota
	equipmentSlotRight
	equipmentSlotCenter
)

var (
	equipmentSlotHeadTop    = equipmentSlotDef{label: "Head Top", location: db.EquipHeadTop, side: equipmentSlotLeft}
	equipmentSlotHeadMid    = equipmentSlotDef{label: "Head Mid", location: db.EquipHeadMid, side: equipmentSlotRight}
	equipmentSlotHeadLow    = equipmentSlotDef{label: "Head Low", location: db.EquipHeadBottom, side: equipmentSlotLeft}
	equipmentSlotArmor      = equipmentSlotDef{label: "Armor", location: db.EquipArmor, side: equipmentSlotRight}
	equipmentSlotWeapon     = equipmentSlotDef{label: "Weapon", location: db.EquipWeapon, side: equipmentSlotLeft}
	equipmentSlotShield     = equipmentSlotDef{label: "Shield", location: db.EquipShield, side: equipmentSlotRight}
	equipmentSlotGarment    = equipmentSlotDef{label: "Garment", location: db.EquipGarment, side: equipmentSlotLeft}
	equipmentSlotShoes      = equipmentSlotDef{label: "Shoes", location: db.EquipShoes, side: equipmentSlotRight}
	equipmentSlotAccessory  = equipmentSlotDef{label: "Accessory", location: db.EquipAccessory1, side: equipmentSlotLeft}
	equipmentSlotAccessory2 = equipmentSlotDef{label: "Accessory", location: db.EquipAccessory2, side: equipmentSlotRight}
	equipmentSlotAmmo       = equipmentSlotDef{label: "Ammo", location: db.EquipAmmo, side: equipmentSlotCenter}
	equipmentSlotCHeadTop   = equipmentSlotDef{label: "C. Head", location: db.EquipCostumeHeadTop, side: equipmentSlotLeft}
	equipmentSlotCHeadMid   = equipmentSlotDef{label: "C. Mid", location: db.EquipCostumeHeadMid, side: equipmentSlotRight}
	equipmentSlotCHeadLow   = equipmentSlotDef{label: "C. Low", location: db.EquipCostumeHeadBottom, side: equipmentSlotLeft}
	equipmentSlotCRobe      = equipmentSlotDef{label: "C. Robe", location: db.EquipCostumeRobe, side: equipmentSlotRight}
	equipmentSlotShadowWep  = equipmentSlotDef{label: "S. Wep", location: db.EquipShadowWeapon, side: equipmentSlotLeft}
	equipmentSlotShadowArm  = equipmentSlotDef{label: "S. Arm", location: db.EquipShadowArmor, side: equipmentSlotRight}
	equipmentSlotShadowShd  = equipmentSlotDef{label: "S. Shd", location: db.EquipShadowShield, side: equipmentSlotLeft}
	equipmentSlotShadowSho  = equipmentSlotDef{label: "S. Shoes", location: db.EquipShadowShoes, side: equipmentSlotRight}
	equipmentSlotShadowAccL = equipmentSlotDef{label: "S. Acc L", location: db.EquipShadowLeftAccessory, side: equipmentSlotLeft}
	equipmentSlotShadowAccR = equipmentSlotDef{label: "S. Acc R", location: db.EquipShadowRightAccessory, side: equipmentSlotRight}
)

func (w *EquipmentWindow) Toggle(ctx Context) {
	w.EnsureWindow(gearWindowSize())
	if w.IsOpen() {
		w.hideTooltip()
		w.Window.Close()
		w.Publish(ctx)
		return
	}
	w.snapshot = gearSnapshot(ctx.Session)
	w.hasCart = inventoryBagHasCart(ctx)
	w.hasPeco = equipmentHasPeco(ctx)
	w.preview = nil
	w.deferPreview = true
	w.Window.Open(ctx, w.widgetTree(ctx, nil, nil))
	w.bindLayoutReload()
	w.Publish(ctx)
}

func (w *EquipmentWindow) Update(ctx Context, itemInfo *ItemWindows, cart *CartWindow, assets AssetProvider) bool {
	w.EnsureWindow(gearWindowSize())
	if !w.IsOpen() {
		w.hideTooltip()
		return false
	}
	snapshot := gearSnapshot(ctx.Session)
	upscale := settingsTextureUpscaling(ctx)
	needsPreview := assets != nil && !w.deferPreview && (w.preview == nil || upscale != w.previewUpscale)
	w.deferPreview = false
	hasCart := inventoryBagHasCart(ctx)
	hasPeco := equipmentHasPeco(ctx)
	if snapshot != w.snapshot || itemInfo != w.itemInfo || cart != w.cart || hasCart != w.hasCart || hasPeco != w.hasPeco || needsPreview {
		w.hideTooltip()
		w.snapshot = snapshot
		w.itemInfo = itemInfo
		w.cart = cart
		w.hasCart = hasCart
		w.hasPeco = hasPeco
		// A dirty rebuild is not a portrait load. The first update after
		// open always receives the live item and cart pointers, and loading
		// the sprite there is the open hitch.
		if needsPreview {
			w.preview = assets.EquipmentPreviewImage(ctx, equipmentCenterColW, equipmentPreviewImageH)
			w.previewUpscale = upscale
		}
		w.SetContent(w.widgetTree(ctx, itemInfo, cart))
	}
	consumed := w.Window.Update(ctx)
	if !w.IsOpen() {
		w.hideTooltip()
		w.Publish(ctx)
		return consumed
	}
	w.Publish(ctx)
	return consumed
}

func (w *EquipmentWindow) Rebind(ctx Context, itemInfo *ItemWindows, cart *CartWindow, assets AssetProvider) {
	w.EnsureWindow(gearWindowSize())
	if !w.IsOpen() {
		return
	}
	w.snapshot = gearSnapshot(ctx.Session)
	w.itemInfo = itemInfo
	w.cart = cart
	w.hasCart = inventoryBagHasCart(ctx)
	w.hasPeco = equipmentHasPeco(ctx)
	if assets != nil && !w.deferPreview {
		w.preview = assets.EquipmentPreviewImage(ctx, equipmentCenterColW, equipmentPreviewImageH)
		w.previewUpscale = settingsTextureUpscaling(ctx)
	}
	w.SetSize(gearWindowSize())
	w.SetContent(w.widgetTree(ctx, itemInfo, cart))
	w.bindLayoutReload()
	w.Publish(ctx)
}

func (w *EquipmentWindow) bindLayoutReload() {
	w.OnLayoutReload(func() {
		if !w.IsOpen() {
			return
		}
		w.SetSize(gearWindowSize())
		w.SetContent(w.widgetTree(w.ctx, w.itemInfo, w.cart))
	})
}

func (w *EquipmentWindow) showStatTab(tab int) {
	if w == nil || tab == w.statTab {
		return
	}
	w.statTab = tab
	if !w.IsOpen() {
		return
	}
	w.SetContent(w.widgetTree(w.ctx, w.itemInfo, w.cart))
	w.Publish(w.ctx)
}

func (w *EquipmentWindow) LeftTab() int {
	if w == nil {
		return gearLeftTabEquip
	}
	return clampGearLeftTab(w.leftTab)
}

func (w *EquipmentWindow) SetLeftTab(tab int) {
	if w == nil {
		return
	}
	w.showLeftTab(tab)
}

func (w *EquipmentWindow) showLeftTab(tab int) {
	if w == nil {
		return
	}
	tab = clampGearLeftTab(tab)
	if tab == w.leftTab {
		return
	}
	w.leftTab = tab
	if !w.IsOpen() {
		return
	}
	w.SetContent(w.widgetTree(w.ctx, w.itemInfo, w.cart))
	w.Publish(w.ctx)
}

func (w *EquipmentWindow) gearLeftTabs() widget.Widget {
	return primitives.HBox(
		gearStatTabButton("Equip", w.leftTab == gearLeftTabEquip, func() { w.showLeftTab(gearLeftTabEquip) }),
		gearStatTabButton("Costume", w.leftTab == gearLeftTabCostume, func() { w.showLeftTab(gearLeftTabCostume) }),
	).Gap(rotheme.TableGap).Height(float32(gearLeftTabChromeHeight()))
}

func (w *EquipmentWindow) slotColumn(ctx Context, itemInfo *ItemWindows, slots []equipmentSlotDef, width int) widget.Widget {
	children := make([]widget.Widget, 0, len(slots))
	for _, slot := range slots {
		children = append(children, w.slotWidget(ctx, itemInfo, slot, width))
	}
	return primitives.Box(children...).Width(float32(width)).Gap(0)
}

func (w *EquipmentWindow) gearEquipBody(ctx Context, itemInfo *ItemWindows) widget.Widget {
	preview := primitives.Box(
		newStaticImageWidget(w.preview, equipmentCenterColW, equipmentPreviewImageH),
		w.slotWidget(ctx, itemInfo, equipmentSlotAmmo, equipmentCenterColW),
	).Width(float32(equipmentCenterColW)).Height(float32(equipmentCenterColH)).Gap(0)
	return primitives.Box(
		primitives.HBox(
			w.slotColumn(ctx, itemInfo, []equipmentSlotDef{
				equipmentSlotHeadTop,
				equipmentSlotHeadLow,
				equipmentSlotWeapon,
				equipmentSlotGarment,
				equipmentSlotAccessory,
				equipmentSlotShadowWep,
				equipmentSlotShadowShd,
				equipmentSlotShadowAccL,
			}, equipmentLeftColW),
			preview,
			w.slotColumn(ctx, itemInfo, []equipmentSlotDef{
				equipmentSlotHeadMid,
				equipmentSlotArmor,
				equipmentSlotShield,
				equipmentSlotShoes,
				equipmentSlotAccessory2,
				equipmentSlotShadowArm,
				equipmentSlotShadowSho,
				equipmentSlotShadowAccR,
			}, equipmentRightColW),
		).CrossAlign(primitives.CrossAxisStart).Gap(0),
		w.loadoutBar(ctx),
	).Gap(0)
}

func (w *EquipmentWindow) gearCostumeBody(ctx Context, itemInfo *ItemWindows) widget.Widget {
	preview := newStaticImageWidget(w.preview, equipmentCenterColW, equipmentPreviewImageH)
	return primitives.HBox(
		w.slotColumn(ctx, itemInfo, []equipmentSlotDef{
			equipmentSlotCHeadTop,
			equipmentSlotCHeadLow,
		}, equipmentLeftColW),
		preview,
		w.slotColumn(ctx, itemInfo, []equipmentSlotDef{
			equipmentSlotCHeadMid,
			equipmentSlotCRobe,
		}, equipmentRightColW),
	).CrossAlign(primitives.CrossAxisStart).Gap(0)
}

func (w *EquipmentWindow) gearLeftColumn(ctx Context, itemInfo *ItemWindows) widget.Widget {
	body := w.gearEquipBody(ctx, itemInfo)
	if clampGearLeftTab(w.leftTab) == gearLeftTabCostume {
		body = w.gearCostumeBody(ctx, itemInfo)
	}
	return primitives.Box(
		w.gearLeftTabs(),
		body,
	).Width(float32(equipmentWindowWidth)).
		PaddingLeft(float32(equipmentWindowPad)).
		PaddingRight(float32(equipmentWindowPad)).
		PaddingTop(float32(equipmentWindowPad)).
		Gap(0).
		Height(float32(equipmentLeftColumnHeight()))
}

func (w *EquipmentWindow) widgetTree(ctx Context, itemInfo *ItemWindows, cart *CartWindow) widget.Widget {
	gearW, gearH := gearWindowSize()
	return Win(
		Title("Gear"),
		CloseButton(true),
		OnClose(func() {
			w.Window.Close()
			w.Publish(ctx)
		}),
		Size(float32(gearW), float32(gearH)),
		Content(
			primitives.Box(
				primitives.HBox(
					w.gearLeftColumn(ctx, itemInfo),
					gearStatsColumn(ctx, w.statTab, w.showStatTab),
				).
					Gap(float32(equipmentWindowPad)).
					CrossAlign(primitives.CrossAxisStart),
				gearCompositeBand(sessionStats(ctx.Session)),
			).
				Gap(float32(equipmentWindowPad)).
				CrossAlign(primitives.CrossAxisStretch),
		),
		Footer(w.footerWidgets(ctx, itemInfo, cart)...),
	)
}

func (w *EquipmentWindow) footerWidgets(ctx Context, itemInfo *ItemWindows, cart *CartWindow) []widget.Widget {
	children := []widget.Widget{
		primitives.Box(
			rotheme.Checkbox(
				checkbox.Checked(ctx.Session != nil && ctx.Session.ShowEquip),
				checkbox.LabelOpt("Show Equip"),
				checkbox.OnToggle(func(enabled bool) {
					if ctx.Session != nil {
						ctx.Session.ShowEquip = enabled
					}
					if ctx.Network != nil {
						_ = ctx.Network.SendShowEquipConfig(enabled)
					}
					w.SetContent(w.widgetTree(ctx, itemInfo, cart))
					w.Publish(ctx)
				}),
			),
		).
			Width(float32(equipmentFooterCheckW)).
			Height(float32(equipmentFooterCheckH)),
		primitives.Expanded(primitives.Box()),
	}
	if inventoryBagHasCart(ctx) {
		children = append(children, rotheme.Button("Cart", func() {
			if cart != nil {
				cart.Toggle(ctx)
			}
		}))
	}
	if label := equipmentRemoveOptionLabel(ctx); label != "" {
		children = append(children, rotheme.Button(label, func() {
			w.removeOption(ctx)
		}))
	}
	return children
}

func (w *EquipmentWindow) slotPair(ctx Context, itemInfo *ItemWindows, left, right equipmentSlotDef) widget.Widget {
	return primitives.HBox(
		w.slotWidget(ctx, itemInfo, left, equipmentLeftColW),
		primitives.Box().
			Width(float32(equipmentCenterColW)).
			Height(float32(equipmentRowH)),
		w.slotWidget(ctx, itemInfo, right, equipmentRightColW),
	).Height(float32(equipmentRowH)).Gap(0)
}

func (w *EquipmentWindow) slotWidget(ctx Context, itemInfo *ItemWindows, slot equipmentSlotDef, width int) widget.Widget {
	if !equipmentSlotVisible(ctx.Session, slot) {
		return primitives.Box().
			Width(float32(width)).
			Height(float32(equipmentRowH))
	}
	item, hasItem := equippedItemForSlot(ctx.Session, slot.location)
	return newEquipmentSlotWidget(equipmentSlotWidgetConfig{
		slot:    slot,
		item:    item,
		icon:    w.itemIconImage(ctx.Resources, item),
		hasItem: hasItem,
		width:   width,
		res:     ctx.Resources,
		onClick: func(item session.InventoryItem) {
			w.hideTooltip()
			w.activateItem(ctx, item)
		},
		onHover: func(item session.InventoryItem) { w.showTooltip(ctx, item) },
		onLeave: func() { w.hideTooltip() },
		onRightClick: func(item session.InventoryItem) {
			w.hideTooltip()
			if itemInfo != nil {
				x, y := 0, 0
				if ctx.Input != nil {
					x, y = ctx.Input.MouseX, ctx.Input.MouseY
				}
				itemInfo.openItem(ctx, item, x, y)
			}
		},
	})
}

func (w *EquipmentWindow) showTooltip(ctx Context, item session.InventoryItem) {
	if item.ItemID == 0 || ctx.Input == nil {
		w.hideTooltip()
		return
	}
	text := inventoryItemDisplayName(ctx.Resources, item)
	w.tooltip.Show(ctx, text, ctx.Input.MouseX, ctx.Input.MouseY+equipmentTooltipBelow, ctx.Input.MouseY-equipmentTooltipAbove)
}

func (w *EquipmentWindow) hideTooltip() {
	w.tooltip.Hide()
}

func (w *EquipmentWindow) DrawTooltip(ctx Context, screen *render.Frame) {
	w.tooltip.Draw(ctx, screen)
}

func (w *EquipmentWindow) AcceptInventoryDrop(ctx Context, item session.InventoryItem, mx, my int) bool {
	designW, designH := gearWindowSize()
	w.EnsureWindow(designW, designH)
	gearW, gearH := w.currentSize(designW, designH)
	if !w.IsOpen() || !pointInRect(mx, my, w.x, w.y, gearW, gearH) {
		return false
	}
	if inventoryItemCanEquip(item) {
		equipInventoryItem(ctx, item)
	}
	return true
}

func (w *EquipmentWindow) itemIconImage(manager *res.Manager, item session.InventoryItem) image.Image {
	if manager == nil || item.ItemID == 0 {
		return nil
	}
	key := equipmentItemIconKey{itemID: item.ItemID, identified: item.Identified}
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
		w.icons = make(map[equipmentItemIconKey]image.Image)
	}
	w.icons[key] = img
	return ApplyIconUpscaling(manager, img)
}

func (w *EquipmentWindow) markIconMiss(key equipmentItemIconKey) {
	if w.iconMiss == nil {
		w.iconMiss = make(map[equipmentItemIconKey]struct{})
	}
	w.iconMiss[key] = struct{}{}
}

type staticImageWidget struct {
	widget.WidgetBase
	image  image.Image
	width  int
	height int
}

func newStaticImageWidget(img image.Image, width, height int) *staticImageWidget {
	w := &staticImageWidget{
		image:  img,
		width:  width,
		height: height,
	}
	w.SetVisible(true)
	w.SetEnabled(false)
	return w
}

func (w *staticImageWidget) Layout(ctx widget.Context, constraints geometry.Constraints) geometry.Size {
	size := constraints.Constrain(geometry.Sz(float32(w.width)*rotheme.ContentScale(), float32(w.height)*rotheme.ContentScale()))
	w.SetBounds(geometry.FromPointSize(w.Position(), size))
	return size
}

func (w *staticImageWidget) Draw(ctx widget.Context, canvas widget.Canvas) {
	if !w.IsVisible() || w.image == nil {
		return
	}
	drawFittedImage(canvas, w.image, w.Bounds())
}

func (w *staticImageWidget) Event(ctx widget.Context, e event.Event) bool {
	return false
}

func (w *EquipmentWindow) activateItem(ctx Context, item session.InventoryItem) {
	now := time.Now()
	if w.lastClickItem != item.Index || now.Sub(w.lastClickAt) > 360*time.Millisecond {
		w.lastClickItem = item.Index
		w.lastClickAt = now
		return
	}
	w.lastClickItem = 0
	w.lastClickAt = time.Time{}
	if ctx.Network == nil {
		return
	}
	if err := ctx.Network.SendTakeoffEquip(item.Index); err != nil {
		return
	}
}

func (w *EquipmentWindow) removeOption(ctx Context) {
	if ctx.Network == nil {
		return
	}
	_ = ctx.Network.SendRemoveOption()
}

func equipmentRemoveOptionLabel(ctx Context) string {
	if equipmentHasPeco(ctx) {
		return "Peco Off"
	}
	if inventoryBagHasCart(ctx) {
		return "Cart Off"
	}
	return ""
}

func equipmentHasPeco(ctx Context) bool {
	effectState := selectedCharacter(ctx.Session).Option
	if ctx.World != nil && (ctx.World.Player.HasState || ctx.World.Player.EffectState != 0) {
		effectState = ctx.World.Player.EffectState
	}
	return effectState&db.EffectStateRiding != 0
}

func equipmentSnapshot(s *session.Session) string {
	if s == nil {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "job=%d;", selectedCharacter(s).Job)
	fmt.Fprintf(&b, "showEquip=%t;", s.ShowEquip)
	for _, item := range s.Inventory.Items {
		if !item.Equip || !item.Equipped {
			continue
		}
		fmt.Fprintf(&b, "%d:%d:%d:%d:%d;", item.Index, item.ItemID, item.WearLocation, item.Amount, item.Refine)
	}
	return b.String()
}

type equipmentSlotWidgetConfig struct {
	slot         equipmentSlotDef
	item         session.InventoryItem
	icon         image.Image
	hasItem      bool
	width        int
	res          *res.Manager
	onClick      func(session.InventoryItem)
	onHover      func(session.InventoryItem)
	onLeave      func()
	onRightClick func(session.InventoryItem)
}

type equipmentSlotWidget struct {
	widget.WidgetBase
	cfg     equipmentSlotWidgetConfig
	hovered bool
}

func newEquipmentSlotWidget(cfg equipmentSlotWidgetConfig) *equipmentSlotWidget {
	w := &equipmentSlotWidget{cfg: cfg}
	w.SetVisible(true)
	w.SetEnabled(true)
	return w
}

func (w *equipmentSlotWidget) Layout(ctx widget.Context, constraints geometry.Constraints) geometry.Size {
	size := constraints.Constrain(geometry.Sz(float32(w.cfg.width)*rotheme.ContentScale(), float32(equipmentRowH)*rotheme.ContentScale()))
	w.SetBounds(geometry.FromPointSize(w.Position(), size))
	return size
}

func (w *equipmentSlotWidget) Draw(ctx widget.Context, canvas widget.Canvas) {
	if !w.IsVisible() {
		return
	}
	bounds := w.Bounds()
	line := rotheme.Default.Colors.WindowBorder
	if w.hovered && w.cfg.hasItem {
		line = rotheme.Default.Colors.ButtonBorder
	}
	if w.cfg.slot.side != equipmentSlotCenter {
		canvas.DrawLine(
			geometry.Pt(bounds.Min.X, bounds.Max.Y-1),
			geometry.Pt(bounds.Max.X, bounds.Max.Y-1),
			line,
			1,
		)
	}

	color := rotheme.Default.Colors.MutedText
	text := w.cfg.slot.label
	if w.cfg.hasItem {
		color = rotheme.Default.Colors.Text
		text = inventoryItemDisplayName(w.cfg.res, w.cfg.item)
		if w.cfg.slot.side == equipmentSlotCenter && w.cfg.icon != nil {
			text = ""
		}
		if w.cfg.item.Refine > 0 {
			text = "+" + formatHUDNumber(int64(w.cfg.item.Refine)) + " " + text
		}
		if equipmentSlotShowsAmount(w.cfg.slot, w.cfg.item) {
			if text == "" {
				text = fmt.Sprintf("%d", w.cfg.item.Amount)
			} else {
				text = fmt.Sprintf("%s %d", text, w.cfg.item.Amount)
			}
		}
	}
	textBounds := equipmentSlotTextBounds(bounds, w.cfg.slot, w.cfg.icon)
	if w.cfg.icon != nil {
		drawFittedImage(canvas, w.cfg.icon, equipmentSlotIconRect(bounds, w.cfg.slot))
	}
	align := equipmentSlotTextAlign(w.cfg.slot)
	if w.cfg.slot.side == equipmentSlotCenter && w.cfg.icon != nil {
		align = widget.TextAlignRight
	}
	size := rotheme.Default.Typography.TextSize
	text = ellipsizeTextWidth(text, textBounds.Width(), func(s string) float32 {
		return rotheme.MeasureText(canvas, s, size, false)
	})
	rotheme.DrawText(
		canvas,
		text,
		textBounds,
		size,
		color,
		false,
		align,
	)
}

func (w *equipmentSlotWidget) Event(ctx widget.Context, e event.Event) bool {
	if !w.IsVisible() || !w.IsEnabled() {
		return false
	}
	mouse, ok := e.(*event.MouseEvent)
	if !ok {
		return false
	}
	switch mouse.MouseType {
	case event.MouseEnter, event.MouseMove:
		w.hovered = true
		if w.cfg.hasItem {
			if w.cfg.onHover != nil {
				w.cfg.onHover(w.cfg.item)
			}
			ctx.SetCursor(widget.CursorPointer)
		} else if w.cfg.onLeave != nil {
			w.cfg.onLeave()
		}
		return w.cfg.hasItem
	case event.MouseLeave:
		w.hovered = false
		if w.cfg.onLeave != nil {
			w.cfg.onLeave()
		}
		ctx.SetCursor(widget.CursorDefault)
		return false
	case event.MousePress:
		if !w.cfg.hasItem {
			return true
		}
		switch mouse.Button {
		case event.ButtonLeft:
			if w.cfg.onClick != nil {
				w.cfg.onClick(w.cfg.item)
			}
			return true
		case event.ButtonRight:
			if w.cfg.onRightClick != nil {
				w.cfg.onRightClick(w.cfg.item)
			}
			return true
		}
	}
	return w.cfg.hasItem
}

func equipmentSlotIconPosition(bounds geometry.Rect, slot equipmentSlotDef, icon image.Image) geometry.Point {
	iconBounds := icon.Bounds()
	width := float32(iconBounds.Dx())
	height := float32(iconBounds.Dy())
	y := bounds.Min.Y + (bounds.Height()-height)/2
	switch slot.side {
	case equipmentSlotRight:
		return geometry.Pt(bounds.Max.X-width-equipmentIconPad, y)
	case equipmentSlotCenter:
		return geometry.Pt(bounds.Min.X+(bounds.Width()-width)/2, y)
	default:
		return geometry.Pt(bounds.Min.X+equipmentIconPad, y)
	}
}

func equipmentSlotTextBounds(bounds geometry.Rect, slot equipmentSlotDef, icon image.Image) geometry.Rect {
	scale := equipmentSlotScale(bounds, slot)
	pad := equipmentTextPad * scale
	inset := equipmentTextInset * scale
	if icon == nil {
		return geometry.NewRect(bounds.Min.X+pad, bounds.Min.Y+pad, bounds.Width()-inset, bounds.Height()-inset)
	}
	iconWidth := equipmentSlotIconRect(bounds, slot).Width()
	lead := equipmentIconTextLead * scale
	trail := equipmentIconTextTrail * scale
	switch slot.side {
	case equipmentSlotRight:
		return geometry.NewRect(bounds.Min.X+pad, bounds.Min.Y+pad, bounds.Width()-iconWidth-trail, bounds.Height()-inset)
	case equipmentSlotCenter:
		return geometry.NewRect(bounds.Min.X+pad, bounds.Min.Y+equipmentCenterTextTop*scale, bounds.Width()-inset, bounds.Height()-inset)
	default:
		return geometry.NewRect(bounds.Min.X+iconWidth+lead, bounds.Min.Y+pad, bounds.Width()-iconWidth-trail, bounds.Height()-inset)
	}
}

func equipmentSlotTextAlign(slot equipmentSlotDef) widget.TextAlign {
	if slot.side == equipmentSlotRight {
		return widget.TextAlignRight
	}
	if slot.side == equipmentSlotCenter {
		return widget.TextAlignCenter
	}
	return widget.TextAlignLeft
}

func equipmentSlotShowsAmount(slot equipmentSlotDef, item session.InventoryItem) bool {
	return slot.location == db.EquipAmmo && item.Amount > 0
}

func equippedItemForSlot(s *session.Session, location uint32) (session.InventoryItem, bool) {
	if s == nil || location == 0 {
		return session.InventoryItem{}, false
	}
	for _, item := range s.Inventory.Items {
		if !item.Equip || !item.Equipped || item.WearLocation&location == 0 {
			continue
		}
		return item, true
	}
	return session.InventoryItem{}, false
}

func equipmentSlotVisible(s *session.Session, slot equipmentSlotDef) bool {
	if slot.location != db.EquipAmmo {
		return true
	}
	if s == nil {
		return false
	}
	return jobSupportsAmmo(int(selectedCharacter(s).Job))
}

func jobSupportsAmmo(job int) bool {
	switch job {
	case 3, 11, 19, 20, 24,
		4004, 4012, 4020, 4021,
		4026, 4034, 4042, 4043,
		4056, 4068, 4069:
		return true
	default:
		return false
	}
}

func ellipsizeTextWidth(text string, width float32, measure func(string) float32) string {
	if text == "" || width <= 0 || measure == nil {
		return ""
	}
	if measure(text) <= width {
		return text
	}
	ellipsis := "…"
	ellipsisW := measure(ellipsis)
	if ellipsisW >= width {
		return ellipsis
	}
	runes := []rune(text)
	lo, hi := 0, len(runes)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if measure(string(runes[:mid])+ellipsis) <= width {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	if lo <= 0 {
		return ellipsis
	}
	return string(runes[:lo]) + ellipsis
}
