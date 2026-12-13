package ui

import (
	"fmt"
	"image"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/db"
	"github.com/kivutar/goro/res"
	"github.com/kivutar/goro/session"
	"github.com/kivutar/goro/ui/rotheme"
)

type skillGridEntry struct {
	position int
	skill    session.Skill
	display  session.Skill
	name     string
	icon     image.Image
	// canStage is true when one more point can be staged on this skill, either
	// directly or by staging its missing prerequisites with it.
	canStage bool
	// rankUp is true when one more point fits on this skill by itself: points
	// are left, its prerequisites are met and it is below its maximum. It
	// shows the + badge.
	rankUp bool
	// staged is how many points are staged on this skill and not yet applied.
	staged int
	// quest marks a skill the quest NPC teaches; points cannot raise it.
	quest bool
	// maxLevel is the highest level the skill can reach, or 0 when unknown.
	maxLevel int
}

type skillGridConfig struct {
	entries []skillGridEntry
	job     int
	// onPress is a click on a skill that cannot take a point: a double click
	// uses it.
	onPress func(session.Skill)
	// onDragStart starts dragging a learned skill to the shortcut bar.
	onDragStart func(session.Skill)
	onStage     func(session.Skill)
	onUnstage   func(session.Skill)
	// onExamine opens the skill's info window (a right click) at the pointer.
	onExamine func(skill session.Skill, mouseX, mouseY int)
	// onUnlearn asks to take a point back out of a learned skill (a Shift click
	// with nothing staged). It is only called while canUnlearn reports the
	// server supports it.
	onUnlearn     func(session.Skill)
	canUnlearn    func() bool
	selectedLevel func(session.Skill) int
	onAdjustLevel func(session.Skill, int) int
	onHover       func(session.Skill, int, int)
	onLeave       func()
	cooldown      func(uint16) (skillCooldown, bool)
}

type skillGridPart uint8

const (
	skillGridPartCell skillGridPart = iota
	skillGridPartLevelDown
	skillGridPartLevelUp
)

// skillGridLink is one prerequisite arrow, from the required skill's cell to
// the skill that needs it.
type skillGridLink struct {
	from, to           int
	skillFrom, skillTo uint16
	met                bool
}

type skillGridWidget struct {
	widget.WidgetBase
	cfg             skillGridConfig
	entryByPosition map[int]int
	links           []skillGridLink
	hoveredPosition int
	hoveredPart     skillGridPart
	// pressPosition is the cell a left press started on, -1 when none. A
	// release on the same cell without a drag is a click.
	pressPosition  int
	pressPoint     geometry.Point
	pressShift     bool
	pressDragged   bool
	requiredLevels map[uint16]int
	rows           int
	laidW          float32
	laidH          float32
	scale          float32
}

func newSkillGridWidget(cfg skillGridConfig) *skillGridWidget {
	sort.SliceStable(cfg.entries, func(i, j int) bool {
		return cfg.entries[i].position < cfg.entries[j].position
	})
	w := &skillGridWidget{
		cfg:             cfg,
		entryByPosition: make(map[int]int, len(cfg.entries)),
		hoveredPosition: -1,
		pressPosition:   -1,
		rows:            skillGridMinRows,
	}
	for i, entry := range cfg.entries {
		w.entryByPosition[entry.position] = i
		w.rows = maxInt(w.rows, entry.position/skillGridColumns+1)
	}
	w.links = skillGridLinks(cfg.job, cfg.entries)
	w.SetVisible(true)
	w.SetEnabled(true)
	return w
}

// skillGridLinks lists the prerequisite arrows between skills that share the
// tab. A prerequisite on another tab has no cell here, so it draws no arrow;
// the tooltip and the hover highlight still name it.
func skillGridLinks(job int, entries []skillGridEntry) []skillGridLink {
	byID := make(map[uint16]skillGridEntry, len(entries))
	for _, entry := range entries {
		byID[entry.skill.ID] = entry
	}
	var links []skillGridLink
	for _, entry := range entries {
		for _, requirement := range db.SkillRequirementsForJob(job, entry.skill.ID) {
			required, ok := byID[requirement.SkillID]
			if !ok || required.skill.ID == entry.skill.ID {
				continue
			}
			links = append(links, skillGridLink{
				from:      required.position,
				to:        entry.position,
				skillFrom: required.skill.ID,
				skillTo:   entry.skill.ID,
				met:       required.display.Level >= requirement.Level,
			})
		}
	}
	return links
}

