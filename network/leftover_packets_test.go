package network

import (
	"encoding/binary"
	"testing"
)

func TestReformLaphineEdenPackets(t *testing.T) {
	ref := BuildReformItemPacket(1234, 7)
	if len(ref) != 8 || ID(ref) != PacketCZReformItem || binary.LittleEndian.Uint16(ref[6:8]) != 7 {
		t.Fatalf("reform %x", ref)
	}
	makePkt := BuildLaphineMakePacket(501, 3, 1)
	if ID(makePkt) != PacketCZLaphineMake || binary.LittleEndian.Uint16(makePkt[2:4]) != 12 {
		t.Fatal("laphine make")
	}
	eden := BuildEdenReqPacket(EdenActAccept, 99)
	if len(eden) != 8 || binary.LittleEndian.Uint32(eden[4:8]) != 99 {
		t.Fatal("eden")
	}
	open := make([]byte, 6)
	binary.LittleEndian.PutUint16(open[0:2], PacketZCReformOpen)
	binary.LittleEndian.PutUint32(open[2:6], 26007)
	got, ok, err := ParseReformOpen(Packet{ID: PacketZCReformOpen, Data: open})
	if err != nil || !ok || got.ItemID != 26007 {
		t.Fatalf("open %+v ok=%t err=%v", got, ok, err)
	}
}

func TestParseEdenListRoundTrip(t *testing.T) {
	src := EdenList{
		Level: 26,
		Merit: 12,
		Quests: []EdenQuest{{
			QuestID: 11114, State: EdenStateActive, MinLv: 11, MaxLv: 25,
			MobID: 1004, HuntCount: 3, HuntMax: 10, ItemID: 940, ItemHave: 4, ItemNeed: 10,
			BaseExp: 900, JobExp: 0, RewardItem: 569, RewardItemAmount: 100, Merit: 4,
			Map: "prt_fild08", SpawnCount: 40, Name: "Hornet Hunting",
			Hint: "Hunt 10 Hornets northwest of Prontera.",
		}},
	}
	pkt := BuildEdenListPacket(src)
	if len(pkt) != edenListHead+edenQuestSize {
		t.Fatalf("list length %d", len(pkt))
	}
	got, ok, err := ParseEdenList(Packet{ID: PacketZCEdenList, Data: pkt})
	if err != nil || !ok {
		t.Fatalf("parse list ok=%t err=%v", ok, err)
	}
	if got.Level != 26 || got.Merit != 12 || len(got.Quests) != 1 {
		t.Fatalf("header %+v", got)
	}
	q := got.Quests[0]
	if q.QuestID != 11114 || q.State != EdenStateActive || q.MinLv != 11 || q.MaxLv != 25 {
		t.Fatalf("identity %+v", q)
	}
	if q.MobID != 1004 || q.HuntCount != 3 || q.HuntMax != 10 || q.ItemID != 940 || q.ItemHave != 4 || q.ItemNeed != 10 {
		t.Fatalf("progress %+v", q)
	}
	if q.BaseExp != 900 || q.RewardItem != 569 || q.RewardItemAmount != 100 || q.Merit != 4 {
		t.Fatalf("rewards %+v", q)
	}
	if q.Map != "prt_fild08" || q.SpawnCount != 40 || q.Name != "Hornet Hunting" {
		t.Fatalf("text %+v", q)
	}
	if q.Hint != "Hunt 10 Hornets northwest of Prontera." {
		t.Fatalf("hint %q", q.Hint)
	}
}

func TestParseEdenShopUsesEighteenByteEntries(t *testing.T) {
	src := EdenShop{Merit: 20, Items: []EdenShopItem{
		{Slot: 0, Cat: EdenCatSupply, MinLv: 1, ItemID: 501, Amount: 10, PriceMerit: 2, PriceZeny: 0},
		{Slot: 7, Cat: EdenCatGear, MinLv: 26, ItemID: 15032, Amount: 1, PriceMerit: 10, PriceZeny: 500},
	}}
	pkt := BuildEdenShopPacket(src)
	if len(pkt) != edenShopHead+2*edenShopSize {
		t.Fatalf("shop length %d, stride must be 18", len(pkt))
	}
	got, ok, err := ParseEdenShop(Packet{ID: PacketZCEdenShop, Data: pkt})
	if err != nil || !ok {
		t.Fatalf("parse shop ok=%t err=%v", ok, err)
	}
	if got.Merit != 20 || len(got.Items) != 2 {
		t.Fatalf("shop %+v", got)
	}
	if got.Items[1] != src.Items[1] {
		t.Fatalf("second item %+v, want %+v (20-byte stride would desync)", got.Items[1], src.Items[1])
	}
}

func TestEdenResultMessage(t *testing.T) {
	pkt := BuildEdenResultPacket(EdenResult{Result: EdenErrNotDone, QuestID: 11114})
	got, ok, err := ParseEdenResult(Packet{ID: PacketZCEdenResult, Data: pkt})
	if err != nil || !ok || got.Result != EdenErrNotDone || got.QuestID != 11114 {
		t.Fatalf("result %+v ok=%t err=%v", got, ok, err)
	}
	if msg := EdenResultMessage(EdenErrNotDone); msg != "The hunt is not finished yet." {
		t.Fatalf("message %q", msg)
	}
	if EdenResultMessage(EdenOK) != "" {
		t.Fatal("ok result should be silent")
	}
}
