package network

import (
	"encoding/binary"
	"fmt"
)

const (
	PacketZCReformOpen  uint16 = 0x0b8f
	PacketCZReformClose uint16 = 0x0b90
	PacketCZReformItem  uint16 = 0x0b91
	PacketZCReformAck   uint16 = 0x0b92

	PacketZCLaphineOpen  uint16 = 0x0a4e
	PacketCZLaphineMake  uint16 = 0x0a4f
	PacketZCLaphineAck   uint16 = 0x0a50
	PacketCZLaphineClose uint16 = 0x0a70

	PacketZCLaphineUpgOpen  uint16 = 0x0ab4
	PacketCZLaphineUpgClose uint16 = 0x0ab5
	PacketCZLaphineUpgMake  uint16 = 0x0ab6
	PacketZCLaphineUpgAck   uint16 = 0x0ab7

	PacketCZStylingClose uint16 = 0x0a48
	UITypeStyling        uint8  = 1

	PacketZCEdenList   uint16 = 0x0efb
	PacketZCEdenResult uint16 = 0x0efc
	PacketZCEdenShop   uint16 = 0x0efd
	PacketCZEdenReq    uint16 = 0x0ef3
	PacketZCMvpMinimap uint16 = 0x0ef5

	EdenActList     uint16 = 0
	EdenActAccept   uint16 = 1
	EdenActComplete uint16 = 2
	EdenActAbandon  uint16 = 3
	EdenActBuy      uint16 = 4

	EdenStateAvailable uint8 = 0
	EdenStateActive    uint8 = 1
	EdenStateTurnin    uint8 = 2
	EdenStateCooldown  uint8 = 3

	EdenCatSupply  uint8 = 0
	EdenCatGear    uint8 = 1
	EdenCatUpgrade uint8 = 2

	EdenOK           int16 = 0
	EdenErr          int16 = 1
	EdenErrLevel     int16 = 2
	EdenErrBusy      int16 = 3
	EdenErrNotActive int16 = 4
	EdenErrNotDone   int16 = 5
	EdenErrItems     int16 = 6
	EdenErrCooldown  int16 = 7
	EdenErrWeight    int16 = 8
	EdenErrMerit     int16 = 9

	edenQuestSize = 203
	edenShopSize  = 18
	edenNameLen   = 48
	edenHintLen   = 96
	edenMapLen    = 16
	edenListHead  = 12
	edenShopHead  = 10
)

type ReformOpen struct {
	ItemID int32
}

type ReformAck struct {
	Index  uint16
	Result int8
}

type LaphineOpen struct {
	ItemID  uint32
	Upgrade bool
}

type EdenQuest struct {
	QuestID          uint32
	State            uint8
	MinLv            uint16
	MaxLv            uint16
	MobID            uint32
	HuntCount        uint16
	HuntMax          uint16
	ItemID           uint32
	ItemHave         uint16
	ItemNeed         uint16
	BaseExp          int32
	JobExp           int32
	RewardItem       uint32
	RewardItemAmount uint16
	Merit            int16
	Map              string
	SpawnCount       uint16
	Name             string
	Hint             string
}

type EdenList struct {
	Level  int16
	Merit  int32
	Quests []EdenQuest
}

type EdenShopItem struct {
	Slot       uint16
	Cat        uint8
	MinLv      uint8
	ItemID     uint32
	Amount     uint16
	PriceMerit int32
	PriceZeny  int32
}

type EdenShop struct {
	Merit int32
	Items []EdenShopItem
}

type EdenResult struct {
	Result  int16
	QuestID uint32
}

func ParseReformOpen(p Packet) (ReformOpen, bool, error) {
	if p.ID != PacketZCReformOpen {
		return ReformOpen{}, false, nil
	}
	if len(p.Data) < 6 {
		return ReformOpen{}, false, fmt.Errorf("ZC_OPEN_REFORM_UI: invalid length %d", len(p.Data))
	}
	return ReformOpen{ItemID: int32(binary.LittleEndian.Uint32(p.Data[2:6]))}, true, nil
}

