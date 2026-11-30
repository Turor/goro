package game

import (
	"encoding/binary"
	"testing"
	"time"

	"github.com/gogpu/gpucontext"
	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/game/internal/testutil"
	"github.com/kivutar/goro/input"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/session"
)

func TestQuestPacketsReachSessionAndActivationWaitsForAck(t *testing.T) {
	netClient, server := testutil.NewConnection(t, 20080910)
	ctx := client.Context{Network: netClient, Session: &session.Session{}}
	mode := &WorldMode{}
	send := func(id uint16, data []byte) {
		t.Helper()
		binary.LittleEndian.PutUint16(data, id)
		mode.handleNetworkPacket(ctx, network.Packet{ID: id, Data: data}, time.Now())
	}
	list := []byte{0, 0, 13, 0, 1, 0, 0, 0, 0xe9, 3, 0, 0, 1}
	send(network.PacketZCQuestList, list)
	mission := make([]byte, 112)
	binary.LittleEndian.PutUint16(mission[2:], 112)
	binary.LittleEndian.PutUint32(mission[4:], 1)
	binary.LittleEndian.PutUint32(mission[8:], 1001)
	binary.LittleEndian.PutUint16(mission[20:], 1)
	binary.LittleEndian.PutUint32(mission[22:], 1002)
	copy(mission[28:], "Poring")
	send(network.PacketZCQuestMissions, mission)
	hunt := []byte{0, 0, 18, 0, 1, 0, 0xe9, 3, 0, 0, 0xea, 3, 0, 0, 10, 0, 4, 0}
	send(network.PacketZCQuestHunt, hunt)
	quest := ctx.Session.Quests.Entries[1001]
	if !quest.Active || len(quest.Objectives) != 1 || quest.Objectives[0].Current != 4 || quest.Objectives[0].Required != 10 {
		t.Fatalf("quest after login and hunt = %+v", quest)
	}
	mode.setQuestActive(ctx, 1001, false)
	readBotTestPackets(t, server, []byte{0xb6, 2, 0xe9, 3, 0, 0, 0})
	if !ctx.Session.Quests.Entries[1001].Active {
		t.Fatal("quest changed before server ACK")
	}
	send(network.PacketZCQuestActive, []byte{0, 0, 0xe9, 3, 0, 0, 0})
	if ctx.Session.Quests.Entries[1001].Active {
		t.Fatal("activation ACK ignored")
	}
	// Malformed packets must leave the previous snapshot untouched.
	version := ctx.Session.Quests.Version
	send(network.PacketZCQuestList, []byte{0, 0, 8, 0, 255, 255, 255, 255})
	if ctx.Session.Quests.Version != version || len(ctx.Session.Quests.Entries) != 1 {
		t.Fatal("malformed list changed journal")
	}
	send(network.PacketZCQuestDelete, []byte{0, 0, 0xe9, 3, 0, 0})
	if len(ctx.Session.Quests.Entries) != 0 {
		t.Fatal("delete did not remove quest")
	}
}

func TestQuestShortcutAndMapTransition(t *testing.T) {
	ctx := client.Context{Session: &session.Session{}, Input: input.NewState(), UIManager: &worldModeTestUIManager{}, ScreenW: 1024, ScreenH: 768}
	ctx.Session.Quests.Set(session.Quest{ID: 1001, Active: true})
	ctx.Input.SetKey(input.KeyAlt, true)
	ctx.Input.SetKeyCode(gpucontext.KeyU, true)
	mode := &WorldMode{}
	if !mode.PrepareTextInput(ctx, gpucontext.KeyU) {
		t.Fatal("Alt+U leaked a character to chat")
	}
	if !mode.toggleQuestWindowFromInput(ctx) || !mode.ui.questWindow.IsOpen() {
		t.Fatal("Alt+U did not open journal")
	}
	if ctx.Input.KeyCodeJustPressed(gpucontext.KeyU) {
		t.Fatal("shortcut did not consume U")
	}
	next := mode.nextWorldMode()
	next.rebindPersistentUI(ctx)
	if !next.ui.questWindow.IsOpen() || len(ctx.Session.Quests.Entries) != 1 {
		t.Fatal("map transition lost journal")
	}
	ctx.Input = input.NewState()
	ctx.Input.SetKey(input.KeyAlt, true)
	ctx.Input.SetKeyCode(gpucontext.KeyU, true)
	if !next.toggleQuestWindowFromInput(ctx) || next.ui.questWindow.IsOpen() {
		t.Fatal("Alt+U did not close carried journal")
	}
	if !mode.ui.questWindow.IsOpen() {
		t.Fatal("carried window still changed the old mode")
	}
}

