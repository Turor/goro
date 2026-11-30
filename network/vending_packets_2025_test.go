package network

import (
	"encoding/binary"
	"testing"
)

// Fixtures follow the Hercules PACKETVER 20250716 structs in packets_struct.h:
// PACKET_ZC_PC_PURCHASE_ITEMLIST_FROMMC (12 + n*79), PACKET_ZC_PC_PURCHASE_MYITEMLIST
// (8 + n*73), clif_openvendingAck (0x0A28, 3) and clif_vendingreport (0x09E5, 18).

func vendingOption(e []byte, off int, index, value int16, param uint8) {
	binary.LittleEndian.PutUint16(e[off:off+2], uint16(index))
	binary.LittleEndian.PutUint16(e[off+2:off+4], uint16(value))
	e[off+4] = param
}

func TestParseVendingItemList0B3D(t *testing.T) {
	data := make([]byte, 12+2*79)
	binary.LittleEndian.PutUint16(data[0:2], 0x0B3D)
	binary.LittleEndian.PutUint16(data[2:4], uint16(len(data)))
	binary.LittleEndian.PutUint32(data[4:8], 2000123)
	binary.LittleEndian.PutUint32(data[8:12], 0xCAFE01)
	e := data[12 : 12+79]
	binary.LittleEndian.PutUint32(e[0:4], 1500)  // price
	binary.LittleEndian.PutUint16(e[4:6], 3)     // amount
	binary.LittleEndian.PutUint16(e[6:8], 4)     // index (cart+2)
	e[8] = 4                                     // itemType
	binary.LittleEndian.PutUint32(e[9:13], 1101) // itemId
	e[13] = 1                                    // identified
	e[14] = 0                                    // damaged
	binary.LittleEndian.PutUint32(e[15:19], 4001)
	binary.LittleEndian.PutUint32(e[27:31], 4999)
	vendingOption(e, 31, 1, 25, 0)
	vendingOption(e, 51, 5, -3, 2)
	vendingOption(e, 56, 7, 9, 1)
	binary.LittleEndian.PutUint32(e[71:75], 2) // location
	binary.LittleEndian.PutUint16(e[75:77], 6) // viewSprite
	e[77] = 7                                  // refine
	e[78] = 2                                  // grade
	e2 := data[12+79:]
	binary.LittleEndian.PutUint32(e2[0:4], 50)
	binary.LittleEndian.PutUint16(e2[4:6], 100)
	binary.LittleEndian.PutUint16(e2[6:8], 5)
	e2[8] = 0
	binary.LittleEndian.PutUint32(e2[9:13], 501)
	e2[13] = 1

	list, ok, err := ParseVendingItemList(Packet{ID: 0x0B3D, Data: data})
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if list.Own || list.OwnerAID != 2000123 || list.VenderID != 0xCAFE01 || !list.HasVenderID || len(list.Items) != 2 {
		t.Fatalf("list=%+v", list)
	}
	it := list.Items[0]
	if it.Price != 1500 || it.Amount != 3 || it.Index != 4 || it.Type != 4 || it.ItemID != 1101 || !it.Identified || it.Damaged {
		t.Fatalf("item=%+v", it)
	}
	if it.Cards != [4]uint32{4001, 0, 0, 4999} || it.Refine != 7 || it.Grade != 2 || it.Location != 2 || it.ViewSprite != 6 {
		t.Fatalf("item tail=%+v", it)
	}
	if it.Options[0] != (ItemOption{Index: 1, Value: 25}) || it.Options[4] != (ItemOption{Index: 5, Value: -3, Param: 2}) || it.ForgeOptions[0] != (ItemOption{Index: 7, Value: 9, Param: 1}) {
		t.Fatalf("options=%+v forge=%+v", it.Options, it.ForgeOptions)
	}
	if list.Items[1].ItemID != 501 || list.Items[1].Amount != 100 || list.Items[1].Index != 5 || list.Items[1].Price != 50 {
		t.Fatalf("item2=%+v", list.Items[1])
	}

	if _, _, err := ParseVendingItemList(Packet{ID: 0x0B3D, Data: data[:len(data)-1]}); err == nil {
		t.Fatal("expected length error")
	}
}

