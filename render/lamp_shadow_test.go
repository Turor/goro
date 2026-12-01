package render

import "testing"

func testShadowBillboard(center [3]float32) WorldBillboardCommand {
	img := NewImage(8, 16)
	return WorldBillboardCommand{
		Texture:   img,
		Center:    center,
		RightAxis: [3]float32{0.05, 0, 0},
		UpAxis:    [3]float32{0, 0.05, 0},
		Width:     8,
		Height:    16,
		AnchorX:   4,
		AnchorY:   16,
		ColorR:    1,
		ColorG:    1,
		ColorB:    1,
		ColorA:    1,
		Options:   DrawTrianglesOptions{CastShadow: true, Blend: BlendSourceOver},
	}
}

func TestLampShadowLimit(t *testing.T) {
	if lampShadowLimit(ShadowQualityOff) != 0 || lampShadowLimit(ShadowQualityLow) != 1 || lampShadowLimit(ShadowQualityHigh) != 2 {
		t.Fatalf("limits off/low/high = %d/%d/%d", lampShadowLimit(ShadowQualityOff), lampShadowLimit(ShadowQualityLow), lampShadowLimit(ShadowQualityHigh))
	}
}

func TestLampShadowCardStretchesAwayFromTheLamp(t *testing.T) {
	cmd := testShadowBillboard([3]float32{10, 1, 10})
	lamp := PointLight{
		Position:  [3]float32{6, 8, 10},
		Color:     [3]float32{1, 0.8, 0.5},
		Range:     16,
		Intensity: 10,
	}
	card, ok := lampShadowCard(cmd, lamp)
	if !ok {
		t.Fatal("expected a lamp shadow card")
	}
	if card.Options.CastShadow {
		t.Fatal("the card must not recast into the sun shadow map")
	}
	if card.ColorR != 0 || card.ColorG != 0 || card.ColorB != 0 || card.ColorA < 0.03 || card.ColorA > lampShadowMaxOpacity {
		t.Fatalf("card color = %v,%v,%v a=%v", card.ColorR, card.ColorG, card.ColorB, card.ColorA)
	}
	// Lamp is west of the character, so the silhouette should stretch east
	// (the up axis, which was vertical, projects away from the lamp).
	if card.UpAxis[0] <= 0 {
		t.Fatalf("shadow up axis %v should stretch away from a lamp at x=6", card.UpAxis)
	}
	if card.Center[1] >= cmd.Center[1] {
		t.Fatalf("card should sit below the sprite, got y=%v sprite y=%v", card.Center[1], cmd.Center[1])
	}
}

func TestLampShadowCardSkippedWhenLightIsOffOrBelow(t *testing.T) {
	cmd := testShadowBillboard([3]float32{10, 1, 10})
	off := PointLight{Position: [3]float32{10, 8, 10}, Color: [3]float32{1, 1, 1}, Range: 16, Intensity: 0}
	if _, ok := lampShadowCard(cmd, off); ok {
		t.Fatal("day-off lamp still threw a card")
	}
	below := PointLight{Position: [3]float32{10, 0, 10}, Color: [3]float32{1, 1, 1}, Range: 16, Intensity: 10}
	if _, ok := lampShadowCard(cmd, below); ok {
		t.Fatal("a light under the feet should not throw a ground card")
	}
	far := PointLight{Position: [3]float32{80, 8, 10}, Color: [3]float32{1, 1, 1}, Range: 16, Intensity: 10}
	if _, ok := lampShadowCard(cmd, far); ok {
		t.Fatal("out-of-range lamp still threw a card")
	}
}

func TestAppendLampShadowCardsRespectsQualityAndClassic(t *testing.T) {
	near := PointLight{Position: [3]float32{10, 6, 10}, Color: [3]float32{1, 0.8, 0.5}, Range: 16, Intensity: 15}
	farther := PointLight{Position: [3]float32{14, 6, 10}, Color: [3]float32{1, 0.8, 0.5}, Range: 16, Intensity: 10}
	cmd := testShadowBillboard([3]float32{10, 1, 10})

	classic := NewFrame(64, 64)
	classic.SetMapLighting(SunLight{}, []PointLight{near}, [16]float32{}, [16]float32{}, false)
	classic.DrawWorldBillboard(cmd)
	AppendLampShadowCards(classic)
	if got := len(classic.WorldBillboards()); got != 1 {
		t.Fatalf("classic billboards = %d, want only the body", got)
	}

	off := NewFrame(64, 64)
	off.SetMapLighting(SunLight{}, []PointLight{near, farther}, [16]float32{}, [16]float32{}, true)
	off.SetShadowQuality(ShadowQualityOff)
	off.DrawWorldBillboard(cmd)
	AppendLampShadowCards(off)
	if got := len(off.WorldBillboards()); got != 1 {
		t.Fatalf("shadows-off billboards = %d, want only the body", got)
	}

	low := NewFrame(64, 64)
	low.SetMapLighting(SunLight{}, []PointLight{near, farther}, [16]float32{}, [16]float32{}, true)
	low.SetShadowQuality(ShadowQualityLow)
	low.DrawWorldBillboard(cmd)
	AppendLampShadowCards(low)
	if got := len(low.WorldBillboards()); got != 2 {
		t.Fatalf("shadows-low billboards = %d, want body + 1 card", got)
	}

	high := NewFrame(64, 64)
	high.SetMapLighting(SunLight{}, []PointLight{near, farther}, [16]float32{}, [16]float32{}, true)
	high.SetShadowQuality(ShadowQualityHigh)
	high.DrawWorldBillboard(cmd)
	AppendLampShadowCards(high)
	if got := len(high.WorldBillboards()); got != 3 {
		t.Fatalf("shadows-high billboards = %d, want body + 2 cards", got)
	}
}

func TestSpritePointTermLightsOverheadLamps(t *testing.T) {
	light := PointLight{
		Position:  [3]float32{0, 6, 0},
		Color:     [3]float32{1, 0.8, 0.4},
		Range:     16,
		Intensity: 15,
	}
	// Horizontal cylinder normal, as a camera-facing sprite.
	got := SpritePointTerm(light, [3]float32{0, 1, 0}, [3]float32{0, 0, 1})
	if got[0] < 0.08 || got[0] > 0.8 {
		t.Fatalf("overhead lamp on a sprite = %v, want a visible warm lift that does not blow out", got)
	}
	if got[1] >= got[0] {
		t.Fatalf("expected a warm (red-heavy) lift, got %v", got)
	}
	side := SpritePointTerm(light, [3]float32{0, 1, 0}, [3]float32{1, 0, 0})
	if side[0] <= 0 {
		t.Fatalf("side-facing cylinder should still receive the overhead lobe, got %v", side)
	}
	out := SpritePointTerm(PointLight{Position: [3]float32{0, 6, 0}, Color: [3]float32{1, 1, 1}, Range: 16}, [3]float32{0, 1, 0}, [3]float32{0, 0, 1})
	if out != ([3]float32{}) {
		t.Fatalf("zero-intensity light still contributed %v", out)
	}
}
