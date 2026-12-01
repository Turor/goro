package maps

import (
	"time"

	"github.com/kivutar/goro/game/scene"
	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/res"
)

// rswLightUnits converts RSW light ranges (RO world units) to scene units,
// matching the 1/5 scale the RSW reader applies to object positions.
const rswLightUnits = 5

// pointLightIntensity is the shader multiplier for RSW light colors, as in Korangar.
const pointLightIntensity = 10

// LightStats is the map light set of the last submitted frame.
type LightStats struct {
	MapLights int
	OnScreen  []render.VisiblePointLight
	Shaded    int
}

// SubmitMapLighting publishes the map sun, the on-screen point-light set, and
// the sun (or moon) shadow cascades for this frame. enhanced false keeps
// lightmap-only shading and the static RSW sun; Classic does not run the
// day/night sky clock.
func (m *System) SubmitMapLighting(screen *render.Frame, gnd *res.GND, rsw *res.RSW, projection scene.Projection, enhanced bool, shadowQuality string) {
	if m == nil || screen == nil {
		return
	}
	lighting := m.Lighting(rsw)
	dir := lighting.Direction()
	sun := render.SunLight{
		Direction: [3]float32{float32(dir.X), float32(dir.Y), float32(dir.Z)},
		Color:     [3]float32{float32(lighting.Diffuse.X), float32(lighting.Diffuse.Y), float32(lighting.Diffuse.Z)},
		Ambient:   [3]float32{float32(lighting.ambient.X), float32(lighting.ambient.Y), float32(lighting.ambient.Z)},
		Unbaked:   enhanced && lighting.Unbaked(),
	}
	now := time.Now()
	lampFactor := float32(1)
	if enhanced {
		sun.LightmapGlow = lightmapGlow()
		day := sceneLightingFromRSW(rsw)
		indoor := !starlightOutdoor(day)
		phase := m.skyPhase(rsw, now, indoor)
		sky := EnhancedSky(rsw, phase, m.StarlightNight)
		sun = applySky(sun, sky)
		lampFactor = modelLampNightFactor(rsw, phase, indoor)
		if sun.LightmapGlow > 0 {
			sun.GlowMap = m.spriteGlowMap(gnd, rsw, lampFactor)
		}
	}
	intensity := float32(pointLightIntensity) * mapLampScale(rsw, m.lampNightMix(rsw, now))
	if enhanced && sun.Starlight {
		intensity *= starlightLampBoost
	}
	rswLights, modelLamps := m.mapPointLightSets(gnd, rsw)
	raw := assembleFrameLights(rswLights, modelLamps, intensity, lampFactor)
	var viewProj [16]float32
	for i, value := range projection.ViewProjection {
		viewProj[i] = float32(value)
	}
	visible := render.SelectVisiblePointLights(raw, viewProj, len(raw))
	shaded := visible
	if len(shaded) > render.MaxPointLights {
		shaded = shaded[:render.MaxPointLights]
	}
	m.lightStats = LightStats{MapLights: len(raw), OnScreen: visible, Shaded: len(shaded)}
	center := [3]float32{float32(projection.PlayerX), float32(projection.PlayerZ), float32(projection.PlayerY)}
	cascades := render.DirectionalShadowCascadesFor(center, sun.Direction, shadowQuality)
	shadowVP := cascades.ViewProj[0]
	if n := cascades.ActiveCount(); n > 0 {
		shadowVP = cascades.ViewProj[n-1]
	}
	screen.SetMapLighting(sun, render.VisibleLights(shaded), viewProj, shadowVP, enhanced)
	screen.SetShadowQuality(shadowQuality)
	screen.SetShadowCascades(cascades)
}

// LastLightStats returns the map light set of the last submitted frame.
func (m *System) LastLightStats() LightStats {
	if m == nil {
		return LightStats{}
	}
	return m.lightStats
}

// mapPointLights converts the RSW light objects, plus curated model lamps
// with no nearby RSW light, to scene-space point lights once per map.
// Colors are the file's 0-1 floats; ranges use the position scale.
func (m *System) mapPointLights(gnd *res.GND, rsw *res.RSW) []render.PointLight {
	if rsw == nil || gnd == nil {
		m.pointLights, m.pointLightRSWCount, m.pointLightsRSW, m.pointLightsGND = nil, 0, nil, nil
		return nil
	}
	if m.pointLightsRSW == rsw && m.pointLightsGND == gnd {
		return m.pointLights
	}
	lights := rswMapPointLights(gnd, rsw)
	m.pointLightRSWCount = len(lights)
	lights = append(lights, modelLampLights(gnd, rsw, lights)...)
	m.pointLights, m.pointLightsRSW, m.pointLightsGND = lights, rsw, gnd
	return lights
}

// rswMapPointLights converts the RSW light objects to scene-space point
// lights. Colors are the file's 0-1 floats; ranges use the position scale.
func rswMapPointLights(gnd *res.GND, rsw *res.RSW) []render.PointLight {
	if rsw == nil || gnd == nil {
		return nil
	}
	lights := make([]render.PointLight, 0, len(rsw.Lights))
	for _, light := range rsw.Lights {
		lights = append(lights, render.PointLight{
			Position: [3]float32{
				light.Position.X + float32(gnd.Width),
				light.Position.Y,
				light.Position.Z + float32(gnd.Height),
			},
			Color:     light.ColorF,
			Range:     light.Range / rswLightUnits,
			Intensity: pointLightIntensity,
		})
	}
	return lights
}

// SetPreviewTOD pins the Enhanced sky clock for the offline preview
// (GORO_PREVIEW_TOD). It also sets Night so lamp scales and starlight match
// that time of day. Classic preview lighting still uses the Night flag only.
func (m *System) SetPreviewTOD(value string) {
	if m == nil {
		return
	}
	phase, ok := ParsePreviewTOD(value)
	if !ok {
		return
	}
	m.skyClock.SetOverride(&phase)
	m.Night = phaseIsNight(phase)
}

func (m *System) skyPhase(rsw *res.RSW, now time.Time, indoor bool) float64 {
	if m == nil {
		if indoor {
			return PhaseNoon
		}
		var c SkyClock
		return c.Phase(false, now, indoor)
	}
	if m.skyRSW != rsw {
		override := m.skyClock.override
		m.skyClock = SkyClock{}
		m.skyClock.SetOverride(override)
		m.skyRSW = rsw
	}
	return m.skyClock.Phase(m.Night, now, indoor)
}
