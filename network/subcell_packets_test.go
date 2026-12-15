package network

import (
	"encoding/binary"
	"testing"
)

func subcellMoveBytes(id, tick uint32, speed uint16, start SubcellPoint, wps []SubcellPoint) []byte {
	b := make([]byte, 23+8*len(wps))
	binary.LittleEndian.PutUint16(b[0:2], PacketZCSubcellMove)
	binary.LittleEndian.PutUint16(b[2:4], uint16(len(b)))
	binary.LittleEndian.PutUint32(b[4:8], id)
	binary.LittleEndian.PutUint32(b[8:12], tick)
	binary.LittleEndian.PutUint16(b[12:14], speed)
	binary.LittleEndian.PutUint32(b[14:18], uint32(start.X))
	binary.LittleEndian.PutUint32(b[18:22], uint32(start.Y))
	b[22] = byte(len(wps))
	for i, w := range wps {
		binary.LittleEndian.PutUint32(b[23+8*i:], uint32(w.X))
		binary.LittleEndian.PutUint32(b[27+8*i:], uint32(w.Y))
	}
	return b
}

func TestParseSubcellMove(t *testing.T) {
	data := subcellMoveBytes(110000123, 987654, 150, SubcellPoint{X: 150*256 + 40, Y: 99*256 + 200},
		[]SubcellPoint{{X: 155*256 + 128, Y: 99*256 + 128}, {X: 160*256 + 7, Y: 103*256 + 250}})
	mv, ok, err := ParseSubcellMove(Packet{ID: PacketZCSubcellMove, Data: data})
	if err != nil || !ok {
		t.Fatalf("parse: ok=%v err=%v", ok, err)
	}
	if mv.ID != 110000123 || mv.StartTick != 987654 || mv.Speed != 150 {
		t.Fatalf("header = %+v", mv)
	}
	if mv.Start != (SubcellPoint{X: 150*256 + 40, Y: 99*256 + 200}) || len(mv.Waypoints) != 2 || mv.Waypoints[1] != (SubcellPoint{X: 160*256 + 7, Y: 103*256 + 250}) {
		t.Fatalf("points = %+v", mv)
	}
	if _, _, err := ParseSubcellMove(Packet{ID: PacketZCSubcellMove, Data: data[:len(data)-1]}); err == nil {
		t.Fatal("truncated waypoint list must fail")
	}
	if _, ok, _ := ParseSubcellMove(Packet{ID: 0x0086, Data: data}); ok {
		t.Fatal("other opcode must not parse")
	}
}

func TestParseSubcellPos(t *testing.T) {
	b := make([]byte, 20)
	binary.LittleEndian.PutUint16(b[0:2], PacketZCSubcellPos)
	binary.LittleEndian.PutUint32(b[2:6], 42)
	binary.LittleEndian.PutUint32(b[6:10], 1000)
	binary.LittleEndian.PutUint32(b[10:14], 10*256+3)
	binary.LittleEndian.PutUint32(b[14:18], 20*256+250)
	b[18] = 6
	b[19] = SubcellPosFix
	pos, ok, err := ParseSubcellPos(Packet{ID: PacketZCSubcellPos, Data: b})
	if err != nil || !ok {
		t.Fatalf("parse: ok=%v err=%v", ok, err)
	}
	if pos.ID != 42 || pos.Tick != 1000 || pos.X != 10*256+3 || pos.Y != 20*256+250 || pos.Dir != 6 || pos.Reason != SubcellPosFix {
		t.Fatalf("pos = %+v", pos)
	}
	if _, _, err := ParseSubcellPos(Packet{ID: PacketZCSubcellPos, Data: b[:19]}); err == nil {
		t.Fatal("short packet must fail")
	}
}

func TestBuildSubcellPackets(t *testing.T) {
	h := BuildSubcellHelloPacket()
	if len(h) != 4 || binary.LittleEndian.Uint16(h) != PacketCZSubcellHello {
		t.Fatalf("hello = % x", h)
	}
	w := BuildSubcellWalkPacket(300*256+17, 12*256+255)
	if len(w) != 10 || binary.LittleEndian.Uint16(w) != PacketCZSubcellWalk ||
		int32(binary.LittleEndian.Uint32(w[2:6])) != 300*256+17 || int32(binary.LittleEndian.Uint32(w[6:10])) != 12*256+255 {
		t.Fatalf("walk = % x", w)
	}
}

func TestSubcellLengthsRegistered(t *testing.T) {
	if turoranCustomLengths[PacketZCSubcellMove] != -1 || turoranCustomLengths[PacketZCSubcellPos] != subcellPosLen {
		t.Fatalf("lengths: move=%d pos=%d", turoranCustomLengths[PacketZCSubcellMove], turoranCustomLengths[PacketZCSubcellPos])
	}
}

func TestBuildSubcellSkillGroundPacket(t *testing.T) {
	b := BuildSubcellSkillGroundPacket(89, 10, 150*256+37, 99*256+250)
	if len(b) != 14 || binary.LittleEndian.Uint16(b[0:2]) != 0x0EEE {
		t.Fatalf("header = % x", b)
	}
	if binary.LittleEndian.Uint16(b[2:4]) != 10 || binary.LittleEndian.Uint16(b[4:6]) != 89 {
		t.Fatalf("level/skill = % x", b)
	}
	if binary.LittleEndian.Uint32(b[6:10]) != 150*256+37 || binary.LittleEndian.Uint32(b[10:14]) != 99*256+250 {
		t.Fatalf("point = % x", b)
	}
}
