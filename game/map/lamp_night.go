package maps

import (
	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/res"
)

// modelLampMinFactor is the smallest dusk mix that still submits a curated
// model lamp. Below this the light is skipped so it does not take a slot in
// the Enhanced point-light budget.
const modelLampMinFactor = 1.0 / 255.0

// modelLampNightFactor is how much a curated model lamp contributes at this
// moment in the Enhanced day cycle: 0 in daylight, 1 at night, fading with
// the sun through the same twilight band used by the sun/moon sky. Indoor
// and always-noon maps (caves and other dim-sun interiors) stay at 1,
// because the sky clock is pinned at noon and those maps do not go through
// dusk. Following the binary night flag instead would flicker cave lanterns
// whenever the server toggles night.
//
// Original RSW-authored lights are not scaled by this factor. They keep the
// existing per-map day/night scale (Comodo 0.1/0.2, others 1.0) and stay in
// the light list all day. Gravity placed them as static fill, interiors, or
// dungeon lighting, and this client does not try to classify them as lamp
// posts. Towns whose street lamps came from the curated model table had no
// RSW lights at those posts, so those posts go fully dark by day.
func modelLampNightFactor(rsw *res.RSW, phase float64, indoor bool) float32 {
	if indoor {
		return 1
	}
	_, sunElev := bodyDirection(korangarSunDirection(rsw), wrapPhase(phase), false)
	return 1 - fadeElevation(sunElev)
}

// assembleFrameLights applies intensity to RSW lights and, when the model
// lamp factor is above modelLampMinFactor, the same night intensity times
// that factor to curated model lamps. Day-off lamps are omitted so they do
// not consume the Enhanced point-light budget.
func assembleFrameLights(rswLights, modelLamps []render.PointLight, intensity, lampFactor float32) []render.PointLight {
	useLamps := lampFactor >= modelLampMinFactor && len(modelLamps) > 0
	n := len(rswLights)
	if useLamps {
		n += len(modelLamps)
	}
	if n == 0 {
		return nil
	}
	out := make([]render.PointLight, 0, n)
	out = append(out, rswLights...)
	if useLamps {
		out = append(out, modelLamps...)
	}
	lampIntensity := intensity * lampFactor
	for i := range out {
		if i < len(rswLights) {
			out[i].Intensity = intensity
		} else {
			out[i].Intensity = lampIntensity
		}
	}
	return out
}

func (m *System) mapPointLightSets(gnd *res.GND, rsw *res.RSW) (rswLights, modelLamps []render.PointLight) {
	if m == nil {
		return nil, nil
	}
	_ = m.mapPointLights(gnd, rsw)
	n := m.pointLightRSWCount
	if n < 0 {
		n = 0
	}
	if n > len(m.pointLights) {
		n = len(m.pointLights)
	}
	return m.pointLights[:n], m.pointLights[n:]
}
