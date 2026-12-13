package config

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// UISettings stores window choices, positions, and camera zoom.
type UISettings struct {
	InventoryOpen         bool
	EquipmentOpen         bool
	StatsOpen             bool
	SkillsOpen            bool
	QuestsOpen            bool
	FriendsOpen           bool
	GuildOpen             bool
	CartOpen              bool
	WorldMapOpen          bool
	WarpraOpen            bool
	EmotesOpen            bool
	ChatShortcutsOpen     bool
	SettingsOpen          bool
	PetOpen               bool
	CompanionOpen         bool
	CompanionTab          int
	EquipmentTab          int
	HomunculusOpen        bool
	HomunculusSkillsOpen  bool
	MercenaryOpen         bool
	MercenarySkillsOpen   bool
	MinimapHidden         bool
	BasicInfoCompact      bool
	BasicMenuCollapsed    bool
	QuestTrackerCollapsed bool
	SkillTree             bool
	// skill-view bookkeeping while one INI is read (see migrateSkillView).
	sawSkillTree, sawSkillViewRev bool
	ShortcutRows                  int
	ShortcutPosition              WindowPosition
	ConsolePosition               WindowPosition
	StatsPosition                 WindowPosition
	InventoryPosition             WindowPosition
	EquipmentPosition             WindowPosition
	SkillsPosition                WindowPosition
	QuestsPosition                WindowPosition
	FriendsPosition               WindowPosition
	GuildPosition                 WindowPosition
	CartPosition                  WindowPosition
	WorldMapPosition              WindowPosition
	WarpraPosition                WindowPosition
	EmotesPosition                WindowPosition
	ChatShortcutsPosition         WindowPosition
	SettingsPosition              WindowPosition
	PetPosition                   WindowPosition
	CompanionPosition             WindowPosition
	HomunculusPosition            WindowPosition
	HomunculusSkillsPosition      WindowPosition
	MercenaryPosition             WindowPosition
	MercenarySkillsPosition       WindowPosition
	BasicInfoPosition             WindowPosition
	MinimapPosition               WindowPosition
	QuestTrackerPosition          WindowPosition
	CameraZoom                    float64
	EquipLoadoutsJSON             string
	// QuestUntracked lists quest IDs hidden from the tracker, comma separated.
	QuestUntracked string
}

// An unset position keeps the window's automatic placement.
type WindowPosition struct {
	X, Y          int
	Width, Height int
	Set           bool
}

func (p *WindowPosition) parse(value string) error {
	if value == "" {
		*p = WindowPosition{}
		return nil
	}
	parts := strings.Split(value, ",")
	if len(parts) != 2 && len(parts) != 4 {
		return fmt.Errorf("window position must be x,y or x,y,width,height")
	}
	xValue, xErr := strconv.Atoi(strings.TrimSpace(parts[0]))
	yValue, yErr := strconv.Atoi(strings.TrimSpace(parts[1]))
	if xErr != nil || yErr != nil {
		return fmt.Errorf("window position must be x,y or x,y,width,height")
	}
	pos := WindowPosition{X: xValue, Y: yValue, Set: true}
	if len(parts) == 4 {
		width, wErr := strconv.Atoi(strings.TrimSpace(parts[2]))
		height, hErr := strconv.Atoi(strings.TrimSpace(parts[3]))
		if wErr != nil || hErr != nil || width < 1 || height < 1 {
			return fmt.Errorf("window size must be a positive width,height")
		}
		pos.Width, pos.Height = width, height
	}
	*p = pos
	return nil
}

func (p WindowPosition) iniValue() string {
	if !p.Set {
		return ""
	}
	if p.Width > 0 && p.Height > 0 {
		return strconv.Itoa(p.X) + "," + strconv.Itoa(p.Y) + "," + strconv.Itoa(p.Width) + "," + strconv.Itoa(p.Height)
	}
	return strconv.Itoa(p.X) + "," + strconv.Itoa(p.Y)
}

