package network

import (
	"encoding/binary"
	"fmt"
)

// Turoran sub-cell movement (Hercules built with TURORAN_SUBCELL and
// subcell_mode 2, plugin turoran_subcell). Positions are fixed point in 1/256
// of a cell: the cell is v>>8 and a cell centre is cell*256+128.
//
// The server announces it with bit 2 of ZC_TURORAN_FEATURES (0x0EF1). Without
// that bit GoRO never sends 0x0EEA/0x0EEB and keeps the whole-cell protocol.
// Bit 3 says the server also takes the exact ground point of a ground skill
// (0x0EEE); without it ground skills use the legacy cell packet.
const (
	PacketCZSubcellHello uint16 = 0x0EEA // <version>.W
	PacketCZSubcellWalk  uint16 = 0x0EEB // <fx>.L <fy>.L
	PacketZCSubcellMove  uint16 = 0x0EEC // <len>.W <id>.L <start tick>.L <speed>.W <fx>.L <fy>.L <n>.B {<fx>.L <fy>.L}*n
	PacketZCSubcellPos   uint16 = 0x0EED // <id>.L <tick>.L <fx>.L <fy>.L <dir>.B <reason>.B

	PacketCZSubcellSkillGround uint16 = 0x0EEE // <skill lv>.W <skill id>.W <fx>.L <fy>.L

	// TuroranFeatureSubcell is bit 2 of ZC_TURORAN_FEATURES.
	TuroranFeatureSubcell uint32 = 1 << 2
	// TuroranFeatureSubcellSkills is bit 3: the server accepts 0x0EEE.
	TuroranFeatureSubcellSkills uint32 = 1 << 3

	// SubcellOne is one cell in sub-cell fixed point.
	SubcellOne = 256

	subcellHelloVersion = 1
	subcellPosLen       = 20
	subcellMoveHeader   = 23
)

// Reasons carried by ZC_SUBCELL_POS.
const (
	SubcellPosStop  uint8 = 0
	SubcellPosFix   uint8 = 1
	SubcellPosSpawn uint8 = 2
)

// SubcellPoint is a position in 1/256 cell.
type SubcellPoint struct {
	X int32
	Y int32
}

// SubcellMove is ZC_SUBCELL_MOVE: a unit walks from Start through Waypoints in
// straight lines, Speed ms per cell of true distance, starting at StartTick.
type SubcellMove struct {
	ID        uint32
	StartTick uint32
	Speed     int
	Start     SubcellPoint
	Waypoints []SubcellPoint
}

// SubcellPos is ZC_SUBCELL_POS: a unit stands at X,Y (stop, correction or spawn).
type SubcellPos struct {
	ID     uint32
	Tick   uint32
	X      int32
	Y      int32
	Dir    uint8
	Reason uint8
}

// ParseSubcellMove decodes 0x0EEC.
func ParseSubcellMove(p Packet) (SubcellMove, bool, error) {
	if p.ID != PacketZCSubcellMove {
		return SubcellMove{}, false, nil
	}
	if len(p.Data) < subcellMoveHeader {
		return SubcellMove{}, false, fmt.Errorf("ZC_SUBCELL_MOVE: short packet %d", len(p.Data))
	}
	n := int(p.Data[22])
	if len(p.Data) < subcellMoveHeader+8*n {
		return SubcellMove{}, false, fmt.Errorf("ZC_SUBCELL_MOVE: %d waypoints need %d bytes, have %d", n, subcellMoveHeader+8*n, len(p.Data))
	}
	mv := SubcellMove{
		ID:        binary.LittleEndian.Uint32(p.Data[4:8]),
		StartTick: binary.LittleEndian.Uint32(p.Data[8:12]),
		Speed:     int(binary.LittleEndian.Uint16(p.Data[12:14])),
		Start: SubcellPoint{
			X: int32(binary.LittleEndian.Uint32(p.Data[14:18])),
			Y: int32(binary.LittleEndian.Uint32(p.Data[18:22])),
		},
		Waypoints: make([]SubcellPoint, n),
	}
	for i := 0; i < n; i++ {
		off := subcellMoveHeader + 8*i
		mv.Waypoints[i] = SubcellPoint{
			X: int32(binary.LittleEndian.Uint32(p.Data[off : off+4])),
			Y: int32(binary.LittleEndian.Uint32(p.Data[off+4 : off+8])),
		}
	}
	return mv, true, nil
}

