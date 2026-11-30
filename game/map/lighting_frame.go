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
// the sun shadow cascades for this frame. enhanced false keeps
// lightmap-only shading.
func (m *System) SubmitMapLighting(screen *render.Frame, gnd *res.GND, rsw *res.RSW, projection scene.Projection, enhanced bool) {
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
	if enhanced {
		sun.LightmapGlow = lightmapGlow()
		if sun.LightmapGlow > 0 {
			sun.GlowMap = m.spriteGlowMap(gnd)
		}
	}
	intensity := float32(pointLightIntensity) * mapLampScale(rsw, m.lampNightMix(rsw, time.Now()))
	if day := sceneLightingFromRSW(rsw); enhanced && m.Night && m.StarlightNight && starlightOutdoor(day) {
		sun = starlightSun(sun, day)
		intensity *= starlightLampBoost
	}
	raw := withIntensity(m.mapPointLights(gnd, rsw), intensity)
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
	cascades := render.DirectionalShadowCascades(center, sun.Direction)
	screen.SetMapLighting(sun, render.VisibleLights(shaded), viewProj, cascades.ViewProj[render.ShadowCascadeCount-1], enhanced)
	screen.SetShadowCascades(cascades)
}

// LastLightStats returns the map light set of the last submitted frame.
func (m *System) LastLightStats() LightStats {
	if m == nil {
		return LightStats{}
	}
	return m.lightStats
}

// mapPointLights converts the RSW light objects to scene-space point lights
// once per map. Colors are the file's 0-1 floats; ranges use the position scale.
func (m *System) mapPointLights(gnd *res.GND, rsw *res.RSW) []render.PointLight {
	if rsw == nil || gnd == nil {
		m.pointLights, m.pointLightsRSW, m.pointLightsGND = nil, nil, nil
		return nil
	}
	if m.pointLightsRSW == rsw && m.pointLightsGND == gnd {
		return m.pointLights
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
	m.pointLights, m.pointLightsRSW, m.pointLightsGND = lights, rsw, gnd
	return lights
}
