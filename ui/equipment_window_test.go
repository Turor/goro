package ui

import (
	"math"
	"strings"
	"testing"

	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/db"
	"github.com/kivutar/goro/input"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/session"
	"github.com/kivutar/goro/world"
)

func TestEquippedItemForSlotUsesEquippedWearLocation(t *testing.T) {
	s := &session.Session{
		Inventory: session.Inventory{
			Items: []session.InventoryItem{
				{Index: 1, ItemID: 1201, Location: db.EquipWeapon, Equip: true},
				{Index: 2, ItemID: 2101, Location: db.EquipShield, WearLocation: db.EquipShield, Equip: true, Equipped: true},
			},
		},
	}

	item, ok := equippedItemForSlot(s, db.EquipShield)
	if !ok {
		t.Fatal("expected shield slot item")
	}
	if item.Index != 2 || item.ItemID != 2101 {
		t.Fatalf("slot item = %+v, want equipped shield", item)
	}
	if _, ok := equippedItemForSlot(s, db.EquipWeapon); ok {
		t.Fatal("unequipped weapon should not be shown in equipment slot")
	}
}

func TestAccessoryWindowAndEquipSelectionUseOccupiedSlots(t *testing.T) {
	for _, worn := range []uint32{db.EquipAccessory1, db.EquipAccessory2} {
		free := (db.EquipAccessory1 | db.EquipAccessory2) &^ worn
		ring := session.InventoryItem{Index: 11, ItemID: 2601, Type: db.ItemTypeArmor,
			Location: db.EquipAccessory1 | db.EquipAccessory2, WearLocation: worn, Equip: true, Equipped: true}
		s := &session.Session{Inventory: session.Inventory{Items: []session.InventoryItem{ring}}}
		if item, ok := equippedItemForSlot(s, worn); !ok || item.Index != ring.Index {
			t.Fatalf("missing Ring in worn slot 0x%04X", worn)
		}
		if _, ok := equippedItemForSlot(s, free); ok {
			t.Fatalf("Ring duplicated in free slot 0x%04X", free)
		}
		next := session.InventoryItem{Index: 12, ItemID: 2602, Type: db.ItemTypeArmor,
			Location: db.EquipAccessory1 | db.EquipAccessory2, Equip: true}
		if got := inventoryItemEquipLocationForSession(s, next); got != free {
			t.Fatalf("next accessory chooses 0x%04X, want free slot 0x%04X", got, free)
		}
		before := equipmentSnapshot(s)
		s.Inventory.Items[0].WearLocation = free
		if equipmentSnapshot(s) == before {
			t.Fatal("moving the Ring did not invalidate the equipment window")
		}
	}
}

func TestEquipmentWindowKeepsGenuineMultipleSlotEquipment(t *testing.T) {
	item := session.InventoryItem{Index: 11, ItemID: 1151, Location: db.EquipWeapon | db.EquipShield,
		WearLocation: db.EquipWeapon | db.EquipShield, Equip: true, Equipped: true}
	s := &session.Session{Inventory: session.Inventory{Items: []session.InventoryItem{item}}}
	for _, slot := range []uint32{db.EquipWeapon, db.EquipShield} {
		if got, ok := equippedItemForSlot(s, slot); !ok || got.Index != item.Index {
			t.Fatalf("two-handed item missing from slot 0x%04X", slot)
		}
	}
}

func TestViewedEquipmentUsesOccupiedAccessorySlot(t *testing.T) {
	w := &ViewEquipmentWindow{}
	w.Open(Context{ScreenW: 800, ScreenH: 600}, network.ViewedEquipment{
		Name: "Alice",
		Items: []network.InventoryItem{{Index: 11, ItemID: 2601, Type: db.ItemTypeArmor,
			Location: db.EquipAccessory1 | db.EquipAccessory2, WearLocation: db.EquipAccessory2,
			Amount: 1, Equip: true, Equipped: true}},
	}, nil)
	if _, ok := w.itemForSlot(db.EquipAccessory1); ok {
		t.Fatal("viewed Ring duplicated in the empty slot")
	}
	if item, ok := w.itemForSlot(db.EquipAccessory2); !ok || item.ItemID != 2601 {
		t.Fatal("viewed Ring missing from its occupied slot")
	}
}

