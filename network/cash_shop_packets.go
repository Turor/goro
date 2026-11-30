package network

import (
	"encoding/binary"
	"fmt"
)

// Cash shop packets for Hercules PACKETVER 20250716 (main): clif.c
// clif_parse_cashShopOpen2 / clif_cashShopOpen, clif_parse_cashShopSchedule
// / clif_cashShopSchedule, clif_parse_cashShopBuy / clif_cashShopBuyAck and
// clif_parse_cashShopClose. ENABLE_CASHSHOP_PREVIEW_PATCH is off in the
// server's config/core.h, so a schedule item is itemId.L price.L.
const (
	PacketCZCashShopOpen1    uint16 = 0x0844
	PacketCZCashShopBuy      uint16 = 0x0848
	PacketZCCashShopBuyAck   uint16 = 0x0849
	PacketCZCashShopClose    uint16 = 0x084A
	PacketCZCashShopSchedule uint16 = 0x08C9
	PacketZCCashShopSchedule uint16 = 0x08CA
	PacketCZCashShopOpen2    uint16 = 0x0B6D
	PacketZCCashShopOpen     uint16 = 0x0B6E

	// CASHSHOP_TAB_MAX in clif.h.
	CashShopTabs = 8

	cashShopScheduleHeader = 8  // type len count.W tab.W
	cashShopScheduleItem   = 8  // itemId.L price.L
	cashShopBuyHeader      = 10 // type len count.W kafraPay.L
	cashShopBuyItem        = 10 // itemId.L amount.L tab.W
)

// CashShopTabNames follows enum CASHSHOP_TAB_* (clif.h).
var CashShopTabNames = [CashShopTabs]string{"New", "Popular", "Limited", "Rental", "Permanent", "Buffs", "Recovery", "Etc"}

// CASH_SHOP_BUY_RESULT (clif.h).
const (
	CashShopBuySuccess       uint16 = 0x0
	CashShopBuyShortCash     uint16 = 0x2
	CashShopBuyUnknownItem   uint16 = 0x3
	CashShopBuyWeight        uint16 = 0x4
	CashShopBuyItemCount     uint16 = 0x5
	CashShopBuyRuneOvercount uint16 = 0x9
	CashShopBuyEachOvercount uint16 = 0xa
	CashShopBuyUnknown       uint16 = 0xb
	CashShopBuyBusy          uint16 = 0xc
)

type CashShopOpen struct {
	CashPoints  uint32
	KafraPoints uint32
	Tab         uint32
}

type CashShopItem struct {
	ItemID uint32
	Price  uint32
}

type CashShopSchedule struct {
	Tab   uint16
	Items []CashShopItem
}

type CashShopBuyAck struct {
	ItemID      uint32
	Result      uint16
	CashPoints  uint32
	KafraPoints uint32
}

type CashShopBuyItem struct {
	ItemID uint32
	Amount uint32
	Tab    uint16
}

func ParseCashShopOpen(packet Packet) (CashShopOpen, bool, error) {
	if packet.ID != PacketZCCashShopOpen {
		return CashShopOpen{}, false, nil
	}
	d := packet.Data
	if len(d) < 14 {
		return CashShopOpen{}, false, fmt.Errorf("ZC_SE_CASHSHOP_OPEN too short: %d", len(d))
	}
	return CashShopOpen{
		CashPoints:  binary.LittleEndian.Uint32(d[2:6]),
		KafraPoints: binary.LittleEndian.Uint32(d[6:10]),
		Tab:         binary.LittleEndian.Uint32(d[10:14]),
	}, true, nil
}

