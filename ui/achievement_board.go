package ui

import (
	"fmt"
	"strings"

	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/ui/rotheme"
)

// achievementBoard draws and hit-tests the whole achievement body. Layout
// stores the scale so Event (where ContentScale is 1) hits the same rects
// Draw painted after a resize.
type achievementBoard struct {
	widget.WidgetBase
	win    *AchievementWindow
	scale  float32
	hover  achievementHit
	mouse  geometry.Point // design coords, for the reward tooltip
	drag   bool
	origin geometry.Point
}

type achievementHitKind int

const (
	achievementHitNone achievementHitKind = iota
	achievementHitMajor
	achievementHitMinor
	achievementHitFilter
	achievementHitRow
	achievementHitScrollbar
	achievementHitRewardTitle
	achievementHitRewardBuff
	achievementHitRewardItem
	achievementHitClaim
)

type achievementHit struct {
	kind  achievementHitKind
	index int
}

func newAchievementBoard(win *AchievementWindow) *achievementBoard {
	b := &achievementBoard{win: win, scale: 1}
	b.SetVisible(true)
	b.SetEnabled(true)
	return b
}

func (b *achievementBoard) view() *achievementView { return &b.win.view }

// Content lists the visible strings so label walks in tests can find them.
func (b *achievementBoard) Content() string {
	v := b.view()
	var parts []string
	for _, m := range v.majors {
		parts = append(parts, m.name)
	}
	if v.major == 0 {
		for _, c := range v.cats {
			parts = append(parts, fmt.Sprintf("%s %d/%d", c.name, c.done, c.total))
		}
		for _, r := range v.recent {
			parts = append(parts, r.title)
		}
	} else {
		parts = append(parts, fmt.Sprintf("%s (%d/%d)", v.catName, v.catDone, v.catTotal))
		for _, r := range v.rows {
			parts = append(parts, r.title)
		}
		if v.detail != nil {
			parts = append(parts, v.detail.goals...)
		}
	}
	return strings.Join(parts, "\n")
}

func (b *achievementBoard) Layout(ctx widget.Context, constraints geometry.Constraints) geometry.Size {
	s := rotheme.ContentScale()
	designW, designH := float32(achievementBodyW()), float32(achievementBodyH())
	size := constraints.Constrain(geometry.Sz(designW*s, designH*s))
	scale := min(size.Width/designW, size.Height/designH)
	if scale <= 0 {
		scale = 1
	}
	b.scale = scale
	b.SetBounds(geometry.FromPointSize(b.Position(), size))
	return size
}

// --- geometry (design pixels, body-local) ----------------------------------

func achRect(x, y, w, h int) geometry.Rect {
	return geometry.NewRect(float32(x), float32(y), float32(w), float32(h))
}

func achievementHeaderRect() geometry.Rect {
	return achRect(achievementPad, achievementPad, achievementBodyW()-achievementPad*2, achievementHeaderH)
}

func achievementPaneTop() int { return achievementPad + achievementHeaderH + achievementGap }

func achievementSidebarRect() geometry.Rect {
	return achRect(achievementPad, achievementPaneTop(), achievementSidebarW, achievementPaneH)
}

func achievementPaneRect() geometry.Rect {
	return achRect(achievementPad+achievementSidebarW+achievementGap, achievementPaneTop(), achievementPaneW, achievementPaneH)
}

func achievementListRect() geometry.Rect {
	p := achievementPaneRect()
	return geometry.NewRect(p.Min.X, p.Min.Y, float32(achievementListW-achievementScrollbarW), p.Height())
}

func achievementScrollbarRect() geometry.Rect {
	l := achievementListRect()
	return geometry.NewRect(l.Max.X, l.Min.Y, float32(achievementScrollbarW), l.Height())
}

func achievementDetailRect() geometry.Rect {
	p := achievementPaneRect()
	return geometry.NewRect(p.Min.X+float32(achievementListW), p.Min.Y, p.Width()-float32(achievementListW), p.Height())
}

// sidebarTabs returns the major and minor tab rects in rail order.
type achievementTab struct {
	rect  geometry.Rect
	hit   achievementHit
	label string
	minor bool
}

func (v *achievementView) sidebarTabs() []achievementTab {
	rail := achievementSidebarRect()
	y := rail.Min.Y
	var tabs []achievementTab
	for i, m := range v.majors {
		tabs = append(tabs, achievementTab{rect: geometry.NewRect(rail.Min.X, y, rail.Width(), float32(achievementTabH)), hit: achievementHit{achievementHitMajor, i}, label: m.name})
		y += float32(achievementTabH)
		if m.id != v.major {
			continue
		}
		for j, name := range m.minors {
			tabs = append(tabs, achievementTab{rect: geometry.NewRect(rail.Min.X, y, rail.Width(), float32(achievementSubTabH)), hit: achievementHit{achievementHitMinor, j}, label: name, minor: true})
			y += float32(achievementSubTabH)
		}
	}
	return tabs
}

