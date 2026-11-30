package ui

import (
	"testing"

	uiapp "github.com/gogpu/ui/app"
	"github.com/gogpu/ui/uitest"
	"github.com/kivutar/goro/input"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/session"
)

func opinionatedDialogCtx(t *testing.T) (Context, *Manager, *uiapp.App, *session.Session) {
	t.Helper()
	ctx, manager, app := newWindowInstanceTest()
	sess := &session.Session{OpinionatedUI: true}
	ctx.Session = sess
	return ctx, manager, app, sess
}

func TestOpinionatedDialogUsesASingleBandInsteadOfClassicWindows(t *testing.T) {
	ctx, manager, _, _ := opinionatedDialogCtx(t)
	var dialog NPCDialog
	dialog.Apply(network.NPCDialog{Kind: network.NPCDialogSay, NPCID: 100, Message: "Welcome to Prontera."})
	dialog.Apply(network.NPCDialog{Kind: network.NPCDialogMenu, NPCID: 100, Options: []string{"Kafra", "Leave"}})
	dialog.Update(ctx)
	if !dialog.vnWindow.IsOpen() || dialog.dialogWindow.IsOpen() || dialog.menuWindow.IsOpen() {
		t.Fatal("opinionated UI should use the visual-novel band, not the classic windows")
	}
	if len(manager.overlays) != 1 {
		t.Fatalf("overlays=%d, want 1 band", len(manager.overlays))
	}
	if !dialog.HidesHUDMenu() {
		t.Fatal("open band should hide the HUD menu")
	}
}

func TestClassicDialogUnchangedWhenOpinionatedUIIsOff(t *testing.T) {
	ctx, manager, _ := newWindowInstanceTest()
	var dialog NPCDialog
	dialog.Apply(network.NPCDialog{Kind: network.NPCDialogSay, NPCID: 100, Message: "Welcome!"})
	dialog.Apply(network.NPCDialog{Kind: network.NPCDialogNext, NPCID: 100})
	dialog.Update(ctx)
	if dialog.vnWindow.IsOpen() || !dialog.dialogWindow.IsOpen() || len(manager.overlays) != 1 {
		t.Fatal("classic UI should keep the original dialog window")
	}
	if dialog.HidesHUDMenu() {
		t.Fatal("classic dialog should not hide the HUD menu")
	}
}

func TestOpinionatedMenuClickSendsTheSamePacketAsClassic(t *testing.T) {
	ctx, _, app, _ := opinionatedDialogCtx(t)
	client, server := newIdentifyTestConnection(t)
	ctx.Network = client
	var dialog NPCDialog
	dialog.Apply(network.NPCDialog{Kind: network.NPCDialogSay, NPCID: 42, Message: "Where to?"})
	dialog.Apply(network.NPCDialog{Kind: network.NPCDialogMenu, NPCID: 42, Options: []string{"Prontera", "Payon"}})
	dialog.Update(ctx)
	app.Frame()
	app.Window().DrawTo(&uitest.MockCanvas{})

	// A single click on the second choice confirms it (no classic double-click).
	dialog.menuRow = 1
	dialog.chooseSelected(ctx)
	readIdentifyTestPacket(t, server, network.BuildNPCMenuChoicePacket(42, 2))
	assertNoIdentifyTestPackets(t, client, server)
}

func TestOpinionatedTypewriterClickCompletesThenAdvances(t *testing.T) {
	ctx, _, _, _ := opinionatedDialogCtx(t)
	client, server := newIdentifyTestConnection(t)
	ctx.Network = client
	var dialog NPCDialog
	dialog.Apply(network.NPCDialog{Kind: network.NPCDialogSay, NPCID: 7, Message: "A long lecture about the swordsman class."})
	dialog.Apply(network.NPCDialog{Kind: network.NPCDialogNext, NPCID: 7})
	dialog.vnEnabled = true
	dialog.vnRestartReveal()
	if !dialog.vnIsRevealing() {
		t.Fatal("expected a typewriter reveal")
	}
	dialog.vnClickBand(ctx)
	if dialog.vnIsRevealing() {
		t.Fatal("first click should finish the text")
	}
	assertNoIdentifyTestPackets(t, client, server)
	dialog.vnClickBand(ctx)
	readIdentifyTestPacket(t, server, network.BuildNPCNextPacket(7))
	assertNoIdentifyTestPackets(t, client, server)
}

