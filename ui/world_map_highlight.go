package ui

import (
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"
)

// worldMapLayers stacks the cached atlas under a cell highlight and a preview.
// Those two are siblings, not children of the atlas: a child boundary is skipped
// while the atlas records. Each is only as large as what it paints, so a hover
// does not record a texture the size of the map.
type worldMapLayers struct {
	widget.WidgetBase
	board     *worldMapWidget
	highlight *worldMapHighlight
	preview   *worldMapPreview
	damage    [2]*worldMapDamage
}

func newWorldMapLayers(board *worldMapWidget) *worldMapLayers {
	highlight := &worldMapHighlight{board: board}
	preview := &worldMapPreview{board: board}
	cellDamage := &worldMapDamage{board: board}
	previewDamage := &worldMapDamage{board: board}
	for _, layer := range []widget.Widget{highlight, preview, cellDamage, previewDamage} {
		layer.(interface{ SetVisible(bool) }).SetVisible(true)
		layer.(interface{ SetEnabled(bool) }).SetEnabled(true)
		layer.(interface{ SetRepaintBoundary(bool) }).SetRepaintBoundary(true)
	}
	board.highlight = highlight
	board.previewLayer = preview
	board.previewIndex = -1
	board.cellDamage = cellDamage
	board.previewDamage = previewDamage
	board.hoverArmed = false
	layers := &worldMapLayers{board: board, highlight: highlight, preview: preview, damage: [2]*worldMapDamage{cellDamage, previewDamage}}
	layers.SetVisible(true)
	layers.SetEnabled(true)
	// The damage layers sit under the atlas. They paint nothing and only
	// carry the rectangles the highlight and preview painted last frame.
	for _, child := range []widget.Widget{cellDamage, previewDamage, board, highlight, preview} {
		child.(interface{ SetParent(widget.Widget) }).SetParent(layers)
		layers.AddChild(child)
	}
	return layers
}

func (s *worldMapLayers) Layout(ctx widget.Context, constraints geometry.Constraints) geometry.Size {
	size := s.board.Layout(ctx, constraints)
	bounds := geometry.FromPointSize(s.Position(), size)
	s.SetBounds(bounds)
	s.board.SetBounds(bounds)
	s.board.placeHighlight()
	return size
}

func (s *worldMapLayers) Draw(ctx widget.Context, canvas widget.Canvas) {
	// The parent positions this stack after Layout. Copy that frame onto the
	// atlas, then place the highlight on the cell. Stretching the highlight to
	// the whole map records a full-size texture on every hover.
	bounds := s.Bounds()
	s.board.SetBounds(bounds)
	s.board.placeHighlight()
	for _, damage := range s.damage {
		widget.DrawChild(damage, ctx, canvas)
	}
	widget.DrawChild(s.board, ctx, canvas)
	widget.DrawChild(s.highlight, ctx, canvas)
	widget.DrawChild(s.preview, ctx, canvas)
}

func (s *worldMapLayers) Event(ctx widget.Context, e event.Event) bool {
	if s.board == nil {
		return false
	}
	return s.board.Event(ctx, e)
}

// worldMapDamage paints nothing. The dirty-region pass repaints a widget at the
// screen rectangle stamped by its last draw, so a layer that moved or emptied
// would otherwise leave its old pixels behind. When the highlight or preview
// moves, its previous rectangle is copied here and marked dirty; the next
// frame clears it and the atlas replays underneath.
type worldMapDamage struct {
	widget.WidgetBase
	board *worldMapWidget
}

func (d *worldMapDamage) Layout(widget.Context, geometry.Constraints) geometry.Size {
	return d.Bounds().Size()
}

func (d *worldMapDamage) Event(ctx widget.Context, e event.Event) bool {
	if d.board == nil {
		return false
	}
	return d.board.Event(ctx, e)
}

func (d *worldMapDamage) Draw(widget.Context, widget.Canvas) {}

// add grows the pending damage by rect. Damage that was already painted is
// replaced, so a later move does not repaint an old union.
func (d *worldMapDamage) add(rect geometry.Rect, offset geometry.Point) {
	if d == nil || rect.IsEmpty() {
		return
	}
	if d.NeedsRedraw() && !d.Bounds().IsEmpty() {
		rect = rect.Union(d.Bounds())
	}
	d.SetBounds(rect)
	d.SetScreenOrigin(offset.Add(rect.Min))
	d.SetNeedsRedraw(true)
}

