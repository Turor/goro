package ui

import (
	"github.com/gogpu/ui/widget"

	"github.com/kivutar/goro/ui/rotheme"
)

// [skill_cooldown] defaults: the reuse-delay shade drawn over a skill icon on
// the hotbar and in the skill window while ZC_SKILL_POSTDELAY is running.
var (
	skillCooldownShade                = widget.RGBA8(0, 0, 0, 170)
	skillCooldownTint                 = widget.RGBA8(0, 0, 0, 70)
	skillCooldownEdge                 = widget.RGBA8(255, 214, 120, 230)
	skillCooldownEdgeWidth    float32 = 1
	skillCooldownTextColor            = widget.RGBA8(255, 255, 255, 255)
	skillCooldownOutlineColor         = widget.RGBA8(0, 0, 0, 230)
	skillCooldownOutline      float32 = 1
	skillCooldownFont         float32 = 12
	skillCooldownMinFont      float32 = 7
	skillCooldownLineFactor   float32 = 1.3
	skillCooldownTextDrop     float32 = 0.14
)

func init() {
	s := rotheme.Section("skill_cooldown", "skill reuse delay shade on hotbar and skill icons")
	s.Color("shade", &skillCooldownShade, "shade over the part of the delay still remaining")
	s.Color("tint", &skillCooldownTint, "light tint over the whole icon while cooling down")
	s.Color("edge", &skillCooldownEdge, "line at the moving edge of the shade")
	s.Float("edge_width", &skillCooldownEdgeWidth, 0, 6, "moving edge line width")
	s.Color("text", &skillCooldownTextColor, "remaining seconds text color")
	s.Color("outline", &skillCooldownOutlineColor, "remaining seconds outline color")
	s.Float("outline_width", &skillCooldownOutline, 0, 4, "remaining seconds outline width")
	s.Float("font", &skillCooldownFont, 6, 32, "remaining seconds font size at a 34px slot")
	s.Float("line_factor", &skillCooldownLineFactor, 1, 3, "countdown line height as a multiple of its font")
	s.Float("text_drop", &skillCooldownTextDrop, -0.5, 0.5, "countdown offset below centre, as a fraction of the icon height (clears the level label)")
	s.Float("min_font", &skillCooldownMinFont, 4, 24, "smallest remaining seconds font size")
}

// skillCooldownFontFor scales the countdown font with the icon it covers, so
// a corner-resized hotbar keeps the number proportional.
func skillCooldownFontFor(iconHeight float32) float32 {
	px := skillCooldownFont * iconHeight / float32(shortcutSlot)
	if px < skillCooldownMinFont {
		px = skillCooldownMinFont
	}
	return px
}

// skillCooldownOutlineOffsets are the outline passes behind the countdown.
func skillCooldownOutlineOffsets() [][2]float32 {
	d := skillCooldownOutline
	if d <= 0 {
		return nil
	}
	return [][2]float32{{-d, 0}, {d, 0}, {0, -d}, {0, d}, {-d, -d}, {d, d}, {-d, d}, {d, -d}}
}
