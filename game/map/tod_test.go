package maps

import (
	"testing"
	"time"
)

func TestParsePreviewTOD(t *testing.T) {
	cases := map[string]float64{
		"morning":        PreviewTODMorning,
		"sunrise":        PreviewTODSunrise,
		"dawn":           PreviewTODSunrise,
		"predawn":        PreviewTODPreDawn,
		"afternoon":      PreviewTODLateAfternoon,
		"late-afternoon": PreviewTODLateAfternoon,
		"noon":           PreviewTODNoon,
		"dusk":           PreviewTODDusk,
		"early-night":    PreviewTODEarlyNight,
		"night":          PreviewTODNight,
		"0.4":            0.4,
	}
	for in, want := range cases {
		got, ok := ParsePreviewTOD(in)
		if !ok || absF(got-want) > 1e-9 {
			t.Fatalf("ParsePreviewTOD(%q) = %v, %v, want %v", in, got, ok, want)
		}
	}
	if _, ok := ParsePreviewTOD(""); ok {
		t.Fatal("empty preview should be unset")
	}
	if _, ok := ParsePreviewTOD("nope"); ok {
		t.Fatal("unknown preview name")
	}
}

func TestSkyClockStartsAndEasesTransitions(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	var c SkyClock
	if got := c.Phase(false, now, false); absF(got-PhaseNoon) > 1e-9 {
		t.Fatalf("first day frame = %v, want noon", got)
	}
	var n SkyClock
	if got := n.Phase(true, now, false); absF(got-PhaseMidnight) > 1e-9 {
		t.Fatalf("first night frame = %v, want midnight", got)
	}
	// After two minutes of day the clock has left noon, and a night
	// flag must not snap it to sunset in one frame.
	now = now.Add(2 * time.Minute)
	before := c.Phase(false, now, false)
	got := c.Phase(true, now, false)
	if absF(got-before) > 1e-9 {
		t.Fatalf("flag flip must not jump the phase, %v -> %v", before, got)
	}
	if absF(got-PhaseSunset) < 0.05 {
		t.Fatalf("day to night snapped to sunset immediately: %v", got)
	}
	// After the catch-up window the clock has arrived at sunset and
	// then advanced with the normal day cycle.
	later := now.Add(skyFlagCatchup + 2*time.Second)
	got = c.Phase(true, later, false)
	want := wrapPhase(PhaseSunset + 2.0/DayCycle.Seconds())
	if absF(got-want) > 1e-6 {
		t.Fatalf("after catch-up = %v, want %v", got, want)
	}
	// Night to day eases toward sunrise the same way.
	got = c.Phase(false, later, false)
	if absF(got-want) > 1e-9 {
		t.Fatalf("day flag flip jumped %v -> %v", want, got)
	}
	done := later.Add(skyFlagCatchup)
	if got := c.Phase(false, done, false); absF(got-PhaseSunrise) > 1e-6 {
		t.Fatalf("after day catch-up = %v, want sunrise", got)
	}
}

func TestSkyClockAdvancesWithCycleAndOverride(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	var c SkyClock
	c.Phase(false, now, false)
	later := now.Add(DayCycle / 4)
	got := c.Phase(false, later, false)
	// Noon plus a quarter day is sunset.
	if absF(got-PhaseSunset) > 1e-9 {
		t.Fatalf("advanced quarter day from noon = %v, want sunset", got)
	}
	phase := PreviewTODDusk
	c.SetOverride(&phase)
	if got := c.Phase(true, later.Add(time.Hour), false); absF(got-PreviewTODDusk) > 1e-9 {
		t.Fatalf("override = %v, want dusk", got)
	}
	if got := c.Phase(true, later, true); absF(got-PreviewTODDusk) > 1e-9 {
		t.Fatalf("override should win over indoor, got %v", got)
	}
	c.SetOverride(nil)
	if got := c.Phase(false, later, true); absF(got-PhaseNoon) > 1e-9 {
		t.Fatalf("indoor = %v, want noon", got)
	}
}

func TestPhaseIsNight(t *testing.T) {
	if phaseIsNight(PhaseNoon) || !phaseIsNight(PhaseMidnight) || !phaseIsNight(0.9) || phaseIsNight(0.4) {
		t.Fatal("night band should be [0, 0.25) and [0.75, 1)")
	}
}

func absF(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
