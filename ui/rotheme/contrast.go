package rotheme

import (
	"image/color"
	"math"
	"sync"

	"github.com/gogpu/ui/widget"
)

// MinTextContrast is the WCAG 2 AA contrast ratio for normal text (4.5:1).
const MinTextContrast = 4.5 // theme:ok WCAG AA contrast ratio, not a UI size

type contrastCacheKey struct {
	fgR, fgG, fgB uint8
	bgR, bgG, bgB uint8
}

var contrastCache sync.Map // contrastCacheKey -> color.RGBA

// ContrastRatio is the WCAG 2 contrast ratio of two colors. Alpha is ignored
// and both colors are treated as opaque.
func ContrastRatio(a, b color.RGBA) float64 {
	la, lb := RelLuminance(a), RelLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05) // theme:ok WCAG contrast offsets
}

// RelLuminance is the WCAG 2 relative luminance of an opaque color.
func RelLuminance(c color.RGBA) float64 {
	return 0.2126*srgbLinear(c.R) + 0.7152*srgbLinear(c.G) + 0.0722*srgbLinear(c.B)
}

func srgbLinear(v uint8) float64 {
	s := float64(v) / 255
	if s <= 0.04045 {
		return s / 12.92
	}
	return math.Pow((s+0.055)/1.055, 2.4) // theme:ok WCAG sRGB linearization
}

// ContrastColor returns fg unchanged when it already meets MinTextContrast
// against bg. Otherwise it keeps fg's hue and saturation and shifts only
// its lightness until the ratio is at least MinTextContrast, or as close as
// a single lightness can get. Results are cached by the opaque RGB pair.
func ContrastColor(fg, bg color.RGBA) color.RGBA {
	origA := fg.A
	if origA == 0 {
		origA = 255
	}
	fg.A, bg.A = 255, 255
	if ContrastRatio(fg, bg) >= MinTextContrast {
		fg.A = origA
		return fg
	}
	key := contrastCacheKey{fg.R, fg.G, fg.B, bg.R, bg.G, bg.B}
	if cached, ok := contrastCache.Load(key); ok {
		out := cached.(color.RGBA)
		out.A = origA
		return out
	}
	out := shiftLightnessForContrast(fg, bg)
	out.A = 255
	contrastCache.Store(key, out)
	out.A = origA
	return out
}

// DescriptionBackground is the surface item descriptions are drawn on:
// the window body, which follows the theme's background token. Alpha is
// treated as opaque for contrast.
func DescriptionBackground() color.RGBA {
	c := widgetToRGBA(Default.Colors.WindowBody)
	c.A = 255
	return c
}

// DescriptionText is the theme's high-contrast body text token.
func DescriptionText() color.RGBA {
	c := widgetToRGBA(Default.Colors.Text)
	if c.A == 0 {
		c.A = 255
	}
	return c
}

// DescriptionContrastColor adjusts an iteminfo ^RRGGBB colour so it stays
// readable on DescriptionBackground. Colours that already meet the ratio
// are left untouched.
func DescriptionContrastColor(fg color.RGBA) color.RGBA {
	return ContrastColor(fg, DescriptionBackground())
}

// OverlayText is the fill colour for small numeric overlays drawn on icons
// (hotbar amounts, skill levels, inventory stack counts, cooldown labels).
// It starts from the theme body text and is shifted, if needed, to meet
// MinTextContrast against the window body. Light themes therefore get a
// dark numeral and dark themes get a light one.
func OverlayText() color.RGBA {
	c := ContrastColor(DescriptionText(), DescriptionBackground())
	c.A = 255
	return c
}

// OverlayOutline is a 1px stroke behind OverlayText so the numeral stays
// readable over any icon art. A light fill gets a dark outline; a dark
// fill gets a light outline. The pair always meets MinTextContrast.
func OverlayOutline() color.RGBA {
	fg := OverlayText()
	if RelLuminance(fg) >= RelLuminance(DescriptionBackground()) {
		return color.RGBA{A: 255} // theme:ok opaque black outline behind light numerals
	}
	return color.RGBA{R: 255, G: 255, B: 255, A: 255} // theme:ok opaque white outline behind dark numerals
}

// OverlayTextColor is OverlayText as a widget colour.
func OverlayTextColor() widget.Color { return fromRGBA(OverlayText()) }

// OverlayOutlineColor is OverlayOutline as a widget colour.
func OverlayOutlineColor() widget.Color { return fromRGBA(OverlayOutline()) }

// BuiltinThemeIDs lists the embedded themes in menu order.
func BuiltinThemeIDs() []string {
	out := make([]string, len(builtinThemes))
	copy(out, builtinThemes)
	return out
}

func widgetToRGBA(c widget.Color) color.RGBA {
	r, g, b, a := c.RGBA8()
	return color.RGBA{R: r, G: g, B: b, A: a} // theme:ok widget channel conversion
}

func shiftLightnessForContrast(fg, bg color.RGBA) color.RGBA {
	h, s, l := rgbToHSL(fg)
	score := func(lightness float64) (color.RGBA, float64) {
		c := hslToRGB(h, s, clampUnit(lightness))
		c.A = 255
		return c, ContrastRatio(c, bg)
	}

	best, bestRatio := fg, ContrastRatio(fg, bg)
	bestDelta := 2.0
	bestPass := false

	consider := func(c color.RGBA, ratio, delta float64, pass bool) {
		if pass && !bestPass {
			best, bestRatio, bestDelta, bestPass = c, ratio, delta, true
			return
		}
		if pass == bestPass && (delta < bestDelta-1e-9 || (math.Abs(delta-bestDelta) <= 1e-9 && ratio > bestRatio)) { // theme:ok float compare epsilon
			best, bestRatio, bestDelta, bestPass = c, ratio, delta, pass
		}
	}

	if dark, darkR := score(0); darkR >= MinTextContrast {
		lo, hi := 0.0, l
		found, foundR := dark, darkR
		for range 24 {
			mid := (lo + hi) / 2
			c, r := score(mid)
			if r >= MinTextContrast {
				lo = mid
				found, foundR = c, r
			} else {
				hi = mid
			}
		}
		consider(found, foundR, math.Abs(lo-l), true)
	} else {
		consider(dark, darkR, l, false)
	}

	if light, lightR := score(1); lightR >= MinTextContrast {
		lo, hi := l, 1.0
		found, foundR := light, lightR
		for range 24 {
			mid := (lo + hi) / 2
			c, r := score(mid)
			if r >= MinTextContrast {
				hi = mid
				found, foundR = c, r
			} else {
				lo = mid
			}
		}
		consider(found, foundR, math.Abs(hi-l), true)
	} else {
		consider(light, lightR, 1-l, false)
	}

	return best
}
