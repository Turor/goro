package ui

import (
	"fmt"
	"math"
	"time"

	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"

	"github.com/kivutar/goro/session"
	"github.com/kivutar/goro/ui/rotheme"
)

// skillCooldownNow is the clock the cooldown shade reads; tests pin it.
var skillCooldownNow = time.Now

// skillCooldownRedrawEvery paces cooldown repaints (the label shows tenths).
var skillCooldownRedrawEvery = 100 * time.Millisecond // theme:ok repaint timer, not a size

// skillCooldown is what a slot needs to draw a running reuse delay.
type skillCooldown struct {
	fraction float32 // part of the delay still remaining, 0..1
	label    string
}

// skillCooldownFor reports the reuse delay left on a skill, if any.
func skillCooldownFor(s *session.Session, skillID uint16) (skillCooldown, bool) {
	if s == nil || skillID == 0 {
		return skillCooldown{}, false
	}
	remaining, total, ok := s.Skills.Cooldown(skillID, skillCooldownNow())
	if !ok || total <= 0 {
		return skillCooldown{}, false
	}
	frac := float32(remaining) / float32(total)
	if frac > 1 {
		frac = 1
	}
	return skillCooldown{fraction: frac, label: skillCooldownLabel(remaining)}, true
}

// skillCooldownsRunning reports whether any reuse delay still needs redraws.
func skillCooldownsRunning(s *session.Session) bool {
	return s != nil && s.Skills.ActiveCooldowns(skillCooldownNow())
}

// skillCooldownLabel shows tenths under 10 seconds, whole seconds under a
// minute, then minutes.
func skillCooldownLabel(remaining time.Duration) string {
	switch {
	case remaining >= time.Minute:
		return fmt.Sprintf("%dm", int(math.Ceil(remaining.Minutes())))
	case remaining >= 10*time.Second: // theme:ok timer threshold, not a size
		return fmt.Sprintf("%d", int(math.Ceil(remaining.Seconds())))
	default:
		return fmt.Sprintf("%.1f", math.Ceil(remaining.Seconds()*10)/10) // theme:ok tenths of a second
	}
}

// drawSkillCooldownOverlay tints the icon, shades the part of the delay that
// is still left (the shade drains from the bottom up as time passes) and
// writes the remaining time in the middle.
func drawSkillCooldownOverlay(canvas widget.Canvas, rect geometry.Rect, cd skillCooldown) {
	if canvas == nil || rect.Width() < 1 || rect.Height() < 1 {
		return
	}
	canvas.DrawRect(rect, skillCooldownTint)
	shadeH := rect.Height() * cd.fraction
	if shadeH > 0 {
		shade := geometry.NewRect(rect.Min.X, rect.Min.Y, rect.Width(), shadeH)
		canvas.DrawRect(shade, skillCooldownShade)
		if skillCooldownEdgeWidth > 0 && shadeH < rect.Height() {
			edge := geometry.NewRect(rect.Min.X, rect.Min.Y+shadeH-skillCooldownEdgeWidth/2, rect.Width(), skillCooldownEdgeWidth)
			canvas.DrawRect(edge, skillCooldownEdge)
		}
	}
	if cd.label == "" {
		return
	}
	font := skillCooldownFontFor(rect.Height())
	for _, off := range skillCooldownOutlineOffsets() {
		shifted := geometry.NewRect(rect.Min.X+off[0], rect.Min.Y+off[1], rect.Width(), rect.Height())
		drawSkillCooldownText(canvas, cd.label, shifted, font, rotheme.OverlayOutlineColor())
	}
	drawSkillCooldownText(canvas, cd.label, rect, font, rotheme.OverlayTextColor())
}

// drawSkillCooldownText centres the label vertically in rect. DrawText
// multiplies the font by the live content scale, so divide it back out.
func drawSkillCooldownText(canvas widget.Canvas, text string, rect geometry.Rect, font float32, color widget.Color) {
	scale := rotheme.ContentScale()
	if scale <= 0 {
		scale = 1
	}
	px := font / scale
	lineH := font * skillCooldownLineFactor
	top := rect.Min.Y + (rect.Height()-lineH)/2 + rect.Height()*skillCooldownTextDrop
	line := geometry.NewRect(rect.Min.X, top, rect.Width(), lineH)
	rotheme.DrawText(canvas, text, line, px, color, true, widget.TextAlignCenter)
}
