package game

import (
	"testing"
	"time"

	"github.com/kivutar/goro/game/internal/testutil"
	maps "github.com/kivutar/goro/game/map"
	"github.com/kivutar/goro/network"
)

func TestSubcellWalkStoresTheDestinationMarkerWhenSent(t *testing.T) {
	ctx, server := movementControlContext(t)
	ctx.Session.TuroranFeatures = network.TuroranFeatureSubcell
	m := &WorldMode{}
	fx, fy := int32(30*256+40), int32(20*256+200)
	if !m.requestMoveTo(ctx, 30, 20, fx, fy, true, "test") {
		t.Fatal("move rejected")
	}
	testutil.ReadPackets(t, server, network.BuildSubcellWalkPacket(fx, fy))
	if !m.walkMarker.active || m.walkMarker.fx != fx || m.walkMarker.fy != fy {
		t.Fatalf("walk marker = %+v, want the sent point %d,%d", m.walkMarker, fx, fy)
	}
}

func TestWalkMarkerIsNotSetWithoutSubcell(t *testing.T) {
	ctx, server := movementControlContext(t)
	m := &WorldMode{}
	if !m.requestMoveTo(ctx, 30, 20, 30*256+40, 20*256+200, true, "test") {
		t.Fatal("move rejected")
	}
	readMovementPacket(t, server, 30, 20)
	if m.walkMarker.active {
		t.Fatalf("a whole-cell walk left a destination marker: %+v", m.walkMarker)
	}
	if subcellActive(ctx) {
		t.Fatal("sub-cell active without the feature bit")
	}
}

func TestNewWalkReplacesAndClearsTheDestinationMarker(t *testing.T) {
	ctx, server := movementControlContext(t)
	ctx.Session.TuroranFeatures = network.TuroranFeatureSubcell
	m := &WorldMode{}
	m.requestMoveTo(ctx, 30, 20, 30*256+40, 20*256+200, true, "test")
	testutil.ReadPackets(t, server, network.BuildSubcellWalkPacket(30*256+40, 20*256+200))

	// A second fine walk replaces the point as soon as it is requested, even
	// while the packet waits out the cooldown.
	m.walkAwaitingAck = false
	m.requestMoveTo(ctx, 12, 22, 12*256+7, 22*256+9, true, "test")
	if m.walkMarker.active {
		t.Fatalf("the old marker outlived the new request: %+v", m.walkMarker)
	}
	m.walkCooldownUntil = time.Time{}
	m.processQueuedWalk(ctx, time.Now())
	testutil.ReadPackets(t, server, network.BuildSubcellWalkPacket(12*256+7, 22*256+9))
	if !m.walkMarker.active || m.walkMarker.fx != 12*256+7 || m.walkMarker.fy != 22*256+9 {
		t.Fatalf("walk marker = %+v, want 12*256+7,22*256+9", m.walkMarker)
	}

	// A plain cell walk (a stop, an attack chase) leaves no marker.
	m.walkAwaitingAck = false
	m.walkCooldownUntil = time.Time{}
	m.requestWalk(ctx, 15, 20, "test")
	readMovementPacket(t, server, 15, 20)
	if m.walkMarker.active {
		t.Fatalf("a cell walk kept the old marker: %+v", m.walkMarker)
	}
}

func TestWalkMarkerClearsOnArrival(t *testing.T) {
	ctx, server := movementControlContext(t)
	ctx.Session.TuroranFeatures = network.TuroranFeatureSubcell
	m := &WorldMode{}
	now := time.Now()
	m.requestMoveTo(ctx, 30, 20, 30*256+40, 20*256+200, true, "test")
	testutil.ReadPackets(t, server, network.BuildSubcellWalkPacket(30*256+40, 20*256+200))

	// The request is still unanswered: the marker stays.
	m.updateWalkMarker(ctx, now.Add(100*time.Millisecond))
	if !m.walkMarker.active {
		t.Fatal("marker cleared before the server answered")
	}
	// The server answers and the player walks.
	m.walkAwaitingAck = false
	ctx.World.Player.Moving = true
	ctx.World.Player.MoveStarted = now
	ctx.World.Player.MoveDuration = time.Second
	m.updateWalkMarker(ctx, now.Add(300*time.Millisecond))
	if !m.walkMarker.active {
		t.Fatal("marker cleared while the player was still walking")
	}
	// The walk ends.
	m.updateWalkMarker(ctx, now.Add(1100*time.Millisecond))
	if m.walkMarker.active {
		t.Fatalf("marker survived arrival: %+v", m.walkMarker)
	}
}

func TestWalkMarkerClearsWhenTheServerAnswersWithNoWalk(t *testing.T) {
	ctx, server := movementControlContext(t)
	ctx.Session.TuroranFeatures = network.TuroranFeatureSubcell
	m := &WorldMode{}
	m.requestMoveTo(ctx, 30, 20, 30*256+40, 20*256+200, true, "test")
	testutil.ReadPackets(t, server, network.BuildSubcellWalkPacket(30*256+40, 20*256+200))
	m.walkAwaitingAck = false // a reply (or a map change) with the player standing still
	m.updateWalkMarker(ctx, time.Now())
	if m.walkMarker.active {
		t.Fatalf("marker kept after an answer without a walk: %+v", m.walkMarker)
	}
}

func TestWalkMarkerGivesUpOnAnUnansweredRequest(t *testing.T) {
	ctx, server := movementControlContext(t)
	ctx.Session.TuroranFeatures = network.TuroranFeatureSubcell
	m := &WorldMode{}
	now := time.Now()
	m.requestMoveTo(ctx, 30, 20, 30*256+40, 20*256+200, true, "test")
	testutil.ReadPackets(t, server, network.BuildSubcellWalkPacket(30*256+40, 20*256+200))
	m.updateWalkMarker(ctx, now.Add(900*time.Millisecond))
	if !m.walkMarker.active {
		t.Fatal("marker gave up before the walk gate did")
	}
	m.updateWalkMarker(ctx, now.Add(1100*time.Millisecond))
	if m.walkMarker.active {
		t.Fatal("marker outlived an unanswered request")
	}
}

func TestHoveredGroundPointMatchesTheClickedPoint(t *testing.T) {
	ctx, _ := movementControlContext(t)
	m := &WorldMode{}
	projection := clickGroundPoint(ctx, 30.37, 21.81)
	x, y, fx, fy, ok := m.hoveredGroundPoint(ctx, projection, ctx.Input.MouseX, ctx.Input.MouseY)
	if !ok {
		t.Fatal("no ground under the mouse")
	}
	wx, wy, wfx, wfy, _ := maps.ClickedGroundPoint(ctx, projection, ctx.Input.MouseX, ctx.Input.MouseY)
	if x != wx || y != wy || fx != wfx || fy != wfy {
		t.Fatalf("hovered %d,%d (%d,%d) differs from clicked %d,%d (%d,%d)", x, y, fx, fy, wx, wy, wfx, wfy)
	}
	assertExactPoint(t, fx, fy, 30.37, 21.81)
	// The cached answer, and the cell-only view of it, agree.
	cx, cy, cok := m.hoveredWalkCell(ctx, projection, ctx.Input.MouseX, ctx.Input.MouseY)
	if !cok || cx != x || cy != y {
		t.Fatalf("cached cell = %d,%d ok=%t, want %d,%d", cx, cy, cok, x, y)
	}
}
