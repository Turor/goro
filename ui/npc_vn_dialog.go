package ui

import (
	"image"
	"image/color"
	"strings"
	"time"

	"github.com/gogpu/ui/core/textfield"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/input"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/ui/rotheme"
	worldstate "github.com/kivutar/goro/world"
)

// VNPortraitProvider supplies idle portraits for the visual-novel band.
// Implementations must not suffix-scan archives on the opening frame.
type VNPortraitProvider interface {
	VNPlayerPortrait(ctx Context, width, height, direction int) image.Image
	VNActorPortrait(ctx Context, actor worldstate.Actor, width, height, direction int) image.Image
}

func (d *NPCDialog) SetPortraitProvider(provider VNPortraitProvider) {
	d.vnPortraits = provider
}

func (d *NPCDialog) SetNarrationHook(hook VNNarrationHook) {
	d.vnNarration = hook
}

func (d *NPCDialog) BindCutin(cutin *NPCCutinOverlay) {
	d.vnCutin = cutin
}

func (d *NPCDialog) ClearHeldClosed() {
	d.vnHeldActive = false
	d.vnHeldNPC = 0
}

// HidesHUDMenu reports whether the opinionated dialog band is covering the
// bottom of the screen, so the expandable menu should step aside.
func (d *NPCDialog) HidesHUDMenu() bool {
	return d != nil && d.open && d.vnEnabled
}

func (d *NPCDialog) SuppressesCutinOverlay() bool {
	return d.HidesHUDMenu()
}

func opinionatedUI(ctx Context) bool {
	if ctx.Session != nil {
		return ctx.Session.OpinionatedUI
	}
	return ctx.Config.Gameplay.OpinionatedUI
}

func (d *NPCDialog) syncVNMode(ctx Context) {
	want := opinionatedUI(ctx)
	if d.vnEnabled == want {
		return
	}
	d.vnEnabled = want
	d.dirty = true
	if want {
		d.closeClassicWindows()
		d.vnDeferPortrait = true
		d.vnRestartReveal()
	} else {
		d.closeVNWindow()
		if d.vnCutin != nil {
			d.vnCutin.SetSuppressed(false)
		}
		if hook := d.narrationHook(); hook != nil {
			hook.Stop()
		}
	}
}

func (d *NPCDialog) ignoreHeldPacket(packet network.NPCDialog) bool {
	if !d.vnHeldActive {
		return false
	}
	if packet.Kind == network.NPCDialogClear {
		if d.vnHeldNPC == 0 || packet.NPCID == 0 || d.vnHeldNPC == packet.NPCID {
			d.ClearHeldClosed()
		}
		return false
	}
	if packet.NPCID != 0 && packet.NPCID != d.vnHeldNPC {
		d.ClearHeldClosed()
		return false
	}
	// The player dismissed this script. Keep later pages of the same NPC hidden.
	return true
}

func (d *NPCDialog) vnAfterApply(packet network.NPCDialog) {
	if !d.vnEnabled && !d.open {
		return
	}
	switch packet.Kind {
	case network.NPCDialogSay:
		d.vnSyncRevealText(false)
		d.vnNotifyPage()
	case network.NPCDialogNext, network.NPCDialogClose:
		d.vnSyncRevealText(false)
	case network.NPCDialogMenu, network.NPCDialogNumberInput, network.NPCDialogStringInput:
		d.vnRevealAt = len(d.vnPageText())
		d.vnCarryMs = 0
		if packet.Kind == network.NPCDialogMenu {
			d.vnNotifyChoices()
		}
	}
}

func (d *NPCDialog) vnPageText() string {
	return strings.Join(d.lines, "\n")
}

func (d *NPCDialog) vnSyncRevealText(forceRestart bool) {
	text := d.vnPageText()
	if forceRestart || text != d.vnRevealSource {
		d.vnRevealSource = text
		d.vnRevealAt = 0
		d.vnCarryMs = 0
		d.vnLastTick = time.Time{}
	}
}

func (d *NPCDialog) vnRestartReveal() {
	d.vnRevealSource = d.vnPageText()
	d.vnRevealAt = 0
	d.vnCarryMs = 0
	d.vnLastTick = time.Time{}
}

