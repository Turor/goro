package ui

import (
	"testing"

	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/uitest"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/network"
)

func TestVNHitChoiceUsesLayoutRectsAndScale(t *testing.T) {
	layout := vnBandLayoutFor(1024, 768)
	footer := vnFooterForBand(layout, 4, false)
	rect, ok := footer.ButtonRect(1)
	if !ok || rect.Width <= 0 || rect.Height <= 0 {
		t.Fatal("expected a hit rect for option 2")
	}
	cx, cy := rect.Left+rect.Width/2, rect.Top+rect.Height/2
	if got, hit := vnHitChoice(footer, cx, cy); !hit || got != 1 {
		t.Fatalf("center of option 2 hit %d ok=%t, want 1", got, hit)
	}
	if _, hit := vnHitChoice(footer, rect.Left-1, cy); hit {
		t.Fatal("a point left of option 2 should miss")
	}

	scaleX, scaleY := vnBandLocalScale(layout.Band.Width*2, layout.Band.Height*2, layout.Band.Width, layout.Band.Height)
	if scaleX != 2 || scaleY != 2 {
		t.Fatalf("scale = %v, %v, want 2, 2", scaleX, scaleY)
	}
	localX := (cx - layout.Band.Margin) * scaleX
	localY := (cy - layout.Top) * scaleY
	x, y := vnPointerToLayout(localX, localY, scaleX, scaleY, layout.Band.Margin, layout.Top)
	if got, hit := vnHitChoice(footer, x, y); !hit || got != 1 {
		t.Fatalf("scaled centre of option 2 hit %d ok=%t, want 1 (mapped to %.1f, %.1f)", got, hit, x, y)
	}
	if !vnPointerInBand(layout, cx, cy) {
		t.Fatal("option 2 should sit inside the band")
	}
	if vnPointerInBand(layout, 10, 10) {
		t.Fatal("the top-left of the screen is not the dialog band")
	}
}

func openOpinionatedMenu(t *testing.T, options ...string) (Context, *Manager, *NPCDialog) {
	t.Helper()
	ctx, manager, app, _ := opinionatedDialogCtx(t)
	var dialog NPCDialog
	dialog.Apply(network.NPCDialog{Kind: network.NPCDialogSay, NPCID: 42, Message: "How can I help you today?"})
	dialog.Apply(network.NPCDialog{Kind: network.NPCDialogMenu, NPCID: 42, Options: options})
	dialog.Update(ctx)
	app.Frame()
	app.Window().DrawTo(&uitest.MockCanvas{})
	if !dialog.vnWindow.IsOpen() || len(manager.overlays) != 1 {
		t.Fatal("expected a published visual-novel band")
	}
	return ctx, manager, &dialog
}

func vnOptionScreenCenter(t *testing.T, index, optionCount int) (x, y int) {
	t.Helper()
	layout := vnBandLayoutFor(1024, 768)
	footer := vnFooterForBand(layout, optionCount, false)
	rect, ok := footer.ButtonRect(index)
	if !ok {
		t.Fatalf("no button rect for option %d", index)
	}
	return int(rect.Left + rect.Width/2), int(rect.Top + rect.Height/2)
}

func vnMouse(t event.MouseEventType, x, y int, press bool) *event.MouseEvent {
	p := geometry.Pt(float32(x), float32(y))
	button := event.ButtonNone
	state := event.ButtonState(0)
	if t == event.MousePress || (t == event.MouseRelease && press) {
		button = event.ButtonLeft
	}
	if t == event.MousePress {
		state = event.ButtonStateLeft
	}
	if t == event.MouseRelease {
		button = event.ButtonLeft
		state = 0
	}
	return event.NewMouseEvent(t, button, state, p, p, event.ModNone)
}

func vnBandFromOverlay(t *testing.T, manager *Manager) *vnBandWidget {
	t.Helper()
	if manager == nil || len(manager.overlays) == 0 {
		t.Fatal("no published overlays")
	}
	overlay, ok := manager.overlays[0].(*positionedOverlay)
	if !ok {
		t.Fatalf("overlay type %T, want *positionedOverlay", manager.overlays[0])
	}
	band, ok := overlay.child.(*vnBandWidget)
	if !ok {
		t.Fatalf("overlay child type %T, want *vnBandWidget", overlay.child)
	}
	return band
}

