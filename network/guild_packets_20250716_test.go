package network

import (
	"bytes"
	"encoding/binary"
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
