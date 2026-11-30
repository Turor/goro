package social

import (
	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/game/scene"
	"github.com/kivutar/goro/glog"
	"github.com/kivutar/goro/network"
	worldstate "github.com/kivutar/goro/world"
)

// Buying stores reuse the vending board (a player cannot run both at once);
// BuyingStore tells the click handler which list to ask for.

func ApplyBuyingStoreBoardToWorld(ctx client.Context, board network.VendingBoard) {
	if ctx.World == nil {
		return
	}
	if scene.IsLocalActor(ctx, board.OwnerAID) {
		ctx.World.Player.Vending = true
		ctx.World.Player.VendingName = board.Name
		ctx.World.Player.BuyingStore = true
		return
	}
	actor, ok := ctx.World.Actors[board.OwnerAID]
	if !ok {
		actor = worldstate.Actor{ID: board.OwnerAID}
	}
	actor.Vending = true
	actor.VendingName = board.Name
	actor.BuyingStore = true
	ctx.World.Actors[board.OwnerAID] = actor
	glog.Debugf("buying store board actor=%d name=%q", board.OwnerAID, board.Name)
}

func ApplyBuyingStoreBoardDisappearToWorld(ctx client.Context, board network.VendingBoardDisappear) {
	if ctx.World == nil {
		return
	}
	if scene.IsLocalActor(ctx, board.OwnerAID) {
		ClearLocalBuyingStore(ctx)
		return
	}
	actor, ok := ctx.World.Actors[board.OwnerAID]
	if !ok || !actor.BuyingStore {
		return
	}
	actor.Vending = false
	actor.VendingName = ""
	actor.BuyingStore = false
	ctx.World.Actors[board.OwnerAID] = actor
	glog.Debugf("buying store board removed actor=%d", board.OwnerAID)
}

// SetLocalBuyingStore shows the local player's own board; Hercules sends
// 0x0814/0x0816 to the area without the owner.
func SetLocalBuyingStore(ctx client.Context, name string) {
	if ctx.World == nil {
		return
	}
	ctx.World.Player.Vending = name != ""
	ctx.World.Player.VendingName = name
	ctx.World.Player.BuyingStore = name != ""
}

func ClearLocalBuyingStore(ctx client.Context) {
	if ctx.World == nil || !ctx.World.Player.BuyingStore {
		return
	}
	ctx.World.Player.Vending = false
	ctx.World.Player.VendingName = ""
	ctx.World.Player.BuyingStore = false
}

func (m *System) RequestBuyingStoreList(ctx client.Context, actor worldstate.Actor, reason string) {
	if ctx.Network == nil {
		glog.Warnf("%s buying store request failed actor=%d: not connected", reason, actor.ID)
		return
	}
	if err := ctx.Network.SendBuyingStoreClick(actor.ID); err != nil {
		glog.Warnf("%s buying store request failed actor=%d: %v", reason, actor.ID, err)
	}
}
