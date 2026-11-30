package network

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"testing"
)

// Fixtures below follow the Hercules packets_struct.h layouts for
// PACKETVER 20250716 (main client). Each helper writes the struct fields in
// declaration order with packed little-endian encoding.

type guildFixture struct{ bytes.Buffer }

func (f *guildFixture) u16(v uint16) *guildFixture {
	_ = binary.Write(&f.Buffer, binary.LittleEndian, v)
	return f
}
func (f *guildFixture) u32(v uint32) *guildFixture {
	_ = binary.Write(&f.Buffer, binary.LittleEndian, v)
	return f
}
func (f *guildFixture) u8(v uint8) *guildFixture { f.WriteByte(v); return f }
func (f *guildFixture) str(s string, n int) *guildFixture {
	b := make([]byte, n)
	copy(b, s)
	f.Write(b)
	return f
}
func (f *guildFixture) packet(id uint16) Packet {
	data := f.Bytes()
	binary.LittleEndian.PutUint16(data[0:2], id)
	return Packet{ID: id, Data: data}
}
func (f *guildFixture) varPacket(id uint16) Packet {
	data := f.Bytes()
	binary.LittleEndian.PutUint16(data[0:2], id)
	binary.LittleEndian.PutUint16(data[2:4], uint16(len(data)))
	return Packet{ID: id, Data: data}
}

func checkPacketLen20250716(t *testing.T, p Packet) {
	t.Helper()
	want, ok := packetLengths20250716Hercules[p.ID]
	if !ok {
		t.Fatalf("0x%04X missing from the 20250716 length table", p.ID)
	}
	if want != -1 && int(want) != len(p.Data) {
		t.Fatalf("0x%04X fixture len %d, table %d", p.ID, len(p.Data), want)
	}
}

// struct PACKET_ZC_GUILD_INFO (PACKETVER >= 20200902), 0x0B7B, 118 bytes.
func TestParseGuildInfo0B7B(t *testing.T) {
	f := &guildFixture{}
	f.u16(0).u32(77).u32(5).u32(2).u32(16).u32(150).u32(1234).u32(99999).
		u32(1).u32(2).u32(3).u32(6).str("Kgap Guild", 24).str("None Taken", 16).
		u32(500).u32(150000).str("KgapMaster", 24)
	p := f.packet(PacketZCGuildInfo4)
	if len(p.Data) != 118 {
		t.Fatalf("fixture len %d", len(p.Data))
	}
	checkPacketLen20250716(t, p)
	info, ok, err := ParseGuildInfo(p)
	if err != nil || !ok {
		t.Fatalf("parse: ok=%v err=%v", ok, err)
	}
	want := GuildInfo{GuildID: 77, Level: 5, UserNum: 2, MaxUserNum: 16, UserAverageLevel: 150, Exp: 1234, MaxExp: 99999,
		Point: 1, Honor: 2, Virtue: 3, EmblemVersion: 6, GuildName: "Kgap Guild", ManageLand: "None Taken", Zeny: 500,
		MasterCharID: 150000, MasterName: "KgapMaster"}
	if info != want {
		t.Fatalf("info = %+v\nwant %+v", info, want)
	}
}

// struct PACKET_ZC_GUILD_INFO 0x0A84 (masterGID, no master name), 94 bytes.
func TestParseGuildInfo0A84(t *testing.T) {
	f := &guildFixture{}
	f.u16(0).u32(77).u32(5).u32(2).u32(16).u32(150).u32(1).u32(2).u32(0).u32(0).u32(0).u32(6).
		str("Kgap Guild", 24).str("Land", 16).u32(9).u32(150000)
	p := f.packet(PacketZCGuildInfo3)
	checkPacketLen20250716(t, p)
	info, ok, err := ParseGuildInfo(p)
	if err != nil || !ok || info.MasterCharID != 150000 || info.ManageLand != "Land" || info.Zeny != 9 || info.MasterName != "" {
		t.Fatalf("info=%+v ok=%v err=%v", info, ok, err)
	}
}

