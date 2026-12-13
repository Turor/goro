package ui

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Pure visual-novel dialog state. Packet bytes stay in network and NPCDialog.
// These helpers decide typewriter progress, click routing, Escape packets,
// portrait sources, and the bottom-band layout.

const (
	vnColorCodeBytes   = 7   // theme:ok ^RRGGBB byte length
	vnMenuCancelOption = 255 // theme:ok Hercules menu cancel wire byte
)

// vnClickDecision is what a primary click does while a script is on screen.
type vnClickDecision int

const (
	vnClickIgnore vnClickDecision = iota
	vnClickCompleteReveal
	vnClickNext
	vnClickClose
)

func vnRouteClick(revealing, awaitingNext, awaitingClose, blocked bool) vnClickDecision {
	if blocked {
		return vnClickIgnore
	}
	if revealing {
		return vnClickCompleteReveal
	}
	if awaitingNext {
		return vnClickNext
	}
	if awaitingClose {
		return vnClickClose
	}
	return vnClickIgnore
}

func vnBlocksStrayClick(choice, input, itemPrompt, cutinWithoutPage bool) bool {
	return choice || input || itemPrompt || cutinWithoutPage
}

// vnEscapeKind is the packet Escape should send for the open page.
type vnEscapeKind int

const (
	vnEscapeNone vnEscapeKind = iota
	vnEscapeMenuCancel
	vnEscapeInputCancel
	vnEscapeCloseDialog
)

func vnEscapeAction(menu, input, plainDialog bool) vnEscapeKind {
	if menu {
		return vnEscapeMenuCancel
	}
	if input {
		return vnEscapeInputCancel
	}
	if plainDialog {
		return vnEscapeCloseDialog
	}
	return vnEscapeNone
}

// Art on the right side of the dialog.
type vnRightPortraitSource int

const (
	vnRightPortraitNone vnRightPortraitSource = iota
	vnRightPortraitCutin
	vnRightPortraitSprite
)

type vnPortraitSubject int

const (
	vnSubjectMissing vnPortraitSubject = iota
	vnSubjectNPC
	vnSubjectMonster
	vnSubjectWarp
	vnSubjectHidden
	vnSubjectPlayer
)

func vnRightPortraitSourceOf(cutinVisible bool, subject vnPortraitSubject) vnRightPortraitSource {
	if cutinVisible {
		return vnRightPortraitCutin
	}
	switch subject {
	case vnSubjectNPC, vnSubjectMonster:
		return vnRightPortraitSprite
	default:
		return vnRightPortraitNone
	}
}

func vnNextVisibleEnd(text string, shownBytes int) int {
	index := vnAlignCharBoundary(text, shownBytes)
	index = vnSkipColorCodes(text, index)
	if index >= len(text) {
		return len(text)
	}
	r, size := utf8.DecodeRuneInString(text[index:])
	if r == utf8.RuneError && size == 0 {
		return len(text)
	}
	return vnSkipColorCodes(text, index+size)
}

func vnAdvanceReveal(text string, shownBytes int, carryMs float32, deltaMs uint32, charsPerSec float32) (int, float32) {
	if !isFinitePositive(charsPerSec) {
		if shownBytes > len(text) {
			shownBytes = len(text)
		}
		return shownBytes, 0
	}
	end := vnSkipColorCodes(text, vnAlignCharBoundary(text, shownBytes))
	carry := carryMs
	if carry < 0 {
		carry = 0
	}
	carry += float32(deltaMs)
	msPerChar := 1000.0 / charsPerSec
	for carry >= msPerChar && end < len(text) {
		next := vnNextVisibleEnd(text, end)
		if next == end {
			break
		}
		end = next
		carry -= msPerChar
	}
	return end, carry
}

func vnCompleteReveal(text string) int {
	return len(text)
}

func vnRevealing(text string, shownBytes int) bool {
	return shownBytes < len(text)
}

func vnShownText(text string, shownBytes int) string {
	end := vnAlignCharBoundary(text, shownBytes)
	if end > len(text) {
		end = len(text)
	}
	return text[:end]
}

func vnAlignCharBoundary(text string, index int) int {
	if index >= len(text) {
		return len(text)
	}
	if index <= 0 {
		return 0
	}
	if utf8.RuneStart(text[index]) {
		return index
	}
	for index < len(text) && !utf8.RuneStart(text[index]) {
		index++
	}
	return index
}