func (d *NPCDialog) vnAdvanceTypewriter() bool {
	text := d.vnPageText()
	if text != d.vnRevealSource {
		d.vnSyncRevealText(false)
	}
	if !vnRevealing(text, d.vnRevealAt) {
		return false
	}
	now := time.Now()
	var delta uint32
	if !d.vnLastTick.IsZero() {
		ms := now.Sub(d.vnLastTick).Milliseconds()
		if ms > 200 {
			ms = 200
		}
		if ms < 0 {
			ms = 0
		}
		delta = uint32(ms)
	}
	d.vnLastTick = now
	if delta == 0 {
		return false
	}
	next, carry := vnAdvanceReveal(text, d.vnRevealAt, d.vnCarryMs, delta, vnCharsPerSecond)
	if next == d.vnRevealAt && carry == d.vnCarryMs {
		return false
	}
	d.vnRevealAt = next
	d.vnCarryMs = carry
	d.dirty = true
	return true
}

func (d *NPCDialog) vnCompleteTypewriter() {
	text := d.vnPageText()
	d.vnRevealSource = text
	d.vnRevealAt = len(text)
	d.vnCarryMs = 0
	d.dirty = true
}

func (d *NPCDialog) vnIsRevealing() bool {
	return vnRevealing(d.vnPageText(), d.vnRevealAt)
}

func (d *NPCDialog) vnLiveContext(fallback Context) Context {
	if d.vnCtx.UIManager != nil || d.vnCtx.Network != nil {
		return d.vnCtx
	}
	return fallback
}

func (d *NPCDialog) updateVN(ctx Context) bool {
	d.vnCtx = ctx
	if !d.open {
		if d.vnWindow.published != nil {
			d.publish(ctx)
			return true
		}
		return false
	}
	if ctx.Input == nil {
		return false
	}
	if gen := rotheme.Generation(); gen != d.layoutGen {
		d.layoutGen = gen
		d.dirty = true
	}
	if d.vnAdvanceTypewriter() {
		// Keep drawing new letters even when nothing else changed.
	}
	if d.vnDeferPortrait {
		d.vnDeferPortrait = false
		d.dirty = true
	} else {
		d.vnLoadPortraits(ctx)
	}
	if d.vnCutin != nil {
		d.vnCutin.SetSuppressed(true)
	}
	if d.vnOpenWindows(ctx) {
		d.vnHandleKeys(ctx)
		return true
	}
	if d.vnHandleKeys(ctx) {
		d.publish(ctx)
		return true
	}
	if d.vnWindow.Update(ctx) {
		d.publish(ctx)
		return true
	}
	return d.dirty
}

func (d *NPCDialog) vnHandleKeys(ctx Context) bool {
	in := ctx.Input
	if in.JustPressed(input.KeyEscape) {
		return d.vnCancel(ctx)
	}
	confirm := in.JustPressed(input.KeyEnter)
	if !confirm {
		if code, ok := input.KeyCodeFromName("Space"); ok {
			confirm = in.KeyCodeJustPressed(code)
		}
	}
	if d.action == npcDialogActionMenu {
		keys := vnChoiceKeys{
			Next: in.JustPressed(input.KeyArrowRight) || in.JustPressed(input.KeyArrowDown) || in.JustPressed(input.KeyTab),
			Prev: in.JustPressed(input.KeyArrowLeft) || in.JustPressed(input.KeyArrowUp),
			Act:  confirm,
		}
		for i, key := range []input.Key{input.Key1, input.Key2, input.Key3, input.Key4, input.Key5, input.Key6, input.Key7, input.Key8, input.Key9} {
			if in.JustPressed(key) {
				digit := uint8(i + 1)
				keys.Digit = &digit
				break
			}
		}
		focus, picked := vnChoiceKeyOutcome(d.menuRow, len(d.options), keys)
		if focus != d.menuRow {
			d.menuRow = focus
			d.dirty = true
			d.refresh(ctx)
		}
		if picked != nil {
			d.menuRow = *picked
			d.chooseSelected(ctx)
			d.narrationHook().Stop()
			return true
		}
		if keys.Next || keys.Prev || keys.Digit != nil {
			return true
		}
		return false
	}
	if confirm {
		if d.vnIsRevealing() {
			d.vnCompleteTypewriter()
			d.refresh(ctx)
			return true
		}
		return d.Control(ctx, "confirm")
	}
	return false
}

