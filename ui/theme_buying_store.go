package ui

import "github.com/kivutar/goro/ui/rotheme"

// [buying_store] defaults: the buying store setup, own-store and sell windows.
var (
	buyingStoreW      = 520
	buyingStoreH      = 380
	buyingStoreRowH   = 22
	buyingStorePad    = 10
	buyingStoreGap    = 6
	buyingStoreLabelW = 72
	buyingStoreFieldW = 70
	buyingStorePick   = 6
)

func init() {
	s := rotheme.Section("buying_store", "buying store setup, own store and sell windows")
	s.Int("width", &buyingStoreW, 320, 1200, "window width")
	s.Int("height", &buyingStoreH, 200, 900, "window height")
	s.Int("row_height", &buyingStoreRowH, 12, 48, "row height")
	s.Int("padding", &buyingStorePad, 0, 32, "content padding")
	s.Int("gap", &buyingStoreGap, 0, 24, "row gap")
	s.Int("label_width", &buyingStoreLabelW, 40, 200, "field label width")
	s.Int("field_width", &buyingStoreFieldW, 40, 200, "amount and price field width")
	s.Int("pick_rows", &buyingStorePick, 2, 20, "inventory rows in the setup picker")
}