func achievementFilterRect(i int) geometry.Rect {
	h := achievementHeaderRect()
	rowH := (h.Height() - float32(achievementHeaderInset*2)) / float32(len(achievementFilterOrder))
	return geometry.NewRect(h.Min.X+float32(achievementFilterX), h.Min.Y+float32(achievementHeaderInset)+float32(i)*rowH, float32(achievementRankBarW), rowH)
}

var achievementFilterOrder = []achievementFilter{achievementFilterComplete, achievementFilterIncomplete}

func achievementRowRect(i int, scroll float32) geometry.Rect {
	l := achievementListRect()
	return geometry.NewRect(l.Min.X, l.Min.Y+float32(i*achievementRowH)-scroll, l.Width(), float32(achievementRowH))
}

func achievementMaxScroll(rows int) float32 {
	return max(0, float32(rows*achievementRowH)-achievementListRect().Height())
}

func (d *achievementDetailView) rewardSlots() []achievementTab {
	if d == nil {
		return nil
	}
	var slots []achievementTab
	if d.rewardTitle != "" {
		slots = append(slots, achievementTab{hit: achievementHit{achievementHitRewardTitle, 0}, label: d.rewardTitle})
	}
	if d.rewardBuff != "" {
		slots = append(slots, achievementTab{hit: achievementHit{achievementHitRewardBuff, 0}, label: d.rewardBuff})
	}
	if d.rewardItem != 0 {
		slots = append(slots, achievementTab{hit: achievementHit{achievementHitRewardItem, 0}, label: d.rewardName})
	}
	if len(slots) == 0 {
		return nil
	}
	detail := achievementDetailRect()
	slot := float32(achievementRewardSlot)
	gap := float32(achievementRowInset)
	total := float32(len(slots))*slot + float32(len(slots)-1)*gap
	rowTop := detail.Min.Y + float32(achievementDetailTitleH+achievementDetailDescH+achievementGoalsH)
	x := detail.Min.X + achievementHalf(detail.Width()-total)
	y := rowTop + achievementHalf(float32(achievementRewardRowH)-slot)
	for i := range slots {
		slots[i].rect = geometry.NewRect(x, y, slot, slot)
		x += slot + gap
	}
	return slots
}

func achievementClaimRect() geometry.Rect {
	d := achievementDetailRect()
	w, h := float32(achievementClaimW), float32(achievementClaimH)
	return geometry.NewRect(d.Min.X+achievementHalf(d.Width()-w), d.Max.Y-float32(achievementClaimBottom)-h, w, h)
}

// hitAt maps a design-space point to the element under it.
func (b *achievementBoard) hitAt(p geometry.Point) achievementHit {
	v := b.view()
	for _, tab := range v.sidebarTabs() {
		if tab.rect.Contains(p) {
			return tab.hit
		}
	}
	if v.major == 0 {
		return achievementHit{}
	}
	for i := range achievementFilterOrder {
		if achievementFilterRect(i).Contains(p) {
			return achievementHit{achievementHitFilter, i}
		}
	}
	if achievementScrollbarRect().Contains(p) {
		return achievementHit{kind: achievementHitScrollbar}
	}
	if list := achievementListRect(); list.Contains(p) {
		for i := range v.rows {
			if achievementRowRect(i, b.win.scroll).Contains(p) {
				return achievementHit{achievementHitRow, i}
			}
		}
		return achievementHit{}
	}
	if v.detail != nil {
		for _, slot := range v.detail.rewardSlots() {
			if slot.rect.Contains(p) {
				return slot.hit
			}
		}
		if v.detail.canClaim && achievementClaimRect().Contains(p) {
			return achievementHit{kind: achievementHitClaim}
		}
	}
	return achievementHit{}
}

// --- events -----------------------------------------------------------------

func (b *achievementBoard) design(p geometry.Point) geometry.Point {
	local := p.Sub(b.Bounds().Min)
	s := b.scale
	if s <= 0 {
		s = 1
	}
	return geometry.Pt(local.X/s, local.Y/s)
}

func (b *achievementBoard) Event(ctx widget.Context, e event.Event) bool {
	switch ev := e.(type) {
	case *event.WheelEvent:
		v := b.view()
		if v.major == 0 || !achievementPaneRect().Contains(b.design(ev.Position)) {
			return false
		}
		b.setScroll(ctx, b.win.scroll+ev.Delta.Y*float32(achievementScrollStep))
		return true
	case *event.MouseEvent:
		p := b.design(ev.Position)
		switch ev.MouseType {
		case event.MouseEnter, event.MouseMove:
			b.mouse = p
			hit := b.hitAt(p)
			if hit != b.hover {
				b.hover = hit
				b.invalidate(ctx)
			}
			if hit.kind != achievementHitNone {
				ctx.SetCursor(widget.CursorPointer)
			} else {
				ctx.SetCursor(widget.CursorDefault)
			}
			return true
		case event.MouseDrag:
			if b.drag {
				b.scrollToPointer(ctx, p)
			}
			return true
		case event.MouseLeave:
			if b.hover.kind != achievementHitNone {
				b.hover = achievementHit{}
				b.invalidate(ctx)
			}
			ctx.SetCursor(widget.CursorDefault)
			return false
		case event.MouseRelease:
			b.drag = false
			return true
		case event.MousePress:
			hit := b.hitAt(p)
			if ev.Button == event.ButtonRight {
				if hit.kind == achievementHitRewardItem {
					if d := b.view().detail; d != nil {
						b.win.requestItemInfo(d.rewardItem, int(ev.GlobalPosition.X), int(ev.GlobalPosition.Y))
					}
				}
				return true
			}
			if ev.Button != event.ButtonLeft {
				return true
			}
			b.press(ctx, hit, p)
			return true
		}
		return true
	}
	return false
}