func TestQuestShortcutDoesNotStealAltGr(t *testing.T) {
	ctx := client.Context{Input: input.NewState()}
	ctx.Input.SetKeyCode(gpucontext.KeyRightAlt, true)
	ctx.Input.SetKeyCode(gpucontext.KeyU, true)
	mode := &WorldMode{}
	if mode.toggleQuestWindowFromInput(ctx) || mode.suppressShortcutText(ctx, gpucontext.KeyU) {
		t.Fatal("journal stole AltGr typing")
	}
}

func TestRenewalQuestPacketsReachSession(t *testing.T) {
	ctx := client.Context{Session: &session.Session{}}
	mode := &WorldMode{}
	send := func(id uint16, data []byte) {
		t.Helper()
		binary.LittleEndian.PutUint16(data, id)
		mode.handleNetworkPacket(ctx, network.Packet{ID: id, Data: data}, time.Now())
	}
	// ZC_ALL_QUEST_LIST4 with one quest and one objective (Poring 3/10).
	list := make([]byte, 8+15+48)
	binary.LittleEndian.PutUint16(list[2:], uint16(len(list)))
	binary.LittleEndian.PutUint32(list[4:], 1)
	binary.LittleEndian.PutUint32(list[8:], 1001)
	list[12] = 1
	binary.LittleEndian.PutUint16(list[21:], 1)
	binary.LittleEndian.PutUint32(list[23+12:], 1002)
	binary.LittleEndian.PutUint16(list[23+20:], 3)
	binary.LittleEndian.PutUint16(list[23+22:], 10)
	copy(list[23+24:], "Poring")
	send(network.PacketZCQuestListV4, list)
	if q := ctx.Session.Quests.Entries[1001]; !q.Active || len(q.Objectives) != 1 || q.Objectives[0].Required != 10 || q.Objectives[0].Current != 3 {
		t.Fatalf("list = %+v", q)
	}
	// ZC_ADD_QUEST_EX, then ZC_HUNTING_QUEST_INFO fills the required count.
	add := make([]byte, 155)
	binary.LittleEndian.PutUint32(add[2:], 2002)
	add[6] = 1
	binary.LittleEndian.PutUint16(add[15:], 2)
	binary.LittleEndian.PutUint32(add[17+12:], 1002)
	binary.LittleEndian.PutUint32(add[17+46+12:], 1063)
	send(network.PacketZCQuestAddV4, add)
	info := make([]byte, 4+24)
	binary.LittleEndian.PutUint16(info[2:], uint16(len(info)))
	for i, required := range []uint16{5, 7} {
		r := info[4+i*12:]
		binary.LittleEndian.PutUint32(r, 2002)
		binary.LittleEndian.PutUint32(r[4:], uint32(1002+61*i))
		binary.LittleEndian.PutUint16(r[8:], required)
	}
	send(network.PacketZCQuestHuntInfo, info)
	// ZC_UPDATE_MISSION_HUNT_EX names the objective by index.
	hunt := make([]byte, 6+16)
	binary.LittleEndian.PutUint16(hunt[2:], uint16(len(hunt)))
	binary.LittleEndian.PutUint16(hunt[4:], 1)
	binary.LittleEndian.PutUint32(hunt[6:], 2002)
	binary.LittleEndian.PutUint32(hunt[10:], 2002)
	binary.LittleEndian.PutUint32(hunt[14:], 1)
	binary.LittleEndian.PutUint16(hunt[18:], 7)
	binary.LittleEndian.PutUint16(hunt[20:], 4)
	send(network.PacketZCQuestHuntV4, hunt)
	q := ctx.Session.Quests.Entries[2002]
	if len(q.Objectives) != 2 || q.Objectives[0].Required != 5 || q.Objectives[1].Required != 7 || q.Objectives[1].Current != 4 {
		t.Fatalf("added quest = %+v", q)
	}
}
