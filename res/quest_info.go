package res

import (
	"sort"
	"strconv"
	"strings"
)

// QuestReward is one RewardItemList entry.
type QuestReward struct {
	ItemID int
	Count  int
}

// QuestInfo is the renewal client's QuestInfoList entry. It adds rewards
// and a multi-line description to questid2display.txt.
type QuestInfo struct {
	Title        string
	Summary      string
	Description  string
	RewardEXP    string
	RewardJobEXP string
	RewardItems  []QuestReward
}

var questInfoLuaCandidates = []string{
	"System/OngoingQuestInfoList_True.lub",
	"System/OngoingQuestInfoList_Sakray.lub",
	"System/OngoingQuestInfoList.lub",
	"data/System/OngoingQuestInfoList_True.lub",
	"System/RecommendedQuestInfoList_True.lub",
	"System/RecommendedQuestInfoList_Sakray.lub",
	"data/System/RecommendedQuestInfoList_True.lub",
}

// QuestInfo returns the QuestInfoList entry. Candidates are checked with
// exact lookups only, so a client without these tables pays no archive scan.
func (m *Manager) QuestInfo(id uint32) (QuestInfo, bool) {
	if m == nil {
		return QuestInfo{}, false
	}
	if !m.questInfoLoaded {
		m.questInfoLoaded = true
		m.questInfo = map[uint32]QuestInfo{}
		for _, name := range questInfoLuaCandidates {
			if !m.HasFileExact(name) {
				continue
			}
			data, err := m.ReadFileExact(name)
			if err != nil {
				continue
			}
			globals := map[string]luaValue{}
			if err := executeLuaChunk(data, globals); err != nil {
				continue
			}
			applyQuestInfoTable(m.questInfo, globals["QuestInfoList"])
		}
	}
	info, ok := m.questInfo[id]
	return info, ok
}

func applyQuestInfoTable(out map[uint32]QuestInfo, tbl luaValue) {
	if tbl.kind != luaTable {
		return
	}
	for key, value := range tbl.table {
		id, ok := luaTableIntKey(key)
		if !ok || id <= 0 || value.kind != luaTable {
			continue
		}
		if _, seen := out[uint32(id)]; seen {
			continue // The first candidate (the live list) wins.
		}
		info := QuestInfo{
			Title:        luaStringField(value, "Title"),
			Summary:      luaStringField(value, "Summary"),
			RewardEXP:    luaTextField(value, "RewardEXP"),
			RewardJobEXP: luaTextField(value, "RewardJEXP"),
		}
		description := luaField(value, "Description")
		switch description.kind {
		case luaString:
			info.Description = strings.TrimSpace(decodeROText([]byte(description.str)))
		case luaTable:
			lines := luaStringList(description)
			for i := range lines {
				lines[i] = strings.TrimSpace(decodeROText([]byte(lines[i])))
			}
			info.Description = strings.TrimSpace(strings.Join(lines, "\n"))
		}
		info.RewardItems = questRewardItems(luaField(value, "RewardItemList"))
		out[uint32(id)] = info
	}
}

// luaTextField reads a string or number field as text ("1,000" or 1000).
func luaTextField(table luaValue, key string) string {
	value := luaField(table, key)
	switch value.kind {
	case luaString:
		text := strings.TrimSpace(decodeROText([]byte(value.str)))
		if text == "0" {
			return ""
		}
		return text
	case luaNumber:
		if value.num > 0 {
			return strconv.FormatInt(int64(value.num), 10)
		}
	}
	return ""
}

func questRewardItems(list luaValue) []QuestReward {
	if list.kind != luaTable {
		return nil
	}
	type keyed struct {
		order  int
		reward QuestReward
	}
	var rows []keyed
	for key, value := range list.table {
		order, ok := luaTableIntKey(key)
		if !ok || value.kind != luaTable {
			continue
		}
		reward := QuestReward{ItemID: luaNumberField(value, "ItemID"), Count: luaNumberField(value, "ItemNum")}
		if reward.ItemID > 0 {
			rows = append(rows, keyed{order, reward})
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].order < rows[j].order })
	rewards := make([]QuestReward, len(rows))
	for i, row := range rows {
		rewards[i] = row.reward
	}
	return rewards
}
