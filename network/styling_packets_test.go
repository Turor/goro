package network

import (
	"bytes"
	"testing"
)

// Fixtures are PACKET_CZ_REQ_STYLE_CHANGE2 / PACKET_CZ_REQ_STYLE_CHANGE /
// PACKET_ZC_STYLE_CHANGE_RES from Hercules packets_struct.h, packed little endian.
func TestBuildStyleChange2MatchesHerculesStruct(t *testing.T) {
	got := BuildStyleChange2Packet(StyleChangeRequest{
		HeadPalette: 3, HeadStyle: 24, BodyPalette: 1,
		TopAccessory: 2, MidAccessory: 0, BottomAccessory: 1, BodyStyle: 0,
	})
	want := []byte{
		0xfc, 0x0a, // PacketType 0x0afc
		0x03, 0x00, // HeadPalette
		0x18, 0x00, // HeadStyle
		0x01, 0x00, // BodyPalette
		0x02, 0x00, // TopAccessory
		0x00, 0x00, // MidAccessory
		0x01, 0x00, // BottomAccessory
		0x00, 0x00, // BodyStyle
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("0x0afc\n got %x\nwant %x", got, want)
	}
	table := PacketLengths20250716()
	if table[PacketCZReqStyleChange2] != len(got) {
		t.Fatalf("0x0afc table length %d, built %d", table[PacketCZReqStyleChange2], len(got))
	}
	if table[PacketZCStyleChangeRes] != styleChangeRes {
		t.Fatalf("0x0a47 table length %d", table[PacketZCStyleChangeRes])
	}
}

func TestBuildStyleChangeMatchesHerculesStruct(t *testing.T) {
	got := BuildStyleChangePacket(StyleChangeRequest{HeadPalette: 8, HeadStyle: 42, BodyPalette: 7, TopAccessory: 3, MidAccessory: 7, BottomAccessory: 1, BodyStyle: 2})
	want := []byte{0x46, 0x0a, 0x08, 0x00, 0x2a, 0x00, 0x07, 0x00, 0x03, 0x00, 0x07, 0x00, 0x01, 0x00}
	if !bytes.Equal(got, want) {
		t.Fatalf("0x0a46\n got %x\nwant %x", got, want)
	}
}

func TestParseStyleChangeRes(t *testing.T) {
	for _, tc := range []struct {
		data []byte
		flag int8
	}{
		{[]byte{0x47, 0x0a, 0x00}, StyleChangeSuccess},
		{[]byte{0x47, 0x0a, 0x01}, StyleChangeFailure},
	} {
		flag, ok, err := ParseStyleChangeRes(Packet{ID: PacketZCStyleChangeRes, Data: tc.data})
		if err != nil || !ok || flag != tc.flag {
			t.Fatalf("parse %x: flag=%d ok=%t err=%v", tc.data, flag, ok, err)
		}
	}
	if _, ok, _ := ParseStyleChangeRes(Packet{ID: PacketZCReformAck, Data: []byte{0, 0, 0}}); ok {
		t.Fatal("other packet id parsed")
	}
	if _, _, err := ParseStyleChangeRes(Packet{ID: PacketZCStyleChangeRes, Data: []byte{0x47, 0x0a}}); err == nil {
		t.Fatal("short packet accepted")
	}
}

func TestStyleChangeRequestEmpty(t *testing.T) {
	if !(StyleChangeRequest{}).Empty() || (StyleChangeRequest{HeadStyle: 1}).Empty() {
		t.Fatal("Empty")
	}
}