func (w *skillGridWidget) Layout(_ widget.Context, constraints geometry.Constraints) geometry.Size {
	w.scale = rotheme.ContentScale()
	cellW := float32(skillGridCellW) * w.scale
	cellH := float32(skillGridCellH) * w.scale
	pref := geometry.Sz(float32(skillGridViewW)*w.scale, float32(w.totalRows())*cellH)
	size := constraints.Constrain(pref)
	if skillGridColumns > 0 && size.Width > 0 {
		fitted := size.Width / float32(skillGridColumns)
		if fitted > 0 && fitted < cellW {
			cellW = fitted
			cellH = fitted * float32(skillGridCellH) / float32(skillGridCellW)
		}
	}
	w.laidW, w.laidH = cellW, cellH
	size = constraints.Constrain(geometry.Sz(float32(skillGridColumns)*cellW, float32(w.totalRows())*cellH))
	w.SetBounds(geometry.FromPointSize(w.Position(), size))
	return size
}

func (w *skillGridWidget) Draw(_ widget.Context, canvas widget.Canvas) {
	bounds := w.Bounds()
	canvas.DrawRect(bounds, rotheme.Default.Colors.WindowBody)
	startRow, endRow := w.visibleRows(canvas)
	// Empty slots are only outlines, so an arrow passing behind them shows.
	for row := startRow; row < endRow; row++ {
		for col := 0; col < skillGridColumns; col++ {
			position := row*skillGridColumns + col
			if _, occupied := w.entryAtPosition(position); !occupied {
				w.drawEmptySlot(canvas, w.cellBounds(position))
			}
		}
	}
	w.drawLinks(canvas, startRow, endRow)
	for row := startRow; row < endRow; row++ {
		for col := 0; col < skillGridColumns; col++ {
			position := row*skillGridColumns + col
			if entry, occupied := w.entryAtPosition(position); occupied {
				w.drawCell(canvas, w.cellBounds(position), entry, position == w.hoveredPosition)
			}
		}
	}
}

func (w *skillGridWidget) drawEmptySlot(canvas widget.Canvas, cell geometry.Rect) {
	outline := rotheme.Default.Colors.FooterLine
	outline.A *= skillGridOutlineAlpha
	canvas.StrokeRoundRect(skillGridSlotBounds(cell), outline, skillGridSlotRadius, 1)
}

// cellScale is how much the laid-out cell is scaled against its design size.
func (w *skillGridWidget) cellScale() float32 {
	if w.laidW <= 0 {
		return 1
	}
	return w.laidW / float32(skillGridCellW)
}

func (w *skillGridWidget) drawLinks(canvas widget.Canvas, startRow, endRow int) {
	for _, link := range w.links {
		fromRow, toRow := link.from/skillGridColumns, link.to/skillGridColumns
		if maxInt(fromRow, toRow) < startRow || minInt(fromRow, toRow) >= endRow {
			continue
		}
		_, fromOnChain := w.requiredLevels[link.skillFrom]
		_, toOnChain := w.requiredLevels[link.skillTo]
		onChain := fromOnChain && toOnChain
		color := rotheme.Default.Colors.FooterLine
		if link.met {
			color = rotheme.Default.Colors.InputFocus
		}
		width := skillGridLinkWidth * w.cellScale()
		if onChain {
			color = skillGridPrereqLink
			width *= skillGridLinkBoldGain
		}
		color.A *= skillGridLinkAlpha
		if !onChain && w.linkCrossesSkills(link) {
			// An arrow that runs behind other skills would read as a chain
			// through them, so only the hovered skill's arrows keep full weight.
			color.A *= skillGridLinkFaint
		}
		path := skillGridLinkPath(w.cellBounds(link.from), w.cellBounds(link.to))
		for i := 1; i < len(path); i++ {
			canvas.DrawLine(path[i-1], path[i], color, width)
		}
		skillGridDrawArrow(canvas, path, color, width, skillGridLinkArrow*w.cellScale())
	}
}

// skillGridLinkPath routes an arrow from the required skill's slot to the
// dependent's slot along the column boundary next to the dependent, so it does
// not cross any icon, name or level text.
func skillGridLinkPath(fromCell, toCell geometry.Rect) []geometry.Point {
	from, to := skillGridSlotBounds(fromCell), skillGridSlotBounds(toCell)
	fromY, toY := from.Center().Y, to.Center().Y
	switch {
	case fromCell.Min.X == toCell.Min.X:
		lane := fromCell.Max.X
		return []geometry.Point{
			geometry.Pt(from.Max.X, fromY), geometry.Pt(lane, fromY),
			geometry.Pt(lane, toY), geometry.Pt(to.Max.X, toY),
		}
	case toCell.Min.X > fromCell.Min.X:
		if fromY == toY {
			return []geometry.Point{geometry.Pt(from.Max.X, fromY), geometry.Pt(to.Min.X, toY)}
		}
		lane := toCell.Min.X
		return []geometry.Point{
			geometry.Pt(from.Max.X, fromY), geometry.Pt(lane, fromY),
			geometry.Pt(lane, toY), geometry.Pt(to.Min.X, toY),
		}
	default:
		if fromY == toY {
			return []geometry.Point{geometry.Pt(from.Min.X, fromY), geometry.Pt(to.Max.X, toY)}
		}
		lane := toCell.Max.X
		return []geometry.Point{
			geometry.Pt(from.Min.X, fromY), geometry.Pt(lane, fromY),
			geometry.Pt(lane, toY), geometry.Pt(to.Max.X, toY),
		}
	}
}