func ParseReformAck(p Packet) (ReformAck, bool, error) {
	if p.ID != PacketZCReformAck {
		return ReformAck{}, false, nil
	}
	if len(p.Data) < 5 {
		return ReformAck{}, false, fmt.Errorf("ZC_ITEM_REFORM_ACK: invalid length %d", len(p.Data))
	}
	return ReformAck{
		Index:  binary.LittleEndian.Uint16(p.Data[2:4]),
		Result: int8(p.Data[4]),
	}, true, nil
}

func ParseLaphineOpen(p Packet) (LaphineOpen, bool, error) {
	upgrade := p.ID == PacketZCLaphineUpgOpen
	if p.ID != PacketZCLaphineOpen && !upgrade {
		return LaphineOpen{}, false, nil
	}
	if len(p.Data) < 6 {
		return LaphineOpen{}, false, fmt.Errorf("laphine open: invalid length %d", len(p.Data))
	}
	return LaphineOpen{ItemID: binary.LittleEndian.Uint32(p.Data[2:6]), Upgrade: upgrade}, true, nil
}

func ParseLaphineAck(p Packet) (int16, bool, error) {
	if p.ID != PacketZCLaphineAck && p.ID != PacketZCLaphineUpgAck {
		return 0, false, nil
	}
	if len(p.Data) < 4 {
		return 0, false, fmt.Errorf("laphine ack: invalid length %d", len(p.Data))
	}
	return int16(binary.LittleEndian.Uint16(p.Data[2:4])), true, nil
}

func ParseEdenList(p Packet) (EdenList, bool, error) {
	if p.ID != PacketZCEdenList {
		return EdenList{}, false, nil
	}
	if len(p.Data) < edenListHead {
		return EdenList{}, false, fmt.Errorf("ZC_TURORAN_EDEN_LIST: invalid length %d", len(p.Data))
	}
	list := EdenList{
		Level: int16(binary.LittleEndian.Uint16(p.Data[4:6])),
		Merit: int32(binary.LittleEndian.Uint32(p.Data[8:12])),
	}
	count := int(p.Data[6])
	body := p.Data[edenListHead:]
	for i := 0; i < count && (i+1)*edenQuestSize <= len(body); i++ {
		e := body[i*edenQuestSize : (i+1)*edenQuestSize]
		list.Quests = append(list.Quests, EdenQuest{
			QuestID:          binary.LittleEndian.Uint32(e[0:4]),
			State:            e[4],
			MinLv:            binary.LittleEndian.Uint16(e[5:7]),
			MaxLv:            binary.LittleEndian.Uint16(e[7:9]),
			MobID:            binary.LittleEndian.Uint32(e[9:13]),
			HuntCount:        binary.LittleEndian.Uint16(e[13:15]),
			HuntMax:          binary.LittleEndian.Uint16(e[15:17]),
			ItemID:           binary.LittleEndian.Uint32(e[17:21]),
			ItemHave:         binary.LittleEndian.Uint16(e[21:23]),
			ItemNeed:         binary.LittleEndian.Uint16(e[23:25]),
			BaseExp:          int32(binary.LittleEndian.Uint32(e[25:29])),
			JobExp:           int32(binary.LittleEndian.Uint32(e[29:33])),
			RewardItem:       binary.LittleEndian.Uint32(e[33:37]),
			RewardItemAmount: binary.LittleEndian.Uint16(e[37:39]),
			Merit:            int16(binary.LittleEndian.Uint16(e[39:41])),
			Map:              decodeROFixedString(e[41:57]),
			SpawnCount:       binary.LittleEndian.Uint16(e[57:59]),
			Name:             decodeROFixedString(e[59:107]),
			Hint:             decodeROFixedString(e[107:203]),
		})
	}
	return list, true, nil
}

