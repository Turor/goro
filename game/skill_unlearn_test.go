package game

import (
	"encoding/binary"
	"strings"
	"testing"
	"time"

	"github.com/kivutar/goro/game/actors"
	"github.com/kivutar/goro/network"
)

func featuresPacket(flags uint32) network.Packet {
	data := make([]byte, 6)
	binary.LittleEndian.PutUint16(data[0:2], 0x0EF1)
	binary.LittleEndian.PutUint32(data[2:6], flags)
	return network.Packet{ID: 0x0EF1, Data: data}
}

func TestTuroranFeaturePacketsCombineAndResetOnMapEnter(t *testing.T) {
	ctx := chatShortcutTestContext(t)
	m := NewWorldMode()
	m.handleNetworkPacket(ctx, featuresPacket(network.TuroranFeatureItemMarks), time.Now())
	m.handleNetworkPacket(ctx, featuresPacket(network.TuroranFeatureSkillUnlearn), time.Now())
	want := network.TuroranFeatureItemMarks | network.TuroranFeatureSkillUnlearn
	if got := ctx.Session.TuroranFeatures; got != want {
		t.Fatalf("features = %#x, want %#x", got, want)
	}
	actors.ApplyMapAcceptEnter(ctx, network.MapAcceptEnter{})
	if got := ctx.Session.TuroranFeatures; got != 0 {
		t.Fatalf("features after a map server accepted the character = %#x, want 0", got)
	}
}

func TestSkillUnlearnResultGoesToChat(t *testing.T) {
	ctx := chatShortcutTestContext(t)
	m := NewWorldMode()
	data := []byte{0xE6, 0x0E, 0x05, 0x00, byte(network.SkillUnlearnRequired), 5, 0x07, 0x00}
	if next, stop := m.handleNetworkPacket(ctx, network.Packet{ID: network.PacketZCTuroranSkillUnlearnResult, Data: data}, time.Now()); next != nil || stop {
		t.Fatal("unlearn result stopped the frame")
	}
	messages := m.ui.console.Messages()
	if len(messages) == 0 || !strings.Contains(messages[len(messages)-1].Text, "needs it at Lv 5") {
		t.Fatalf("chat = %+v, want the refusal", messages)
	}
}