func (s *UISettings) boolFields() map[string]*bool {
	return map[string]*bool{
		"inventory_open":          &s.InventoryOpen,
		"equipment_open":          &s.EquipmentOpen,
		"stats_open":              &s.StatsOpen,
		"skills_open":             &s.SkillsOpen,
		"quests_open":             &s.QuestsOpen,
		"friends_open":            &s.FriendsOpen,
		"guild_open":              &s.GuildOpen,
		"cart_open":               &s.CartOpen,
		"world_map_open":          &s.WorldMapOpen,
		"warpra_open":             &s.WarpraOpen,
		"emotes_open":             &s.EmotesOpen,
		"chat_shortcuts_open":     &s.ChatShortcutsOpen,
		"settings_open":           &s.SettingsOpen,
		"pet_open":                &s.PetOpen,
		"companion_open":          &s.CompanionOpen,
		"homunculus_open":         &s.HomunculusOpen,
		"homunculus_skills_open":  &s.HomunculusSkillsOpen,
		"mercenary_open":          &s.MercenaryOpen,
		"mercenary_skills_open":   &s.MercenarySkillsOpen,
		"minimap_hidden":          &s.MinimapHidden,
		"basic_info_compact":      &s.BasicInfoCompact,
		"basic_menu_collapsed":    &s.BasicMenuCollapsed,
		"quest_tracker_collapsed": &s.QuestTrackerCollapsed,
		"skill_tree":              &s.SkillTree,
	}
}

func (s *UISettings) positionFields() map[string]*WindowPosition {
	return map[string]*WindowPosition{
		"shortcut_position":          &s.ShortcutPosition,
		"console_position":           &s.ConsolePosition,
		"stats_position":             &s.StatsPosition,
		"inventory_position":         &s.InventoryPosition,
		"equipment_position":         &s.EquipmentPosition,
		"skills_position":            &s.SkillsPosition,
		"quests_position":            &s.QuestsPosition,
		"friends_position":           &s.FriendsPosition,
		"guild_position":             &s.GuildPosition,
		"cart_position":              &s.CartPosition,
		"world_map_position":         &s.WorldMapPosition,
		"warpra_position":            &s.WarpraPosition,
		"emotes_position":            &s.EmotesPosition,
		"chat_shortcuts_position":    &s.ChatShortcutsPosition,
		"settings_position":          &s.SettingsPosition,
		"pet_position":               &s.PetPosition,
		"companion_position":         &s.CompanionPosition,
		"homunculus_position":        &s.HomunculusPosition,
		"homunculus_skills_position": &s.HomunculusSkillsPosition,
		"mercenary_position":         &s.MercenaryPosition,
		"mercenary_skills_position":  &s.MercenarySkillsPosition,
		"basic_info_position":        &s.BasicInfoPosition,
		"minimap_position":           &s.MinimapPosition,
		"quest_tracker_position":     &s.QuestTrackerPosition,
	}
}

func (s *UISettings) apply(key, value string) error {
	switch key {
	case "equiploadouts":
		s.EquipLoadoutsJSON = value
		return nil
	case "questuntracked":
		ids, err := parseQuestIDList(value)
		if err != nil {
			return err
		}
		s.QuestUntracked = ids
		return nil
	case "skillviewrev":
		rev, err := strconv.Atoi(value)
		if err != nil || rev < 0 {
			return fmt.Errorf("skill_view_rev must be a non-negative integer")
		}
		s.sawSkillViewRev = rev >= skillViewRevision
		return nil
	case "camerazoom":
		zoom, err := strconv.ParseFloat(value, 64)
		if err != nil || zoom < 0 || math.IsNaN(zoom) || math.IsInf(zoom, 0) {
			return fmt.Errorf("camera_zoom must be finite and non-negative (0 uses the default)")
		}
		s.CameraZoom = zoom
		return nil
	}
	if key == "shortcutrows" {
		rows, err := strconv.Atoi(value)
		if err != nil || rows < 1 || rows > 3 {
			return fmt.Errorf("shortcut_rows must be between 1 and 3")
		}
		s.ShortcutRows = rows
		return nil
	}
	if key == "companiontab" {
		tab, err := strconv.Atoi(value)
		if err != nil || tab < 0 || tab > 3 {
			return fmt.Errorf("companion_tab must be between 0 and 3")
		}
		s.CompanionTab = tab
		return nil
	}
	if key == "equipmenttab" {
		tab, err := strconv.Atoi(value)
		if err != nil || tab < 0 || tab > 1 {
			return fmt.Errorf("equipment_tab must be between 0 and 1")
		}
		s.EquipmentTab = tab
		return nil
	}
	for name, field := range s.boolFields() {
		if normalizeKey(name) == key {
			if key == "skilltree" {
				s.sawSkillTree = true
			}
			return setBool(value, field)
		}
	}
	for name, field := range s.positionFields() {
		if normalizeKey(name) == key {
			return field.parse(value)
		}
	}
	return fmt.Errorf("unknown UI setting %q", key)
}

