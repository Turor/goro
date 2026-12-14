package ui

import (
	"image"
	"image/color"
	"math"
	"strings"
	"testing"

	"github.com/kivutar/goro/ui/rotheme"
)

func TestVNBackdropPatternKind(t *testing.T) {
	for in, want := range map[string]string{
		"lines": "lines", " Dots ": "dots", "LATTICE": "lattice", "none": "none",
		"": "none", "stripes": "none",
	} {
		if got := vnBackdropPatternKind(in); got != want {
			t.Errorf("vnBackdropPatternKind(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestVNBackdropPatternCoverage(t *testing.T) {
	const scale = 16
	covered := func(kind string) (n, total int) {
		for y := 0; y < scale*4; y++ {
			for x := 0; x < scale*4; x++ {
				total++
				c := vnBackdropPatternCoverage(kind, x, y, scale)
				if c < 0 || c > 1 {
					t.Fatalf("%s coverage %v out of range at %d,%d", kind, c, x, y)
				}
				if c > 0 {
					n++
				}
			}
		}
		return n, total
	}
	if n, _ := covered(vnBackdropPatternNone); n != 0 {
		t.Fatalf("none covers %d pixels", n)
	}
	lines, total := covered(vnBackdropPatternLines)
	lattice, _ := covered(vnBackdropPatternLattice)
	dots, _ := covered(vnBackdropPatternDots)
	for name, n := range map[string]int{"lines": lines, "lattice": lattice, "dots": dots} {
		if n == 0 || n > total/2 {
			t.Errorf("%s covers %d of %d pixels, want a sparse pattern", name, n, total)
		}
	}
	if lattice <= lines {
		t.Errorf("lattice (%d) should cover more than lines (%d)", lattice, lines)
	}
	// The pattern repeats every cell in both directions (dots every two rows).
	for _, kind := range []string{vnBackdropPatternLines, vnBackdropPatternLattice, vnBackdropPatternDots} {
		for y := 0; y < scale; y++ {
			for x := 0; x < scale; x++ {
				a := vnBackdropPatternCoverage(kind, x+scale, y+scale*2, scale)
				b := vnBackdropPatternCoverage(kind, x, y, scale)
				if math.Abs(float64(a-b)) > 1e-4 {
					t.Fatalf("%s does not repeat at %d,%d: %v vs %v", kind, x, y, a, b)
				}
			}
		}
	}
	// A dot is solid at its centre and empty between dots.
	if c := vnBackdropPatternCoverage(vnBackdropPatternDots, scale/2, scale/2, scale); c < 0.99 {
		t.Errorf("dot centre coverage %v", c)
	}
	if c := vnBackdropPatternCoverage(vnBackdropPatternDots, 0, 0, scale); c != 0 {
		t.Errorf("between dots coverage %v", c)
	}
	if c := vnBackdropPatternCoverage(vnBackdropPatternLines, 0, 0, 0); c != 0 {
		t.Errorf("scale 0 coverage %v", c)
	}
}

// vnRestoreTheme puts the default theme back when the test ends, so a theme
// switched here does not leak into other tests.
func vnRestoreTheme(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		if _, err := rotheme.SetTheme(rotheme.DefaultThemeID); err != nil {
			t.Error(err)
		}
		rotheme.ResetLayout()
		vnBackdropReset()
	})
}

func vnTestStyle() vnBackdropStyle {
	return vnBackdropStyle{
		Top:          color.RGBA{R: 240, G: 240, B: 240, A: 255},
		Bottom:       color.RGBA{R: 200, G: 200, B: 200, A: 255},
		Pattern:      vnBackdropPatternLattice,
		PatternColor: color.RGBA{R: 255, A: 255},
		PatternAlpha: 0.5,
		PatternScale: 12,
	}
}

func TestVNBackdropComposeGradientPatternAndOpaque(t *testing.T) {
	style := vnTestStyle()
	img := vnBackdropCompose(120, 90, style)
	if img.Bounds() != image.Rect(0, 0, 120, 90) {
		t.Fatalf("bounds %v", img.Bounds())
	}
	plain := style
	plain.Pattern = vnBackdropPatternNone
	flat := vnBackdropCompose(120, 90, plain)
	if flat.RGBAAt(0, 0) != style.Top || flat.RGBAAt(5, 89) != style.Bottom {
		t.Fatalf("gradient ends %v %v, want %v %v", flat.RGBAAt(0, 0), flat.RGBAAt(5, 89), style.Top, style.Bottom)
	}
	if mid := flat.RGBAAt(5, 45); mid.R <= style.Bottom.R || mid.R >= style.Top.R {
		t.Fatalf("gradient middle %v is not between the ends", mid)
	}
	differs, redder := 0, 0
	for y := 0; y < 90; y++ {
		for x := 0; x < 120; x++ {
			c, f := img.RGBAAt(x, y), flat.RGBAAt(x, y)
			if c.A != 255 {
				t.Fatalf("not opaque at %d,%d: %v", x, y, c)
			}
			if c != f {
				differs++
				if c.R > f.R && c.G < f.G {
					redder++
				}
			}
		}
	}
	if differs == 0 || redder != differs {
		t.Fatalf("pattern changed %d pixels, %d toward the pattern colour", differs, redder)
	}
	// Alpha 0, or a fully transparent pattern colour, leaves the gradient.
	for _, mod := range []func(*vnBackdropStyle){
		func(s *vnBackdropStyle) { s.PatternAlpha = 0 },
		func(s *vnBackdropStyle) { s.PatternColor.A = 0 },
	} {
		s := style
		mod(&s)
		got := vnBackdropCompose(120, 90, s)
		for i := range got.Pix {
			if got.Pix[i] != flat.Pix[i] {
				t.Fatal("hidden pattern still drew")
			}
		}
	}
}

func TestVNBackdropShadeDarkensBottomAndEdges(t *testing.T) {
	style := vnTestStyle()
	style.Pattern = vnBackdropPatternNone
	lum := func(c color.RGBA) int { return int(c.R) + int(c.G) + int(c.B) }
	style.Overlay, style.Vignette = 0, 0
	plain := vnBackdropCompose(80, 80, style)

	style.Overlay = 0.4
	overlay := vnBackdropCompose(80, 80, style)
	if lum(overlay.RGBAAt(40, 79)) >= lum(plain.RGBAAt(40, 79)) {
		t.Fatal("overlay did not darken the bottom")
	}
	if overlay.RGBAAt(40, 0) != plain.RGBAAt(40, 0) {
		t.Fatal("overlay darkened the top")
	}

	style.Overlay, style.Vignette = 0, 0.4
	vignette := vnBackdropCompose(80, 80, style)
	if lum(vignette.RGBAAt(0, 0)) >= lum(plain.RGBAAt(0, 0)) {
		t.Fatal("vignette did not darken the corner")
	}
	if c, p := vignette.RGBAAt(40, 40), plain.RGBAAt(40, 40); lum(p)-lum(c) > 6 {
		t.Fatalf("vignette darkened the centre: %v -> %v", p, c)
	}
}

func TestVNBackdropFrameImageIsCachedPerThemeAndSize(t *testing.T) {
	vnRestoreTheme(t)
	vnBackdropReset()
	if vnBackdropFrameImage(0, 10) != nil || vnBackdropFrameImage(10, -1) != nil {
		t.Fatal("empty frame produced an image")
	}
	a := vnBackdropFrameImage(96, 96)
	if a == nil || vnBackdropFrameImage(96, 96) != a {
		t.Fatal("same size and theme must reuse the generated image")
	}
	if vnBackdropFrameImage(100, 96) == a {
		t.Fatal("a different size reused the image")
	}
	if _, err := rotheme.SetTheme("dark"); err != nil {
		t.Fatal(err)
	}
	dark := vnBackdropFrameImage(96, 96)
	if dark == a {
		t.Fatal("a theme change reused the image")
	}
	if _, err := rotheme.SetTheme(rotheme.DefaultThemeID); err != nil {
		t.Fatal(err)
	}
	if vnBackdropFrameImage(96, 96) != a {
		t.Fatal("switching back to the first theme regenerated its image")
	}
	// The cache stays bounded.
	for w := 20; w < 20+vnBackdropCacheLimit*2; w++ {
		vnBackdropFrameImage(w, 20)
	}
	vnBackdropCache.Lock()
	n := len(vnBackdropCache.images)
	vnBackdropCache.Unlock()
	if n > vnBackdropCacheLimit {
		t.Fatalf("cache holds %d images, limit %d", n, vnBackdropCacheLimit)
	}
}

func vnRelLuminance(c color.RGBA) float64 {
	lin := func(v uint8) float64 {
		f := float64(v) / 255
		if f <= 0.03928 {
			return f / 12.92
		}
		return math.Pow((f+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
}

// Every bundled theme, light and dark, gets a backdrop whose pattern can be
// seen but stays subtle, and whose sprite area is not blown out.
func TestVNBackdropEveryBundledThemeLooksRight(t *testing.T) {
	vnRestoreTheme(t)
	themes := 0
	for _, info := range rotheme.ListThemes() {
		if !info.Builtin {
			continue
		}
		themes++
		if _, err := rotheme.SetTheme(info.ID); err != nil {
			t.Fatal(err)
		}
		style := vnBackdropCurrentStyle()
		if style.Pattern == vnBackdropPatternNone || style.PatternScale < 4 {
			t.Fatalf("%s: default backdrop has no pattern: %+v", info.ID, style)
		}
		plain := style
		plain.Pattern = vnBackdropPatternNone
		img := vnBackdropCompose(160, 160, style)
		flat := vnBackdropCompose(160, 160, plain)
		maxDelta, touched := 0.0, 0
		for y := 0; y < 160; y++ {
			for x := 0; x < 160; x++ {
				if img.RGBAAt(x, y) == flat.RGBAAt(x, y) {
					continue
				}
				touched++
				d := math.Abs(vnRelLuminance(img.RGBAAt(x, y)) - vnRelLuminance(flat.RGBAAt(x, y)))
				maxDelta = math.Max(maxDelta, d)
			}
		}
		// Contrast of a pattern pixel against the gradient under it, as a
		// ratio of relative luminances: seen (>= 1.08) but subtle (<= 1.6).
		maxRatio := 0.0
		for y := 0; y < 160; y++ {
			for x := 0; x < 160; x++ {
				a, b := vnRelLuminance(img.RGBAAt(x, y))+0.05, vnRelLuminance(flat.RGBAAt(x, y))+0.05
				r := math.Max(a, b) / math.Min(a, b)
				if r > 1.0001 {
					maxRatio = math.Max(maxRatio, r)
				}
			}
		}
		if touched == 0 || maxRatio < 1.08 || maxRatio > 1.6 {
			t.Errorf("%s: pattern contrast ratio max %.3f (touched %d, max luminance delta %.3f), want between 1.08 and 1.6", info.ID, maxRatio, touched, maxDelta)
		}
		// The sprite stands on the lower half: it stays mid-tone dark or
		// light but not pure white or black.
		mid := vnRelLuminance(img.RGBAAt(80, 120))
		if mid < 0.002 || mid > 0.9 {
			t.Errorf("%s: backdrop luminance %.3f behind the sprite is out of range", info.ID, mid)
		}
		if top, bottom := vnRelLuminance(style.Top), vnRelLuminance(style.Bottom); top == bottom {
			t.Errorf("%s: flat gradient", info.ID)
		}
	}
	if themes < 5 {
		t.Fatalf("checked only %d bundled themes", themes)
	}
}

func TestVNBackdropRetiredFallbackKeysStillLoad(t *testing.T) {
	text := "[vn_dialog]\nbackdrop_fallback_light = 0.3\nbackdrop_fallback_dark = 0.4\nbackdrop_pattern = dots\nbackdrop_pattern_alpha = 0.3\n"
	_, warnings, err := rotheme.ParseLayout(strings.NewReader(text), "test.ini")
	if err != nil || len(warnings) != 0 {
		t.Fatalf("parse: warnings %v err %v", warnings, err)
	}
}

func TestVNBandDrawsBackdropBehindEachPortrait(t *testing.T) {
	vnBackdropReset()
	layout := vnBandLayoutFor(1280, 720)
	player := vnOpaqueArt(color.NRGBA{R: 200, G: 10, B: 10, A: 255})
	npc := vnOpaqueArt(color.NRGBA{R: 10, G: 10, B: 200, A: 255})
	dialog := &NPCDialog{action: npcDialogActionNext, vnPlayerArt: player, vnNPCArt: npc}

	// The themed backdrop is drawn first in each frame, then the sprite.
	canvas := vnDrawBand(t, dialog, layout)
	if len(canvas.Images) != 4 {
		t.Fatalf("drew %d images, want backdrop+sprite for both frames (4)", len(canvas.Images))
	}
	for i, frame := range []vnPortraitFrame{layout.PlayerFrame, layout.NPCFrame} {
		backdrop, sprite := canvas.Images[i*2], canvas.Images[i*2+1]
		if _, ok := backdrop.Image.(*image.RGBA); !ok {
			t.Fatalf("frame %d: first image is %T, want the generated backdrop", i, backdrop.Image)
		}
		if sprite.Image.Bounds().Dx() == backdrop.Image.Bounds().Dx() && backdrop.Image == sprite.Image {
			t.Fatalf("frame %d: sprite drawn as backdrop", i)
		}
		wantX := frame.Left - layout.Band.Margin + float32(vnFrameBorder)
		if !vnNear(backdrop.At.X, wantX) {
			t.Fatalf("frame %d: backdrop x = %v, want %v", i, backdrop.At.X, wantX)
		}
		b := backdrop.Image.Bounds()
		if float32(b.Dx()) > frame.Size-float32(vnFrameBorder*2) {
			t.Fatalf("frame %d: backdrop %v overflows the frame interior", i, b)
		}
		if c := backdrop.Image.(*image.RGBA).RGBAAt(b.Dx()/2, b.Dy()/2); c.A != 255 {
			t.Fatalf("frame %d: backdrop not opaque: %v", i, c)
		}
	}

	// backdrop_enabled = 0 restores the flat frame fill.
	defer func(v int) { vnBackdropEnabled = v }(vnBackdropEnabled)
	vnBackdropEnabled = 0
	if got := len(vnDrawBand(t, dialog, layout).Images); got != 2 {
		t.Fatalf("disabled: drew %d images, want only the 2 sprites", got)
	}
}