func (d *NPCDialog) vnCancel(ctx Context) bool {
	kind := vnEscapeAction(d.action == npcDialogActionMenu, d.isInputAction(), d.open)
	switch kind {
	case vnEscapeMenuCancel:
		d.vnHoldClosed()
		d.narrationHook().Stop()
		d.choose(ctx, 255)
		return true
	case vnEscapeInputCancel:
		d.vnHoldClosed()
		d.narrationHook().Stop()
		d.vnSubmitInput(ctx, true)
		return true
	case vnEscapeCloseDialog:
		d.vnHoldClosed()
		d.narrationHook().Stop()
		d.close(ctx)
		return true
	}
	return false
}

func (d *NPCDialog) vnHoldClosed() {
	d.vnHeldActive = true
	d.vnHeldNPC = d.npcID
}

func (d *NPCDialog) vnSubmitInput(ctx Context, cancel bool) {
	if cancel {
		if d.action == npcDialogActionNumberInput {
			d.input = "0"
		} else {
			d.input = " "
		}
		// Empty string is how Hercules leaves a text prompt. A single space
		// would be sent; send the empty value through the packet builder.
		if d.action == npcDialogActionStringInput {
			if ctx.Network != nil && d.npcID != 0 {
				_ = ctx.Network.SendNPCStringInput(d.npcID, "")
			}
			d.Reset()
			d.publish(ctx)
			return
		}
		if d.action == npcDialogActionNumberInput {
			if ctx.Network != nil && d.npcID != 0 {
				_ = ctx.Network.SendNPCNumberInput(d.npcID, 0)
			}
			d.Reset()
			d.publish(ctx)
			return
		}
	}
	d.submitInput(ctx)
}

func (d *NPCDialog) vnClickBand(ctx Context) {
	blocked := vnBlocksStrayClick(d.action == npcDialogActionMenu, d.isInputAction(), false, false)
	decision := vnRouteClick(d.vnIsRevealing(), d.action == npcDialogActionNext, d.action == npcDialogActionClose, blocked)
	switch decision {
	case vnClickCompleteReveal:
		d.vnCompleteTypewriter()
		d.refresh(ctx)
	case vnClickNext:
		d.narrationHook().Stop()
		d.next(ctx)
	case vnClickClose:
		d.narrationHook().Stop()
		d.close(ctx)
	}
}

func (d *NPCDialog) vnOpenWindows(ctx Context) bool {
	width, height := ctx.ScreenSize()
	layout := vnBandLayoutFor(float32(width), float32(height))
	x := int(layout.Band.Margin + 0.5) // theme:ok round to the nearest pixel
	y := int(layout.Top + 0.5)         // theme:ok round to the nearest pixel
	if y < 0 {
		y = 0
	}
	w := int(layout.Band.Width)
	h := int(layout.Band.Height)
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	if d.vnWindow.width == 0 {
		d.vnWindow = NewWindow(w, h)
		d.vnWindow.titleHeight = 0
		d.vnWindow.CloseOnEsc = false
		d.vnWindow.SetAutoPosition(x, y)
	} else {
		d.vnWindow.titleHeight = 0
		d.vnWindow.CloseOnEsc = false
		if d.vnWindow.width != w || d.vnWindow.baseHeight() != h {
			d.dirty = true
		}
		d.vnWindow.SetSize(w, h)
		if d.vnWindow.SetAutoPosition(x, y) {
			d.dirty = true
		}
	}
	changed := d.dirty
	if !d.vnWindow.IsOpen() {
		d.vnWindow.OpenAt(x, y, d.vnTree(ctx, layout))
		d.vnDeferPortrait = true
		changed = true
	} else if d.dirty {
		d.vnWindow.SetContent(d.vnTree(ctx, layout))
	}
	d.closeClassicWindows()
	d.dirty = false
	d.vnWindow.OnLayoutReload(func() {
		d.layoutGen = rotheme.Generation()
		d.dirty = true
		d.vnOpenWindows(ctx)
	})
	if changed {
		d.focusInput()
		d.publish(ctx)
	}
	return changed
}

