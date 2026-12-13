package network

import (
	"bytes"
	"testing"
)

func TestSkillUnlearnPackets(t *testing.T) {
	if got, want := BuildSkillUnlearnPacket(0x0005), []byte{0xE5, 0x0E, 0x05, 0x00}; !bytes.Equal(got, want) {
		t.Fatalf("request = % x, want % x", got, want)
	}
	raw := []byte{0xE6, 0x0E, 0x05, 0x00, byte(SkillUnlearnRequired), 5, 0x07, 0x00}
	result, ok, err := ParseSkillUnlearnResult(Packet{ID: PacketZCTuroranSkillUnlearnResult, Data: raw})
	if err != nil || !ok {
		t.Fatalf("parse = %v, %v", ok, err)
	}
	if result != (SkillUnlearnResult{SkillID: 5, Result: SkillUnlearnRequired, Level: 5, Blocker: 7}) {
		t.Fatalf("result = %+v", result)
	}
	if _, _, err := ParseSkillUnlearnResult(Packet{ID: PacketZCTuroranSkillUnlearnResult, Data: raw[:6]}); err == nil {
		t.Fatal("short packet parsed")
	}
	if _, ok, _ := ParseSkillUnlearnResult(Packet{ID: 0x0EE5, Data: raw}); ok {
		t.Fatal("parsed another opcode")
	}
	if got := PacketLengthsForClientDate(20250716)[PacketZCTuroranSkillUnlearnResult]; got != 8 {
		t.Fatalf("framer length of 0x0EE6 = %d, want 8", got)
	}
}
