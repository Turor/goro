package game

import (
	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/db"
	"github.com/kivutar/goro/game/scene"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/res"
	"github.com/kivutar/goro/session"
)

func applyInventoryItemList(ctx client.Context, items []network.InventoryItem) {
	if ctx.Session == nil {
		return
	}
	for _, item := range items {
		addOrReplaceSessionInventoryItem(ctx.Session, sessionItemFromNetwork(item))
	}
	rebuildLocalEquipmentAppearance(ctx)
}

func applyStorageItemList(ctx client.Context, items []network.InventoryItem) {
	if ctx.Session == nil {
		return
	}
	ctx.Session.Storage.Open = !ctx.Session.Storage.PasswordPending
	ctx.Session.GuildStorage.Open = false
	for _, item := range items {
		addOrReplaceSessionStorageItem(ctx.Session, sessionItemFromNetwork(item))
	}
}

func applyGuildStorageItemList(ctx client.Context, items []network.InventoryItem) {
	if ctx.Session == nil {
		return
	}
	ctx.Session.GuildStorage.Open = true
	ctx.Session.Storage.Open = false
	for _, item := range items {
		addOrReplaceSessionGuildStorageItem(ctx.Session, sessionItemFromNetwork(item))
	}
}

func applyCartItemList(ctx client.Context, items []network.InventoryItem) {
	if ctx.Session == nil {
		return
	}
	ctx.Session.Cart.Open = true
	for _, item := range items {
		addOrReplaceSessionCartItem(ctx.Session, sessionItemFromNetwork(item))
	}
}

func applyStorageAmount(ctx client.Context, amount network.StorageAmount) {
	if ctx.Session == nil {
		return
	}
	if ctx.Session.GuildStorage.Open {
		ctx.Session.GuildStorage.Amount = int(amount.Amount)
		ctx.Session.GuildStorage.MaxAmount = int(amount.MaxAmount)
		return
	}
	ctx.Session.Storage.Amount = int(amount.Amount)
	ctx.Session.Storage.MaxAmount = int(amount.MaxAmount)
}

func applyCartAmount(ctx client.Context, amount network.CartAmount) {
	if ctx.Session == nil {
		return
	}
	ctx.Session.Cart.Open = true
	ctx.Session.Cart.Amount = int(amount.Amount)
	ctx.Session.Cart.MaxAmount = int(amount.MaxAmount)
	ctx.Session.Cart.Weight = int(amount.Weight)
	ctx.Session.Cart.MaxWeight = int(amount.MaxWeight)
	refreshLocalPlayerMoveSpeed(ctx)
}

func applyStorageItemAdded(ctx client.Context, item network.InventoryItem) {
	if ctx.Session == nil {
		return
	}
	if ctx.Session.GuildStorage.Open {
		addOrReplaceSessionGuildStorageItem(ctx.Session, sessionItemFromNetwork(item))
		return
	}
	// Do not set Storage.Open: the official add packet also follows a quiet
	// storage move (0x0EE2), and opening storage immobilizes the character.
	if ctx.Session.Storage.PasswordPending {
		return
	}
	addPickedSessionStorageItem(ctx.Session, sessionItemFromNetwork(item))
}

func applyCartItemAdded(ctx client.Context, item network.InventoryItem) {
	if ctx.Session == nil {
		return
	}
	addPickedSessionCartItem(ctx.Session, sessionItemFromNetwork(item))
}

func applyStorageItemRemoved(ctx client.Context, item network.StorageItemRemoved) {
	if ctx.Session == nil {
		return
	}
	if ctx.Session.GuildStorage.Open {
		removeSessionGuildStorageItem(ctx.Session, item.Index, int(item.Amount))
		return
	}
	removeSessionStorageItem(ctx.Session, item.Index, int(item.Amount))
}

func applyCartItemRemoved(ctx client.Context, item network.CartItemRemoved) {
	removeSessionCartItem(ctx.Session, item.Index, int(item.Amount))
}

func applyCartClosed(ctx client.Context) {
	if ctx.Session == nil {
		return
	}
	ctx.Session.Cart.Open = false
}

func applyInventoryItemDelete(ctx client.Context, item network.InventoryItemDelete) {
	session.RemoveInventoryItem(ctx.Session, item.Index, int(item.Amount))
	rebuildLocalEquipmentAppearance(ctx)
}

func applyItemIdentifyAck(ctx client.Context, ack network.ItemIdentifyAck) {
	if ctx.Session == nil || !ack.Success {
		return
	}
	for i := range ctx.Session.Inventory.Items {
		if ctx.Session.Inventory.Items[i].Index == ack.Index {
			ctx.Session.Inventory.Items[i].Identified = true
			return
		}
	}
}