// skillViewRevision numbers the skill window's default view. Saved configs
// from before the tree became the default store skill_tree = false simply
// because the list was the only view, so a config without this revision has
// its saved skill_tree replaced by the tree once. After that the player's
// choice sticks, because SaveUISettings writes the revision.
const skillViewRevision = 2

// migrateSkillView runs after one INI is read: a file that stored the old
// list preference and no current revision opens the tree.
func (s *UISettings) migrateSkillView() {
	if s.sawSkillTree && !s.sawSkillViewRev {
		s.SkillTree = true
	}
	s.sawSkillTree, s.sawSkillViewRev = false, false
}

func (cfg Config) LoadUISettings() (UISettings, error) {
	if cfg.ConfigPath == "" {
		return cfg.UI, nil
	}
	latest := defaultConfig()
	latest.UI = cfg.UI
	if err := applyINIFile(&latest, cfg.ConfigPath, false); err != nil {
		return cfg.UI, err
	}
	return latest.UI, nil
}

func (cfg Config) SaveUISettings(settings UISettings) (string, error) {
	// Zero is the default for configurations constructed without an INI file.
	if settings.ShortcutRows == 0 {
		settings.ShortcutRows = 1
	}
	if settings.ShortcutRows < 1 || settings.ShortcutRows > 3 {
		return "", fmt.Errorf("shortcut_rows must be between 1 and 3")
	}
	if settings.CameraZoom < 0 || math.IsNaN(settings.CameraZoom) || math.IsInf(settings.CameraZoom, 0) {
		return "", fmt.Errorf("camera_zoom must be finite and non-negative")
	}
	values := map[string]string{
		"shortcut_rows":   strconv.Itoa(settings.ShortcutRows),
		"companion_tab":   strconv.Itoa(settings.CompanionTab),
		"equipment_tab":   strconv.Itoa(settings.EquipmentTab),
		"camera_zoom":     strconv.FormatFloat(settings.CameraZoom, 'f', -1, 64),
		"equip_loadouts":  settings.EquipLoadoutsJSON,
		"quest_untracked": settings.QuestUntracked,
		"skill_view_rev":  strconv.Itoa(skillViewRevision),
	}
	for key, value := range settings.boolFields() {
		values[key] = formatINIValueBool(*value)
	}
	for key, position := range settings.positionFields() {
		values[key] = position.iniValue()
	}
	return cfg.saveConfigValues(map[string]map[string]string{"ui": values})
}

// parseQuestIDList validates and normalizes a comma separated quest ID list.
func parseQuestIDList(value string) (string, error) {
	var ids []string
	for _, part := range strings.Split(value, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		id, err := strconv.ParseUint(part, 10, 32)
		if err != nil || id == 0 {
			return "", fmt.Errorf("quest_untracked must be a comma separated list of quest IDs")
		}
		ids = append(ids, strconv.FormatUint(id, 10))
	}
	return strings.Join(ids, ","), nil
}
