package network

import (
	"encoding/binary"
	"fmt"
)

// Renewal quest packets. Hercules picks these for PACKETVER >= 20181017
// (questListType 0x0AFF, questAddType 0x0B0C, questUpdateType 0x0AFE) and
// always sends ZC_HUNTING_QUEST_INFO (0x08FE) after an add. Delete (0x02B4)
// and active-state (0x02B7) keep their legacy layouts.
const (
	PacketZCQuestHuntInfo uint16 = 0x08FE
	PacketZCQuestHuntV4   uint16 = 0x0AFE
	PacketZCQuestListV4   uint16 = 0x0AFF
	PacketZCQuestAddV4    uint16 = 0x0B0C
)

// Placeholder monster IDs the server uses for objectives that are not a
// single monster (Hercules quest.h).
const (
	QuestMapWideMonsterID uint32 = 10363 // any monster on the map named in the objective
	QuestMobTypeMonsterID uint32 = 31999 // any monster matching the race/element/size type
)

const (
	questListV4Header    = 8
	questListV4Record    = 15
	questListV4Objective = 48
	questAddV4Header     = 17
	questAddV4Objective  = 46
	questHuntV4Header    = 6
	questHuntV4Record    = 16
	questHuntInfoHeader  = 4
	questHuntInfoRecord  = 12
	questMaxObjectives   = 3
)

// QuestEntry is one ZC_ALL_QUEST_LIST4 record: state, deadline and the
// objectives with their current and required counts.
type QuestEntry struct {
	ID         uint32
	Active     bool
	StartedAt  uint32
	ExpiresAt  uint32
	Objectives []QuestObjective
}

// QuestHuntProgress is one ZC_UPDATE_MISSION_HUNT_EX record. The server
// identifies the objective by its index in the quest, not by monster ID.
type QuestHuntProgress struct {
	QuestID  uint32
	Index    int
	Required uint16
	Current  uint16
}

func ParseQuestListV4(p Packet) ([]QuestEntry, bool, error) {
	if p.ID != PacketZCQuestListV4 {
		return nil, false, nil
	}
	if len(p.Data) < questListV4Header || int(binary.LittleEndian.Uint16(p.Data[2:])) != len(p.Data) {
		return nil, false, fmt.Errorf("quest list 0x%04X: invalid length %d", p.ID, len(p.Data))
	}
	count := binary.LittleEndian.Uint32(p.Data[4:])
	if uint64(count)*questListV4Record > uint64(len(p.Data)-questListV4Header) {
		return nil, false, fmt.Errorf("quest list 0x%04X: count %d does not fit %d bytes", p.ID, count, len(p.Data))
	}
	entries := make([]QuestEntry, count)
	offset := questListV4Header
	for i := range entries {
		if len(p.Data)-offset < questListV4Record {
			return nil, false, fmt.Errorf("quest list 0x%04X: record %d truncated", p.ID, i)
		}
		record := p.Data[offset:]
		objectives := int(int16(binary.LittleEndian.Uint16(record[13:])))
		if objectives < 0 || objectives > questMaxObjectives {
			return nil, false, fmt.Errorf("quest list 0x%04X: quest %d has %d objectives", p.ID, binary.LittleEndian.Uint32(record), objectives)
		}
		offset += questListV4Record
		if len(p.Data)-offset < objectives*questListV4Objective {
			return nil, false, fmt.Errorf("quest list 0x%04X: objectives of record %d truncated", p.ID, i)
		}
		entry := QuestEntry{
			ID: binary.LittleEndian.Uint32(record), Active: record[4] != 0,
			StartedAt: binary.LittleEndian.Uint32(record[5:]), ExpiresAt: binary.LittleEndian.Uint32(record[9:]),
			Objectives: make([]QuestObjective, objectives),
		}
		for j := range entry.Objectives {
			data := p.Data[offset+j*questListV4Objective:]
			entry.Objectives[j] = QuestObjective{
				MobType:   binary.LittleEndian.Uint32(data[8:]),
				MonsterID: binary.LittleEndian.Uint32(data[12:]),
				LevelMin:  int16(binary.LittleEndian.Uint16(data[16:])),
				LevelMax:  int16(binary.LittleEndian.Uint16(data[18:])),
				Current:   binary.LittleEndian.Uint16(data[20:]),
				Required:  binary.LittleEndian.Uint16(data[22:]),
				Name:      decodeROFixedString(data[24:questListV4Objective]),
			}
		}
		offset += objectives * questListV4Objective
		entries[i] = entry
	}
	if offset != len(p.Data) {
		return nil, false, fmt.Errorf("quest list 0x%04X: %d trailing bytes", p.ID, len(p.Data)-offset)
	}
	return entries, true, nil
}