// struct PACKET_ZC_MEMBERMGR_INFO / GUILD_MEMBER_INFO (>= 20200902), 0x0B7D.
func TestParseGuildMembers0B7D(t *testing.T) {
	f := &guildFixture{}
	f.u16(0).u16(0)
	f.u32(2000001).u32(150000).u16(3).u16(1).u16(1).u16(4008).u16(99).u32(4321).u32(1).u32(0).u32(1764400000).str("KgapMaster", 24)
	f.u32(2000002).u32(150001).u16(5).u16(2).u16(0).u16(23).u16(80).u32(0).u32(0).u32(1).u32(1764300000).str("KgapMember", 24)
	p := f.varPacket(PacketZCGuildMembers3)
	if len(p.Data) != 4+2*58 {
		t.Fatalf("fixture len %d", len(p.Data))
	}
	checkPacketLen20250716(t, p)
	members, ok, err := ParseGuildMembers(p)
	if err != nil || !ok || len(members) != 2 {
		t.Fatalf("members=%+v ok=%v err=%v", members, ok, err)
	}
	want0 := GuildMember{AccountID: 2000001, CharID: 150000, HeadType: 3, HeadPalette: 1, Sex: 1, Job: 4008, Level: 99,
		MemberExp: 4321, CurrentState: 1, PositionID: 0, LastLogin: 1764400000, CharName: "KgapMaster"}
	if members[0] != want0 {
		t.Fatalf("member0 = %+v\nwant %+v", members[0], want0)
	}
	if members[1].CharName != "KgapMember" || members[1].PositionID != 1 || members[1].CurrentState != 0 {
		t.Fatalf("member1 = %+v", members[1])
	}
	bad := Packet{ID: PacketZCGuildMembers3, Data: append(append([]byte(nil), p.Data...), 0)}
	if _, ok, err := ParseGuildMembers(bad); !ok || err == nil {
		t.Fatal("odd-length 0x0B7D accepted")
	}
}

// GUILD_MEMBER_INFO 0x0AA5 (lastLoginTime, no name), 34-byte entries.
func TestParseGuildMembers0AA5(t *testing.T) {
	f := &guildFixture{}
	f.u16(0).u16(0)
	f.u32(1).u32(2).u16(3).u16(4).u16(1).u16(7).u16(50).u32(8).u32(1).u32(2).u32(99)
	p := f.varPacket(PacketZCGuildMembers2)
	members, ok, err := ParseGuildMembers(p)
	if err != nil || !ok || len(members) != 1 || members[0].LastLogin != 99 || members[0].PositionID != 2 || members[0].CharName != "" {
		t.Fatalf("members=%+v ok=%v err=%v", members, ok, err)
	}
}

// struct PACKET_ZC_BAN_LIST (>= 20200902): { char_id.L message.40B char_name.24B }.
func TestParseGuildBanList0B7C(t *testing.T) {
	f := &guildFixture{}
	f.u16(0).u16(0).u32(150002).str("griefing", 40).str("KgapBanned", 24)
	p := f.varPacket(PacketZCGuildBanList3)
	checkPacketLen20250716(t, p)
	history, ok, err := ParseGuildExpelHistory(p)
	if err != nil || !ok || len(history) != 1 {
		t.Fatalf("history=%+v ok=%v err=%v", history, ok, err)
	}
	if got := history[0]; got.CharID != 150002 || got.Reason != "griefing" || got.CharName != "KgapBanned" || got.Account != "" {
		t.Fatalf("entry = %+v", got)
	}
	empty := (&guildFixture{}).u16(0).u16(0).varPacket(PacketZCGuildBanList3)
	if history, ok, err := ParseGuildExpelHistory(empty); err != nil || !ok || len(history) != 0 {
		t.Fatalf("empty ban list: %+v %v %v", history, ok, err)
	}
}

// struct PACKET_ZC_UPDATE_GDID (main >= 20220216), 0x02F7, 47 bytes.
func TestParseGuildBelonging02F7(t *testing.T) {
	f := &guildFixture{}
	f.u16(0).u32(77).u32(6).u32(0x11).u8(1).u32(0).str("Kgap Guild", 24).u32(150000)
	p := f.packet(PacketZCUpdateGuildID2)
	if len(p.Data) != 47 {
		t.Fatalf("fixture len %d", len(p.Data))
	}
	checkPacketLen20250716(t, p)
	got, ok, err := ParseGuildBelonging(p)
	want := GuildBelonging{GuildID: 77, EmblemVersion: 6, Mode: 0x11, IsMaster: true, GuildName: "Kgap Guild", MasterCharID: 150000}
	if err != nil || !ok || got != want {
		t.Fatalf("belonging = %+v ok=%v err=%v", got, ok, err)
	}
}

