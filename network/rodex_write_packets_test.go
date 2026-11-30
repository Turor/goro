package network

import (
	"encoding/binary"
	"testing"
)

// Fixtures follow the live Hercules structs at PACKETVER 20250716 (main).

func TestRodexWriteLengths20250716(t *testing.T) {
	for id, want := range map[uint16]int{0x09F0: -1, 0x0A03: 2, 0x0A04: 6, 0x0A06: 6, 0x0A07: 9, 0x0A08: 26, 0x0A12: 27, 0x0A51: 34, 0x09EE: 11, 0x0B3F: 64} {
		if got := packetLengths20250716Hercules[id]; got != want {
			t.Fatalf("0x%04X length %d, want %d", id, got, want)
		}
	}
}

func TestBuildRodexWritePackets(t *testing.T) {
	open := BuildRodexOpenWritePacket("Alice")
	if len(open) != 26 || ID(open) != 0x0a08 || string(open[2:7]) != "Alice" || open[25] != 0 {
		t.Fatalf("open write %x", open)
	}
	if c := BuildRodexCancelWritePacket(); len(c) != 2 || ID(c) != 0x0a03 {
		t.Fatalf("cancel %x", c)
	}
	// CZ_REQ_REMOVE_ITEM_MAIL { int16 type; int16 index; uint16 cnt }
	rm := BuildRodexRemoveItemPacket(7, 3)
	if len(rm) != 6 || ID(rm) != 0x0a06 || binary.LittleEndian.Uint16(rm[2:4]) != 7 || binary.LittleEndian.Uint16(rm[4:6]) != 3 {
		t.Fatalf("remove %x", rm)
	}
	// CZ_REQ_NEXT_MAIL_LIST { int16 type; int8 opentype; int64 Lower_MailID }
	next := BuildRodexNextPagePacket(0, 1234567890123)
	if len(next) != 11 || ID(next) != 0x09ee || next[2] != 0 || int64(binary.LittleEndian.Uint64(next[3:11])) != 1234567890123 {
		t.Fatalf("next %x", next)
	}
}

func TestParseRodexOpenWriteAck(t *testing.T) {
	// ZC_ACK_OPEN_WRITE_MAIL { int16 type; char receiveName[24]; int8 result }
	b := make([]byte, 27)
	binary.LittleEndian.PutUint16(b, 0x0a12)
	copy(b[2:], "Bob")
	b[26] = 1
	ack, ok, err := ParseRodexOpenWriteAck(Packet{ID: 0x0a12, Data: b})
	if err != nil || !ok || ack.Result != 1 || ack.Receiver != "Bob" {
		t.Fatalf("ack %+v ok=%t err=%v", ack, ok, err)
	}
	if _, _, err := ParseRodexOpenWriteAck(Packet{ID: 0x0a12, Data: b[:26]}); err == nil {
		t.Fatal("short packet accepted")
	}
}

func TestParseRodexRemoveAck(t *testing.T) {
	// ZC_ACK_REMOVE_ITEM_MAIL { int16 type; int8 result; int16 index; uint16 cnt; int16 weight }
	b := []byte{0x07, 0x0a, 1, 9, 0, 2, 0, 15, 0}
	ack, ok, err := ParseRodexRemoveAck(Packet{ID: 0x0a07, Data: b})
	if err != nil || !ok || ack != (RodexRemoveAck{Result: 1, Index: 9, Count: 2, Weight: 15}) {
		t.Fatalf("ack %+v ok=%t err=%v", ack, ok, err)
	}
}

func TestParseRodexCheckName(t *testing.T) {
	// ZC_CHECKNAME { int16 type; int32 CharId; int16 Class; int16 BaseLevel; char Name[24] }
	b := make([]byte, 34)
	binary.LittleEndian.PutUint16(b, 0x0a51)
	binary.LittleEndian.PutUint32(b[2:6], 150079)
	binary.LittleEndian.PutUint16(b[6:8], 5)
	binary.LittleEndian.PutUint16(b[8:10], 50)
	copy(b[10:], "kgap")
	res, ok, err := ParseRodexCheckName(Packet{ID: 0x0a51, Data: b})
	if err != nil || !ok || res.CharID != 150079 || res.Class != 5 || res.BaseLevel != 50 || res.Name != "kgap" {
		t.Fatalf("res %+v ok=%t err=%v", res, ok, err)
	}
}

func TestParseRodexAddAckWeight(t *testing.T) {
	// ZC_ACK_ADD_ITEM_RODEX (grade layout, 64 bytes): result@2 index@3 count@5
	// itemId@7 type@11 ident@12 damaged@13 cards@14 options@30 weight@55
	// favorite@57 location@58 refine@62 grade@63.
	b := make([]byte, 64)
	binary.LittleEndian.PutUint16(b, 0x0b3f)
	binary.LittleEndian.PutUint16(b[3:5], 12)
	binary.LittleEndian.PutUint16(b[5:7], 4)
	binary.LittleEndian.PutUint32(b[7:11], 501)
	binary.LittleEndian.PutUint16(b[55:57], 28)
	ack, ok, err := ParseRodexAddAck(Packet{ID: 0x0b3f, Data: b})
	if err != nil || !ok || ack.Index != 12 || ack.Count != 4 || ack.ItemID != 501 || ack.Weight != 28 {
		t.Fatalf("ack %+v ok=%t err=%v", ack, ok, err)
	}
}

func TestParseRodexNextPageList(t *testing.T) {
	// 0x09F0 uses the ZC_MAIL_LIST layout at 20170419+: type, len, IsEnd,
	// then maillistinfo {openType1 MailID8 Isread1 type1 SenderName24
	// expireDateTime4 Titlelength2 title[]}.
	title := "hi\x00"
	entry := make([]byte, 41+len(title))
	entry[0] = 0
	binary.LittleEndian.PutUint64(entry[1:9], 77)
	copy(entry[11:], "Carol")
	binary.LittleEndian.PutUint16(entry[39:41], uint16(len(title)))
	copy(entry[41:], title)
	b := append([]byte{0xf0, 0x09, 0, 0, 1}, entry...)
	binary.LittleEndian.PutUint16(b[2:4], uint16(len(b)))
	list, ok, err := ParseRodexMailList(Packet{ID: 0x09f0, Data: b})
	if err != nil || !ok || !list.NextPage || !list.End || len(list.Mail) != 1 || list.Mail[0].MailID != 77 || list.Mail[0].Sender != "Carol" || list.Mail[0].Title != "hi" {
		t.Fatalf("list %+v ok=%t err=%v", list, ok, err)
	}
}

func TestRodexMailFee(t *testing.T) {
	if got := RodexMailFee(10000, 2); got != 10000+2*2500+200 {
		t.Fatalf("fee %d", got)
	}
}
