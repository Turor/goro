package res

import (
	"strconv"
	"strings"
)

var worldviewListCandidates = []string{
	"data/luafiles514/lua files/worldviewdata/worldviewdata_list.lub",
	"data\\luafiles514\\lua files\\worldviewdata\\worldviewdata_list.lub",
	"luafiles514/lua files/worldviewdata/worldviewdata_list.lub",
	"lua files/worldviewdata/worldviewdata_list.lub",
	"data/luafiles514/lua files/cls/worldviewdata_list.lub",
}

var worldviewTableCandidates = []string{
	"data/luafiles514/lua files/worldviewdata/worldviewdata_table.lub",
	"data\\luafiles514\\lua files\\worldviewdata\\worldviewdata_table.lub",
	"luafiles514/lua files/worldviewdata/worldviewdata_table.lub",
	"lua files/worldviewdata/worldviewdata_table.lub",
}

var worldviewLanguageCandidates = []string{
	"data/luafiles514/lua files/worldviewdata/worldviewdata_language.lub",
	"data\\luafiles514\\lua files\\worldviewdata\\worldviewdata_language.lub",
	"luafiles514/lua files/worldviewdata/worldviewdata_language.lub",
	"lua files/worldviewdata/worldviewdata_language.lub",
}

// Official atlas table names mapped to the titles already used by the
// hardcoded fallback, plus clearer names for the newly loaded continents.
var worldviewAtlasTitles = map[string]string{
	"worldtable_localizing1":         "Eastern Kingdoms",
	"worldtable_localizing2":         "Far Lands",
	"worldtable_dimensions":          "New World",
	"worldtable_Doram":               "Lasagna",
	"worldtable_Crack_of_Dimension1": "Dimensional Rift",
}

var worldviewMapTitles = map[string]string{
	"icecastle":  "Ice Castle",
	"ch1_geffen": "Encroached Geffen",
	"ygg_roots":  "Yggdrasil Roots",
	"prt_mk":     "Prontera Market Street",
}

// WorldMapAtlases returns the official worldview atlases from client data
// when worldviewdata_list and worldviewdata_table are present. Otherwise it
// falls back to the hardcoded renewal tables.
func (m *Manager) WorldMapAtlases() []WorldMapAtlas {
	if m == nil {
		return LiveWorldMapAtlases()
	}
	if !m.worldMapAtlasesLoaded {
		m.worldMapAtlasesLoaded = true
		if atlases, ok := m.loadWorldviewAtlases(); ok && len(atlases) > 0 {
			m.worldMapAtlases = atlases
			m.worldMapAtlasesOK = true
		}
	}
	if m.worldMapAtlasesOK {
		return m.worldMapAtlases
	}
	return LiveWorldMapAtlases()
}

func (m *Manager) loadWorldviewAtlases() ([]WorldMapAtlas, bool) {
	_, list, ok := m.ReadFirst(worldviewListCandidates)
	if !ok {
		return nil, false
	}
	_, table, ok := m.ReadFirst(worldviewTableCandidates)
	if !ok {
		return nil, false
	}
	var language []byte
	if _, data, found := m.ReadFirst(worldviewLanguageCandidates); found {
		language = data
	}
	atlases, err := worldviewAtlasesFromChunks(list, table, language)
	if err != nil || len(atlases) == 0 {
		return nil, false
	}
	return atlases, true
}

func worldviewAtlasesFromChunks(list, table, language []byte) ([]WorldMapAtlas, error) {
	globals := map[string]luaValue{}
	if len(language) > 0 {
		_ = executeLuaChunk(language, globals)
	}
	if err := executeLuaChunk(list, globals); err != nil {
		return nil, err
	}
	if err := executeLuaChunk(table, globals); err != nil {
		return nil, err
	}
	return parseWorldviewAtlases(globals), nil
}

