package game

import (
	"encoding/binary"
	"strings"
	"testing"
	"time"

	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/game/internal/testutil"
	"github.com/kivutar/goro/input"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/session"
)

func edenListPacket(t *testing.T, list network.EdenList) network.Packet {
	t.Helper()
	data := network.BuildEdenListPacket(list)
	return network.Packet{ID: network.PacketZCEdenList, Data: data}
}

func edenShopPacket(t *testing.T, shop network.EdenShop) network.Packet {
	t.Helper()
	data := network.BuildEdenShopPacket(shop)
	return network.Packet{ID: network.PacketZCEdenShop, Data: data}
}

func edenQuestHuntPacket() network.Packet {
	data := make([]byte, 18)
	binary.LittleEndian.PutUint16(data[0:2], network.PacketZCQuestHunt)
	binary.LittleEndian.PutUint16(data[2:4], uint16(len(data)))
	binary.LittleEndian.PutUint16(data[4:6], 1)
	binary.LittleEndian.PutUint32(data[6:10], 11114)
	binary.LittleEndian.PutUint32(data[10:14], 1004)
	binary.LittleEndian.PutUint16(data[14:16], 10)
	binary.LittleEndian.PutUint16(data[16:18], 3)
	return network.Packet{ID: network.PacketZCQuestHunt, Data: data}
}

func edenGroundSkillPacket() network.Packet {
	data := make([]byte, 18)
	binary.LittleEndian.PutUint16(data[0:2], 0x0117)
	binary.LittleEndian.PutUint16(data[2:4], 21)
	binary.LittleEndian.PutUint32(data[4:8], 2000001)
	binary.LittleEndian.PutUint16(data[8:10], 5)
	binary.LittleEndian.PutUint16(data[10:12], 40)
	binary.LittleEndian.PutUint16(data[12:14], 50)
	return network.Packet{ID: 0x0117, Data: data}
}

func testEdenHuntList() network.EdenList {
	return network.EdenList{
		Level: 20,
		Merit: 8,
		Quests: []network.EdenQuest{{
			QuestID: 11114, State: network.EdenStateActive, MinLv: 11, MaxLv: 25,
			HuntCount: 3, HuntMax: 10, Name: "Hornet Hunting", Hint: "Hunt 10 Hornets.",
		}},
	}
}

func TestEdenProgressPacketsDoNotOpenWindow(t *testing.T) {
	ctx := client.Context{Session: &session.Session{}, Input: input.NewState(), UIManager: &worldModeTestUIManager{}, ScreenW: 1024, ScreenH: 768}
	m := &WorldMode{}

	if _, stop := m.handleNetworkPacket(ctx, edenListPacket(t, testEdenHuntList()), time.Now()); stop {
		t.Fatal("eden list stopped the frame")
	}
	if m.ui.eden.IsOpen() {
		t.Fatal("Eden list packet opened the window")
	}

	m.handleNetworkPacket(ctx, edenShopPacket(t, network.EdenShop{Merit: 8, Items: []network.EdenShopItem{{
		Slot: 0, Cat: network.EdenCatSupply, ItemID: 501, Amount: 5, PriceMerit: 1,
	}}}), time.Now())
	if m.ui.eden.IsOpen() {
		t.Fatal("Eden shop packet opened the window")
	}

	m.handleNetworkPacket(ctx, edenQuestHuntPacket(), time.Now())
	if m.ui.eden.IsOpen() {
		t.Fatal("quest hunt packet opened the Eden window")
	}

	m.handleNetworkPacket(ctx, edenGroundSkillPacket(), time.Now())
	if m.ui.eden.IsOpen() {
		t.Fatal("monster skill packet opened the Eden window")
	}
}

func TestEdenMenuOpensAndProgressRefreshes(t *testing.T) {
	netClient, server := testutil.NewConnection(t, 20250716)
	ctx := client.Context{Network: netClient, Session: &session.Session{}, Input: input.NewState(), UIManager: &worldModeTestUIManager{}, ScreenW: 1024, ScreenH: 768}
	m := &WorldMode{}
	cbs := m.basicMenuCallbacks(ctx)
	if cbs.OnEden == nil {
		t.Fatal("basic menu is missing the Eden button")
	}
	cbs.OnEden()
	if !m.ui.eden.IsOpen() {
		t.Fatal("Eden menu button did not open the board")
	}
	if m.ui.interactionModalOpen() {
		t.Fatal("Eden board was treated as a modal")
	}
	readBotTestPackets(t, server, network.BuildEdenReqPacket(network.EdenActList, 0))

	m.handleNetworkPacket(ctx, edenListPacket(t, testEdenHuntList()), time.Now())
	if !m.ui.eden.IsOpen() {
		t.Fatal("list refresh closed the open board")
	}

	m.handleNetworkPacket(ctx, network.Packet{ID: network.PacketZCEdenResult, Data: network.BuildEdenResultPacket(network.EdenResult{Result: network.EdenErrNotDone, QuestID: 11114})}, time.Now())
	if messages := m.ui.console.Messages(); len(messages) == 0 || !strings.Contains(messages[len(messages)-1].Text, "not finished") {
		t.Fatalf("result banner = %+v", m.ui.console.Messages())
	}

	next := m.nextWorldMode()
	if !next.ui.eden.IsOpen() {
		t.Fatal("map transition dropped the Eden window")
	}
}

func TestEdenMonsterSkillDoesNotOpenAfterList(t *testing.T) {
	ctx := client.Context{Session: &session.Session{}, Input: input.NewState(), UIManager: &worldModeTestUIManager{}, ScreenW: 1024, ScreenH: 768}
	m := &WorldMode{}
	m.handleNetworkPacket(ctx, edenListPacket(t, testEdenHuntList()), time.Now())
	m.handleNetworkPacket(ctx, edenGroundSkillPacket(), time.Now())
	m.handleNetworkPacket(ctx, edenQuestHuntPacket(), time.Now())
	if m.ui.eden.IsOpen() {
		t.Fatal("hunt progress plus a monster skill opened the Eden window")
	}
}
