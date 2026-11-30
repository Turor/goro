package network

import (
	"bytes"
	"testing"
)

// Fixtures follow the Hercules packets_struct.h layouts for PACKETVER
// 20250716 with ENABLE_CASHSHOP_PREVIEW_PATCH off.

func TestCashShopLengths(t *testing.T) {
	for id, want := range map[uint16]int{
		PacketCZCashShopOpen2:    6,
		PacketZCCashShopOpen:     14,
		PacketCZCashShopSchedule: 2,
		PacketCZCashShopClose:    2,
		PacketZCCashShopBuyAck:   16,
		PacketZCCashShopSchedule: -1,
		PacketCZCashShopBuy:      -1,
	} {
		if got := packetLengths20250716Hercules[id]; got != want {
			t.Fatalf("0x%04X length %d, want %d", id, got, want)
		}
	}
}

func TestCashShopBuilders(t *testing.T) {
	if got := BuildCashShopOpenPacket(0); !bytes.Equal(got, []byte{0x6d, 0x0b, 0, 0, 0, 0}) {
		t.Fatalf("open % x", got)
	}
	if got := BuildCashShopSchedulePacket(); !bytes.Equal(got, []byte{0xc9, 0x08}) {
		t.Fatalf("schedule % x", got)
	}
	if got := BuildCashShopClosePacket(); !bytes.Equal(got, []byte{0x4a, 0x08}) {
		t.Fatalf("close % x", got)
	}
	got := BuildCashShopBuyPacket(0, []CashShopBuyItem{{ItemID: 909, Amount: 2, Tab: 7}})
	want := []byte{0x48, 0x08, 20, 0, 1, 0, 0, 0, 0, 0, 0x8d, 0x03, 0, 0, 2, 0, 0, 0, 7, 0}
	if !bytes.Equal(got, want) {
		t.Fatalf("buy\n got % x\nwant % x", got, want)
	}
}

func TestParseCashShopPackets(t *testing.T) {
	o, ok, err := ParseCashShopOpen(Packet{ID: 0x0b6e, Data: []byte{0x6e, 0x0b, 0x10, 0x27, 0, 0, 5, 0, 0, 0, 0, 0, 0, 0}})
	if err != nil || !ok || o.CashPoints != 10000 || o.KafraPoints != 5 || o.Tab != 0 {
		t.Fatalf("open %+v %v %v", o, ok, err)
	}
	// ZC_ACK_SCHEDULER_CASHITEM: type len count.W tabNum.W {itemId.L price.L}
	sched := []byte{0xca, 0x08, 24, 0, 2, 0, 7, 0, 0x8d, 0x03, 0, 0, 0x90, 0x01, 0, 0, 0x8b, 0x03, 0, 0, 0xf4, 0x01, 0, 0}
	s, ok, err := ParseCashShopSchedule(Packet{ID: 0x08ca, Data: sched})
	if err != nil || !ok || s.Tab != 7 || len(s.Items) != 2 || s.Items[0] != (CashShopItem{ItemID: 909, Price: 400}) || s.Items[1] != (CashShopItem{ItemID: 907, Price: 500}) {
		t.Fatalf("schedule %+v %v %v", s, ok, err)
	}
	bad := append([]byte(nil), sched...)
	bad[4] = 3
	if _, _, err := ParseCashShopSchedule(Packet{ID: 0x08ca, Data: bad}); err == nil {
		t.Fatal("count mismatch accepted")
	}
	a, ok, err := ParseCashShopBuyAck(Packet{ID: 0x0849, Data: []byte{0x49, 0x08, 0x8d, 0x03, 0, 0, 2, 0, 0x60, 0x22, 0, 0, 0, 0, 0, 0}})
	if err != nil || !ok || a.ItemID != 909 || a.Result != CashShopBuyShortCash || a.CashPoints != 8800 || a.KafraPoints != 0 {
		t.Fatalf("ack %+v %v %v", a, ok, err)
	}
}
