package render

import "math"

// lampShadowMaxOpacity is the darkest a lamp-cast character card gets.
const lampShadowMaxOpacity = float32(0.5)

// lampShadowGain converts the map-light intensity (typically 10, 15 with
// starlight) and the lamp's falloff into a card alpha.
const lampShadowGain = float32(0.28)

// lampShadowMaxStretch caps how far a low-angle lamp may stretch a card,
// in scene units, so a distant lamp does not throw a shadow across the map.
const lampShadowMaxStretch = float32(8)

// lampShadowGroundDrop sits the card slightly below the sprite anchor so
// it does not z-fight the character's feet. Matches the gap between the
// actor sprite lift (0.2) and the classic blob lift (0.05).
const lampShadowGroundDrop = float32(0.15)

// lampShadowDepthBias is the classic ground-decal bias (1/32768).
const lampShadowDepthBias = float32(1) / 32768

// lampShadowLimit is how many nearby on lights may throw a character
// shadow card: Off none, Low the nearest, High up to two. Object (RSM)
// point-light shadows are not drawn; a per-lamp shadow map is too
// expensive on the software renderer.
func lampShadowLimit(quality string) int {
	q, _ := ParseShadowQuality(quality)
	switch q {
	case ShadowQualityOff:
		return 0
	case ShadowQualityLow:
		return 1
	default:
		return 2
	}
}

// AppendLampShadowCards adds ground-projected character silhouettes for
// the nearest in-range night lamps. Classic is unchanged. Lights that
// have already faded out for the day are skipped because they are absent
// from the frame's point-light list or have no intensity.
func AppendLampShadowCards(screen *Frame) {
	if screen == nil || !screen.EnhancedLighting() {
		return
	}
	limit := lampShadowLimit(screen.ShadowQuality())
	if limit == 0 || len(screen.pointLights) == 0 {
		return
	}
	casters := shadowCasterBillboards(screen.worldBillboards)
	for _, cmd := range casters {
		for _, lamp := range nearestLightsForShadow(cmd.Center, screen.pointLights, limit) {
			card, ok := lampShadowCard(cmd, lamp)
			if !ok {
				continue
			}
			screen.DrawWorldBillboard(card)
		}
	}
}

func nearestLightsForShadow(pos [3]float32, lights []PointLight, limit int) []PointLight {
	if limit <= 0 {
		return nil
	}
	type ranked struct {
		light PointLight
		score float32
	}
	best := make([]ranked, 0, limit)
	for _, light := range lights {
		if light.Range <= 0 || light.Intensity <= 0 {
			continue
		}
		dx := light.Position[0] - pos[0]
		dy := light.Position[1] - pos[1]
		dz := light.Position[2] - pos[2]
		d2 := dx*dx + dy*dy + dz*dz
		r2 := light.Range * light.Range
		if d2 >= r2 {
			continue
		}
		atten := 1 - d2/r2
		if atten < 0 {
			atten = 0
		}
		luma := 0.2126*light.Color[0] + 0.7152*light.Color[1] + 0.0722*light.Color[2]
		score := light.Intensity * atten * atten * luma
		if score <= 0 {
			continue
		}
		best = append(best, ranked{light: light, score: score})
		// Keep the slice short: drop the worst when we exceed limit.
		if len(best) > limit {
			worst := 0
			for i := 1; i < len(best); i++ {
				if best[i].score < best[worst].score {
					worst = i
				}
			}
			best[worst] = best[len(best)-1]
			best = best[:len(best)-1]
		}
	}
	// Nearest/strongest first.
	for i := 0; i < len(best); i++ {
		for j := i + 1; j < len(best); j++ {
			if best[j].score > best[i].score {
				best[i], best[j] = best[j], best[i]
			}
		}
	}
	out := make([]PointLight, len(best))
	for i, item := range best {
		out[i] = item.light
	}
	return out
}

// lampShadowCard projects the character billboard onto the ground along
// the lamp's ray, using the same light-facing axes as the sun shadow card.
func lampShadowCard(cmd WorldBillboardCommand, lamp PointLight) (WorldBillboardCommand, bool) {
	if cmd.Texture == nil || cmd.Width <= 0 || cmd.Height <= 0 {
		return WorldBillboardCommand{}, false
	}
	groundY := cmd.Center[1] - lampShadowGroundDrop
	toFeet := sub3([3]float32{cmd.Center[0], groundY, cmd.Center[2]}, lamp.Position)
	d2 := dot3(toFeet, toFeet)
	r2 := lamp.Range * lamp.Range
	if lamp.Range <= 0 || d2 >= r2 {
		return WorldBillboardCommand{}, false
	}
	// The lamp must sit above the ground card so the ray hits the floor.
	if toFeet[1] >= -0.05 {
		return WorldBillboardCommand{}, false
	}
	atten := 1 - d2/r2
	if atten < 0 {
		atten = 0
	}
	strength := lamp.Intensity / 10
	if strength < 0 {
		strength = 0
	}
	opacity := lamp.Color[0]*0.2126 + lamp.Color[1]*0.7152 + lamp.Color[2]*0.0722
	opacity *= atten * atten * strength * lampShadowGain
	if opacity > lampShadowMaxOpacity {
		opacity = lampShadowMaxOpacity
	}
	if opacity < 0.03 {
		return WorldBillboardCommand{}, false
	}
	axisScale := length3(cmd.RightAxis)
	if axisScale <= 0 {
		return WorldBillboardCommand{}, false
	}
	ray := normalize3(toFeet)
	right, up := LightFacingAxes(axisScale, ray, cmd.RightAxis)
	if right == ([3]float32{}) && up == ([3]float32{}) {
		return WorldBillboardCommand{}, false
	}
	origin := [3]float32{cmd.Center[0], groundY, cmd.Center[2]}
	groundRight, okR := projectOntoGround(add3(cmd.Center, right), lamp.Position, origin, groundY)
	groundUp, okU := projectOntoGround(add3(cmd.Center, up), lamp.Position, origin, groundY)
	if !okR || !okU {
		return WorldBillboardCommand{}, false
	}
	card := cmd
	card.Center = origin
	card.RightAxis = groundRight
	card.UpAxis = groundUp
	card.DepthUpAxis = [3]float32{}
	card.ColorR = 0
	card.ColorG = 0
	card.ColorB = 0
	card.ColorA = opacity
	card.DepthBias = lampShadowDepthBias
	card.Options.CastShadow = false
	card.Options.DepthWrite = false
	card.Options.Blend = BlendSourceOver
	return card, true
}

func projectOntoGround(point, lamp, origin [3]float32, groundY float32) ([3]float32, bool) {
	dir := sub3(point, lamp)
	if float32(math.Abs(float64(dir[1]))) < 1e-4 {
		return [3]float32{}, false
	}
	t := (groundY - point[1]) / dir[1]
	if t < 0 {
		t = 0
	}
	hit := add3(point, scale3(dir, t))
	delta := sub3(hit, origin)
	span := length3(delta)
	if span > lampShadowMaxStretch && span > 0 {
		delta = scale3(delta, lampShadowMaxStretch/span)
	}
	return delta, true
}

func length3(v [3]float32) float32 {
	return float32(math.Sqrt(float64(dot3(v, v))))
}
