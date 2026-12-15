package maps

import (
	"math"

	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/game/scene"
)

func ClickedWalkTarget(ctx client.Context, projection scene.Projection, mouseX, mouseY int) (int, int, bool) {
	return rayWalkCell(ctx, projection, mouseX, mouseY)
}

// ClickedWalkPoint returns the ground point under the mouse in 1/256 cell,
// clamped into cell cellX, cellY (the cell the caller already picked), so a
// click is never left without its exact point.
func ClickedWalkPoint(ctx client.Context, projection scene.Projection, mouseX, mouseY, cellX, cellY int) (int32, int32, bool) {
	px, pz, ok := rayWalkPoint(ctx, projection, mouseX, mouseY)
	if !ok {
		return 0, 0, false
	}
	return ClampFinePoint(int32(math.Floor(px*256)), cellX), ClampFinePoint(int32(math.Floor(pz*256)), cellY), true
}

// ClickedGroundPoint resolves one click ray to the ground cell and the exact
// point (1/256 cell) inside it. The cell is the floor of the hit point, so the
// two always agree; callers that need both must use this instead of calling
// ClickedWalkTarget and ClickedWalkPoint, which march the ray twice.
func ClickedGroundPoint(ctx client.Context, projection scene.Projection, mouseX, mouseY int) (x, y int, fx, fy int32, ok bool) {
	px, pz, ok := rayWalkPoint(ctx, projection, mouseX, mouseY)
	if !ok {
		return 0, 0, 0, 0, false
	}
	x, y = int(math.Floor(px)), int(math.Floor(pz))
	return x, y, ClampFinePoint(int32(math.Floor(px*256)), x), ClampFinePoint(int32(math.Floor(pz*256)), y), true
}

// ClampFinePoint clamps one fixed-point (1/256 cell) coordinate into cell.
func ClampFinePoint(v int32, cell int) int32 {
	lo := int32(cell) * 256
	if v < lo {
		return lo
	}
	if v > lo+255 {
		return lo + 255
	}
	return v
}

func HoveredWalkCell(ctx client.Context, projection scene.Projection, mouseX, mouseY int) (int, int, bool) {
	return rayWalkCell(ctx, projection, mouseX, mouseY)
}

const (
	walkRayStep        = 0.5
	walkRayMaxDistance = 300.0
	walkRayHitEpsilon  = 0.5
)

func rayWalkCell(ctx client.Context, projection scene.Projection, mouseX, mouseY int) (int, int, bool) {
	px, pz, ok := rayWalkPoint(ctx, projection, mouseX, mouseY)
	if !ok {
		return 0, 0, false
	}
	return int(math.Floor(px)), int(math.Floor(pz)), true
}

// rayWalkPoint marches the mouse ray to the walkable ground and returns the hit
// point in cell units (the cell is the floor of each coordinate). The coarse
// march only finds the step that reaches the terrain, so the hit is refined to
// the true ray/terrain crossing.
func rayWalkPoint(ctx client.Context, projection scene.Projection, mouseX, mouseY int) (float64, float64, bool) {
	if ctx.World == nil || ctx.World.GAT == nil {
		return 0, 0, false
	}
	eye, dir, ok := projection.ScreenRay(mouseX, mouseY)
	if !ok || dir.Y >= 0 {
		return 0, 0, false
	}
	previousDelta := math.Inf(1)
	for distance := 1.0; distance <= walkRayMaxDistance; distance += walkRayStep {
		point := scene.Add3(eye, scene.Mul3(dir, distance))
		x, y := rayPointGATCell(point)
		if !ctx.World.GAT.InBounds(x, y) {
			previousDelta = math.Inf(1)
			continue
		}
		height := scene.TerrainHeightAtRenderPoint(ctx.World, point.X, point.Z)
		delta := point.Y - height
		if math.Abs(delta) <= walkRayHitEpsilon || (previousDelta > 0 && delta < 0) {
			hit := refineRayGroundHit(ctx, eye, dir, distance)
			hx, hy := rayPointGATCell(hit)
			if !ctx.World.GAT.InBounds(hx, hy) || !ctx.World.GAT.Walkable(hx, hy) {
				return 0, 0, false
			}
			return hit.X, hit.Z, true
		}
		previousDelta = delta
	}
	return 0, 0, false
}

// refineRayGroundHit finds where the ray crosses the terrain near the coarse
// hit at distance. It scans the coarse step on both sides in fine sub-steps for
// the first above-to-below crossing and bisects it. With no crossing in that
// window (the ray only grazes the terrain) the coarse point is kept.
func refineRayGroundHit(ctx client.Context, eye, dir scene.Point3, distance float64) scene.Point3 {
	at := func(d float64) (scene.Point3, float64) {
		point := scene.Add3(eye, scene.Mul3(dir, d))
		return point, point.Y - scene.TerrainHeightAtRenderPoint(ctx.World, point.X, point.Z)
	}
	coarse, _ := at(distance)
	const subSteps = 16
	sub := walkRayStep / subSteps
	start := math.Max(1, distance-walkRayStep)
	lo := start
	_, loDelta := at(lo)
	// A coarse hit can sit up to walkRayHitEpsilon above the terrain, which
	// along a shallow ray is further than one march step from the crossing.
	end := distance + walkRayStep + walkRayHitEpsilon/math.Max(-dir.Y, 0.05)
	for d := start + sub; d <= end; d += sub {
		_, delta := at(d)
		if loDelta > 0 && delta <= 0 {
			hi := d
			for i := 0; i < 24; i++ {
				mid := (lo + hi) / 2
				if _, midDelta := at(mid); midDelta > 0 {
					lo = mid
				} else {
					hi = mid
				}
			}
			hit, _ := at(hi)
			return hit
		}
		lo, loDelta = d, delta
	}
	return coarse
}

func rayPointGATCell(point scene.Point3) (int, int) {
	return int(math.Floor(point.X)), int(math.Floor(point.Z))
}