func (b *achievementBoard) press(ctx widget.Context, hit achievementHit, p geometry.Point) {
	v := b.view()
	switch hit.kind {
	case achievementHitMajor:
		b.win.selectMajor(v.majors[hit.index].id)
	case achievementHitMinor:
		b.win.selectMinor(hit.index)
	case achievementHitFilter:
		b.win.toggleFilter(achievementFilterOrder[hit.index])
	case achievementHitRow:
		b.win.selectRow(v.rows[hit.index].id)
	case achievementHitScrollbar:
		b.drag = true
		b.scrollToPointer(ctx, p)
		return
	case achievementHitClaim:
		b.win.claimSelected()
		return
	default:
		return
	}
	b.hover = b.hitAt(p)
	b.invalidate(ctx)
}

func (b *achievementBoard) scrollToPointer(ctx widget.Context, p geometry.Point) {
	track := achievementScrollbarRect()
	maxScroll := achievementMaxScroll(len(b.view().rows))
	if track.Height() <= 0 || maxScroll <= 0 {
		return
	}
	ratio := (p.Y - track.Min.Y) / track.Height()
	b.setScroll(ctx, ratio*maxScroll)
}

func (b *achievementBoard) setScroll(ctx widget.Context, scroll float32) {
	scroll = max(0, min(scroll, achievementMaxScroll(len(b.view().rows))))
	if scroll == b.win.scroll {
		return
	}
	b.win.scroll = scroll
	b.hover = achievementHit{}
	b.invalidate(ctx)
}

func (b *achievementBoard) invalidate(ctx widget.Context) {
	b.SetNeedsRedraw(true)
	if ctx != nil {
		ctx.InvalidateRect(b.Bounds())
	}
}

func (b *achievementBoard) Children() []widget.Widget { return nil }

// --- drawing ----------------------------------------------------------------

// at converts a design rect to canvas coordinates.
func (b *achievementBoard) at(r geometry.Rect) geometry.Rect {
	s := b.scale
	return geometry.NewRect(b.origin.X+r.Min.X*s, b.origin.Y+r.Min.Y*s, r.Width()*s, r.Height()*s)
}

func (b *achievementBoard) Draw(ctx widget.Context, canvas widget.Canvas) {
	if !b.IsVisible() {
		return
	}
	b.origin = b.Bounds().Min
	v := b.view()
	colors := rotheme.Default.Colors
	canvas.DrawRect(b.Bounds(), colors.WindowBody)
	b.drawHeader(canvas, v)
	b.drawSidebar(canvas, v)
	if v.major == 0 {
		b.drawSummary(canvas, v)
		return
	}
	b.drawList(canvas, v)
	b.drawDetail(canvas, v)
}

func (b *achievementBoard) radius() float32 { return achievementRadius * b.scale }

func (b *achievementBoard) panel(canvas widget.Canvas, r geometry.Rect, fill widget.Color) {
	rect := b.at(r)
	canvas.DrawRoundRect(rect, fill, b.radius())
	canvas.StrokeRoundRect(rect, rotheme.Default.Colors.WindowBorder, b.radius(), 1)
}

func (b *achievementBoard) text(canvas widget.Canvas, s string, r geometry.Rect, size float32, color widget.Color, bold bool, align widget.TextAlign) {
	rect := b.at(r)
	s = ellipsizeTextWidth(s, rect.Width(), func(t string) float32 { return rotheme.MeasureText(canvas, t, size, bold) })
	rotheme.DrawText(canvas, s, rect, size, color, bold, align)
}

// bar draws a framed progress bar: track, fill and border.
func (b *achievementBoard) bar(canvas widget.Canvas, r geometry.Rect, ratio float64) {
	rect := b.at(r)
	radius := min(b.radius(), achievementHalf(rect.Height()))
	canvas.DrawRoundRect(rect, rotheme.Default.Colors.WindowBody, radius)
	if ratio > 0 {
		fillW := max(1, rect.Width()*float32(clampUnit(ratio)))
		canvas.PushClipRoundRect(rect, radius)
		canvas.DrawRect(geometry.NewRect(rect.Min.X, rect.Min.Y, fillW, rect.Height()), Color(achievementBarFillColor))
		canvas.PopClip()
	}
	canvas.StrokeRoundRect(rect, rotheme.Default.Colors.ButtonBorder, radius, 1)
}

