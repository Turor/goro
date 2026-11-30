package session

import (
	"slices"
	"strconv"
	"strings"
)

// Placeholder monster IDs for objectives that are not one monster
// (Hercules quest.h): any monster on a map, or any monster of a type.
const (
	QuestMapWideMonsterID uint32 = 10363
	QuestMobTypeMonsterID uint32 = 31999
)

type QuestObjective struct {
	MonsterID uint32
	Name      string
	Current   uint16
	// Required is unknown (zero) until the server sends a hunt update.
	Required uint16
	// LevelMin and LevelMax limit which monsters count, when non-zero.
	LevelMin, LevelMax int16
}

// Done reports whether a counted objective reached its required count.
func (o QuestObjective) Done() bool {
	return o.Required > 0 && o.Current >= o.Required
}

type Quest struct {
	ID         uint32
	Active     bool
	ExpiresAt  uint32
	Objectives []QuestObjective
}

// Quests is character-owned. Map changes keep it; a fresh server list replaces it.
// Version lets closed/idle journal windows avoid scanning or rebuilding rows.
type Quests struct {
	Entries map[uint32]Quest
	Version uint64
	// Untracked is the client-side tracker opt-out. Active quests are
	// tracked unless listed here; a fresh server list keeps it.
	Untracked map[uint32]bool
}

// Tracked reports whether the quest tracker shows this quest when active.
func (q *Quests) Tracked(id uint32) bool {
	return !q.Untracked[id]
}

func (q *Quests) SetTracked(id uint32, tracked bool) {
	if q.Tracked(id) == tracked {
		return
	}
	if tracked {
		delete(q.Untracked, id)
	} else {
		if q.Untracked == nil {
			q.Untracked = make(map[uint32]bool)
		}
		q.Untracked[id] = true
	}
	q.Version++
}

// UntrackedList is the tracker opt-out as sorted, comma separated IDs.
func (q *Quests) UntrackedList() string {
	ids := make([]uint32, 0, len(q.Untracked))
	for id := range q.Untracked {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.FormatUint(uint64(id), 10)
	}
	return strings.Join(parts, ",")
}

// SetUntrackedList restores UntrackedList output; invalid IDs are skipped.
func (q *Quests) SetUntrackedList(list string) {
	q.Untracked = nil
	for _, part := range strings.Split(list, ",") {
		id, err := strconv.ParseUint(strings.TrimSpace(part), 10, 32)
		if err == nil && id != 0 {
			if q.Untracked == nil {
				q.Untracked = make(map[uint32]bool)
			}
			q.Untracked[uint32(id)] = true
		}
	}
	q.Version++
}

func (q *Quests) Replace(entries []Quest) {
	q.Entries = make(map[uint32]Quest, len(entries))
	for _, entry := range entries {
		entry.Objectives = slices.Clone(entry.Objectives)
		q.Entries[entry.ID] = entry
	}
	q.Version++
}

func (q *Quests) Set(entry Quest) {
	if q.Entries == nil {
		q.Entries = make(map[uint32]Quest)
	}
	entry.Objectives = slices.Clone(entry.Objectives)
	q.Entries[entry.ID] = entry
	q.Version++
}

func (q *Quests) SetMission(id, expiresAt uint32, objectives []QuestObjective) {
	entry, ok := q.Entries[id]
	if !ok {
		entry = Quest{ID: id, Active: true}
	}
	entry.ExpiresAt, entry.Objectives = expiresAt, objectives
	q.Set(entry)
}

func (q *Quests) Remove(id uint32) {
	if _, ok := q.Entries[id]; ok {
		delete(q.Entries, id)
		q.Version++
	}
}

func (q *Quests) SetActive(id uint32, active bool) {
	if entry, ok := q.Entries[id]; ok && entry.Active != active {
		entry.Active = active
		q.Entries[id] = entry
		q.Version++
	}
}

// UpdateHuntIndex applies a renewal hunt update, which names the objective
// by its position in the quest.
func (q *Quests) UpdateHuntIndex(id uint32, index int, current, required uint16) {
	entry, ok := q.Entries[id]
	if !ok || index < 0 || index >= len(entry.Objectives) {
		return
	}
	objective := &entry.Objectives[index]
	if objective.Current != current || objective.Required != required {
		objective.Current, objective.Required = current, required
		q.Version++
	}
}

func (q *Quests) UpdateHunt(id, monsterID uint32, current, required uint16) {
	entry, ok := q.Entries[id]
	if !ok {
		return
	}
	for i, objective := range entry.Objectives {
		if objective.MonsterID == monsterID && (objective.Current != current || objective.Required != required) {
			entry.Objectives[i].Current, entry.Objectives[i].Required = current, required
			q.Version++
		}
	}
}