func vnSkipColorCodes(text string, index int) int {
	for {
		end, ok := vnColorCodeEnd(text, index)
		if !ok {
			return index
		}
		index = end
	}
}

func vnColorCodeEnd(text string, index int) (int, bool) {
	if index < 0 || index >= len(text) {
		return 0, false
	}
	rest := text[index:]
	if len(rest) < vnColorCodeBytes || rest[0] != '^' {
		return 0, false
	}
	for i := 1; i < vnColorCodeBytes; i++ {
		if !isNPCDialogHex(rest[i]) {
			return 0, false
		}
	}
	return index + vnColorCodeBytes, true
}

func isFinitePositive(v float32) bool {
	return v > 0 && v*0 == 0
}

type vnDialogBand struct {
	Width, Height, Margin float32
}

// vnDialogBandWidthShare is the share of the screen width the visual-novel
// dialog band covers: the middle three fifths, centred, leaving one fifth on
// each side.
const vnDialogBandWidthShare = 3.0 / 5.0 // theme:ok fixed middle-three-fifths share of the screen width

// vnDialogBandLayout sizes the band to the middle three fifths of the screen.
// Margin is the resulting side margin. On very narrow screens the band never
// drops below vnBandMinWidth unless the screen itself is narrower.
func vnDialogBandLayout(screenW, screenH float32) vnDialogBand {
	width := screenW * vnDialogBandWidthShare
	minW := float32(vnBandMinWidth)
	if width < minW {
		width = minW
	}
	if screenW > 0 && width > screenW {
		width = screenW
	}
	margin := (screenW - width) / 2
	if margin < 0 {
		margin = 0
	}
	height := screenH * vnBandHeightRatio
	minH := float32(vnBandHeightMin)
	maxH := float32(vnBandHeightMax)
	if height < minH {
		height = minH
	}
	if height > maxH {
		height = maxH
	}
	return vnDialogBand{Width: width, Height: height, Margin: margin}
}

func vnBottomMargin() float32 {
	return float32(vnBandMargin)
}

type vnPortraitFrame struct {
	Left, Top, Size float32
}

func (f vnPortraitFrame) Inner() (left, top, size float32) {
	inset := float32(vnFrameBorder + vnFramePad)
	size = f.Size - inset*2
	if size < 0 {
		size = 0
	}
	return f.Left + inset, f.Top + inset, size
}

type vnBandLayout struct {
	Band                    vnDialogBand
	PlayerFrame, NPCFrame   vnPortraitFrame
	WindowLeft, WindowWidth float32
	Top                     float32
}

func vnBandLayoutFor(screenW, screenH float32) vnBandLayout {
	band := vnDialogBandLayout(screenW, screenH)
	top := screenH - band.Height - vnBottomMargin()
	// Keep room for the speaker highlight just outside each portrait frame.
	ring := vnSpeakerHighlightRoom()
	room := (band.Width-float32(vnMinWindowWidth))/2 - float32(vnFrameGap) - ring
	if room < 0 {
		room = 0
	}
	size := band.Height - ring*2
	if size > room {
		size = room
	}
	side := float32(0)
	if size > 0 {
		side = ring + size + float32(vnFrameGap)
	}
	return vnBandLayout{
		Band: band,
		PlayerFrame: vnPortraitFrame{
			Left: band.Margin + ring,
			Top:  top + band.Height - ring - size,
			Size: size,
		},
		NPCFrame: vnPortraitFrame{
			Left: band.Margin + band.Width - ring - size,
			Top:  top + band.Height - ring - size,
			Size: size,
		},
		WindowLeft:  band.Margin + side,
		WindowWidth: band.Width - side*2,
		Top:         top,
	}
}

// vnPortraitScale is the integer nearest-neighbour factor that fits art inside
// a square, or a fractional fit when the art cannot grow 2x.
func vnPortraitScale(artW, artH, boxSize float32) float32 {
	if artW <= 0 || artH <= 0 || boxSize <= 0 {
		return 0
	}
	fit := boxSize / artW
	if artHFit := boxSize / artH; artHFit < fit {
		fit = artHFit
	}
	if fit >= 2 {
		return float32(int(fit))
	}
	return fit
}