func TestEquipmentSlotShowsAmountOnlyForAmmo(t *testing.T) {
	if !equipmentSlotShowsAmount(equipmentSlotDef{location: db.EquipAmmo}, session.InventoryItem{Amount: 120}) {
		t.Fatal("equipped ammo should show stack amount")
	}
	if equipmentSlotShowsAmount(equipmentSlotDef{location: db.EquipAmmo}, session.InventoryItem{}) {
		t.Fatal("empty ammo amount should not be shown")
	}
	if equipmentSlotShowsAmount(equipmentSlotDef{location: db.EquipWeapon}, session.InventoryItem{Amount: 1}) {
		t.Fatal("weapon amount should not be shown")
	}
}

func TestEquipmentWindowOpensCentered(t *testing.T) {
	window := EquipmentWindow{}
	window.Toggle(Context{ScreenW: 1280, ScreenH: 720})

	if !window.Window.IsOpen() {
		t.Fatal("equipment window did not open")
	}
	gearW, gearH := gearWindowSize()
	if window.Window.x != (1280-gearW)/2 || window.Window.y != (720-gearH)/2 {
		t.Fatalf("equipment position = %d,%d, want centered", window.Window.x, window.Window.y)
	}
}

func TestEquipmentWindowHeightHasNoCartContentRow(t *testing.T) {
	want := ROWindowTitleHeight + equipmentWindowPad*2 + equipmentPreviewImageH + equipmentRowH + ROWindowFooterHeight
	if equipmentWindowHeight != want {
		t.Fatalf("viewed-equipment height = %d, want paperdoll content-fitting height %d", equipmentWindowHeight, want)
	}
}

func TestEquipmentWindowCartActionsAreInFooter(t *testing.T) {
	window := &EquipmentWindow{}
	withoutCart := window.footerWidgets(Context{Session: &session.Session{}}, nil, nil)
	if len(withoutCart) != 2 {
		t.Fatalf("footer children without cart = %d, want checkbox and spacer", len(withoutCart))
	}
	withCart := window.footerWidgets(Context{Session: &session.Session{Cart: session.Cart{MaxAmount: 1}}}, nil, &CartWindow{})
	if len(withCart) != 4 {
		t.Fatalf("footer children with cart = %d, want checkbox, spacer, Cart, and Cart Off", len(withCart))
	}
}

func TestEquipmentWindowPecoActionIsInFooter(t *testing.T) {
	window := &EquipmentWindow{}
	ctx := Context{Session: &session.Session{
		Selected: session.Character{ID: 1, Job: db.JobKnight, Option: db.EffectStateRiding},
	}}

	children := window.footerWidgets(ctx, nil, nil)
	if len(children) != 3 {
		t.Fatalf("footer children with Peco = %d, want checkbox, spacer, and Peco Off", len(children))
	}
	if got := equipmentRemoveOptionLabel(ctx); got != "Peco Off" {
		t.Fatalf("remove option label = %q, want Peco Off", got)
	}
}

func TestEquipmentWindowPecoStatePrefersCurrentWorldState(t *testing.T) {
	ctx := Context{
		Session: &session.Session{
			Selected: session.Character{ID: 1, Job: db.JobKnight, Option: db.EffectStateRiding},
		},
		World: &world.World{Player: world.Actor{ID: 1, HasState: true}},
	}

	if equipmentHasPeco(ctx) {
		t.Fatal("current unmounted world state should override stale selected-character state")
	}
}

func TestEquipmentWindowTooltipTracksHoveredItem(t *testing.T) {
	window := EquipmentWindow{}
	item := session.InventoryItem{Index: 3, ItemID: 1201, Identified: true}
	ctx := Context{Input: input.NewState(), ScreenW: 800, ScreenH: 600, UIManager: NewManager()}

	window.showTooltip(ctx, item)
	if !window.tooltip.Open() {
		t.Fatal("tooltip should be open")
	}
	if got := window.tooltip.Text(); got != "item 1201" {
		t.Fatalf("tooltip text = %q", got)
	}

	window.hideTooltip()
	if window.tooltip.Open() {
		t.Fatal("tooltip not cleared")
	}
}

