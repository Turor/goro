package battle

import (
	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/glog"
	"github.com/kivutar/goro/network"
	gameui "github.com/kivutar/goro/ui"
)

func (m *System) ApplyAutoSpellList(ctx client.Context, list network.AutoSpellList, assets gameui.AssetProvider) {
	if len(list.SkillIDs) == 0 {
		m.sendAutoSpellSelection(ctx, 0)
		return
	}
	m.bindings.Windows.AutoSpell.OpenList(ctx, list, assets)
	glog.Debugf("auto spell choices skills=%v", list.SkillIDs)
}

// ApplySkillSelectRequest opens the Shadow Chaser Auto Shadow Spell list
// (ZC_SKILL_SELECT_REQUEST) in the same chooser as Sage Auto Spell.
func (m *System) ApplySkillSelectRequest(ctx client.Context, req network.SkillSelectRequest, assets gameui.AssetProvider) {
	if len(req.SkillIDs) == 0 {
		m.sendShadowSpellSelection(ctx, req.Flag, 0)
		return
	}
	m.bindings.Windows.AutoSpell.OpenList(ctx, network.AutoSpellList{SkillIDs: req.SkillIDs, ShadowSpell: true, Flag: req.Flag}, assets)
	glog.Debugf("auto shadow spell choices flag=%d skills=%v", req.Flag, req.SkillIDs)
}

func (m *System) UpdateAutoSpellWindow(ctx client.Context) bool {
	consumed := m.bindings.Windows.AutoSpell.Update(ctx)
	if skillID, ok := m.bindings.Windows.AutoSpell.PopSelection(); ok {
		if shadow, flag := m.bindings.Windows.AutoSpell.SelectionTarget(); shadow {
			m.sendShadowSpellSelection(ctx, flag, skillID)
		} else {
			m.sendAutoSpellSelection(ctx, skillID)
		}
		return true
	}
	return consumed
}

func (m *System) sendShadowSpellSelection(ctx client.Context, flag uint32, skillID uint16) {
	if ctx.Network == nil {
		m.bindings.Console.AddErrorMessage("Auto Shadow Spell selection failed: not connected.")
		return
	}
	if err := ctx.Network.SendSkillSelectResponse(flag, skillID); err != nil {
		m.bindings.Console.AddErrorMessage("Auto Shadow Spell selection failed.")
		return
	}
	glog.Debugf("auto shadow spell selected skill=%d", skillID)
}

func (m *System) sendAutoSpellSelection(ctx client.Context, skillID uint16) {
	if ctx.Network == nil {
		m.bindings.Console.AddErrorMessage("Auto Spell selection failed: not connected.")
		return
	}
	if err := ctx.Network.SendSelectAutoSpell(skillID); err != nil {
		m.bindings.Console.AddErrorMessage("Auto Spell selection failed.")
		return
	}
	glog.Debugf("auto spell selected skill=%d", skillID)
}