// badge draws the round category mark of the summary gauges and the header.
func (b *achievementBoard) badge(canvas widget.Canvas, center geometry.Point, radius float32, label string) {
	c := geometry.Pt(b.origin.X+center.X*b.scale, b.origin.Y+center.Y*b.scale)
	r := radius * b.scale
	canvas.DrawCircle(c, r, rotheme.Default.Colors.WindowBorder)
	canvas.StrokeCircle(c, r, rotheme.Default.Colors.ButtonBorder, 1)
	box := geometry.NewRect(c.X-r, c.Y-r, r+r, r+r)
	rotheme.DrawText(canvas, label, box, rotheme.Default.Typography.TextSize, rotheme.Default.Colors.WindowBody, true, widget.TextAlignCenter)
}

func achievementInitial(name string) string {
	for _, r := range name {
		return strings.ToUpper(string(r))
	}
	return ""
}

func ratioOf(done, total int) float64 {
	if total <= 0 {
		return 0
	}
	return float64(done) / float64(total)
}

func (b *achievementBoard) drawHeader(canvas widget.Canvas, v *achievementView) {
	colors := rotheme.Default.Colors
	h := achievementHeaderRect()
	rect := b.at(h)
	rotheme.DrawVerticalGradientWithBottomBorder(canvas, rect, colors.WindowTitleTop, colors.WindowBody, colors.WindowBorder, b.scale)
	inset := float32(achievementHeaderInset)
	line := float32(achievementLineH)
	textGap := float32(achievementHeaderTextGap)
	mid := h.Min.Y + achievementHalf(h.Height())

	// Rank badge and rank progress.
	badgeSize := float32(achievementRankBadge)
	badge := geometry.NewRect(h.Min.X+inset, h.Min.Y+achievementHalf(h.Height()-badgeSize), badgeSize, badgeSize)
	b.panel(canvas, badge, colors.Button)
	b.text(canvas, fmt.Sprintf("%d", v.rank), badge, achievementTitleText, colors.TitleText, true, widget.TextAlignCenter)
	barX := badge.Max.X + inset
	barW := float32(achievementRankBarW)
	b.text(canvas, fmt.Sprintf("%d/%d", v.rankCur, v.rankMax), geometry.NewRect(barX, mid-line, barW, line), achievementSmallText, colors.Text, false, widget.TextAlignRight)
	b.bar(canvas, geometry.NewRect(barX, mid+textGap, barW, float32(achievementBarH)), achievementRankRatio(v.rankCur, v.rankMax))

	// Total score banner in the middle.
	bw, bh := float32(achievementScoreBannerW), float32(achievementScoreBannerH)
	banner := geometry.NewRect(h.Min.X+achievementHalf(h.Width()-bw), h.Min.Y+achievementHalf(h.Height()-bh), bw, bh)
	b.panel(canvas, banner, colors.ButtonHover)
	b.text(canvas, fmt.Sprintf("%d", v.points), banner, achievementScoreText, colors.TitleText, true, widget.TextAlignCenter)

	if v.major == 0 {
		return
	}
	// Complete / Incomplete radios.
	labels := []string{msgOr(b.win.ctx, achievementMsgComplete, "Complete"), msgOr(b.win.ctx, achievementMsgIncomplete, "Incomplete")}
	for i, filter := range achievementFilterOrder {
		row := achievementFilterRect(i)
		radio := float32(achievementRadioSize)
		center := geometry.Pt(row.Min.X+achievementHalf(radio), row.Min.Y+achievementHalf(row.Height()))
		c := geometry.Pt(b.origin.X+center.X*b.scale, b.origin.Y+center.Y*b.scale)
		r := achievementHalf(radio) * b.scale
		canvas.DrawCircle(c, r, colors.WindowBody)
		canvas.StrokeCircle(c, r, colors.ButtonBorder, 1)
		if v.filter == filter {
			canvas.DrawCircle(c, achievementHalf(r), colors.WindowBorder)
		}
		labelColor := colors.LabelText
		if b.hover == (achievementHit{achievementHitFilter, i}) {
			labelColor = colors.TitleText
		}
		b.text(canvas, labels[i], geometry.NewRect(row.Min.X+radio+inset, row.Min.Y, row.Width()-radio-inset, row.Height()), rotheme.Default.Typography.TextSize, labelColor, false, widget.TextAlignLeft)
	}

	// Category progress on the right.
	cw := float32(achievementCatProgressW)
	cx := h.Max.X - inset - cw
	icon := float32(achievementCatIconSize)
	b.badge(canvas, geometry.Pt(cx-inset-achievementHalf(icon), mid), achievementHalf(icon), achievementInitial(v.catName))
	count := fmt.Sprintf("(%d/%d)", v.catDone, v.catTotal)
	countW := rotheme.MeasureText(canvas, count, achievementSmallText, true) / b.scale
	b.text(canvas, v.catName, geometry.NewRect(cx, mid-line, cw-countW-inset, line), rotheme.Default.Typography.TextSize, colors.TitleText, true, widget.TextAlignLeft)
	b.text(canvas, count, geometry.NewRect(cx, mid-line, cw, line), achievementSmallText, colors.Text, true, widget.TextAlignRight)
	b.bar(canvas, geometry.NewRect(cx, mid+textGap, cw, float32(achievementBarH)), ratioOf(v.catDone, v.catTotal))
}

