package game

import (
	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/game/scene"
	"github.com/kivutar/goro/network"
	worldstate "github.com/kivutar/goro/world"
)

func applyMapPropertyNotify(ctx client.Context, notify network.MapPropertyNotify) {
	if ctx.World == nil {
		return
	}
	next := worldstate.MapProperty(notify.Property)
	if ctx.World.MapProperty != next || !next.PvPRankingEnabled() {
		ctx.World.ClearPvPRankings()
	}
	ctx.World.MapProperty = next
}

// ZC_MAPPROPERTY_R2 (0x099B) flag bits, in Hercules' packet_maptypeproperty2 order.
const (
	mapPropertyR2FlagPvP   uint32 = 1 << 0 // PARTY: set on PvP maps
	mapPropertyR2FlagSiege uint32 = 1 << 2
	mapPropertyR2FlagPK    uint32 = 1 << 5 // COUNT_PK: set on PvP maps
)

// applyMapPropertyR2 reads the map rules from 0x099B's flag bits. Its type
// field is a fixed packet subtype (0x28 on Hercules), not a 0x0199 property:
// applying it as one overwrote the PvP zone 0x0199 had just set, so players on
// PvP maps could not be attacked. The flags only add rules; a map change
// already clears the property.
func applyMapPropertyR2(ctx client.Context, prop network.MapPropertyR2) {
	if ctx.World == nil {
		return
	}
	switch {
	case prop.Flag&mapPropertyR2FlagSiege != 0:
		if !ctx.World.MapProperty.IsGvG() {
			applyMapPropertyNotify(ctx, network.MapPropertyNotify{Property: uint16(worldstate.MapPropertyAgitZone)})
		}
	case prop.Flag&(mapPropertyR2FlagPvP|mapPropertyR2FlagPK) != 0:
		if !ctx.World.MapProperty.IsPvP() {
			applyMapPropertyNotify(ctx, network.MapPropertyNotify{Property: uint16(worldstate.MapPropertyFreePvPZone)})
		}
	}
}

func applyPvPRanking(ctx client.Context, ranking network.PvPRanking) {
	if ctx.World == nil || !ctx.World.MapProperty.PvPRankingEnabled() || ranking.ActorID == 0 {
		return
	}
	if scene.IsLocalActor(ctx, ranking.ActorID) {
		setActorPvPRanking(&ctx.World.Player, ranking)
		return
	}
	actor, ok := ctx.World.Actors[ranking.ActorID]
	if !ok {
		return
	}
	setActorPvPRanking(&actor, ranking)
	ctx.World.Actors[ranking.ActorID] = actor
}

func setActorPvPRanking(actor *worldstate.Actor, ranking network.PvPRanking) {
	actor.PvPRank = int(ranking.Rank)
	actor.PvPTotal = int(ranking.Total)
	actor.HasPvPRanking = true
}

func (m *WorldMode) applyPvPInfo(info network.PvPInfo) {
	m.ui.console.AddBlueMessage("PvP: %d wins, %d losses, %d points.", info.Wins, info.Losses, info.Points)
}
