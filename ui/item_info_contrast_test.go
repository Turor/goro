package ui

import (
	"image/color"
	"testing"

	"github.com/kivutar/goro/ui/rotheme"
)

func TestItemInfoDescriptionColorsFollowTheme(t *testing.T) {
	t.Cleanup(func() {
		if _, err := rotheme.SetTheme(rotheme.DefaultThemeID); err != nil {
			t.Errorf("restore default theme: %v", err)
		}
	})
	for _, id := range rotheme.BuiltinThemeIDs() {
		if _, err := rotheme.SetTheme(id); err != nil {
			t.Fatalf("SetTheme(%s): %v", id, err)
		}
		line := parseItemInfoTextLine("plain ^000088blue^000000 done")
		if len(line.Runs) != 3 {
			t.Fatalf("theme %s: runs = %d, want 3 (%+v)", id, len(line.Runs), line.Runs)
		}
		if line.Runs[0].Text != "plain " || line.Runs[0].Color != (color.RGBA{}) {
			t.Fatalf("theme %s: base run = %+v, want plain text with default colour", id, line.Runs[0])
		}
		if line.Runs[1].Text != "blue" || line.Runs[1].Color != (color.RGBA{B: 0x88, A: 255}) {
			t.Fatalf("theme %s: blue run = %+v", id, line.Runs[1])
		}
		if line.Runs[2].Text != " done" || line.Runs[2].Color != (color.RGBA{A: 255}) {
			t.Fatalf("theme %s: reset run = %+v", id, line.Runs[2])
		}

		bg := rotheme.DescriptionBackground()
		base := itemInfoWidgetColor(color.RGBA{})
		baseRGBA := color.RGBA{R: uint8(base.R*255 + 0.5), G: uint8(base.G*255 + 0.5), B: uint8(base.B*255 + 0.5), A: 255}
		wantBase := rotheme.DescriptionText()
		if abs8(baseRGBA.R, wantBase.R) > 1 || abs8(baseRGBA.G, wantBase.G) > 1 || abs8(baseRGBA.B, wantBase.B) > 1 {
			t.Errorf("theme %s: base widget color %v, want theme text %v", id, baseRGBA, wantBase)
		}
		if rotheme.ContrastRatio(baseRGBA, bg) < rotheme.MinTextContrast {
			t.Errorf("theme %s: base text contrast %.2f:1", id, rotheme.ContrastRatio(baseRGBA, bg))
		}

		blue := itemInfoWidgetColor(line.Runs[1].Color)
		blueRGBA := color.RGBA{R: uint8(blue.R*255 + 0.5), G: uint8(blue.G*255 + 0.5), B: uint8(blue.B*255 + 0.5), A: 255}
		if rotheme.ContrastRatio(blueRGBA, bg) < rotheme.MinTextContrast {
			t.Errorf("theme %s: #000088 contrast %.2f:1 (color %v on %v)", id, rotheme.ContrastRatio(blueRGBA, bg), blueRGBA, bg)
		}
		black := itemInfoWidgetColor(line.Runs[2].Color)
		blackRGBA := color.RGBA{R: uint8(black.R*255 + 0.5), G: uint8(black.G*255 + 0.5), B: uint8(black.B*255 + 0.5), A: 255}
		if rotheme.ContrastRatio(blackRGBA, bg) < rotheme.MinTextContrast {
			t.Errorf("theme %s: #000000 contrast %.2f:1 (color %v on %v)", id, rotheme.ContrastRatio(blackRGBA, bg), blackRGBA, bg)
		}
	}
}

func abs8(a, b uint8) int {
	d := int(a) - int(b)
	if d < 0 {
		return -d
	}
	return d
}