func achievementRankRatio(cur, next uint32) float64 {
	if next > 0 {
		return clampUnit(float64(cur) / float64(next))
	}
	if cur > 0 {
		return 1
	}
	return 0
}

func (b *achievementBoard) drawSidebar(canvas widget.Canvas, v *achievementView) {
	colors := rotheme.Default.Colors
	rail := achievementSidebarRect()
	b.panel(canvas, rail, colors.PanelBody)
	canvas.PushClip(b.at(rail))
	for _, tab := range v.sidebarTabs() {
		active := false
		if tab.minor {
			active = v.minor == tab.hit.index
		} else {
			active = v.majors[tab.hit.index].id == v.major
		}
		hovered := b.hover == tab.hit
		fill := colors.PanelBody
		textColor := colors.LabelText
		indent := float32(achievementTabIndent)
		size := rotheme.Default.Typography.TextSize
		switch {
		case !tab.minor && active:
			fill, textColor = colors.ButtonDown, colors.TitleText
		case !tab.minor && hovered:
			fill = colors.ButtonHover
		case tab.minor:
			fill = colors.WindowBody
			indent = float32(achievementSubTabIndnt)
			size = achievementSmallText
			if active || hovered {
				fill, textColor = colors.Button, colors.TitleText
			}
		}
		rect := b.at(tab.rect)
		if tab.minor {
			canvas.DrawRect(rect, fill)
		} else {
			rotheme.DrawVerticalGradient(canvas, rect, colors.WindowBody, fill)
		}
		canvas.DrawLine(geometry.Pt(rect.Min.X, rect.Max.Y), geometry.Pt(rect.Max.X, rect.Max.Y), colors.FooterLine, 1)
		b.text(canvas, tab.label, geometry.NewRect(tab.rect.Min.X+indent, tab.rect.Min.Y, tab.rect.Width()-indent, tab.rect.Height()), size, textColor, !tab.minor && active, widget.TextAlignLeft)
	}
	canvas.PopClip()
}

func (b *achievementBoard) drawSummary(canvas widget.Canvas, v *achievementView) {
	colors := rotheme.Default.Colors
	pane := achievementPaneRect()
	b.panel(canvas, pane, colors.WindowBody)
	inset := float32(achievementHeaderInset)

	// Total gauge panel, then the category gauge panel.
	top := geometry.NewRect(pane.Min.X+inset, pane.Min.Y+inset, pane.Width()-inset*2, float32(achievementCatTop)-inset*2)
	b.panel(canvas, top, colors.WindowBody)
	catRows := (len(v.cats) + 1) / 2
	cats := geometry.NewRect(top.Min.X, pane.Min.Y+float32(achievementCatTop)-inset, top.Width(), float32(achievementCatRowH*catRows)+inset)
	b.panel(canvas, cats, colors.PanelBody)

	total := geometry.NewRect(pane.Min.X+float32(achievementTotalX), pane.Min.Y+float32(achievementTotalY), float32(achievementTotalW), float32(achievementCatRowH))
	b.gauge(canvas, total, msgOr(b.win.ctx, achievementMsgTitle, "Achievements"), v.totalDone, v.total)
	for i, c := range v.cats {
		col, row := i%achievementCatColumns, i/achievementCatColumns
		x := pane.Min.X + float32(achievementTotalX) + float32(col*(achievementCatColW+achievementCatColGap))
		y := pane.Min.Y + float32(achievementCatTop) + float32(row*achievementCatRowH)
		b.gauge(canvas, geometry.NewRect(x, y, float32(achievementCatColW), float32(achievementCatRowH)), c.name, c.done, c.total)
	}

	// Recent completions.
	recentY := pane.Min.Y + float32(achievementRecentY)
	sep := b.at(geometry.NewRect(top.Min.X, recentY-inset, top.Width(), 0))
	canvas.DrawLine(sep.Min, geometry.Pt(sep.Max.X, sep.Min.Y), colors.FooterLine, 1)
	if len(v.recent) == 0 {
		return
	}
	line := float32(achievementLineH)
	b.text(canvas, msgOr(b.win.ctx, achievementMsgRecent, "Recent completed achievements"), geometry.NewRect(top.Min.X+inset, recentY, top.Width(), line), rotheme.Default.Typography.TextSize, colors.LabelText, true, widget.TextAlignLeft)
	rowW := float32(achievementListW - achievementScrollbarW)
	gap := float32(achievementRecentGap)
	x := pane.Min.X + achievementHalf(pane.Width()-rowW*2-gap)
	y := recentY + line + inset
	for i, row := range v.recent {
		r := geometry.NewRect(x+float32(i)*(rowW+gap), y, rowW, float32(achievementRowH))
		b.drawRow(canvas, r, row, false, false)
		b.panelStroke(canvas, r)
	}
}

func (b *achievementBoard) panelStroke(canvas widget.Canvas, r geometry.Rect) {
	canvas.StrokeRoundRect(b.at(r), rotheme.Default.Colors.WindowBorder, b.radius(), 1)
}

