package ui

import (
	"strings"
	"testing"

	"github.com/kivutar/goro/network"
)

func TestVendingSoldMessagePricesTheLine(t *testing.T) {
	w := &VendingWindow{ownItems: []network.VendingItem{
		{Index: 2, ItemID: 1201, Amount: 1, Price: 500, Identified: true},
		{Index: 3, ItemID: 501, Amount: 2, Price: 50, Identified: true},
	}}
	// 0x09E5 carries the purchase total (550) on every line.
	msg := w.SoldMessage(Context{}, network.VendingSoldItem{Index: 3, Amount: 1, Zeny: 550, Report: true})
	if !strings.Contains(msg, "x1 for 50 zeny") {
		t.Fatalf("message=%q", msg)
	}
	if _, ok := w.OwnItem(9); ok {
		t.Fatal("unexpected own item")
	}
	if msg := w.SoldMessage(Context{}, network.VendingSoldItem{Index: 9, Amount: 1}); !strings.Contains(msg, "item #9") {
		t.Fatalf("unknown message=%q", msg)
	}
}
