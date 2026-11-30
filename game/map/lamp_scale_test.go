package maps

import (
	"testing"
	"time"

	"github.com/kivutar/goro/res"
)

func TestMapLampScaleTonesDownOnlyListedMaps(t *testing.T) {
	comodo := &res.RSW{}
	comodo.Files.GND = "comodo.gnd"
	if got := mapLampScale(comodo, 0); got != comodoDayLampScale {
		t.Fatalf("comodo day lamp scale = %v", got)
	}
	if got := mapLampScale(comodo, 1); got != comodoNightLampScale {
		t.Fatalf("comodo night lamp scale = %v", got)
	}
	if got := mapLampScale(comodo, 0.5); got < 0.149 || got > 0.151 {
		t.Fatalf("comodo half-way lamp scale = %v, want 0.15", got)
	}
	if mapLampScale(comodo, -1) != comodoDayLampScale || mapLampScale(comodo, 2) != comodoNightLampScale {
		t.Fatal("night mix not clamped")
	}
	upper := &res.RSW{}
	upper.Files.GND = "data\\Comodo.GND"
	if got := mapLampScale(upper, 0); got != comodoDayLampScale {
		t.Fatalf("path and case not normalised: %v", got)
	}
	for _, name := range []string{"pay_dun00.gnd", "prt_sewb1.gnd", "comodo2.gnd", ""} {
		other := &res.RSW{}
		other.Files.GND = name
		for _, mix := range []float32{0, 0.5, 1} {
			if got := mapLampScale(other, mix); got != 1 {
				t.Fatalf("%q lamp scale at %v = %v, want 1", name, mix, got)
			}
		}
	}
	if mapLampScale(nil, 1) != 1 {
		t.Fatal("nil RSW scaled")
	}
}

func TestStepLampNightMix(t *testing.T) {
	if got := stepLampNightMix(0, true, lampNightFade/4); got < 0.249 || got > 0.251 {
		t.Fatalf("quarter fade toward night = %v", got)
	}
	if got := stepLampNightMix(0.9, true, lampNightFade); got != 1 {
		t.Fatalf("fade overshoots night: %v", got)
	}
	if got := stepLampNightMix(0.1, false, lampNightFade); got != 0 {
		t.Fatalf("fade overshoots day: %v", got)
	}
	if got := stepLampNightMix(0.4, false, 0); got != 0.4 {
		t.Fatalf("no time passed but mix moved: %v", got)
	}
}

func TestLampNightMixSnapsOnNewMapAndEases(t *testing.T) {
	a, b := &res.RSW{}, &res.RSW{}
	m := &System{Night: true}
	now := time.Unix(1000, 0)
	if got := m.lampNightMix(a, now); got != 1 {
		t.Fatalf("first frame at night = %v, want 1", got)
	}
	m.Night = false
	now = now.Add(lampNightFade / 2)
	if got := m.lampNightMix(a, now); got < 0.49 || got > 0.51 {
		t.Fatalf("half-way to day = %v", got)
	}
	if got := m.lampNightMix(b, now); got != 0 {
		t.Fatalf("new map by day = %v, want 0", got)
	}
}