func TestInventoryEquipLocationChoosesFreeAccessorySlot(t *testing.T) {
	item := session.InventoryItem{Index: 7, ItemID: 2601, Type: db.ItemTypeArmor, Location: db.EquipAccessory1 | db.EquipAccessory2, Equip: true}
	s := &session.Session{
		Inventory: session.Inventory{
			Items: []session.InventoryItem{
				{Index: 3, ItemID: 2601, Type: db.ItemTypeArmor, Location: db.EquipAccessory1, WearLocation: db.EquipAccessory1, Equip: true, Equipped: true},
			},
		},
	}

	if got := inventoryItemEquipLocationForSession(s, item); got != db.EquipAccessory2 {
		t.Fatalf("location = 0x%04X, want second accessory slot 0x%04X", got, db.EquipAccessory2)
	}
}

func TestInventoryEquipLocationKeepsAccessoryMaskWhenBothSlotsFull(t *testing.T) {
	item := session.InventoryItem{Index: 7, ItemID: 2601, Type: db.ItemTypeArmor, Location: db.EquipAccessory1 | db.EquipAccessory2, Equip: true}
	s := &session.Session{
		Inventory: session.Inventory{
			Items: []session.InventoryItem{
				{Index: 3, ItemID: 2601, Type: db.ItemTypeArmor, Location: db.EquipAccessory1, WearLocation: db.EquipAccessory1, Equip: true, Equipped: true},
				{Index: 4, ItemID: 2602, Type: db.ItemTypeArmor, Location: db.EquipAccessory2, WearLocation: db.EquipAccessory2, Equip: true, Equipped: true},
			},
		},
	}

	if got := inventoryItemEquipLocationForSession(s, item); got != db.EquipAccessory1 {
		t.Fatalf("location = 0x%04X, want first accessory replacement 0x%04X", got, db.EquipAccessory1)
	}
}

func TestEquipmentWindowConsumesInventoryDrop(t *testing.T) {
	window := EquipmentWindow{}
	window.EnsureWindow(equipmentWindowWidth, equipmentWindowHeight)
	window.Window.OpenAt(32, 32, nil)

	ok := window.AcceptInventoryDrop(Context{}, session.InventoryItem{Index: 7, ItemID: 2601, Type: db.ItemTypeArmor, Equip: true}, 40, 40)
	if !ok {
		t.Fatal("drop over equipment window was not consumed")
	}
}

func TestEquipmentWindowSingleClickDoesNotUnequip(t *testing.T) {
	window := EquipmentWindow{}
	item := session.InventoryItem{Index: 7, ItemID: 2601, Type: db.ItemTypeArmor, Equip: true, Equipped: true}

	window.activateItem(Context{}, item)
	if window.lastClickItem != item.Index {
		t.Fatalf("first click lastClickItem = %d, want %d", window.lastClickItem, item.Index)
	}

	window.activateItem(Context{}, item)
	if window.lastClickItem != 0 {
		t.Fatalf("second click lastClickItem = %d, want reset after double click", window.lastClickItem)
	}
}

func TestEllipsizeTextWidthFitsAndAddsEllipsis(t *testing.T) {
	measure := func(s string) float32 {
		return float32(len([]rune(s))) * 10
	}
	if got := ellipsizeTextWidth("Hat", 50, measure); got != "Hat" {
		t.Fatalf("short name = %q, want unchanged", got)
	}
	got := ellipsizeTextWidth("Costume Dropping Shadow", 80, measure)
	if got == "Costume Dropping Shadow" {
		t.Fatal("long name should truncate")
	}
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("truncated name %q should end with an ellipsis", got)
	}
	if measure(got) > 80 {
		t.Fatalf("truncated name %q is %g wide, want <= 80", got, measure(got))
	}
	if ellipsizeTextWidth("Anything", 0, measure) != "" {
		t.Fatal("zero width should yield an empty string")
	}
}

func TestGearCostumeAndShadowSlotsFitTheirColumns(t *testing.T) {
	if equipmentCostumeRows != 2 || equipmentShadowRows != 3 {
		t.Fatalf("slot strip rows = costume %d shadow %d, want 2 and 3", equipmentCostumeRows, equipmentShadowRows)
	}
	rowW := equipmentLeftColW + equipmentCenterColW + equipmentRightColW
	if rowW > equipmentWindowWidth-equipmentWindowPad*2 {
		t.Fatalf("paired slot row width %d overflows the paperdoll content width %d", rowW, equipmentWindowWidth-equipmentWindowPad*2)
	}
	// Each label cell is a full side column, not a quarter of the row.
	if equipmentLeftColW < equipmentWindowWidth/4 || equipmentRightColW < equipmentWindowWidth/4 {
		t.Fatalf("side columns %d/%d should be wider than a 4-across cell", equipmentLeftColW, equipmentRightColW)
	}
}