// worldMapHighlight paints only the hovered cell.
type worldMapHighlight struct {
	widget.WidgetBase
	board *worldMapWidget
}

func (h *worldMapHighlight) Layout(widget.Context, geometry.Constraints) geometry.Size {
	// placeHighlight owns the cell frame. A layout walk must not move it to the origin.
	return h.Bounds().Size()
}

func (h *worldMapHighlight) Event(ctx widget.Context, e event.Event) bool {
	if h.board == nil {
		return false
	}
	return h.board.Event(ctx, e)
}

func (h *worldMapHighlight) Draw(_ widget.Context, canvas widget.Canvas) {
	board := h.board
	if board == nil || board.hovered < 0 || board.hovered >= len(board.entries) {
		return
	}
	cell := board.mapRect(board.entries[board.hovered])
	canvas.DrawRect(cell, worldMapHoverFill)
	canvas.StrokeRect(cell, widget.ColorWhite, worldMapHoverStroke)
}

// worldMapPreview paints the minimap panel for previewIndex. It follows the
// hover only once the hover has settled: the panel sits in the atlas corner, so
// repainting it on every cell of a roll would widen each frame's dirty region
// from one cell to most of the map.
type worldMapPreview struct {
	widget.WidgetBase
	board *worldMapWidget
}

func (p *worldMapPreview) Layout(widget.Context, geometry.Constraints) geometry.Size {
	return p.Bounds().Size()
}

func (p *worldMapPreview) Event(ctx widget.Context, e event.Event) bool {
	if p.board == nil {
		return false
	}
	return p.board.Event(ctx, e)
}

func (p *worldMapPreview) Draw(_ widget.Context, canvas widget.Canvas) {
	board := p.board
	if board == nil || board.previewIndex < 0 || board.previewIndex >= len(board.entries) {
		return
	}
	board.drawPreview(canvas, board.entries[board.previewIndex])
}

func (w *worldMapWidget) placeHighlight() {
	if w.highlight == nil {
		return
	}
	var cell, panel geometry.Rect
	if w.hovered >= 0 && w.hovered < len(w.entries) {
		cell = w.mapRect(w.entries[w.hovered])
	}
	if w.previewIndex >= 0 && w.previewIndex < len(w.entries) {
		panel = w.previewPanel(w.entries[w.previewIndex])
	}
	w.moveLayer(&w.highlight.WidgetBase, w.cellDamage, cell)
	if w.previewLayer != nil {
		w.moveLayer(&w.previewLayer.WidgetBase, w.previewDamage, panel)
	}
}

// screenOffset maps the layers' local frame to window space. The atlas is
// stamped on every draw, cache hits included, so its origin is current.
func (w *worldMapWidget) screenOffset() (geometry.Point, bool) {
	if !w.IsScreenOriginValid() {
		return geometry.Point{}, false
	}
	return w.ScreenOrigin().Sub(w.Bounds().Min), true
}

// moveLayer moves a hover layer and keeps its screen rectangle in step.
//
// The dirty-region pass repaints a dirty widget at its ScreenBounds: the
// origin stamped by its last draw plus its current size. A moved layer would
// be repainted at its old origin with its new size, so the new cell never
// paints and the old one only partly clears, and an emptied layer repaints
// nothing. Record the painted rectangle as damage and stamp the new origin now.
func (w *worldMapWidget) moveLayer(layer *widget.WidgetBase, damage *worldMapDamage, rect geometry.Rect) {
	old := layer.Bounds()
	if old == rect {
		return
	}
	offset, ok := w.screenOffset()
	if ok && !old.IsEmpty() {
		damage.add(old, offset)
	}
	layer.SetBounds(rect)
	if ok && !rect.IsEmpty() {
		layer.SetScreenOrigin(offset.Add(rect.Min))
	}
}

// markHoverDirty repaints only the highlight on a cell change. Leaving every
// cell also hides the preview at once; otherwise the preview waits for the
// hover to settle (see WorldMapWindow.settlePreview).
func (w *worldMapWidget) markHoverDirty(ctx widget.Context) {
	if w.hovered < 0 && w.previewIndex >= 0 {
		w.previewIndex = -1
		if w.previewLayer != nil {
			w.previewLayer.SetNeedsRedraw(true)
		}
	}
	w.placeHighlight()
	w.hoverArmed = false
	if w.highlight != nil {
		w.highlight.SetNeedsRedraw(true)
	}
	if ctx != nil {
		// Wake the frame loop. The rectangle itself is not used for clipping.
		ctx.InvalidateRect(w.Bounds())
	}
}