func TestOpinionatedEscapeClosesANextPageAndKeepsItClosed(t *testing.T) {
	ctx, manager, _, _ := opinionatedDialogCtx(t)
	client, server := newIdentifyTestConnection(t)
	ctx.Network = client
	var dialog NPCDialog
	dialog.Apply(network.NPCDialog{Kind: network.NPCDialogSay, NPCID: 9, Message: "Hello."})
	dialog.Apply(network.NPCDialog{Kind: network.NPCDialogNext, NPCID: 9})
	dialog.Update(ctx)
	if !dialog.Update(ctx) && !dialog.IsOpen() {
		t.Fatal("dialog should be open")
	}
	inputState := ctx.Input
	inputState.SetKey(input.KeyEscape, true)
	if !dialog.Update(ctx) {
		t.Fatal("Escape should be consumed")
	}
	readIdentifyTestPacket(t, server, network.BuildNPCClosePacket(9))
	if dialog.IsOpen() || len(manager.overlays) != 0 {
		t.Fatal("Escape should close the band")
	}
	inputState.SetKey(input.KeyEscape, false)
	inputState.EndFrame()
	dialog.Apply(network.NPCDialog{Kind: network.NPCDialogSay, NPCID: 9, Message: "Still talking."})
	dialog.Apply(network.NPCDialog{Kind: network.NPCDialogNext, NPCID: 9})
	dialog.Update(ctx)
	if dialog.IsOpen() || len(manager.overlays) != 0 {
		t.Fatal("later pages of the same script should stay hidden")
	}
	assertNoIdentifyTestPackets(t, client, server)

	dialog.ClearHeldClosed()
	dialog.Apply(network.NPCDialog{Kind: network.NPCDialogSay, NPCID: 9, Message: "New talk."})
	dialog.Update(ctx)
	if !dialog.IsOpen() {
		t.Fatal("a new conversation after ClearHeldClosed should show")
	}
}

func TestOpinionatedEscapeCancelsInputWithEmptyOrZero(t *testing.T) {
	ctx, _, _, _ := opinionatedDialogCtx(t)
	client, server := newIdentifyTestConnection(t)
	ctx.Network = client
	var dialog NPCDialog
	dialog.Apply(network.NPCDialog{Kind: network.NPCDialogNumberInput, NPCID: 3})
	dialog.Update(ctx)
	if !dialog.vnCancel(ctx) {
		t.Fatal("cancel should be handled")
	}
	readIdentifyTestPacket(t, server, network.BuildNPCNumberInputPacket(3, 0))
	assertNoIdentifyTestPackets(t, client, server)

	dialog.ClearHeldClosed()
	dialog.Apply(network.NPCDialog{Kind: network.NPCDialogStringInput, NPCID: 3})
	dialog.Update(ctx)
	if !dialog.vnCancel(ctx) {
		t.Fatal("text cancel should be handled")
	}
	readIdentifyTestPacket(t, server, network.BuildNPCStringInputPacket(3, ""))
	assertNoIdentifyTestPackets(t, client, server)
}

func TestOpinionatedLiveToggleRebuildsTheDialog(t *testing.T) {
	ctx, _, _, sess := opinionatedDialogCtx(t)
	var dialog NPCDialog
	dialog.Apply(network.NPCDialog{Kind: network.NPCDialogSay, NPCID: 1, Message: "Hi."})
	dialog.Apply(network.NPCDialog{Kind: network.NPCDialogClose, NPCID: 1})
	dialog.Update(ctx)
	if !dialog.vnWindow.IsOpen() || dialog.dialogWindow.IsOpen() {
		t.Fatal("expected the visual-novel band")
	}
	sess.OpinionatedUI = false
	dialog.Update(ctx)
	if dialog.vnWindow.IsOpen() || !dialog.dialogWindow.IsOpen() {
		t.Fatal("turning the setting off should restore the classic window")
	}
	sess.OpinionatedUI = true
	dialog.Update(ctx)
	if !dialog.vnWindow.IsOpen() || dialog.dialogWindow.IsOpen() {
		t.Fatal("turning the setting on should restore the band")
	}
}

func TestOpinionatedChoiceKeysPickOptionOne(t *testing.T) {
	ctx, _, _, _ := opinionatedDialogCtx(t)
	client, server := newIdentifyTestConnection(t)
	ctx.Network = client
	var dialog NPCDialog
	dialog.Apply(network.NPCDialog{Kind: network.NPCDialogMenu, NPCID: 8, Options: []string{"Yes", "No"}})
	dialog.Update(ctx)
	ctx.Input.SetKey(input.Key1, true)
	if !dialog.Update(ctx) {
		t.Fatal("digit key should be consumed")
	}
	readIdentifyTestPacket(t, server, network.BuildNPCMenuChoicePacket(8, 1))
}
