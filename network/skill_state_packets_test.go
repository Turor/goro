package network

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// The fixtures below are encoded from Go mirrors of the packed Hercules
// structs in src/map/packets_struct.h (binary.Write adds no padding, like
// __attribute__((packed))), or the WFIFO layouts in clif.c for packets that
// have no struct.

func herculesBytes(t *testing.T, parts ...any) []byte {
	t.Helper()
	var buf bytes.Buffer
	for _, p := range parts {
		if err := binary.Write(&buf, binary.LittleEndian, p); err != nil {
			t.Fatal(err)
		}
	}
	return buf.Bytes()
}

// struct PACKET_ZC_SKILL_POSTDELAY { int16 PacketType; uint16 SKID; uint32 DelayTM; }
type herculesZCSkillPostDelay struct {
	PacketType int16
	SKID       uint16
	DelayTM    uint32
}

func TestParseSkillCooldown043D(t *testing.T) {
	data := herculesBytes(t, herculesZCSkillPostDelay{0x043D, 2008, 4500})
	if len(data) != packetLengths20250716Hercules[PacketZCSkillPostDelay] {
		t.Fatalf("fixture len %d, table %d", len(data), packetLengths20250716Hercules[PacketZCSkillPostDelay])
	}
	cd, ok, err := ParseSkillCooldown(Packet{ID: 0x043D, Data: data})
	if err != nil || !ok || cd.SkillID != 2008 || cd.Total != 4500 || cd.Remaining != 4500 {
		t.Fatalf("cooldown = %+v ok=%v err=%v", cd, ok, err)
	}
	if _, _, err := ParseSkillCooldown(Packet{ID: 0x043D, Data: data[:6]}); err == nil {
		t.Fatal("short 0x043D should fail")
	}
}

// clif_skill_cooldown_list (PACKETVER >= 20120604):
// 0985 <len>.W { <skill id>.W <total>.L <duration>.L }*
type herculesCooldownEntry struct {
	SkillID  uint16
	Total    uint32
	Duration uint32
}

func TestParseSkillCooldownList0985(t *testing.T) {
	entries := []herculesCooldownEntry{{2008, 10000, 3000}, {5031, 60000, 59000}}
	data := herculesBytes(t, int16(0x0985), uint16(4+10*len(entries)), entries)
	list, ok, err := ParseSkillCooldownList(Packet{ID: 0x0985, Data: data})
	if err != nil || !ok || len(list.Cooldowns) != 2 {
		t.Fatalf("list = %+v ok=%v err=%v", list, ok, err)
	}
	if got := list.Cooldowns[1]; got.SkillID != 5031 || got.Total != 60000 || got.Remaining != 59000 {
		t.Fatalf("entry 1 = %+v", got)
	}
	empty := herculesBytes(t, int16(0x0985), uint16(4))
	if list, ok, err := ParseSkillCooldownList(Packet{ID: 0x0985, Data: empty}); err != nil || !ok || len(list.Cooldowns) != 0 {
		t.Fatalf("empty list = %+v ok=%v err=%v", list, ok, err)
	}
	if _, _, err := ParseSkillCooldownList(Packet{ID: 0x0985, Data: data[:9]}); err == nil {
		t.Fatal("ragged 0x0985 should fail")
	}
}

// struct PACKET_ZC_SKILLINFO_UPDATE2 (pre-20190807, 0x07e1):
// int16 packetType; uint16 id; int inf; uint16 level; uint16 sp; uint16 range2; uint8 upFlag;
type herculesZCSkillInfoUpdate2Old struct {
	PacketType int16
	ID         uint16
	Inf        int32
	Level      uint16
	SP         uint16
	Range2     uint16
	UpFlag     uint8
}

func TestParseSkillInfoUpdate07E1(t *testing.T) {
	data := herculesBytes(t, herculesZCSkillInfoUpdate2Old{0x07E1, 28, 16, 5, 40, 9, 1})
	if len(data) != packetLengths20250716Hercules[PacketZCSkillInfoUpdate2Old] {
		t.Fatalf("fixture len %d", len(data))
	}
	up, ok, err := ParseSkillInfoUpdate(Packet{ID: 0x07E1, Data: data})
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if s := up.Skill; s.ID != 28 || s.Type != 16 || s.Level != 5 || s.SPCost != 40 || s.Range != 9 || !s.Upgradable {
		t.Fatalf("skill = %+v", s)
	}
}

