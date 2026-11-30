package social

import (
	"reflect"
	"testing"

	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/session"
)

func TestPartyCreationFailurePreservesServerState(t *testing.T) {
	for _, party := range []session.Party{
		{RefuseInvites: true},
		{Name: "Existing", Members: []session.PartyMember{{AccountID: 123}}},
	} {
		for _, result := range []uint8{1, 2, 3} {
			s := &session.Session{Party: party}
			mode := newTestSystem()
			mode.HandlePartyCreateResult(client.Context{Session: s}, network.PartyCreateResult{Result: result})
			if !reflect.DeepEqual(s.Party, party) {
				t.Fatalf("result %d changed party state from %+v to %+v", result, party, s.Party)
			}
		}
	}
}

func TestPartyVitalsDoNotCreateMembers(t *testing.T) {
	s := &session.Session{}
	ctx := client.Context{Session: s}

	ApplyPartyMemberHP(ctx, network.PartyMemberHP{AccountID: 123, HP: 10, MaxHP: 20})
	ApplyPartyMemberPosition(ctx, network.PartyMemberPosition{AccountID: 123, X: 5, Y: 6})

	if len(s.Party.Members) != 0 {
		t.Fatalf("party vitals created members: %+v", s.Party.Members)
	}
}

func TestPartyVitalsUpdateKnownMembers(t *testing.T) {
	s := &session.Session{
		Party: session.Party{
			Name:    "party",
			Members: []session.PartyMember{{AccountID: 123, Name: "Alice"}},
		},
	}
	ctx := client.Context{Session: s}

	ApplyPartyMemberHP(ctx, network.PartyMemberHP{AccountID: 123, HP: 10, MaxHP: 20})
	ApplyPartyMemberPosition(ctx, network.PartyMemberPosition{AccountID: 123, X: 5, Y: 6})

	member := s.Party.Members[0]
	if member.HP != 10 || member.MaxHP != 20 || member.X != 5 || member.Y != 6 {
		t.Fatalf("party vitals not applied: %+v", member)
	}
}

func TestApplyPartyListSyncsLocalVitals(t *testing.T) {
	s := &session.Session{
		AccountID: 2000000,
		Selected:  session.Character{Name: "Kivutar"},
		Vitals:    session.Vitals{HP: 75, MaxHP: 100},
	}
	ctx := client.Context{Session: s}

	ApplyPartyList(ctx, network.PartyList{
		Name: "party",
		Members: []network.PartyMember{
			{AccountID: 2000000, Name: "Kivutar"},
			{AccountID: 3000000, Name: "Alice"},
		},
	})

	member := findPartyMember(&s.Party, 2000000)
	if member == nil || member.HP != 75 || member.MaxHP != 100 {
		t.Fatalf("local party member = %+v, want 75/100", member)
	}
}

func TestSyncLocalPartyVitalsFallsBackToSelectedCharacter(t *testing.T) {
	s := &session.Session{
		AccountID: 2000000,
		Selected:  session.Character{Name: "Kivutar", HP: 40, MaxHP: 55},
		Party:     session.Party{Name: "party"},
	}
	ctx := client.Context{Session: s}

	SyncLocalPartyVitals(ctx)

	member := findPartyMember(&s.Party, 2000000)
	if member == nil || member.HP != 40 || member.MaxHP != 55 {
		t.Fatalf("local party member = %+v, want selected character 40/55", member)
	}
}

func TestApplyLivePartyStatePackets(t *testing.T) {
	s := &session.Session{
		Party: session.Party{
			Name: "party",
			Members: []session.PartyMember{
				{AccountID: 10, Name: "Leader", Role: 0, Job: 1, Level: 10},
				{AccountID: 11, Name: "Alice", Role: 1, Job: 2, Level: 20},
			},
		},
	}
	ctx := client.Context{Session: s}

	ApplyPartyOption(ctx, network.PartyOption{ExpOption: 1, ItemPickup: 1, ItemDivision: 1, HasItemRules: true})
	if s.Party.ExpShare != 1 || s.Party.ItemPickup != 1 || s.Party.ItemDivision != 1 {
		t.Fatalf("party option not applied: %+v", s.Party)
	}

	ApplyPartyMemberJobLevel(ctx, network.PartyMemberJobLevel{AccountID: 11, Job: 4002, Level: 99})
	ApplyPartyMemberAlive(ctx, network.PartyMemberAlive{AccountID: 11, Dead: true})
	ApplyPartyLeaderChanged(ctx, network.PartyLeaderChanged{PrevAccountID: 10, NewAccountID: 11})

	leader := findPartyMember(&s.Party, 10)
	alice := findPartyMember(&s.Party, 11)
	if leader == nil || alice == nil {
		t.Fatal("missing members")
	}
	if leader.Leader() {
		t.Fatalf("previous leader still marked leader: %+v", leader)
	}
	if !alice.Leader() || alice.Job != 4002 || alice.Level != 99 || !alice.Dead {
		t.Fatalf("alice not updated: %+v", alice)
	}
}

func TestApplyPartyMemberJoinShareRules(t *testing.T) {
	s := &session.Session{AccountID: 10}
	ctx := client.Context{Session: s}
	ApplyPartyMemberJoin(ctx, network.PartyMember{
		AccountID: 11, Name: "Bob", GroupName: "party", Role: 1,
		SharePickup: 1, ShareLoot: 0, HasShareRules: true,
	})
	if s.Party.ItemPickup != 1 || s.Party.ItemDivision != 0 || s.Party.Name != "" {
		t.Fatalf("share rules/name = %+v", s.Party)
	}
	ApplyPartyMemberJoin(ctx, network.PartyMember{
		AccountID: 10, Name: "Me", GroupName: "party", Role: 0,
		SharePickup: 1, ShareLoot: 1, HasShareRules: true,
	})
	if s.Party.Name != "party" || s.Party.ItemDivision != 1 {
		t.Fatalf("self join = %+v", s.Party)
	}
}