func vnChoiceGrid(count int) (columns, rows int) {
	if count <= 0 {
		return 0, 0
	}
	columns = count
	if columns > vnChoicesPerRow {
		columns = vnChoicesPerRow
	}
	rows = (count + columns - 1) / columns
	return columns, rows
}

func vnOptionColumns(count int) int {
	if count <= 0 {
		return 0
	}
	columns, rows := vnChoiceGrid(count)
	if rows > vnReservedOptionRows {
		cols := (count + vnReservedOptionRows - 1) / vnReservedOptionRows
		if cols < 1 {
			cols = 1
		}
		return cols
	}
	if columns < 1 {
		return 1
	}
	return columns
}

func vnChoiceHintDigit(index int) (uint8, bool) {
	if index >= 0 && index < 9 {
		return uint8(index + 1), true
	}
	return 0, false
}

func vnChoiceHintLabel(index int, text string) string {
	if digit, ok := vnChoiceHintDigit(index); ok {
		return fmt.Sprintf("%d. %s", digit, text)
	}
	return text
}

func vnReservedOptionHeight(buttonHeight, gap float32) float32 {
	rows := float32(vnReservedOptionRows)
	return rows*buttonHeight + float32(vnReservedOptionRows-1)*gap
}

type vnFooterRect struct {
	Left, Top, Width, Height float32
}

type vnFooterLayout struct {
	Input        *vnFooterRect
	OptionBlock  vnFooterRect
	Columns      int
	ButtonCount  int
	ButtonHeight float32
	Gap          float32
}

func (l vnFooterLayout) ButtonRect(index int) (vnFooterRect, bool) {
	if l.Columns == 0 || index < 0 || index >= l.ButtonCount {
		return vnFooterRect{}, false
	}
	row := index / l.Columns
	if row >= vnReservedOptionRows {
		return vnFooterRect{}, false
	}
	column := index % l.Columns
	gaps := l.Gap * float32(maxInt(0, l.Columns-1))
	cellWidth := (l.OptionBlock.Width - gaps) / float32(l.Columns)
	if cellWidth < 0 {
		cellWidth = 0
	}
	return vnFooterRect{
		Left:   l.OptionBlock.Left + float32(column)*(cellWidth+l.Gap),
		Top:    l.OptionBlock.Top + float32(row)*(l.ButtonHeight+l.Gap),
		Width:  cellWidth,
		Height: l.ButtonHeight,
	}, true
}

func vnDialogFooterLayout(left, bottom, width float32, optionCount int, inputOpen bool, buttonHeight, inputHeight, gap float32) vnFooterLayout {
	optionsHeight := vnReservedOptionHeight(buttonHeight, gap)
	optionBlock := vnFooterRect{
		Left:   left,
		Top:    bottom - optionsHeight,
		Width:  width,
		Height: optionsHeight,
	}
	layout := vnFooterLayout{
		OptionBlock:  optionBlock,
		Columns:      vnOptionColumns(optionCount),
		ButtonCount:  optionCount,
		ButtonHeight: buttonHeight,
		Gap:          gap,
	}
	if inputOpen {
		layout.Input = &vnFooterRect{
			Left:   left,
			Top:    optionBlock.Top - gap - inputHeight,
			Width:  width,
			Height: inputHeight,
		}
	}
	return layout
}

func vnNPCIsSpeaking(choice, input bool) bool {
	return !choice && !input
}

// vnDisplayName hides unique NPC suffixes ("Kafra#prt", "Guard::01").
func vnDisplayName(raw string) string {
	visible := raw
	if i := strings.IndexByte(visible, '#'); i >= 0 {
		visible = visible[:i]
	}
	if i := strings.Index(visible, "::"); i >= 0 {
		visible = visible[:i]
	}
	visible = strings.TrimSpace(visible)
	if visible == "" {
		return "NPC"
	}
	return visible
}

type vnChoiceKeys struct {
	Digit *uint8
	Next  bool
	Prev  bool
	Act   bool
}

func vnChoiceKeyOutcome(focus, count int, keys vnChoiceKeys) (newFocus int, picked *int) {
	if count <= 0 {
		return 0, nil
	}
	if focus > count-1 {
		focus = count - 1
	}
	if focus < 0 {
		focus = 0
	}
	if keys.Digit != nil {
		index := int(*keys.Digit) - 1
		if index >= 0 && index < count {
			return index, &index
		}
	}
	if keys.Next {
		focus = (focus + 1) % count
	}
	if keys.Prev {
		focus = (focus - 1 + count) % count
	}
	if keys.Act {
		picked = new(int)
		*picked = focus
	}
	return focus, picked
}

