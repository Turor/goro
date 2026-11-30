package game

import (
	"github.com/gogpu/gpucontext"
	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/glog"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/session"
)

func (m *WorldMode) handleQuestPacket(ctx client.Context, pkt network.Packet) bool {
	var err error
	switch pkt.ID {
	case network.PacketZCQuestList:
		var states []network.QuestState
		states, _, err = network.ParseQuestList(pkt)
		if err == nil {
			entries := make([]session.Quest, len(states))
			for i, state := range states {
				entries[i] = session.Quest{ID: state.ID, Active: state.Active}
			}
			ctx.Session.Quests.Replace(entries)
		}
	case network.PacketZCQuestMissions:
		var missions []network.QuestMission
		missions, _, err = network.ParseQuestMissions(pkt)
		if err == nil {
			for _, mission := range missions {
				ctx.Session.Quests.SetMission(mission.ID, mission.ExpiresAt, questObjectives(mission.Objectives))
			}
		}
	case network.PacketZCQuestAdd:
		var quest network.QuestAdd
		quest, _, err = network.ParseQuestAdd(pkt)
		if err == nil {
			ctx.Session.Quests.Set(session.Quest{ID: quest.ID, Active: quest.Active, ExpiresAt: quest.ExpiresAt, Objectives: questObjectives(quest.Objectives)})
		}
	case network.PacketZCQuestDelete:
		var id uint32
		id, _, err = network.ParseQuestDelete(pkt)
		if err == nil {
			ctx.Session.Quests.Remove(id)
		}
	case network.PacketZCQuestHunt:
		var hunts []network.QuestHunt
		hunts, _, err = network.ParseQuestHunt(pkt)
		if err == nil {
			for _, hunt := range hunts {
				ctx.Session.Quests.UpdateHunt(hunt.QuestID, hunt.MonsterID, hunt.Current, hunt.Required)
			}
		}
	case network.PacketZCQuestListV4:
		var list []network.QuestEntry
		list, _, err = network.ParseQuestListV4(pkt)
		if err == nil {
			entries := make([]session.Quest, len(list))
			for i, entry := range list {
				entries[i] = session.Quest{ID: entry.ID, Active: entry.Active, ExpiresAt: entry.ExpiresAt, Objectives: questObjectives(entry.Objectives)}
			}
			ctx.Session.Quests.Replace(entries)
		}
	case network.PacketZCQuestAddV4:
		var quest network.QuestAdd
		quest, _, err = network.ParseQuestAddV4(pkt)
		if err == nil {
			ctx.Session.Quests.Set(session.Quest{ID: quest.ID, Active: quest.Active, ExpiresAt: quest.ExpiresAt, Objectives: questObjectives(quest.Objectives)})
		}
	case network.PacketZCQuestHuntV4:
		var hunts []network.QuestHuntProgress
		hunts, _, err = network.ParseQuestHuntV4(pkt)
		if err == nil {
			for _, hunt := range hunts {
				ctx.Session.Quests.UpdateHuntIndex(hunt.QuestID, hunt.Index, hunt.Current, hunt.Required)
			}
		}
	case network.PacketZCQuestHuntInfo:
		var hunts []network.QuestHunt
		hunts, _, err = network.ParseQuestHuntInfo(pkt)
		if err == nil {
			// Records for one quest arrive in objective order.
			index := map[uint32]int{}
			for _, hunt := range hunts {
				ctx.Session.Quests.UpdateHuntIndex(hunt.QuestID, index[hunt.QuestID], hunt.Current, hunt.Required)
				index[hunt.QuestID]++
			}
		}
	case network.PacketZCQuestActive:
		var state network.QuestState
		state, _, err = network.ParseQuestActive(pkt)
		if err == nil {
			ctx.Session.Quests.SetActive(state.ID, state.Active)
		}
	default:
		return false
	}
	if err != nil {
		glog.Errorf("parse quest packet 0x%04X: %v", pkt.ID, err)
	}
	return true
}

func questObjectives(objectives []network.QuestObjective) []session.QuestObjective {
	result := make([]session.QuestObjective, len(objectives))
	for i, objective := range objectives {
		result[i] = session.QuestObjective{
			MonsterID: objective.MonsterID, Name: objective.Name, Current: objective.Current, Required: objective.Required,
			LevelMin: objective.LevelMin, LevelMax: objective.LevelMax,
		}
	}
	return result
}

func (m *WorldMode) toggleQuestWindowFromInput(ctx client.Context) bool {
	if !plainAltDown(ctx.Input) || m.ui.nonConsoleKeyboardInputBlocked(ctx) || !ctx.Input.KeyCodeJustPressed(gpucontext.KeyU) {
		return false
	}
	ctx.Input.ConsumeKeyCodePress(gpucontext.KeyU)
	m.ui.questWindow.Toggle(ctx)
	return true
}

func (m *WorldMode) setQuestActive(ctx client.Context, id uint32, active bool) {
	if ctx.Network == nil {
		m.ui.console.AddErrorMessage("Quest update failed: not connected.")
		return
	}
	if err := ctx.Network.SendQuestActive(id, active); err != nil {
		m.ui.console.AddErrorMessage("Quest update failed.")
		glog.Warnf("quest update failed: %v", err)
	}
	// The journal only changes once ZC_ACTIVE_QUEST acknowledges the request.
}
