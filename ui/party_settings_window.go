package ui

import (
	"strconv"

	"github.com/gogpu/ui/core/checkbox"
	"github.com/gogpu/ui/core/radio"
	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/glog"
	"github.com/kivutar/goro/ui/rotheme"
)

type PartySettingsWindow struct {
	Window
	expShare      uint32
	itemPickup    uint8
	itemDivision  uint8
	refuseInvites bool
}

func (w *PartySettingsWindow) Open(ctx Context) {
	w.EnsureWindow(partySettingsW, partySettingsHeight())
	w.ctx = ctx
	party := sessionParty(ctx.Session)
	w.expShare = party.ExpShare
	w.itemPickup = party.ItemPickup
	w.itemDivision = party.ItemDivision
	w.refuseInvites = party.RefuseInvites
	w.Window.Open(ctx, w.widgetTree(ctx))
	w.bindLayoutReload()
	w.Publish(ctx)
}

func (w *PartySettingsWindow) bindLayoutReload() {
	w.claimLayoutReload(func() {
		w.SetSize(partySettingsW, partySettingsHeight())
		w.SetContent(w.widgetTree(w.ctx))
	})
}

func (w *PartySettingsWindow) Update(ctx Context) bool {
	w.EnsureWindow(partySettingsW, partySettingsHeight())
	w.ctx = ctx
	if !w.IsOpen() {
		return false
	}
	consumed := w.Window.Update(ctx)
	w.Publish(ctx)
	return consumed
}

func (w *PartySettingsWindow) Rebind(ctx Context) {
	if !w.IsOpen() {
		return
	}
	w.ctx = ctx
	w.SetSize(partySettingsW, partySettingsHeight())
	w.bindLayoutReload()
	w.RebindContent(ctx, w.widgetTree(ctx))
}

func (w *PartySettingsWindow) widgetTree(ctx Context) widget.Widget {
	return Win(
		Title("Party Settings"),
		CloseButton(true),
		OnClose(w.Close),
		Size(float32(partySettingsW), float32(partySettingsHeight())),
		Content(
			primitives.Box(
				rotheme.Label("EXP"),
				rotheme.Radio(
					radio.Items(
						radio.ItemDef{Value: "0", Label: "Each Take"},
						radio.ItemDef{Value: "1", Label: "Even Share"},
					),
					radio.Selected(strconv.Itoa(int(w.expShare))),
					radio.OnChange(func(value string) {
						w.expShare = parsePartySettingUint32(value)
					}),
				),
				rotheme.Checkbox(
					checkbox.Checked(w.itemPickup != 0),
					checkbox.LabelOpt("Shared item pickup"),
					checkbox.OnToggle(func(enabled bool) {
						if enabled {
							w.itemPickup = 1
						} else {
							w.itemPickup = 0
						}
					}),
				),
				rotheme.Checkbox(
					checkbox.Checked(w.itemDivision != 0),
					checkbox.LabelOpt("Shared item loot"),
					checkbox.OnToggle(func(enabled bool) {
						if enabled {
							w.itemDivision = 1
						} else {
							w.itemDivision = 0
						}
					}),
				),
				rotheme.Checkbox(
					checkbox.Checked(w.refuseInvites),
					checkbox.LabelOpt("Refuse party invites"),
					checkbox.OnToggle(func(enabled bool) {
						w.refuseInvites = enabled
					}),
				),
			).
				Padding(float32(partySettingsPad)).
				Gap(float32(partySettingsGap)),
		),
		Footer(
			primitives.Expanded(primitives.Box()),
			rotheme.Button("OK", func() {
				w.apply(ctx)
			}),
			rotheme.Button("Cancel", w.Close),
		),
	)
}

func (w *PartySettingsWindow) apply(ctx Context) {
	if ctx.Session != nil {
		ctx.Session.Party.ExpShare = w.expShare
		ctx.Session.Party.ItemPickup = w.itemPickup
		ctx.Session.Party.ItemDivision = w.itemDivision
		ctx.Session.Party.RefuseInvites = w.refuseInvites
	}
	if ctx.Network != nil {
		if err := ctx.Network.SendPartyChangeOption(w.expShare, w.itemPickup, w.itemDivision); err != nil {
			glog.Warnf("party settings failed: %v", err)
		}
		if err := ctx.Network.SendPartyInviteConfig(w.refuseInvites); err != nil {
			glog.Warnf("party invite settings failed: %v", err)
		}
	}
	w.Window.Close()
}

func parsePartySettingUint32(value string) uint32 {
	n, err := strconv.Atoi(value)
	if err != nil || n < 0 {
		return 0
	}
	return uint32(n)
}

func parsePartySettingUint8(value string) uint8 {
	n, err := strconv.Atoi(value)
	if err != nil || n <= 0 {
		return 0
	}
	return 1
}
