package network

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// Fixtures below are laid out field by field from the Hercules
// packets_struct.h structs for PACKETVER 20250716 (main, 32-bit item ids).

func TestBuyingStoreFixedLengths(t *testing.T) {
	for id, want := range map[uint16]int{
		PacketZCOpenBuyingStore:             3,
		PacketZCFailedOpenBuyingStore:       8,
		PacketZCBuyingStoreEntry:            86,
		PacketCZReqCloseBuyingStore:         2,
		PacketZCDisappearBuyingStoreEntry:   6,
		PacketCZReqClickToBuyingStore:       6,
		PacketZCFailedTradeBuyingStoreBuyer: 4,
		PacketZCItemDeleteBuyingStore:       10,
		PacketZCFailedTradeBuyingStoreSell:  8,
		PacketZCUpdateItemFromBuyingStore:   24,
	} {
		if got := packetLengths20250716Hercules[id]; got != want {
			t.Fatalf("0x%04X length %d, want %d", id, got, want)
		}
	}
	for _, id := range []uint16{PacketCZReqOpenBuyingStore, PacketZCMyItemListBuyingStore, PacketZCAckItemListBuyingStore, PacketCZReqTradeBuyingStore} {
		if got := packetLengths20250716Hercules[id]; got != -1 {
			t.Fatalf("0x%04X length %d, want variable", id, got)
		}
	}
}

func TestBuildBuyingStoreOpenPacket(t *testing.T) {
	got := BuildBuyingStoreOpenPacket(100000, true, "Buying jellopy", []BuyingStoreItem{{ItemID: 909, Amount: 20, Price: 15}})
	want := []byte{0x11, 0x08, 99, 0, 0xa0, 0x86, 0x01, 0x00, 1}
	name := make([]byte, 80)
	copy(name, "Buying jellopy")
	want = append(want, name...)
	want = append(want, 0x8d, 0x03, 0, 0, 20, 0, 15, 0, 0, 0)
	if !bytes.Equal(got, want) {
		t.Fatalf("open packet\n got % x\nwant % x", got, want)
	}
	cancel := BuildBuyingStoreOpenPacket(0, false, "", nil)
	if len(cancel) != 89 || cancel[8] != 0 || binary.LittleEndian.Uint16(cancel[2:4]) != 89 {
		t.Fatalf("cancel packet % x", cancel)
	}
}

func TestBuildBuyingStoreSmallPackets(t *testing.T) {
	if got := BuildBuyingStoreClosePacket(); !bytes.Equal(got, []byte{0x15, 0x08}) {
		t.Fatalf("close % x", got)
	}
	if got := BuildBuyingStoreClickPacket(2000047); !bytes.Equal(got, []byte{0x17, 0x08, 0xaf, 0x84, 0x1e, 0x00}) {
		t.Fatalf("click % x", got)
	}
	got := BuildBuyingStoreTradePacket(2000047, 7, []BuyingStoreSellItem{{Index: 5, ItemID: 909, Amount: 3}})
	want := []byte{0x19, 0x08, 20, 0, 0xaf, 0x84, 0x1e, 0x00, 7, 0, 0, 0, 5, 0, 0x8d, 0x03, 0, 0, 3, 0}
	if !bytes.Equal(got, want) {
		t.Fatalf("trade\n got % x\nwant % x", got, want)
	}
}

func buyingListItem(price uint32, amount uint16, typ uint8, id uint32) []byte {
	b := make([]byte, 11)
	binary.LittleEndian.PutUint32(b[0:4], price)
	binary.LittleEndian.PutUint16(b[4:6], amount)
	b[6] = typ
	binary.LittleEndian.PutUint32(b[7:11], id)
	return b
}