func (d *NPCDialog) closeClassicWindows() {
	if d.dialogWindow.IsOpen() {
		d.dialogWindow.Close()
	}
	if d.menuWindow.IsOpen() {
		d.menuWindow.Close()
	}
	if d.inputWindow.IsOpen() {
		d.inputWindow.Close()
	}
}

func (d *NPCDialog) closeVNWindow() {
	if d.vnWindow.IsOpen() {
		d.vnWindow.Close()
	}
}

func (d *NPCDialog) vnPublish(ctx Context) {
	if ctx.UIManager == nil {
		return
	}
	d.dialogWindow.Unpublish(ctx)
	d.menuWindow.Unpublish(ctx)
	d.inputWindow.Unpublish(ctx)
	if !d.open {
		d.vnWindow.Unpublish(ctx)
		return
	}
	d.vnWindow.Publish(ctx)
}

func (d *NPCDialog) vnTree(ctx Context, layout vnBandLayout) widget.Widget {
	return newVNBandWidget(d, ctx, layout)
}

func (d *NPCDialog) vnSpeakerName(ctx Context) string {
	return vnDisplayName(d.title(ctx))
}

func (d *NPCDialog) vnPlayerName(ctx Context) string {
	ch := selectedCharacter(ctx.Session)
	name := strings.TrimSpace(ch.Name)
	if name == "" {
		return "Player"
	}
	return name
}

func (d *NPCDialog) vnLoadPortraits(ctx Context) {
	if d.vnPortraits == nil {
		return
	}
	layout := vnBandLayoutFor(func() (float32, float32) {
		w, h := ctx.ScreenSize()
		return float32(w), float32(h)
	}())
	_, _, playerBox := layout.PlayerFrame.Inner()
	_, _, npcBox := layout.NPCFrame.Inner()
	size := int(playerBox)
	if size < 1 {
		size = 1
	}
	player := d.vnPortraits.VNPlayerPortrait(ctx, size, size, vnFacingRight)
	if !imagesEqual(d.vnPlayerArt, player) {
		d.vnPlayerArt = player
		d.dirty = true
	}
	var npcArt image.Image
	source := vnRightPortraitSourceOf(d.vnCutin != nil && d.vnCutin.Visible(), d.vnSubject(ctx))
	switch source {
	case vnRightPortraitCutin:
		npcArt = d.vnCutin.Image()
	case vnRightPortraitSprite:
		if ctx.World != nil && d.npcID != 0 {
			if actor, ok := ctx.World.Actors[d.npcID]; ok {
				npcSize := int(npcBox)
				if npcSize < 1 {
					npcSize = 1
				}
				npcArt = d.vnPortraits.VNActorPortrait(ctx, actor, npcSize, npcSize, vnFacingLeft)
			}
		}
	}
	if !imagesEqual(d.vnNPCArt, npcArt) {
		d.vnNPCArt = npcArt
		d.dirty = true
	}
}

func (d *NPCDialog) vnSubject(ctx Context) vnPortraitSubject {
	if ctx.World == nil || d.npcID == 0 {
		return vnSubjectMissing
	}
	actor, ok := ctx.World.Actors[d.npcID]
	if !ok {
		return vnSubjectMissing
	}
	if !actor.HasObjectType {
		return vnSubjectNPC
	}
	// Object-type and job numbers match game/scene constants. The ui
	// package does not import that package.
	switch actor.Job {
	case 45, 128, 129, 139:
		return vnSubjectWarp
	case 111:
		return vnSubjectHidden
	}
	switch actor.ObjectType {
	case 6, 12, 13, 14: // NPC, NPC2, NPCABR, NPCBionic
		return vnSubjectNPC
	case 5: // mob
		return vnSubjectMonster
	case 0: // PC
		return vnSubjectPlayer
	default:
		return vnSubjectMissing
	}
}

func imagesEqual(a, b image.Image) bool {
	if a == nil && b == nil {
		return true
	}
	return a == b
}

func (d *NPCDialog) narrationHook() VNNarrationHook {
	if d.vnNarration != nil {
		return d.vnNarration
	}
	return vnSilentNarration{}
}

