package ui

import (
	"testing"

	"github.com/kivutar/goro/network"
)

func rodexMail(ids ...int64) network.RodexMailList {
	l := network.RodexMailList{}
	for _, id := range ids {
		l.Mail = append(l.Mail, network.RodexMailHeader{MailID: id, Sender: "s", Title: "t"})
	}
	return l
}

func TestRodexListDedupesAndPages(t *testing.T) {
	old := rodexRows
	rodexRows = 2
	defer func() { rodexRows = old }()
	w := &RodexWindow{}
	w.SetList(Context{}, rodexMail(9, 8, 7))
	w.SetList(Context{}, rodexMail(9, 8, 7)) // refresh resends the box
	if len(w.mail) != 3 || w.pageCount() != 2 {
		t.Fatalf("mail %d pages %d", len(w.mail), w.pageCount())
	}
	if got := w.pageMail(); len(got) != 2 || got[0].MailID != 9 {
		t.Fatalf("page 0 %+v", got)
	}
	w.NextPage(Context{})
	if got := w.pageMail(); w.page != 1 || len(got) != 1 || got[0].MailID != 7 {
		t.Fatalf("page 1 %+v", got)
	}
	// Past the last loaded page: wait for the 0x09F0 answer, then advance.
	w.wantNext = true
	next := rodexMail(6, 5)
	next.NextPage, next.End = true, true
	w.SetList(Context{}, next)
	if w.page != 2 || len(w.mail) != 5 || !w.end {
		t.Fatalf("after next page: page %d mail %d end %t", w.page, len(w.mail), w.end)
	}
	w.MailAck(Context{}, network.RodexMailIDAck{Kind: network.PacketZCRodexDelete, MailID: 6})
	if len(w.mail) != 4 || w.page != 1 {
		t.Fatalf("after delete: mail %d page %d", len(w.mail), w.page)
	}
}

func TestRodexAttachments(t *testing.T) {
	w := &RodexWindow{compose: true}
	w.SetAddAck(Context{}, network.RodexAddAck{Index: 12, ItemID: 501, Count: 3, Weight: 21})
	w.SetAddAck(Context{}, network.RodexAddAck{Index: 12, ItemID: 501, Count: 2, Weight: 35})
	w.SetAddAck(Context{}, network.RodexAddAck{Index: 14, ItemID: 1201, Count: 1, Weight: 135})
	if len(w.attached) != 2 || w.attachedCount(12) != 5 || w.mailWeight != 135 {
		t.Fatalf("attached %+v weight %d", w.attached, w.mailWeight)
	}
	w.SetAddAck(Context{}, network.RodexAddAck{Result: 4})
	if len(w.attached) != 2 || w.message != "That item cannot be mailed." {
		t.Fatalf("failed add changed state: %+v %q", w.attached, w.message)
	}
	w.SetRemoveAck(Context{}, network.RodexRemoveAck{Result: 1, Index: 12, Count: 5, Weight: 100})
	if len(w.attached) != 1 || w.attached[0].Index != 14 || w.mailWeight != 100 {
		t.Fatalf("after remove %+v", w.attached)
	}
	if got := w.fee(); got != network.RodexAttachItemCost {
		t.Fatalf("fee %d", got)
	}
	if !w.SetSendResult(Context{}, 0) || w.compose || len(w.attached) != 0 {
		t.Fatalf("send success did not reset compose")
	}
}

func TestRodexSendLooksUpRecipientFirst(t *testing.T) {
	w := &RodexWindow{compose: true, to: "Bob"}
	w.SetCheckName(Context{}, network.RodexCheckName{CharID: 0})
	if w.receiverID != 0 || w.message != "No character with that name." {
		t.Fatalf("missing recipient: %+v %q", w.receiverID, w.message)
	}
	w.SetCheckName(Context{}, network.RodexCheckName{CharID: 42, BaseLevel: 9, Name: "Bob"})
	if w.receiverID != 42 || w.receiverName != "Bob" {
		t.Fatalf("recipient not stored: %d %q", w.receiverID, w.receiverName)
	}
}
