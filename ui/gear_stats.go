package ui

import (
	"fmt"

	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/session"
	"github.com/kivutar/goro/ui/rotheme"
)

const (
	gearStatTabBasic = 0
	gearStatTabTrait = 1

	gearLeftTabEquip   = 0
	gearLeftTabCostume = 1
)

func clampGearLeftTab(tab int) int {
	if tab != gearLeftTabCostume {
		return gearLeftTabEquip
	}
	return tab
}

// gearWindowSize is the player Gear window. The paperdoll keeps its width.
// The status column sits beside it. Composite stats are a full-width band
// under both, not a list in the column. Viewed equipment stays on the
// paperdoll size.
func gearWindowSize() (int, int) {
	width := equipmentWindowWidth + equipmentWindowPad + gearStatsColumnWidth()
	contentH := equipmentLeftColumnHeight()
	if statsH := gearStatsContentHeight(); statsH > contentH {
		contentH = statsH
	}
	// Include the gap above the composite band, and no slack beyond that.
	contentH += equipmentWindowPad + gearCompositeBandHeight()
	return width, ROWindowTitleHeight + contentH + ROWindowFooterHeight
}

func gearStatsColumnWidth() int {
	width := int(statsPrimaryColumnWidth)
	if derived := int(statsDerivedColumnWidth); derived > width {
		width = derived
	}
	return width
}

func gearStatsContentHeight() int {
	// Tab buttons are taller than a compact stat row; size that chrome
	// row to the loadout/button height so the last allocation row is
	// not clipped.
	tabH := statsRowH
	if equipmentLoadoutH > tabH {
		tabH = equipmentLoadoutH
	}
	rows := gearStatChromeRows + statsPrimaryRows
	if rows < 1 {
		rows = 1
	}
	gaps := rows - 1
	bodyRows := rows - 1
	return int(statsWindowPad*2) + tabH + bodyRows*statsRowH + int(float32(gaps)*rotheme.TableGap)
}

func gearContentHeight() int {
	_, height := gearWindowSize()
	contentH := height - ROWindowTitleHeight - ROWindowFooterHeight
	if contentH < 1 {
		return 1
	}
	return contentH
}

func gearStatsColumn(ctx Context, tab int, onTab func(int)) widget.Widget {
	stats := sessionStats(ctx.Session)
	stub := &StatsWindow{}
	points := fmt.Sprintf("Points %d", stats.Points)
	allocation := stub.statRowsWidget(ctx)
	if tab == gearStatTabTrait {
		points = fmt.Sprintf("Trait Points %d", stats.TraitPoints)
		allocation = stub.traitRowsWidget(ctx)
	}
	body := primitives.Box(
		gearStatTabs(tab, onTab),
		rotheme.Text(points).MaxLines(1),
		allocation,
	).Gap(rotheme.TableGap).Padding(statsWindowPad)
	return primitives.Box(body).
		Width(float32(gearStatsColumnWidth())).
		Height(float32(gearStatsContentHeight()))
}

func gearStatTabs(tab int, onTab func(int)) widget.Widget {
	return primitives.HBox(
		gearStatTabButton("Basic", tab == gearStatTabBasic, func() {
			if onTab != nil {
				onTab(gearStatTabBasic)
			}
		}),
		gearStatTabButton("4th", tab == gearStatTabTrait, func() {
			if onTab != nil {
				onTab(gearStatTabTrait)
			}
		}),
	).Gap(rotheme.TableGap)
}

func gearStatTabButton(label string, active bool, onClick func()) widget.Widget {
	button := rotheme.Button(label, onClick)
	if active {
		button.Background(rotheme.Default.Colors.ButtonHover)
	}
	return button
}

func gearCompositeBandHeight() int {
	rows := 1 + gearCompositeDataRows()
	gaps := rows - 1
	if gaps < 0 {
		gaps = 0
	}
	// Bottom padding only: the section gap above the band is counted in
	// gearWindowSize, not again here.
	return int(statsWindowPad) + rows*statsRowH + int(float32(gaps)*rotheme.TableGap)
}

func gearCompositeDataRows() int {
	cols := gearCompositeBandCols
	if cols < 1 {
		cols = 1
	}
	count := len(gearCompositeStats(session.Stats{}))
	return (count + cols - 1) / cols
}

type gearCompositeStat struct {
	label string
	value string
}