func (d *NPCDialog) vnNotifyPage() {
	text := d.vnPageText()
	if strings.TrimSpace(text) == "" {
		return
	}
	name := ""
	hashText := text
	if d.vnPlayerNameHint != "" {
		hashText = vnReplacePlayerName(text, d.vnPlayerNameHint)
	}
	d.narrationHook().PlayPage(vnNarrationTextHash(hashText), text, name, d.vnPlayerFemale)
}

func (d *NPCDialog) vnNotifyChoices() {
	for _, option := range d.options {
		text := npcDialogRunsPlainText(npcDialogTextRuns(option, npcDialogTextColor))
		hashText := text
		if d.vnPlayerNameHint != "" {
			hashText = vnReplacePlayerName(text, d.vnPlayerNameHint)
		}
		d.narrationHook().PlayChoice(vnNarrationTextHash(hashText), text, d.vnPlayerFemale)
	}
}

func (d *NPCDialog) rememberPlayerVoice(ctx Context) {
	if ctx.Session == nil {
		return
	}
	d.vnPlayerNameHint = selectedCharacter(ctx.Session).Name
	d.vnPlayerFemale = ctx.Session.Sex == 1
}

type vnBandWidget struct {
	widget.WidgetBase
	dialog      *NPCDialog
	ctx         Context
	layout      vnBandLayout
	child       widget.Widget
	hoverChoice int
}

func newVNBandWidget(d *NPCDialog, ctx Context, layout vnBandLayout) *vnBandWidget {
	w := &vnBandWidget{dialog: d, ctx: ctx, layout: layout, hoverChoice: -1}
	w.SetVisible(true)
	w.SetEnabled(true)
	w.child = d.vnCenterTree(ctx, layout)
	return w
}

func (d *NPCDialog) vnCenterTree(ctx Context, layout vnBandLayout) widget.Widget {
	speakingNPC := vnNPCIsSpeaking(d.action == npcDialogActionMenu, d.isInputAction())
	name := d.vnSpeakerName(ctx)
	if !speakingNPC {
		name = d.vnPlayerName(ctx)
	}
	var lines []widget.Widget
	shown := vnShownText(d.vnPageText(), d.vnRevealAt)
	if shown != "" {
		wrapWidth := int(layout.WindowWidth) - vnTextPad*2
		if wrapWidth < 1 {
			wrapWidth = 1
		}
		lineMax := maxInt(npcDialogMinRunes, wrapWidth/npcDialogRuneW)
		wrapped := wrapNPCDialogLines(strings.Split(shown, "\n"), lineMax)
		for _, line := range wrapped {
			lines = append(lines, npcDialogTextLine(line))
		}
	}
	if d.status != "" {
		lines = append(lines, rotheme.Text(trimRunes(d.status, 64)).Color(npcDialogWidgetColor(ErrorTextColor))) // theme:ok status length limit
	} else if d.action == npcDialogActionNone && !d.vnIsRevealing() {
		lines = append(lines, rotheme.Text("Waiting...").Color(npcDialogWidgetColor(npcDialogMutedColor)))
	}
	if len(lines) == 0 {
		lines = append(lines, rotheme.Text(""))
	}

	footer := d.vnFooterWidgets(ctx, layout)
	children := []widget.Widget{
		rotheme.Text(name).Color(npcDialogWidgetColor(vnNamePlateColor)),
		primitives.Expanded(
			primitives.Box(lines...).
				Gap(float32(vnTextLineGap)),
		),
	}
	children = append(children, footer...)
	return primitives.Box(children...).
		Padding(float32(vnTextPad)).
		Gap(float32(vnTextLineGap))
}

