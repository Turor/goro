package audio

import "time"

// sameSFXRetriggerDelay is the minimum time between two starts of the same
// non-ambient sound file. roBrowser uses the same 100ms same-sound delay so
// combat hits and skills can still overlap, while same-frame stacks do not.
const sameSFXRetriggerDelay = 100 * time.Millisecond

type sfxGateVoice struct {
	playing   bool
	lastStart time.Time
}

// sfxGate decides whether a sound file may start. Ambient and map sounds are
// exclusive: one voice per file. Other effects use a short re-trigger delay.
type sfxGate struct {
	voices map[string]sfxGateVoice
}

func (g *sfxGate) canStart(path string, now time.Time, ambient bool) bool {
	key := sfxFileKey(path)
	if key == "" {
		return false
	}
	voice := g.voices[key]
	if ambient {
		return !voice.playing
	}
	if voice.lastStart.IsZero() {
		return true
	}
	return !now.Before(voice.lastStart.Add(sameSFXRetriggerDelay))
}

func (g *sfxGate) started(path string, now time.Time, ambient bool) {
	key := sfxFileKey(path)
	if key == "" {
		return
	}
	if g.voices == nil {
		g.voices = make(map[string]sfxGateVoice)
	}
	voice := g.voices[key]
	voice.lastStart = now
	if ambient {
		voice.playing = true
	}
	g.voices[key] = voice
}

func (g *sfxGate) finished(path string) {
	key := sfxFileKey(path)
	voice, ok := g.voices[key]
	if !ok {
		return
	}
	voice.playing = false
	g.voices[key] = voice
}

func (g *sfxGate) isPlaying(path string) bool {
	return g.voices[sfxFileKey(path)].playing
}
