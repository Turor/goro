package network

import (
	"encoding/binary"
	"testing"
)

// Fixtures follow Hercules packets_struct.h layouts for PACKETVER 20250716
// (main client): PACKET_ZC_WHISPER (0x09DE) and packet_wis_end (0x09DF).

func TestParseWhisperMessage0x09DE(t *testing.T) {
	const nameLen = 24
	const header = 2 + 2 + 4 + nameLen + 1 // sizeof(struct PACKET_ZC_WHISPER)
	msg := "hello from kgap\x00"
	data := make([]byte, header+len(msg))
	binary.LittleEndian.PutUint16(data[0:2], PacketZCWhisper2)
	binary.LittleEndian.PutUint16(data[2:4], uint16(len(data)))
	binary.LittleEndian.PutUint32(data[4:8], 150001)
	copy(data[8:32], []byte("KgapSender"))
	data[32] = 1
	copy(data[33:], []byte(msg))

	p := Packet{ID: PacketZCWhisper2, Data: data}
	checkPacketLen20250716(t, p)

	got, ok, err := ParseWhisperMessage(p)
	if err != nil || !ok {
		t.Fatalf("parse: ok=%v err=%v", ok, err)
	}
	if got.Sender != "KgapSender" || got.Message != "hello from kgap" || got.SenderGID != 150001 || !got.IsAdmin {
		t.Fatalf("whisper = %+v", got)
	}

	// The 2008-era offsets would swallow senderGID into the name. This is
	// why 0x09DE cannot share the 0x0097 parser body.
	legacy, _, _ := ParseWhisperMessage(Packet{ID: PacketZCWhisper, Data: data})
	if legacy.Sender == "KgapSender" || legacy.Message == "hello from kgap" {
		t.Fatalf("legacy offsets unexpectedly matched: %+v", legacy)
	}

	if _, ok, err := ParseWhisperMessage(Packet{ID: PacketZCWhisper2, Data: data[:32]}); ok || err == nil {
		t.Fatal("short 0x09DE accepted")
	}

	badLen := append([]byte(nil), data...)
	binary.LittleEndian.PutUint16(badLen[2:4], uint16(len(data)+4))
	if _, ok, err := ParseWhisperMessage(Packet{ID: PacketZCWhisper2, Data: badLen}); ok || err == nil {
		t.Fatal("mismatched 0x09DE length accepted")
	}

	empty := make([]byte, header)
	binary.LittleEndian.PutUint16(empty[0:2], PacketZCWhisper2)
	binary.LittleEndian.PutUint16(empty[2:4], uint16(len(empty)))
	copy(empty[8:32], []byte("Quiet"))
	got, ok, err = ParseWhisperMessage(Packet{ID: PacketZCWhisper2, Data: empty})
	if err != nil || !ok || got.Sender != "Quiet" || got.Message != "" || got.IsAdmin || got.SenderGID != 0 {
		t.Fatalf("empty message: %+v ok=%v err=%v", got, ok, err)
	}
}

func TestParseWhisperAck0x09DF(t *testing.T) {
	data := make([]byte, 7)
	binary.LittleEndian.PutUint16(data[0:2], PacketZCAckWhisper2)
	data[2] = 1 // target not logged in
	binary.LittleEndian.PutUint32(data[3:7], 2000105)

	p := Packet{ID: PacketZCAckWhisper2, Data: data}
	checkPacketLen20250716(t, p)

	got, ok, err := ParseWhisperAck(p)
	if err != nil || !ok {
		t.Fatalf("parse: ok=%v err=%v", ok, err)
	}
	if got.Result != 1 || got.AID != 2000105 {
		t.Fatalf("ack = %+v", got)
	}

	success := append([]byte(nil), data...)
	success[2] = 0
	got, ok, err = ParseWhisperAck(Packet{ID: PacketZCAckWhisper2, Data: success})
	if err != nil || !ok || got.Result != 0 {
		t.Fatalf("success ack = %+v ok=%v err=%v", got, ok, err)
	}

	if _, ok, err := ParseWhisperAck(Packet{ID: PacketZCAckWhisper2, Data: data[:3]}); ok || err == nil {
		t.Fatal("short 0x09DF accepted")
	}
	// 0x0098 can read result from the same offset (byte 2) but has no AID.
	legacy, ok, err := ParseWhisperAck(Packet{ID: PacketZCAckWhisper, Data: data})
	if err != nil || !ok || legacy.Result != 1 || legacy.AID != 0 {
		t.Fatalf("legacy ack = %+v ok=%v err=%v", legacy, ok, err)
	}
	if _, ok, err := ParseWhisperAck(Packet{ID: 0x00D4, Data: data}); ok || err != nil {
		t.Fatalf("unrelated packet accepted: ok=%v err=%v", ok, err)
	}
}
