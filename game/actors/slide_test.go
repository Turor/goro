package actors

import (
	"testing"
	"time"

	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/game/scene"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/session"
	worldstate "github.com/kivutar/goro/world"
)

func TestApplyActorSlidePositionMovesAndInterpolates(t *testing.T) {
	world := worldstate.New()
	world.Player = worldstate.Actor{ID: 2000000, X: 10, Y: 20, Dir: 4}
	sessionState := &session.Session{AccountID: 2000000, PlayerX: 10, PlayerY: 20}
	ctx := client.Context{Session: sessionState, World: world}
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)

	ApplyActorSlidePositionAt(ctx, network.ActorSlidePosition{ID: 2000000, X: 14, Y: 20}, now)

	if world.Player.X != 14 || world.Player.Y != 20 || world.Player.Moving {
		t.Fatalf("player after slide start = %+v, want logical 14,20 and not walking", world.Player)
	}
	if sessionState.PlayerX != 14 || sessionState.PlayerY != 20 {
		t.Fatalf("session position = %d,%d, want 14,20", sessionState.PlayerX, sessionState.PlayerY)
	}
	if !scene.ActorHasSlideAt(world.Player, now) {
		t.Fatal("expected an in-progress visual slide")
	}
	mid := now.Add(world.Player.SlideDuration / 2)
	x, y := scene.ActorRenderPosition(world.Player, mid)
	if x < 11.5 || x > 12.5 || y != 20 {
		t.Fatalf("mid-slide render = %v,%v, want about 12,20", x, y)
	}
	end := now.Add(world.Player.SlideDuration)
	x, y = scene.ActorRenderPosition(world.Player, end)
	if x != 14 || y != 20 {
		t.Fatalf("end-slide render = %v,%v, want 14,20", x, y)
	}
}

func TestApplyActorSetPositionKeepsSlideToSameCell(t *testing.T) {
	world := worldstate.New()
	world.Actors[300] = worldstate.Actor{ID: 300, Name: "Porling", Appearance: true, X: 5, Y: 6}
	ctx := client.Context{Session: &session.Session{AccountID: 2000000}, World: world}
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)

	ApplyActorSlidePositionAt(ctx, network.ActorSlidePosition{ID: 300, X: 8, Y: 6}, now)
	ApplyActorSetPositionAt(ctx, network.ActorSetPosition{ID: 300, X: 8, Y: 6}, now.Add(10*time.Millisecond))

	actor := world.Actors[300]
	if actor.X != 8 || actor.Y != 6 || actor.Moving || actor.Name != "Porling" || !actor.Appearance {
		t.Fatalf("actor after fixpos = %+v", actor)
	}
	if !scene.ActorHasSlideAt(actor, now.Add(10*time.Millisecond)) {
		t.Fatal("fixpos to the same cell cancelled the slide")
	}
}

func TestApplyActorSetPositionSnapsWhenDestinationChanges(t *testing.T) {
	world := worldstate.New()
	world.Actors[300] = worldstate.Actor{ID: 300, Name: "Porling", X: 5, Y: 6}
	ctx := client.Context{Session: &session.Session{AccountID: 2000000}, World: world}
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)

	ApplyActorSlidePositionAt(ctx, network.ActorSlidePosition{ID: 300, X: 8, Y: 6}, now)
	ApplyActorSetPositionAt(ctx, network.ActorSetPosition{ID: 300, X: 9, Y: 7}, now.Add(10*time.Millisecond))

	actor := world.Actors[300]
	if actor.X != 9 || actor.Y != 7 || actor.Moving || scene.ActorHasSlideAt(actor, now.Add(10*time.Millisecond)) {
		t.Fatalf("actor after conflicting fixpos = %+v", actor)
	}
}

func TestApplyActorSlidePositionDoesNotCreateActors(t *testing.T) {
	world := worldstate.New()
	ctx := client.Context{Session: &session.Session{AccountID: 2000000}, World: world}
	ApplyActorSlidePositionAt(ctx, network.ActorSlidePosition{ID: 9001, X: 12, Y: 20}, time.Now())
	if len(world.Actors) != 0 {
		t.Fatalf("slide of unknown id created a phantom actor: %+v", world.Actors)
	}
}