// struct PACKET_ZC_CHANGE_GUILD (main >= 20190807), 0x0B47: guild_id emblem_id AID.
func TestParseGuildEmblemChange0B47(t *testing.T) {
	f := &guildFixture{}
	f.u16(0).u32(77).u32(7).u32(2000001)
	p := f.packet(PacketZCChangeGuild3)
	checkPacketLen20250716(t, p)
	got, ok, err := ParseGuildEmblemChange(p)
	if err != nil || !ok || got != (GuildEmblemChange{ActorID: 2000001, GuildID: 77, EmblemVersion: 7}) {
		t.Fatalf("change = %+v ok=%v err=%v", got, ok, err)
	}
}

// struct PACKET_ZC_GUILD_EMBLEM_IMG (main >= 20190821), 0x0B36:
// len.W result.W guild_id.L emblem_id.L data.
func TestParseGuildEmblemImage0B36(t *testing.T) {
	f := &guildFixture{}
	f.u16(0).u16(0).u16(GuildEmblemChunkAdd).u32(77).u32(7)
	f.Write([]byte{0x78, 0x9c, 1, 2})
	p := f.varPacket(PacketZCGuildEmblem2)
	checkPacketLen20250716(t, p)
	got, ok, err := ParseGuildEmblemImage(p)
	if err != nil || !ok || !got.Chunked || got.Result != GuildEmblemChunkAdd || got.GuildID != 77 || got.EmblemVersion != 7 || !bytes.Equal(got.Data, []byte{0x78, 0x9c, 1, 2}) {
		t.Fatalf("emblem = %+v ok=%v err=%v", got, ok, err)
	}
	clear := (&guildFixture{}).u16(0).u16(0).u16(GuildEmblemChunkClear).u32(77).u32(7).varPacket(PacketZCGuildEmblem2)
	if got, ok, err := ParseGuildEmblemImage(clear); err != nil || !ok || got.Result != GuildEmblemChunkClear || len(got.Data) != 0 {
		t.Fatalf("clear = %+v ok=%v err=%v", got, ok, err)
	}
}

// PACKET_ZC_ACK_LEAVE_GUILD2 0x0A83: GID.L reason.40B (46 bytes).
func TestParseGuildLeave0A83(t *testing.T) {
	f := &guildFixture{}
	f.u16(0).u32(150001).str("bye", 40)
	p := f.packet(PacketZCAckLeaveGuild2)
	checkPacketLen20250716(t, p)
	got, ok, err := ParseGuildMemberDeparture(p)
	if err != nil || !ok || got != (GuildMemberDeparture{CharID: 150001, Reason: "bye"}) {
		t.Fatalf("leave = %+v ok=%v err=%v", got, ok, err)
	}
}

// PACKET_ZC_ACK_BAN_GUILD3 0x0A82: reason.40B GID.L (46 bytes).
func TestParseGuildExpel0A82(t *testing.T) {
	f := &guildFixture{}
	f.u16(0).str("afk", 40).u32(150002)
	p := f.packet(PacketZCAckExpelGuildMember3)
	checkPacketLen20250716(t, p)
	got, ok, err := ParseGuildMemberExpulsion(p)
	if err != nil || !ok || got != (GuildMemberExpulsion{CharID: 150002, Reason: "afk"}) {
		t.Fatalf("expel = %+v ok=%v err=%v", got, ok, err)
	}
}

// PACKET_ZC_GUILD_POSITION 0x0AFD: len.W AID.L position[] (24 bytes or none).
func TestParseGuildPositionTitle0AFD(t *testing.T) {
	f := &guildFixture{}
	f.u16(0).u16(0).u32(2000001).str("Guild Master", 24)
	p := f.varPacket(PacketZCGuildPositionTitle)
	checkPacketLen20250716(t, p)
	got, ok, err := ParseGuildPositionTitle(p)
	if err != nil || !ok || got != (GuildPositionTitle{AccountID: 2000001, Title: "Guild Master"}) {
		t.Fatalf("title = %+v ok=%v err=%v", got, ok, err)
	}
	none := (&guildFixture{}).u16(0).u16(0).u32(2000001).varPacket(PacketZCGuildPositionTitle)
	if got, ok, err := ParseGuildPositionTitle(none); err != nil || !ok || got.Title != "" {
		t.Fatalf("no title = %+v ok=%v err=%v", got, ok, err)
	}
}

func (f *guildFixture) i32(v int32) *guildFixture {
	_ = binary.Write(&f.Buffer, binary.LittleEndian, v)
	return f
}

