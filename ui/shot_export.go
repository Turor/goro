//go:build shots

package ui

import (
	"time"

	"github.com/gogpu/ui/widget"
)

// Shot helpers used by the offscreen window-shot harness in package game.
// They are excluded from the normal build.

func GearWindowOuterSize() (int, int) { return gearWindowSize() }

func CharacterWindowWidth() int { return characterWindowWidth }

func BasicMenuFollowGapSize() int { return basicMenuFollowGap }

func BasicMenuOuterSize(collapsed bool) (int, int) { return basicMenuSize(collapsed) }

func GearStatTabTrait() int { return gearStatTabTrait }

func GearLeftTabEquip() int { return gearLeftTabEquip }

func GearLeftTabCostume() int { return gearLeftTabCostume }

func (w *EquipmentWindow) ShotWidget(ctx Context) widget.Widget {
	return w.widgetTree(ctx, w.itemInfo, w.cart)
}

func (w *EquipmentWindow) ShowGearStatTab(tab int) { w.showStatTab(tab) }

func (w *EquipmentWindow) ShowGearLeftTab(tab int) { w.showLeftTab(tab) }

func (w *CharacterWindow) ShotWidget(ctx Context) widget.Widget { return w.widgetTree(ctx) }

func (w *CharacterWindow) ShotHeight() int { return w.windowHeight() }

func (m *BasicMenu) ShotWidget() widget.Widget { return m.widgetTree() }

func AchievementWindowOuterSize() (int, int) { return achievementWindowW, achievementWindowH }

func (w *AchievementWindow) ShotWidget(ctx Context) widget.Widget {
	w.loadGroupIcons(ctx)
	w.rebuildView()
	if w.itemIconWant != 0 {
		w.loadItemIcon(ctx, w.itemIconWant)
		w.itemIconWant = 0
	}
	return w.widgetTree(ctx)
}

func (w *AchievementWindow) ShotSelect(major int, id uint32) {
	w.major = major
	w.minorSel = 0
	w.selectedID = id
}

func QuestWindowOuterSize() (int, int) { return questWindowW, questWindowH }

func (w *QuestWindow) ShotWidget(ctx Context) widget.Widget { return w.widgetTree(ctx) }

func (t *QuestTracker) ShotWidget(now time.Time) widget.Widget {
	return t.widgetTree(questTrackerEntries(t.ctx), t.width, t.height, now)
}

func (t *QuestTracker) ShotSize() (int, int) { return t.width, t.height }

func LoginWindowOuterSize() (int, int) { return loginWindowSize() }

func (w *LoginWindow) ShotWidget() widget.Widget { return w.widgetTree() }

// ShotWidget is the hotbar's window tree, frame scaling included.
func (b *ShortcutBar) ShotWidget() widget.Widget { return b.window.content }

// ShotSize is the hotbar window size.
func (b *ShortcutBar) ShotSize() (int, int) { return b.window.width, b.window.height }

// ShotCornerDrag applies a corner drag of dx,dy through the aspect lock.
func (b *ShortcutBar) ShotCornerDrag(ctx Context, dx, dy int) {
	b.window.resizeStartW, b.window.resizeStartH = b.window.width, b.window.height
	b.window.resizeTo(ctx, b.window.width+dx, b.window.height+dy)
	b.window.resizeStartW, b.window.resizeStartH = 0, 0
	b.contentDirty = true
	b.Publish(ctx, b.actions, b.assets)
}

// ShotWidget is the bag window tree after it has been opened.
func (w *InventoryBagWindow) ShotWidget(ctx Context) widget.Widget {
	if w.content != nil {
		return w.content
	}
	return w.widgetTree(ctx, w.itemInfo)
}

// ShotSize is the bag window size.
func (w *InventoryBagWindow) ShotSize() (int, int) { return w.width, w.height }

// ShotWidget rebuilds the skill window tree so skill icons load through assets.
func (w *SkillWindow) ShotWidget(ctx Context, assets AssetProvider, actions GameActions) widget.Widget {
	return w.widgetTreeWithAssets(ctx, assets, actions)
}

// ShotSize is the skill window size.
func (w *SkillWindow) ShotSize() (int, int) { return w.width, w.height }

func StylingWindowOuterSize() (int, int) { return stylingWindowW, stylingWindowH }

// ShotPick picks row index of a Styling Shop tab, as a click would.
func (w *StylingWindow) ShotPick(ctx Context, tab, row int) {
	rows := w.rows(tab)
	if row >= 0 && row < len(rows) {
		w.toggle(ctx, rows[row])
	}
	w.tab = tab
}

func (w *StylingWindow) ShotWidget(ctx Context) widget.Widget {
	if w.wantKey != w.previewKey {
		w.renderPreview(ctx)
	}
	return w.widgetTree(ctx)
}

func StylingTabHairStyle() int { return stylingTabHairStyle }

func StylingTabHairColor() int { return stylingTabHairColor }

func StylingTabHeadgear() int { return stylingTabHeadgear }

func AutoSpellWindowOuterSize() (int, int) { return autoSpellWindowWidth, autoSpellWindowHeight }

func (w *AutoSpellWindow) ShotWidget(ctx Context) widget.Widget { return w.widgetTree(ctx) }