// skillGridDrawArrow draws the head at the last point of path, pointing the way
// the last segment runs.
func skillGridDrawArrow(canvas widget.Canvas, path []geometry.Point, color widget.Color, width, size float32) {
	if len(path) < 2 {
		return
	}
	last := len(path) - 1
	tip, prev := path[last], path[last-1]
	dir := float32(1)
	if tip.X < prev.X {
		dir = -1
	}
	back := geometry.Pt(tip.X-dir*size, tip.Y)
	half := size / 2
	canvas.DrawLine(tip, geometry.Pt(back.X, back.Y-half), color, width)
	canvas.DrawLine(tip, geometry.Pt(back.X, back.Y+half), color, width)
}

func (w *skillGridWidget) drawCell(canvas widget.Canvas, cell geometry.Rect, entry skillGridEntry, hovered bool) {
	requiredLevel, highlighted := w.requiredLevels[entry.skill.ID]
	prerequisite := highlighted && requiredLevel > 0
	slot := skillGridSlotBounds(cell)
	colors := rotheme.Default.Colors
	slotColor := colors.WindowBody
	switch {
	case entry.display.Level > 0:
		slotColor = colors.Button
	}
	if entry.canStage {
		slotColor = colors.ButtonHover
	}
	if entry.staged > 0 {
		slotColor = colors.ButtonDown
	}
	if highlighted {
		// The hovered skill and its whole prerequisite chain.
		slotColor = colors.SkillRequired
	}
	canvas.DrawRoundRect(slot, slotColor, skillGridSlotRadius)
	outline := colors.FooterLine
	outline.A *= skillGridOutlineAlpha
	outlineWidth := float32(1)
	switch {
	case prerequisite:
		outline, outlineWidth = skillGridPrereqOutline, skillGridPrereqOutlineWidth*w.cellScale()
	case entry.staged > 0 || entry.canStage:
		outline, outlineWidth = colors.InputFocus, skillGridFocusWidth*w.cellScale()
	case entry.quest:
		outline = colors.LabelText
	}
	canvas.StrokeRoundRect(slot, outline, skillGridSlotRadius, outlineWidth)

	textColor := colors.Text
	if entry.display.Level <= 0 {
		textColor = colors.MutedText
	}
	w.drawName(canvas, cell, slot, entry.name, textColor)
	if entry.icon != nil {
		inset := slot.Width() * skillGridIconInset / skillGridSlotSize
		iconBounds := geometry.NewRect(slot.Min.X+inset, slot.Min.Y+inset, slot.Width()-inset*2, slot.Height()-inset*2)
		drawFittedImage(canvas, entry.icon, iconBounds)
		if w.cfg.cooldown != nil {
			if cd, ok := w.cfg.cooldown(entry.skill.ID); ok {
				drawSkillCooldownOverlay(canvas, iconBounds, cd)
			}
		}
	}
	if entry.rankUp {
		w.drawRankBadge(canvas, slot)
	}
	if prerequisite {
		w.drawRequiredLevel(canvas, cell, requiredLevel, entry.display.Level >= requiredLevel)
		return
	}
	w.drawLevel(canvas, cell, entry, textColor, hovered)
}

// drawRankBadge puts the + badge over the bottom-right corner of the icon.
func (w *skillGridWidget) drawRankBadge(canvas widget.Canvas, slot geometry.Rect) {
	badge := skillGridRankBadgeBounds(slot, w.cellScale())
	radius := badge.Width() / 2
	canvas.DrawRoundRect(badge, skillGridRankBadgeColor, radius)
	canvas.StrokeRoundRect(badge, skillGridRankBadgeBorder, radius, 1)
	inset := skillGridRankBadgePlusInset * w.cellScale()
	width := skillGridRankBadgePlusWidth * w.cellScale()
	center := badge.Center()
	canvas.DrawLine(geometry.Pt(badge.Min.X+inset, center.Y), geometry.Pt(badge.Max.X-inset, center.Y), skillGridRankBadgePlusColor, width)
	canvas.DrawLine(geometry.Pt(center.X, badge.Min.Y+inset), geometry.Pt(center.X, badge.Max.Y-inset), skillGridRankBadgePlusColor, width)
}