func TestParseBuyingStoreLists(t *testing.T) {
	// ZC_MYITEMLIST_BUYING_STORE: type len AID.L zenyLimit.L {price.L amount.W type.B itemId.L}
	own := []byte{0x13, 0x08, 0, 0, 0xaf, 0x84, 0x1e, 0x00, 0xa0, 0x86, 0x01, 0x00}
	own = append(own, buyingListItem(15, 20, 3, 909)...)
	binary.LittleEndian.PutUint16(own[2:4], uint16(len(own)))
	list, ok, err := ParseBuyingStoreList(Packet{ID: 0x0813, Data: own})
	if err != nil || !ok || !list.Own || list.OwnerAID != 2000047 || list.ZenyLimit != 100000 || len(list.Items) != 1 {
		t.Fatalf("own list %+v ok=%v err=%v", list, ok, err)
	}
	if it := list.Items[0]; it.ItemID != 909 || it.Amount != 20 || it.Price != 15 || it.Type != 3 {
		t.Fatalf("own item %+v", it)
	}
	// ZC_ACK_ITEMLIST_BUYING_STORE: type len AID.L storeId.L zenyLimit.L {…}
	other := []byte{0x18, 0x08, 0, 0, 0xaf, 0x84, 0x1e, 0x00, 7, 0, 0, 0, 0xa0, 0x86, 0x01, 0x00}
	other = append(other, buyingListItem(15, 20, 3, 909)...)
	other = append(other, buyingListItem(40, 2, 3, 938)...)
	binary.LittleEndian.PutUint16(other[2:4], uint16(len(other)))
	list, ok, err = ParseBuyingStoreList(Packet{ID: 0x0818, Data: other})
	if err != nil || !ok || list.Own || list.StoreID != 7 || list.ZenyLimit != 100000 || len(list.Items) != 2 || list.Items[1].ItemID != 938 {
		t.Fatalf("store list %+v ok=%v err=%v", list, ok, err)
	}
	bad := append([]byte(nil), other[:len(other)-1]...)
	binary.LittleEndian.PutUint16(bad[2:4], uint16(len(bad)))
	if _, _, err := ParseBuyingStoreList(Packet{ID: 0x0818, Data: bad}); err == nil {
		t.Fatal("misaligned list accepted")
	}
}

func TestParseBuyingStoreFixedPackets(t *testing.T) {
	if slots, ok, err := ParseBuyingStoreSetup(Packet{ID: 0x0810, Data: []byte{0x10, 0x08, 5}}); err != nil || !ok || slots != 5 {
		t.Fatalf("setup %d %v %v", slots, ok, err)
	}
	f, ok, err := ParseBuyingStoreOpenFailed(Packet{ID: 0x0812, Data: []byte{0x12, 0x08, 2, 0, 0x10, 0x27, 0, 0}})
	if err != nil || !ok || f.Result != 2 || f.Weight != 10000 {
		t.Fatalf("open failed %+v", f)
	}
	name := make([]byte, 80)
	copy(name, "Buying jellopy")
	entry := append([]byte{0x14, 0x08, 0xaf, 0x84, 0x1e, 0x00}, name...)
	b, ok, err := ParseBuyingStoreBoard(Packet{ID: 0x0814, Data: entry})
	if err != nil || !ok || b.OwnerAID != 2000047 || b.Name != "Buying jellopy" {
		t.Fatalf("entry %+v", b)
	}
	d, ok, err := ParseBuyingStoreBoardDisappear(Packet{ID: 0x0816, Data: []byte{0x16, 0x08, 0xaf, 0x84, 0x1e, 0x00}})
	if err != nil || !ok || d.OwnerAID != 2000047 {
		t.Fatalf("disappear %+v", d)
	}
	if r, ok, err := ParseBuyingStoreClosed(Packet{ID: 0x081a, Data: []byte{0x1a, 0x08, 4, 0}}); err != nil || !ok || r != 4 {
		t.Fatalf("closed %d", r)
	}
	// ZC_UPDATE_ITEM_FROM_BUYING_STORE (>= 20141016): itemId.L amount.W zeny.L zenyLimit.L charId.L updateTime.L
	up := []byte{0xe6, 0x09, 0x8d, 0x03, 0, 0, 17, 0, 45, 0, 0, 0, 0x73, 0x86, 0x01, 0x00, 0x7f, 0x4a, 0x02, 0x00, 1, 0, 0, 0}
	u, ok, err := ParseBuyingStoreUpdate(Packet{ID: 0x09e6, Data: up})
	if err != nil || !ok || u.ItemID != 909 || u.Amount != 17 || u.Zeny != 45 || u.ZenyLimit != 99955 || u.CharID != 150143 || u.UpdateTime != 1 {
		t.Fatalf("update %+v", u)
	}
	s, ok, err := ParseBuyingStoreSold(Packet{ID: 0x081c, Data: []byte{0x1c, 0x08, 5, 0, 3, 0, 15, 0, 0, 0}})
	if err != nil || !ok || s.Index != 5 || s.Amount != 3 || s.Price != 15 {
		t.Fatalf("sold %+v", s)
	}
	sf, ok, err := ParseBuyingStoreSellFailed(Packet{ID: 0x0824, Data: []byte{0x24, 0x08, 6, 0, 0x8d, 0x03, 0, 0}})
	if err != nil || !ok || sf.Result != 6 || sf.ItemID != 909 {
		t.Fatalf("sell failed %+v", sf)
	}
}
