package audio

import (
	"testing"
	"time"
)

func TestSFXGateDedupesAmbientWhilePlaying(t *testing.T) {
	var gate sfxGate
	now := time.Unix(20, 0)
	if !gate.canStart(`wav\water.wav`, now, true) {
		t.Fatal("first ambient play should start")
	}
	gate.started("water.wav", now, true)
	if gate.canStart("WATER.WAV", now.Add(10*time.Millisecond), true) {
		t.Fatal("second ambient play of the same file should be blocked while the first is playing")
	}
	if !gate.isPlaying(`data\wav\water.wav`) {
		t.Fatal("gate should treat path aliases as the same file")
	}
}

func TestSFXGateAllowsAmbientRetriggerAfterFinish(t *testing.T) {
	var gate sfxGate
	now := time.Unix(20, 0)
	gate.started("water.wav", now, true)
	if gate.canStart("water.wav", now.Add(time.Second), true) {
		t.Fatal("ambient play should stay blocked until the voice finishes")
	}
	gate.finished("water.wav")
	if gate.isPlaying("water.wav") {
		t.Fatal("finished ambient voice should not be marked playing")
	}
	if !gate.canStart("water.wav", now.Add(time.Second), true) {
		t.Fatal("ambient play should start again after the voice finishes")
	}
}

func TestSFXGateRetriggerCooldownForNonAmbient(t *testing.T) {
	var gate sfxGate
	now := time.Unix(20, 0)
	if !gate.canStart("hit.wav", now, false) {
		t.Fatal("first combat play should start")
	}
	gate.started("hit.wav", now, false)
	if !gate.isPlaying("hit.wav") {
		// combat starts must not take the exclusive ambient slot
	}
	if gate.isPlaying("hit.wav") {
		t.Fatal("combat plays must not mark the exclusive ambient voice as playing")
	}
	if gate.canStart("hit.wav", now.Add(sameSFXRetriggerDelay-time.Millisecond), false) {
		t.Fatal("same combat effect should not restart during the re-trigger cooldown")
	}
	if !gate.canStart("hit.wav", now.Add(sameSFXRetriggerDelay), false) {
		t.Fatal("combat effect should be allowed after the re-trigger cooldown, even if the first voice is still playing")
	}
}
