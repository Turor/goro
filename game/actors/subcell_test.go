package actors

import (
	"math"
	"testing"
	"time"

	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/game/scene"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/session"
	worldstate "github.com/kivutar/goro/world"
)

func TestFixedRenderRoundTrip(t *testing.T) {
	if FixedToRender(10*256+128) != 10 {
		t.Fatalf("cell centre = %v", FixedToRender(10*256+128))
	}
	if got := FixedToRender(10 * 256); got != 9.5 {
		t.Fatalf("cell edge = %v", got)
	}
	for _, v := range []int32{0, 1, 127, 128, 255, 256, 99999} {
		if RenderToFixed(FixedToRender(v)) != v {
			t.Fatalf("round trip %d -> %d", v, RenderToFixed(FixedToRender(v)))
		}
		if int(math.Round(FixedToRender(v)+1e-9)) != int(v>>8) && v%256 != 0 {
			t.Fatalf("render %v does not round to cell %d", FixedToRender(v), v>>8)
		}
	}
}

func TestSubcellPathTimesTrueDistance(t *testing.T) {
	pts := []worldstate.SubPoint{{X: 0, Y: 0}, {X: 3, Y: 4}, {X: 3, Y: 6}}
	times := SubcellPathTimes(pts, 150)
	if times[1] != 750*time.Millisecond || times[2] != 1050*time.Millisecond {
		t.Fatalf("times = %v", times)
	}
	diag := SubcellPathTimes([]worldstate.SubPoint{{X: 0, Y: 0}, {X: 1, Y: 1}}, 150)
	if diag[1] != 212*time.Millisecond {
		t.Fatalf("diagonal cell = %v, want 212ms (true distance)", diag[1])
	}
}

func TestSubPathRenderPosition(t *testing.T) {
	pts := []worldstate.SubPoint{{X: 0, Y: 0}, {X: 3, Y: 4}}
	times := SubcellPathTimes(pts, 150)
	start := time.Unix(100, 0)
	actor := worldstate.Actor{X: 3, Y: 4, Moving: true, MoveStarted: start, MoveDuration: times[1], SubPath: pts, SubTimes: times, HasSubPath: true, FineX: 3, FineY: 4, HasFine: true}
	x, y := scene.ActorRenderPosition(actor, start.Add(375*time.Millisecond))
	if math.Abs(x-1.5) > 1e-9 || math.Abs(y-2) > 1e-9 {
		t.Fatalf("halfway = %v,%v", x, y)
	}
	x, y = scene.ActorRenderPosition(actor, start.Add(2*time.Second))
	if x != 3 || y != 4 {
		t.Fatalf("after walk = %v,%v", x, y)
	}
}

func TestStaleFineIgnoredByLegacyPosition(t *testing.T) {
	// A whole-cell packet that moves the actor elsewhere must win over an old fine point.
	actor := worldstate.Actor{X: 20, Y: 20, FineX: 10.3, FineY: 10.2, HasFine: true}
	if x, y := scene.ActorRenderPosition(actor, time.Now()); x != 20 || y != 20 {
		t.Fatalf("stale fine used: %v,%v", x, y)
	}
	actor.X, actor.Y = 10, 10
	if x, y := scene.ActorRenderPosition(actor, time.Now()); x != 10.3 || y != 10.2 {
		t.Fatalf("fine not used: %v,%v", x, y)
	}
}

func TestLegacyActorUnchangedWithoutSubcell(t *testing.T) {
	start := time.Unix(100, 0)
	actor := worldstate.Actor{X: 5, Y: 0, FromX: 0, FromY: 0, ToX: 5, ToY: 0, Moving: true, MoveStarted: start, MoveDuration: 750 * time.Millisecond}
	x, y := scene.ActorRenderPosition(actor, start.Add(375*time.Millisecond))
	if math.Abs(x-2.5) > 1e-9 || y != 0 {
		t.Fatalf("legacy lerp = %v,%v", x, y)
	}
}

