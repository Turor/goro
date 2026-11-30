package network

import (
	"encoding/binary"
	"testing"
)

func TestParseActorSlidePositionFromHerculesSnap(t *testing.T) {
	// clif_snap / PACKET 0x08d2: <id>.L <x>.W <y>.W, packet_len 10.
	data := make([]byte, 10)
	binary.LittleEndian.PutUint16(data[0:2], PacketZCActorSlide)
	binary.LittleEndian.PutUint32(data[2:6], 0xAABBCCDD)
	binary.LittleEndian.PutUint16(data[6:8], uint16(150))
	binary.LittleEndian.PutUint16(data[8:10], uint16(65516)) // -20 as int16

	got, ok, err := ParseActorSlidePosition(Packet{ID: PacketZCActorSlide, Data: data})
	if err != nil || !ok {
		t.Fatalf("parse: ok=%t err=%v", ok, err)
	}
	if got.ID != 0xAABBCCDD || got.X != 150 || got.Y != -20 {
		t.Fatalf("slide = %+v", got)
	}
}

func TestParseActorSlidePositionRejectsShortAndOtherIDs(t *testing.T) {
	if _, ok, err := ParseActorSlidePosition(Packet{ID: 0x01FF, Data: make([]byte, 10)}); err != nil || ok {
		t.Fatalf("jump packet should be ignored, ok=%t err=%v", ok, err)
	}
	if _, ok, err := ParseActorSlidePosition(Packet{ID: PacketZCActorSlide, Data: make([]byte, 9)}); !ok && err == nil {
		t.Fatal("short snap packet should error")
	} else if ok || err == nil {
		// want ok=false, err!=nil
		if err == nil {
			t.Fatalf("short packet ok=%t err=%v", ok, err)
		}
	}
}

func TestParseFormatStringMsgFromHercules(t *testing.T) {
	// PACKET_ZC_FORMATSTRING_MSG: type.W len.W msgId.W message[] + extra NUL from clif_msgtable_str.
	const msgID uint16 = 1815
	value := "Prontera"
	messageLen := len(value) + 1
	total := 6 + messageLen + 1
	data := make([]byte, total)
	binary.LittleEndian.PutUint16(data[0:2], PacketZCFormatStringMsg)
	binary.LittleEndian.PutUint16(data[2:4], uint16(total))
	binary.LittleEndian.PutUint16(data[4:6], msgID)
	copy(data[6:], value)
	// two trailing NULs, matching sizeof(*p)+message_len+1

	got, ok, err := ParseChatMessage(Packet{ID: PacketZCFormatStringMsg, Data: data})
	if err != nil || !ok {
		t.Fatalf("parse: ok=%t err=%v", ok, err)
	}
	if got.MessageID != int(msgID) || got.FormatArg != "Prontera" || got.Text != "" || got.HasColor {
		t.Fatalf("format string msg = %+v", got)
	}
}

func TestParseFormatStringMsgColorFromHercules(t *testing.T) {
	// PACKET_ZC_FORMATSTRING_MSG_COLOR at PACKETVER >= 20160406: color is raw RGB.
	const msgID uint16 = 42
	const rgb uint32 = 0x11223344
	value := "Fire Bolt"
	messageLen := len(value) + 1
	total := 10 + messageLen + 1
	data := make([]byte, total)
	binary.LittleEndian.PutUint16(data[0:2], PacketZCFormatStringMsgColor)
	binary.LittleEndian.PutUint16(data[2:4], uint16(total))
	binary.LittleEndian.PutUint16(data[4:6], msgID)
	binary.LittleEndian.PutUint32(data[6:10], rgb)
	copy(data[10:], value)

	got, ok, err := ParseChatMessage(Packet{ID: PacketZCFormatStringMsgColor, Data: data})
	if err != nil || !ok {
		t.Fatalf("parse: ok=%t err=%v", ok, err)
	}
	wantColor := rgbToROClientColor(rgb)
	if got.MessageID != int(msgID) || got.FormatArg != "Fire Bolt" || !got.HasColor || got.Color != wantColor {
		t.Fatalf("colored format string = %+v, want color %08x", got, wantColor)
	}
}

func TestParseServiceMessageFromHercules(t *testing.T) {
	// PACKET_ZC_DEBUGMSG: type.W len.W color.L message[] (color already RGB2BGR).
	msg := "Storage is full."
	total := 8 + len(msg) + 1
	data := make([]byte, total)
	binary.LittleEndian.PutUint16(data[0:2], PacketZCServiceMessage)
	binary.LittleEndian.PutUint16(data[2:4], uint16(total))
	binary.LittleEndian.PutUint32(data[4:8], 0x00B5FFB5)
	copy(data[8:], msg)

	got, ok, err := ParseChatMessage(Packet{ID: PacketZCServiceMessage, Data: data})
	if err != nil || !ok {
		t.Fatalf("parse: ok=%t err=%v", ok, err)
	}
	if got.Text != "Storage is full." || !got.HasColor || got.Color != 0x00B5FFB5 || !got.OverlayOnly {
		t.Fatalf("service message = %+v", got)
	}
}

func TestParseSpecialPopupFromHercules(t *testing.T) {
	data := make([]byte, 6)
	binary.LittleEndian.PutUint16(data[0:2], PacketZCSpecialPopup)
	binary.LittleEndian.PutUint32(data[2:6], 0x00000007)

	got, ok, err := ParseSpecialPopup(Packet{ID: PacketZCSpecialPopup, Data: data})
	if err != nil || !ok {
		t.Fatalf("parse: ok=%t err=%v", ok, err)
	}
	if got.ID != 7 {
		t.Fatalf("popup id = %d", got.ID)
	}
}

func TestParsePackageItemAnnounceFromHercules20250716(t *testing.T) {
	// PACKET_ZC_BROADCASTING_SPECIAL_ITEM_OBTAIN_item at MAIN 20220518+:
	// type.B ItemID.L len.B Name[24] boxItemID_len.B BoxItemID.L refineLevel_len.B refineLevel.L
	const size = 2 + 2 + 1 + 4 + 1 + 24 + 1 + 4 + 1 + 4
	data := make([]byte, size)
	binary.LittleEndian.PutUint16(data[0:2], PacketZCPackageItemAnnounce)
	binary.LittleEndian.PutUint16(data[2:4], uint16(size))
	data[4] = ItemObtainTypeBoxItem
	binary.LittleEndian.PutUint32(data[5:9], 1234)
	data[9] = 24
	copy(data[10:34], []byte("Alice"))
	data[34] = 4
	binary.LittleEndian.PutUint32(data[35:39], 5678)
	data[39] = 4
	binary.LittleEndian.PutUint32(data[40:44], 7)

	got, ok, err := ParsePackageItemAnnounce(Packet{ID: PacketZCPackageItemAnnounce, Data: data})
	if err != nil || !ok {
		t.Fatalf("parse: ok=%t err=%v", ok, err)
	}
	if got.Type != ItemObtainTypeBoxItem || got.ItemID != 1234 || got.Name != "Alice" || got.BoxItemID != 5678 || got.RefineLevel != 7 {
		t.Fatalf("announce = %+v", got)
	}
}
