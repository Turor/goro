package network

import (
	"encoding/binary"
	"testing"
)

func TestBuildTradePackets(t *testing.T) {
	request := BuildTradeRequestPacket(1234)
	if len(request) != 6 || ID(request) != PacketCZReqExchangeItem || binary.LittleEndian.Uint32(request[2:6]) != 1234 {
		t.Fatalf("bad trade request packet: % x", request)
	}
	ack := BuildTradeAckPacket(true)
	if len(ack) != 3 || ID(ack) != PacketCZAckExchangeItem || ack[2] != TradeAckAccept {
		t.Fatalf("bad trade ack packet: % x", ack)
	}
	reject := BuildTradeAckPacket(false)
	if reject[2] != TradeAckCancel {
		t.Fatalf("bad trade reject packet: % x", reject)
	}
	add := BuildTradeAddItemPacket(7, 42)
	if len(add) != 8 || ID(add) != PacketCZAddExchangeItem || binary.LittleEndian.Uint16(add[2:4]) != 7 || binary.LittleEndian.Uint32(add[4:8]) != 42 {
		t.Fatalf("bad trade add packet: % x", add)
	}
	if len(BuildTradeConcludePacket()) != 2 || ID(BuildTradeConcludePacket()) != PacketCZConcludeExchangeItem {
		t.Fatalf("bad trade conclude packet")
	}
	if len(BuildTradeCancelPacket()) != 2 || ID(BuildTradeCancelPacket()) != PacketCZCancelExchangeItem {
		t.Fatalf("bad trade cancel packet")
	}
	if len(BuildTradeCommitPacket()) != 2 || ID(BuildTradeCommitPacket()) != PacketCZExecExchangeItem {
		t.Fatalf("bad trade commit packet")
	}
}

func TestParseTradePackets(t *testing.T) {
	request := make([]byte, 32)
	binary.LittleEndian.PutUint16(request[0:2], PacketZCReqExchangeItem2)
	copy(request[2:26], []byte("Mira"))
	binary.LittleEndian.PutUint32(request[26:30], 2000001)
	binary.LittleEndian.PutUint16(request[30:32], 42)
	parsedRequest, ok, err := ParseTradeRequest(Packet{ID: PacketZCReqExchangeItem2, Data: request})
	if !ok || err != nil || parsedRequest.Name != "Mira" || parsedRequest.TargetID != 2000001 || parsedRequest.Level != 42 {
		t.Fatalf("ParseTradeRequest = %+v ok=%t err=%v", parsedRequest, ok, err)
	}

	response := []byte{0xF5, 0x01, 3, 0, 0, 0, 0, 7, 0}
	binary.LittleEndian.PutUint32(response[3:7], 2000002)
	parsedResponse, ok, err := ParseTradeResponse(Packet{ID: PacketZCAckExchangeItem2, Data: response})
	if !ok || err != nil || parsedResponse.Result != 3 || parsedResponse.TargetID != 2000002 || parsedResponse.Level != 7 {
		t.Fatalf("ParseTradeResponse = %+v ok=%t err=%v", parsedResponse, ok, err)
	}

	item := make([]byte, 19)
	binary.LittleEndian.PutUint16(item[0:2], PacketZCAddExchangeItem)
	binary.LittleEndian.PutUint32(item[2:6], 5)
	binary.LittleEndian.PutUint16(item[6:8], 512)
	item[8] = 1
	item[10] = 2
	binary.LittleEndian.PutUint16(item[11:13], 4001)
	parsedItem, ok, err := ParseTradeItem(Packet{ID: PacketZCAddExchangeItem, Data: item})
	if !ok || err != nil || parsedItem.Amount != 5 || parsedItem.ItemID != 512 || !parsedItem.Identified || parsedItem.Refine != 2 || parsedItem.Cards[0] != 4001 {
		t.Fatalf("ParseTradeItem = %+v ok=%t err=%v", parsedItem, ok, err)
	}

	addAck := []byte{0xEA, 0x00, 9, 0, 0}
	parsedAck, ok, err := ParseTradeAddItemAck(Packet{ID: PacketZCAckAddExchangeItem, Data: addAck})
	if !ok || err != nil || parsedAck.Index != 9 || parsedAck.Result != 0 {
		t.Fatalf("ParseTradeAddItemAck = %+v ok=%t err=%v", parsedAck, ok, err)
	}

	conclude, ok, err := ParseTradeConclude(Packet{ID: PacketZCConcludeExchangeItem, Data: []byte{0xEC, 0x00, 1}})
	if !ok || err != nil || !conclude.Other {
		t.Fatalf("ParseTradeConclude = %+v ok=%t err=%v", conclude, ok, err)
	}

	exec, ok, err := ParseTradeExec(Packet{ID: PacketZCExecExchangeItem, Data: []byte{0xF0, 0x00, 0}})
	if !ok || err != nil || exec.Result != 0 {
		t.Fatalf("ParseTradeExec = %+v ok=%t err=%v", exec, ok, err)
	}
}

