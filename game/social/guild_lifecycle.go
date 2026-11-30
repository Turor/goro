package social

import (
	"strings"

	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/glog"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/session"
	gameui "github.com/kivutar/goro/ui"
)

const (
	guildPermissionExpel = 0x10
	guildReasonMaxLength = 39
)

func (m *System) openGuildMemberPrompt(ctx client.Context, action gameui.GuildMemberAction) {
	if !guildMemberActionAllowed(ctx.Session, action) {
		return
	}
	m.GuildAction = action
	switch action.Kind {
	case gameui.GuildMemberActionLeave:
		m.bindings.Windows.GuildMemberPrompt.Open(ctx, "Leave Guild", "Reason", "Reason for leaving", guildReasonMaxLength)
	case gameui.GuildMemberActionExpel:
		m.bindings.Windows.GuildMemberPrompt.Open(ctx, "Expel Guild Member", "Reason", "Reason for expulsion", guildReasonMaxLength)
	default:
		m.GuildAction = gameui.GuildMemberAction{}
	}
}

func guildMemberActionAllowed(s *session.Session, action gameui.GuildMemberAction) bool {
	if s == nil || localGuildIDFromSession(s) == 0 {
		return false
	}
	isSelf := action.Member.AccountID == s.AccountID && action.Member.CharID == s.CharID
	switch action.Kind {
	case gameui.GuildMemberActionLeave:
		return isSelf && !s.Guild.IsMaster
	case gameui.GuildMemberActionExpel:
		return !isSelf && (s.Guild.IsMaster || s.GuildRights()&guildPermissionExpel != 0)
	default:
		return false
	}
}

func (m *System) UpdateGuildMemberPrompt(ctx client.Context) bool {
	consumed := m.bindings.Windows.GuildMemberPrompt.Update(ctx)
	action := m.bindings.Windows.GuildMemberPrompt.PopAction()
	if action.Submitted {
		m.sendPendingGuildMemberAction(ctx, action.Text)
		return true
	}
	if m.GuildAction.Kind != gameui.GuildMemberActionNone && !m.bindings.Windows.GuildMemberPrompt.IsOpen() {
		m.GuildAction = gameui.GuildMemberAction{}
	}
	return consumed
}

func (m *System) sendPendingGuildMemberAction(ctx client.Context, reason string) {
	action := m.GuildAction
	m.GuildAction = gameui.GuildMemberAction{}
	if !guildMemberActionAllowed(ctx.Session, action) {
		return
	}
	if ctx.Network == nil {
		m.bindings.Console.AddErrorMessage("Guild member update failed: not connected.")
		return
	}
	guildID := localGuildIDFromSession(ctx.Session)
	var err error
	switch action.Kind {
	case gameui.GuildMemberActionLeave:
		err = ctx.Network.SendLeaveGuild(guildID, ctx.Session.AccountID, ctx.Session.CharID, reason)
	case gameui.GuildMemberActionExpel:
		err = ctx.Network.SendExpelGuildMember(guildID, action.Member.AccountID, action.Member.CharID, reason)
	}
	if err != nil {
		glog.Warnf("guild member update failed kind=%d guild=%d account=%d char=%d: %v", action.Kind, guildID, action.Member.AccountID, action.Member.CharID, err)
		m.bindings.Console.AddErrorMessage("Guild member update failed.")
	}
}

func localGuildIDFromSession(s *session.Session) uint32 {
	if s == nil {
		return 0
	}
	if s.Guild.ID != 0 {
		return s.Guild.ID
	}
	return s.GuildID
}

func (m *System) HandleGuildMemberDeparture(ctx client.Context, departure network.GuildMemberDeparture) {
	departure.CharName = guildDepartureName(ctx, departure.CharName, departure.CharID)
	member, local := removeLocalGuildMember(ctx, departure.CharName, departure.CharID)
	m.bindings.Console.AddGuildMessage("%s has withdrawn from the guild.", guildDisplayName(departure.CharName))
	if reason := strings.TrimSpace(departure.Reason); reason != "" {
		m.bindings.Console.AddGuildMessage("Secession reason: %s", reason)
	}
	if member.AccountID != 0 {
		m.bindings.Minimap.ApplyGuildMemberPosition(member.AccountID, -1, -1)
	}
	clearVisibleGuildMember(ctx, member, departure.CharName)
	if local {
		m.clearLocalGuildState(ctx, false)
		return
	}
	m.bindings.Windows.GuildWindow.Refresh(ctx)
}

func (m *System) HandleGuildMemberExpulsion(ctx client.Context, expulsion network.GuildMemberExpulsion) {
	expulsion.CharName = guildDepartureName(ctx, expulsion.CharName, expulsion.CharID)
	member, local := removeLocalGuildMember(ctx, expulsion.CharName, expulsion.CharID)
	m.bindings.Console.AddGuildMessage("%s has been expelled from the guild.", guildDisplayName(expulsion.CharName))
	if reason := strings.TrimSpace(expulsion.Reason); reason != "" {
		m.bindings.Console.AddGuildMessage("Expulsion reason: %s", reason)
	}
	if member.AccountID != 0 {
		m.bindings.Minimap.ApplyGuildMemberPosition(member.AccountID, -1, -1)
	}
	clearVisibleGuildMember(ctx, member, expulsion.CharName)
	if local {
		m.clearLocalGuildState(ctx, false)
		return
	}
	m.bindings.Windows.GuildWindow.Refresh(ctx)
}