func (f *guildFixture) i16(v int16) *guildFixture {
	_ = binary.Write(&f.Buffer, binary.LittleEndian, v)
	return f
}

// struct PACKET_ZC_MYGUILD_BASIC_INFO 0x014C, RELATED_GUILD_INFO is 32 bytes each.
func TestParseGuildRelations014C(t *testing.T) {
	f := &guildFixture{}
	f.u16(0).u16(0).
		u32(0).u32(11).str("AlliedGuild", 24).
		u32(1).u32(22).str("EnemyGuild", 24)
	p := f.varPacket(PacketZCGuildRelations)
	if len(p.Data) != 4+32+32 {
		t.Fatalf("fixture len %d", len(p.Data))
	}
	checkPacketLen20250716(t, p)
	relations, ok, err := ParseGuildRelations(p)
	if err != nil || !ok || len(relations) != 2 {
		t.Fatalf("parse: ok=%v err=%v relations=%+v", ok, err, relations)
	}
	if relations[0] != (GuildRelation{Relation: 0, GuildID: 11, Name: "AlliedGuild"}) {
		t.Fatalf("ally = %+v", relations[0])
	}
	if relations[1] != (GuildRelation{Relation: 1, GuildID: 22, Name: "EnemyGuild"}) {
		t.Fatalf("enemy = %+v", relations[1])
	}
}

func TestParseGuildRelations014CRejectsOddLength(t *testing.T) {
	f := &guildFixture{}
	f.u16(0).u16(0).u32(0).u32(11).str("AlliedGuild", 23)
	p := f.varPacket(PacketZCGuildRelations)
	if _, ok, err := ParseGuildRelations(p); !ok || err == nil {
		t.Fatal("expected odd-length rejection")
	}
}

// ZC_REQ_ALLY_GUILD 0x0171: <account>.L <guild name>.24B, 30 bytes.
func TestParseGuildAllianceRequest0171(t *testing.T) {
	f := &guildFixture{}
	f.u16(0).u32(2000100).str("OfferGuild", 24)
	p := f.packet(PacketZCGuildAllianceRequest)
	if len(p.Data) != 30 {
		t.Fatalf("fixture len %d", len(p.Data))
	}
	checkPacketLen20250716(t, p)
	req, ok, err := ParseGuildAllianceRequest(p)
	if err != nil || !ok || req.AccountID != 2000100 || req.GuildName != "OfferGuild" {
		t.Fatalf("parse: ok=%v err=%v req=%+v", ok, err, req)
	}
}

// ZC_ACK_REQ_ALLY_GUILD 0x0173 <answer>.B, 3 bytes.
func TestParseGuildAllianceResult0173(t *testing.T) {
	f := &guildFixture{}
	f.u16(0).u8(2)
	p := f.packet(PacketZCGuildAllianceResult)
	checkPacketLen20250716(t, p)
	res, ok, err := ParseGuildAllianceResult(p)
	if err != nil || !ok || res.Result != 2 {
		t.Fatalf("parse: ok=%v err=%v res=%+v", ok, err, res)
	}
}

// ZC_ACK_REQ_HOSTILE_GUILD 0x0181 <result>.B, 3 bytes.
func TestParseGuildHostilityResult0181(t *testing.T) {
	f := &guildFixture{}
	f.u16(0).u8(0)
	p := f.packet(PacketZCGuildHostilityResult)
	checkPacketLen20250716(t, p)
	res, ok, err := ParseGuildHostilityResult(p)
	if err != nil || !ok || res.Result != 0 {
		t.Fatalf("parse: ok=%v err=%v res=%+v", ok, err, res)
	}
}

// ZC_DELETE_RELATED_GUILD 0x0184 <guild id>.L <relation>.L, 10 bytes.
func TestParseGuildRelationDeleted0184(t *testing.T) {
	f := &guildFixture{}
	f.u16(0).u32(22).u32(1)
	p := f.packet(PacketZCGuildRelationDeleted)
	checkPacketLen20250716(t, p)
	res, ok, err := ParseGuildRelationDeleted(p)
	if err != nil || !ok || res.GuildID != 22 || res.Relation != 1 {
		t.Fatalf("parse: ok=%v err=%v res=%+v", ok, err, res)
	}
}