func (d *NPCDialog) vnFooterWidgets(ctx Context, layout vnBandLayout) []widget.Widget {
	var widgets []widget.Widget
	if d.isInputAction() {
		label := ""
		if d.action == npcDialogActionNumberInput {
			label = "Input number"
		}
		row := []widget.Widget{}
		if label != "" {
			row = append(row, rotheme.Text(label).Color(npcDialogWidgetColor(npcDialogTextColor)))
		}
		row = append(row,
			primitives.Expanded(
				primitives.Box(d.vnInputWidget(ctx)).
					Height(float32(vnInputHeight)).
					CrossAlign(primitives.CrossAxisStretch),
			),
			rotheme.Button("OK", func() {
				d.submitInput(ctx)
			}).Width(float32(npcInputButtonW)),
			rotheme.Button("Cancel", func() {
				d.vnCancel(ctx)
			}).Width(float32(npcInputButtonW)),
		)
		widgets = append(widgets, primitives.HBox(row...).Gap(float32(vnFooterGap)).Height(float32(vnInputHeight)))
	}

	buttonHeight := float32(vnButtonHeight)
	var buttons []widget.Widget
	switch d.action {
	case npcDialogActionNext, npcDialogActionClose:
		label := "Next"
		action := d.next
		if d.action == npcDialogActionClose {
			label = "Close"
			action = d.close
		}
		buttons = append(buttons, rotheme.Button(label, func() {
			if d.vnIsRevealing() {
				d.vnCompleteTypewriter()
				d.refresh(ctx)
				return
			}
			d.narrationHook().Stop()
			action(ctx)
		}).Height(buttonHeight))
	case npcDialogActionMenu:
		// Choices are painted and hit-tested by the band so hover and clicks
		// share the same scaled rects. Reserve the rows so the text does not jump.
		widgets = append(widgets, primitives.Box().Height(vnReservedOptionHeight(buttonHeight, float32(vnFooterGap))))
	}
	if len(buttons) > 0 {
		widgets = append(widgets, primitives.Box(buttons...).Gap(float32(vnFooterGap)))
	} else if !d.isInputAction() {
		// Reserve the option rows so the band does not jump when a menu appears.
		widgets = append(widgets, primitives.Box().Height(vnReservedOptionHeight(buttonHeight, float32(vnFooterGap))))
	}
	return widgets
}

func (d *NPCDialog) vnInputWidget(ctx Context) *textfield.Widget {
	// Reuse the classic input field so submitInput still reads d.input.
	return d.inputWidget(ctx)
}

func vnSetBounds(w widget.Widget, rect geometry.Rect) {
	if setter, ok := w.(interface{ SetBounds(geometry.Rect) }); ok {
		setter.SetBounds(rect)
	}
}

func (w *vnBandWidget) Layout(ctx widget.Context, constraints geometry.Constraints) geometry.Size {
	size := constraints.Constrain(geometry.Sz(w.layout.Band.Width, w.layout.Band.Height))
	w.SetBounds(geometry.FromPointSize(w.Position(), size))
	if w.child != nil {
		offsetX := w.layout.WindowLeft - w.layout.Band.Margin
		childSize := geometry.Sz(w.layout.WindowWidth, size.Height)
		widget.LayoutChild(w.child, ctx, geometry.Tight(childSize))
		vnSetBounds(w.child, geometry.FromPointSize(geometry.Pt(offsetX, 0), childSize))
	}
	return size
}

func (w *vnBandWidget) Draw(ctx widget.Context, canvas widget.Canvas) {
	if !w.IsVisible() {
		return
	}
	bounds := w.Bounds()
	if bounds.IsEmpty() {
		return
	}
	canvas.DrawRect(bounds, npcDialogWidgetColor(vnBandColor))
	speakingNPC := vnNPCIsSpeaking(w.dialog.action == npcDialogActionMenu, w.dialog.isInputAction())
	// Both characters stay fully opaque; the speaker gets a highlight ring.
	w.drawPortrait(canvas, w.layout.PlayerFrame, bounds, w.dialog.vnPlayerArt, !speakingNPC, vnBackdropAnchorPlayer)
	w.drawPortrait(canvas, w.layout.NPCFrame, bounds, w.dialog.vnNPCArt, speakingNPC, vnBackdropAnchorNPC)

	if w.child != nil {
		canvas.PushTransform(bounds.Min)
		widget.StampScreenOrigin(w.child, canvas)
		widget.DrawChild(w.child, ctx, canvas)
		canvas.PopTransform()
	}
	w.drawChoices(canvas, bounds)
}

