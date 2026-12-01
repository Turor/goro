package maps

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// DayCycle is one full game day in real time. Matthew approved a 1-hour day.
// Night and day each last half of the cycle. The server still only sends a
// binary night flag; the client fills in the time between those switches.
const DayCycle = time.Hour

// Phase of a day, in [0, 1). Midnight, sunrise, noon, sunset.
const (
	PhaseMidnight = 0.0
	PhaseSunrise  = 0.25
	PhaseNoon     = 0.5
	PhaseSunset   = 0.75
)

// Preview TOD names for GORO_PREVIEW_TOD (offline screenshots).
const (
	PreviewTODMorning = 0.30
	PreviewTODNoon    = PhaseNoon
	PreviewTODDusk    = 0.70
	PreviewTODNight   = PhaseMidnight
)

// SkyClock turns the server's binary night flag into a continuous phase.
// A day→night switch is sunset; a night→day switch is sunrise. Until the
// first switch, day starts at noon and night at midnight.
type SkyClock struct {
	phase     float64
	lastNight bool
	lastAt    time.Time
	started   bool
	override  *float64
}

// ParsePreviewTOD reads a preview time of day: morning, noon, dusk, night,
// or a 0–1 phase number.
func ParsePreviewTOD(value string) (float64, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "":
		return 0, false
	case "morning", "dawn", "sunrise":
		return PreviewTODMorning, true
	case "noon", "midday", "day":
		return PreviewTODNoon, true
	case "dusk", "sunset", "evening":
		return PreviewTODDusk, true
	case "night", "midnight":
		return PreviewTODNight, true
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil {
		return 0, false
	}
	return wrapPhase(f), true
}

// PreviewTODEnv is the developer override for the offline map preview.
const PreviewTODEnv = "GORO_PREVIEW_TOD"

func previewTODOverride() *float64 {
	if phase, ok := ParsePreviewTOD(os.Getenv(PreviewTODEnv)); ok {
		p := phase
		return &p
	}
	return nil
}

// SetOverride pins the clock to a phase (preview / screenshots). nil clears it.
func (c *SkyClock) SetOverride(phase *float64) {
	if phase == nil {
		c.override = nil
		return
	}
	p := wrapPhase(*phase)
	c.override = &p
}

// Phase is the current time of day. indoor keeps the clock at noon.
func (c *SkyClock) Phase(night bool, now time.Time, indoor bool) float64 {
	if c.override != nil {
		return *c.override
	}
	if indoor {
		return PhaseNoon
	}
	if now.IsZero() {
		now = time.Now()
	}
	if !c.started {
		c.started = true
		c.lastNight = night
		c.lastAt = now
		if night {
			c.phase = PhaseMidnight
		} else {
			c.phase = PhaseNoon
		}
		return c.phase
	}
	if night != c.lastNight {
		if night {
			c.phase = PhaseSunset
		} else {
			c.phase = PhaseSunrise
		}
		c.lastNight = night
		c.lastAt = now
		return c.phase
	}
	elapsed := now.Sub(c.lastAt)
	if elapsed < 0 {
		elapsed = 0
	}
	c.phase = wrapPhase(c.phase + elapsed.Seconds()/DayCycle.Seconds())
	c.lastAt = now
	return c.phase
}

func wrapPhase(phase float64) float64 {
	for phase < 0 {
		phase++
	}
	for phase >= 1 {
		phase--
	}
	return phase
}

func phaseIsNight(phase float64) bool {
	return phase < PhaseSunrise || phase >= PhaseSunset
}
