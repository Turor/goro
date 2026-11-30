package ui

import (
	"image/color"

	"github.com/kivutar/goro/ui/rotheme"
)

// [achievement] defaults: the achievement window. The geometry follows the
// roBrowser achievement window (750x468): a header band, a category rail on
// the left, and either the summary pane or the list and detail panes. Every
// size here is in design pixels; the window scales them when resized.
var (
	achievementWindowW = 760
	achievementWindowH = 485

	achievementPad                  = 4
	achievementGap                  = 4
	achievementHeaderH              = 46
	achievementSidebarW             = 100
	achievementPaneW                = 648
	achievementPaneH                = 405
	achievementRadius       float32 = 4
	achievementSmallText    float32 = 9
	achievementTitleText    float32 = 12
	achievementScoreText    float32 = 16
	achievementLineH                = 14
	achievementBarH                 = 8
	achievementOverviewBarH         = 10

	// Header.
	achievementRankBadge     = 36
	achievementRankBarW      = 110
	achievementScoreBannerW  = 120
	achievementScoreBannerH  = 34
	achievementFilterX       = 170
	achievementRadioSize     = 12
	achievementCatProgressW  = 160
	achievementCatIconSize   = 30
	achievementHeaderInset   = 6
	achievementHeaderTextGap = 3

	// Category rail.
	achievementTabH        = 34
	achievementSubTabH     = 22
	achievementTabIndent   = 15
	achievementSubTabIndnt = 25

	// List rows.
	achievementListW      = 319
	achievementScrollbarW = 8
	achievementRowH       = 81
	achievementRowBandH   = 46
	achievementRowInset   = 8
	achievementIconW      = 38
	achievementIconH      = 32
	achievementRowTitleX  = 56
	achievementRowTitleY  = 10
	achievementRowDescY   = 54
	achievementPointsW    = 30
	achievementPointsH    = 22
	achievementBadgeW     = 18
	achievementBadgeH     = 24
	achievementScrollStep = 40

	// Summary pane.
	achievementTotalX       = 44
	achievementTotalY       = 22
	achievementTotalW       = 556
	achievementCatTop       = 92
	achievementCatRowH      = 50
	achievementCatColW      = 252
	achievementCatColGap    = 52
	achievementOverviewIcon = 12
	achievementRecentY      = 282
	achievementRecentGap    = 6

	// Detail pane.
	achievementDetailTitleH         = 35
	achievementDetailDescH          = 57
	achievementDetailDescW          = 220
	achievementGoalInset            = 10
	achievementGoalsH               = 190
	achievementBulletSize   float32 = 2.5
	achievementStampW               = 72
	achievementStampH               = 26
	achievementRewardSlot           = 62
	achievementRewardRowH           = 80
	achievementRewardIcon           = 24
	achievementClaimW               = 148
	achievementClaimH               = 22
	achievementClaimBottom          = 10
	achievementTooltipPad           = 5
	achievementCatColumns           = 2

	achievementBarFillColor     = color.RGBA{R: 118, G: 160, B: 206, A: 255}
	achievementCountColor       = color.RGBA{R: 204, G: 48, B: 48, A: 255}
	achievementCompleteColor    = color.RGBA{R: 34, G: 142, B: 72, A: 255}
	achievementPendingColor     = color.RGBA{R: 255, G: 140, B: 26, A: 255}
	achievementSelectedColor    = color.RGBA{R: 118, G: 160, B: 206, A: 64}
	achievementTooltipColor     = color.RGBA{R: 0, G: 0, B: 0, A: 179}
	achievementTooltipTextColor = color.RGBA{R: 255, G: 255, B: 255, A: 255}
	achievementAnnounceColor    = color.RGBA{R: 255, G: 255, B: 255, A: 255}
	achievementAnnounceSize     = 20
)

