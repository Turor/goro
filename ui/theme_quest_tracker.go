package ui

import "github.com/kivutar/goro/ui/rotheme"

// [quest_tracker] defaults: the active-quest tracker on the right edge.
var (
	questTrackerW            = 250
	questTrackerMaxH         = 340
	questTrackerTopGap       = 8
	questTrackerPad          = 8
	questTrackerEntryGap     = 8
	questTrackerTitleH       = 18
	questTrackerLineH        = 15
	questTrackerIndent       = 10
	questTrackerSummaryRunes = 40
	questTrackerSummaryMax   = 150
	questTrackerMaxEntries   = 25
)

func init() {
	s := rotheme.Section("quest_tracker", "active quest tracker under the minimap")
	s.Int("width", &questTrackerW, 120, 800, "tracker width")
	s.Int("max_height", &questTrackerMaxH, 60, 1600, "tallest the tracker grows before it scrolls")
	s.Int("top_gap", &questTrackerTopGap, 0, 64, "gap between the minimap and the tracker")
	s.Int("padding", &questTrackerPad, 0, 32, "tracker content padding")
	s.Int("entry_gap", &questTrackerEntryGap, 0, 32, "gap between tracked quests")
	s.Int("title_height", &questTrackerTitleH, 12, 48, "quest title row height")
	s.Int("line_height", &questTrackerLineH, 10, 40, "summary and objective line height")
	s.Int("indent", &questTrackerIndent, 0, 48, "objective indent")
	s.Int("summary_runes", &questTrackerSummaryRunes, 10, 120, "summary wrap width in runes")
	s.Int("summary_max_runes", &questTrackerSummaryMax, 20, 600, "longest summary before it is cut")
	s.Int("max_entries", &questTrackerMaxEntries, 1, 100, "most quests the tracker lists")
}
