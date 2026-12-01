package ui

import (
	"image/color"
	"testing"

	"github.com/kivutar/goro/ui/rotheme"
)

func TestSlotOverlayOffsetsAreAOnePixelRing(t *testing.T) {
	if slotOverlayOutline != 1 {
		t.Fatalf("overlay outline width = %v, want 1px", slotOverlayOutline)
	}
	offs := slotOverlayOffsets()
	if len(offs) != 8 {
		t.Fatalf("outline has %d passes, want 8", len(offs))
	}
	seen := map[[2]float32]bool{}
	for _, off := range offs {
		if off[0] == 0 && off[1] == 0 {
			t.Fatal("outline includes a zero offset that would hide the fill")
		}
		if seen[off] {
			t.Fatalf("duplicate outline offset %v", off)
		}
		seen[off] = true
	}
}

func TestSlotOverlayFontIsSlightlyLargerThanBodyText(t *testing.T) {
	if slotOverlayFont < 12 {
		t.Fatalf("overlay font = %v, want at least 12px at a 34px slot", slotOverlayFont)
	}
	if slotOverlayFontFor(float32(shortcutSlot)) != slotOverlayFont {
		t.Fatalf("font at token slot size = %v, want %v", slotOverlayFontFor(float32(shortcutSlot)), slotOverlayFont)
	}
	if got := slotOverlayFontFor(float32(shortcutSlot) * 2); got != slotOverlayFont*2 {
		t.Fatalf("font at 2x slot = %v, want %v", got, slotOverlayFont*2)
	}
	if got := slotOverlayFontFor(1); got != slotOverlayMinFont {
		t.Fatalf("font at a tiny cell = %v, want the minimum %v", got, slotOverlayMinFont)
	}
}

func TestSlotOverlayColorsContrastInEveryTheme(t *testing.T) {
	if _, err := rotheme.SetTheme(rotheme.DefaultThemeID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := rotheme.SetTheme(rotheme.DefaultThemeID); err != nil {
			t.Errorf("restore default theme: %v", err)
		}
	})
	for _, id := range rotheme.BuiltinThemeIDs() {
		if _, err := rotheme.SetTheme(id); err != nil {
			t.Fatalf("SetTheme(%s): %v", id, err)
		}
		fg, bg := rotheme.OverlayText(), rotheme.DescriptionBackground()
		outline := rotheme.OverlayOutline()
		if got := rotheme.ContrastRatio(fg, bg); got < rotheme.MinTextContrast {
			t.Errorf("theme %s: overlay text %v on window %v contrast %.2f:1, want at least %.1f:1", id, fg, bg, got, rotheme.MinTextContrast)
		}
		if got := rotheme.ContrastRatio(fg, outline); got < rotheme.MinTextContrast {
			t.Errorf("theme %s: overlay text %v on outline %v contrast %.2f:1, want at least %.1f:1", id, fg, outline, got, rotheme.MinTextContrast)
		}
		textIsLight := rotheme.RelLuminance(fg) >= rotheme.RelLuminance(bg)
		outlineIsDark := rotheme.RelLuminance(outline) < 0.2
		if textIsLight != outlineIsDark {
			t.Errorf("theme %s: expected an inverse outline (text light=%v, outline dark=%v, text=%v outline=%v)", id, textIsLight, outlineIsDark, fg, outline)
		}
		if outline != (color.RGBA{A: 255}) && outline != (color.RGBA{R: 255, G: 255, B: 255, A: 255}) {
			t.Errorf("theme %s: outline %v is not opaque black or white", id, outline)
		}
	}
}

func TestSlotOverlayFillDiffersFromOutline(t *testing.T) {
	// Kept under the original name so existing tests keep covering the
	// outline; colours now come from the contrast helper, not the static
	// hotbar tokens (those followed @background and vanished on dark themes).
	if len(slotOverlayOffsets()) == 0 {
		t.Fatal("skill level text has no outline")
	}
	if rotheme.OverlayText() == rotheme.OverlayOutline() {
		t.Fatal("overlay fill and outline are the same colour")
	}
}
