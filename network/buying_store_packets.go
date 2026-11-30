package network

import (
	"encoding/binary"
	"fmt"
)

// Buying store packets for Hercules PACKETVER 20250716 (main branch, 32-bit
// item ids). Layouts follow packets_struct.h and clif.c in the server tree:
// PACKET_CZ_REQ_OPEN_BUYING_STORE, PACKET_ZC_MYITEMLIST_BUYING_STORE,
// PACKET_ZC_ACK_ITEMLIST_BUYING_STORE, PACKET_CZ_REQ_TRADE_BUYING_STORE,
// PACKET_ZC_BUYING_STORE_ENTRY, PACKET_ZC_UPDATE_ITEM_FROM_BUYING_STORE and
// PACKET_ZC_FAILED_TRADE_BUYING_STORE_TO_SELLER, plus the fixed packets
// clif_buyingstore_open (0x0810), _open_failed (0x0812), _trade_failed_buyer
// (0x081A) and _delete_item (0x081C).
const (
	PacketZCOpenBuyingStore             uint16 = 0x0810
	PacketCZReqOpenBuyingStore          uint16 = 0x0811
	PacketZCFailedOpenBuyingStore       uint16 = 0x0812
	PacketZCMyItemListBuyingStore       uint16 = 0x0813
	PacketZCBuyingStoreEntry            uint16 = 0x0814
	PacketCZReqCloseBuyingStore         uint16 = 0x0815
	PacketZCDisappearBuyingStoreEntry   uint16 = 0x0816
	PacketCZReqClickToBuyingStore       uint16 = 0x0817
	PacketZCAckItemListBuyingStore      uint16 = 0x0818
	PacketCZReqTradeBuyingStore         uint16 = 0x0819
	PacketZCFailedTradeBuyingStoreBuyer uint16 = 0x081A
	PacketZCItemDeleteBuyingStore       uint16 = 0x081C
	PacketZCFailedTradeBuyingStoreSell  uint16 = 0x0824
	PacketZCUpdateItemFromBuyingStore   uint16 = 0x09E6

	// MAX_BUYINGSTORE_SLOTS in buyingstore.h.
	BuyingStoreMaxSlots = 5

	buyingStoreNameSize      = 80 // MESSAGE_SIZE
	buyingStoreOpenHeader    = 89 // type len zenyLimit.L result.B name[80]
	buyingStoreOpenItem      = 10 // itemId.L amount.W price.L
	buyingStoreMyListHeader  = 12 // type len AID.L zenyLimit.L
	buyingStoreAckListHeader = 16 // type len AID.L storeId.L zenyLimit.L
	buyingStoreListItem      = 11 // price.L amount.W type.B itemId.L
	buyingStoreTradeHeader   = 12 // type len AID.L storeId.L
	buyingStoreTradeItem     = 8  // index.W itemId.L amount.W
)

// BuyingStoreItem is one row of a buying store list (own or another
// player's): the buyer pays Price each for up to Amount of ItemID.
type BuyingStoreItem struct {
	ItemID uint32
	Amount uint16
	Price  uint32
	Type   uint8
}

// BuyingStoreList is ZC_MYITEMLIST_BUYING_STORE (Own) or
// ZC_ACK_ITEMLIST_BUYING_STORE (another player's store).
type BuyingStoreList struct {
	Own       bool
	OwnerAID  uint32
	StoreID   uint32
	ZenyLimit uint32
	Items     []BuyingStoreItem
}

type BuyingStoreOpenFailed struct {
	Result uint16
	Weight uint32
}

type BuyingStoreUpdate struct {
	ItemID     uint32
	Amount     uint16
	Zeny       uint32
	ZenyLimit  uint32
	CharID     uint32
	UpdateTime uint32
}

type BuyingStoreSold struct {
	Index  uint16 // wire inventory index (server index + 2)
	Amount uint16
	Price  uint32
}

type BuyingStoreSellFailed struct {
	Result uint16
	ItemID uint32
}

