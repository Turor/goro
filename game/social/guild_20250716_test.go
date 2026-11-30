package social

import (
	"bytes"
	"compress/zlib"
	"testing"

	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/session"
	worldstate "github.com/kivutar/goro/world"
)

func TestGuildLeaveByCharIDRemovesNamedMember(t *testing.T) {
	s := &session.Session{
		AccountID: 1, CharID: 2, GuildID: 9,
		Selected: session.Character{Name: "Local"},
		Guild: session.Guild{ID: 9, Members: []session.GuildMember{
			{AccountID: 1, CharID: 2, CharName: "Local", CurrentState: 1},
			{AccountID: 3, CharID: 4, CharName: "Alice", CurrentState: 1},
		}},
	}
	w := &worldstate.World{Actors: map[uint32]worldstate.Actor{3: {ID: 3, Name: "Alice", GuildID: 9, GuildName: "Mandala"}}}
	newTestSystem().HandleGuildMemberDeparture(client.Context{Session: s, World: w}, network.GuildMemberDeparture{CharID: 4, Reason: "bye"})
	if s.Guild.ID != 9 || len(s.Guild.Members) != 1 || s.Guild.Members[0].CharID != 2 {
		t.Fatalf("members after 0x0A83 leave = %+v", s.Guild.Members)
	}
	if w.Actors[3].GuildID != 0 {
		t.Fatalf("visible actor kept guild: %+v", w.Actors[3])
	}
}

func TestGuildExpelByLocalCharIDClearsGuild(t *testing.T) {
	s := &session.Session{
		AccountID: 1, CharID: 2, GuildID: 9, GuildName: "Mandala",
		Selected: session.Character{Name: "Local"},
		Guild:    session.Guild{ID: 9, Members: []session.GuildMember{{AccountID: 1, CharID: 2, CharName: "Local"}}},
	}
	w := &worldstate.World{Player: worldstate.Actor{GuildID: 9, GuildName: "Mandala"}}
	newTestSystem().HandleGuildMemberExpulsion(client.Context{Session: s, World: w}, network.GuildMemberExpulsion{CharID: 2, Reason: "afk"})
	if s.GuildID != 0 || s.Guild.ID != 0 || w.Player.GuildID != 0 {
		t.Fatalf("0x0A82 local expel kept guild: session=%d/%d player=%d", s.GuildID, s.Guild.ID, w.Player.GuildID)
	}
}

func TestGuildDetailsMasterFromCharID(t *testing.T) {
	s := &session.Session{CharID: 2, GuildID: 9, Selected: session.Character{Name: "Local"}}
	ApplyLocalGuildDetails(client.Context{Session: s}, network.GuildInfo{GuildID: 9, GuildName: "Mandala", MasterName: "Someone", MasterCharID: 2})
	if !s.Guild.IsMaster {
		t.Fatal("master char id did not mark the local master")
	}
	ApplyLocalGuildDetails(client.Context{Session: s}, network.GuildInfo{GuildID: 9, GuildName: "Mandala", MasterName: "Local", MasterCharID: 5})
	if s.Guild.IsMaster {
		t.Fatal("name match overrode a different master char id")
	}
}

func TestGuildExpelHistoryKeepsCharID(t *testing.T) {
	s := &session.Session{GuildID: 9, Guild: session.Guild{ID: 9}}
	ApplyLocalGuildExpelHistory(client.Context{Session: s}, []network.GuildExpelHistory{{CharID: 7, CharName: "Bob", Reason: "x"}})
	if len(s.Guild.ExpelHistory) != 1 || s.Guild.ExpelHistory[0].CharID != 7 || s.Guild.ExpelHistory[0].CharName != "Bob" {
		t.Fatalf("history = %+v", s.Guild.ExpelHistory)
	}
}

func TestGuildEmblemChunksAssemble(t *testing.T) {
	var z bytes.Buffer
	w := zlib.NewWriter(&z)
	_, _ = w.Write(bytes.Repeat([]byte{1, 2, 3}, 300))
	_ = w.Close()
	data := z.Bytes()
	m := newTestSystem()
	chunk := func(result uint16, payload []byte) ([]byte, bool) {
		return m.collectGuildEmblemChunk(network.GuildEmblemImage{GuildID: 9, EmblemVersion: 3, Chunked: true, Result: result, Data: payload})
	}
	if _, done := chunk(network.GuildEmblemChunkAdd, []byte("stale")); done {
		t.Fatal("add completed early")
	}
	if _, done := chunk(network.GuildEmblemChunkClear, nil); done {
		t.Fatal("clear completed")
	}
	half := len(data) / 2
	chunk(network.GuildEmblemChunkAdd, data[:half])
	chunk(network.GuildEmblemChunkAdd, data[half:])
	got, done := chunk(network.GuildEmblemChunkComplete, nil)
	if !done || !bytes.Equal(got, data) {
		t.Fatalf("assembled %d bytes done=%v, want %d", len(got), done, len(data))
	}
	if _, done := chunk(network.GuildEmblemChunkComplete, nil); done {
		t.Fatal("second complete with no data reported done")
	}
}

func TestGuildLeaveUnknownCharIDKeepsNamelessMembers(t *testing.T) {
	s := &session.Session{AccountID: 1, CharID: 2, GuildID: 9, Guild: session.Guild{ID: 9, Members: []session.GuildMember{
		{AccountID: 1, CharID: 2}, {AccountID: 3, CharID: 4},
	}}}
	newTestSystem().HandleGuildMemberDeparture(client.Context{Session: s}, network.GuildMemberDeparture{CharID: 99})
	if s.Guild.ID != 9 || len(s.Guild.Members) != 2 {
		t.Fatalf("unknown char id removed a member: %+v", s.Guild.Members)
	}
}
