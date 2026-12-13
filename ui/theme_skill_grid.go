package ui

import (
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/ui/rotheme"
)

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
	skillGridIconInset    float32 = 2
	skillGridLinkWidth    float32 = 1.5
	skillGridLinkAlpha    float32 = 0.8
	skillGridLinkArrow    float32 = 4
	skillGridLinkBoldGain float32 = 1.5
	skillGridLinkFaint    float32 = 0.35
	skillGridFocusWidth   float32 = 2
	skillGridDragDistance float32 = 4

	// The "+" badge on a skill that can take a point right now.
	skillGridRankBadgeSize      float32 = 12
	skillGridRankBadgeOffsetX   float32 = 4
	skillGridRankBadgeOffsetY   float32 = 4
	skillGridRankBadgePlusInset float32 = 3
	skillGridRankBadgePlusWidth float32 = 1.5
	skillGridRankBadgeColor             = widget.RGBA8(64, 160, 92, 255)
	skillGridRankBadgePlusColor         = widget.RGBA8(255, 255, 255, 255)
	skillGridRankBadgeBorder            = widget.RGBA8(255, 255, 255, 230)

	// The hovered skill's prerequisites.
	skillGridPrereqOutline              = widget.RGBA8(214, 84, 104, 255)
	skillGridPrereqLink                 = widget.RGBA8(214, 84, 104, 255)
	skillGridPrereqText                 = widget.RGBA8(196, 52, 76, 255)
	skillGridPrereqOutlineWidth float32 = 2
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
	s.Float("icon_inset", &skillGridIconInset, 0, 16, "skill grid icon inset inside the slot")
	s.Float("link_width", &skillGridLinkWidth, 0.5, 6, "skill prerequisite line width")
	s.Float("link_alpha", &skillGridLinkAlpha, 0, 1, "skill prerequisite line opacity")
	s.Float("link_arrow", &skillGridLinkArrow, 2, 16, "skill prerequisite arrow head size")
	s.Float("link_faint", &skillGridLinkFaint, 0, 1, "opacity factor for an arrow that passes behind other skills")
	s.Float("link_bold_gain", &skillGridLinkBoldGain, 1, 4, "line width multiplier for the hovered skill's prerequisites")
	s.Float("focus_width", &skillGridFocusWidth, 0.5, 6, "outline width of a skill that can take a point")
	s.Float("drag_distance", &skillGridDragDistance, 1, 24, "mouse travel that turns a press on a learned skill into a drag to the shortcut bar")
	s.Float("rank_badge_size", &skillGridRankBadgeSize, 6, 32, "size of the + badge on a skill that can take a point now")
	s.Float("rank_badge_offset_x", &skillGridRankBadgeOffsetX, -16, 16, "how far the + badge reaches past the icon's right edge")
	s.Float("rank_badge_offset_y", &skillGridRankBadgeOffsetY, -16, 16, "how far the + badge reaches past the icon's bottom edge")
	s.Float("rank_badge_plus_inset", &skillGridRankBadgePlusInset, 0, 12, "inset of the + sign inside its badge")
	s.Float("rank_badge_plus_width", &skillGridRankBadgePlusWidth, 0.5, 6, "stroke width of the + sign")
	s.Color("rank_badge_color", &skillGridRankBadgeColor, "fill of the + badge")
	s.Color("rank_badge_plus_color", &skillGridRankBadgePlusColor, "the + sign in the badge")
	s.Color("rank_badge_border", &skillGridRankBadgeBorder, "outline of the + badge")
	s.Color("prereq_outline", &skillGridPrereqOutline, "outline of a prerequisite of the hovered skill")
	s.Color("prereq_link", &skillGridPrereqLink, "arrow between the hovered skill and its prerequisites")
	s.Color("prereq_text", &skillGridPrereqText, "required level shown on a prerequisite of the hovered skill")
	s.Float("prereq_outline_width", &skillGridPrereqOutlineWidth, 0.5, 6, "outline width of a prerequisite of the hovered skill")
}
