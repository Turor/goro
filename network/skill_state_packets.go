package network

import (
	"encoding/binary"
	"fmt"
)

// Skill state packets sent by Hercules at PACKETVER 20250716 (renewal).
// Layouts follow src/map/packets_struct.h and clif.c in the live server.
const (
	// ZC_SKILL_POSTDELAY: clif_skill_cooldown.
	// 043d <skill id>.W <delay ms>.L
	PacketZCSkillPostDelay uint16 = 0x043D
	// ZC_SKILL_POSTDELAY_LIST2: clif_skill_cooldown_list (PACKETVER >= 20120604).
	// 0985 <len>.W { <skill id>.W <total ms>.L <remaining ms>.L }*
	PacketZCSkillPostDelayList2 uint16 = 0x0985
	// ZC_SKILLINFO_UPDATE2 without level2 (pre-20190807 layout of clif_skillinfo).
	// 07e1 <skill id>.W <inf>.L <level>.W <sp>.W <range>.W <upgradable>.B
	PacketZCSkillInfoUpdate2Old uint16 = 0x07E1
	// ZC_AUTOSPELLLIST2: clif_autospell (PACKETVER_RE_NUM >= 20181031).
	// 0afb <len>.W { <skill id>.L }*
	PacketZCAutoSpellList2 uint16 = 0x0AFB
	// ZC_SKILL_SELECT_REQUEST: clif_autoshadowspell_list.
	// 0442 <len>.W <flag>.L { <skill id>.W }*
	PacketZCSkillSelectRequest uint16 = 0x0442
	// CZ_SKILL_SELECT_RESPONSE: clif_parse_SkillSelectMenu.
	// 0443 <flag>.L <skill id>.W
	PacketCZSkillSelectResponse uint16 = 0x0443
	// ZC_SOULENERGY: clif_soulball (PACKETVER_RE_NUM >= 20200723).
	// 0b73 <aid>.L <count>.W
	PacketZCSoulEnergy uint16 = 0x0B73
	// Kagerou/Oboro charm: clif_charm / clif_charm_single.
	// 08cf <aid>.L <charm type>.W <count>.W
	PacketZCSpiritCharm uint16 = 0x08CF

	skillCooldownListEntryLen = 10
	skillSelectRequestHeader  = 8
)

// SkillCooldown is one skill's reuse delay as the server reports it.
type SkillCooldown struct {
	SkillID   uint16
	Total     uint32 // ms; equals Remaining for 0x043D
	Remaining uint32 // ms
}

type SkillCooldownList struct {
	Cooldowns []SkillCooldown
}

// SkillSelectRequest is the Shadow Chaser Auto Shadow Spell choice list.
type SkillSelectRequest struct {
	Flag     uint32
	SkillIDs []uint16
}

type SoulEnergy struct {
	ActorID uint32
	Count   uint16
}

// Charm types from Hercules enum spirit_charm_types.
const (
	CharmTypeNone  uint16 = 0
	CharmTypeWater uint16 = 1
	CharmTypeLand  uint16 = 2
	CharmTypeFire  uint16 = 3
	CharmTypeWind  uint16 = 4
)

type SpiritCharm struct {
	ActorID uint32
	Type    uint16
	Count   uint16
}

func ParseSkillCooldown(p Packet) (SkillCooldown, bool, error) {
	if p.ID != PacketZCSkillPostDelay {
		return SkillCooldown{}, false, nil
	}
	if len(p.Data) < 8 {
		return SkillCooldown{}, true, fmt.Errorf("ZC_SKILL_POSTDELAY too short: %d", len(p.Data))
	}
	d := binary.LittleEndian.Uint32(p.Data[4:8])
	return SkillCooldown{SkillID: binary.LittleEndian.Uint16(p.Data[2:4]), Total: d, Remaining: d}, true, nil
}

func ParseSkillCooldownList(p Packet) (SkillCooldownList, bool, error) {
	if p.ID != PacketZCSkillPostDelayList2 {
		return SkillCooldownList{}, false, nil
	}
	if len(p.Data) < 4 {
		return SkillCooldownList{}, true, fmt.Errorf("ZC_SKILL_POSTDELAY_LIST2 too short: %d", len(p.Data))
	}
	n := int(binary.LittleEndian.Uint16(p.Data[2:4]))
	if n < 4 || n > len(p.Data) {
		n = len(p.Data)
	}
	body := p.Data[4:n]
	if len(body)%skillCooldownListEntryLen != 0 {
		return SkillCooldownList{}, true, fmt.Errorf("ZC_SKILL_POSTDELAY_LIST2 bad body len: %d", len(body))
	}
	out := make([]SkillCooldown, 0, len(body)/skillCooldownListEntryLen)
	for off := 0; off < len(body); off += skillCooldownListEntryLen {
		e := body[off : off+skillCooldownListEntryLen]
		out = append(out, SkillCooldown{
			SkillID:   binary.LittleEndian.Uint16(e[0:2]),
			Total:     binary.LittleEndian.Uint32(e[2:6]),
			Remaining: binary.LittleEndian.Uint32(e[6:10]),
		})
	}
	return SkillCooldownList{Cooldowns: out}, true, nil
}