func applyItemCompositionAck(ctx client.Context, ack network.ItemCompositionAck) {
	if ctx.Session == nil || !ack.Success {
		return
	}
	cardItem, ok := session.FindInventoryItem(ctx.Session, ack.CardIndex)
	if !ok {
		return
	}
	session.RemoveInventoryItem(ctx.Session, ack.CardIndex, 1)
	for i := range ctx.Session.Inventory.Items {
		if ctx.Session.Inventory.Items[i].Index != ack.EquipIndex {
			continue
		}
		for slot := range ctx.Session.Inventory.Items[i].Cards {
			if ctx.Session.Inventory.Items[i].Cards[slot] == 0 {
				ctx.Session.Inventory.Items[i].Cards[slot] = cardItem.ItemID
				break
			}
		}
		normalizeSessionInventoryItem(&ctx.Session.Inventory.Items[i])
		return
	}
}

func useItemAckIsLocal(ctx client.Context, ack network.UseItemAck) bool {
	// AID identifies an account, never a character. Legacy 0x00A8
	// acknowledgements omit AID and update the local inventory.
	return ctx.Session != nil && (ack.AID == 0 || ack.AID == ctx.Session.AccountID)
}

func applyUseItemAck(ctx client.Context, ack network.UseItemAck) {
	if ack.Result == 0 || !useItemAckIsLocal(ctx, ack) {
		return
	}
	setSessionInventoryItemAmount(ctx.Session, ack.Index, int(ack.Amount))
}

func sessionItemFromNetwork(item network.InventoryItem) session.InventoryItem {
	amount := int(item.Amount)
	if amount <= 0 {
		amount = 1
	}
	sessionItem := session.InventoryItem{
		Index:        item.Index,
		ItemID:       item.ItemID,
		Type:         item.Type,
		Location:     item.Location,
		WearLocation: item.WearLocation,
		Identified:   item.Identified,
		Amount:       amount,
		Equip:        item.Equip || inventoryItemTypeIsEquipment(item.Type),
		Equipped:     item.Equipped,
		Damaged:      item.Damaged,
		Refine:       item.Refine,
		Grade:        item.Grade,
		Cards:        item.Cards,
		Options:      copySessionItemOptions(item.Options),
		ForgeOptions: copySessionForgeOptions(item.ForgeOptions),
	}
	normalizeSessionInventoryItem(&sessionItem)
	return sessionItem
}

func copySessionItemOptions(in [5]network.ItemOption) (out [5]session.ItemOption) {
	for i, opt := range in {
		out[i] = session.ItemOption{Index: opt.Index, Value: opt.Value, Param: opt.Param}
	}
	return out
}

func copySessionForgeOptions(in [3]network.ItemOption) (out [3]session.ItemOption) {
	for i, opt := range in {
		out[i] = session.ItemOption{Index: opt.Index, Value: opt.Value, Param: opt.Param}
	}
	return out
}

func addOrReplaceSessionInventoryItem(s *session.Session, item session.InventoryItem) {
	if s == nil || item.Index == 0 {
		return
	}
	normalizeSessionInventoryItem(&item)
	if item.Amount <= 0 {
		item.Amount = 1
	}
	for i := range s.Inventory.Items {
		if s.Inventory.Items[i].Index != item.Index {
			continue
		}
		s.Inventory.Items[i] = item
		return
	}
	s.Inventory.Items = append(s.Inventory.Items, item)
}

func addOrReplaceSessionStorageItem(s *session.Session, item session.InventoryItem) {
	if s == nil {
		return
	}
	addOrReplaceStorageList(&s.Storage.Items, item)
}

func addOrReplaceSessionGuildStorageItem(s *session.Session, item session.InventoryItem) {
	if s == nil {
		return
	}
	addOrReplaceStorageList(&s.GuildStorage.Items, item)
}

func addOrReplaceStorageList(items *[]session.InventoryItem, item session.InventoryItem) {
	if items == nil || item.Index == 0 {
		return
	}
	normalizeSessionInventoryItem(&item)
	if item.Amount <= 0 {
		item.Amount = 1
	}
	for i := range *items {
		if (*items)[i].Index != item.Index {
			continue
		}
		(*items)[i] = item
		return
	}
	*items = append(*items, item)
}

func addOrReplaceSessionCartItem(s *session.Session, item session.InventoryItem) {
	if s == nil || item.Index == 0 {
		return
	}
	normalizeSessionInventoryItem(&item)
	if item.Amount <= 0 {
		item.Amount = 1
	}
	for i := range s.Cart.Items {
		if s.Cart.Items[i].Index != item.Index {
			continue
		}
		s.Cart.Items[i] = item
		return
	}
	s.Cart.Items = append(s.Cart.Items, item)
}