// ParseCashShopSchedule reads one ZC_ACK_SCHEDULER_CASHITEM (one per
// non-empty tab).
func ParseCashShopSchedule(packet Packet) (CashShopSchedule, bool, error) {
	if packet.ID != PacketZCCashShopSchedule {
		return CashShopSchedule{}, false, nil
	}
	d := packet.Data
	if len(d) < cashShopScheduleHeader {
		return CashShopSchedule{}, false, fmt.Errorf("ZC_ACK_SCHEDULER_CASHITEM too short: %d", len(d))
	}
	if n := int(binary.LittleEndian.Uint16(d[2:4])); n != len(d) {
		return CashShopSchedule{}, false, fmt.Errorf("ZC_ACK_SCHEDULER_CASHITEM length %d, have %d", n, len(d))
	}
	count := int(binary.LittleEndian.Uint16(d[4:6]))
	if cashShopScheduleHeader+count*cashShopScheduleItem != len(d) {
		return CashShopSchedule{}, false, fmt.Errorf("ZC_ACK_SCHEDULER_CASHITEM count %d does not fit %d bytes", count, len(d))
	}
	s := CashShopSchedule{Tab: binary.LittleEndian.Uint16(d[6:8])}
	for i := 0; i < count; i++ {
		off := cashShopScheduleHeader + i*cashShopScheduleItem
		s.Items = append(s.Items, CashShopItem{
			ItemID: binary.LittleEndian.Uint32(d[off : off+4]),
			Price:  binary.LittleEndian.Uint32(d[off+4 : off+8]),
		})
	}
	return s, true, nil
}

func ParseCashShopBuyAck(packet Packet) (CashShopBuyAck, bool, error) {
	if packet.ID != PacketZCCashShopBuyAck {
		return CashShopBuyAck{}, false, nil
	}
	d := packet.Data
	if len(d) < 16 {
		return CashShopBuyAck{}, false, fmt.Errorf("ZC_SE_PC_BUY_CASHITEM_RESULT too short: %d", len(d))
	}
	return CashShopBuyAck{
		ItemID:      binary.LittleEndian.Uint32(d[2:6]),
		Result:      binary.LittleEndian.Uint16(d[6:8]),
		CashPoints:  binary.LittleEndian.Uint32(d[8:12]),
		KafraPoints: binary.LittleEndian.Uint32(d[12:16]),
	}, true, nil
}

// BuildCashShopOpenPacket builds CZ_SE_CASHSHOP_OPEN2 (0x0B6D, tab.L).
func BuildCashShopOpenPacket(tab uint32) []byte {
	p := make([]byte, 6)
	binary.LittleEndian.PutUint16(p[0:2], PacketCZCashShopOpen2)
	binary.LittleEndian.PutUint32(p[2:6], tab)
	return p
}

func BuildCashShopSchedulePacket() []byte {
	p := make([]byte, 2)
	binary.LittleEndian.PutUint16(p, PacketCZCashShopSchedule)
	return p
}

func BuildCashShopClosePacket() []byte {
	p := make([]byte, 2)
	binary.LittleEndian.PutUint16(p, PacketCZCashShopClose)
	return p
}

// BuildCashShopBuyPacket builds 0x0848: len, count.W, kafraPay.L, then
// {itemId.L amount.L tab.W}. The server rejects the packet unless count
// matches the item rows.
func BuildCashShopBuyPacket(kafraPay uint32, items []CashShopBuyItem) []byte {
	size := cashShopBuyHeader + len(items)*cashShopBuyItem
	p := make([]byte, size)
	binary.LittleEndian.PutUint16(p[0:2], PacketCZCashShopBuy)
	binary.LittleEndian.PutUint16(p[2:4], uint16(size))
	binary.LittleEndian.PutUint16(p[4:6], uint16(len(items)))
	binary.LittleEndian.PutUint32(p[6:10], kafraPay)
	for i, it := range items {
		off := cashShopBuyHeader + i*cashShopBuyItem
		binary.LittleEndian.PutUint32(p[off:off+4], it.ItemID)
		binary.LittleEndian.PutUint32(p[off+4:off+8], it.Amount)
		binary.LittleEndian.PutUint16(p[off+8:off+10], it.Tab)
	}
	return p
}

func (c *Client) SendCashShopOpen(tab uint32) error { return c.Send(BuildCashShopOpenPacket(tab)) }

func (c *Client) SendCashShopSchedule() error { return c.Send(BuildCashShopSchedulePacket()) }

func (c *Client) SendCashShopClose() error { return c.Send(BuildCashShopClosePacket()) }

func (c *Client) SendCashShopBuy(kafraPay uint32, items []CashShopBuyItem) error {
	return c.Send(BuildCashShopBuyPacket(kafraPay, items))
}
