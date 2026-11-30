//go:build shots

package ui

import (
	"image"

	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/session"
)

// InventoryShotWidget is the bag's window tree with the pointer resting on
// cell hovered (-1 for none). grid is returned so the harness can find the
// cell on the rendered image after the draw stamps screen positions.
func (w *InventoryBagWindow) InventoryShotWidget(ctx Context, hovered int) (widget.Widget, func(index int) (int, int)) {
	tree := w.widgetTree(ctx, nil)
	var grid *inventoryGridWidget
	var walk func(widget.Widget)
	walk = func(n widget.Widget) {
		if n == nil || grid != nil {
			return
		}
		if g, ok := n.(*inventoryGridWidget); ok {
			grid = g
			return
		}
		for _, child := range n.Children() {
			walk(child)
		}
	}
	walk(tree)
	if grid != nil {
		grid.hovered = hovered
	}
	centre := func(index int) (int, int) {
		if grid == nil {
			return 0, 0
		}
		cell := grid.cellBounds(index)
		p := grid.ScreenBounds().Min.Add(cell.Min.Sub(grid.Bounds().Min))
		return int(p.X + cell.Width()/2), int(p.Y + cell.Height()/2)
	}
	return tree, centre
}

// ItemInfoShotWidget opens an item description the way a right-click does and
// lets it load its illustration on the following updates.
func ItemInfoShotWidget(ctx Context, assets AssetProvider, item session.InventoryItem) (widget.Widget, int, int) {
	info := &ItemInfoWindow{}
	info.openItem(ctx, item, 0, 0)
	for range 3 {
		info.Update(ctx, assets)
	}
	return info.widgetTree(ctx), itemInfoWindowWidth, info.windowHeight(ctx)
}

// ShowEtcTabForShot selects the Etc tab, where cards are listed.
func (w *InventoryBagWindow) ShowEtcTabForShot() { w.tab = inventoryBagTabEtc }

// InventoryBagShotSize is the bag's design size; the shot draws it at 0,0.
func InventoryBagShotSize() (int, int) { return inventoryBagWidth, inventoryBagHeight }

// ItemHoverPreviewShotRect is where the hover description opens beside a
// window owner, clear of the card splash, for a pointer at (x, y).
func ItemHoverPreviewShotRect(screenW, screenH, w, h int, owner, splash image.Rectangle, x, y int) image.Rectangle {
	return itemHoverPreviewRect(screenW, screenH, w, h, owner, hoverAvoidRect(splash), x, y)
}
