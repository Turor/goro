package ui

import "github.com/kivutar/goro/ui/rotheme"

// [cash_shop] defaults: the cash shop window.
var (
	cashShopW      = 560
	cashShopH      = 400
	cashShopRowH   = 22
	cashShopRows   = 9
	cashShopPad    = 10
	cashShopGap    = 6
	cashShopFieldW = 60
	cashShopLabelW = 120
)

func init() {
	s := rotheme.Section("cash_shop", "cash shop window")
	s.Int("width", &cashShopW, 360, 1200, "window width")
	s.Int("height", &cashShopH, 220, 900, "window height")
	s.Int("row_height", &cashShopRowH, 12, 48, "row height")
	s.Int("visible_rows", &cashShopRows, 2, 30, "item rows per page")
	s.Int("padding", &cashShopPad, 0, 32, "content padding")
	s.Int("gap", &cashShopGap, 0, 24, "row gap")
	s.Int("field_width", &cashShopFieldW, 40, 200, "amount field width")
	s.Int("label_width", &cashShopLabelW, 40, 300, "free points label width")
}