// BuyingStoreSellItem is one item offered to a buyer: the seller's wire
// inventory index, the item id and how many to sell.
type BuyingStoreSellItem struct {
	Index  uint16
	ItemID uint32
	Amount uint16
}

// ParseBuyingStoreSetup reads 0x0810: the server granted the setup window
// with the number of item slots.
func ParseBuyingStoreSetup(packet Packet) (uint8, bool, error) {
	if packet.ID != PacketZCOpenBuyingStore {
		return 0, false, nil
	}
	if len(packet.Data) < 3 {
		return 0, false, fmt.Errorf("ZC_OPEN_BUYING_STORE too short: %d", len(packet.Data))
	}
	return packet.Data[2], true, nil
}

func ParseBuyingStoreOpenFailed(packet Packet) (BuyingStoreOpenFailed, bool, error) {
	if packet.ID != PacketZCFailedOpenBuyingStore {
		return BuyingStoreOpenFailed{}, false, nil
	}
	if len(packet.Data) < 8 {
		return BuyingStoreOpenFailed{}, false, fmt.Errorf("ZC_FAILED_OPEN_BUYING_STORE_TO_BUYER too short: %d", len(packet.Data))
	}
	return BuyingStoreOpenFailed{
		Result: binary.LittleEndian.Uint16(packet.Data[2:4]),
		Weight: binary.LittleEndian.Uint32(packet.Data[4:8]),
	}, true, nil
}

// ParseBuyingStoreList reads 0x0813 (own store) and 0x0818 (another
// player's store).
func ParseBuyingStoreList(packet Packet) (BuyingStoreList, bool, error) {
	var head int
	switch packet.ID {
	case PacketZCMyItemListBuyingStore:
		head = buyingStoreMyListHeader
	case PacketZCAckItemListBuyingStore:
		head = buyingStoreAckListHeader
	default:
		return BuyingStoreList{}, false, nil
	}
	data := packet.Data
	if len(data) < head {
		return BuyingStoreList{}, false, fmt.Errorf("buying store list 0x%04X too short: %d", packet.ID, len(data))
	}
	if n := int(binary.LittleEndian.Uint16(data[2:4])); n != len(data) {
		return BuyingStoreList{}, false, fmt.Errorf("buying store list 0x%04X length %d, have %d", packet.ID, n, len(data))
	}
	if (len(data)-head)%buyingStoreListItem != 0 {
		return BuyingStoreList{}, false, fmt.Errorf("buying store list 0x%04X misaligned body %d", packet.ID, len(data)-head)
	}
	list := BuyingStoreList{OwnerAID: binary.LittleEndian.Uint32(data[4:8])}
	if packet.ID == PacketZCMyItemListBuyingStore {
		list.Own = true
		list.ZenyLimit = binary.LittleEndian.Uint32(data[8:12])
	} else {
		list.StoreID = binary.LittleEndian.Uint32(data[8:12])
		list.ZenyLimit = binary.LittleEndian.Uint32(data[12:16])
	}
	for off := head; off+buyingStoreListItem <= len(data); off += buyingStoreListItem {
		list.Items = append(list.Items, BuyingStoreItem{
			Price:  binary.LittleEndian.Uint32(data[off : off+4]),
			Amount: binary.LittleEndian.Uint16(data[off+4 : off+6]),
			Type:   data[off+6],
			ItemID: binary.LittleEndian.Uint32(data[off+7 : off+11]),
		})
	}
	return list, true, nil
}

// ParseBuyingStoreBoard reads ZC_BUYING_STORE_ENTRY (0x0814).
func ParseBuyingStoreBoard(packet Packet) (VendingBoard, bool, error) {
	if packet.ID != PacketZCBuyingStoreEntry {
		return VendingBoard{}, false, nil
	}
	if len(packet.Data) < 6+buyingStoreNameSize {
		return VendingBoard{}, false, fmt.Errorf("ZC_BUYING_STORE_ENTRY too short: %d", len(packet.Data))
	}
	return VendingBoard{
		OwnerAID: binary.LittleEndian.Uint32(packet.Data[2:6]),
		Name:     fixedPacketString(packet.Data[6 : 6+buyingStoreNameSize]),
	}, true, nil
}