func TestParseTradeItem2025(t *testing.T) {
	// Byte fixture of Hercules PACKET_ZC_ADD_EXCHANGE_ITEM at PACKETVER 20250716 (main), 77 bytes.
	data := make([]byte, tradeAddExchangeItem2025Size)
	put16(data, 0, PacketZCAddExchangeItem2025)
	put32(data, 2, 13413) // itemId, e.g. a slotted dagger
	data[6] = 4           // weapon
	put32(data, 7, 1)     // amount
	data[11] = 1          // identified
	data[12] = 0          // damaged
	put32(data, 13, 4001) // card 0
	put32(data, 17, 4002)
	put16(data, 29, 8)    // option index
	put16(data, 31, 15)   // option value
	data[33] = 1          // option param
	put16(data, 54, 3)    // forge index
	put16(data, 56, 7)    // forge value
	put32(data, 69, 0x02) // location
	put16(data, 73, 123)  // look
	data[75] = 7          // refine
	data[76] = 3          // grade

	if got := packetLengths20250716Hercules[PacketZCAddExchangeItem2025]; got != tradeAddExchangeItem2025Size {
		t.Fatalf("20250716 length table 0x0B42 = %d, want %d", got, tradeAddExchangeItem2025Size)
	}

	item, ok, err := ParseTradeItem(Packet{ID: PacketZCAddExchangeItem2025, Data: data})
	if !ok || err != nil {
		t.Fatalf("ParseTradeItem 0x0B42 ok=%t err=%v", ok, err)
	}
	if item.ItemID != 13413 || item.Type != 4 || item.Amount != 1 || !item.Identified || item.Damaged {
		t.Fatalf("ParseTradeItem 0x0B42 basic = %+v", item)
	}
	if item.Cards[0] != 4001 || item.Cards[1] != 4002 || item.Cards[2] != 0 {
		t.Fatalf("ParseTradeItem 0x0B42 cards = %v", item.Cards)
	}
	if item.Options[0] != (ItemOption{Index: 8, Value: 15, Param: 1}) || item.Options[1].Index != 0 {
		t.Fatalf("ParseTradeItem 0x0B42 options = %v", item.Options)
	}
	if item.ForgeOptions[0] != (ItemOption{Index: 3, Value: 7}) || item.ForgeOptions[1].Index != 0 {
		t.Fatalf("ParseTradeItem 0x0B42 forge = %v", item.ForgeOptions)
	}
	if item.Location != 0x02 || item.Look != 123 || item.Refine != 7 || item.Grade != 3 {
		t.Fatalf("ParseTradeItem 0x0B42 loc/look/refine/grade = %+v", item)
	}

	if _, _, err := ParseTradeItem(Packet{ID: PacketZCAddExchangeItem2025, Data: data[:76]}); err == nil {
		t.Fatal("ParseTradeItem 0x0B42 accepted a short packet")
	}

	zeny := make([]byte, tradeAddExchangeItem2025Size)
	put16(zeny, 0, PacketZCAddExchangeItem2025)
	put32(zeny, 7, 25000)
	parsed, ok, err := ParseTradeItem(Packet{ID: PacketZCAddExchangeItem2025, Data: zeny})
	if !ok || err != nil || parsed.ItemID != 0 || parsed.Amount != 25000 {
		t.Fatalf("ParseTradeItem 0x0B42 zeny = %+v ok=%t err=%v", parsed, ok, err)
	}
}
