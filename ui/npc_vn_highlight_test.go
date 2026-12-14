package ui

import (
	"image"
	"image/color"
	"testing"

	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/uitest"
	"github.com/kivutar/goro/network"
)

func vnOpaqueArt(c color.NRGBA) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	return img
}

func vnDrawBand(t *testing.T, dialog *NPCDialog, layout vnBandLayout) *uitest.MockCanvas {
	t.Helper()
	w := newVNBandWidget(dialog, Context{}, layout)
	canvas := &uitest.MockCanvas{}
	w.SetBounds(geometry.NewRect(0, 0, layout.Band.Width, layout.Band.Height))
	w.Draw(nil, canvas)
	return canvas
}

func vnNear(a, b float32) bool {
	d := a - b
	return d < 0.01 && d > -0.01
}

func vnContainsRect(outer geometry.Rect, x, y, w, h float32) bool {
	return vnNear(outer.Min.X, x) && vnNear(outer.Min.Y, y) && vnNear(outer.Width(), w) && vnNear(outer.Height(), h)
}

// Both portraits are drawn fully opaque, and only the speaking character's
// frame gets the themed highlight ring.
func TestVNPortraitsOpaqueWithSpeakerHighlight(t *testing.T) {
	defer func(v int) { vnBackdropEnabled = v }(vnBackdropEnabled)
	vnBackdropEnabled = 0 // portraits only; backdrops have their own test
	layout := vnBandLayoutFor(1280, 720)
	player := vnOpaqueArt(color.NRGBA{R: 200, G: 10, B: 10, A: 255})
	npc := vnOpaqueArt(color.NRGBA{R: 10, G: 10, B: 200, A: 255})
	ring := vnSpeakerHighlightRoom()
	if ring <= 0 {
		t.Fatal("default speaker highlight width should be positive")
	}
	highlight := npcDialogWidgetColor(vnSpeakerHighlight)

	check := func(name string, dialog *NPCDialog, speaker vnPortraitFrame, other vnPortraitFrame) {
		canvas := vnDrawBand(t, dialog, layout)
		if len(canvas.Images) != 2 {
			t.Fatalf("%s: drew %d portrait images, want 2", name, len(canvas.Images))
		}
		for _, call := range canvas.Images {
			b := call.Image.Bounds()
			_, _, _, a := call.Image.At(b.Min.X, b.Min.Y).RGBA()
			if a != 0xffff {
				t.Fatalf("%s: portrait alpha = %d, want fully opaque", name, a)
			}
		}
		var rings []geometry.Rect
		for _, r := range canvas.Rects {
			if r.Color == highlight && vnNear(r.Bounds.Width(), speaker.Size+ring*2) {
				rings = append(rings, r.Bounds)
			}
		}
		if len(rings) != 1 {
			t.Fatalf("%s: highlight rings = %d, want 1", name, len(rings))
		}
		wantX := speaker.Left - layout.Band.Margin - ring
		wantY := speaker.Top - layout.Top - ring
		if !vnContainsRect(rings[0], wantX, wantY, speaker.Size+ring*2, speaker.Size+ring*2) {
			t.Fatalf("%s: ring at %v, want around frame at (%v,%v)", name, rings[0], wantX, wantY)
		}
		if rings[0].Min.X < -0.01 || rings[0].Max.X > layout.Band.Width+0.01 || rings[0].Max.Y > layout.Band.Height+0.01 {
			t.Fatalf("%s: ring %v leaves the band", name, rings[0])
		}
		_ = other
	}

	npcTalks := &NPCDialog{action: npcDialogActionNext, vnPlayerArt: player, vnNPCArt: npc}
	check("npc speaking", npcTalks, layout.NPCFrame, layout.PlayerFrame)

	playerAnswers := &NPCDialog{action: npcDialogActionMenu, options: []string{"Yes", "No"}, vnPlayerArt: player, vnNPCArt: npc}
	check("player answering", playerAnswers, layout.PlayerFrame, layout.NPCFrame)
}

func TestVNSpeakerHighlightWidthZeroDisablesRing(t *testing.T) {
	old, oldColor := vnSpeakerHighlightWidth, vnSpeakerHighlight
	vnSpeakerHighlightWidth = 0
	vnSpeakerHighlight = color.RGBA{R: 1, G: 254, B: 2, A: 255}
	defer func() { vnSpeakerHighlightWidth, vnSpeakerHighlight = old, oldColor }()
	layout := vnBandLayoutFor(1024, 768)
	dialog := &NPCDialog{action: npcDialogActionNext}
	canvas := vnDrawBand(t, dialog, layout)
	highlight := npcDialogWidgetColor(vnSpeakerHighlight)
	for _, r := range canvas.Rects {
		if r.Color == highlight {
			t.Fatalf("unexpected highlight rect %v", r.Bounds)
		}
	}
}

// A screen resize re-lays the open band to the middle three fifths.
func TestVNBandFollowsScreenResize(t *testing.T) {
	ctx, _, _, _ := opinionatedDialogCtx(t)
	var dialog NPCDialog
	dialog.Apply(network.NPCDialog{Kind: network.NPCDialogSay, NPCID: 100, Message: "Hello."})
	dialog.Apply(network.NPCDialog{Kind: network.NPCDialogNext, NPCID: 100})
	for _, size := range [][2]int{{1024, 768}, {1600, 900}, {800, 600}} {
		ctx.ScreenW, ctx.ScreenH = size[0], size[1]
		dialog.dirty = true
		dialog.Update(ctx)
		wantW := size[0] * 3 / 5
		if dialog.vnWindow.width != wantW {
			t.Fatalf("%v: band width = %d, want %d", size, dialog.vnWindow.width, wantW)
		}
		if d := dialog.vnWindow.x - size[0]/5; d < -1 || d > 1 {
			t.Fatalf("%v: band x = %d, want %d", size, dialog.vnWindow.x, size[0]/5)
		}
	}
}