// ParseSubcellPos decodes 0x0EED.
func ParseSubcellPos(p Packet) (SubcellPos, bool, error) {
	if p.ID != PacketZCSubcellPos {
		return SubcellPos{}, false, nil
	}
	if len(p.Data) < subcellPosLen {
		return SubcellPos{}, false, fmt.Errorf("ZC_SUBCELL_POS: invalid length %d", len(p.Data))
	}
	return SubcellPos{
		ID:     binary.LittleEndian.Uint32(p.Data[2:6]),
		Tick:   binary.LittleEndian.Uint32(p.Data[6:10]),
		X:      int32(binary.LittleEndian.Uint32(p.Data[10:14])),
		Y:      int32(binary.LittleEndian.Uint32(p.Data[14:18])),
		Dir:    p.Data[18],
		Reason: p.Data[19],
	}, true, nil
}

// BuildSubcellHelloPacket builds CZ_SUBCELL_HELLO.
func BuildSubcellHelloPacket() []byte {
	b := make([]byte, 4)
	binary.LittleEndian.PutUint16(b[0:2], PacketCZSubcellHello)
	binary.LittleEndian.PutUint16(b[2:4], subcellHelloVersion)
	return b
}

// BuildSubcellWalkPacket builds CZ_SUBCELL_WALK to a fixed-point ground point.
func BuildSubcellWalkPacket(fx, fy int32) []byte {
	b := make([]byte, 10)
	binary.LittleEndian.PutUint16(b[0:2], PacketCZSubcellWalk)
	binary.LittleEndian.PutUint32(b[2:6], uint32(fx))
	binary.LittleEndian.PutUint32(b[6:10], uint32(fy))
	return b
}

// SendSubcellHello tells a sub-cell server that this client speaks the protocol.
func (c *Client) SendSubcellHello() error {
	return c.Send(BuildSubcellHelloPacket())
}

// SendSubcellWalk asks to walk to a fixed-point ground point.
func (c *Client) SendSubcellWalk(fx, fy int32) error {
	if fx < 0 || fy < 0 || fx >= 1024*SubcellOne || fy >= 1024*SubcellOne {
		return fmt.Errorf("invalid sub-cell walk destination %d,%d", fx, fy)
	}
	return c.Send(BuildSubcellWalkPacket(fx, fy))
}

// BuildSubcellSkillGroundPacket builds CZ_SUBCELL_SKILL_GROUND: a ground skill
// aimed at a fixed-point ground point.
func BuildSubcellSkillGroundPacket(skillID, level uint16, fx, fy int32) []byte {
	b := make([]byte, 14)
	binary.LittleEndian.PutUint16(b[0:2], PacketCZSubcellSkillGround)
	binary.LittleEndian.PutUint16(b[2:4], level)
	binary.LittleEndian.PutUint16(b[4:6], skillID)
	binary.LittleEndian.PutUint32(b[6:10], uint32(fx))
	binary.LittleEndian.PutUint32(b[10:14], uint32(fy))
	return b
}

// SendUseSkillToGroundFine uses a ground skill at a fixed-point ground point.
func (c *Client) SendUseSkillToGroundFine(skillID, level uint16, fx, fy int32) error {
	if fx < 0 || fy < 0 || fx >= 1024*SubcellOne || fy >= 1024*SubcellOne {
		return fmt.Errorf("invalid sub-cell ground target %d,%d", fx, fy)
	}
	return c.Send(BuildSubcellSkillGroundPacket(skillID, level, fx, fy))
}
