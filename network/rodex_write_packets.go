package network

import (
	"encoding/binary"
	"fmt"
)

// RoDEX write-mail, attachment and paging packets at PACKETVER 20250716
// (main), from Hercules packets_struct.h and clif.c.
const (
	PacketZCRodexNextPage     uint16 = 0x09f0 // rodexnextpage: ZC_MAIL_LIST layout
	PacketCZRodexOpenWrite    uint16 = 0x0a08 // CZ_REQ_OPEN_WRITE_MAIL
	PacketZCRodexOpenWrite    uint16 = 0x0a12 // ZC_ACK_OPEN_WRITE_MAIL
	PacketCZRodexCancelWrite  uint16 = 0x0a03 // CZ_REQ_CANCEL_WRITE_MAIL
	PacketZCRodexRemoveItemAk uint16 = 0x0a07 // ZC_ACK_REMOVE_ITEM_MAIL

	// RodexMaxItems is RODEX_MAX_ITEM (mmo.h).
	RodexMaxItems = 5
	// RodexAttachItemCost is ATTACHITEM_COST (rodex.c), charged per attached item.
	RodexAttachItemCost = 2500

	rodexOpenWriteLen    = 26 // type + receiveName[24]
	rodexOpenWriteAckLen = 27 // type + receiveName[24] + result
	rodexRemoveAckLen    = 9  // type + result + index + cnt + weight
	rodexAddAckLen       = 64 // ZC_ACK_ADD_ITEM_RODEX with grade
	rodexAddAckWeightOff = 55
	rodexNextPageLen     = 11 // type + opentype + Lower_MailID
	rodexCheckNameLen    = 34 // type + CharId + Class + BaseLevel + Name[24]
)

// RodexOpenWriteAck is ZC_ACK_OPEN_WRITE_MAIL. Result 1 means the server
// opened a write session (rodex enabled and no NPC dialog running).
type RodexOpenWriteAck struct {
	Receiver string
	Result   uint8
}

// RodexRemoveAck is ZC_ACK_REMOVE_ITEM_MAIL. Result 1 is success; Count is
// the amount taken back out of the mail and Weight the mail weight / 10.
type RodexRemoveAck struct {
	Result uint8
	Index  uint16
	Count  uint16
	Weight int16
}

// RodexCheckName is ZC_CHECKNAME. CharID 0 means no such character.
type RodexCheckName struct {
	CharID    int32
	Class     int16
	BaseLevel int16
	Name      string
}

// RodexMailFee is the zeny Hercules takes on send: the zeny itself, the
// per-item attach cost and a 2% fee on the zeny (rodex_send_mail).
func RodexMailFee(zeny int64, items int) int64 {
	return zeny + int64(items)*RodexAttachItemCost + (2*zeny)/100
}

func ParseRodexOpenWriteAck(p Packet) (RodexOpenWriteAck, bool, error) {
	if p.ID != PacketZCRodexOpenWrite {
		return RodexOpenWriteAck{}, false, nil
	}
	if len(p.Data) != rodexOpenWriteAckLen {
		return RodexOpenWriteAck{}, true, fmt.Errorf("ZC_ACK_OPEN_WRITE_MAIL: invalid length %d", len(p.Data))
	}
	return RodexOpenWriteAck{Receiver: decodeROFixedString(p.Data[2:26]), Result: p.Data[26]}, true, nil
}

func ParseRodexRemoveAck(p Packet) (RodexRemoveAck, bool, error) {
	if p.ID != PacketZCRodexRemoveItemAk {
		return RodexRemoveAck{}, false, nil
	}
	if len(p.Data) != rodexRemoveAckLen {
		return RodexRemoveAck{}, true, fmt.Errorf("ZC_ACK_REMOVE_ITEM_MAIL: invalid length %d", len(p.Data))
	}
	return RodexRemoveAck{
		Result: p.Data[2],
		Index:  binary.LittleEndian.Uint16(p.Data[3:5]),
		Count:  binary.LittleEndian.Uint16(p.Data[5:7]),
		Weight: int16(binary.LittleEndian.Uint16(p.Data[7:9])),
	}, true, nil
}

func ParseRodexCheckName(p Packet) (RodexCheckName, bool, error) {
	if p.ID != PacketZCCheckName {
		return RodexCheckName{}, false, nil
	}
	if len(p.Data) != rodexCheckNameLen {
		return RodexCheckName{}, true, fmt.Errorf("ZC_CHECKNAME: invalid length %d", len(p.Data))
	}
	return RodexCheckName{
		CharID:    int32(binary.LittleEndian.Uint32(p.Data[2:6])),
		Class:     int16(binary.LittleEndian.Uint16(p.Data[6:8])),
		BaseLevel: int16(binary.LittleEndian.Uint16(p.Data[8:10])),
		Name:      decodeROFixedString(p.Data[10:34]),
	}, true, nil
}

func BuildRodexOpenWritePacket(receiver string) []byte {
	data := make([]byte, rodexOpenWriteLen)
	binary.LittleEndian.PutUint16(data[0:2], PacketCZRodexOpenWrite)
	copy(data[2:2+rodexNameLen-1], receiver)
	return data
}

func BuildRodexCancelWritePacket() []byte { return BuildEmptyPacket(PacketCZRodexCancelWrite) }

// BuildRodexRemoveItemPacket is CZ_REQ_REMOVE_ITEM_MAIL. index is the wire
// inventory index (Hercules subtracts 2).
func BuildRodexRemoveItemPacket(index, count uint16) []byte {
	data := make([]byte, 6)
	binary.LittleEndian.PutUint16(data[0:2], PacketCZRodexRemoveItem)
	binary.LittleEndian.PutUint16(data[2:4], index)
	binary.LittleEndian.PutUint16(data[4:6], count)
	return data
}

// BuildRodexNextPagePacket is CZ_REQ_NEXT_MAIL_LIST: the server answers
// with the page below lowerMailID as 0x09F0.
func BuildRodexNextPagePacket(openType uint8, lowerMailID int64) []byte {
	data := make([]byte, rodexNextPageLen)
	binary.LittleEndian.PutUint16(data[0:2], PacketCZRodexNext)
	data[2] = openType
	binary.LittleEndian.PutUint64(data[3:11], uint64(lowerMailID))
	return data
}

func (c *Client) SendRodexOpenWrite(receiver string) error {
	return c.Send(BuildRodexOpenWritePacket(receiver))
}
func (c *Client) SendRodexCancelWrite() error { return c.Send(BuildRodexCancelWritePacket()) }
func (c *Client) SendRodexRemoveItem(index, count uint16) error {
	return c.Send(BuildRodexRemoveItemPacket(index, count))
}
func (c *Client) SendRodexNextPage(openType uint8, lowerMailID int64) error {
	return c.Send(BuildRodexNextPagePacket(openType, lowerMailID))
}
