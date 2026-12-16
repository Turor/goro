package game

import (
	"bytes"
	"io"
	"net"
	"testing"
	"time"

	"github.com/kivutar/goro/game/scene"
	"github.com/kivutar/goro/network"
	world "github.com/kivutar/goro/world"
)

// walkingTarget makes actor 300 walk in a straight line along +x from fromX to
// toX on row y at speedMS per cell, elapsed into the walk.
func walkingTarget(fromX, toX, y, speedMS int, elapsed time.Duration, now time.Time) world.Actor {
	path := make([]world.WalkStep, 0, toX-fromX+1)
	for x := fromX; x <= toX; x++ {
		path = append(path, world.WalkStep{X: x, Y: y})
	}
	return world.Actor{
		ID: 300, Job: 1002, ObjectType: scene.ActorObjectTypeMob, HasObjectType: true,
		X: toX, Y: y, FromX: fromX, FromY: y, ToX: toX, ToY: y,
		Moving: true, MovePath: path, Speed: speedMS, MoveSpeed: speedMS,
		MoveStarted:  now.Add(-elapsed),
		MoveDuration: time.Duration(toX-fromX) * time.Duration(speedMS) * time.Millisecond,
	}
}

func TestAttackInterceptCellLeadsRetreatingTarget(t *testing.T) {
	now := time.Now()
	player := world.Actor{ID: 2000000, X: 10, Y: 20, Speed: 150}
	// 6 cells ahead, walking away at half the player's speed: met after ~1.35 s.
	target := walkingTarget(16, 30, 20, 300, 0, now)
	x, y := attackInterceptCell(player, target, now, 1)
	if y != 20 || x < 19 || x > 22 {
		t.Fatalf("intercept = %d,%d, want about 21,20 (ahead of the target, short of its walk end)", x, y)
	}
	// A target the player cannot catch is met where its walk ends.
	fast := walkingTarget(16, 30, 20, 100, 0, now)
	if x, _ := attackInterceptCell(player, fast, now, 1); x != 30 {
		t.Fatalf("uncatchable intercept x = %d, want the walk end 30", x)
	}
}

func TestAttackChaseAimsAtInterceptNotWalkEnd(t *testing.T) {
	ctx, server := movementControlContext(t)
	now := time.Now()
	ctx.World.Actors[300] = walkingTarget(16, 40, 20, 300, 0, now)
	m := &WorldMode{}
	m.requestAttack(ctx, ctx.World.Actors[300], "test")
	// The old chase walked to the end of the target's walk (38,20) and stood
	// there; the intercept is a few cells ahead of where the target is now.
	packet := readAnyMovementPacket(t, server)
	if packet.Y != 20 || packet.X < 18 || packet.X > 22 {
		t.Fatalf("chase walk = %d,%d, want the intercept near 19..21,20", packet.X, packet.Y)
	}
}

func TestRequestedAttackRechasesWhenTargetWalksAway(t *testing.T) {
	ctx, server := movementControlContext(t)
	now := time.Now()
	// The swing was requested next to the target; it has since walked 3 cells on.
	ctx.World.Actors[300] = walkingTarget(11, 25, 20, 300, 900*time.Millisecond, now)
	m := &WorldMode{pendingAttack: attackIntent{targetID: 300, mode: attackRepeat, requested: true}, lastAttackAt: now}
	m.updatePendingAttack(ctx, "test")
	packet := readAnyMovementPacket(t, server)
	if packet.X <= 14 {
		t.Fatalf("re-chase walked to %d,%d, want ahead of the target at 14,20", packet.X, packet.Y)
	}
	if m.pendingAttack.requested || m.pendingAttack.targetID != 300 {
		t.Fatal("escaped target did not resume the chase")
	}
	// Back in reach, the swing goes out at once rather than after the 1.2 s retry.
	ctx.World.SetPlayerPosition(15, 20, 0)
	m.walkAwaitingAck = false
	m.updatePendingAttack(ctx, "test")
	readLegacyBotTestActionPacket(t, server, 300, network.ActionAttack)
}

func TestRequestedAttackWaitsWhileTargetInReach(t *testing.T) {
	ctx, server := movementControlContext(t)
	now := time.Now()
	ctx.World.Actors[300] = walkingTarget(11, 25, 20, 300, 100*time.Millisecond, now)
	m := &WorldMode{pendingAttack: attackIntent{targetID: 300, mode: attackRepeat, requested: true}, lastAttackAt: now}
	assertNoBotTestPacket(t, server, func() error {
		m.updatePendingAttack(ctx, "test")
		return nil
	})
	if !m.pendingAttack.requested {
		t.Fatal("target still in reach cancelled the requested attack")
	}
}

func TestAttackDistanceFailureKeepsWalkingTargetMoving(t *testing.T) {
	ctx, server := movementControlContext(t)
	now := time.Now()
	ctx.World.Actors[300] = walkingTarget(11, 25, 20, 300, 900*time.Millisecond, now)
	m := &WorldMode{pendingAttack: attackIntent{targetID: 300, mode: attackRepeat, requested: true}}
	m.applyAttackFailureForDistance(ctx, network.AttackFailureForDistance{TargetID: 300, SourceX: 10, SourceY: 20, TargetX: 14, TargetY: 20, AttackRange: 1})
	if !scene.ActorIsMovingAt(ctx.World.Actors[300], time.Now()) {
		t.Fatal("0x0139 froze a target that is still walking where the client draws it")
	}
	readAnyMovementPacket(t, server)
	// A target the client has badly wrong is still corrected.
	ctx.World.Actors[300] = walkingTarget(11, 25, 20, 300, 900*time.Millisecond, now)
	m.pendingAttack.requested = true
	m.applyAttackFailureForDistance(ctx, network.AttackFailureForDistance{TargetID: 300, SourceX: 10, SourceY: 20, TargetX: 20, TargetY: 24, AttackRange: 1})
	if got := ctx.World.Actors[300]; got.X != 20 || got.Y != 24 || got.Moving {
		t.Fatalf("far-off target was not corrected: %+v", got)
	}
}

type movementPacket struct{ X, Y int }

// readAnyMovementPacket reads one legacy walk request and finds its cell.
func readAnyMovementPacket(t *testing.T, server net.Conn) movementPacket {
	t.Helper()
	want, _ := network.BuildWalkToXYPacketForClientDate(0, 0, 20080910)
	got := make([]byte, len(want))
	if err := server.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadFull(server, got); err != nil {
		t.Fatal(err)
	}
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			if p, _ := network.BuildWalkToXYPacketForClientDate(x, y, 20080910); bytes.Equal(p, got) {
				return movementPacket{X: x, Y: y}
			}
		}
	}
	t.Fatalf("not a walk request: % x", got)
	return movementPacket{}
}

func TestRequestedAttackRechasesTargetThatStoppedOutOfReach(t *testing.T) {
	ctx, server := movementControlContext(t)
	now := time.Now()
	// It walked two diagonal steps on after the swing and stopped there.
	target := ctx.World.Actors[300]
	target.X, target.Y = 12, 22
	ctx.World.Actors[300] = target
	m := &WorldMode{pendingAttack: attackIntent{targetID: 300, mode: attackRepeat, requested: true}, lastAttackAt: now}
	m.updatePendingAttack(ctx, "test")
	packet := readAnyMovementPacket(t, server)
	if scene.MaxInt(scene.AbsInt(packet.X-12), scene.AbsInt(packet.Y-22)) > 1 {
		t.Fatalf("re-chase walked to %d,%d, want next to the target at 12,22", packet.X, packet.Y)
	}
}
