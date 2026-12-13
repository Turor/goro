package network

import (
	"encoding/binary"
	"fmt"

	"github.com/kivutar/goro/glog"
)

// Skill unlearn (hercules-prere-plus src/plugins/turoran_skill_unlearn.c).
// The server announces it with bit 1 of ZC_TURORAN_FEATURES (0x0EF1) after
// every map load, and only while its skill_unlearn battle setting is on; a
// client never sends 0x0EE5 to a server that did not announce it, because
// Hercules drops the connection on an opcode it does not know.
//
//	0x0EE5 CZ_TURORAN_SKILL_UNLEARN        len 4: <skill_id>.W
//	0x0EE6 ZC_TURORAN_SKILL_UNLEARN_RESULT len 8: <skill_id>.W <result>.B <level>.B <blocker>.W
const (
	PacketCZTuroranSkillUnlearn       uint16 = 0x0EE5
	PacketZCTuroranSkillUnlearnResult uint16 = 0x0EE6

	// TuroranFeatureItemMarks is bit 0 of ZC_TURORAN_FEATURES.
	TuroranFeatureItemMarks uint32 = 1 << 0
	// TuroranFeatureSkillUnlearn is bit 1 of ZC_TURORAN_FEATURES.
	TuroranFeatureSkillUnlearn uint32 = 1 << 1
)

// SkillUnlearnResultCode is the server's answer to an unlearn request.
type SkillUnlearnResultCode uint8

const (
	SkillUnlearnOK SkillUnlearnResultCode = iota
	SkillUnlearnDisabled
	SkillUnlearnNotLearned
	SkillUnlearnNotAllowed
	SkillUnlearnRequired
	SkillUnlearnBusy
)

// SkillUnlearnResult is ZC_TURORAN_SKILL_UNLEARN_RESULT. Level is the new
// level on success, and the level Blocker needs when Result is
// SkillUnlearnRequired.
type SkillUnlearnResult struct {
	SkillID uint16
	Result  SkillUnlearnResultCode
	Level   int
	Blocker uint16
}

func BuildSkillUnlearnPacket(skillID uint16) []byte {
	packet := make([]byte, 4)
	binary.LittleEndian.PutUint16(packet[0:2], PacketCZTuroranSkillUnlearn)
	binary.LittleEndian.PutUint16(packet[2:4], skillID)
	return packet
}

func ParseSkillUnlearnResult(p Packet) (SkillUnlearnResult, bool, error) {
	if p.ID != PacketZCTuroranSkillUnlearnResult {
		return SkillUnlearnResult{}, false, nil
	}
	if len(p.Data) < 8 {
		return SkillUnlearnResult{}, false, fmt.Errorf("ZC_TURORAN_SKILL_UNLEARN_RESULT: invalid length %d", len(p.Data))
	}
	return SkillUnlearnResult{
		SkillID: binary.LittleEndian.Uint16(p.Data[2:4]),
		Result:  SkillUnlearnResultCode(p.Data[4]),
		Level:   int(p.Data[5]),
		Blocker: binary.LittleEndian.Uint16(p.Data[6:8]),
	}, true, nil
}

// SendSkillUnlearn asks the server to take one level off a learned skill and
// refund the point. Only call it after the server announced
// TuroranFeatureSkillUnlearn.
func (c *Client) SendSkillUnlearn(skillID uint16) error {
	packet := BuildSkillUnlearnPacket(skillID)
	err := c.Send(packet)
	if err == nil {
		glog.Debugf("sent CZ_TURORAN_SKILL_UNLEARN opcode=0x%04X skill=%d", ID(packet), skillID)
	} else {
		glog.Warnf("send CZ_TURORAN_SKILL_UNLEARN failed skill=%d: %v", skillID, err)
	}
	return err
}
