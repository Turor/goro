package ui

import "image/color"

import "github.com/kivutar/goro/ui/rotheme"

// [character] defaults: the player character window (HP/SP HUD).
var (
	characterWindowWidth                   = 324
	characterWindowHeight                  = 220
	characterWindowCompactHeight           = 120
	characterEXPPanelPaddingX      float32 = 6
	characterEXPPanelPaddingY      float32 = 4
	characterEXPPanelGap           float32 = 4
	characterEXPPanelRadius        float32 = 5
	characterEXPLabelWidth         float32 = 76
	characterEXPLabelBarGap        float32 = 6
	characterEXPBarHeight          float32 = 16
	characterTextLineHeight        float32 = 1.2
	characterBodyPadX              float32 = 12
	characterBodyPadY              float32 = 9
	characterVitalsGap             float32 = 4
	characterBodyGap               float32 = 8
	characterStatCellW             float32 = 146
	characterPortraitSize                  = 72
	characterCompactPortraitSize           = 56
	characterPortraitRadius        float32 = 4
	characterHeaderGap             float32 = 8
	characterResourceBarH          float32 = 16
	characterBarRadius             float32 = 3
	characterBarInset              float32 = 1
	characterBarTextShadow         float32 = 1
	characterVitalLowRatio         float32 = 0.25
	characterWeightCautionPct              = 50
	characterWeightOverweightPct           = 90
	characterNameLineH             float32 = 16
	characterSpiritsCellW          float32 = 150
	characterSpiritsColor                  = color.RGBA{R: 44, G: 92, B: 168, A: 255}
	characterWindowEXPColor                = color.RGBA{R: 118, G: 160, B: 206, A: 255}
	characterWindowJobEXPColor             = color.RGBA{R: 118, G: 160, B: 206, A: 255}
	characterHPBarColor                    = color.RGBA{R: 16, G: 239, B: 33, A: 255}
	characterSPBarColor                    = color.RGBA{R: 24, G: 99, B: 222, A: 255}
	characterAPBarColor                    = color.RGBA{R: 118, G: 160, B: 206, A: 255}
	characterWeightCautionColor            = color.RGBA{R: 255, G: 140, B: 26, A: 255}
	characterWeightOverweightColor         = color.RGBA{R: 204, G: 48, B: 48, A: 255}
	characterBarTrackColor                 = color.RGBA{R: 236, G: 244, B: 252, A: 255}
	characterBarTextColor                  = color.RGBA{R: 38, G: 48, B: 58, A: 255}
	characterBarTextShadowColor            = color.RGBA{R: 255, G: 255, B: 255, A: 200}
)