// struct PACKET_ZC_AUTOSPELLLIST (AUTOSPELLLIST2, 0x0afb):
// int16 packetType; int16 packetLength; int skills[];
func TestParseAutoSpellList0AFB(t *testing.T) {
	skills := []int32{14, 19, 20, 0}
	data := herculesBytes(t, int16(0x0AFB), int16(4+4*len(skills)), skills)
	list, ok, err := ParseAutoSpellList(Packet{ID: 0x0AFB, Data: data})
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if len(list.SkillIDs) != 3 || list.SkillIDs[0] != 14 || list.SkillIDs[2] != 20 || list.ShadowSpell {
		t.Fatalf("list = %+v", list)
	}
	bad := herculesBytes(t, int16(0x0AFB), int16(8), int32(70000))
	if _, _, err := ParseAutoSpellList(Packet{ID: 0x0AFB, Data: bad}); err == nil {
		t.Fatal("skill id above uint16 should fail")
	}
}

// struct PACKET_ZC_SKILL_SELECT_REQUEST:
// int16 packetType; int16 packetLength; int32 flag; int16 skillIds[];
func TestParseSkillSelectRequest0442(t *testing.T) {
	ids := []int16{19, 89}
	data := herculesBytes(t, int16(0x0442), int16(8+2*len(ids)), int32(1), ids)
	req, ok, err := ParseSkillSelectRequest(Packet{ID: 0x0442, Data: data})
	if err != nil || !ok || req.Flag != 1 || len(req.SkillIDs) != 2 || req.SkillIDs[1] != 89 {
		t.Fatalf("req = %+v ok=%v err=%v", req, ok, err)
	}
	if _, _, err := ParseSkillSelectRequest(Packet{ID: 0x0442, Data: data[:6]}); err == nil {
		t.Fatal("short 0x0442 should fail")
	}
}

// struct PACKET_CZ_SKILL_SELECT_RESPONSE { int16 packetType; int32 flag; int16 selectedSkillId; }
type herculesCZSkillSelectResponse struct {
	PacketType      int16
	Flag            int32
	SelectedSkillID int16
}

func TestBuildSkillSelectResponse0443(t *testing.T) {
	want := herculesBytes(t, herculesCZSkillSelectResponse{0x0443, 1, 89})
	got := BuildSkillSelectResponsePacket(1, 89)
	if !bytes.Equal(got, want) {
		t.Fatalf("0x0443 = % x, want % x", got, want)
	}
	if len(got) != packetLengths20250716Hercules[PacketCZSkillSelectResponse] {
		t.Fatalf("len %d does not match the packet table", len(got))
	}
}

// struct PACKET_ZC_SOULENERGY { int16 PacketType; uint32 AID; uint16 num; }
func TestParseSoulEnergy0B73(t *testing.T) {
	data := herculesBytes(t, int16(0x0B73), uint32(2000100), uint16(12))
	if len(data) != packetLengths20250716Hercules[PacketZCSoulEnergy] {
		t.Fatalf("fixture len %d", len(data))
	}
	soul, ok, err := ParseSoulEnergy(Packet{ID: 0x0B73, Data: data})
	if err != nil || !ok || soul.ActorID != 2000100 || soul.Count != 12 {
		t.Fatalf("soul = %+v ok=%v err=%v", soul, ok, err)
	}
}

// clif_charm: 08cf <aid>.L <charm_type>.W <charm_count>.W
func TestParseSpiritCharm08CF(t *testing.T) {
	data := herculesBytes(t, int16(0x08CF), uint32(2000100), uint16(CharmTypeFire), uint16(7))
	if len(data) != packetLengths20250716Hercules[PacketZCSpiritCharm] {
		t.Fatalf("fixture len %d", len(data))
	}
	charm, ok, err := ParseSpiritCharm(Packet{ID: 0x08CF, Data: data})
	if err != nil || !ok || charm.ActorID != 2000100 || charm.Type != CharmTypeFire || charm.Count != 7 {
		t.Fatalf("charm = %+v ok=%v err=%v", charm, ok, err)
	}
}
