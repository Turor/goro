package network

import (
	"encoding/binary"
	"fmt"
)

// Styling Shop packets, laid out from Hercules packets_struct.h at
// PACKETVER 20250716. That version registers CZ_REQ_STYLE_CHANGE2 (0x0afc,
// PACKET_CZ_REQ_STYLE_CHANGE2) instead of the older 0x0a46, and answers with
// ZC_STYLE_CHANGE_RES (0x0a47). The window itself opens through ZC_UI_OPEN
// with UIType 1 and closes with CZ_CLOSE_UI_STYLINGSHOP (0x0a48).
const (
	PacketCZReqStyleChange  uint16 = 0x0a46
	PacketCZReqStyleChange2 uint16 = 0x0afc
	PacketZCStyleChangeRes  uint16 = 0x0a47

	styleChangeLen  = 14
	styleChange2Len = 16
	styleChangeRes  = 3

	// StyleChangeSuccess and StyleChangeFailure are enum stylist_shop.
	StyleChangeSuccess int8 = 0
	StyleChangeFailure int8 = 1
)

// StyleChangeRequest holds one-based indexes into the server stylist_db list
// of each look type, in StylingShopInfo order. Zero leaves that look alone.
type StyleChangeRequest struct {
	HeadPalette     int16
	HeadStyle       int16
	BodyPalette     int16
	TopAccessory    int16
	MidAccessory    int16
	BottomAccessory int16
	BodyStyle       int16
}

// Empty reports whether the request changes nothing.
func (r StyleChangeRequest) Empty() bool {
	return r == StyleChangeRequest{}
}

// BuildStyleChange2Packet builds PACKET_CZ_REQ_STYLE_CHANGE2 (0x0afc):
// PacketType, HeadPalette, HeadStyle, BodyPalette, TopAccessory,
// MidAccessory, BottomAccessory, BodyStyle, all int16.
func BuildStyleChange2Packet(r StyleChangeRequest) []byte {
	data := make([]byte, styleChange2Len)
	binary.LittleEndian.PutUint16(data[0:2], PacketCZReqStyleChange2)
	putStyleFields(data, r)
	binary.LittleEndian.PutUint16(data[14:16], uint16(r.BodyStyle))
	return data
}

// BuildStyleChangePacket builds the older PACKET_CZ_REQ_STYLE_CHANGE (0x0a46)
// without BodyStyle. Hercules still registers it; GoRO sends 0x0afc.
func BuildStyleChangePacket(r StyleChangeRequest) []byte {
	data := make([]byte, styleChangeLen)
	binary.LittleEndian.PutUint16(data[0:2], PacketCZReqStyleChange)
	putStyleFields(data, r)
	return data
}

func putStyleFields(data []byte, r StyleChangeRequest) {
	binary.LittleEndian.PutUint16(data[2:4], uint16(r.HeadPalette))
	binary.LittleEndian.PutUint16(data[4:6], uint16(r.HeadStyle))
	binary.LittleEndian.PutUint16(data[6:8], uint16(r.BodyPalette))
	binary.LittleEndian.PutUint16(data[8:10], uint16(r.TopAccessory))
	binary.LittleEndian.PutUint16(data[10:12], uint16(r.MidAccessory))
	binary.LittleEndian.PutUint16(data[12:14], uint16(r.BottomAccessory))
}

// ParseStyleChangeRes reads PACKET_ZC_STYLE_CHANGE_RES (0x0a47):
// PacketType int16, flag int8.
func ParseStyleChangeRes(p Packet) (int8, bool, error) {
	if p.ID != PacketZCStyleChangeRes {
		return 0, false, nil
	}
	if len(p.Data) < styleChangeRes {
		return 0, false, fmt.Errorf("ZC_STYLE_CHANGE_RES: invalid length %d", len(p.Data))
	}
	return int8(p.Data[2]), true, nil
}

func (c *Client) SendStyleChange(r StyleChangeRequest) error {
	return c.Send(BuildStyleChange2Packet(r))
}
