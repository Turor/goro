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

func QuestWindowOuterSize() (int, int) { return questWindowW, questWindowH }

func (w *QuestWindow) ShotWidget(ctx Context) widget.Widget { return w.widgetTree(ctx) }

func (t *QuestTracker) ShotWidget(now time.Time) widget.Widget {
	return t.widgetTree(questTrackerEntries(t.ctx), t.width, t.height, now)
}

func (t *QuestTracker) ShotSize() (int, int) { return t.width, t.height }

func LoginWindowOuterSize() (int, int) { return loginWindowSize() }

func (w *LoginWindow) ShotWidget() widget.Widget { return w.widgetTree() }
