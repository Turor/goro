package network

import (
	"encoding/binary"
	"testing"
)

// Fixture follows the live Hercules struct at PACKETVER 20250716 (main):
// PACKET_ZC_NPC_MARKET_PURCHASE_RESULT { int16 PacketType; int16
// PacketLength; uint16 result; sub list[] } with sub { uint32 ITID;
// uint16 qty; uint32 price } packed, header 0x0b4e.
func marketResultFixture(result uint16, items ...MarketPurchased) []byte {
	b := make([]byte, 6+10*len(items))
	binary.LittleEndian.PutUint16(b[0:2], 0x0b4e)
	binary.LittleEndian.PutUint16(b[2:4], uint16(len(b)))
	binary.LittleEndian.PutUint16(b[4:6], result)
	for i, it := range items {
		o := 6 + 10*i
		binary.LittleEndian.PutUint32(b[o:o+4], it.ItemID)
		binary.LittleEndian.PutUint16(b[o+4:o+6], it.Qty)
		binary.LittleEndian.PutUint32(b[o+6:o+10], it.Price)
	}
	return b
}

func TestParseMarketPurchaseResult20250716(t *testing.T) {
	raw := marketResultFixture(1, MarketPurchased{ItemID: 501, Qty: 3, Price: 50}, MarketPurchased{ItemID: 1000001, Qty: 1, Price: 70000})
	if got := packetLengths20250716Hercules[0x0b4e]; got != -1 {
		t.Fatalf("0x0b4e length %d, want variable", got)
	}
	res, ok, err := ParseMarketPurchaseResult(Packet{ID: 0x0b4e, Data: raw})
	if err != nil || !ok {
		t.Fatalf("parse ok=%t err=%v", ok, err)
	}
	if !res.Success() || len(res.Items) != 2 {
		t.Fatalf("result %+v", res)
	}
	if res.Items[0] != (MarketPurchased{ItemID: 501, Qty: 3, Price: 50}) || res.Items[1].ItemID != 1000001 || res.Items[1].Price != 70000 {
		t.Fatalf("items %+v", res.Items)
	}
	fail, _, err := ParseMarketPurchaseResult(Packet{ID: 0x0b4e, Data: marketResultFixture(0)})
	if err != nil || fail.Success() {
		t.Fatalf("error result parsed as %+v err=%v", fail, err)
	}
	if _, _, err := ParseMarketPurchaseResult(Packet{ID: 0x0b4e, Data: raw[:len(raw)-1]}); err == nil {
		t.Fatal("truncated packet accepted")
	}
	if _, ok, _ := ParseMarketPurchaseResult(Packet{ID: 0x0b7a, Data: raw}); ok {
		t.Fatal("market open claimed as result")
	}
}
