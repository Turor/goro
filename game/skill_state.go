package game

import (
	"fmt"
	"time"

	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/game/scene"
	"github.com/kivutar/goro/glog"
	"github.com/kivutar/goro/network"
)

// applySkillStatePacket applies the skill reuse delays (ZC_SKILL_POSTDELAY
// 0x043D and the login list 0x0985) and the local player's soul energy
// (0x0B73) and charm (0x08CF). Hercules sends the cooldown list from
// pc_reg_received, which can land while the login mode still owns packets,
// so both the login and world handlers call this.
func applySkillStatePacket(ctx client.Context, pkt network.Packet, now time.Time) (bool, error) {
	if cd, ok, err := network.ParseSkillCooldown(pkt); err != nil {
		return true, fmt.Errorf("parse skill cooldown: %w", err)
	} else if ok {
		applySkillCooldown(ctx, cd, now)
		return true, nil
	}
	if list, ok, err := network.ParseSkillCooldownList(pkt); err != nil {
		return true, fmt.Errorf("parse skill cooldown list: %w", err)
	} else if ok {
		for _, cd := range list.Cooldowns {
			applySkillCooldown(ctx, cd, now)
		}
		return true, nil
	}
	if soul, ok, err := network.ParseSoulEnergy(pkt); err != nil {
		return true, fmt.Errorf("parse soul energy: %w", err)
	} else if ok {
		glog.Debugf("soul energy actor=%d count=%d", soul.ActorID, soul.Count)
		if ctx.Session != nil && scene.IsLocalActor(ctx, soul.ActorID) {
			ctx.Session.Spirits.SoulEnergy = int(soul.Count)
		}
		return true, nil
	}
	if charm, ok, err := network.ParseSpiritCharm(pkt); err != nil {
		return true, fmt.Errorf("parse spirit charm: %w", err)
	} else if ok {
		glog.Debugf("spirit charm actor=%d type=%d count=%d", charm.ActorID, charm.Type, charm.Count)
		if ctx.Session != nil && scene.IsLocalActor(ctx, charm.ActorID) {
			ctx.Session.Spirits.CharmType = charm.Type
			ctx.Session.Spirits.CharmCount = int(charm.Count)
			if charm.Count == 0 {
				ctx.Session.Spirits.CharmType = network.CharmTypeNone
			}
		}
		return true, nil
	}
	return false, nil
}

func applySkillCooldown(ctx client.Context, cd network.SkillCooldown, now time.Time) {
	if ctx.Session == nil {
		return
	}
	ctx.Session.Skills.SetCooldown(cd.SkillID,
		time.Duration(cd.Total)*time.Millisecond,
		time.Duration(cd.Remaining)*time.Millisecond, now)
	glog.Debugf("skill cooldown id=%d total=%dms remaining=%dms", cd.SkillID, cd.Total, cd.Remaining)
}
