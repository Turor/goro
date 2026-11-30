package ui

import "github.com/kivutar/goro/ui/rotheme"

// theme:ok special popup overlay defaults
var (
	specialPopupLifeMS    = 8000
	specialPopupMaxWidth  = 640
	specialPopupMaxHeight = 480
	specialPopupMargin    = 16
)

func init() {
	s := rotheme.Section("special_popup", "ZC_SPECIALPOPUP overlay")
	s.Int("max_width", &specialPopupMaxWidth, 64, 1920, "maximum image width")
	s.Int("max_height", &specialPopupMaxHeight, 64, 1080, "maximum image height")
	s.Int("margin", &specialPopupMargin, 0, 128, "minimum margin from the screen edge")
	s.Int("life_ms", &specialPopupLifeMS, 1000, 30000, "how long the popup stays on screen, in milliseconds")
}