// gauge is a summary progress block: badge, name, done/total and a bar.
func (b *achievementBoard) gauge(canvas widget.Canvas, r geometry.Rect, name string, done, total int) {
	colors := rotheme.Default.Colors
	radius := float32(achievementOverviewIcon)
	inset := float32(achievementHeaderInset)
	line := float32(achievementLineH)
	b.badge(canvas, geometry.Pt(r.Min.X+radius, r.Min.Y+radius), radius, achievementInitial(name))
	textX := r.Min.X + radius*2 + inset
	b.text(canvas, name, geometry.NewRect(textX, r.Min.Y+radius-line, r.Max.X-textX, line), rotheme.Default.Typography.TextSize, colors.TitleText, true, widget.TextAlignLeft)
	b.text(canvas, fmt.Sprintf("%d/%d", done, total), geometry.NewRect(textX, r.Min.Y+radius-line, r.Max.X-textX, line), achievementSmallText, Color(achievementCountColor), false, widget.TextAlignRight)
	b.bar(canvas, geometry.NewRect(r.Min.X, r.Min.Y+radius*2+float32(achievementHeaderTextGap), r.Width(), float32(achievementOverviewBarH)), ratioOf(done, total))
}

func (b *achievementBoard) drawList(canvas widget.Canvas, v *achievementView) {
	colors := rotheme.Default.Colors
	list := achievementListRect()
	b.panel(canvas, achievementPaneRect(), colors.WindowBody)
	canvas.PushClip(b.at(list))
	if len(v.rows) == 0 {
		b.text(canvas, "No achievements", list, rotheme.Default.Typography.TextSize, colors.MutedText, false, widget.TextAlignCenter)
	}
	first := max(0, int(b.win.scroll)/max(1, achievementRowH))
	for i := first; i < len(v.rows); i++ {
		r := achievementRowRect(i, b.win.scroll)
		if r.Min.Y >= list.Max.Y {
			break
		}
		b.drawRow(canvas, r, v.rows[i], i == v.selected, b.hover == (achievementHit{achievementHitRow, i}))
		line := b.at(geometry.NewRect(r.Min.X, r.Max.Y, r.Width(), 0))
		canvas.DrawLine(line.Min, geometry.Pt(line.Max.X, line.Min.Y), colors.FooterLine, 1)
	}
	canvas.PopClip()

	// Scrollbar.
	track := achievementScrollbarRect()
	trackRect := b.at(track)
	canvas.DrawRect(trackRect, colors.PanelBody)
	maxScroll := achievementMaxScroll(len(v.rows))
	if maxScroll > 0 {
		content := float32(len(v.rows) * achievementRowH)
		thumbH := max(float32(achievementScrollbarW), track.Height()*track.Height()/content)
		thumbY := track.Min.Y + (track.Height()-thumbH)*b.win.scroll/maxScroll
		thumb := b.at(geometry.NewRect(track.Min.X, thumbY, track.Width(), thumbH))
		fill := colors.ButtonBorder
		if b.drag || b.hover.kind == achievementHitScrollbar {
			fill = colors.WindowBorder
		}
		canvas.DrawRoundRect(thumb, fill, achievementHalf(thumb.Width()))
	}
}