func (w *vnBandWidget) drawPortrait(canvas widget.Canvas, frame vnPortraitFrame, band geometry.Rect, art image.Image, speaking bool, backdropAnchor float32) {
	if frame.Size <= 0 {
		return
	}
	left := band.Min.X + (frame.Left - w.layout.Band.Margin)
	top := band.Min.Y + (frame.Top - w.layout.Top)
	outer := geometry.NewRect(left, top, frame.Size, frame.Size)
	if speaking {
		w.drawSpeakerHighlight(canvas, outer)
	}
	canvas.DrawRect(outer, npcDialogWidgetColor(vnFrameBorderColor))
	inset := float32(vnFrameBorder)
	inner := geometry.NewRect(left+inset, top+inset, frame.Size-inset*2, frame.Size-inset*2)
	canvas.DrawRect(inner, npcDialogWidgetColor(vnFrameFill))
	w.drawBackdrop(canvas, inner, backdropAnchor)
	if art == nil {
		return
	}
	pad := float32(vnFrameBorder + vnFramePad)
	box := geometry.NewRect(left+pad, top+pad, frame.Size-pad*2, frame.Size-pad*2)
	if box.Width() <= 0 || box.Height() <= 0 {
		return
	}
	scaled := scaleImageNearest(art, int(box.Width()), int(box.Height()), 1)
	if scaled == nil {
		return
	}
	b := scaled.Bounds()
	x := box.Min.X + (box.Width()-float32(b.Dx()))/2
	y := box.Min.Y + box.Height() - float32(b.Dy())
	canvas.DrawImage(scaled, geometry.Pt(x, y))
}

// drawSpeakerHighlight paints a ring of vnSpeakerHighlightWidth pixels just
// outside the portrait frame. The layout reserves that room inside the band.
func (w *vnBandWidget) drawSpeakerHighlight(canvas widget.Canvas, outer geometry.Rect) {
	hw := vnSpeakerHighlightRoom()
	if hw <= 0 {
		return
	}
	ring := geometry.NewRect(outer.Min.X-hw, outer.Min.Y-hw, outer.Width()+hw*2, outer.Height()+hw*2)
	canvas.DrawRect(ring, npcDialogWidgetColor(vnSpeakerHighlight))
}

func (w *vnBandWidget) Event(ctx widget.Context, raw event.Event) bool {
	if !w.IsVisible() || !w.IsEnabled() {
		return false
	}
	mouse, ok := raw.(*event.MouseEvent)
	if !ok {
		if w.child != nil {
			return w.child.Event(ctx, raw)
		}
		return false
	}
	bounds := w.Bounds()
	pos := mouse.Position
	// Overlay events are in band-local space. After SetContent the widget may
	// not have been laid out yet, or Bounds may still be in screen space.
	if bounds.IsEmpty() || !bounds.Contains(pos) {
		bounds = geometry.NewRect(0, 0, w.layout.Band.Width, w.layout.Band.Height)
		if !bounds.Contains(pos) {
			if w.hoverChoice != -1 {
				w.hoverChoice = -1
			}
			return false
		}
	}
	local := pos.Sub(bounds.Min)
	sx, sy := vnBandLocalScale(bounds.Width(), bounds.Height(), w.layout.Band.Width, w.layout.Band.Height)
	originX := float32(int(w.layout.Band.Margin))
	originY := float32(int(w.layout.Top))
	x, y := vnPointerToLayout(local.X, local.Y, sx, sy, originX, originY)
	inBand := vnPointerInBand(w.layout, x, y)
	choice, hitChoice := -1, false
	if w.dialog.action == npcDialogActionMenu {
		choice, hitChoice = vnHitChoice(vnFooterForBand(w.layout, len(w.dialog.options), false), x, y)
	}
	if mouse.MouseType == event.MouseMove || mouse.MouseType == event.MouseEnter {
		if w.hoverChoice != choice {
			w.hoverChoice = choice
			w.SetNeedsRedraw(true)
		}
		if hitChoice {
			return true
		}
		if w.child != nil && w.child.Event(ctx, raw) {
			return true
		}
		return inBand
	}
	if mouse.MouseType == event.MouseLeave {
		if w.hoverChoice != -1 {
			w.hoverChoice = -1
			w.SetNeedsRedraw(true)
		}
		return false
	}
	if mouse.MouseType == event.MousePress && mouse.Button == event.ButtonLeft {
		if hitChoice {
			// Keyboard number keys already select during the typewriter.
			// A click on a choice does the same after finishing any leftover text.
			if w.dialog.vnIsRevealing() {
				w.dialog.vnCompleteTypewriter()
			}
			w.dialog.menuRow = choice
			w.dialog.narrationHook().Stop()
			w.dialog.chooseSelected(w.dialog.vnLiveContext(w.ctx))
			return true
		}
		if w.dialog.isInputAction() && w.child != nil && w.child.Event(ctx, raw) {
			return true
		}
		if inBand {
			w.dialog.vnClickBand(w.dialog.vnLiveContext(w.ctx))
			return true
		}
	}
	if inBand {
		if w.child != nil {
			w.child.Event(ctx, raw)
		}
		return true
	}
	return false
}