func applyInventoryEquipAck(ctx client.Context, ack network.InventoryEquipAck) {
	if ctx.Session == nil || !ack.Success || ack.Index == 0 {
		return
	}
	location := ack.Location
	if !ack.Unequip && location == 0 {
		location = inventoryEquipAckDefaultLocation(ctx.Session, ack.Index)
	}
	for i := range ctx.Session.Inventory.Items {
		item := &ctx.Session.Inventory.Items[i]
		if item.Index != ack.Index {
			if !ack.Unequip && location != 0 && item.Equipped && item.WearLocation&location != 0 {
				item.Equipped = false
				item.WearLocation = 0
			}
			continue
		}
		item.Equipped = !ack.Unequip
		if ack.Unequip {
			item.WearLocation = 0
		} else {
			item.WearLocation = location
		}
		if !ack.Unequip {
			item.Equip = true
			normalizeSessionInventoryItem(item)
		}
	}
	rebuildLocalEquipmentAppearance(ctx)
}

func applyEquippedArrow(ctx client.Context, arrow network.EquippedArrow) {
	applyInventoryEquipAck(ctx, network.InventoryEquipAck{
		Index:    arrow.Index,
		Location: db.EquipAmmo,
		Success:  true,
	})
}

func normalizeSessionInventoryItem(item *session.InventoryItem) {
	if item == nil {
		return
	}
	if item.Type == db.ItemTypeCard {
		item.Equip = false
		item.Equipped = false
		item.WearLocation = 0
		return
	}
	if inventoryItemTypeIsEquipment(item.Type) {
		item.Equip = true
	}
	if item.Location == 0 {
		item.Location = inventoryItemDefaultEquipLocation(item.Type)
	}
}

func inventoryEquipAckDefaultLocation(s *session.Session, index uint16) uint32 {
	if s == nil || index == 0 {
		return 0
	}
	for _, item := range s.Inventory.Items {
		if item.Index == index {
			return inventoryItemDefaultEquipLocation(item.Type)
		}
	}
	return 0
}

func rebuildLocalEquipmentAppearance(ctx client.Context) {
	if ctx.Session == nil {
		return
	}
	sawEquipment := false
	hasWeapon := false
	hasShield := false
	weapon := int(ctx.Session.Selected.Weapon)
	shield := int(ctx.Session.Selected.Shield)
	for _, item := range ctx.Session.Inventory.Items {
		if !item.Equip {
			continue
		}
		sawEquipment = true
		if !item.Equipped || item.WearLocation == 0 {
			continue
		}
		occupiesRightHand := item.WearLocation&db.EquipWeapon != 0
		occupiesLeftHand := item.WearLocation&db.EquipShield != 0
		if occupiesRightHand {
			hasWeapon = true
			weapon = int(item.ItemID)
		}
		if occupiesLeftHand && !occupiesRightHand {
			hasShield = true
			shield = int(item.ItemID)
		}
	}
	if !sawEquipment {
		return
	}
	if !hasWeapon {
		weapon = 0
	}
	if !hasShield {
		shield = 0
	}
	updateLocalWeaponAppearance(ctx, weapon, shield)
}

func normalAttackRangeFromEquippedItems(s *session.Session, manager *res.Manager) int {
	if s == nil {
		return 1
	}
	for _, item := range s.Inventory.Items {
		if !item.Equip || !item.Equipped || item.WearLocation&db.EquipWeapon == 0 {
			continue
		}
		if res.PlayerWeaponIsBow(manager, int(item.ItemID)) {
			return 5 + learnedSkillLevel(s, 44)
		}
		return 1
	}
	return 1
}

func learnedSkillLevel(s *session.Session, id uint16) int {
	if s == nil {
		return 0
	}
	for _, skill := range s.Skills.List {
		if skill.ID == id {
			return scene.MaxInt(0, skill.Level)
		}
	}
	return 0
}

func updateLocalWeaponAppearance(ctx client.Context, weapon, shield int) {
	if ctx.Session == nil {
		return
	}
	weapon, shield = res.NormalizePlayerWeaponShield(weapon, shield)
	ctx.Session.Selected.Weapon = int16(weapon)
	ctx.Session.Selected.Shield = int16(shield)
	for i := range ctx.Session.Characters {
		if ctx.Session.Characters[i].ID == ctx.Session.CharID || ctx.Session.Characters[i].ID == ctx.Session.Selected.ID {
			ctx.Session.Characters[i].Weapon = int16(weapon)
			ctx.Session.Characters[i].Shield = int16(shield)
		}
	}
	if ctx.World != nil {
		ctx.World.Player.Weapon = int16(weapon)
		ctx.World.Player.Shield = int16(shield)
	}
}