// drawRow is one list entry: the band with icon, title, badge and score, then
// the summary with the reward box and completion date.
func (b *achievementBoard) drawRow(canvas widget.Canvas, r geometry.Rect, row achievementRowView, selected, hovered bool) {
	colors := rotheme.Default.Colors
	inset := float32(achievementRowInset)
	line := float32(achievementLineH)
	rect := b.at(r)
	canvas.DrawRect(rect, colors.WindowBody)
	band := geometry.NewRect(r.Min.X, r.Min.Y, r.Width(), float32(achievementRowBandH))
	top, bottom := colors.PanelBody, colors.WindowBody
	if row.completed {
		top = colors.Button
	}
	if hovered {
		top = colors.ButtonHover
	}
	rotheme.DrawVerticalGradientWithBottomBorder(canvas, b.at(band), top, bottom, colors.FooterLine, b.scale)

	icon := geometry.NewRect(r.Min.X+inset, r.Min.Y+achievementHalf(band.Height()-float32(achievementIconH)), float32(achievementIconW), float32(achievementIconH))
	if img := b.win.groupIcons[row.group]; img != nil {
		drawFittedImage(canvas, img, b.at(icon))
	} else {
		canvas.StrokeRoundRect(b.at(icon), colors.ButtonBorder, b.radius(), 1)
	}

	pointsW, pointsH := float32(achievementPointsW), float32(achievementPointsH)
	points := geometry.NewRect(r.Max.X-inset-pointsW, r.Min.Y+inset, pointsW, pointsH)
	b.panel(canvas, points, colors.Button)
	b.text(canvas, fmt.Sprintf("%d", row.score), points, achievementSmallText, colors.Text, true, widget.TextAlignCenter)

	badgeW, badgeH := float32(achievementBadgeW), float32(achievementBadgeH)
	badge := geometry.NewRect(points.Min.X-inset-badgeW, r.Min.Y+achievementHalf(band.Height()-badgeH), badgeW, badgeH)
	if row.completed {
		b.drawRibbon(canvas, badge)
	}

	titleX := r.Min.X + float32(achievementRowTitleX)
	b.text(canvas, row.title, geometry.NewRect(titleX, r.Min.Y+float32(achievementRowTitleY), badge.Min.X-inset-titleX, line), rotheme.Default.Typography.TextSize, colors.LabelText, true, widget.TextAlignLeft)

	box := geometry.NewRect(points.Min.X, r.Max.Y-inset-pointsH, pointsW, pointsH)
	b.text(canvas, row.summary, geometry.NewRect(r.Min.X+inset, r.Min.Y+float32(achievementRowDescY), box.Min.X-inset*2-r.Min.X, line), achievementSmallText, colors.TitleText, false, widget.TextAlignLeft)
	// roBrowser prints the date on top of the reward box; widen the box to
	// the date so the text stays readable at any scale.
	dateColor := Color(achievementCountColor)
	if row.date != "" {
		dateW := float32(achievementRowTitleX) + pointsW
		box = geometry.NewRect(box.Max.X-dateW, box.Min.Y, dateW, pointsH)
	}
	if row.hasReward && !row.rewarded {
		fill := colors.Disabled
		if row.completed {
			fill = Color(achievementPendingColor)
			dateColor = colors.LabelText
		}
		canvas.DrawRoundRect(b.at(box), fill, b.radius())
		canvas.StrokeRoundRect(b.at(box), colors.ButtonBorder, b.radius(), 1)
	}
	if row.date != "" {
		b.text(canvas, row.date, box, achievementSmallText, dateColor, false, widget.TextAlignCenter)
	}

	if selected {
		canvas.DrawRect(rect, Color(achievementSelectedColor))
	}
}

// drawRibbon is the completed badge: a medal disc with two tails.
func (b *achievementBoard) drawRibbon(canvas widget.Canvas, r geometry.Rect) {
	rect := b.at(r)
	radius := achievementHalf(rect.Width())
	tailW := achievementHalf(radius)
	fill := Color(achievementCompleteColor)
	tailY := rect.Min.Y + radius
	canvas.DrawRect(geometry.NewRect(rect.Min.X+achievementHalf(radius), tailY, tailW, rect.Max.Y-tailY), fill)
	canvas.DrawRect(geometry.NewRect(rect.Max.X-achievementHalf(radius)-tailW, tailY, tailW, rect.Max.Y-tailY), fill)
	center := geometry.Pt(rect.Min.X+radius, rect.Min.Y+radius)
	canvas.DrawCircle(center, radius, fill)
	canvas.StrokeCircle(center, achievementHalf(radius), rotheme.Default.Colors.WindowBody, 1)
}