// skillGridRankBadgeBounds is the + badge, overlapping the slot's bottom-right
// corner by the configured offsets.
func skillGridRankBadgeBounds(slot geometry.Rect, scale float32) geometry.Rect {
	size := skillGridRankBadgeSize * scale
	return geometry.NewRect(
		slot.Max.X+skillGridRankBadgeOffsetX*scale-size,
		slot.Max.Y+skillGridRankBadgeOffsetY*scale-size,
		size,
		size,
	)
}

// drawRequiredLevel replaces the level line of a prerequisite of the hovered
// skill with the level it needs: in the prerequisite colour while it falls
// short, in the focus colour once it is met.
func (w *skillGridWidget) drawRequiredLevel(canvas widget.Canvas, cell geometry.Rect, level int, met bool) {
	color := skillGridPrereqText
	if met {
		color = rotheme.Default.Colors.InputFocus
	}
	levelInset := cell.Width() * skillGridNameInsetX / float32(skillGridCellW)
	rotheme.DrawText(
		canvas,
		fmt.Sprintf("Needs Lv %d", level),
		geometry.NewRect(cell.Min.X+levelInset, cell.Max.Y-cell.Height()*skillGridLevelInsetY/float32(skillGridCellH), cell.Width()-levelInset*2, cell.Height()*skillGridLevelH/float32(skillGridCellH)),
		rotheme.Default.Typography.TextSize,
		color,
		true,
		widget.TextAlignCenter,
	)
}

// drawName writes the full skill name under the icon, wrapped over up to
// skillGridNameLines lines instead of cut to a few letters.
func (w *skillGridWidget) drawName(canvas widget.Canvas, cell, slot geometry.Rect, name string, color widget.Color) {
	if name == "" {
		return
	}
	scale := w.cellScale()
	inset := skillGridNameInsetX * scale
	width := cell.Width() - inset*2
	lines := skillGridWrapName(canvas, name, width, rotheme.Default.Typography.TextSize, skillGridNameLines)
	lineH := skillGridNameH * scale / float32(maxInt(1, skillGridNameLines))
	top := slot.Max.Y + skillGridNameGap*scale
	for i, line := range lines {
		rotheme.DrawText(canvas, line, geometry.NewRect(cell.Min.X+inset, top+float32(i)*lineH, width, lineH),
			rotheme.Default.Typography.TextSize, color, false, widget.TextAlignCenter)
	}
}

// skillGridWrapName breaks name into at most maxLines lines that each fit
// width. Words wider than a line are split; text that still does not fit ends
// in an ellipsis on the last line.
func skillGridWrapName(canvas widget.Canvas, name string, width, size float32, maxLines int) []string {
	if maxLines < 1 {
		maxLines = 1
	}
	fits := func(text string) bool {
		return rotheme.MeasureText(canvas, text, size, false) <= width
	}
	words := strings.Fields(name)
	var lines []string
	current := ""
	for len(words) > 0 {
		word := words[0]
		candidate := word
		if current != "" {
			candidate = current + " " + word
		}
		if fits(candidate) {
			current = candidate
			words = words[1:]
			continue
		}
		if current == "" {
			// A single word wider than the line: take as many runes as fit.
			cut := 1
			for cut < utf8.RuneCountInString(word) && fits(string([]rune(word)[:cut+1])) {
				cut++
			}
			runes := []rune(word)
			current = string(runes[:cut])
			words[0] = string(runes[cut:])
			if words[0] == "" {
				words = words[1:]
			}
		}
		lines = append(lines, current)
		current = ""
		if len(lines) == maxLines {
			break
		}
	}
	if current != "" && len(lines) < maxLines {
		lines = append(lines, current)
		current = ""
	}
	if len(words) > 0 || current != "" {
		// More text than lines: end the last line with an ellipsis.
		rest := strings.Join(append([]string{lines[len(lines)-1]}, words...), " ")
		runes := []rune(rest)
		for len(runes) > 1 && !fits(string(runes)+"...") { // theme:ok ellipsis text
			runes = runes[:len(runes)-1]
		}
		lines[len(lines)-1] = strings.TrimSpace(string(runes)) + "..." // theme:ok ellipsis text
	}
	return lines
}

