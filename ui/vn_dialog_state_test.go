package ui

import "testing"

func TestVNTypewriterSkipsColorCodesAndCarriesTime(t *testing.T) {
	text := "Hi ^FF0000Red^000000!"
	shown, carry := vnAdvanceReveal(text, 0, 0, 0, vnCharsPerSecond)
	if shown != 0 {
		t.Fatalf("no time still advanced: %d", shown)
	}
	shown, carry = vnAdvanceReveal(text, 0, 0, 50, 40) // 50ms at 40 cps = 2 chars
	if vnShownText(text, shown) != "Hi" {
		t.Fatalf("shown = %q, want Hi", vnShownText(text, shown))
	}
	// 200ms more is 8 characters, enough to pass the colour codes for free
	// and finish "Red!".
	shown, _ = vnAdvanceReveal(text, shown, carry, 200, 40)
	if shown != len(text) {
		t.Fatalf("did not finish after colour codes: shown=%d len=%d text=%q", shown, len(text), vnShownText(text, shown))
	}
	if end, ok := vnColorCodeEnd(text, 3); !ok || end != 10 {
		t.Fatalf("color code end = %d %t, want 10 true", end, ok)
	}
}

func TestVNTypewriterDoesNotSplitUTF8(t *testing.T) {
	text := "café"
	shown, _ := vnAdvanceReveal(text, 0, 0, 75, 40) // 3 chars
	if vnShownText(text, shown) != "caf" {
		t.Fatalf("shown = %q", vnShownText(text, shown))
	}
	shown, _ = vnAdvanceReveal(text, shown, 0, 25, 40)
	if vnShownText(text, shown) != "café" {
		t.Fatalf("shown = %q, want café", vnShownText(text, shown))
	}
}

func TestVNRouteClickCompletesThenAdvances(t *testing.T) {
	if got := vnRouteClick(true, true, false, false); got != vnClickCompleteReveal {
		t.Fatalf("revealing: got %d", got)
	}
	if got := vnRouteClick(false, true, false, false); got != vnClickNext {
		t.Fatalf("next: got %d", got)
	}
	if got := vnRouteClick(false, false, true, false); got != vnClickClose {
		t.Fatalf("close: got %d", got)
	}
	if got := vnRouteClick(false, true, false, true); got != vnClickIgnore {
		t.Fatalf("blocked: got %d", got)
	}
}

func TestVNBlocksStrayClickOnMenuAndInput(t *testing.T) {
	if !vnBlocksStrayClick(true, false, false, false) || !vnBlocksStrayClick(false, true, false, false) {
		t.Fatal("menu and input should block stray clicks")
	}
	if vnBlocksStrayClick(false, false, false, false) {
		t.Fatal("a next/close page should not block a band click")
	}
	if !vnBlocksStrayClick(false, false, false, true) {
		t.Fatal("a standalone cutin should block stray clicks")
	}
}

func TestVNEscapeActionMatchesPage(t *testing.T) {
	if vnEscapeAction(true, false, true) != vnEscapeMenuCancel {
		t.Fatal("menu should cancel")
	}
	if vnEscapeAction(false, true, true) != vnEscapeInputCancel {
		t.Fatal("input should cancel")
	}
	if vnEscapeAction(false, false, true) != vnEscapeCloseDialog {
		t.Fatal("plain dialog should close")
	}
	if vnEscapeAction(false, false, false) != vnEscapeNone {
		t.Fatal("no page should be a no-op")
	}
}