func ParseEdenShop(p Packet) (EdenShop, bool, error) {
	if p.ID != PacketZCEdenShop {
		return EdenShop{}, false, nil
	}
	if len(p.Data) < 8 {
		return EdenShop{}, false, fmt.Errorf("ZC_TURORAN_EDEN_SHOP: invalid length %d", len(p.Data))
	}
	shop := EdenShop{Merit: int32(binary.LittleEndian.Uint32(p.Data[4:8]))}
	if len(p.Data) < edenShopHead {
		return shop, true, nil
	}
	count := int(binary.LittleEndian.Uint16(p.Data[8:10]))
	body := p.Data[edenShopHead:]
	for i := 0; i < count && (i+1)*edenShopSize <= len(body); i++ {
		e := body[i*edenShopSize : (i+1)*edenShopSize]
		shop.Items = append(shop.Items, EdenShopItem{
			Slot:       binary.LittleEndian.Uint16(e[0:2]),
			Cat:        e[2],
			MinLv:      e[3],
			ItemID:     binary.LittleEndian.Uint32(e[4:8]),
			Amount:     binary.LittleEndian.Uint16(e[8:10]),
			PriceMerit: int32(binary.LittleEndian.Uint32(e[10:14])),
			PriceZeny:  int32(binary.LittleEndian.Uint32(e[14:18])),
		})
	}
	return shop, true, nil
}

func ParseEdenResult(p Packet) (EdenResult, bool, error) {
	if p.ID != PacketZCEdenResult {
		return EdenResult{}, false, nil
	}
	if len(p.Data) < 8 {
		return EdenResult{}, false, fmt.Errorf("ZC_TURORAN_EDEN_RESULT: invalid length %d", len(p.Data))
	}
	return EdenResult{
		Result:  int16(binary.LittleEndian.Uint16(p.Data[2:4])),
		QuestID: binary.LittleEndian.Uint32(p.Data[4:8]),
	}, true, nil
}

func putROFixedString(dst []byte, s string) {
	copy(dst, s)
}

func BuildEdenListPacket(list EdenList) []byte {
	data := make([]byte, edenListHead+len(list.Quests)*edenQuestSize)
	binary.LittleEndian.PutUint16(data[0:2], PacketZCEdenList)
	binary.LittleEndian.PutUint16(data[2:4], uint16(len(data)))
	binary.LittleEndian.PutUint16(data[4:6], uint16(list.Level))
	data[6] = byte(len(list.Quests))
	binary.LittleEndian.PutUint32(data[8:12], uint32(list.Merit))
	for i, q := range list.Quests {
		e := data[edenListHead+i*edenQuestSize : edenListHead+(i+1)*edenQuestSize]
		binary.LittleEndian.PutUint32(e[0:4], q.QuestID)
		e[4] = q.State
		binary.LittleEndian.PutUint16(e[5:7], q.MinLv)
		binary.LittleEndian.PutUint16(e[7:9], q.MaxLv)
		binary.LittleEndian.PutUint32(e[9:13], q.MobID)
		binary.LittleEndian.PutUint16(e[13:15], q.HuntCount)
		binary.LittleEndian.PutUint16(e[15:17], q.HuntMax)
		binary.LittleEndian.PutUint32(e[17:21], q.ItemID)
		binary.LittleEndian.PutUint16(e[21:23], q.ItemHave)
		binary.LittleEndian.PutUint16(e[23:25], q.ItemNeed)
		binary.LittleEndian.PutUint32(e[25:29], uint32(q.BaseExp))
		binary.LittleEndian.PutUint32(e[29:33], uint32(q.JobExp))
		binary.LittleEndian.PutUint32(e[33:37], q.RewardItem)
		binary.LittleEndian.PutUint16(e[37:39], q.RewardItemAmount)
		binary.LittleEndian.PutUint16(e[39:41], uint16(q.Merit))
		putROFixedString(e[41:57], q.Map)
		binary.LittleEndian.PutUint16(e[57:59], q.SpawnCount)
		putROFixedString(e[59:107], q.Name)
		putROFixedString(e[107:203], q.Hint)
	}
	return data
}

func BuildEdenShopPacket(shop EdenShop) []byte {
	data := make([]byte, edenShopHead+len(shop.Items)*edenShopSize)
	binary.LittleEndian.PutUint16(data[0:2], PacketZCEdenShop)
	binary.LittleEndian.PutUint16(data[2:4], uint16(len(data)))
	binary.LittleEndian.PutUint32(data[4:8], uint32(shop.Merit))
	binary.LittleEndian.PutUint16(data[8:10], uint16(len(shop.Items)))
	for i, it := range shop.Items {
		e := data[edenShopHead+i*edenShopSize : edenShopHead+(i+1)*edenShopSize]
		binary.LittleEndian.PutUint16(e[0:2], it.Slot)
		e[2] = it.Cat
		e[3] = it.MinLv
		binary.LittleEndian.PutUint32(e[4:8], it.ItemID)
		binary.LittleEndian.PutUint16(e[8:10], it.Amount)
		binary.LittleEndian.PutUint32(e[10:14], uint32(it.PriceMerit))
		binary.LittleEndian.PutUint32(e[14:18], uint32(it.PriceZeny))
	}
	return data
}