func (w *skillGridWidget) drawLevel(canvas widget.Canvas, cell geometry.Rect, entry skillGridEntry, color widget.Color, hovered bool) {
	selectable, known := db.SkillLevelSelectable(entry.skill.ID)
	if !known || !selectable || entry.skill.Level <= 0 {
		levelInset := cell.Width() * skillGridNameInsetX / float32(skillGridCellW)
		if entry.staged > 0 {
			color = rotheme.Default.Colors.InputFocus
		}
		rotheme.DrawText(
			canvas,
			skillGridLevelText(entry),
			geometry.NewRect(cell.Min.X+levelInset, cell.Max.Y-cell.Height()*skillGridLevelInsetY/float32(skillGridCellH), cell.Width()-levelInset*2, cell.Height()*skillGridLevelH/float32(skillGridCellH)),
			rotheme.Default.Typography.TextSize,
			color,
			false,
			widget.TextAlignCenter,
		)
		return
	}
	level := entry.skill.Level
	if w.cfg.selectedLevel != nil {
		level = w.cfg.selectedLevel(entry.skill)
	}
	down := skillGridPartBounds(cell, skillGridPartLevelDown)
	up := skillGridPartBounds(cell, skillGridPartLevelUp)
	rotheme.DrawIconButton(canvas, down, rotheme.IconButtonLeft, hovered && w.hoveredPart == skillGridPartLevelDown, level <= 1)
	rotheme.DrawIconButton(canvas, up, rotheme.IconButtonRight, hovered && w.hoveredPart == skillGridPartLevelUp, level >= entry.skill.Level)
	rotheme.DrawText(
		canvas,
		fmt.Sprintf("%d/%d", level, entry.skill.Level),
		geometry.NewRect(down.Max.X, cell.Max.Y-cell.Height()*skillGridLevelInsetY/float32(skillGridCellH), up.Min.X-down.Max.X, cell.Height()*skillGridLevelH/float32(skillGridCellH)),
		rotheme.Default.Typography.TextSize,
		color,
		false,
		widget.TextAlignCenter,
	)
}

// skillGridLevelText is the line under a skill name: the level over the
// maximum, "Quest" for a quest skill that is not learned yet.
func skillGridLevelText(entry skillGridEntry) string {
	level := entry.display.Level
	switch {
	case entry.quest && level <= 0:
		return "Quest"
	case entry.maxLevel > 0:
		return fmt.Sprintf("Lv %d/%d", level, entry.maxLevel)
	default:
		return fmt.Sprintf("Lv %d", level)
	}
}

func (w *skillGridWidget) Event(ctx widget.Context, e event.Event) bool {
	mouse, ok := e.(*event.MouseEvent)
	if !ok {
		return false
	}
	position := w.positionAt(mouse.Position)
	entry, occupied := w.entryAtPosition(position)
	part := skillGridPartCell
	if occupied {
		part = skillGridHitPart(entry, w.cellBounds(position), mouse.Position)
	}
	switch mouse.MouseType {
	case event.MouseEnter, event.MouseMove, event.MouseDrag:
		w.dragFrom(mouse)
		w.setHover(ctx, position, part, occupied)
		if occupied {
			ctx.SetCursor(widget.CursorPointer)
			if w.cfg.onHover != nil {
				w.cfg.onHover(entry.skill, int(mouse.GlobalPosition.X), int(mouse.GlobalPosition.Y))
			}
		} else {
			ctx.SetCursor(widget.CursorDefault)
			if w.cfg.onLeave != nil {
				w.cfg.onLeave()
			}
		}
		return true
	case event.MouseLeave:
		w.dragFrom(mouse)
		w.setHover(ctx, -1, skillGridPartCell, false)
		ctx.SetCursor(widget.CursorDefault)
		if w.cfg.onLeave != nil {
			w.cfg.onLeave()
		}
		return false
	case event.MousePress:
		return w.press(ctx, mouse, position, part, entry, occupied)
	case event.MouseRelease:
		return w.release(mouse, position, entry, occupied)
	}
	return true
}

// press handles a mouse button going down. A right press examines the skill.
// A left press on the level arrows acts at once; anywhere else on a skill it
// waits for the release (a click) or for the mouse to move (a drag to the
// shortcut bar).
func (w *skillGridWidget) press(ctx widget.Context, mouse *event.MouseEvent, position int, part skillGridPart, entry skillGridEntry, occupied bool) bool {
	w.pressPosition = -1
	w.pressShift = false
	if !occupied {
		return true
	}
	switch mouse.Button {
	case event.ButtonRight:
		if w.cfg.onExamine != nil {
			w.cfg.onExamine(entry.skill, int(mouse.GlobalPosition.X), int(mouse.GlobalPosition.Y))
		}
		return true
	case event.ButtonLeft:
	default:
		return true
	}
	switch part {
	case skillGridPartLevelDown:
		w.adjustLevel(ctx, position, entry.skill, -1)
	case skillGridPartLevelUp:
		w.adjustLevel(ctx, position, entry.skill, 1)
	default:
		w.pressPosition = position
		w.pressPoint = mouse.Position
		w.pressDragged = false
		w.pressShift = mouse.Modifiers().Has(event.ModShift)
	}
	return true
}