func gearCompositeStats(stats session.Stats) []gearCompositeStat {
	return []gearCompositeStat{
		{label: "ATK", value: fmt.Sprintf("%d + %d", stats.Attack, stats.AttackBonus)},
		{label: "MATK", value: fmt.Sprintf("%d - %d", stats.MatkMin, stats.MatkMax)},
		{label: "HIT", value: fmt.Sprintf("%d", stats.Hit)},
		{label: "CRIT", value: fmt.Sprintf("%d", stats.Critical)},
		{label: "DEF", value: fmt.Sprintf("%d + %d", stats.Defense, stats.DefenseBonus)},
		{label: "MDEF", value: fmt.Sprintf("%d + %d", stats.MDefense, stats.MDefenseBonus)},
		{label: "FLEE", value: fmt.Sprintf("%d + %d", stats.Flee, stats.FleeBonus)},
		{label: "ASPD", value: fmt.Sprintf("%d", displayASPD(stats.ASPD+stats.ASPDBonus))},
		{label: "P.ATK", value: fmt.Sprintf("%d", stats.PAtk)},
		{label: "S.MATK", value: fmt.Sprintf("%d", stats.SMatk)},
		{label: "RES", value: fmt.Sprintf("%d", stats.Res)},
		{label: "MRES", value: fmt.Sprintf("%d", stats.MRes)},
		{label: "H.PLUS", value: fmt.Sprintf("%d", stats.HPlus)},
		{label: "C.RATE", value: fmt.Sprintf("%d", stats.CRate)},
	}
}

// gearCompositeBand is the classic status strip: equal boxes across the
// window, name in a header cell and the number beside it.
func gearCompositeBand(stats session.Stats) widget.Widget {
	all := gearCompositeStats(stats)
	cols := gearCompositeBandCols
	if cols < 1 {
		cols = 1
	}
	children := make([]widget.Widget, 0, 1+gearCompositeDataRows())
	children = append(children, primitives.Box(rotheme.Label("Composite")).Height(float32(statsRowH)))
	for start := 0; start < len(all); start += cols {
		end := start + cols
		if end > len(all) {
			end = len(all)
		}
		children = append(children, gearCompositeRow(all[start:end], cols))
	}
	return primitives.Box(children...).
		Gap(rotheme.TableGap).
		PaddingLeft(statsWindowPad).
		PaddingRight(statsWindowPad).
		PaddingBottom(statsWindowPad)
}

func gearCompositeRow(stats []gearCompositeStat, cols int) widget.Widget {
	cells := make([]widget.Widget, 0, cols)
	for _, stat := range stats {
		cells = append(cells, gearCompositeCell(stat))
	}
	for len(cells) < cols {
		cells = append(cells, gearCompositePad())
	}
	return primitives.HBox(cells...).Gap(rotheme.TableGap)
}

func gearCompositePad() widget.Widget {
	return primitives.Expanded(primitives.Box().Height(float32(statsRowH)))
}

func gearCompositeCell(stat gearCompositeStat) widget.Widget {
	return primitives.Expanded(
		primitives.HBox(
			primitives.Box(rotheme.Label(stat.label)).
				Background(rotheme.Default.Colors.ButtonHover).
				PaddingXY(rotheme.TableCellPadX, 0).
				Height(float32(statsRowH)),
			primitives.Expanded(
				primitives.Box(rotheme.Text(stat.value).MaxLines(1)).
					PaddingXY(rotheme.TableCellPadX, 0),
			),
		).
			Height(float32(statsRowH)).
			Background(rotheme.Default.Colors.WindowFooter).
			CrossAlign(primitives.CrossAxisCenter),
	)
}

func (w *EquipmentWindow) OpenIfClosed(ctx Context) {
	w.EnsureWindow(gearWindowSize())
	if w.IsOpen() {
		w.Raise(ctx)
		w.Publish(ctx)
		return
	}
	w.Toggle(ctx)
}

func gearSnapshot(s *session.Session) string {
	return equipmentSnapshot(s) + "\n" + statsWindowSnapshot(s) + "\n" + session.EncodeEquipLoadouts(sessionEquipSwitch(s))
}

func sessionEquipSwitch(s *session.Session) session.EquipSwitch {
	if s == nil {
		return session.EquipSwitch{}
	}
	return s.EquipSwitch
}