func TestParseVendingItemList0B40(t *testing.T) {
	data := make([]byte, 8+73)
	binary.LittleEndian.PutUint16(data[0:2], 0x0B40)
	binary.LittleEndian.PutUint16(data[2:4], uint16(len(data)))
	binary.LittleEndian.PutUint32(data[4:8], 2000124)
	e := data[8:]
	binary.LittleEndian.PutUint32(e[0:4], 900) // price
	binary.LittleEndian.PutUint16(e[4:6], 12)  // index first in MYITEMLIST
	binary.LittleEndian.PutUint16(e[6:8], 5)   // amount
	e[8] = 5
	binary.LittleEndian.PutUint32(e[9:13], 2301)
	e[13] = 1
	binary.LittleEndian.PutUint32(e[19:23], 4002)
	vendingOption(e, 31, 3, 4, 0)
	e[71] = 9 // refine
	e[72] = 1 // grade

	list, ok, err := ParseVendingItemList(Packet{ID: 0x0B40, Data: data})
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if !list.Own || list.OwnerAID != 2000124 || len(list.Items) != 1 {
		t.Fatalf("list=%+v", list)
	}
	it := list.Items[0]
	if it.Price != 900 || it.Index != 12 || it.Amount != 5 || it.ItemID != 2301 || it.Type != 5 || it.Cards[1] != 4002 || it.Refine != 9 || it.Grade != 1 || it.Options[0].Index != 3 {
		t.Fatalf("item=%+v", it)
	}

	if _, _, err := ParseVendingItemList(Packet{ID: 0x0B40, Data: data[:len(data)-2]}); err == nil {
		t.Fatal("expected length error")
	}
}

func TestParseVendingOpenAck0A28(t *testing.T) {
	ack, ok, err := ParseVendingOpenAck(Packet{ID: 0x0A28, Data: []byte{0x28, 0x0A, 0x00}})
	if err != nil || !ok || ack.Result != 0 {
		t.Fatalf("ack=%+v ok=%v err=%v", ack, ok, err)
	}
	ack, ok, _ = ParseVendingOpenAck(Packet{ID: 0x0A28, Data: []byte{0x28, 0x0A, 0x01}})
	if !ok || ack.Result != 1 {
		t.Fatalf("fail ack=%+v", ack)
	}
	if _, _, err := ParseVendingOpenAck(Packet{ID: 0x0A28, Data: []byte{0x28, 0x0A}}); err == nil {
		t.Fatal("expected short error")
	}
}

func TestParseVendingReport09E5(t *testing.T) {
	data := make([]byte, 18)
	binary.LittleEndian.PutUint16(data[0:2], 0x09E5)
	binary.LittleEndian.PutUint16(data[2:4], 4)
	binary.LittleEndian.PutUint16(data[4:6], 2)
	binary.LittleEndian.PutUint32(data[6:10], 150001)
	binary.LittleEndian.PutUint32(data[10:14], 1764480000)
	binary.LittleEndian.PutUint32(data[14:18], 3000)
	sold, ok, err := ParseVendingSoldItem(Packet{ID: 0x09E5, Data: data})
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if !sold.Report || sold.Index != 4 || sold.Amount != 2 || sold.BuyerCharID != 150001 || sold.Time != 1764480000 || sold.Zeny != 3000 {
		t.Fatalf("sold=%+v", sold)
	}
	if _, _, err := ParseVendingSoldItem(Packet{ID: 0x09E5, Data: data[:17]}); err == nil {
		t.Fatal("expected short error")
	}
}

func TestBuildVendingPurchasePacket0801(t *testing.T) {
	got := BuildVendingPurchasePacket2(2000123, 0xCAFE01, []VendingPurchaseItem{{Index: 4, Amount: 2}, {Index: 5, Amount: 10}})
	want := []byte{
		0x01, 0x08, 0x14, 0x00, // 0801, len 20
		0xFB, 0x84, 0x1E, 0x00, // AID 2000123
		0x01, 0xFE, 0xCA, 0x00, // UniqueID
		0x02, 0x00, 0x04, 0x00, // amount, index
		0x0A, 0x00, 0x05, 0x00,
	}
	if string(got) != string(want) {
		t.Fatalf("got % X want % X", got, want)
	}
	if packetLengths20250716Hercules[0x0801] != -1 || packetLengths20250716Hercules[0x0B3D] != -1 || packetLengths20250716Hercules[0x0B40] != -1 || packetLengths20250716Hercules[0x0A28] != 3 || packetLengths20250716Hercules[0x09E5] != 18 {
		t.Fatal("packet length table mismatch")
	}
}