// dragFrom starts a drag once the mouse has moved far enough from a left press
// on a learned skill.
func (w *skillGridWidget) dragFrom(mouse *event.MouseEvent) {
	if w.pressPosition < 0 || w.pressDragged || w.pressShift {
		return
	}
	dx := mouse.Position.X - w.pressPoint.X
	dy := mouse.Position.Y - w.pressPoint.Y
	distance := skillGridDragDistance * w.cellScale()
	if dx*dx+dy*dy < distance*distance {
		return
	}
	w.pressDragged = true
	entry, ok := w.entryAtPosition(w.pressPosition)
	if ok && entry.skill.Level > 0 && w.cfg.onDragStart != nil {
		w.cfg.onDragStart(entry.skill)
	}
}

// release ends a left press. Released on the cell it started on without a
// drag, it is a click: it stages a point when the skill can take one (with any
// prerequisites it is missing), and otherwise it counts towards a double click
// that uses the skill. A Shift click goes the other way: it takes a staged
// point back, or with nothing staged offers to unlearn a point of a learned
// skill when the server supports that.
func (w *skillGridWidget) release(mouse *event.MouseEvent, position int, entry skillGridEntry, occupied bool) bool {
	pressed := w.pressPosition
	dragged := w.pressDragged
	shift := w.pressShift || mouse.Modifiers().Has(event.ModShift)
	w.pressPosition = -1
	w.pressDragged = false
	w.pressShift = false
	if mouse.Button != event.ButtonLeft || !occupied || pressed != position || dragged {
		return true
	}
	if shift {
		switch {
		case entry.staged > 0:
			if w.cfg.onUnstage != nil {
				w.cfg.onUnstage(entry.skill)
			}
		case entry.skill.Level > 0 && w.cfg.onUnlearn != nil && w.cfg.canUnlearn != nil && w.cfg.canUnlearn():
			w.cfg.onUnlearn(entry.skill)
		}
		return true
	}
	if entry.canStage && w.cfg.onStage != nil {
		w.cfg.onStage(entry.skill)
		return true
	}
	if w.cfg.onPress != nil {
		w.cfg.onPress(entry.skill)
	}
	return true
}

func (w *skillGridWidget) adjustLevel(ctx widget.Context, position int, skill session.Skill, delta int) {
	if w.cfg.onAdjustLevel == nil || w.cfg.selectedLevel == nil || delta == 0 {
		return
	}
	before := w.cfg.selectedLevel(skill)
	after := w.cfg.onAdjustLevel(skill, delta)
	if before == after {
		return
	}
	w.SetNeedsRedraw(true)
	ctx.InvalidateRect(w.cellBounds(position))
}

func (w *skillGridWidget) setHover(ctx widget.Context, position int, part skillGridPart, occupied bool) {
	if !occupied {
		position = -1
		part = skillGridPartCell
	}
	if w.hoveredPosition == position && w.hoveredPart == part {
		return
	}
	old := w.hoveredPosition
	oldLevels := w.requiredLevels
	w.hoveredPosition = position
	w.hoveredPart = part
	if old != position {
		w.requiredLevels = nil
		if entry, ok := w.entryAtPosition(position); ok {
			w.requiredLevels = skillGridRequirements(w.cfg.job, entry.skill.ID)
		}
	}
	w.SetNeedsRedraw(true)
	dirty := make(map[int]bool)
	for _, entry := range w.cfg.entries {
		oldLevel, wasHighlighted := oldLevels[entry.skill.ID]
		level, highlighted := w.requiredLevels[entry.skill.ID]
		if entry.position == old || entry.position == position || wasHighlighted != highlighted || oldLevel != level {
			dirty[entry.position] = true
		}
	}
	// An arrow changes weight when the hover starts or stops using it, and it
	// crosses the cells between its two ends.
	for _, link := range w.links {
		_, wasFrom := oldLevels[link.skillFrom]
		_, wasTo := oldLevels[link.skillTo]
		_, isFrom := w.requiredLevels[link.skillFrom]
		_, isTo := w.requiredLevels[link.skillTo]
		if (wasFrom && wasTo) != (isFrom && isTo) {
			for _, cell := range w.linkCells(link) {
				dirty[cell] = true
			}
		}
	}
	positions := make([]int, 0, len(dirty))
	for cell := range dirty {
		positions = append(positions, cell)
	}
	sort.Ints(positions)
	for _, cell := range positions {
		ctx.InvalidateRect(w.cellBounds(cell))
	}
}

// resetHover forgets the hovered cell and any press, for when a modal opens
// over the grid and the mouse leaves without the grid seeing it.
func (w *skillGridWidget) resetHover() {
	w.hoveredPosition = -1
	w.hoveredPart = skillGridPartCell
	w.requiredLevels = nil
	w.pressPosition = -1
	w.pressDragged = false
	w.pressShift = false
	w.SetNeedsRedraw(true)
}