func parseSkillInfoUpdate2Old(p Packet) (SkillInfoUpdate, bool, error) {
	if len(p.Data) < 15 {
		return SkillInfoUpdate{}, true, fmt.Errorf("ZC_SKILLINFO_UPDATE2 0x07E1 too short: %d", len(p.Data))
	}
	return SkillInfoUpdate{Skill: SkillInfo{
		ID:         binary.LittleEndian.Uint16(p.Data[2:4]),
		Type:       binary.LittleEndian.Uint32(p.Data[4:8]),
		Level:      int(binary.LittleEndian.Uint16(p.Data[8:10])),
		SPCost:     int(binary.LittleEndian.Uint16(p.Data[10:12])),
		Range:      int(binary.LittleEndian.Uint16(p.Data[12:14])),
		Upgradable: p.Data[14] != 0,
	}}, true, nil
}

func parseAutoSpellList2(p Packet) (AutoSpellList, bool, error) {
	if len(p.Data) < 4 {
		return AutoSpellList{}, true, fmt.Errorf("ZC_AUTOSPELLLIST2 too short: %d", len(p.Data))
	}
	n := int(binary.LittleEndian.Uint16(p.Data[2:4]))
	if n < 4 || n > len(p.Data) {
		n = len(p.Data)
	}
	body := p.Data[4:n]
	if len(body)%4 != 0 {
		return AutoSpellList{}, true, fmt.Errorf("ZC_AUTOSPELLLIST2 bad body len: %d", len(body))
	}
	ids := make([]uint16, 0, len(body)/4)
	for off := 0; off < len(body); off += 4 {
		id := binary.LittleEndian.Uint32(body[off : off+4])
		if id == 0 {
			continue
		}
		if id > uint32(^uint16(0)) {
			return AutoSpellList{}, true, fmt.Errorf("ZC_AUTOSPELLLIST2 invalid skill id: %d", id)
		}
		ids = append(ids, uint16(id))
	}
	return AutoSpellList{SkillIDs: ids}, true, nil
}

func ParseSkillSelectRequest(p Packet) (SkillSelectRequest, bool, error) {
	if p.ID != PacketZCSkillSelectRequest {
		return SkillSelectRequest{}, false, nil
	}
	if len(p.Data) < skillSelectRequestHeader {
		return SkillSelectRequest{}, true, fmt.Errorf("ZC_SKILL_SELECT_REQUEST too short: %d", len(p.Data))
	}
	n := int(binary.LittleEndian.Uint16(p.Data[2:4]))
	if n < skillSelectRequestHeader || n > len(p.Data) {
		n = len(p.Data)
	}
	body := p.Data[skillSelectRequestHeader:n]
	if len(body)%2 != 0 {
		return SkillSelectRequest{}, true, fmt.Errorf("ZC_SKILL_SELECT_REQUEST bad body len: %d", len(body))
	}
	req := SkillSelectRequest{Flag: binary.LittleEndian.Uint32(p.Data[4:8])}
	for off := 0; off < len(body); off += 2 {
		if id := binary.LittleEndian.Uint16(body[off : off+2]); id != 0 {
			req.SkillIDs = append(req.SkillIDs, id)
		}
	}
	return req, true, nil
}

// BuildSkillSelectResponsePacket answers ZC_SKILL_SELECT_REQUEST; skill 0 cancels.
func BuildSkillSelectResponsePacket(flag uint32, skillID uint16) []byte {
	b := make([]byte, 8)
	binary.LittleEndian.PutUint16(b[0:2], PacketCZSkillSelectResponse)
	binary.LittleEndian.PutUint32(b[2:6], flag)
	binary.LittleEndian.PutUint16(b[6:8], skillID)
	return b
}

func ParseSoulEnergy(p Packet) (SoulEnergy, bool, error) {
	if p.ID != PacketZCSoulEnergy {
		return SoulEnergy{}, false, nil
	}
	if len(p.Data) < 8 {
		return SoulEnergy{}, true, fmt.Errorf("ZC_SOULENERGY too short: %d", len(p.Data))
	}
	return SoulEnergy{ActorID: binary.LittleEndian.Uint32(p.Data[2:6]), Count: binary.LittleEndian.Uint16(p.Data[6:8])}, true, nil
}

func ParseSpiritCharm(p Packet) (SpiritCharm, bool, error) {
	if p.ID != PacketZCSpiritCharm {
		return SpiritCharm{}, false, nil
	}
	if len(p.Data) < 10 {
		return SpiritCharm{}, true, fmt.Errorf("ZC_SPIRITCHARM 0x08CF too short: %d", len(p.Data))
	}
	return SpiritCharm{
		ActorID: binary.LittleEndian.Uint32(p.Data[2:6]),
		Type:    binary.LittleEndian.Uint16(p.Data[6:8]),
		Count:   binary.LittleEndian.Uint16(p.Data[8:10]),
	}, true, nil
}
