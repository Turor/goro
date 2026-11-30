package social_test

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/kivutar/goro/game/social"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/res"
)

func TestFormatConsoleMessageAppliesFormatArg(t *testing.T) {
	table := strings.Repeat("unused#\n", 42) + "You cannot use %s.#\n"
	manager, err := res.NewManagerFS(fstest.MapFS{
		"data/msgstringtable.txt": &fstest.MapFile{Data: []byte(table)},
	})
	if err != nil {
		t.Fatal(err)
	}
	got := social.FormatConsoleMessage(manager, network.ChatMessage{MessageID: 42, FormatArg: "Fire Bolt"})
	if got != "You cannot use Fire Bolt." {
		t.Fatalf("message = %q", got)
	}
}

func TestFormatPackageItemAnnounceUsesMsgStringTable(t *testing.T) {
	table := strings.Repeat("unused#\n", 1276) + "%s has acquired %s.#\n" + strings.Repeat("unused#\n", 1628-1277) + "%s has opened [%s] and received [%s].#\n"
	manager, err := res.NewManagerFS(fstest.MapFS{
		"data/msgstringtable.txt": &fstest.MapFile{Data: []byte(table)},
	})
	if err != nil {
		t.Fatal(err)
	}
	got := social.FormatPackageItemAnnounce(manager, network.PackageItemAnnounce{
		Type:        network.ItemObtainTypeBoxItem,
		Name:        "Alice",
		ItemID:      1234,
		BoxItemID:   5678,
		RefineLevel: 7,
	})
	if got != "Alice has opened [item 5678] and received [+7 item 1234]." {
		t.Fatalf("box announce = %q", got)
	}
	got = social.FormatPackageItemAnnounce(manager, network.PackageItemAnnounce{
		Type:   network.ItemObtainTypeMonsterItem,
		Name:   "Bob",
		ItemID: 909,
	})
	if got != "Bob has acquired item 909." {
		t.Fatalf("monster announce = %q", got)
	}
}
