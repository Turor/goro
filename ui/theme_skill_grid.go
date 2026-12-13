package ui

import "github.com/kivutar/goro/ui/rotheme"

// [skill_grid] defaults: the skill tree grid inside the skill window.
var (
	skillGridColumns              = 7
	skillGridCellW                = 70
	skillGridCellH                = 80
	skillGridMinRows              = 6
	skillGridSlotSize     float32 = 32
	skillGridSlotRadius   float32 = 3
	skillGridSlotTop      float32 = 4
	skillGridOutlineAlpha float32 = 0.25
	skillGridNameGap      float32 = 2
	skillGridNameH        float32 = 26
	skillGridNameLines            = 2
	skillGridNameInsetX   float32 = 4
	skillGridLevelInsetY  float32 = 15
	skillGridLevelH       float32 = 14
	skillGridBadgeW       float32 = 16
	skillGridBadgeH       float32 = 14
	skillGridBadgeInsetY  float32 = 14
	skillGridIconInset    float32 = 2
	skillGridStepSize     float32 = 14
	skillGridStepGap      float32 = 2
	skillGridLinkWidth    float32 = 1.5
	skillGridLinkAlpha    float32 = 0.8
	skillGridLinkArrow    float32 = 4
	skillGridLinkBoldGain float32 = 1.5
	skillGridLinkFaint    float32 = 0.35
	skillGridFocusWidth   float32 = 2
)

func init() {
	s := rotheme.Section("skill_grid", "skill tree grid")
	s.Int("columns", &skillGridColumns, 1, 16, "skill grid columns")
	s.Int("cell_width", &skillGridCellW, 32, 180, "skill grid cell width")
	s.Int("cell_height", &skillGridCellH, 32, 180, "skill grid cell height")
	s.Int("min_rows", &skillGridMinRows, 1, 16, "minimum skill grid rows")
	s.Float("slot_size", &skillGridSlotSize, 12, 80, "skill grid icon slot size")
	s.Float("slot_radius", &skillGridSlotRadius, 0, 16, "skill grid slot corner radius")
	s.Float("slot_top", &skillGridSlotTop, 0, 48, "skill grid slot top inset")
	s.Float("outline_alpha", &skillGridOutlineAlpha, 0, 1, "skill grid slot outline opacity")
	s.Float("name_gap", &skillGridNameGap, 0, 24, "skill grid gap between the icon slot and the name")
	s.Float("name_height", &skillGridNameH, 8, 60, "skill grid name block height")
	s.Int("name_lines", &skillGridNameLines, 1, 4, "skill grid name lines before an ellipsis")
	s.Float("name_inset_x", &skillGridNameInsetX, 0, 16, "skill grid name horizontal inset")
	s.Float("level_inset_y", &skillGridLevelInsetY, 0, 40, "skill grid level line inset from the bottom")
	s.Float("level_height", &skillGridLevelH, 8, 40, "skill grid level line height")
	s.Float("badge_width", &skillGridBadgeW, 8, 48, "skill requirement badge width")
	s.Float("badge_height", &skillGridBadgeH, 8, 40, "skill requirement badge height")
	s.Float("badge_inset_y", &skillGridBadgeInsetY, 0, 40, "skill requirement badge inset from the slot bottom")
	s.Float("icon_inset", &skillGridIconInset, 0, 16, "skill grid icon inset inside the slot")
	s.Float("step_size", &skillGridStepSize, 8, 32, "skill grid add and remove point button size")
	s.Float("step_gap", &skillGridStepGap, 0, 16, "skill grid gap between the slot and its point buttons")
	s.Float("link_width", &skillGridLinkWidth, 0.5, 6, "skill prerequisite line width")
	s.Float("link_alpha", &skillGridLinkAlpha, 0, 1, "skill prerequisite line opacity")
	s.Float("link_arrow", &skillGridLinkArrow, 2, 16, "skill prerequisite arrow head size")
	s.Float("link_faint", &skillGridLinkFaint, 0, 1, "opacity factor for an arrow that passes behind other skills")
	s.Float("link_bold_gain", &skillGridLinkBoldGain, 1, 4, "line width multiplier for the hovered skill's prerequisites")
	s.Float("focus_width", &skillGridFocusWidth, 0.5, 6, "outline width of a skill that can take a point")
}