func TestGearWindowHeightFitsPaperdollAndCompositeBand(t *testing.T) {
	_, height := gearWindowSize()
	contentH := equipmentLeftColumnHeight() + equipmentWindowPad + gearCompositeBandHeight()
	want := ROWindowTitleHeight + contentH + ROWindowFooterHeight
	if height != want {
		t.Fatalf("gear height = %d, want tight content height %d", height, want)
	}
}

func TestGearWindowSectionGapsFollowTheBand(t *testing.T) {
	ctx := Context{Session: &session.Session{}, ScreenW: 1280, ScreenH: 720}
	window := &EquipmentWindow{}
	window.Toggle(ctx)

	setsBottom, compositeTop, lastRowBottom, footerTop, treeH := gearSectionGapLayout(t, ctx, window)
	if math.Abs(float64(treeH-float32(mustGearHeight()))) > 1 {
		t.Fatalf("laid-out gear height = %.1f, want the content-fit size %d", treeH, mustGearHeight())
	}
	gapAbove := compositeTop - setsBottom
	if math.Abs(float64(gapAbove-float32(equipmentWindowPad))) > 1 {
		t.Fatalf("gap from Sets to Composite = %.1f, want one section gap %d", gapAbove, equipmentWindowPad)
	}
	gapBelow := footerTop - lastRowBottom
	if math.Abs(float64(gapBelow-statsWindowPad)) > 1.5 {
		t.Fatalf("gap from last composite row to the footer = %.1f, want the band's bottom padding %.0f", gapBelow, statsWindowPad)
	}

	window.showStatTab(gearStatTabTrait)
	_, compositeTop, _, _, _ = gearSectionGapLayout(t, ctx, window)
	tree := layoutGearTree(t, ctx, window)
	var crtBottom float32
	var foundCRT bool
	walkAbs(tree, geometry.Point{}, func(current widget.Widget, abs geometry.Rect) {
		text, ok := current.(interface{ Content() string })
		if !ok || text.Content() != "CRT" {
			return
		}
		crtBottom = abs.Max.Y
		foundCRT = true
	})
	if !foundCRT {
		t.Fatal("4th-tab CRT row was not in the tree")
	}
	if crtBottom > compositeTop+1 {
		t.Fatalf("4th-tab CRT row bottom %.1f is clipped by the Composite band at %.1f", crtBottom, compositeTop)
	}

	window.showLeftTab(gearLeftTabCostume)
	costumeTree := layoutGearTree(t, ctx, window)
	var costumeH, costumeCompositeTop float32
	var foundCostume, foundShadow, foundSets bool
	if b, ok := widgetBounds(costumeTree); ok {
		costumeH = b.Height()
	}
	walkAbs(costumeTree, geometry.Point{}, func(current widget.Widget, abs geometry.Rect) {
		if text, ok := current.(interface{ Content() string }); ok && text.Content() == "Composite" {
			costumeCompositeTop = abs.Min.Y
		}
		if slot, ok := current.(*equipmentSlotWidget); ok {
			switch slot.cfg.slot.location {
			case db.EquipCostumeHeadTop, db.EquipCostumeHeadMid, db.EquipCostumeHeadBottom, db.EquipCostumeRobe:
				foundCostume = true
			case db.EquipShadowWeapon, db.EquipShadowArmor, db.EquipShadowShield, db.EquipShadowShoes, db.EquipShadowLeftAccessory, db.EquipShadowRightAccessory:
				foundShadow = true
			}
		}
		if math.Abs(float64(abs.Height()-float32(equipmentLoadoutH))) <= 1 && abs.Max.Y <= costumeCompositeTop+1 && abs.Min.Y > float32(ROWindowTitleHeight+equipmentWindowPad+gearLeftTabChromeHeight()) {
			foundSets = true
		}
	})
	if math.Abs(float64(costumeH-treeH)) > 1 {
		t.Fatalf("costume tab resized the window: height %.1f, want %.1f", costumeH, treeH)
	}
	if math.Abs(float64(costumeCompositeTop-compositeTop)) > 1 {
		t.Fatalf("costume tab moved Composite from %.1f to %.1f", compositeTop, costumeCompositeTop)
	}
	if !foundCostume {
		t.Fatal("Costume tab is missing costume slots")
	}
	if foundShadow {
		t.Fatal("shadow slots should stay on the Equip tab")
	}
	if foundSets {
		t.Fatal("Sets should stay on the Equip tab")
	}
	w1, h1 := gearWindowSize()
	window.showLeftTab(gearLeftTabEquip)
	w2, h2 := gearWindowSize()
	if w1 != w2 || h1 != h2 {
		t.Fatalf("gearWindowSize changed with the left tab: %dx%d vs %dx%d", w1, h1, w2, h2)
	}
}