func (w *vnBandWidget) drawChoices(canvas widget.Canvas, bounds geometry.Rect) {
	if w.dialog == nil || w.dialog.action != npcDialogActionMenu || len(w.dialog.options) == 0 {
		return
	}
	sx, sy := vnBandLocalScale(bounds.Width(), bounds.Height(), w.layout.Band.Width, w.layout.Band.Height)
	footer := vnFooterForBand(w.layout, len(w.dialog.options), false)
	for i, option := range w.dialog.options {
		rect, ok := footer.ButtonRect(i)
		if !ok {
			continue
		}
		box := geometry.NewRect(
			bounds.Min.X+(rect.Left-w.layout.Band.Margin)*sx,
			bounds.Min.Y+(rect.Top-w.layout.Top)*sy,
			rect.Width*sx,
			rect.Height*sy,
		)
		if box.Width() <= 0 || box.Height() <= 0 {
			continue
		}
		fill := vnChoiceFill
		accent := i == w.dialog.menuRow || (w.hoverChoice >= 0 && i == w.hoverChoice)
		if accent {
			fill = vnChoiceFocusFill
		}
		canvas.DrawRect(box, npcDialogWidgetColor(fill))
		border := vnFrameBorderColor
		if accent {
			border = vnFrameAccent
		}
		if stroker, ok := canvas.(interface {
			StrokeRect(geometry.Rect, widget.Color, float32)
		}); ok {
			stroker.StrokeRect(box, npcDialogWidgetColor(border), vnInputBorderW)
		}
		label := vnChoiceHintLabel(i, npcDialogRunsPlainText(npcDialogTextRuns(option, npcDialogTextColor)))
		pad := float32(vnTextPad)
		textWidth := box.Width() - pad*2
		if textWidth < 0 {
			textWidth = 0
		}
		textBox := geometry.NewRect(box.Min.X+pad, box.Min.Y, textWidth, box.Height())
		rotheme.DrawText(canvas, trimRunes(label, 40), textBox, rotheme.Default.Typography.TextSize, npcDialogWidgetColor(npcDialogTextColor), false, widget.TextAlignLeft) // theme:ok choice label length limit
	}
}

func scaleImageNearest(src image.Image, boxW, boxH int, alpha float32) image.Image {
	if src == nil || boxW <= 0 || boxH <= 0 {
		return nil
	}
	sb := src.Bounds()
	artW, artH := sb.Dx(), sb.Dy()
	if artW <= 0 || artH <= 0 {
		return nil
	}
	scale := vnPortraitScale(float32(artW), float32(artH), float32(minInt(boxW, boxH)))
	if scale <= 0 {
		return nil
	}
	dstW := int(float32(artW)*scale + 0.5) // theme:ok nearest-neighbour rounding
	dstH := int(float32(artH)*scale + 0.5) // theme:ok nearest-neighbour rounding
	if dstW < 1 {
		dstW = 1
	}
	if dstH < 1 {
		dstH = 1
	}
	if dstW > boxW {
		dstW = boxW
	}
	if dstH > boxH {
		dstH = boxH
	}
	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))
	for y := 0; y < dstH; y++ {
		srcY := sb.Min.Y + int(float32(y)/scale)
		if srcY >= sb.Max.Y {
			srcY = sb.Max.Y - 1
		}
		for x := 0; x < dstW; x++ {
			srcX := sb.Min.X + int(float32(x)/scale)
			if srcX >= sb.Max.X {
				srcX = sb.Max.X - 1
			}
			c := color.NRGBAModel.Convert(src.At(srcX, srcY)).(color.NRGBA)
			if alpha < 1 {
				c.A = uint8(float32(c.A) * alpha)
			}
			dst.SetNRGBA(x, y, c)
		}
	}
	return dst
}
