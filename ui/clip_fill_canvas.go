package ui

import (
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"
)

// clipFillCanvas draws box fills only inside the current dirty clip. Window
// chrome otherwise rasterises a full-size background (and rounded corners)
// on every partial repaint, even when the clip is a couple of cells.
type clipFillCanvas struct {
	widget.Canvas
}

func withClippedFills(canvas widget.Canvas) widget.Canvas {
	if canvas == nil {
		return nil
	}
	switch canvas.(type) {
	case clipFillCanvas, *clipFillCanvas:
		return canvas
	}
	return clipFillCanvas{Canvas: canvas}
}

func (c clipFillCanvas) DrawRect(r geometry.Rect, color widget.Color) {
	vis, ok := c.visibleFill(r)
	if !ok {
		return
	}
	c.Canvas.DrawRect(vis, color)
}

func (c clipFillCanvas) DrawRoundRect(r geometry.Rect, color widget.Color, radius float32) {
	vis, ok := c.visibleFill(r)
	if !ok {
		return
	}
	// A dirty region in the flat interior can be a sharp fill of just that
	// patch. Overlapping a rounded corner keeps the original geometry so
	// antialiasing stays identical to a full repaint.
	if radius <= 0 || fillIsInterior(r, vis, radius) {
		c.Canvas.DrawRect(vis, color)
		return
	}
	c.Canvas.DrawRoundRect(r, color, radius)
}

func (c clipFillCanvas) visibleFill(r geometry.Rect) (geometry.Rect, bool) {
	clip := c.ClipBounds()
	if clip.IsEmpty() {
		// No active clip means the canvas is unclipped (tests and some
		// full paints), not that every fill should be skipped.
		return r, true
	}
	local := geometry.FromPointSize(clip.Min.Sub(c.TransformOffset()), clip.Size())
	vis := r.Intersection(local)
	if vis.IsEmpty() {
		return geometry.Rect{}, false
	}
	return vis, true
}

func fillIsInterior(bounds, vis geometry.Rect, radius float32) bool {
	if radius <= 0 {
		return true
	}
	if bounds.Width() <= 2*radius || bounds.Height() <= 2*radius {
		return false
	}
	// The 2*radius inset is the rounded-corner exclusion, not a UI size.
	inner := geometry.NewRect(
		bounds.Min.X+radius,
		bounds.Min.Y+radius,
		bounds.Width()-2*radius,  // theme:ok corner-exclusion math
		bounds.Height()-2*radius, // theme:ok corner-exclusion math
	)
	return vis.Min.X >= inner.Min.X && vis.Min.Y >= inner.Min.Y &&
		vis.Max.X <= inner.Max.X && vis.Max.Y <= inner.Max.Y
}

func (c clipFillCanvas) DrawText(s string, bounds geometry.Rect, fontSize float32, color widget.Color, bold bool, align widget.TextAlign) {
	if !c.textClipCovers(bounds) {
		return
	}
	c.Canvas.DrawText(s, bounds, fontSize, color, bold, align)
}

func (c clipFillCanvas) DrawStyledText(s string, bounds geometry.Rect, style widget.TextStyle) {
	if !c.textClipCovers(bounds) {
		return
	}
	if sd, ok := c.Canvas.(widget.StyledTextDrawer); ok {
		sd.DrawStyledText(s, bounds, style)
		return
	}
	c.Canvas.DrawText(s, bounds, style.FontSize, style.Color, style.Bold, style.Align)
}

func (c clipFillCanvas) MeasureStyledText(text string, style widget.TextStyle) float32 {
	if sd, ok := c.Canvas.(widget.StyledTextDrawer); ok {
		return sd.MeasureStyledText(text, style)
	}
	return c.Canvas.MeasureText(text, style.FontSize, style.Bold)
}

func (c clipFillCanvas) SetDamageTracking(enabled bool) {
	if d, ok := c.Canvas.(widget.DamageController); ok {
		d.SetDamageTracking(enabled)
	}
}

func (c clipFillCanvas) IsBoundaryRecording() bool {
	if b, ok := c.Canvas.(widget.BoundaryRecorder); ok {
		return b.IsBoundaryRecording()
	}
	return false
}

func (c clipFillCanvas) StrokeArcStyled(center geometry.Point, radius float32, startAngle, sweepAngle float64, color widget.Color, strokeWidth float32, lineCap widget.LineCap) {
	if s, ok := c.Canvas.(widget.ArcStroker); ok {
		s.StrokeArcStyled(center, radius, startAngle, sweepAngle, color, strokeWidth, lineCap)
	}
}

func (c clipFillCanvas) FillSVGPath(svgData string, viewBox float32, bounds geometry.Rect, color widget.Color) {
	if f, ok := c.Canvas.(widget.SVGFiller); ok {
		f.FillSVGPath(svgData, viewBox, bounds, color)
	}
}

func (c clipFillCanvas) RenderSVG(svgXML []byte, bounds geometry.Rect, color widget.Color) {
	if r, ok := c.Canvas.(widget.SVGRenderer); ok {
		r.RenderSVG(svgXML, bounds, color)
	}
}

func (c clipFillCanvas) SetDeviceScale(scale float32) {
	if d, ok := c.Canvas.(widget.DeviceScaler); ok {
		d.SetDeviceScale(scale)
	}
}

func (c clipFillCanvas) SetTextMode(mode widget.TextMode) {
	if t, ok := c.Canvas.(widget.TextModeController); ok {
		t.SetTextMode(mode)
	}
}

func (c clipFillCanvas) TextMode() widget.TextMode {
	if t, ok := c.Canvas.(widget.TextModeController); ok {
		return t.TextMode()
	}
	return widget.TextModeAuto
}

// textClipCovers reports whether the dirty clip covers the text box closely
// enough that a redraw is safe. The CPU rasteriser's DrawString is not
// reliably clipped, so a sliver overlap would composite the glyphs again
// over the previous frame and darken the title.
func (c clipFillCanvas) textClipCovers(bounds geometry.Rect) bool {
	vis, ok := c.visibleFill(bounds)
	if !ok {
		return false
	}
	const slop float32 = 1 // theme:ok clip-cover tolerance in pixels, not a UI size
	if vis.Min.X <= bounds.Min.X+slop && vis.Min.Y <= bounds.Min.Y+slop &&
		vis.Max.X >= bounds.Max.X-slop && vis.Max.Y >= bounds.Max.Y-slop {
		return true
	}
	// Hover cells that overlap the title by a pixel would otherwise
	// composite unclipped glyphs over themselves. A substantial overlap
	// still has to draw, or close buttons and footer labels vanish when
	// the dirty clip is a couple of pixels short of their bounds.
	const sliver float32 = 2 // theme:ok sliver thickness in pixels, not a UI size
	return vis.Width() > sliver && vis.Height() > sliver
}
