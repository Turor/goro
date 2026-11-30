package maps

import (
	"path"
	"strings"
	"time"

	"github.com/kivutar/goro/res"
)

// mapLampScales tones down the RSW point lights of maps that use them as
// dense decorative fill rather than as lamps. In Classic those lights only
// add the faint baked glow of the GND lightmap; at the Korangar intensity
// they light every bright surface to full albedo. Comodo (393 lights over
// pale sand around a purple dusk sun) washed out to about 1.5x its Classic
// brightness by day and ran hot at night.
//
// A general rule did not single these maps out: the baked lightmap glow is
// about 0.17 of the Korangar point-light sum on every map with lights, and
// light-density measures rank the sewers (already darker than Classic) above
// Comodo. So the scale is per map; maps not listed keep full-strength
// lamps.
//
// A scale has a day and a night value. Comodo keeps its lamps low by day,
// where the sun already lights the sand, and lets them carry the night.
var mapLampScales = map[string]lampScale{
	"comodo": {day: comodoDayLampScale, night: comodoNightLampScale},
}

type lampScale struct {
	day, night float32
}

const (
	comodoDayLampScale   = 0.1
	comodoNightLampScale = 0.2
)

// lampNightFade is how long the lamp scale takes to move between its day
// and night values when night starts or ends.
const lampNightFade = 2 * time.Second

// mapLampScale returns the point-light scale for the map the RSW belongs to.
// nightMix runs from 0 (day) to 1 (night).
func mapLampScale(rsw *res.RSW, nightMix float32) float32 {
	if rsw == nil {
		return 1
	}
	scale, ok := mapLampScales[rswMapName(rsw)]
	if !ok {
		return 1
	}
	mix := min(max(nightMix, 0), 1)
	return scale.day + (scale.night-scale.day)*mix
}

// stepLampNightMix moves mix toward night (1) or day (0) by the share of
// lampNightFade that elapsed.
func stepLampNightMix(mix float32, night bool, elapsed time.Duration) float32 {
	target := float32(0)
	if night {
		target = 1
	}
	if elapsed <= 0 {
		return mix
	}
	step := float32(elapsed.Seconds() / lampNightFade.Seconds())
	if mix < target {
		return min(mix+step, target)
	}
	return max(mix-step, target)
}

// lampNightMix is this frame's day/night blend for map lamp scales. Night
// arrives as an instant switch, so the blend eases over lampNightFade; a new
// map starts at its current state.
func (m *System) lampNightMix(rsw *res.RSW, now time.Time) float32 {
	if rsw != m.lampMixRSW || m.lampMixAt.IsZero() {
		m.lampMix = 0
		if m.Night {
			m.lampMix = 1
		}
	} else {
		m.lampMix = stepLampNightMix(m.lampMix, m.Night, now.Sub(m.lampMixAt))
	}
	m.lampMixRSW, m.lampMixAt = rsw, now
	return m.lampMix
}

// rswMapName is the map name from the RSW's ground file (data\comodo.gnd).
func rswMapName(rsw *res.RSW) string {
	name := strings.ToLower(strings.ReplaceAll(rsw.Files.GND, "\\", "/"))
	return strings.TrimSuffix(path.Base(name), ".gnd")
}
