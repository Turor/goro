package ui

import (
	"image/color"

	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/ui/rotheme"
)

// Visual-novel NPC dialog geometry and colours (opinionated UI only).
var (
	vnBandMargin                 = 16
	vnBandMinWidth               = 320
	vnBandHeightMin              = 150
	vnBandHeightMax              = 240
	vnBandHeightRatio    float32 = 0.28
	vnFrameGap                   = 8
	vnFrameBorder                = 2
	vnFramePad                   = 4
	vnMinWindowWidth             = 320
	vnCharsPerSecond     float32 = 40
	vnChoicesPerRow              = 5
	vnReservedOptionRows         = 2
	vnButtonHeight               = 28
	vnInputHeight                = 26
	vnFooterGap                  = 5
	vnNamePlateHeight            = 20
	vnTextPad                    = 12
	vnTextLineH                  = 16
	vnTextLineGap                = 2
	// World directions passed into HumanoidBillboard / BillboardForState.
	// Those helpers run DirectionForCamera with yaw 0 (render = 4-world), so
	// 5 and 3 produce ACT slots 7 (SE) and 1 (SW): camera-facing three-quarter
	// views toward the opposite portrait. Passing 7 and 1 here showed the
	// characters' backs (slots 5 and 3).
	vnFacingRight           = 5
	vnFacingLeft            = 3
	vnBandColor             = color.RGBA{R: 236, G: 244, B: 252, A: 255}
	vnFrameFill             = color.RGBA{R: 214, G: 226, B: 238, A: 255}
	vnFrameBorderColor      = WindowBorderColor
	vnFrameAccent           = color.RGBA{R: 118, G: 160, B: 206, A: 255}
	vnSpeakerHighlight      = color.RGBA{R: 118, G: 160, B: 206, A: 255}
	vnSpeakerHighlightWidth = 3
	// Portrait frame backdrops, drawn from the theme (docs/vn-backdrops.md).
	vnBackdropEnabled                = 1
	vnBackdropOverlay        float32 = 0.35
	vnBackdropVignette       float32 = 0.25
	vnBackdropGradientTop            = color.RGBA{R: 236, G: 244, B: 252, A: 255}
	vnBackdropGradientBottom         = color.RGBA{R: 192, G: 219, B: 245, A: 255}
	vnBackdropPattern                = vnBackdropPatternLattice
	vnBackdropPatternColor           = color.RGBA{R: 118, G: 160, B: 206, A: 255}
	vnBackdropPatternAlpha   float32 = 0.22
	vnBackdropPatternScale           = 14
	// vnBackdropFallbackLegacy and vnBackdropFallbackDarkLegacy swallow the
	// retired backdrop_fallback_light / backdrop_fallback_dark keys so existing
	// ui-layout.ini files still load. The gradient now uses backdrop_gradient_*.
	vnBackdropFallbackLightLegacy float32 = 0.1
	vnBackdropFallbackDarkLegacy  float32 = 0.22
	// vnPortraitDimLegacy swallows the retired portrait_dim key so existing
	// ui-layout.ini files still load. Portraits are always drawn fully opaque.
	vnPortraitDimLegacy float32 = 0.45
	vnChoiceFill                = color.RGBA{R: 255, G: 255, B: 255, A: 255}
	vnChoiceFocusFill           = color.RGBA{R: 214, G: 230, B: 246, A: 255}
	vnHighlightColor            = color.RGBA{R: 198, G: 150, B: 32, A: 255}
	vnNamePlateColor            = TitleTextColor
	vnInputBg                   = widget.RGBA8(255, 255, 255, 255)
	vnInputBorder               = widget.RGBA8(193, 198, 194, 255)
	vnInputRadius       float32 = 5
	vnInputBorderW      float32 = 1
)

