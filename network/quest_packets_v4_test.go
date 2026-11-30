package network

import (
	"encoding/binary"
	"testing"
)

func questListV4Packet(objectives ...int) Packet {
	size := questListV4Header
	for _, n := range objectives {
		size += questListV4Record + n*questListV4Objective
	}
	data := make([]byte, size)
	binary.LittleEndian.PutUint16(data, PacketZCQuestListV4)
	binary.LittleEndian.PutUint16(data[2:], uint16(size))
	binary.LittleEndian.PutUint32(data[4:], uint32(len(objectives)))
	offset := questListV4Header
	for i, n := range objectives {
		binary.LittleEndian.PutUint32(data[offset:], uint32(1001+i))
		data[offset+4] = 1
		binary.LittleEndian.PutUint32(data[offset+9:], 1800000000)
		binary.LittleEndian.PutUint16(data[offset+13:], uint16(n))
		offset += questListV4Record
		for j := 0; j < n; j++ {
			o := data[offset:]
			binary.LittleEndian.PutUint32(o[4:], uint32(j))
			binary.LittleEndian.PutUint32(o[12:], 1002)
			binary.LittleEndian.PutUint16(o[16:], 10)
			binary.LittleEndian.PutUint16(o[18:], 20)
			binary.LittleEndian.PutUint16(o[20:], uint16(j+1))
			binary.LittleEndian.PutUint16(o[22:], 10)
			copy(o[24:48], "Poring")
			offset += questListV4Objective
		}
	}
	return Packet{ID: PacketZCQuestListV4, Data: data}
}

func TestQuestListV4(t *testing.T) {
	entries, ok, err := ParseQuestListV4(questListV4Packet(2, 0))
	if err != nil || !ok || len(entries) != 2 {
		t.Fatalf("entries=%+v ok=%v err=%v", entries, ok, err)
	}
	first := entries[0]
	if first.ID != 1001 || !first.Active || first.ExpiresAt != 1800000000 || len(first.Objectives) != 2 {
		t.Fatalf("first = %+v", first)
	}
	want := QuestObjective{MonsterID: 1002, Current: 2, Required: 10, Name: "Poring", LevelMin: 10, LevelMax: 20}
	if first.Objectives[1] != want {
		t.Fatalf("objective = %+v", first.Objectives[1])
	}
	if entries[1].ID != 1002 || len(entries[1].Objectives) != 0 {
		t.Fatalf("second = %+v", entries[1])
	}
	empty, ok, err := ParseQuestListV4(questListV4Packet())
	if err != nil || !ok || len(empty) != 0 {
		t.Fatal("empty list rejected")
	}
}

func TestQuestListV4RejectsMalformed(t *testing.T) {
	p := questListV4Packet(1)
	p.Data[2]--
	if _, _, err := ParseQuestListV4(p); err == nil {
		t.Fatal("length mismatch accepted")
	}
	p = questListV4Packet(1)
	binary.LittleEndian.PutUint32(p.Data[4:], 0xffffffff)
	if _, _, err := ParseQuestListV4(p); err == nil {
		t.Fatal("oversized count accepted")
	}
	p = questListV4Packet(1)
	binary.LittleEndian.PutUint16(p.Data[questListV4Header+13:], 4)
	if _, _, err := ParseQuestListV4(p); err == nil {
		t.Fatal("four objectives accepted")
	}
	p = questListV4Packet(1)
	binary.LittleEndian.PutUint32(p.Data[4:], 0)
	if _, _, err := ParseQuestListV4(p); err == nil {
		t.Fatal("trailing bytes accepted")
	}
	for length := 0; length < questListV4Header; length++ {
		if _, _, err := ParseQuestListV4(Packet{ID: PacketZCQuestListV4, Data: make([]byte, length)}); err == nil {
			t.Fatalf("accepted %d bytes", length)
		}
	}
}