// ZC_ADD_RELATED_GUILD 0x0185 <relation>.L <guild id>.L <name>.24B, 34 bytes.
func TestParseGuildRelationAdded0185(t *testing.T) {
	f := &guildFixture{}
	f.u16(0).u32(0).u32(11).str("AlliedGuild", 24)
	p := f.packet(PacketZCGuildRelationAdded)
	checkPacketLen20250716(t, p)
	res, ok, err := ParseGuildRelationAdded(p)
	if err != nil || !ok || res != (GuildRelation{Relation: 0, GuildID: 11, Name: "AlliedGuild"}) {
		t.Fatalf("parse: ok=%v err=%v res=%+v", ok, err, res)
	}
}

// struct PACKET_ZC_GUILD_AGIT_INFO 0x0B27: packetType, packetLength, castle_list[] int8.
func TestParseGuildAgitInfo0B27(t *testing.T) {
	f := &guildFixture{}
	f.u16(0).u16(0).u8(1).u8(16).u8(21)
	p := f.varPacket(PacketZCGuildAgitInfo)
	if len(p.Data) != 7 {
		t.Fatalf("fixture len %d", len(p.Data))
	}
	checkPacketLen20250716(t, p)
	info, ok, err := ParseGuildAgitInfo(p)
	if err != nil || !ok {
		t.Fatalf("parse: ok=%v err=%v", ok, err)
	}
	if got := fmt.Sprintf("%v", info.CastleIDs); got != "[1 16 21]" {
		t.Fatalf("castle ids = %v", info.CastleIDs)
	}
}

func TestParseGuildAgitInfo0B27SkipsZeroAndEmpty(t *testing.T) {
	f := &guildFixture{}
	f.u16(0).u16(0)
	p := f.varPacket(PacketZCGuildAgitInfo)
	info, ok, err := ParseGuildAgitInfo(p)
	if err != nil || !ok || len(info.CastleIDs) != 0 {
		t.Fatalf("empty: ok=%v err=%v info=%+v", ok, err, info)
	}
	f = &guildFixture{}
	f.u16(0).u16(0).u8(0).u8(5).u8(0)
	p = f.varPacket(PacketZCGuildAgitInfo)
	info, ok, err = ParseGuildAgitInfo(p)
	if err != nil || !ok || len(info.CastleIDs) != 1 || info.CastleIDs[0] != 5 {
		t.Fatalf("skip zero: ok=%v err=%v info=%+v", ok, err, info)
	}
}

// struct PACKET_ZC_REQ_ACK_AGIT_INVESTMENT 0x0B2D, 11 bytes.
func TestParseAgitInvestment0B2D(t *testing.T) {
	f := &guildFixture{}
	f.u16(0).u8(1).i32(32).i32(18)
	p := f.packet(PacketZCAgitInvestmentAck)
	if len(p.Data) != 11 {
		t.Fatalf("fixture len %d", len(p.Data))
	}
	checkPacketLen20250716(t, p)
	inv, ok, err := ParseAgitInvestment(p)
	if err != nil || !ok || inv != (AgitInvestment{CastleID: 1, Economy: 32, Defense: 18}) {
		t.Fatalf("parse: ok=%v err=%v inv=%+v", ok, err, inv)
	}
}

// struct PACKET_ZC_REQ_ACK_MOVE_GUILD_AGIT 0x0B2E, 4 bytes.
func TestParseMoveGuildAgitResult0B2E(t *testing.T) {
	f := &guildFixture{}
	f.u16(0).i16(MoveGuildAgitNotEnoughZeny)
	p := f.packet(PacketZCMoveGuildAgitAck)
	if len(p.Data) != 4 {
		t.Fatalf("fixture len %d", len(p.Data))
	}
	checkPacketLen20250716(t, p)
	res, ok, err := ParseMoveGuildAgitResult(p)
	if err != nil || !ok || res.Result != MoveGuildAgitNotEnoughZeny {
		t.Fatalf("parse: ok=%v err=%v res=%+v", ok, err, res)
	}
}

func TestBuildCastleRequestPackets(t *testing.T) {
	invest := BuildAgitInvestmentRequestPacket(7)
	if len(invest) != 3 || binary.LittleEndian.Uint16(invest[0:2]) != PacketCZReqAgitInvestment || invest[2] != 7 {
		t.Fatalf("investment packet = %x", invest)
	}
	move := BuildMoveGuildAgitPacket(21)
	if len(move) != 3 || binary.LittleEndian.Uint16(move[0:2]) != PacketCZReqMoveGuildAgit || move[2] != 21 {
		t.Fatalf("move packet = %x", move)
	}
}
