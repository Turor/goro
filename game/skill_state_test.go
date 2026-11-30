package game

import (
	"encoding/binary"
	"testing"
	"time"

	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/session"
	worldstate "github.com/kivutar/goro/world"
)

func TestSkillStatePacketsUpdateSession(t *testing.T) {
	now := time.Unix(5000, 0)
	ctx := client.Context{Session: &session.Session{AccountID: 2000100, CharID: 150000}, World: worldstate.New()}

	cd := make([]byte, 8)
	binary.LittleEndian.PutUint16(cd[0:], 0x043D)
	binary.LittleEndian.PutUint16(cd[2:], 2008)
	binary.LittleEndian.PutUint32(cd[4:], 3000)
	if handled, err := applySkillStatePacket(ctx, network.Packet{ID: 0x043D, Data: cd}, now); !handled || err != nil {
		t.Fatalf("0x043D handled=%v err=%v", handled, err)
	}
	if rem, total, ok := ctx.Session.Skills.Cooldown(2008, now.Add(time.Second)); !ok || rem != 2*time.Second || total != 3*time.Second {
		t.Fatalf("cooldown = %v %v %v", rem, total, ok)
	}

	list := make([]byte, 14)
	binary.LittleEndian.PutUint16(list[0:], 0x0985)
	binary.LittleEndian.PutUint16(list[2:], 14)
	binary.LittleEndian.PutUint16(list[4:], 5031)
	binary.LittleEndian.PutUint32(list[6:], 60000)
	binary.LittleEndian.PutUint32(list[10:], 45000)
	mode := NewLoginMode()
	// The login list can arrive while the login mode still owns packets.
	if handled, err := applyLoginWorldPacket(ctx, network.Packet{ID: 0x0985, Data: list}, &mode.console); !handled || err != nil {
		t.Fatalf("0x0985 handled=%v err=%v", handled, err)
	}
	if _, total, ok := ctx.Session.Skills.Cooldown(5031, time.Now()); !ok || total != time.Minute {
		t.Fatalf("login cooldown total=%v ok=%v", total, ok)
	}

	soul := make([]byte, 8)
	binary.LittleEndian.PutUint16(soul[0:], 0x0B73)
	binary.LittleEndian.PutUint32(soul[2:], 2000100)
	binary.LittleEndian.PutUint16(soul[6:], 9)
	applySkillStatePacket(ctx, network.Packet{ID: 0x0B73, Data: soul}, now)
	binary.LittleEndian.PutUint32(soul[2:], 2000999) // another player's souls
	binary.LittleEndian.PutUint16(soul[6:], 1)
	applySkillStatePacket(ctx, network.Packet{ID: 0x0B73, Data: soul}, now)
	if ctx.Session.Spirits.SoulEnergy != 9 {
		t.Fatalf("soul energy = %d, want 9 (other actors ignored)", ctx.Session.Spirits.SoulEnergy)
	}

	charm := make([]byte, 10)
	binary.LittleEndian.PutUint16(charm[0:], 0x08CF)
	binary.LittleEndian.PutUint32(charm[2:], 2000100)
	binary.LittleEndian.PutUint16(charm[6:], network.CharmTypeWind)
	binary.LittleEndian.PutUint16(charm[8:], 4)
	applySkillStatePacket(ctx, network.Packet{ID: 0x08CF, Data: charm}, now)
	if ctx.Session.Spirits.CharmType != network.CharmTypeWind || ctx.Session.Spirits.CharmCount != 4 {
		t.Fatalf("charm = %+v", ctx.Session.Spirits)
	}
	binary.LittleEndian.PutUint16(charm[8:], 0)
	applySkillStatePacket(ctx, network.Packet{ID: 0x08CF, Data: charm}, now)
	if ctx.Session.Spirits.CharmCount != 0 || ctx.Session.Spirits.CharmType != network.CharmTypeNone {
		t.Fatalf("charm after clear = %+v", ctx.Session.Spirits)
	}
}
