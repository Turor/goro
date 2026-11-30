package ui

import "github.com/kivutar/goro/ui/rotheme"

var (
	stylingWindowW   = 600
	stylingWindowH   = 430
	stylingPreviewW  = 180
	stylingPreviewH  = 220
	stylingTabW      = 112
	stylingTabH      = 22
	stylingTabGap    = 4
	stylingListH     = 300
	stylingRowH      = 22
	stylingPad       = 10
	stylingGap       = 6
	stylingNameRunes = 30
)

func init() {
	s := rotheme.Section("styling_shop", "Styling Shop window (hair, colours, headgear)")
	s.Int("width", &stylingWindowW, 360, 1000, "window width")
	s.Int("height", &stylingWindowH, 240, 800, "window height")
	s.Int("preview_width", &stylingPreviewW, 80, 400, "character preview width")
	s.Int("preview_height", &stylingPreviewH, 80, 480, "character preview height")
	s.Int("tab_width", &stylingTabW, 48, 240, "category tab width")
	s.Int("tab_height", &stylingTabH, 14, 48, "category tab height")
	s.Int("tab_gap", &stylingTabGap, 0, 16, "gap between category tabs")
	s.Int("list_height", &stylingListH, 80, 700, "style list height")
	s.Int("row_height", &stylingRowH, 14, 48, "style list row height")
	s.Int("padding", &stylingPad, 0, 32, "content padding")
	s.Int("gap", &stylingGap, 0, 24, "gap between sections")
	s.Int("name_runes", &stylingNameRunes, 12, 80, "longest style row label before it is cut")
}