// linkCrossesSkills reports whether an arrow passes through a cell that holds
// a skill other than its two ends.
func (w *skillGridWidget) linkCrossesSkills(link skillGridLink) bool {
	for _, cell := range w.linkCells(link) {
		if cell == link.from || cell == link.to {
			continue
		}
		if _, occupied := w.entryAtPosition(cell); occupied {
			return true
		}
	}
	return false
}

// linkCells lists the grid positions an arrow runs through: the row of the
// required skill up to the dependent's column boundary, then the column.
func (w *skillGridWidget) linkCells(link skillGridLink) []int {
	fromRow, toRow := link.from/skillGridColumns, link.to/skillGridColumns
	fromCol, toCol := link.from%skillGridColumns, link.to%skillGridColumns
	var cells []int
	step := 1
	if toCol < fromCol {
		step = -1
	}
	for col := fromCol; col != toCol+step; col += step {
		cells = append(cells, fromRow*skillGridColumns+col)
	}
	step = 1
	if toRow < fromRow {
		step = -1
	}
	for row := fromRow + step; row != toRow+step; row += step {
		cells = append(cells, row*skillGridColumns+toCol)
	}
	return cells
}

// Include the hovered skill at level zero, so it is highlighted without a badge.
// Visiting each skill once also handles shared prerequisites and cycles safely.
func skillGridRequirements(job int, skillID uint16) map[uint16]int {
	levels := map[uint16]int{skillID: 0}
	var visit func(uint16)
	visit = func(id uint16) {
		for _, requirement := range db.SkillRequirementsForJob(job, id) {
			level, visited := levels[requirement.SkillID]
			levels[requirement.SkillID] = max(level, requirement.Level)
			if !visited {
				visit(requirement.SkillID)
			}
		}
	}
	visit(skillID)
	levels[skillID] = 0
	return levels
}

func skillGridHitPart(entry skillGridEntry, cell geometry.Rect, point geometry.Point) skillGridPart {
	selectable, known := db.SkillLevelSelectable(entry.skill.ID)
	if !known || !selectable || entry.skill.Level <= 0 {
		return skillGridPartCell
	}
	if skillGridPartBounds(cell, skillGridPartLevelDown).Contains(point) {
		return skillGridPartLevelDown
	}
	if skillGridPartBounds(cell, skillGridPartLevelUp).Contains(point) {
		return skillGridPartLevelUp
	}
	return skillGridPartCell
}

func skillGridSlotBounds(cell geometry.Rect) geometry.Rect {
	slot := cell.Width() * skillGridSlotSize / float32(skillGridCellW)
	if slot > cell.Width() {
		slot = cell.Width()
	}
	if slot < 1 {
		slot = 1
	}
	top := cell.Height() * skillGridSlotTop / float32(skillGridCellH)
	return geometry.NewRect(
		cell.Min.X+(cell.Width()-slot)/2,
		cell.Min.Y+top,
		slot,
		slot,
	)
}

func skillGridPartBounds(cell geometry.Rect, part skillGridPart) geometry.Rect {
	switch part {
	case skillGridPartLevelDown:
		size := cell.Height() * float32(rotheme.IconButtonSize) / float32(skillGridCellH)
		return geometry.NewRect(cell.Min.X+1, cell.Max.Y-size, size, size)
	case skillGridPartLevelUp:
		size := cell.Height() * float32(rotheme.IconButtonSize) / float32(skillGridCellH)
		return geometry.NewRect(cell.Max.X-size-1, cell.Max.Y-size, size, size)
	default:
		return cell
	}
}

func (w *skillGridWidget) cellBounds(position int) geometry.Rect {
	bounds := w.Bounds()
	col := position % skillGridColumns
	row := position / skillGridColumns
	cellW, cellH := w.laidW, w.laidH
	if cellW <= 0 {
		cellW = float32(skillGridCellW)
	}
	if cellH <= 0 {
		cellH = float32(skillGridCellH)
	}
	return geometry.NewRect(
		bounds.Min.X+float32(col)*cellW,
		bounds.Min.Y+float32(row)*cellH,
		cellW,
		cellH,
	)
}

func (w *skillGridWidget) positionAt(point geometry.Point) int {
	local := point.Sub(w.Bounds().Min)
	cellW, cellH := w.laidW, w.laidH
	if cellW <= 0 {
		cellW = float32(skillGridCellW)
	}
	if cellH <= 0 {
		cellH = float32(skillGridCellH)
	}
	if local.X < 0 || local.Y < 0 || local.X >= float32(skillGridColumns)*cellW || local.Y >= float32(w.totalRows())*cellH {
		return -1
	}
	return int(local.Y/cellH)*skillGridColumns + int(local.X/cellW)
}

