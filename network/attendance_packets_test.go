package network

import (
	"encoding/binary"
	"testing"
)

// Byte fixtures are packed to match Hercules 20250716 structs in
// packets_struct.h: PACKET_CZ_OPEN_UI, PACKET_ZC_UI_OPEN (0x0ae2),
// PACKET_CZ attendance reward (0x0aef), and PACKET_ZC_UI_ACTION (0x0af0).

func TestCZOpenUIAttendanceFixture(t *testing.T) {
	// struct PACKET_CZ_OPEN_UI { int16 PacketType; int8 UIType; } // 0x0a68, 3 bytes
	got := BuildOpenUIPacket(CZUITypeAttendance)
	if len(got) != 3 {
		t.Fatalf("len=%d want 3", len(got))
	}
	if binary.LittleEndian.Uint16(got[0:2]) != PacketCZOpenUI || PacketCZOpenUI != 0x0a68 {
		t.Fatalf("id=0x%04x", binary.LittleEndian.Uint16(got[0:2]))
	}
	if got[2] != CZUITypeAttendance || CZUITypeAttendance != 5 {
		t.Fatalf("UIType=%d want CZ attendance 5", got[2])
	}
}

func TestCZAttendanceRewardFixture(t *testing.T) {
	// PACKET_CZ_REQ_CHECK_ATTENDANCE / 0x0aef is PacketType only, 2 bytes
	got := BuildAttendanceRewardPacket()
	if len(got) != 2 {
		t.Fatalf("len=%d want 2", len(got))
	}
	if binary.LittleEndian.Uint16(got[0:2]) != PacketCZAttendanceReward || PacketCZAttendanceReward != 0x0aef {
		t.Fatalf("id=0x%04x", binary.LittleEndian.Uint16(got[0:2]))
	}
}

func TestZCUIOpenAttendanceFixture(t *testing.T) {
	// struct PACKET_ZC_UI_OPEN { int16 PacketType; int8 UIType; int32 data; } // 0x0ae2, 7 bytes
	// Attendance open payload is attendance_count * 10 + claimed.
	const count, claimed = 3, 1
	data := make([]byte, 7)
	binary.LittleEndian.PutUint16(data[0:2], PacketZCUIOpen)
	data[2] = UITypeAttendance
	binary.LittleEndian.PutUint32(data[3:7], uint32(count*10+claimed))
	if PacketZCUIOpen != 0x0ae2 {
		t.Fatalf("ZC_UI_OPEN id 0x%04x", PacketZCUIOpen)
	}
	if UITypeAttendance != 7 {
		t.Fatalf("ZC attendance UIType %d want 7", UITypeAttendance)
	}
	got, ok, err := ParseUIOpen(Packet{ID: PacketZCUIOpen, Data: data})
	if err != nil || !ok {
		t.Fatalf("parse: ok=%t err=%v", ok, err)
	}
	if got.Type != UITypeAttendance || got.Data != int64(count*10+claimed) {
		t.Fatalf("got %+v", got)
	}
}

func TestZCUIActionAttendanceClaimFixture(t *testing.T) {
	// struct PACKET_ZC_UI_ACTION { int16 PacketType; int32 UIType; int32 data; } // 0x0af0, 10 bytes
	// After a successful claim, clif_ui_action(sd, 0, attendance_count) sends
	// the raw post-increment count, not the open-UI count*10+claimed encoding.
	const typ, count = 0, 4
	data := make([]byte, 10)
	binary.LittleEndian.PutUint16(data[0:2], PacketZCUIAction)
	binary.LittleEndian.PutUint32(data[2:6], typ)
	binary.LittleEndian.PutUint32(data[6:10], count)
	if PacketZCUIAction != 0x0af0 {
		t.Fatalf("ZC_UI_ACTION id 0x%04x", PacketZCUIAction)
	}
	got, ok, err := ParseUIAction(Packet{ID: PacketZCUIAction, Data: data})
	if err != nil || !ok {
		t.Fatalf("parse: ok=%t err=%v", ok, err)
	}
	if got.Type != typ || got.Data != count {
		t.Fatalf("got %+v", got)
	}
}