func TestOpinionatedMenuPointerSelectsAChoice(t *testing.T) {
	ctx, manager, app, _ := opinionatedDialogCtx(t)
	client, server := newIdentifyTestConnection(t)
	ctx.Network = client
	var dialog NPCDialog
	dialog.Apply(network.NPCDialog{Kind: network.NPCDialogSay, NPCID: 42, Message: "How can I help you today?"})
	dialog.Apply(network.NPCDialog{Kind: network.NPCDialogMenu, NPCID: 42, Options: []string{"Save", "Use Storage", "Teleport service", "Cancel"}})
	dialog.Update(ctx)
	app.Frame()
	app.Window().DrawTo(&uitest.MockCanvas{})
	if !dialog.vnWindow.IsOpen() {
		t.Fatal("expected a published visual-novel band")
	}

	x, y := vnOptionScreenCenter(t, 1, 4)
	if !manager.PointerBlocked(x, y) {
		t.Fatalf("choice at %d,%d should block the world pointer", x, y)
	}
	if !manager.root.Event(widget.NewContext(), vnMouse(event.MouseMove, x, y, false)) {
		t.Fatal("hover over a choice should be consumed")
	}
	band := vnBandFromOverlay(t, manager)
	if band.hoverChoice != 1 {
		t.Fatalf("hoverChoice = %d, want 1 (Use Storage)", band.hoverChoice)
	}
	if !manager.root.Event(widget.NewContext(), vnMouse(event.MousePress, x, y, true)) {
		t.Fatal("clicking a choice should be consumed")
	}
	readIdentifyTestPacket(t, server, network.BuildNPCMenuChoicePacket(42, 2))
	assertNoIdentifyTestPackets(t, client, server)
}

func TestOpinionatedMenuPointerDoesNotFallThrough(t *testing.T) {
	_, manager, _ := openOpinionatedMenu(t, "Kafra", "Leave")
	layout := vnBandLayoutFor(1024, 768)
	insideX := int(layout.WindowLeft + layout.WindowWidth/2)
	insideY := int(layout.Top + 20)
	if !manager.PointerBlocked(insideX, insideY) {
		t.Fatal("a click on the text box should be blocked from the world")
	}
	x, y := vnOptionScreenCenter(t, 0, 2)
	if !manager.PointerBlocked(x, y) {
		t.Fatal("a click on a choice should be blocked from the world")
	}
	if manager.PointerBlocked(20, 20) {
		t.Fatal("the world should still receive clicks outside the band")
	}
	if !manager.root.Event(widget.NewContext(), vnMouse(event.MousePress, insideX, insideY, true)) {
		t.Fatal("a click on the text box should be consumed by the band")
	}
}

func TestOpinionatedTextBoxClickCompletesThenAdvances(t *testing.T) {
	ctx, manager, app, _ := opinionatedDialogCtx(t)
	client, server := newIdentifyTestConnection(t)
	ctx.Network = client
	var dialog NPCDialog
	dialog.Apply(network.NPCDialog{Kind: network.NPCDialogSay, NPCID: 7, Message: "A long lecture about the swordsman class."})
	dialog.Apply(network.NPCDialog{Kind: network.NPCDialogNext, NPCID: 7})
	dialog.Update(ctx)
	app.Frame()
	app.Window().DrawTo(&uitest.MockCanvas{})
	if !dialog.vnIsRevealing() {
		t.Fatal("expected a typewriter reveal")
	}
	layout := vnBandLayoutFor(1024, 768)
	x := int(layout.WindowLeft + layout.WindowWidth/2)
	y := int(layout.Top + 24)
	if !manager.root.Event(widget.NewContext(), vnMouse(event.MousePress, x, y, true)) {
		t.Fatal("first click on the text box should be consumed")
	}
	if dialog.vnIsRevealing() {
		t.Fatal("first click should finish the text")
	}
	assertNoIdentifyTestPackets(t, client, server)
	if !manager.root.Event(widget.NewContext(), vnMouse(event.MousePress, x, y, true)) {
		t.Fatal("second click on the text box should be consumed")
	}
	readIdentifyTestPacket(t, server, network.BuildNPCNextPacket(7))
	assertNoIdentifyTestPackets(t, client, server)
}