func (b *achievementBoard) drawDetail(canvas widget.Canvas, v *achievementView) {
	colors := rotheme.Default.Colors
	d := achievementDetailRect()
	b.panel(canvas, d, colors.PanelBody)
	inset := float32(achievementGoalInset)
	line := float32(achievementLineH)
	titleH := float32(achievementDetailTitleH)
	titleBand := geometry.NewRect(d.Min.X, d.Min.Y, d.Width(), titleH)
	rotheme.DrawVerticalGradientWithBottomBorder(canvas, b.at(titleBand), colors.WindowTitleTop, colors.PanelBody, colors.FooterLine, b.scale)
	detail := v.detail
	if detail == nil {
		b.text(canvas, "Select an achievement", geometry.NewRect(d.Min.X+inset, d.Min.Y, d.Width()-inset*2, titleH), achievementTitleText, colors.LabelText, true, widget.TextAlignLeft)
		return
	}
	stampW, stampH := float32(achievementStampW), float32(achievementStampH)
	titleW := d.Width() - inset*2
	if detail.row.completed {
		stamp := geometry.NewRect(d.Max.X-inset-stampW, d.Min.Y+achievementHalf(titleH-stampH), stampW, stampH)
		stampRect := b.at(stamp)
		canvas.StrokeRoundRect(stampRect, Color(achievementCompleteColor), b.radius(), b.scale+b.scale)
		b.text(canvas, strings.ToUpper(msgOr(b.win.ctx, achievementMsgComplete, "Complete")), stamp, achievementSmallText, Color(achievementCompleteColor), true, widget.TextAlignCenter)
		titleW -= stampW + inset
	}
	b.text(canvas, detail.row.title, geometry.NewRect(d.Min.X+inset, d.Min.Y, titleW, titleH), achievementTitleText, colors.LabelText, true, widget.TextAlignLeft)

	// Description, wrapped inside its box.
	descTop := d.Min.Y + titleH
	descH := float32(achievementDetailDescH)
	descW := float32(achievementDetailDescW)
	lines := wrapAchievementText(canvas, detail.details, descW*b.scale, achievementSmallText)
	for i, text := range lines {
		y := descTop + float32(i)*line
		if y+line > descTop+descH {
			break
		}
		b.text(canvas, text, geometry.NewRect(d.Min.X+inset, y, descW, line), achievementSmallText, colors.LabelText, false, widget.TextAlignLeft)
	}
	sep := b.at(geometry.NewRect(d.Min.X, descTop+descH, d.Width(), 0))
	canvas.DrawLine(sep.Min, geometry.Pt(sep.Max.X, sep.Min.Y), colors.FooterLine, 1)

	// Goals.
	goalsTop := descTop + descH
	goalsH := float32(achievementGoalsH)
	canvas.DrawRect(b.at(geometry.NewRect(d.Min.X, goalsTop, d.Width(), goalsH)), colors.WindowBody)
	y := goalsTop + inset
	for _, goal := range detail.goals {
		if y+line > goalsTop+goalsH {
			break
		}
		bullet := geometry.Pt(b.origin.X+(d.Min.X+inset+achievementBulletSize)*b.scale, b.origin.Y+(y+achievementHalf(line))*b.scale)
		canvas.DrawCircle(bullet, achievementBulletSize*b.scale, colors.LabelText)
		textX := d.Min.X + inset*2
		b.text(canvas, goal, geometry.NewRect(textX, y, d.Max.X-inset-textX, line), achievementSmallText, colors.LabelText, false, widget.TextAlignLeft)
		y += line
	}
	sep = b.at(geometry.NewRect(d.Min.X, goalsTop+goalsH, d.Width(), 0))
	canvas.DrawLine(sep.Min, geometry.Pt(sep.Max.X, sep.Min.Y), colors.FooterLine, 1)

	// Reward slots and the tooltip of the hovered one.
	var tooltip achievementTab
	for _, slot := range detail.rewardSlots() {
		hovered := b.hover == slot.hit
		fill := colors.Button
		if hovered {
			fill = colors.ButtonHover
			tooltip = slot
		}
		b.panel(canvas, slot.rect, fill)
		switch slot.hit.kind {
		case achievementHitRewardItem:
			iconSize := float32(achievementRewardIcon)
			icon := geometry.NewRect(slot.rect.Min.X+achievementHalf(slot.rect.Width()-iconSize), slot.rect.Min.Y+achievementHalf(slot.rect.Height()-iconSize), iconSize, iconSize)
			if img := ApplyIconUpscaling(b.win.ctx.Resources, b.win.itemIcons[detail.rewardItem]); img != nil {
				drawFittedImage(canvas, img, b.at(icon))
			} else {
				b.text(canvas, "Item", slot.rect, achievementSmallText, colors.LabelText, true, widget.TextAlignCenter)
			}
		case achievementHitRewardTitle:
			b.text(canvas, "Title", slot.rect, achievementSmallText, colors.LabelText, true, widget.TextAlignCenter)
		case achievementHitRewardBuff:
			b.text(canvas, "Buff", slot.rect, achievementSmallText, colors.LabelText, true, widget.TextAlignCenter)
		}
	}

	if detail.canClaim {
		claim := b.at(achievementClaimRect())
		fill := colors.Button
		if b.hover.kind == achievementHitClaim {
			fill = colors.ButtonHover
		}
		rotheme.DrawVerticalGradient(canvas, claim, colors.WindowBody, fill)
		canvas.StrokeRoundRect(claim, colors.ButtonBorder, b.radius(), 1)
		rotheme.DrawText(canvas, "Claim Reward", claim, rotheme.Default.Typography.TextSize, colors.TitleText, true, widget.TextAlignCenter)
	}

	if tooltip.label != "" {
		b.drawTooltip(canvas, tooltip)
	}
}

func (b *achievementBoard) drawTooltip(canvas widget.Canvas, slot achievementTab) {
	pad := float32(achievementTooltipPad)
	line := float32(achievementLineH)
	size := rotheme.Default.Typography.TextSize
	textW := rotheme.MeasureText(canvas, slot.label, size, false) / b.scale
	w := textW + pad*2
	h := line + pad*2
	detail := achievementDetailRect()
	x := max(detail.Min.X, min(slot.rect.Min.X+achievementHalf(slot.rect.Width()-w), detail.Max.X-w))
	box := geometry.NewRect(x, slot.rect.Min.Y-h-pad, w, h)
	canvas.DrawRoundRect(b.at(box), Color(achievementTooltipColor), b.radius())
	rotheme.DrawText(canvas, slot.label, b.at(box), size, Color(achievementTooltipTextColor), false, widget.TextAlignCenter)
}

// wrapAchievementText splits text into lines no wider than width (canvas px).
func wrapAchievementText(canvas widget.Canvas, text string, width, size float32) []string {
	words := strings.Fields(text)
	if len(words) == 0 {
		return nil
	}
	var lines []string
	current := ""
	for _, word := range words {
		candidate := word
		if current != "" {
			candidate = current + " " + word
		}
		if current != "" && rotheme.MeasureText(canvas, candidate, size, false) > width {
			lines = append(lines, current)
			current = word
			continue
		}
		current = candidate
	}
	if current != "" {
		lines = append(lines, current)
	}
	return lines
}