func TestVNRightPortraitPrefersCutin(t *testing.T) {
	if vnRightPortraitSourceOf(true, vnSubjectNPC) != vnRightPortraitCutin {
		t.Fatal("cutin should win")
	}
	if vnRightPortraitSourceOf(false, vnSubjectNPC) != vnRightPortraitSprite {
		t.Fatal("NPC should use its sprite")
	}
	if vnRightPortraitSourceOf(false, vnSubjectMonster) != vnRightPortraitSprite {
		t.Fatal("monster should use its sprite")
	}
	for _, subject := range []vnPortraitSubject{vnSubjectWarp, vnSubjectHidden, vnSubjectPlayer, vnSubjectMissing} {
		if vnRightPortraitSourceOf(false, subject) != vnRightPortraitNone {
			t.Fatalf("subject %d should draw nothing", subject)
		}
	}
}

func TestVNBandLayoutPlacesFramedPortraits(t *testing.T) {
	layout := vnBandLayoutFor(1280, 720)
	if layout.Band.Width != 1280*3.0/5.0 {
		t.Fatalf("width = %v, want the middle three fifths", layout.Band.Width)
	}
	if layout.PlayerFrame.Size <= 0 || layout.NPCFrame.Size <= 0 {
		t.Fatal("expected portrait frames")
	}
	if layout.WindowWidth < float32(vnMinWindowWidth)-0.001 {
		t.Fatalf("text window too narrow: %v", layout.WindowWidth)
	}
	ring := vnSpeakerHighlightRoom()
	if layout.PlayerFrame.Left != layout.Band.Margin+ring {
		t.Fatalf("player frame left = %v", layout.PlayerFrame.Left)
	}
	right := layout.NPCFrame.Left + layout.NPCFrame.Size
	if right != layout.Band.Margin+layout.Band.Width-ring {
		t.Fatalf("npc frame right = %v, want %v", right, layout.Band.Margin+layout.Band.Width-ring)
	}
}

func TestVNPortraitScaleUsesIntegerWhenPossible(t *testing.T) {
	if got := vnPortraitScale(40, 40, 100); got != 2 {
		t.Fatalf("scale = %v, want 2", got)
	}
	if got := vnPortraitScale(80, 80, 100); got <= 1 || got > 1.25+0.001 {
		t.Fatalf("fractional fit = %v", got)
	}
	if vnPortraitScale(0, 10, 10) != 0 {
		t.Fatal("empty art should be zero")
	}
}

func TestVNChoiceHintsAndWrap(t *testing.T) {
	if c, r := vnChoiceGrid(3); c != 3 || r != 1 {
		t.Fatalf("grid 3 = %d %d", c, r)
	}
	if c, r := vnChoiceGrid(7); c != 5 || r != 2 {
		t.Fatalf("grid 7 = %d %d", c, r)
	}
	label := vnChoiceHintLabel(0, "Talk")
	if label != "1. Talk" {
		t.Fatalf("hint = %q", label)
	}
	if vnChoiceHintLabel(9, "More") != "More" {
		t.Fatal("options past 9 should have no hint")
	}
	digit, ok := vnChoiceHintDigit(8)
	if !ok || digit != 9 {
		t.Fatalf("digit 8 = %d %t", digit, ok)
	}
}

func TestVNFooterReservesTwoRowsAndPlacesInputAbove(t *testing.T) {
	plain := vnDialogFooterLayout(0, 200, 500, 0, false, 28, 26, 5)
	if plain.OptionBlock.Height != vnReservedOptionHeight(28, 5) {
		t.Fatalf("reserved height = %v", plain.OptionBlock.Height)
	}
	withInput := vnDialogFooterLayout(0, 200, 500, 2, true, 28, 26, 5)
	if withInput.OptionBlock != plain.OptionBlock {
		t.Fatal("input should not move the reserved option rows")
	}
	if withInput.Input == nil {
		t.Fatal("expected input row")
	}
	if withInput.Input.Top+withInput.Input.Height+5 != withInput.OptionBlock.Top {
		t.Fatalf("input should sit 5px above the option block: %v %v", withInput.Input, withInput.OptionBlock)
	}
	if _, ok := withInput.ButtonRect(0); !ok {
		t.Fatal("button 0 missing")
	}
}