func BuildEdenResultPacket(res EdenResult) []byte {
	data := make([]byte, 8)
	binary.LittleEndian.PutUint16(data[0:2], PacketZCEdenResult)
	binary.LittleEndian.PutUint16(data[2:4], uint16(res.Result))
	binary.LittleEndian.PutUint32(data[4:8], res.QuestID)
	return data
}

func EdenResultMessage(code int16) string {
	switch code {
	case EdenOK:
		return ""
	case EdenErrLevel:
		return "That is not available at your base level."
	case EdenErrBusy:
		return "Finish or abandon your current Eden mission first."
	case EdenErrNotActive:
		return "You are not on that mission."
	case EdenErrNotDone:
		return "The hunt is not finished yet."
	case EdenErrItems:
		return "You are missing the required items."
	case EdenErrCooldown:
		return "That mission is still on cooldown."
	case EdenErrWeight:
		return "Not enough inventory space for the reward."
	case EdenErrMerit:
		return "Not enough Eden Merit Badges."
	default:
		return "Eden Group could not process that request."
	}
}

func BuildReformItemPacket(itemID int32, index uint16) []byte {
	data := make([]byte, 8)
	binary.LittleEndian.PutUint16(data[0:2], PacketCZReformItem)
	binary.LittleEndian.PutUint32(data[2:6], uint32(itemID))
	binary.LittleEndian.PutUint16(data[6:8], index)
	return data
}

func BuildLaphineMakePacket(itemID uint32, index, count uint16) []byte {
	data := make([]byte, 12)
	binary.LittleEndian.PutUint16(data[0:2], PacketCZLaphineMake)
	binary.LittleEndian.PutUint16(data[2:4], 12)
	binary.LittleEndian.PutUint32(data[4:8], itemID)
	binary.LittleEndian.PutUint16(data[8:10], index)
	binary.LittleEndian.PutUint16(data[10:12], count)
	return data
}

func BuildLaphineUpgPacket(itemID uint32, index uint16) []byte {
	data := make([]byte, 8)
	binary.LittleEndian.PutUint16(data[0:2], PacketCZLaphineUpgMake)
	binary.LittleEndian.PutUint32(data[2:6], itemID)
	binary.LittleEndian.PutUint16(data[6:8], index)
	return data
}

func BuildEdenReqPacket(action uint16, questID uint32) []byte {
	data := make([]byte, 8)
	binary.LittleEndian.PutUint16(data[0:2], PacketCZEdenReq)
	binary.LittleEndian.PutUint16(data[2:4], action)
	binary.LittleEndian.PutUint32(data[4:8], questID)
	return data
}

func (c *Client) SendReformClose() error { return c.Send(BuildEmptyPacket(PacketCZReformClose)) }
func (c *Client) SendReformItem(itemID int32, index uint16) error {
	return c.Send(BuildReformItemPacket(itemID, index))
}
func (c *Client) SendLaphineClose() error { return c.Send(BuildEmptyPacket(PacketCZLaphineClose)) }
func (c *Client) SendLaphineMake(itemID uint32, index, count uint16) error {
	return c.Send(BuildLaphineMakePacket(itemID, index, count))
}
func (c *Client) SendLaphineUpgClose() error {
	return c.Send(BuildEmptyPacket(PacketCZLaphineUpgClose))
}
func (c *Client) SendLaphineUpg(itemID uint32, index uint16) error {
	return c.Send(BuildLaphineUpgPacket(itemID, index))
}
func (c *Client) SendStylingClose() error { return c.Send(BuildEmptyPacket(PacketCZStylingClose)) }
func (c *Client) SendEdenReq(action uint16, questID uint32) error {
	return c.Send(BuildEdenReqPacket(action, questID))
}