func TestQuestAddHuntAndHuntInfoV4(t *testing.T) {
	data := make([]byte, 155) // Hercules always sends three objective slots.
	binary.LittleEndian.PutUint16(data, PacketZCQuestAddV4)
	binary.LittleEndian.PutUint32(data[2:], 7120)
	data[6] = 1
	binary.LittleEndian.PutUint32(data[11:], 1800000000)
	binary.LittleEndian.PutUint16(data[15:], 1)
	binary.LittleEndian.PutUint32(data[17+12:], QuestMapWideMonsterID)
	binary.LittleEndian.PutUint16(data[17+20:], 3)
	copy(data[17+22:17+46], "prt_fild08")
	quest, ok, err := ParseQuestAddV4(Packet{ID: PacketZCQuestAddV4, Data: data})
	if err != nil || !ok || quest.ID != 7120 || !quest.Active || quest.ExpiresAt != 1800000000 || len(quest.Objectives) != 1 {
		t.Fatalf("add = %+v %v %v", quest, ok, err)
	}
	if o := quest.Objectives[0]; o.MonsterID != QuestMapWideMonsterID || o.Current != 3 || o.Name != "prt_fild08" {
		t.Fatalf("objective = %+v", o)
	}
	binary.LittleEndian.PutUint16(data[15:], 4)
	if _, _, err := ParseQuestAddV4(Packet{ID: PacketZCQuestAddV4, Data: data}); err == nil {
		t.Fatal("four objectives accepted")
	}

	hunt := make([]byte, questHuntV4Header+questHuntV4Record)
	binary.LittleEndian.PutUint16(hunt, PacketZCQuestHuntV4)
	binary.LittleEndian.PutUint16(hunt[2:], uint16(len(hunt)))
	binary.LittleEndian.PutUint16(hunt[4:], 1)
	binary.LittleEndian.PutUint32(hunt[6:], 7120)
	binary.LittleEndian.PutUint32(hunt[10:], 7120)
	binary.LittleEndian.PutUint32(hunt[14:], 2)
	binary.LittleEndian.PutUint16(hunt[18:], 10)
	binary.LittleEndian.PutUint16(hunt[20:], 4)
	progress, ok, err := ParseQuestHuntV4(Packet{ID: PacketZCQuestHuntV4, Data: hunt})
	if err != nil || !ok || len(progress) != 1 || progress[0] != (QuestHuntProgress{QuestID: 7120, Index: 2, Required: 10, Current: 4}) {
		t.Fatalf("hunt = %+v %v %v", progress, ok, err)
	}
	binary.LittleEndian.PutUint32(hunt[14:], 3)
	if _, _, err := ParseQuestHuntV4(Packet{ID: PacketZCQuestHuntV4, Data: hunt}); err == nil {
		t.Fatal("objective index 3 accepted")
	}

	info := make([]byte, questHuntInfoHeader+2*questHuntInfoRecord)
	binary.LittleEndian.PutUint16(info, PacketZCQuestHuntInfo)
	binary.LittleEndian.PutUint16(info[2:], uint16(len(info)))
	for i := 0; i < 2; i++ {
		r := info[questHuntInfoHeader+i*questHuntInfoRecord:]
		binary.LittleEndian.PutUint32(r, 7120)
		binary.LittleEndian.PutUint32(r[4:], uint32(1002+i))
		binary.LittleEndian.PutUint16(r[8:], 10)
		binary.LittleEndian.PutUint16(r[10:], uint16(i))
	}
	hunts, ok, err := ParseQuestHuntInfo(Packet{ID: PacketZCQuestHuntInfo, Data: info})
	if err != nil || !ok || len(hunts) != 2 || hunts[1] != (QuestHunt{QuestID: 7120, MonsterID: 1003, Required: 10, Current: 1}) {
		t.Fatalf("info = %+v %v %v", hunts, ok, err)
	}
	if _, _, err := ParseQuestHuntInfo(Packet{ID: PacketZCQuestHuntInfo, Data: info[:len(info)-1]}); err == nil {
		t.Fatal("truncated hunt info accepted")
	}
	lengths := PacketLengths20250716()
	for _, id := range []uint16{PacketZCQuestListV4, PacketZCQuestAddV4, PacketZCQuestHuntV4, PacketZCQuestHuntInfo, PacketZCQuestDelete, PacketZCQuestActive} {
		if _, ok := lengths[id]; !ok {
			t.Fatalf("0x%04X missing from the 20250716 framer", id)
		}
	}
}
