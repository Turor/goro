package rotheme

import (
	"image/color"
	"math"
	"testing"
)

// commonItemInfoColors are ^RRGGBB values that appear often in iteminfo text
// and were authored for the classic light window.
var commonItemInfoColors = []color.RGBA{
	hexRGB(0x000000),
	hexRGB(0x000088),
	hexRGB(0x0000FF),
	hexRGB(0x777777),
	hexRGB(0xFF0000),
	hexRGB(0x008800),
	hexRGB(0xCC5500),
	hexRGB(0x880000),
	hexRGB(0xFFFF00),
	hexRGB(0x0066CC),
}

func hexRGB(v uint32) color.RGBA {
	return color.RGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255}
}

func TestContrastRatioPublicMatchesWCAG(t *testing.T) {
	black, white := color.RGBA{A: 255}, color.RGBA{R: 255, G: 255, B: 255, A: 255}
	if got := ContrastRatio(black, white); math.Abs(got-21) > 1e-9 {
		t.Fatalf("black on white = %g, want 21", got)
	}
	if got := ContrastRatio(hexRGB(0x777777), white); math.Abs(got-4.48) > 0.01 {
		t.Fatalf("#777 on white = %g, want 4.48", got)
	}
}

func TestDescriptionTextAndItemInfoColorsMeetContrastInEveryTheme(t *testing.T) {
	resetThemes(t)
	for _, id := range BuiltinThemeIDs() {
		if _, err := SetTheme(id); err != nil {
			t.Fatalf("SetTheme(%s): %v", id, err)
		}
		bg := DescriptionBackground()
		base := DescriptionText()
		if got := ContrastRatio(base, bg); got < MinTextContrast {
			t.Errorf("theme %s: base text %v on %v contrast %.2f:1, want at least %.1f:1", id, base, bg, got, MinTextContrast)
		}
		// The base token is the theme's body text, not a contrast-shifted black.
		if token := themeTokenColor(t, "theme.text"); token != base && (token.R != base.R || token.G != base.G || token.B != base.B) {
			t.Errorf("theme %s: DescriptionText = %v, want theme.text %v", id, base, token)
		}
		for _, fg := range commonItemInfoColors {
			got := DescriptionContrastColor(fg)
			if ratio := ContrastRatio(got, bg); ratio < MinTextContrast {
				t.Errorf("theme %s: %02X%02X%02X -> %v on %v contrast %.2f:1", id, fg.R, fg.G, fg.B, got, bg, ratio)
			}
			if ContrastRatio(fg, bg) >= MinTextContrast && got != fg {
				t.Errorf("theme %s: already-readable %v was changed to %v", id, fg, got)
			}
			h0, s0, _ := rgbToHSL(fg)
			h1, s1, _ := rgbToHSL(got)
			if ContrastRatio(fg, bg) < MinTextContrast {
				// Hue is preserved. Saturation is preserved except when the
				// source is near black/white (undefined hue, s=0).
				if s0 > 0.02 && math.Abs(hueDelta(h0, h1)) > 1 {
					t.Errorf("theme %s: %v hue %g -> %v hue %g", id, fg, h0, got, h1)
				}
				if s0 > 0.02 && math.Abs(s1-s0) > 0.05 {
					t.Errorf("theme %s: %v sat %g -> %v sat %g", id, fg, s0, got, s1)
				}
			}
		}
	}
}

func TestContrastColorLeavesReadableColorsUntouched(t *testing.T) {
	white := hexRGB(0xFFFFFF)
	black := hexRGB(0x000000)
	blue := hexRGB(0x0000FF)
	if got := ContrastColor(black, white); got != black {
		t.Fatalf("black on white = %v, want unchanged", got)
	}
	if got := ContrastColor(blue, white); got != blue {
		t.Fatalf("blue on white = %v, want unchanged", got)
	}
	if got := ContrastColor(white, hexRGB(0x1c1f26)); got != white {
		t.Fatalf("white on dark = %v, want unchanged", got)
	}
}

func TestContrastColorCache(t *testing.T) {
	fg, bg := hexRGB(0x000088), hexRGB(0x1c1f26)
	first := ContrastColor(fg, bg)
	second := ContrastColor(fg, bg)
	if first != second {
		t.Fatalf("cached result changed: %v vs %v", first, second)
	}
	found := false
	contrastCache.Range(func(key, value any) bool {
		k := key.(contrastCacheKey)
		if k.fgR == fg.R && k.fgG == fg.G && k.fgB == fg.B && k.bgR == bg.R && k.bgG == bg.G && k.bgB == bg.B {
			found = true
			if value.(color.RGBA) != first && value.(color.RGBA).R != first.R {
				t.Errorf("cache stored %v, got %v", value, first)
			}
		}
		return true
	})
	if !found {
		t.Fatal("expected cache entry for #000088 on dark grey")
	}
}

func hueDelta(a, b float64) float64 {
	d := math.Mod(a-b+540, 360) - 180
	return d
}

func TestOverlayColorsMeetContrastInEveryTheme(t *testing.T) {
	resetThemes(t)
	for _, id := range BuiltinThemeIDs() {
		if _, err := SetTheme(id); err != nil {
			t.Fatalf("SetTheme(%s): %v", id, err)
		}
		fg, bg := OverlayText(), DescriptionBackground()
		outline := OverlayOutline()
		if got := ContrastRatio(fg, bg); got < MinTextContrast {
			t.Errorf("theme %s: overlay text %v on window %v contrast %.2f:1, want at least %.1f:1", id, fg, bg, got, MinTextContrast)
		}
		if got := ContrastRatio(fg, outline); got < MinTextContrast {
			t.Errorf("theme %s: overlay text %v on outline %v contrast %.2f:1, want at least %.1f:1", id, fg, outline, got, MinTextContrast)
		}
		textIsLight := RelLuminance(fg) >= RelLuminance(bg)
		outlineIsDark := RelLuminance(outline) < 0.2
		if textIsLight != outlineIsDark {
			t.Errorf("theme %s: expected an inverse outline (text light=%v, outline dark=%v, text=%v outline=%v)", id, textIsLight, outlineIsDark, fg, outline)
		}
		// OverlayText follows the theme body text when that already contrasts.
		base := DescriptionText()
		if ContrastRatio(base, bg) >= MinTextContrast && (fg.R != base.R || fg.G != base.G || fg.B != base.B) {
			t.Errorf("theme %s: OverlayText = %v, want the already-readable body text %v", id, fg, base)
		}
	}
}