func addPickedSessionInventoryItem(s *session.Session, item session.InventoryItem) {
	if s == nil || item.Index == 0 {
		return
	}
	normalizeSessionInventoryItem(&item)
	if item.Amount <= 0 {
		item.Amount = 1
	}
	for i := range s.Inventory.Items {
		if s.Inventory.Items[i].Index != item.Index {
			continue
		}
		if s.Inventory.Items[i].ItemID == item.ItemID && !s.Inventory.Items[i].Equip {
			s.Inventory.Items[i].Amount += item.Amount
			if item.Location != 0 {
				s.Inventory.Items[i].Location = item.Location
			}
			return
		}
		s.Inventory.Items[i] = item
		return
	}
	s.Inventory.Items = append(s.Inventory.Items, item)
}

func addPickedSessionStorageItem(s *session.Session, item session.InventoryItem) {
	if s == nil || item.Index == 0 {
		return
	}
	addPickedSessionContainerItem(&s.Storage.Items, item)
}

func addPickedSessionCartItem(s *session.Session, item session.InventoryItem) {
	if s == nil || item.Index == 0 {
		return
	}
	addPickedSessionContainerItem(&s.Cart.Items, item)
}

// addPickedSessionContainerItem applies a ZC_ADD_ITEM_TO_STORE / CART amount,
// which is the quantity just added, not the new stack total.
func addPickedSessionContainerItem(items *[]session.InventoryItem, item session.InventoryItem) {
	normalizeSessionInventoryItem(&item)
	if item.Amount <= 0 {
		item.Amount = 1
	}
	for i := range *items {
		if (*items)[i].Index != item.Index {
			continue
		}
		if (*items)[i].ItemID == item.ItemID && !(*items)[i].Equip {
			(*items)[i].Amount += item.Amount
			return
		}
		(*items)[i] = item
		return
	}
	*items = append(*items, item)
}

func removeSessionStorageItem(s *session.Session, index uint16, amount int) {
	if s == nil {
		return
	}
	removeStorageListItem(&s.Storage.Items, index, amount)
}

func removeSessionGuildStorageItem(s *session.Session, index uint16, amount int) {
	if s == nil {
		return
	}
	removeStorageListItem(&s.GuildStorage.Items, index, amount)
}

func removeStorageListItem(items *[]session.InventoryItem, index uint16, amount int) {
	if items == nil || index == 0 {
		return
	}
	if amount <= 0 {
		amount = 1
	}
	for i := range *items {
		if (*items)[i].Index != index {
			continue
		}
		(*items)[i].Amount -= amount
		if (*items)[i].Amount > 0 {
			return
		}
		*items = append((*items)[:i], (*items)[i+1:]...)
		return
	}
}

func removeSessionCartItem(s *session.Session, index uint16, amount int) {
	if s == nil || index == 0 {
		return
	}
	if amount <= 0 {
		amount = 1
	}
	for i := range s.Cart.Items {
		if s.Cart.Items[i].Index != index {
			continue
		}
		s.Cart.Items[i].Amount -= amount
		if s.Cart.Items[i].Amount > 0 {
			return
		}
		s.Cart.Items = append(s.Cart.Items[:i], s.Cart.Items[i+1:]...)
		return
	}
}

func setSessionInventoryItemAmount(s *session.Session, index uint16, amount int) {
	if s == nil || index == 0 {
		return
	}
	for i := range s.Inventory.Items {
		if s.Inventory.Items[i].Index != index {
			continue
		}
		if amount > 0 {
			s.Inventory.Items[i].Amount = amount
			return
		}
		s.Inventory.Items = append(s.Inventory.Items[:i], s.Inventory.Items[i+1:]...)
		return
	}
}

func applySwapEquipInfo(ctx client.Context, slots []network.SwapEquipSlot) {
	if ctx.Session == nil {
		return
	}
	byIndex := map[uint16]uint32{}
	for _, slot := range slots {
		byIndex[slot.Index] = slot.Position
	}
	for i := range ctx.Session.Inventory.Items {
		item := &ctx.Session.Inventory.Items[i]
		if pos, ok := byIndex[item.Index]; ok {
			item.SwitchLocation = pos
		}
	}
}

func applyItemFavorite(ctx client.Context, favorite network.ItemFavorite) {
	if ctx.Session == nil || favorite.Index == 0 {
		return
	}
	for i := range ctx.Session.Inventory.Items {
		if ctx.Session.Inventory.Items[i].Index == favorite.Index {
			ctx.Session.Inventory.Items[i].Favorite = favorite.Favorite
			return
		}
	}
}