// ParseBuyingStoreBoardDisappear reads ZC_DISAPPEAR_BUYING_STORE_ENTRY (0x0816).
func ParseBuyingStoreBoardDisappear(packet Packet) (VendingBoardDisappear, bool, error) {
	if packet.ID != PacketZCDisappearBuyingStoreEntry {
		return VendingBoardDisappear{}, false, nil
	}
	if len(packet.Data) < 6 {
		return VendingBoardDisappear{}, false, fmt.Errorf("ZC_DISAPPEAR_BUYING_STORE_ENTRY too short: %d", len(packet.Data))
	}
	return VendingBoardDisappear{OwnerAID: binary.LittleEndian.Uint32(packet.Data[2:6])}, true, nil
}

// ParseBuyingStoreClosed reads 0x081A: the buyer's store closed because the
// zeny limit (3) or every wanted item (4) was reached.
func ParseBuyingStoreClosed(packet Packet) (uint16, bool, error) {
	if packet.ID != PacketZCFailedTradeBuyingStoreBuyer {
		return 0, false, nil
	}
	if len(packet.Data) < 4 {
		return 0, false, fmt.Errorf("ZC_FAILED_TRADE_BUYING_STORE_TO_BUYER too short: %d", len(packet.Data))
	}
	return binary.LittleEndian.Uint16(packet.Data[2:4]), true, nil
}

// ParseBuyingStoreUpdate reads 0x09E6, sent to the buyer after each sale.
func ParseBuyingStoreUpdate(packet Packet) (BuyingStoreUpdate, bool, error) {
	if packet.ID != PacketZCUpdateItemFromBuyingStore {
		return BuyingStoreUpdate{}, false, nil
	}
	d := packet.Data
	if len(d) < 24 {
		return BuyingStoreUpdate{}, false, fmt.Errorf("ZC_UPDATE_ITEM_FROM_BUYING_STORE too short: %d", len(d))
	}
	return BuyingStoreUpdate{
		ItemID:     binary.LittleEndian.Uint32(d[2:6]),
		Amount:     binary.LittleEndian.Uint16(d[6:8]),
		Zeny:       binary.LittleEndian.Uint32(d[8:12]),
		ZenyLimit:  binary.LittleEndian.Uint32(d[12:16]),
		CharID:     binary.LittleEndian.Uint32(d[16:20]),
		UpdateTime: binary.LittleEndian.Uint32(d[20:24]),
	}, true, nil
}

// ParseBuyingStoreSold reads 0x081C, sent to the seller for each item sold.
func ParseBuyingStoreSold(packet Packet) (BuyingStoreSold, bool, error) {
	if packet.ID != PacketZCItemDeleteBuyingStore {
		return BuyingStoreSold{}, false, nil
	}
	d := packet.Data
	if len(d) < 10 {
		return BuyingStoreSold{}, false, fmt.Errorf("ZC_ITEM_DELETE_BUYING_STORE too short: %d", len(d))
	}
	return BuyingStoreSold{
		Index:  binary.LittleEndian.Uint16(d[2:4]),
		Amount: binary.LittleEndian.Uint16(d[4:6]),
		Price:  binary.LittleEndian.Uint32(d[6:10]),
	}, true, nil
}