func (m *System) HandleGuildDisbandResult(ctx client.Context, result network.GuildDisbandResult) {
	switch result.Result {
	case 0:
		m.bindings.Console.AddBlueMessage("The guild has been disbanded.")
		m.clearLocalGuildState(ctx, true)
	case 1:
		m.bindings.Console.AddErrorMessage("The guild name is incorrect.")
	case 2:
		m.bindings.Console.AddErrorMessage("Expel every other member before disbanding the guild.")
	default:
		m.bindings.Console.AddErrorMessage("Guild disband failed.")
	}
}

// guildDepartureName resolves the member name for 20250716 leave and expel
// packets, which carry only the char id.
func guildDepartureName(ctx client.Context, name string, charID uint32) string {
	if name = strings.TrimSpace(name); name != "" || charID == 0 {
		return name
	}
	return guildMemberNameByCharID(ctx, charID)
}

// guildMemberNameByCharID looks a char id up in the cached member list, then
// the local character.
func guildMemberNameByCharID(ctx client.Context, charID uint32) string {
	if ctx.Session == nil || charID == 0 {
		return ""
	}
	for _, member := range ctx.Session.Guild.Members {
		if member.CharID == charID {
			return strings.TrimSpace(member.CharName)
		}
	}
	if charID == ctx.Session.CharID {
		return strings.TrimSpace(ctx.Session.SelectedCharacter().Name)
	}
	return ""
}

// removeLocalGuildMember removes a member by char id when the packet has one,
// otherwise by name. It reports whether the member is the local character.
func removeLocalGuildMember(ctx client.Context, name string, charID uint32) (session.GuildMember, bool) {
	if ctx.Session == nil || charID == 0 {
		return removeLocalGuildMemberByName(ctx, name)
	}
	members := ctx.Session.Guild.Members
	for i, member := range members {
		if member.CharID != charID {
			continue
		}
		copy(members[i:], members[i+1:])
		ctx.Session.Guild.Members = members[:len(members)-1]
		recountGuildOnlineMembers(&ctx.Session.Guild)
		return member, charID == ctx.Session.CharID
	}
	if charID == ctx.Session.CharID {
		return session.GuildMember{AccountID: ctx.Session.AccountID, CharID: charID}, true
	}
	if strings.TrimSpace(name) == "" {
		// Unknown char id and no name: never fall through to a name match,
		// which would remove the first nameless (0x0AA5) entry.
		return session.GuildMember{}, false
	}
	return removeLocalGuildMemberByName(ctx, name)
}

func removeLocalGuildMemberByName(ctx client.Context, name string) (session.GuildMember, bool) {
	if ctx.Session == nil {
		return session.GuildMember{}, false
	}
	name = strings.TrimSpace(name)
	local := name != "" && strings.EqualFold(name, strings.TrimSpace(ctx.Session.SelectedCharacter().Name))
	if !local && ctx.World != nil {
		local = strings.EqualFold(name, strings.TrimSpace(ctx.World.Player.Name))
	}
	members := ctx.Session.Guild.Members
	for i, member := range members {
		if !strings.EqualFold(strings.TrimSpace(member.CharName), name) {
			continue
		}
		copy(members[i:], members[i+1:])
		ctx.Session.Guild.Members = members[:len(members)-1]
		recountGuildOnlineMembers(&ctx.Session.Guild)
		return member, local || member.AccountID == ctx.Session.AccountID && member.CharID == ctx.Session.CharID
	}
	return session.GuildMember{}, local
}

func clearVisibleGuildMember(ctx client.Context, member session.GuildMember, name string) {
	if ctx.World == nil {
		return
	}
	name = strings.TrimSpace(name)
	for id, actor := range ctx.World.Actors {
		matchesID := member.AccountID != 0 && (id == member.AccountID || actor.ID == member.AccountID)
		matchesID = matchesID || member.CharID != 0 && (id == member.CharID || actor.ID == member.CharID)
		if !matchesID && (name == "" || !strings.EqualFold(strings.TrimSpace(actor.Name), name)) {
			continue
		}
		actor.GuildID = 0
		actor.EmblemVersion = 0
		actor.GuildName = ""
		actor.GuildTitle = ""
		ctx.World.Actors[id] = actor
	}
}

func (m *System) clearLocalGuildState(ctx client.Context, disbanded bool) {
	oldGuildID := localGuildIDFromSession(ctx.Session)
	m.GuildOpenPending = false
	if ctx.Session != nil {
		ctx.Session.GuildID = 0
		ctx.Session.EmblemVersion = 0
		ctx.Session.GuildName = ""
		ctx.Session.GuildTitle = ""
		ctx.Session.Guild = session.Guild{}
		ctx.Session.PendingGuildName = ""
	}
	if ctx.World != nil {
		ctx.World.Player.GuildID = 0
		ctx.World.Player.EmblemVersion = 0
		ctx.World.Player.GuildName = ""
		ctx.World.Player.GuildTitle = ""
		if disbanded && oldGuildID != 0 {
			for id, actor := range ctx.World.Actors {
				if actor.GuildID != oldGuildID {
					continue
				}
				actor.GuildID = 0
				actor.EmblemVersion = 0
				actor.GuildName = ""
				actor.GuildTitle = ""
				ctx.World.Actors[id] = actor
			}
		}
	}
	m.bindings.Minimap.ClearGuildMemberPositions()
	m.GuildAction = gameui.GuildMemberAction{}
	m.bindings.Windows.GuildMemberPrompt.Close()
	m.bindings.Windows.GuildWindow.Close()
}
