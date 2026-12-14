package ui

import (
	"image"
	"testing"

	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/session"
)

// sizedPortrait records the size each portrait request asked for.
type sizedPortrait struct {
	skillWindowTestRenderer
	sizes []int
}

func (p *sizedPortrait) CharacterPortraitImage(_ Context, width, height int) image.Image {
	p.sizes = append(p.sizes, width)
	return image.NewRGBA(image.Rect(0, 0, width, height))
}

func characterPortraitFrames(root widget.Widget) []*staticImageWidget {
	var out []*staticImageWidget
	var walk func(widget.Widget)
	walk = func(w widget.Widget) {
		if img, ok := w.(*staticImageWidget); ok {
			out = append(out, img)
		}
		for _, child := range w.Children() {
			walk(child)
		}
	}
	walk(root)
	return out
}

func compactPortraitContext() Context {
	return Context{Session: &session.Session{
		Selected: session.Character{ID: 1, Name: "Kgap02", Job: 0, Hair: 1},
		Vitals:   session.Vitals{HP: 75, MaxHP: 100, SP: 30, MaxSP: 50},
	}, ScreenW: 1280, ScreenH: 720}
}

func TestCharacterCompactViewShowsPortraitSizedToFit(t *testing.T) {
	if characterCompactPortraitSize >= characterPortraitSize {
		t.Fatalf("compact portrait %d should be smaller than the full one %d", characterCompactPortraitSize, characterPortraitSize)
	}
	rows := int(characterNameLineH) + 2*int(characterResourceBarH) + 2*int(characterVitalsGap)
	if characterCompactPortraitSize > rows+4 {
		t.Fatalf("compact portrait %d is much taller than the compact rows %d", characterCompactPortraitSize, rows)
	}
	window := &CharacterWindow{}
	assets := &sizedPortrait{}
	ctx := compactPortraitContext()
	window.Update(ctx, assets) // open frame defers the portrait
	window.Update(ctx, assets)
	if len(assets.sizes) != 1 || assets.sizes[0] != characterPortraitSize {
		t.Fatalf("full view portrait requests = %v, want [%d]", assets.sizes, characterPortraitSize)
	}
	window.SetCompact(true)
	// Right after the toggle the frame is already in the layout at the compact size.
	frames := characterPortraitFrames(window.content)
	if len(frames) != 1 || frames[0].width != characterCompactPortraitSize {
		t.Fatalf("compact layout portrait frames = %d, want one of %d px", len(frames), characterCompactPortraitSize)
	}
	window.Update(ctx, assets)
	if len(assets.sizes) != 2 || assets.sizes[1] != characterCompactPortraitSize {
		t.Fatalf("after toggle portrait requests = %v, want compact size %d", assets.sizes, characterCompactPortraitSize)
	}
	frames = characterPortraitFrames(window.content)
	if len(frames) != 1 || frames[0].image == nil || frames[0].image.Bounds().Dx() != characterCompactPortraitSize {
		t.Fatal("compact portrait image was not regenerated at the compact size")
	}
	window.Update(ctx, assets)
	if len(assets.sizes) != 2 {
		t.Fatalf("idle compact window regenerated the portrait: %v", assets.sizes)
	}
	window.SetCompact(false)
	window.Update(ctx, assets)
	if len(assets.sizes) != 3 || assets.sizes[2] != characterPortraitSize {
		t.Fatalf("after expanding portrait requests = %v, want full size %d", assets.sizes, characterPortraitSize)
	}
}

func TestCharacterCompactPortraitStaysInLayoutWhileLoading(t *testing.T) {
	window := &CharacterWindow{}
	assets := &sizedPortrait{}
	ctx := compactPortraitContext()
	window.SetCompact(true)
	window.Update(ctx, assets) // open frame: portrait deferred
	if window.portrait != nil {
		t.Fatal("open frame already had a portrait")
	}
	frames := characterPortraitFrames(window.content)
	if len(frames) != 1 || frames[0].width != characterCompactPortraitSize {
		t.Fatalf("deferred compact layout portrait frames = %d, want one", len(frames))
	}
	before := frames[0].Bounds()
	window.Update(ctx, assets)
	frames = characterPortraitFrames(window.content)
	if len(frames) != 1 || frames[0].image == nil {
		t.Fatal("portrait did not load on the next frame")
	}
	if after := frames[0].Bounds(); after.Min != before.Min || after.Size() != before.Size() {
		t.Fatalf("portrait frame moved when the image arrived: %v -> %v", before, after)
	}
	if len(assets.sizes) != 1 || assets.sizes[0] != characterCompactPortraitSize {
		t.Fatalf("compact open portrait requests = %v", assets.sizes)
	}
}

func TestCharacterCompactHeightGrowsForLargePortrait(t *testing.T) {
	defer func(v int) { characterCompactPortraitSize = v; recomputeCharacterWindowMetrics() }(characterCompactPortraitSize)
	base := characterWindowOuterHeight(true, false)
	characterCompactPortraitSize = 120
	if got := characterWindowOuterHeight(true, false); got <= base {
		t.Fatalf("compact height %d did not grow for a 120 px portrait (was %d)", got, base)
	}
	characterCompactPortraitSize = 16
	if got := characterWindowOuterHeight(true, false); got != base {
		t.Fatalf("compact height %d changed for a small portrait (was %d)", got, base)
	}
}
