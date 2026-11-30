package social

import (
	"fmt"

	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/session"
)

func GuildCastleName(id uint8) string {
	return session.GuildCastleName(id)
}

func ApplyLocalGuildCastles(ctx client.Context, info network.GuildAgitInfo) {
	if ctx.Session == nil {
		return
	}
	previous := make(map[uint8]session.GuildCastle, len(ctx.Session.Guild.Castles))
	for _, castle := range ctx.Session.Guild.Castles {
		previous[castle.ID] = castle
	}
	castles := make([]session.GuildCastle, 0, len(info.CastleIDs))
	for _, id := range info.CastleIDs {
		if id == 0 {
			continue
		}
		if existing, ok := previous[id]; ok {
			castles = append(castles, existing)
			continue
		}
		castles = append(castles, session.GuildCastle{ID: id})
	}
	ctx.Session.Guild.Castles = castles
}

func ApplyLocalGuildCastleInvestment(ctx client.Context, investment network.AgitInvestment) {
	if ctx.Session == nil || investment.CastleID == 0 {
		return
	}
	updated := session.GuildCastle{
		ID:            investment.CastleID,
		Economy:       investment.Economy,
		Defense:       investment.Defense,
		HasInvestment: true,
	}
	for i, castle := range ctx.Session.Guild.Castles {
		if castle.ID == investment.CastleID {
			ctx.Session.Guild.Castles[i] = updated
			return
		}
	}
	ctx.Session.Guild.Castles = append(ctx.Session.Guild.Castles, updated)
}

func (m *System) RequestGuildCastleInvestment(ctx client.Context, castleID uint8) {
	if castleID == 0 || ctx.Network == nil {
		return
	}
	if err := ctx.Network.SendAgitInvestmentRequest(castleID); err != nil {
		m.bindings.Console.AddErrorMessage("Castle information request failed.")
	}
}

func (m *System) openGuildCastleTeleportConfirm(ctx client.Context, castleID uint8) {
	if ctx.Session == nil || castleID == 0 {
		return
	}
	owned := false
	for _, castle := range ctx.Session.Guild.Castles {
		if castle.ID == castleID {
			owned = true
			break
		}
	}
	if !owned {
		return
	}
	name := session.GuildCastleName(castleID)
	m.bindings.Windows.GuildRelationConfirm.Open(ctx, "Castle Teleport", fmt.Sprintf("Teleport to %s? This may cost zeny.", name), func() {
		if ctx.Network == nil {
			m.bindings.Console.AddErrorMessage("Castle teleport failed: not connected.")
			return
		}
		if err := ctx.Network.SendMoveGuildAgit(castleID); err != nil {
			m.bindings.Console.AddErrorMessage("Castle teleport failed.")
		}
	}, nil)
}

func (m *System) HandleMoveGuildAgitResult(result network.MoveGuildAgitResult) {
	switch result.Result {
	case network.MoveGuildAgitSuccess:
		return
	case network.MoveGuildAgitNotEnoughZeny:
		m.bindings.Console.AddErrorMessage("Not enough zeny to teleport to the castle.")
	case network.MoveGuildAgitInvalidMode:
		m.bindings.Console.AddErrorMessage("You cannot teleport to that castle.")
	default:
		m.bindings.Console.AddErrorMessage("Castle teleport failed.")
	}
}
