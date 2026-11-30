package res

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	glua "github.com/yuin/gopher-lua"
)

// AchievementGoal is one line of an achievement's resource table: the goal
// text and, when the client data gives one, the count that completes it.
type AchievementGoal struct {
	Text  string
	Count int
}

// AchievementReward is the reward table of an achievement: an item id, a
// buff id and a title id (titletable.lub). Zero means none.
type AchievementReward struct {
	Item  int
	Buff  int
	Title int
}

// Empty reports whether the achievement gives nothing to claim.
func (r AchievementReward) Empty() bool {
	return r.Item == 0 && r.Buff == 0 && r.Title == 0
}

// AchievementInfo is one achievement_tbl entry: the static data the client
// shows for an achievement whatever the server has sent about it.
type AchievementInfo struct {
	Title   string
	Summary string
	// Details is content.details, the long description in the detail pane.
	Details string
	Group   string
	Major   int
	Minor   int
	Score   int
	UIType  int
	Goals   []AchievementGoal
	Reward  AchievementReward
}

type AttendanceReward struct {
	Day      int
	ItemID   int
	Quantity int
}

// The Korean list first, then the English overlay that replaces its text.
// System/achievements.lub is the overlay the asset server streams; the
// SystemEN paths are where a local install keeps it.
var achievementLuaCandidates = []string{
	"System/achievement_list.lub",
	"data/System/achievement_list.lub",
	"System/achievements.lub",
	"SystemEN/achievements.lub",
	"data/SystemEN/achievements.lub",
}

var titleTableCandidates = []string{
	"data/luafiles514/lua files/datainfo/titletable.lub",
	"luafiles514/lua files/datainfo/titletable.lub",
	"data/lua files/datainfo/titletable.lub",
}

var attendanceLuaCandidates = []string{
	"System/CheckAttendance.turoran1.lub",
	"System/CheckAttendance.lub",
	"data/System/CheckAttendance.turoran1.lub",
	"data/System/CheckAttendance.lub",
}

func (m *Manager) AchievementInfo(id uint32) (AchievementInfo, bool) {
	if m == nil {
		return AchievementInfo{}, false
	}
	m.loadAchievementInfo()
	info, ok := m.achievementInfo[id]
	return info, ok && info.Title != ""
}

// AchievementIDs lists every achievement in the client table, ascending.
// The achievement window lists these, not only the ones the server sent.
func (m *Manager) AchievementIDs() []uint32 {
	if m == nil {
		return nil
	}
	m.loadAchievementInfo()
	return m.achievementIDs
}

// TitleName is the title_tbl string for a title reward.
func (m *Manager) TitleName(id int) (string, bool) {
	if m == nil || id <= 0 {
		return "", false
	}
	m.loadTitleTable()
	name, ok := m.titleNames[id]
	return name, ok && name != ""
}

func (m *Manager) AttendanceRewards() []AttendanceReward {
	if m == nil {
		return nil
	}
	m.loadAttendanceRewards()
	return m.attendanceRewards
}

