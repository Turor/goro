package actors

import (
	"math"
	"time"

	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/game/scene"
	"github.com/kivutar/goro/network"
	worldstate "github.com/kivutar/goro/world"
)

// SubcellBlendMax is the largest correction (in cells) that is blended
// instead of snapped when a sub-cell server reports a position.
const SubcellBlendMax = 0.5 // theme:ok movement correction in cells, not UI

// SubcellBlendDuration is how long a small correction takes to fade out.
const SubcellBlendDuration = 100 * time.Millisecond // theme:ok movement timing, not UI

// FixedToRender turns a 1/256-cell coordinate into GoRO's render coordinate,
// where a whole number is a cell centre.
func FixedToRender(v int32) float64 {
	return (float64(v) - 128) / 256 // theme:ok 1/256-cell fixed point
}

// RenderToFixed is the inverse of FixedToRender.
func RenderToFixed(v float64) int32 {
	return int32(math.Floor(v*256 + 128 + 0.5)) // theme:ok 1/256-cell fixed point
}

func fixedCell(v int32) int {
	return int(v >> 8)
}

// SubcellPathTimes returns the cumulative walk time at each point, using true
// straight-line distance at speedMS per cell (the sub-cell server's rule).
func SubcellPathTimes(points []worldstate.SubPoint, speedMS int) []time.Duration {
	if speedMS <= 0 {
		speedMS = scene.DefaultMoveSpeedMS
	}
	times := make([]time.Duration, len(points))
	var total float64
	for i := 1; i < len(points); i++ {
		total += math.Hypot(points[i].X-points[i-1].X, points[i].Y-points[i-1].Y) * float64(speedMS)
		times[i] = time.Duration(math.Round(total)) * time.Millisecond
	}
	return times
}

func subcellActor(ctx client.Context, id uint32) (worldstate.Actor, bool, bool) {
	if scene.IsLocalActor(ctx, id) {
		return ctx.World.Player, true, true
	}
	actor, ok := ctx.World.Actors[id]
	return actor, false, ok
}

func storeSubcellActor(ctx client.Context, actor worldstate.Actor, local bool) {
	if local {
		ctx.World.Player = actor
		ctx.World.Dir = actor.Dir
		if ctx.Session != nil {
			ctx.Session.PlayerX = actor.X
			ctx.Session.PlayerY = actor.Y
		}
		return
	}
	ctx.World.Actors[actor.ID] = actor
}

func setSubcellBlend(actor *worldstate.Actor, drawnX, drawnY, newX, newY float64, now time.Time) {
	dx, dy := drawnX-newX, drawnY-newY
	d := math.Hypot(dx, dy)
	if d <= 0.001 || d > SubcellBlendMax {
		actor.BlendDX, actor.BlendDY = 0, 0
		actor.BlendDuration = 0
		actor.BlendStarted = time.Time{}
		return
	}
	actor.BlendDX, actor.BlendDY = dx, dy
	actor.BlendStarted = now
	actor.BlendDuration = SubcellBlendDuration
}

// ApplySubcellMove applies ZC_SUBCELL_MOVE: the unit walks the server's own
// waypoints, so GoRO no longer re-runs its A* for it.
func ApplySubcellMove(ctx client.Context, mv network.SubcellMove, now time.Time) bool {
	if ctx.World == nil || len(mv.Waypoints) == 0 {
		return false
	}
	actor, local, ok := subcellActor(ctx, mv.ID)
	if !ok {
		return false
	}
	points := make([]worldstate.SubPoint, 0, len(mv.Waypoints)+1)
	points = append(points, worldstate.SubPoint{X: FixedToRender(mv.Start.X), Y: FixedToRender(mv.Start.Y)})
	for _, w := range mv.Waypoints {
		points = append(points, worldstate.SubPoint{X: FixedToRender(w.X), Y: FixedToRender(w.Y)})
	}
	speed := mv.Speed
	if speed <= 0 {
		speed = scene.ActorMoveSpeed(actor)
	}
	times := SubcellPathTimes(points, speed)
	total := times[len(times)-1]
	elapsed := time.Duration(0)
	if ctx.Session != nil {
		if e, ok := ctx.Session.ElapsedSinceServerTick(mv.StartTick, now); ok && e > 0 {
			elapsed = e
		}
	}
	if total > 0 && elapsed > total*4 && elapsed > time.Second {
		// A tick that far behind is a clock estimate gone wrong, not a walk
		// that really finished long ago; whole-cell walks ignore it the same way.
		elapsed = 0
	}
	if elapsed > total {
		elapsed = total
	}
	drawnX, drawnY := scene.ActorRenderPosition(actor, now)

	start := mv.Start
	end := mv.Waypoints[len(mv.Waypoints)-1]
	ClearActorSlide(&actor)
	actor.X, actor.Y = fixedCell(end.X), fixedCell(end.Y)
	actor.FromX, actor.FromY = fixedCell(start.X), fixedCell(start.Y)
	actor.ToX, actor.ToY = actor.X, actor.Y
	actor.MovePath = nil
	actor.HasMoveStart = false
	actor.MoveStartX, actor.MoveStartY = 0, 0
	actor.WalkDistance = 0
	actor.Moving = total > 0
	actor.Sitting = false
	actor.MoveStarted = now.Add(-elapsed)
	actor.MoveDuration = total
	actor.MoveSpeed = speed
	actor.SubPath = points
	actor.SubTimes = times
	actor.HasSubPath = true
	actor.FineX, actor.FineY = points[len(points)-1].X, points[len(points)-1].Y
	actor.HasFine = true
	nowX, nowY, seg := scene.SubPathPositionAt(points, times, elapsed)
	setSubcellBlend(&actor, drawnX, drawnY, nowX, nowY, now)
	if seg+1 < len(points) {
		actor.Dir = scene.DirectionFromFloatDelta(points[seg].X, points[seg].Y, points[seg+1].X, points[seg+1].Y, actor.Dir)
	}
	if local {
		actor.HeadDir = 0
	}
	storeSubcellActor(ctx, actor, local)
	return true
}

// ApplySubcellPos applies ZC_SUBCELL_POS: the unit stands at a fine point.
// Small differences from where it is drawn fade out instead of snapping.
func ApplySubcellPos(ctx client.Context, pos network.SubcellPos, now time.Time) bool {
	if ctx.World == nil {
		return false
	}
	actor, local, ok := subcellActor(ctx, pos.ID)
	if !ok {
		return false
	}
	cx, cy := fixedCell(pos.X), fixedCell(pos.Y)
	rx, ry := FixedToRender(pos.X), FixedToRender(pos.Y)
	drawnX, drawnY := scene.ActorRenderPosition(actor, now)
	keepSlide := sameCellSlideInProgress(actor, cx, cy, now)
	slide := actor
	actor.X, actor.Y = cx, cy
	ClearActorMovement(&actor)
	actor.SubPath = nil
	actor.SubTimes = nil
	actor.HasSubPath = false
	actor.FineX, actor.FineY = rx, ry
	actor.HasFine = true
	if keepSlide {
		restoreActorSlide(&actor, slide)
		actor.BlendDuration = 0
	} else {
		ClearActorSlide(&actor)
		setSubcellBlend(&actor, drawnX, drawnY, rx, ry, now)
	}
	storeSubcellActor(ctx, actor, local)
	return true
}