func init() {
	s := rotheme.Section("achievement", "achievement window")
	s.Int("padding", &achievementPad, 0, 32, "content padding")
	s.Int("gap", &achievementGap, 0, 24, "gap between the header, rail and panes")
	s.Int("header_height", &achievementHeaderH, 30, 120, "rank and score header height")
	s.Int("sidebar_width", &achievementSidebarW, 60, 240, "category rail width")
	s.Int("pane_width", &achievementPaneW, 300, 1000, "summary and list pane width")
	s.Int("pane_height", &achievementPaneH, 200, 800, "summary and list pane height")
	s.Float("radius", &achievementRadius, 0, 16, "panel and bar corner radius")
	s.Float("small_text_size", &achievementSmallText, 6, 20, "summary line, date and goal text size")
	s.Float("title_text_size", &achievementTitleText, 8, 24, "selected achievement title size")
	s.Float("score_text_size", &achievementScoreText, 8, 32, "total score size in the header")
	s.Int("line_height", &achievementLineH, 8, 32, "text line height")
	s.Int("bar_height", &achievementBarH, 2, 24, "header progress bar height")
	s.Int("overview_bar_height", &achievementOverviewBarH, 2, 24, "summary progress bar height")

	s.Int("rank_badge_size", &achievementRankBadge, 16, 80, "rank badge size")
	s.Int("rank_bar_width", &achievementRankBarW, 40, 300, "rank progress bar width")
	s.Int("score_banner_width", &achievementScoreBannerW, 40, 300, "total score banner width")
	s.Int("score_banner_height", &achievementScoreBannerH, 16, 80, "total score banner height")
	s.Int("filter_x", &achievementFilterX, 0, 600, "complete / incomplete filter x in the header")
	s.Int("radio_size", &achievementRadioSize, 6, 24, "filter radio size")
	s.Int("category_progress_width", &achievementCatProgressW, 60, 300, "category progress width in the header")
	s.Int("category_icon_size", &achievementCatIconSize, 12, 60, "category progress icon size")
	s.Int("header_inset", &achievementHeaderInset, 0, 24, "header element inset")
	s.Int("header_text_gap", &achievementHeaderTextGap, 0, 12, "gap between a header label and its bar")

	s.Int("tab_height", &achievementTabH, 16, 80, "category tab height")
	s.Int("subtab_height", &achievementSubTabH, 12, 60, "subcategory tab height")
	s.Int("tab_indent", &achievementTabIndent, 0, 60, "category tab text indent")
	s.Int("subtab_indent", &achievementSubTabIndnt, 0, 80, "subcategory tab text indent")

	s.Int("list_width", &achievementListW, 120, 600, "achievement list width, scrollbar included")
	s.Int("scrollbar_width", &achievementScrollbarW, 2, 24, "achievement list scrollbar width")
	s.Int("row_height", &achievementRowH, 40, 160, "achievement row height")
	s.Int("row_band_height", &achievementRowBandH, 10, 120, "achievement row title band height")
	s.Int("row_inset", &achievementRowInset, 0, 32, "achievement row inset")
	s.Int("icon_width", &achievementIconW, 8, 80, "achievement group icon width")
	s.Int("icon_height", &achievementIconH, 8, 80, "achievement group icon height")
	s.Int("row_title_x", &achievementRowTitleX, 0, 200, "row title x")
	s.Int("row_title_y", &achievementRowTitleY, 0, 80, "row title y")
	s.Int("row_desc_y", &achievementRowDescY, 0, 120, "row summary y")
	s.Int("points_width", &achievementPointsW, 12, 80, "row score box width")
	s.Int("points_height", &achievementPointsH, 8, 60, "row score box and reward box height")
	s.Int("badge_width", &achievementBadgeW, 6, 60, "completed badge width")
	s.Int("badge_height", &achievementBadgeH, 6, 60, "completed badge height")
	s.Int("scroll_step", &achievementScrollStep, 4, 200, "wheel scroll step")

	s.Int("total_x", &achievementTotalX, 0, 200, "summary total gauge x")
	s.Int("total_y", &achievementTotalY, 0, 200, "summary total gauge y")
	s.Int("total_width", &achievementTotalW, 100, 900, "summary total gauge width")
	s.Int("category_top", &achievementCatTop, 0, 400, "summary category gauges y")
	s.Int("category_row_height", &achievementCatRowH, 20, 120, "summary category gauge row height")
	s.Int("category_column_width", &achievementCatColW, 60, 500, "summary category gauge width")
	s.Int("category_column_gap", &achievementCatColGap, 0, 200, "gap between summary gauge columns")
	s.Int("overview_icon_radius", &achievementOverviewIcon, 4, 40, "summary category icon radius")
	s.Int("category_columns", &achievementCatColumns, 1, 6, "summary category gauge columns")
	s.Int("recent_y", &achievementRecentY, 0, 600, "recently completed block y")
	s.Int("recent_gap", &achievementRecentGap, 0, 40, "gap between recently completed entries")

	s.Int("detail_title_height", &achievementDetailTitleH, 12, 80, "detail title band height")
	s.Int("detail_desc_height", &achievementDetailDescH, 12, 160, "detail description height")
	s.Int("detail_desc_width", &achievementDetailDescW, 60, 400, "detail description width")
	s.Int("goal_inset", &achievementGoalInset, 0, 40, "goal list inset")
	s.Int("goals_height", &achievementGoalsH, 40, 400, "goal list height")
	s.Float("bullet_size", &achievementBulletSize, 1, 8, "goal bullet radius")
	s.Int("stamp_width", &achievementStampW, 20, 160, "completed stamp width")
	s.Int("stamp_height", &achievementStampH, 10, 80, "completed stamp height")
	s.Int("reward_slot", &achievementRewardSlot, 20, 120, "reward slot size")
	s.Int("reward_row_height", &achievementRewardRowH, 20, 160, "reward row height")
	s.Int("reward_icon", &achievementRewardIcon, 8, 64, "reward item icon size")
	s.Int("claim_width", &achievementClaimW, 40, 300, "claim button width")
	s.Int("claim_height", &achievementClaimH, 12, 60, "claim button height")
	s.Int("claim_bottom", &achievementClaimBottom, 0, 60, "claim button gap above the pane bottom")
	s.Int("tooltip_padding", &achievementTooltipPad, 0, 20, "reward tooltip padding")

	s.RGBA("bar_fill_color", &achievementBarFillColor, "progress bar fill")
	s.RGBA("count_color", &achievementCountColor, "completed / total counts and completion dates")
	s.RGBA("complete_color", &achievementCompleteColor, "completed badge and stamp")
	s.RGBA("pending_color", &achievementPendingColor, "reward waiting to be claimed")
	s.RGBA("selected_color", &achievementSelectedColor, "selected row tint")
	s.RGBA("tooltip_color", &achievementTooltipColor, "reward tooltip backdrop")
	s.RGBA("tooltip_text_color", &achievementTooltipTextColor, "reward tooltip text")
	s.RGBA("announce_color", &achievementAnnounceColor, "achievement completed announcement text")
	s.Int("announce_font_size", &achievementAnnounceSize, 8, 48, "achievement completed announcement size")
	recomputeAchievementWindowSize()
	s.Int("width", &achievementWindowW, 240, 1400, "window width; recomputed from the rail and pane tokens")
	s.Int("height", &achievementWindowH, 160, 1000, "window height; recomputed from the header and pane tokens")
	rotheme.OnLayoutApplied(recomputeAchievementWindowSize)
}

func recomputeAchievementWindowSize() {
	achievementWindowW = achievementBodyW()
	achievementWindowH = ROWindowTitleHeight + achievementBodyH()
}

func achievementBodyW() int {
	return achievementPad*2 + achievementSidebarW + achievementGap + achievementPaneW
}

func achievementBodyH() int {
	return achievementPad*2 + achievementHeaderH + achievementGap + achievementPaneH
}

// AchievementAnnounceStyle is the "< %s > achieved." banner style.
func AchievementAnnounceStyle() (color.RGBA, AnnouncementStyle) {
	return achievementAnnounceColor, AnnouncementStyle{FontSize: achievementAnnounceSize}
}

// achievementHalf centers an element: half of the leftover space.
func achievementHalf(v float32) float32 { return v / 2 }
