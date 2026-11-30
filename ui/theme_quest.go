package ui

import "github.com/kivutar/goro/ui/rotheme"

// [quest] defaults: the Quest Log (Alt+U) with its list and detail panes.
var (
	questWindowW          = 660
	questWindowH          = 420
	questTabW             = 34
	questTabH             = 70
	questTabOverlap       = -1
	questListW            = 236
	questTrackColW        = 58
	questDetailPad        = 10
	questDetailGap        = 6
	questRowH             = 32
	questDescriptionRunes = 54
	questListTitleRunes   = 24
)

func init() {
	s := rotheme.Section("quest", "quest log window (list and detail panes)")
	s.Int("width", &questWindowW, 320, 1600, "quest log width")
	s.Int("height", &questWindowH, 160, 1200, "quest log height")
	s.Int("tab_width", &questTabW, 16, 120, "side tab width")
	s.Int("tab_height", &questTabH, 24, 240, "side tab height")
	s.Int("tab_overlap", &questTabOverlap, -16, 16, "overlap between side tabs")
	s.Int("list_width", &questListW, 120, 800, "quest list pane width")
	s.Int("track_column_width", &questTrackColW, 0, 160, "width of the list column that marks tracked quests")
	s.Int("detail_padding", &questDetailPad, 0, 48, "detail pane padding")
	s.Int("detail_gap", &questDetailGap, 0, 32, "gap between detail lines")
	s.Int("row_height", &questRowH, 16, 96, "quest list row height")
	s.Int("list_title_runes", &questListTitleRunes, 8, 120, "longest quest title in the list before it is cut")
	s.Int("description_runes", &questDescriptionRunes, 10, 160, "detail text wrap width in runes")
}