func (m *Manager) loadAchievementInfo() {
	if m.achievementInfoLoaded {
		return
	}
	m.achievementInfoLoaded = true
	m.achievementInfo = map[uint32]AchievementInfo{}
	for _, name := range achievementLuaCandidates {
		// Exact lookups only: a miss must not suffix-scan every archive.
		data, _, err := m.readFileCandidates([]string{name}, true)
		if err != nil {
			continue
		}
		globals := map[string]luaValue{}
		if err := executeLuaChunk(data, globals); err != nil {
			continue
		}
		m.applyAchievementTable(globals["achievement_tbl"])
		m.applyAchievementTable(globals["achievements"])
	}
	ids := make([]uint32, 0, len(m.achievementInfo))
	for id, info := range m.achievementInfo {
		if info.Title != "" {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	m.achievementIDs = ids
}

func (m *Manager) applyAchievementTable(tbl luaValue) {
	if tbl.kind != luaTable {
		return
	}
	for key, value := range tbl.table {
		id, ok := luaTableIntKey(key)
		if !ok || id <= 0 || value.kind != luaTable {
			continue
		}
		info := m.achievementInfo[uint32(id)]
		if title := luaStringField(value, "title"); title != "" {
			info.Title = title
		}
		content := luaField(value, "content")
		if summary := firstNonEmpty(luaStringField(content, "summary"), luaStringField(value, "summary")); summary != "" {
			info.Summary = summary
		}
		if details := firstNonEmpty(luaStringField(content, "details"), luaStringField(value, "contents"), luaStringField(value, "details")); details != "" {
			info.Details = details
		}
		if group := luaStringField(value, "group"); group != "" {
			info.Group = group
		}
		if field := luaField(value, "major"); field.kind == luaNumber {
			info.Major = int(field.num)
		}
		if field := luaField(value, "minor"); field.kind == luaNumber {
			info.Minor = int(field.num)
		}
		if field := luaField(value, "score"); field.kind == luaNumber {
			info.Score = int(field.num)
		}
		if field := luaField(value, "UI_Type"); field.kind == luaNumber {
			info.UIType = int(field.num)
		}
		if goals := achievementGoals(luaField(value, "resource")); len(goals) > 0 {
			info.Goals = goals
		}
		if reward := luaField(value, "reward"); reward.kind == luaTable {
			info.Reward = AchievementReward{
				Item:  luaNumberField(reward, "item"),
				Buff:  luaNumberField(reward, "buff"),
				Title: luaNumberField(reward, "title"),
			}
		}
		m.achievementInfo[uint32(id)] = info
	}
}

// achievementGoals reads resource = { [1] = { text = ..., count = ... }, ... }
// in key order.
func achievementGoals(tbl luaValue) []AchievementGoal {
	if tbl.kind != luaTable {
		return nil
	}
	keys := make([]int, 0, len(tbl.table))
	for key := range tbl.table {
		if n, ok := luaTableIntKey(key); ok {
			keys = append(keys, n)
		}
	}
	slices.Sort(keys)
	var goals []AchievementGoal
	for _, key := range keys {
		entry := tbl.table[key]
		if entry.kind != luaTable {
			if f, ok := tbl.table[float64(key)]; ok {
				entry = f
			}
		}
		text := luaStringField(entry, "text")
		if text == "" {
			continue
		}
		goals = append(goals, AchievementGoal{Text: text, Count: luaNumberField(entry, "count")})
	}
	return goals
}

func (m *Manager) loadTitleTable() {
	if m.titleNamesLoaded {
		return
	}
	m.titleNamesLoaded = true
	m.titleNames = map[int]string{}
	data, _, err := m.readFileCandidates(titleTableCandidates, true)
	if err != nil {
		return
	}
	globals := map[string]luaValue{}
	if err := executeLuaChunk(data, globals); err != nil {
		return
	}
	tbl := globals["title_tbl"]
	if tbl.kind != luaTable {
		return
	}
	for key, value := range tbl.table {
		id, ok := luaTableIntKey(key)
		if !ok || value.kind != luaString {
			continue
		}
		m.titleNames[id] = strings.TrimSpace(decodeROText([]byte(value.str)))
	}
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func (m *Manager) loadAttendanceRewards() {
	if m.attendanceRewardsLoaded {
		return
	}
	m.attendanceRewardsLoaded = true
	_, data, ok := m.ReadFirst(attendanceLuaCandidates)
	if !ok {
		return
	}
	rewards := map[int]AttendanceReward{}
	globals := map[string]luaValue{}
	_ = executeLuaChunkWithSetup(data, globals, func(state *glua.LState) {
		state.SetGlobal("InsertCheckAttendanceConfig", state.NewFunction(func(state *glua.LState) int { return 1 }))
		state.SetGlobal("InsertCheckAttendanceReward", state.NewFunction(func(state *glua.LState) int {
			day := state.OptInt(1, 0)
			item := state.OptInt(2, 0)
			qty := state.OptInt(3, 0)
			if day > 0 {
				rewards[day] = AttendanceReward{Day: day, ItemID: item, Quantity: qty}
			}
			return 1
		}))
	})
	if len(rewards) == 0 {
		for day, reward := range attendanceRewardsFromTable(globals["Reward"]) {
			rewards[day] = reward
		}
	}
	if len(rewards) == 0 {
		re := regexp.MustCompile(`InsertCheckAttendanceReward\(\s*(\d+)\s*,\s*(\d+)\s*,\s*(\d+)\s*\)`)
		for _, match := range re.FindAllSubmatch(data, -1) {
			day, _ := strconv.Atoi(string(match[1]))
			item, _ := strconv.Atoi(string(match[2]))
			qty, _ := strconv.Atoi(string(match[3]))
			if day > 0 {
				rewards[day] = AttendanceReward{Day: day, ItemID: item, Quantity: qty}
			}
		}
	}
	for day := 1; day <= 20; day++ {
		if r, ok := rewards[day]; ok {
			m.attendanceRewards = append(m.attendanceRewards, r)
		}
	}
}

func attendanceRewardsFromTable(table luaValue) map[int]AttendanceReward {
	rewards := map[int]AttendanceReward{}
	if table.kind != luaTable {
		return rewards
	}
	for _, value := range table.table {
		if value.kind != luaTable {
			continue
		}
		day := luaArrayNumber(value, 1)
		item := luaArrayNumber(value, 2)
		qty := luaArrayNumber(value, 3)
		if day > 0 {
			rewards[day] = AttendanceReward{Day: day, ItemID: item, Quantity: qty}
		}
	}
	return rewards
}

func luaArrayNumber(table luaValue, index int) int {
	if table.kind != luaTable {
		return 0
	}
	value, ok := table.table[index]
	if !ok {
		value, ok = table.table[float64(index)]
	}
	if !ok || value.kind != luaNumber {
		return 0
	}
	return int(value.num)
}

func luaStringField(table luaValue, key string) string {
	value := luaField(table, key)
	if value.kind == luaString {
		return strings.TrimSpace(decodeROText([]byte(value.str)))
	}
	return ""
}

func luaNumberField(table luaValue, key string) int {
	value := luaField(table, key)
	if value.kind == luaNumber {
		return int(value.num)
	}
	return 0
}
