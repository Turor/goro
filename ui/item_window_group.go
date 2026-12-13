package ui

import (
	"fmt"
	"image"
	"slices"

	"github.com/kivutar/goro/db"
	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/session"
)

// ItemWindows owns independently closable descriptions and card artwork.
// Each description is a snapshot, so inspecting another item cannot change it.
// The book reader remains a single window.
type ItemWindows struct {
	descriptions  []*ItemInfoWindow
	illustrations []*CardIllustrationWindow
	book          BookWindow
	// hover is the description pane docked to the bag or cart. Right-click
	// pins that pane rather than opening a second floating copy.
	hover itemHoverPreview
}

func (w *ItemWindows) openItem(ctx Context, item session.InventoryItem, x, y int) {
	if item.ItemID == 0 {
		return
	}
	info := &ItemInfoWindow{}
	info.openItem(ctx, item, x, y)
	info.placeNew(ctx, info.x, info.y)
	w.descriptions = append(w.descriptions, info)
}

// openSkill opens a description window for a skill, such as a hotbar
// right-click. It reuses the item description layout with the skill icon.
func (w *ItemWindows) openSkill(ctx Context, skill session.Skill, icon image.Image, x, y int) {
	if skill.ID == 0 {
		return
	}
	info := &ItemInfoWindow{}
	info.openSkill(ctx, skill, icon, x, y)
	info.placeNew(ctx, info.x, info.y)
	w.descriptions = append(w.descriptions, info)
}

// examineSkill opens the skill info window of the skill window. Only one is
// open at a time: examining another skill replaces it, and examining the same
// skill again closes it.
func (w *ItemWindows) examineSkill(ctx Context, skill session.Skill, icon image.Image, x, y int) {
	if skill.ID == 0 {
		return
	}
	same := false
	for _, info := range w.descriptions {
		if info.examineSkill == 0 || !info.IsOpen() {
			continue
		}
		same = same || info.examineSkill == skill.ID
		info.Window.Close()
		info.Publish(ctx)
	}
	w.pruneClosed()
	if same {
		return
	}
	info := &ItemInfoWindow{}
	info.openSkillExamine(ctx, skill, icon, x, y)
	info.placeNew(ctx, info.x, info.y)
	w.descriptions = append(w.descriptions, info)
}

func (w *ItemWindows) Update(ctx Context, assets AssetProvider) (bool, error) {
	w.pruneClosed()
	if consumed, err := w.handleRequests(ctx); consumed {
		return true, err
	}
	if w.book.Update(ctx) {
		return true, nil
	}
	for _, art := range w.illustrations {
		if art.Update(ctx) {
			return true, nil
		}
	}
	for _, info := range w.descriptions {
		if info.Update(ctx, assets) {
			return true, nil
		}
	}
	w.SyncHoverPane(ctx)
	if w.hover.open() && w.hover.info.Update(ctx, assets) {
		return true, nil
	}
	return false, nil
}

// openDescriptions is every open description, the hover one last.
func (w *ItemWindows) openDescriptions() []*ItemInfoWindow {
	if !w.hover.open() {
		return w.descriptions
	}
	return append(slices.Clip(w.descriptions), w.hover.info)
}

func (w *ItemWindows) handleRequests(ctx Context) (bool, error) {
	for _, info := range w.openDescriptions() {
		if request := info.cardInfoRequest; request.ItemID != 0 {
			info.cardInfoRequest = itemInfoCardRequest{}
			w.openItem(ctx, session.InventoryItem{ItemID: request.ItemID, Type: db.ItemTypeCard, Identified: true}, request.X, request.Y)
			return true, nil
		}
		if request := info.PopCardIllustrationRequest(); request.ItemID != 0 {
			art := &CardIllustrationWindow{}
			if err := art.Open(ctx, request.ItemID, request.Title); err != nil {
				return true, fmt.Errorf("unable to display card: %w", err)
			}
			art.placeNew(ctx, info.x+ROWindowTitleHeight, info.y+ROWindowTitleHeight)
			w.illustrations = append(w.illustrations, art)
			return true, nil
		}
		if request := info.PopReadBookRequest(); request.ItemID != 0 {
			if err := w.book.Open(ctx, request.ItemID, request.Title); err != nil {
				return true, fmt.Errorf("unable to read book: %w", err)
			}
			info.Close()
			w.book.Raise(ctx)
			return true, nil
		}
	}
	return false, nil
}

func (w *ItemWindows) Rebind(ctx Context, assets AssetProvider) {
	w.pruneClosed()
	for _, info := range w.openDescriptions() {
		info.Rebind(ctx, assets)
	}
	for _, art := range w.illustrations {
		art.Rebind(ctx)
	}
	w.book.Rebind(ctx)
}

func (w *ItemWindows) KeyboardShortcutsBlocked() bool { return w.book.IsOpen() }

func (w *ItemWindows) DrawTooltip(ctx Context, screen *render.Frame) {
	for _, info := range w.openDescriptions() {
		if info.IsOpen() {
			info.DrawTooltip(ctx, screen)
		}
	}
}

func (w *ItemWindows) pruneClosed() {
	w.descriptions = slices.DeleteFunc(w.descriptions, func(info *ItemInfoWindow) bool { return !info.IsOpen() })
	w.illustrations = slices.DeleteFunc(w.illustrations, func(art *CardIllustrationWindow) bool { return !art.IsOpen() })
}
