package actors

import (
	"testing"

	"github.com/kivutar/goro/game/effects"
)

func TestHoldActorBlursRestoresTrail(t *testing.T) {
	fx := &effects.System{ActorBlurs: map[uint32][]effects.ActorBlur{7: make([]effects.ActorBlur, 2)}}
	m := &System{}
	m.bindings.Effects = fx
	restore := m.holdActorBlurs(7)
	fx.ActorBlurs[7] = fx.ActorBlurs[7][:0]
	fx.ActorBlurs[7] = append(fx.ActorBlurs[7], effects.ActorBlur{}, effects.ActorBlur{}, effects.ActorBlur{})
	restore()
	if got := len(fx.ActorBlurs[7]); got != 2 {
		t.Fatalf("restored trail has %d blurs, want 2", got)
	}
	restore = m.holdActorBlurs(9)
	fx.ActorBlurs[9] = []effects.ActorBlur{{}}
	restore()
	if _, ok := fx.ActorBlurs[9]; ok {
		t.Fatal("sun-view draw left a new trail behind")
	}
}