// vnNarrationTextHash is the cache key for prerendered Chatterbox clips:
// sha1 of the page text with colour codes and a leading [Name] header removed.
// Dynamic player names should already have been replaced with {PC_NAME}.
func vnNarrationTextHash(text string) string {
	plain := vnStripForNarration(text)
	sum := sha1.Sum([]byte(plain))
	return hex.EncodeToString(sum[:])
}

func vnStripForNarration(text string) string {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "[") {
		if end := strings.Index(text, "]"); end >= 0 {
			text = strings.TrimSpace(text[end+1:])
		}
	}
	var b strings.Builder
	i := 0
	for i < len(text) {
		if end, ok := vnColorCodeEnd(text, i); ok {
			i = end
			continue
		}
		r, size := utf8.DecodeRuneInString(text[i:])
		b.WriteRune(r)
		i += size
	}
	return b.String()
}

// VNNarrationHook plays prerendered dialog audio. The client does not yet
// ship a clip cache or a Chatterbox pipeline, so the default hook is a no-op.
type VNNarrationHook interface {
	PlayPage(textHash, text, speaker string, playerFemale bool)
	PlayChoice(textHash, text string, playerFemale bool)
	Stop()
}

type vnSilentNarration struct{}

func (vnSilentNarration) PlayPage(string, string, string, bool) {}
func (vnSilentNarration) PlayChoice(string, string, bool)       {}
func (vnSilentNarration) Stop()                                 {}

func vnReplacePlayerName(text, name string) string {
	if name == "" {
		return text
	}
	return strings.ReplaceAll(text, name, "{PC_NAME}")
}

// vnFooterForBand lays out the reserved input and option rows inside the
// padded text window, in the same screen space as vnBandLayout.
func vnFooterForBand(layout vnBandLayout, optionCount int, inputOpen bool) vnFooterLayout {
	pad := float32(vnTextPad)
	left := layout.WindowLeft + pad
	width := layout.WindowWidth - pad*2
	if width < 0 {
		width = 0
	}
	bottom := layout.Top + layout.Band.Height - pad
	return vnDialogFooterLayout(left, bottom, width, optionCount, inputOpen, float32(vnButtonHeight), float32(vnInputHeight), float32(vnFooterGap))
}

func (r vnFooterRect) Contains(x, y float32) bool {
	return x >= r.Left && x < r.Left+r.Width && y >= r.Top && y < r.Top+r.Height
}

// vnBandLocalScale is the factor from layout (design) units to the laid-out
// band widget, so a resized or content-scaled window still hits the painted
// option rects.
func vnBandLocalScale(boundsW, boundsH, bandW, bandH float32) (scaleX, scaleY float32) {
	scaleX, scaleY = 1, 1
	if bandW > 0 && boundsW > 0 {
		scaleX = boundsW / bandW
	}
	if bandH > 0 && boundsH > 0 {
		scaleY = boundsH / bandH
	}
	return scaleX, scaleY
}

// vnPointerToLayout maps a pointer in the band widget's local pixel space
// (origin at the band's top-left) into the screen-space layout coordinates
// used by vnBandLayout and vnFooterLayout.
func vnPointerToLayout(localX, localY, scaleX, scaleY, bandMargin, bandTop float32) (x, y float32) {
	if scaleX <= 0 {
		scaleX = 1
	}
	if scaleY <= 0 {
		scaleY = 1
	}
	return bandMargin + localX/scaleX, bandTop + localY/scaleY
}

func vnHitChoice(footer vnFooterLayout, x, y float32) (int, bool) {
	for i := 0; i < footer.ButtonCount; i++ {
		rect, ok := footer.ButtonRect(i)
		if ok && rect.Contains(x, y) {
			return i, true
		}
	}
	return -1, false
}

func vnPointerInBand(layout vnBandLayout, x, y float32) bool {
	left := layout.Band.Margin
	top := layout.Top
	return x >= left && x < left+layout.Band.Width && y >= top && y < top+layout.Band.Height
}