func (w *skillGridWidget) entryAtPosition(position int) (skillGridEntry, bool) {
	index, ok := w.entryByPosition[position]
	if !ok || index < 0 || index >= len(w.cfg.entries) {
		return skillGridEntry{}, false
	}
	return w.cfg.entries[index], true
}

func (w *skillGridWidget) totalRows() int {
	return maxInt(skillGridMinRows, w.rows)
}

func (w *skillGridWidget) visibleRows(canvas widget.Canvas) (int, int) {
	clip := canvas.ClipBounds()
	if clip.IsEmpty() {
		return 0, 0
	}
	offset := canvas.TransformOffset()
	localTop := clip.Min.Y - offset.Y
	localBottom := clip.Max.Y - offset.Y
	cellH := w.laidH
	if cellH <= 0 {
		cellH = float32(skillGridCellH)
	}
	if localBottom <= 0 || localTop >= float32(w.totalRows())*cellH {
		return 0, 0
	}
	start := maxInt(0, int(localTop/cellH))
	end := minInt(w.totalRows(), int(localBottom/cellH)+1)
	return start, maxInt(start, end)
}

func (w *SkillWindow) skillGridEntries(ctx Context, assets AssetProvider) []skillGridEntry {
	w.ensureSkillView(ctx)
	skills := w.activeSkills()
	positions := skillGridPositions(ctx.Resources, selectedJob(ctx.Session), w.tab, skills)
	planner := w.planner(ctx)
	plan := w.currentPlan(planner)
	entries := make([]skillGridEntry, 0, len(skills))
	for _, skill := range skills {
		next, canStage := planner.stage(plan, skill.ID)
		rankUp := canStage && planner.cost(next) == planner.cost(plan)+1
		entries = append(entries, skillGridEntry{
			position: positions[skill.ID],
			skill:    skill,
			display:  w.skillWithPending(skill),
			name:     skillDisplayName(ctx.Resources, skill),
			icon:     w.skillIconImage(ctx, assets, skill),
			canStage: canStage,
			rankUp:   rankUp,
			staged:   w.pendingFor(skill.ID),
			quest:    planner.quest(skill.ID),
			maxLevel: planner.cap(skill.ID),
		})
	}
	return entries
}

func skillGridPositions(manager *res.Manager, job, tab int, skills []session.Skill) map[uint16]int {
	desired := make(map[uint16]bool, len(skills))
	for _, skill := range skills {
		desired[skill.ID] = true
	}
	positions := make(map[uint16]int, len(skills))
	if layout, ok := db.SkillTreeLayout(job, tab+1); ok && tab != skillTabEtc {
		for id, position := range layout {
			if desired[id] && position >= 0 {
				positions[id] = position
			}
		}
	} else if manager != nil && tab != skillTabEtc {
		for _, layoutJob := range db.SkillTreeLayoutJobs(job, tab+1) {
			layout, ok := manager.SkillTreePositions(layoutJob)
			if !ok {
				continue
			}
			for skillID, position := range layout {
				id := uint16(skillID)
				if desired[id] && position >= 0 {
					positions[id] = position
				}
			}
		}
	}

	occupied := make(map[int]bool, len(skills))
	for _, skill := range skills {
		if position, ok := positions[skill.ID]; ok && !occupied[position] {
			occupied[position] = true
			continue
		}
		delete(positions, skill.ID)
	}
	next := 0
	for _, skill := range skills {
		if _, ok := positions[skill.ID]; ok {
			continue
		}
		for occupied[next] {
			next++
		}
		positions[skill.ID] = next
		occupied[next] = true
		next++
	}
	return positions
}

func (w *SkillWindow) skillGridAtMouse(mouseX, mouseY int) (session.Skill, bool) {
	if w.grid == nil {
		return session.Skill{}, false
	}
	scale := w.elementScale()
	x := w.x + scaleInt(skillTabRailW+verticalTabDividerW, scale)
	y := w.y + scaleInt(ROWindowTitleHeight, scale)
	cellW := scaleInt(skillGridCellW, scale)
	if cellW < 1 {
		cellW = 1
	}
	if !pointInRect(mouseX, mouseY, x, y, scaleInt(skillGridColumns*skillGridCellW, scale), scaleInt(skillGridViewH, scale)) {
		return session.Skill{}, false
	}
	col := (mouseX - x) / cellW
	row := int((float32(mouseY-y) + w.ensureScrollSignal().Get()) / scaleF(float32(skillGridCellH), scale))
	entry, ok := w.grid.entryAtPosition(row*skillGridColumns + col)
	return entry.skill, ok
}

func selectedJob(s *session.Session) int {
	if s == nil {
		return db.JobNovice
	}
	return int(s.Selected.Job)
}