func TestGearLeftTabDefaultsToEquip(t *testing.T) {
	window := &EquipmentWindow{}
	if window.LeftTab() != gearLeftTabEquip {
		t.Fatalf("left tab = %d, want Equip (%d)", window.LeftTab(), gearLeftTabEquip)
	}
	window.SetLeftTab(99)
	if window.LeftTab() != gearLeftTabEquip {
		t.Fatalf("out-of-range left tab = %d, want Equip", window.LeftTab())
	}
}

func mustGearHeight() int {
	_, h := gearWindowSize()
	return h
}

func layoutGearTree(t *testing.T, ctx Context, window *EquipmentWindow) widget.Widget {
	t.Helper()
	tree := window.widgetTree(ctx, nil, nil)
	w, h := gearWindowSize()
	tree.Layout(widget.NewContext(), geometry.Tight(geometry.Sz(float32(w), float32(h))))
	return tree
}

func widgetBounds(w widget.Widget) (geometry.Rect, bool) {
	b, ok := w.(interface{ Bounds() geometry.Rect })
	if !ok {
		return geometry.Rect{}, false
	}
	return b.Bounds(), true
}

func walkAbs(root widget.Widget, origin geometry.Point, fn func(widget.Widget, geometry.Rect)) {
	var walk func(widget.Widget, geometry.Point)
	walk = func(current widget.Widget, origin geometry.Point) {
		if current == nil {
			return
		}
		b, ok := widgetBounds(current)
		if !ok {
			for _, child := range current.Children() {
				walk(child, origin)
			}
			return
		}
		abs := geometry.NewRect(origin.X+b.Min.X, origin.Y+b.Min.Y, b.Width(), b.Height())
		fn(current, abs)
		childOrigin := geometry.Pt(origin.X+b.Min.X, origin.Y+b.Min.Y)
		for _, child := range current.Children() {
			walk(child, childOrigin)
		}
	}
	walk(root, origin)
}

func gearSectionGapLayout(t *testing.T, ctx Context, window *EquipmentWindow) (setsBottom, compositeTop, lastRowBottom, footerTop, treeH float32) {
	t.Helper()
	tree := layoutGearTree(t, ctx, window)
	if b, ok := widgetBounds(tree); ok {
		treeH = b.Height()
	}
	var foundComposite bool
	walkAbs(tree, geometry.Point{}, func(current widget.Widget, abs geometry.Rect) {
		text, ok := current.(interface{ Content() string })
		if !ok || text.Content() != "Composite" {
			return
		}
		compositeTop = abs.Min.Y
		foundComposite = true
	})
	var foundLast bool
	walkAbs(tree, geometry.Point{}, func(current widget.Widget, abs geometry.Rect) {
		if math.Abs(float64(abs.Height()-float32(statsRowH))) > 1 {
			return
		}
		if abs.Min.Y >= compositeTop-1 && abs.Max.Y > lastRowBottom {
			lastRowBottom = abs.Max.Y
			foundLast = true
		}
	})
	var foundSets bool
	walkAbs(tree, geometry.Point{}, func(current widget.Widget, abs geometry.Rect) {
		if math.Abs(float64(abs.Height()-float32(equipmentLoadoutH))) > 1 {
			return
		}
		if abs.Max.Y <= compositeTop+1 && abs.Max.Y >= setsBottom {
			setsBottom = abs.Max.Y
			foundSets = true
		}
	})
	if !foundSets || !foundComposite || !foundLast {
		t.Fatalf("missing laid-out widgets: sets=%t composite=%t last=%t", foundSets, foundComposite, foundLast)
	}
	_, height := gearWindowSize()
	footerTop = float32(height - ROWindowFooterHeight)
	return setsBottom, compositeTop, lastRowBottom, footerTop, treeH
}