func ParseQuestAddV4(p Packet) (QuestAdd, bool, error) {
	if p.ID != PacketZCQuestAddV4 {
		return QuestAdd{}, false, nil
	}
	if len(p.Data) < questAddV4Header {
		return QuestAdd{}, false, fmt.Errorf("quest add 0x%04X: invalid length %d", p.ID, len(p.Data))
	}
	count := int(int16(binary.LittleEndian.Uint16(p.Data[15:])))
	if count < 0 || count > questMaxObjectives || len(p.Data) < questAddV4Header+count*questAddV4Objective {
		return QuestAdd{}, false, fmt.Errorf("quest add 0x%04X: %d objectives do not fit %d bytes", p.ID, count, len(p.Data))
	}
	quest := QuestAdd{QuestMission: QuestMission{
		ID: binary.LittleEndian.Uint32(p.Data[2:]), ExpiresAt: binary.LittleEndian.Uint32(p.Data[11:]),
		Objectives: make([]QuestObjective, count),
	}, Active: p.Data[6] != 0}
	for i := range quest.Objectives {
		data := p.Data[questAddV4Header+i*questAddV4Objective:]
		// The add record has no required count; 0x08FE and 0x0AFE follow with it.
		quest.Objectives[i] = QuestObjective{
			MobType:   binary.LittleEndian.Uint32(data[8:]),
			MonsterID: binary.LittleEndian.Uint32(data[12:]),
			LevelMin:  int16(binary.LittleEndian.Uint16(data[16:])),
			LevelMax:  int16(binary.LittleEndian.Uint16(data[18:])),
			Current:   binary.LittleEndian.Uint16(data[20:]),
			Name:      decodeROFixedString(data[22:questAddV4Objective]),
		}
	}
	return quest, true, nil
}

func ParseQuestHuntV4(p Packet) ([]QuestHuntProgress, bool, error) {
	if p.ID != PacketZCQuestHuntV4 {
		return nil, false, nil
	}
	if err := validateQuestList(p, questHuntV4Header, questHuntV4Record, false); err != nil {
		return nil, false, err
	}
	entries := make([]QuestHuntProgress, (len(p.Data)-questHuntV4Header)/questHuntV4Record)
	for i := range entries {
		data := p.Data[questHuntV4Header+i*questHuntV4Record:]
		index := binary.LittleEndian.Uint32(data[8:])
		if index >= questMaxObjectives {
			return nil, false, fmt.Errorf("quest hunt 0x%04X: objective index %d", p.ID, index)
		}
		entries[i] = QuestHuntProgress{
			QuestID: binary.LittleEndian.Uint32(data), Index: int(index),
			Required: binary.LittleEndian.Uint16(data[12:]), Current: binary.LittleEndian.Uint16(data[14:]),
		}
	}
	return entries, true, nil
}

// ParseQuestHuntInfo reads ZC_HUNTING_QUEST_INFO. Records for one quest are
// in objective order; placeholder monster IDs can repeat, so callers match
// them by position.
func ParseQuestHuntInfo(p Packet) ([]QuestHunt, bool, error) {
	if p.ID != PacketZCQuestHuntInfo {
		return nil, false, nil
	}
	if len(p.Data) < questHuntInfoHeader || int(binary.LittleEndian.Uint16(p.Data[2:])) != len(p.Data) ||
		(len(p.Data)-questHuntInfoHeader)%questHuntInfoRecord != 0 {
		return nil, false, fmt.Errorf("quest hunt info 0x%04X: invalid length %d", p.ID, len(p.Data))
	}
	entries := make([]QuestHunt, (len(p.Data)-questHuntInfoHeader)/questHuntInfoRecord)
	for i := range entries {
		data := p.Data[questHuntInfoHeader+i*questHuntInfoRecord:]
		entries[i] = QuestHunt{
			QuestID: binary.LittleEndian.Uint32(data), MonsterID: binary.LittleEndian.Uint32(data[4:]),
			Required: binary.LittleEndian.Uint16(data[8:]), Current: binary.LittleEndian.Uint16(data[10:]),
		}
	}
	return entries, true, nil
}
