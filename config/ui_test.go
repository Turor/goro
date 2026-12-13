package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUISettingsRoundTrip(t *testing.T) {
	cfg := defaultConfig()
	cfg.ConfigPath = filepath.Join(t.TempDir(), "goro.ini")
	if err := os.WriteFile(cfg.ConfigPath, []byte("; keep this comment\n[render]\nvsync = true\n[ui]\nskills_open = false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	want := UISettings{
		InventoryOpen: true, SkillsOpen: true, PetOpen: true,
		CompanionOpen: true, CompanionTab: 3, EquipmentTab: 1,
		HomunculusSkillsOpen: true, MercenaryOpen: true, CartOpen: true,
		BasicInfoCompact: true, BasicMenuCollapsed: true, SkillTree: true,
		MinimapHidden: true, ShortcutRows: 3,
		ShortcutPosition:         WindowPosition{X: 120, Y: 240, Set: true},
		ConsolePosition:          WindowPosition{X: 20, Y: 300, Set: true},
		StatsPosition:            WindowPosition{X: 300, Y: 80, Set: true},
		CameraZoom:               142.75,
		InventoryPosition:        WindowPosition{X: 10, Y: 20, Set: true},
		EquipmentPosition:        WindowPosition{X: 20, Y: 30, Set: true},
		SkillsPosition:           WindowPosition{X: 30, Y: 40, Set: true},
		QuestsPosition:           WindowPosition{X: 40, Y: 50, Set: true},
		FriendsPosition:          WindowPosition{X: 50, Y: 60, Set: true},
		GuildPosition:            WindowPosition{X: 60, Y: 70, Set: true},
		CartPosition:             WindowPosition{X: 70, Y: 80, Set: true},
		WorldMapPosition:         WindowPosition{X: 80, Y: 90, Set: true},
		WarpraPosition:           WindowPosition{X: 85, Y: 95, Set: true},
		EmotesPosition:           WindowPosition{X: 90, Y: 100, Set: true},
		ChatShortcutsPosition:    WindowPosition{X: 100, Y: 110, Set: true},
		SettingsPosition:         WindowPosition{X: 110, Y: 120, Set: true},
		PetPosition:              WindowPosition{X: 120, Y: 130, Set: true},
		CompanionPosition:        WindowPosition{X: 125, Y: 135, Set: true},
		HomunculusPosition:       WindowPosition{X: 130, Y: 140, Set: true},
		HomunculusSkillsPosition: WindowPosition{X: 140, Y: 150, Set: true},
		MercenaryPosition:        WindowPosition{X: 150, Y: 160, Set: true},
		MercenarySkillsPosition:  WindowPosition{X: 160, Y: 170, Set: true},
		BasicInfoPosition:        WindowPosition{X: 170, Y: 180, Set: true},
		MinimapPosition:          WindowPosition{X: 180, Y: 190, Set: true},
	}
	if _, err := cfg.SaveUISettings(want); err != nil {
		t.Fatal(err)
	}
	if _, err := cfg.SaveUserSettings(UserSettings{VSync: true}); err != nil {
		t.Fatal(err)
	}
	got, err := cfg.LoadUISettings()
	if err != nil || got != want {
		t.Fatalf("reload = %+v, %v; want %+v", got, err, want)
	}
	data, err := os.ReadFile(cfg.ConfigPath)
	if err != nil || !strings.Contains(string(data), "; keep this comment") || !strings.Contains(string(data), "vsync = true") {
		t.Fatalf("other settings lost: %s, %v", data, err)
	}
	loaded := defaultConfig()
	if err := applyINI(&loaded, strings.NewReader(string(data))); err != nil || loaded.UI != want {
		t.Fatalf("startup load = %+v, %v", loaded.UI, err)
	}
	want.SkillsOpen, want.SkillTree, want.ShortcutRows = false, false, 1
	want.ConsolePosition = WindowPosition{}
	want.StatsPosition = WindowPosition{}
	want.SkillsPosition = WindowPosition{}
	if _, err := cfg.SaveUISettings(want); err != nil {
		t.Fatal(err)
	}
	if got, err = cfg.LoadUISettings(); err != nil || got != want {
		t.Fatalf("second reload = %+v, %v; want %+v", got, err, want)
	}
}

func TestUISettingsValidation(t *testing.T) {
	for _, entry := range []string{
		"shortcut_rows = 0", "shortcut_rows = 4", "shortcut_rows = three", "skills_open = sometimes", "bogus = true",
		"companion_tab = -1", "companion_tab = 4", "companion_tab = pet",
		"equipment_tab = -1", "equipment_tab = 2", "equipment_tab = robe",
		"shortcut_position = 10", "console_position = x,20", "console_position = 10,20,30",
		"stats_position = 10,no",
		"skills_position = 10,20,30", "homunculus_skills_position = nowhere",
		"camera_zoom = -1", "camera_zoom = NaN", "camera_zoom = +Inf", "camera_zoom = far",
	} {
		cfg := defaultConfig()
		if err := applyINI(&cfg, strings.NewReader("[ui]\n"+entry)); err == nil {
			t.Errorf("accepted %s", entry)
		}
	}
	cfg := defaultConfig()
	if err := applyINI(&cfg, strings.NewReader("[ui]\nshortcut_rows = 2\nskill_tree = yes")); err != nil || cfg.UI.ShortcutRows != 2 || !cfg.UI.SkillTree {
		t.Fatalf("valid settings = %+v, %v", cfg.UI, err)
	}
}

func TestUIWindowPositionParsing(t *testing.T) {
	cfg := defaultConfig()
	if err := applyINI(&cfg, strings.NewReader("[ui]\nconsole_position = -20, 800\nshortcut_position =")); err != nil {
		t.Fatal(err)
	}
	if cfg.UI.ConsolePosition != (WindowPosition{X: -20, Y: 800, Set: true}) || cfg.UI.ShortcutPosition.Set {
		t.Fatalf("positions = %+v", cfg.UI)
	}
	if err := applyINI(&cfg, strings.NewReader("[ui]\nequipment_position = 4, 8, 360, 240")); err != nil {
		t.Fatal(err)
	}
	if cfg.UI.EquipmentPosition != (WindowPosition{X: 4, Y: 8, Width: 360, Height: 240, Set: true}) {
		t.Fatalf("sized position = %+v", cfg.UI.EquipmentPosition)
	}
	if cfg.UI.EquipmentPosition.iniValue() != "4,8,360,240" {
		t.Fatalf("sized ini = %q", cfg.UI.EquipmentPosition.iniValue())
	}
}

func TestSavedListPreferenceMigratesToTreeOnce(t *testing.T) {
	read := func(ini string) UISettings {
		cfg := defaultConfig()
		if err := applyINI(&cfg, strings.NewReader(ini)); err != nil {
			t.Fatal(err)
		}
		return cfg.UI
	}
	if !read("[ui]\nskill_tree = false").SkillTree {
		t.Fatal("a config saved before the tree became the default must open the tree")
	}
	if !read("[ui]\nshortcut_rows = 2").SkillTree || !read("").SkillTree {
		t.Fatal("configs without a saved skill_tree keep the tree default")
	}
	if read("[ui]\nskill_view_rev = 2\nskill_tree = false").SkillTree {
		t.Fatal("a list choice saved after the migration must stick")
	}
	if !read("[ui]\nskill_view_rev = 2\nskill_tree = true").SkillTree {
		t.Fatal("tree choice lost")
	}
	if _, err := read2(t, "[ui]\nskill_view_rev = -1"); err == nil {
		t.Fatal("negative revision accepted")
	}

	// Saving writes the revision, so the next load keeps the player's list choice.
	dir := t.TempDir()
	path := filepath.Join(dir, "goro.ini")
	if err := os.WriteFile(path, []byte("[ui]\nskill_tree = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := defaultConfig()
	cfg.ConfigPath = path
	loaded, err := cfg.LoadUISettings()
	if err != nil || !loaded.SkillTree {
		t.Fatalf("load = %+v, %v", loaded, err)
	}
	loaded.SkillTree = false // the player switches to the list and quits
	if _, err := cfg.SaveUISettings(loaded); err != nil {
		t.Fatal(err)
	}
	again, err := cfg.LoadUISettings()
	if err != nil || again.SkillTree {
		t.Fatalf("saved list choice not kept: %+v, %v", again, err)
	}
}

func read2(t *testing.T, ini string) (UISettings, error) {
	t.Helper()
	cfg := defaultConfig()
	err := applyINI(&cfg, strings.NewReader(ini))
	return cfg.UI, err
}
