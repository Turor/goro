package game

import (
	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/game/social"
	"github.com/kivutar/goro/glog"
	"github.com/kivutar/goro/network"
)

// handleBuyingStorePacket routes the buying store packets (0x0810-0x0824,
// 0x09E6) to the boards and the buying store window.
func (m *WorldMode) handleBuyingStorePacket(ctx client.Context, pkt network.Packet) bool {
	if slots, ok, err := network.ParseBuyingStoreSetup(pkt); err != nil {
		glog.Errorf("parse buying store setup 0x%04X: %v", pkt.ID, err)
		return true
	} else if ok {
		m.ui.buyingStore.OpenSetup(ctx, slots)
		return true
	}
	if f, ok, err := network.ParseBuyingStoreOpenFailed(pkt); err != nil {
		glog.Errorf("parse buying store open failed 0x%04X: %v", pkt.ID, err)
		return true
	} else if ok {
		m.ui.console.AddSystemMessage("%s", m.ui.buyingStore.ApplyOpenFailed(ctx, f))
		return true
	}
	if list, ok, err := network.ParseBuyingStoreList(pkt); err != nil {
		glog.Errorf("parse buying store list 0x%04X: %v", pkt.ID, err)
		return true
	} else if ok {
		glog.Debugf("buying store list opcode=0x%04X owner=%d store=%d limit=%d items=%d", pkt.ID, list.OwnerAID, list.StoreID, list.ZenyLimit, len(list.Items))
		m.ui.buyingStore.ApplyList(ctx, list)
		if list.Own {
			social.SetLocalBuyingStore(ctx, m.ui.buyingStore.StoreName())
		}
		return true
	}
	if board, ok, err := network.ParseBuyingStoreBoard(pkt); err != nil {
		glog.Errorf("parse buying store board 0x%04X: %v", pkt.ID, err)
		return true
	} else if ok {
		social.ApplyBuyingStoreBoardToWorld(ctx, board)
		return true
	}
	if board, ok, err := network.ParseBuyingStoreBoardDisappear(pkt); err != nil {
		glog.Errorf("parse buying store board disappear 0x%04X: %v", pkt.ID, err)
		return true
	} else if ok {
		social.ApplyBuyingStoreBoardDisappearToWorld(ctx, board)
		if msg := m.ui.buyingStore.StoreGone(ctx, board.OwnerAID); msg != "" {
			m.ui.console.AddSystemMessage("%s", msg)
		}
		return true
	}
	if result, ok, err := network.ParseBuyingStoreClosed(pkt); err != nil {
		glog.Errorf("parse buying store closed 0x%04X: %v", pkt.ID, err)
		return true
	} else if ok {
		social.ClearLocalBuyingStore(ctx)
		m.ui.console.AddSystemMessage("%s", m.ui.buyingStore.ApplyClosed(ctx, result))
		return true
	}
	if u, ok, err := network.ParseBuyingStoreUpdate(pkt); err != nil {
		glog.Errorf("parse buying store update 0x%04X: %v", pkt.ID, err)
		return true
	} else if ok {
		m.ui.console.AddSystemMessage("%s", m.ui.buyingStore.ApplyUpdate(ctx, u))
		return true
	}
	if s, ok, err := network.ParseBuyingStoreSold(pkt); err != nil {
		glog.Errorf("parse buying store sold 0x%04X: %v", pkt.ID, err)
		return true
	} else if ok {
		// Hercules removes the sold stack with pc_delitem(flag 1): no
		// 0x07FA follows, so the inventory is updated here.
		m.ui.console.AddSystemMessage("%s", m.ui.buyingStore.ApplySold(ctx, s))
		applyInventoryItemDelete(ctx, network.InventoryItemDelete{Index: s.Index, Amount: s.Amount})
		m.ui.inventoryBag.ClampScroll(ctx.Session)
		return true
	}
	if f, ok, err := network.ParseBuyingStoreSellFailed(pkt); err != nil {
		glog.Errorf("parse buying store sell failed 0x%04X: %v", pkt.ID, err)
		return true
	} else if ok {
		m.ui.console.AddSystemMessage("%s", m.ui.buyingStore.ApplySellFailed(ctx, f))
		return true
	}
	return false
}