func TestSubcellBlendFadesOut(t *testing.T) {
	now := time.Unix(200, 0)
	var actor worldstate.Actor
	actor.X, actor.Y = 7, 7
	actor.FineX, actor.FineY, actor.HasFine = 7.2, 7, true
	setSubcellBlend(&actor, 7.0, 7.0, 7.2, 7.0, now)
	if actor.BlendDuration != SubcellBlendDuration {
		t.Fatal("small correction must blend")
	}
	if x, _ := scene.ActorRenderPosition(actor, now); math.Abs(x-7.0) > 1e-9 {
		t.Fatalf("blend start = %v, want drawn 7.0", x)
	}
	if x, _ := scene.ActorRenderPosition(actor, now.Add(SubcellBlendDuration)); math.Abs(x-7.2) > 1e-9 {
		t.Fatalf("blend end = %v, want 7.2", x)
	}
	setSubcellBlend(&actor, 5.0, 7.0, 7.2, 7.0, now)
	if actor.BlendDuration != 0 {
		t.Fatal("large correction must snap")
	}
}

func subcellWalkCtx(now time.Time, estimateTick uint32) client.Context {
	sess := session.New()
	sess.AccountID = 100
	sess.SyncServerTick(estimateTick, now)
	w := &worldstate.World{Actors: map[uint32]worldstate.Actor{}}
	w.Player = worldstate.Actor{ID: 100, X: 10, Y: 10}
	return client.Context{World: w, Session: sess}
}

func subcellWalkPacket(startTick uint32) network.SubcellMove {
	return network.SubcellMove{
		ID:        100,
		StartTick: startTick,
		Speed:     150,
		Start:     network.SubcellPoint{X: 10*256 + 128, Y: 10*256 + 128},
		Waypoints: []network.SubcellPoint{{X: 16*256 + 128, Y: 10*256 + 128}},
	}
}

// A walk whose start tick reads a few ms ahead of the client's estimate of the
// server clock must start from its first point, not be drawn already finished.
func TestApplySubcellMoveTickAheadOfEstimateStartsWalk(t *testing.T) {
	now := time.Unix(1000, 0)
	for _, ahead := range []uint32{1, 3, 20} {
		ctx := subcellWalkCtx(now, 5000)
		if !ApplySubcellMove(ctx, subcellWalkPacket(5000+ahead), now) {
			t.Fatal("move not applied")
		}
		p := ctx.World.Player
		x, _ := scene.ActorRenderPosition(p, now)
		if x > 10.2 {
			t.Fatalf("tick %d ms ahead: drawn at x=%.2f, want the start (10)", ahead, x)
		}
		if !p.Moving || p.MoveDuration != 900*time.Millisecond {
			t.Fatalf("tick %d ms ahead: moving=%v duration=%v", ahead, p.Moving, p.MoveDuration)
		}
	}
}

// A late packet fast-forwards the walk by how late it is.
func TestApplySubcellMoveFastForwardsLatePacket(t *testing.T) {
	now := time.Unix(1000, 0)
	ctx := subcellWalkCtx(now, 5000)
	if !ApplySubcellMove(ctx, subcellWalkPacket(4700), now) {
		t.Fatal("move not applied")
	}
	x, _ := scene.ActorRenderPosition(ctx.World.Player, now)
	if x < 12.0-0.05 || x > 12.0+0.05 {
		t.Fatalf("300 ms late at 150 ms/cell: x = %.3f, want 12", x)
	}
}

// A clock estimate that is wildly off (seconds ahead of a short walk) is not
// taken as "the walk finished long ago".
func TestApplySubcellMoveBogusElapsedIgnored(t *testing.T) {
	now := time.Unix(1000, 0)
	ctx := subcellWalkCtx(now, 60000)
	if !ApplySubcellMove(ctx, subcellWalkPacket(1000), now) {
		t.Fatal("move not applied")
	}
	x, _ := scene.ActorRenderPosition(ctx.World.Player, now)
	if x > 10.2 {
		t.Fatalf("bogus elapsed: drawn at x=%.2f, want the start (10)", x)
	}
}