func TestVNChoiceKeysWrapAndPick(t *testing.T) {
	digit := uint8(2)
	focus, picked := vnChoiceKeyOutcome(0, 3, vnChoiceKeys{Digit: &digit})
	if focus != 1 || picked == nil || *picked != 1 {
		t.Fatalf("digit pick focus=%d picked=%v", focus, picked)
	}
	focus, picked = vnChoiceKeyOutcome(2, 3, vnChoiceKeys{Next: true})
	if focus != 0 || picked != nil {
		t.Fatalf("wrap next focus=%d", focus)
	}
	focus, picked = vnChoiceKeyOutcome(0, 3, vnChoiceKeys{Prev: true, Act: true})
	if focus != 2 || picked == nil || *picked != 2 {
		t.Fatalf("wrap prev+act focus=%d picked=%v", focus, picked)
	}
}

func TestVNSpeakerAndNamePlate(t *testing.T) {
	if !vnNPCIsSpeaking(false, false) || vnNPCIsSpeaking(true, false) || vnNPCIsSpeaking(false, true) {
		t.Fatal("NPC speaks only when the player is not answering")
	}
	if vnDisplayName("Kafra#prt") != "Kafra" {
		t.Fatalf("suffix: %q", vnDisplayName("Kafra#prt"))
	}
	if vnDisplayName("Guard::01") != "Guard" {
		t.Fatalf("unique: %q", vnDisplayName("Guard::01"))
	}
	if vnDisplayName("  ") != "NPC" {
		t.Fatal("empty name")
	}
}

func TestVNBandSpansMiddleThreeFifthsAtAnyWidth(t *testing.T) {
	for _, screen := range [][2]float32{{800, 600}, {1024, 768}, {1280, 720}, {1920, 1080}, {2560, 1440}} {
		layout := vnBandLayoutFor(screen[0], screen[1])
		wantW := screen[0] * 3 / 5
		if diff := layout.Band.Width - wantW; diff > 0.01 || diff < -0.01 {
			t.Fatalf("%v: band width = %v, want %v", screen, layout.Band.Width, wantW)
		}
		left := layout.Band.Margin
		right := screen[0] - (layout.Band.Margin + layout.Band.Width)
		if diff := left - right; diff > 0.01 || diff < -0.01 {
			t.Fatalf("%v: band not centred: left %v right %v", screen, left, right)
		}
		if diff := left - screen[0]/5; diff > 0.01 || diff < -0.01 {
			t.Fatalf("%v: left margin = %v, want one fifth", screen, left)
		}
	}
	// Very narrow screens keep the minimum width but never exceed the screen.
	narrow := vnBandLayoutFor(400, 600)
	if narrow.Band.Width != float32(vnBandMinWidth) {
		t.Fatalf("narrow band width = %v", narrow.Band.Width)
	}
	tiny := vnBandLayoutFor(240, 320)
	if tiny.Band.Width != 240 || tiny.Band.Margin != 0 {
		t.Fatalf("tiny band = %+v", tiny)
	}
}

func TestVNNarrationHashStripsColorAndHeader(t *testing.T) {
	a := vnNarrationTextHash("[Kafra] Hello, adventurer.")
	b := vnNarrationTextHash("[Sailor] Hello, adventurer.")
	if a != b {
		t.Fatalf("header should not change the hash: %s %s", a, b)
	}
	c := vnNarrationTextHash("Hello, ^FF0000adventurer^000000.")
	if c != a {
		t.Fatalf("colour codes should not change the hash: %s %s", c, a)
	}
	named := vnReplacePlayerName("Welcome, Alice, to the guild.", "Alice")
	if named != "Welcome, {PC_NAME}, to the guild." {
		t.Fatalf("replace = %q", named)
	}
	if vnNarrationTextHash(named) == vnNarrationTextHash("Welcome, Alice, to the guild.") {
		t.Fatal("raw names should not share a hash with the placeholder")
	}
}