// ParseBuyingStoreSellFailed reads 0x0824 for the seller.
func ParseBuyingStoreSellFailed(packet Packet) (BuyingStoreSellFailed, bool, error) {
	if packet.ID != PacketZCFailedTradeBuyingStoreSell {
		return BuyingStoreSellFailed{}, false, nil
	}
	d := packet.Data
	if len(d) < 8 {
		return BuyingStoreSellFailed{}, false, fmt.Errorf("ZC_FAILED_TRADE_BUYING_STORE_TO_SELLER too short: %d", len(d))
	}
	return BuyingStoreSellFailed{
		Result: binary.LittleEndian.Uint16(d[2:4]),
		ItemID: binary.LittleEndian.Uint32(d[4:8]),
	}, true, nil
}

// BuildBuyingStoreOpenPacket builds CZ_REQ_OPEN_BUYING_STORE. open=false
// cancels the setup the server granted with 0x0810.
func BuildBuyingStoreOpenPacket(zenyLimit uint32, open bool, name string, items []BuyingStoreItem) []byte {
	size := buyingStoreOpenHeader + len(items)*buyingStoreOpenItem
	p := make([]byte, size)
	binary.LittleEndian.PutUint16(p[0:2], PacketCZReqOpenBuyingStore)
	binary.LittleEndian.PutUint16(p[2:4], uint16(size))
	binary.LittleEndian.PutUint32(p[4:8], zenyLimit)
	if open {
		p[8] = 1
	}
	copy(p[9:9+buyingStoreNameSize], encodeROFixedString(name, buyingStoreNameSize))
	off := buyingStoreOpenHeader
	for _, it := range items {
		binary.LittleEndian.PutUint32(p[off:off+4], it.ItemID)
		binary.LittleEndian.PutUint16(p[off+4:off+6], it.Amount)
		binary.LittleEndian.PutUint32(p[off+6:off+10], it.Price)
		off += buyingStoreOpenItem
	}
	return p
}

func BuildBuyingStoreClosePacket() []byte {
	p := make([]byte, 2)
	binary.LittleEndian.PutUint16(p, PacketCZReqCloseBuyingStore)
	return p
}

func BuildBuyingStoreClickPacket(ownerAID uint32) []byte {
	p := make([]byte, 6)
	binary.LittleEndian.PutUint16(p[0:2], PacketCZReqClickToBuyingStore)
	binary.LittleEndian.PutUint32(p[2:6], ownerAID)
	return p
}

// BuildBuyingStoreTradePacket builds CZ_REQ_TRADE_BUYING_STORE. Index is
// the wire inventory index; Hercules subtracts 2.
func BuildBuyingStoreTradePacket(ownerAID, storeID uint32, items []BuyingStoreSellItem) []byte {
	size := buyingStoreTradeHeader + len(items)*buyingStoreTradeItem
	p := make([]byte, size)
	binary.LittleEndian.PutUint16(p[0:2], PacketCZReqTradeBuyingStore)
	binary.LittleEndian.PutUint16(p[2:4], uint16(size))
	binary.LittleEndian.PutUint32(p[4:8], ownerAID)
	binary.LittleEndian.PutUint32(p[8:12], storeID)
	off := buyingStoreTradeHeader
	for _, it := range items {
		binary.LittleEndian.PutUint16(p[off:off+2], it.Index)
		binary.LittleEndian.PutUint32(p[off+2:off+6], it.ItemID)
		binary.LittleEndian.PutUint16(p[off+6:off+8], it.Amount)
		off += buyingStoreTradeItem
	}
	return p
}

func (c *Client) SendBuyingStoreOpen(zenyLimit uint32, open bool, name string, items []BuyingStoreItem) error {
	return c.Send(BuildBuyingStoreOpenPacket(zenyLimit, open, name, items))
}

func (c *Client) SendBuyingStoreClose() error {
	return c.Send(BuildBuyingStoreClosePacket())
}

func (c *Client) SendBuyingStoreClick(ownerAID uint32) error {
	return c.Send(BuildBuyingStoreClickPacket(ownerAID))
}

func (c *Client) SendBuyingStoreTrade(ownerAID, storeID uint32, items []BuyingStoreSellItem) error {
	return c.Send(BuildBuyingStoreTradePacket(ownerAID, storeID, items))
}
