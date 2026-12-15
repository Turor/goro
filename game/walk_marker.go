package game

import (
	"time"

	"github.com/kivutar/goro/client"
	maps "github.com/kivutar/goro/game/map"
	"github.com/kivutar/goro/game/scene"
	"github.com/kivutar/goro/render"
)

// walkDestinationMarker is the exact ground point (1/256 cell) of the last
// sub-cell walk request. It is shown until the player arrives, the request is
// answered with no walk, or a new walk replaces it.
type walkDestinationMarker struct {
	active bool
	fx, fy int32
	setAt  time.Time
	// moving is set once the player has been seen walking, so the walk that
	// ends later reads as an arrival and not as a request still in flight.
	moving bool
}

// updateWalkMarker clears the destination marker once its walk is over.
func (m *WorldMode) updateWalkMarker(ctx client.Context, now time.Time) {
	if !m.walkMarker.active {
		return
	}
	if ctx.World == nil {
		m.walkMarker = walkDestinationMarker{}
		return
	}
	if scene.ActorIsMovingAt(ctx.World.Player, now) {
		m.walkMarker.moving = true
		return
	}
	switch {
	case m.walkMarker.moving:
		// Arrived (or the walk was cut short).
		m.walkMarker = walkDestinationMarker{}
	case !m.walkAwaitingAck:
		// Answered without a walk: a point the server would not walk to, a click on
		// the player's own spot, or a map change.
		m.walkMarker = walkDestinationMarker{}
	case now.Sub(m.walkMarker.setAt) >= time.Second:
		// No answer; the walk gate gives up on it after the same second.
		m.walkMarker = walkDestinationMarker{}
	}
}

// drawWalkMarker draws the destination marker at its stored point.
func (m *WorldMode) drawWalkMarker(screen *render.Frame, ctx client.Context, projection scene.Projection) {
	if !m.walkMarker.active || !subcellActive(ctx) {
		return
	}
	px, pz := maps.GroundMarkerPoint(m.walkMarker.fx, m.walkMarker.fy)
	m.mapScene.DrawGroundMarker(screen, ctx.World, projection, px, pz, maps.GroundMarkerDestinationAlpha)
}