func parseWorldviewAtlases(globals map[string]luaValue) []WorldMapAtlas {
	list := globals["World_List"]
	var out []WorldMapAtlas
	for i := 1; ; i++ {
		row := luaIndex(list, i)
		if row.kind != luaTable {
			break
		}
		name := luaAsString(luaIndex(row, 1))
		tableName := luaAsString(luaIndex(row, 2))
		dungeonName := luaAsString(luaIndex(row, 3))
		image := strings.TrimSpace(luaAsString(luaIndex(row, 4)))
		if tableName == "" || image == "" {
			continue
		}
		if title, ok := worldviewAtlasTitles[tableName]; ok {
			name = title
		}
		if name == "" {
			name = tableName
		}
		out = append(out, WorldMapAtlas{
			ID:     image,
			Name:   name,
			EpFrom: 0,
			EpTo:   99,
			Maps:   parseWorldviewTable(globals[tableName], globals[dungeonName]),
		})
	}
	return out
}

func parseWorldviewTable(table, dungeon luaValue) []WorldMapSection {
	type rect struct{ left, top, right, bottom int }
	groupFirst := map[int]string{}
	seen := map[rect]struct{}{}
	var sections []WorldMapSection
	for i := 1; ; i++ {
		row := luaIndex(table, i)
		if row.kind != luaTable {
			break
		}
		group := luaAsInt(luaIndex(row, 1))
		mapID := normalizeWorldviewMap(luaAsString(luaIndex(row, 2)))
		left := luaAsInt(luaIndex(row, 3))
		top := luaAsInt(luaIndex(row, 4))
		right := luaAsInt(luaIndex(row, 5))
		bottom := luaAsInt(luaIndex(row, 6))
		name := worldviewDisplayName(mapID, luaAsString(luaIndex(row, 7)))
		if mapID == "" || right <= left || bottom <= top {
			continue
		}
		if _, ok := groupFirst[group]; !ok {
			groupFirst[group] = mapID
		}
		key := rect{left, top, right, bottom}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		sections = append(sections, WorldMapSection{
			ID:     mapID,
			Name:   name,
			EpFrom: 0,
			EpTo:   99,
			Top:    top,
			Left:   left,
			Width:  right - left,
			Height: bottom - top,
		})
	}
	for i := 1; ; i++ {
		row := luaIndex(dungeon, i)
		if row.kind != luaTable {
			break
		}
		group := luaAsInt(luaIndex(row, 1))
		left := luaAsInt(luaIndex(row, 2))
		top := luaAsInt(luaIndex(row, 3))
		right := luaAsInt(luaIndex(row, 4))
		bottom := luaAsInt(luaIndex(row, 5))
		name := strings.TrimSpace(luaAsString(luaIndex(row, 6)))
		mapID := groupFirst[group]
		if mapID == "" || right <= left || bottom <= top {
			continue
		}
		key := rect{left, top, right, bottom}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		if name == "" {
			name = mapID
		}
		sections = append(sections, WorldMapSection{
			ID:     mapID,
			Name:   name,
			EpFrom: 0,
			EpTo:   99,
			Top:    top,
			Left:   left,
			Width:  right - left,
			Height: bottom - top,
		})
	}
	return sections
}

func normalizeWorldviewMap(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	name = strings.TrimSuffix(name, ".rsw")
	name = strings.TrimSuffix(name, ".gat")
	return name
}

func worldviewDisplayName(mapID, raw string) string {
	raw = strings.TrimSpace(raw)
	if title, ok := worldviewMapTitles[mapID]; ok && (raw == "" || genericWorldviewName(raw)) {
		return title
	}
	if raw != "" {
		return raw
	}
	if title, ok := worldviewMapTitles[mapID]; ok {
		return title
	}
	return mapID
}

func genericWorldviewName(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "town", "village":
		return true
	default:
		return false
	}
}

func luaIndex(table luaValue, i int) luaValue {
	if table.kind != luaTable || table.table == nil {
		return luaValue{}
	}
	if value, ok := table.table[i]; ok {
		return value
	}
	if value, ok := table.table[float64(i)]; ok {
		return value
	}
	return luaValue{}
}

func luaAsString(value luaValue) string {
	switch value.kind {
	case luaString:
		return value.str
	case luaNumber:
		if value.num == float64(int64(value.num)) {
			return strconv.FormatInt(int64(value.num), 10)
		}
		return strconv.FormatFloat(value.num, 'f', -1, 64)
	}
	return ""
}

func luaAsInt(value luaValue) int {
	switch value.kind {
	case luaNumber:
		return int(value.num)
	case luaString:
		n, err := parseLuaNumber(strings.TrimSpace(value.str))
		if err == nil {
			return int(n)
		}
	}
	return 0
}