func init() {
	s := rotheme.Section("character", "player character window")
	s.Int("width", &characterWindowWidth, 180, 960, "character window width")
	s.Float("exp_panel_padding_x", &characterEXPPanelPaddingX, 0, 24, "exp panel horizontal padding")
	s.Float("exp_panel_padding_y", &characterEXPPanelPaddingY, 0, 24, "exp panel vertical padding")
	s.Float("exp_panel_gap", &characterEXPPanelGap, 0, 16, "gap between base and job exp rows")
	s.Float("exp_panel_radius", &characterEXPPanelRadius, 0, 20, "exp panel corner radius")
	s.Float("exp_label_width", &characterEXPLabelWidth, 32, 240, "exp row label width")
	s.Float("exp_label_gap", &characterEXPLabelBarGap, 0, 24, "gap between the exp label and bar")
	s.Float("exp_bar_height", &characterEXPBarHeight, 2, 32, "exp bar height")
	s.Float("text_line_height", &characterTextLineHeight, 1, 3, "character text line height scale")
	s.Float("body_padding_x", &characterBodyPadX, 0, 40, "character body horizontal padding")
	s.Float("body_padding_y", &characterBodyPadY, 0, 36, "character body vertical padding")
	s.Float("vitals_gap", &characterVitalsGap, 0, 16, "gap between the hp and sp rows")
	s.Float("body_gap", &characterBodyGap, 0, 32, "gap between character body rows")
	s.Float("stat_cell_width", &characterStatCellW, 48, 400, "hp, sp, weight and zeny cell width")
	s.Int("portrait_size", &characterPortraitSize, 32, 160, "character HUD portrait size")
	s.Int("compact_portrait_size", &characterCompactPortraitSize, 16, 160, "character HUD portrait size in the compact view")
	s.Float("portrait_radius", &characterPortraitRadius, 0, 24, "character HUD portrait corner radius")
	s.Float("header_gap", &characterHeaderGap, 0, 24, "gap between the portrait and resource column")
	s.Float("resource_bar_height", &characterResourceBarH, 8, 32, "HP, SP and AP bar height")
	s.Float("bar_radius", &characterBarRadius, 0, 16, "framed resource and exp bar corner radius")
	s.Float("bar_inset", &characterBarInset, 0, 8, "resource bar fill inset")
	s.Float("bar_text_shadow", &characterBarTextShadow, 0, 4, "resource bar label shadow offset")
	s.Float("vital_low_ratio", &characterVitalLowRatio, 0.05, 0.5, "HP and SP danger threshold")
	s.Int("weight_caution_percent", &characterWeightCautionPct, 1, 100, "weight caution band")
	s.Int("weight_overweight_percent", &characterWeightOverweightPct, 1, 100, "weight overweight band")
	s.Float("name_line_height", &characterNameLineH, 8, 40, "name line height beside the portrait")
	s.Float("spirits_cell_width", &characterSpiritsCellW, 40, 300, "soul energy and charm label width on the name line")
	s.RGBA("spirits_color", &characterSpiritsColor, "soul energy and charm label color")
	s.RGBA("exp_color", &characterWindowEXPColor, "base exp bar")
	s.RGBA("job_exp_color", &characterWindowJobEXPColor, "job exp bar")
	s.RGBA("hp_bar_color", &characterHPBarColor, "HP bar fill")
	s.RGBA("sp_bar_color", &characterSPBarColor, "SP bar fill")
	s.RGBA("ap_bar_color", &characterAPBarColor, "AP bar fill")
	s.RGBA("weight_caution_color", &characterWeightCautionColor, "weight caution text")
	s.RGBA("weight_overweight_color", &characterWeightOverweightColor, "weight overweight text")
	s.RGBA("bar_track_color", &characterBarTrackColor, "resource bar track")
	s.RGBA("bar_text_color", &characterBarTextColor, "resource bar label")
	s.RGBA("bar_text_shadow_color", &characterBarTextShadowColor, "resource bar label shadow")
	recomputeCharacterWindowMetrics()
	s.Int("height", &characterWindowHeight, 80, 480, "character window height; recomputed from the body tokens")
	s.Int("compact_height", &characterWindowCompactHeight, 40, 320, "compact character window height; recomputed from the body tokens")
	rotheme.OnLayoutApplied(recomputeCharacterWindowMetrics)
}

func characterResourceBarCount(hasAP bool) int {
	if hasAP {
		return 3
	}
	return 2
}

func characterResourceColumnHeight(hasAP bool) int {
	bars := characterResourceBarCount(hasAP)
	children := 1 + bars
	return int(characterNameLineH) + bars*int(characterResourceBarH) + int(float32(children-1)*characterVitalsGap)
}

func characterEXPPanelHeight() int {
	return int(characterEXPPanelPaddingY*2 + characterEXPBarHeight*2 + characterEXPPanelGap)
}

func characterWindowBodyHeight(compact, hasAP bool) int {
	if compact {
		bars := characterResourceBarCount(hasAP)
		children := 1 + bars
		rows := int(characterNameLineH) + bars*int(characterResourceBarH) + int(float32(children-1)*characterVitalsGap)
		if characterCompactPortraitSize > rows {
			rows = characterCompactPortraitSize
		}
		return int(characterBodyPadY*2) + rows
	}
	header := characterPortraitSize
	if col := characterResourceColumnHeight(hasAP); col > header {
		header = col
	}
	return int(characterBodyPadY*2) + header + characterEXPPanelHeight() + int(characterNameLineH) + int(characterBodyGap*2)
}

func characterWindowOuterHeight(compact, hasAP bool) int {
	return ROWindowTitleHeight + characterWindowBodyHeight(compact, hasAP)
}

func recomputeCharacterWindowMetrics() {
	characterWindowHeight = characterWindowOuterHeight(false, false)
	characterWindowCompactHeight = characterWindowOuterHeight(true, false)
}