func init() {
	s := rotheme.Section("vn_dialog", "visual-novel NPC dialog band (opinionated UI)")
	s.Int("band_margin", &vnBandMargin, 0, 64, "gap between the dialog band and the bottom screen edge (the band spans the middle three fifths of the width)")
	s.Int("band_min_width", &vnBandMinWidth, 160, 1600, "minimum dialog band width")
	s.Int("band_height_min", &vnBandHeightMin, 80, 600, "minimum dialog band height")
	s.Int("band_height_max", &vnBandHeightMax, 80, 800, "maximum dialog band height")
	s.Float("band_height_ratio", &vnBandHeightRatio, 0.1, 0.6, "dialog band height as a fraction of the screen")
	s.Int("frame_gap", &vnFrameGap, 0, 32, "gap between a portrait frame and the text window")
	s.Int("frame_border", &vnFrameBorder, 0, 12, "portrait frame border width")
	s.Int("frame_padding", &vnFramePad, 0, 16, "space inside a portrait frame around the art")
	s.Int("min_window_width", &vnMinWindowWidth, 160, 800, "text window shrinks portraits before going narrower than this")
	s.Float("chars_per_second", &vnCharsPerSecond, 1, 200, "typewriter reveal speed")
	s.Float("portrait_dim", &vnPortraitDimLegacy, 0, 1, "retired: portraits are always fully opaque")
	s.Int("choices_per_row", &vnChoicesPerRow, 1, 12, "menu options per row before wrapping")
	s.Int("reserved_option_rows", &vnReservedOptionRows, 1, 6, "option rows the band always reserves")
	s.Int("button_height", &vnButtonHeight, 16, 64, "Next, Close, and choice button height")
	s.Int("input_height", &vnInputHeight, 16, 64, "inline number or text input height")
	s.Int("footer_gap", &vnFooterGap, 0, 24, "gap between footer rows and choice buttons")
	s.Int("name_plate_height", &vnNamePlateHeight, 10, 48, "speaker name plate height")
	s.Int("text_padding", &vnTextPad, 0, 32, "text area padding")
	s.Int("text_line_height", &vnTextLineH, 10, 40, "dialog text line height")
	s.Int("text_line_gap", &vnTextLineGap, 0, 16, "gap between dialog text lines")
	s.Int("facing_right", &vnFacingRight, 0, 7, "player world direction; camera-yaw 0 maps to ACT 7 (SE, face camera and slightly right)")
	s.Int("facing_left", &vnFacingLeft, 0, 7, "NPC world direction; camera-yaw 0 maps to ACT 1 (SW, face camera and slightly left)")
	s.RGBA("band_color", &vnBandColor, "dialog band background")
	s.RGBA("frame_fill", &vnFrameFill, "portrait frame fill")
	s.RGBA("frame_border_color", &vnFrameBorderColor, "portrait frame border")
	s.RGBA("frame_accent", &vnFrameAccent, "focused choice ring")
	s.RGBA("speaker_highlight_color", &vnSpeakerHighlight, "highlight drawn around the speaking character's portrait frame")
	s.Int("speaker_highlight_width", &vnSpeakerHighlightWidth, 0, 12, "width of the highlight around the speaking character's portrait frame (0 disables it)")
	s.Int("backdrop_enabled", &vnBackdropEnabled, 0, 1, "1 draws a themed backdrop (gradient plus pattern, drawn from the theme colours) behind each portrait; 0 keeps the flat frame_fill")
	s.RGBA("backdrop_gradient_top", &vnBackdropGradientTop, "backdrop gradient colour at the top of each portrait frame")
	s.RGBA("backdrop_gradient_bottom", &vnBackdropGradientBottom, "backdrop gradient colour at the bottom of each portrait frame")
	s.String("backdrop_pattern", &vnBackdropPattern, 16, false, "repeating backdrop pattern: none, lines (diagonal), dots or lattice (diamonds); anything else draws none")
	s.RGBA("backdrop_pattern_color", &vnBackdropPatternColor, "colour of the backdrop pattern")
	s.Float("backdrop_pattern_alpha", &vnBackdropPatternAlpha, 0, 1, "strength of the backdrop pattern over the gradient (0 hides it)")
	s.Int("backdrop_pattern_scale", &vnBackdropPatternScale, 4, 96, "size in pixels of one repeat of the backdrop pattern")
	s.Float("backdrop_overlay", &vnBackdropOverlay, 0, 1, "strength of the gradient that darkens the lower part of each backdrop so the sprite stands out")
	s.Float("backdrop_vignette", &vnBackdropVignette, 0, 1, "strength of the edge darkening on each backdrop")
	s.Float("backdrop_fallback_light", &vnBackdropFallbackLightLegacy, 0, 1, "retired: the backdrop gradient uses backdrop_gradient_top and backdrop_gradient_bottom")
	s.Float("backdrop_fallback_dark", &vnBackdropFallbackDarkLegacy, 0, 1, "retired: the backdrop gradient uses backdrop_gradient_top and backdrop_gradient_bottom")
	s.RGBA("choice_fill", &vnChoiceFill, "choice button background")
	s.RGBA("choice_focus_fill", &vnChoiceFocusFill, "focused choice button background")
	s.RGBA("highlight_color", &vnHighlightColor, "colour of the ^000001 highlight token")
	s.RGBA("name_plate_color", &vnNamePlateColor, "speaker name colour")
	s.Color("input_background", &vnInputBg, "inline input background")
	s.Color("input_border", &vnInputBorder, "inline input border")
	s.Float("input_radius", &vnInputRadius, 0, 24, "inline input corner radius")
	s.Float("input_border_width", &vnInputBorderW, 0, 8, "inline input border width")
}

// vnSpeakerHighlightRoom is the space reserved outside each portrait frame for
// the speaker highlight.
func vnSpeakerHighlightRoom() float32 {
	if vnSpeakerHighlightWidth < 0 {
		return 0
	}
	return float32(vnSpeakerHighlightWidth)
}

// VNPortraitFacing returns the world directions the visual-novel band passes
// into HumanoidBillboard and BillboardForState (camera yaw 0). Those helpers
// remap 5 and 3 to ACT slots 7 (SE) and 1 (SW).
func VNPortraitFacing() (playerWorldDir, npcWorldDir int) {
	return vnFacingRight, vnFacingLeft
}
