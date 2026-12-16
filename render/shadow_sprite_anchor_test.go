package render

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

// groundHitAlongRay follows the light ray from p down to the plane y = groundY.
func groundHitAlongRay(p, ray [3]float32, groundY float32) ([3]float32, bool) {
	if math.Abs(float64(ray[1])) < 1e-6 {
		return [3]float32{}, false
	}
	t := (groundY - p[1]) / ray[1]
	return add3(p, scale3(ray, t)), true
}

// TestShadowSpriteRootAtFeetAcrossAngles checks the sun shadow caster card
// keeps the actor's ground contact on the vertical line through the feet for
// every camera yaw, facing and sun or moon direction. The novice soles sit
// about 7 px below the anchor, so the sole pixel is checked too: it must be
// straight below the anchor, never pushed sideways along the ground.
func TestShadowSpriteRootAtFeetAcrossAngles(t *testing.T) {
	const scale = float32(0.0285)
	const soleBelowAnchor = float32(7)
	feet := [3]float32{156.5, 0, 180.5}
	suns := [][3]float32{
		{0.3, -0.9, 0.2},
		{-0.6, -0.5, 0.6},
		{0.8, -0.25, -0.4},
		{-0.2, -0.3, -0.9},
		{0, -1, 0},
	}
	for yawDeg := 0; yawDeg < 360; yawDeg += 15 {
		yaw := float64(yawDeg) * math.Pi / 180
		cameraRight := [3]float32{float32(math.Cos(yaw)), 0, float32(math.Sin(yaw))}
		for facing := 0; facing < 8; facing++ {
			for _, sun := range suns {
				right, up := ShadowSpriteAxes(scale, sun, cameraRight)
				if math.Abs(float64(right[1])) > 1e-5 {
					t.Fatalf("yaw %d facing %d sun %v: right axis %v is not horizontal", yawDeg, facing, sun, right)
				}
				if math.Abs(float64(up[0])) > 1e-6 || math.Abs(float64(up[2])) > 1e-6 || up[1] >= 0 {
					t.Fatalf("yaw %d facing %d sun %v: up axis %v is not straight down", yawDeg, facing, sun, up)
				}
				if dot3(right, cameraRight) < 0 {
					t.Fatalf("yaw %d sun %v: shadow mirrored against the visible sprite", yawDeg, sun)
				}
				// Sole pixels sit below the anchor along the up axis.
				sole := add3(feet, scale3(up, soleBelowAnchor))
				if math.Hypot(float64(sole[0]-feet[0]), float64(sole[2]-feet[2])) > 1e-5 {
					t.Fatalf("yaw %d facing %d sun %v: sole pixel %v is offset sideways from the feet %v", yawDeg, facing, sun, sole, feet)
				}
				if sole[1] >= feet[1] {
					t.Fatalf("sole pixel %v is not below the feet %v", sole, feet)
				}
				hit, ok := groundHitAlongRay(feet, normalize3(sun), feet[1])
				if ok && length3(sub3(hit, feet)) > 1e-4 {
					t.Fatalf("anchor shadow %v misses the feet %v", hit, feet)
				}
			}
		}
	}
}

// TestLightFacingAxesTiltSoles documents why the sun caster is upright: the
// sun-perpendicular card used before leans, so sole pixels land beside the feet.
func TestLightFacingAxesTiltSoles(t *testing.T) {
	_, up := LightFacingAxes(0.0285, [3]float32{-0.6, -0.5, 0.6}, [3]float32{1, 0, 0})
	sole := scale3(up, 7)
	if math.Hypot(float64(sole[0]), float64(sole[2])) < 0.05 {
		t.Fatalf("expected the old light-facing card to lean, sole offset %v", sole)
	}
}

func TestShadowSpriteShaderKeepsCardUpright(t *testing.T) {
	if !strings.Contains(shadowSpriteShaderWGSL, "axes.up = vec3<f32>(0.0, -axis_scale, 0.0);") {
		t.Fatal("shadow sprite shader does not keep the caster card upright")
	}
}

// TestShadowSpritePushKeepsAnchorAndClearsSprite checks the caster push in
// shadow_sprite.wgsl: the upright caster card is moved SHADOW_SPRITE_PUSH
// world units away from the light along the sun ray. Sliding along the ray
// cannot move where the card lands on the ground, so the feet anchor stays
// put. The push must also exceed the 0.6 units sprite_light moves its shadow
// samples toward the sun, so those samples stay in front of the caster and
// the character does not shadow itself.
func TestShadowSpritePushKeepsAnchorAndClearsSprite(t *testing.T) {
	const spriteLightTowardSun = 0.6
	push := shadowSpriteShaderPush(t)
	if push <= spriteLightTowardSun {
		t.Fatalf("caster push %v must exceed the sprite_light toward-sun offset %v", push, spriteLightTowardSun)
	}
	feet := [3]float32{156.5, 0, 180.5}
	suns := [][3]float32{{0.3, -0.9, 0.2}, {-0.6, -0.5, 0.6}, {0.8, -0.25, -0.4}, {-0.2, -0.3, -0.9}, {0, -1, 0}}
	for yawDeg := 0; yawDeg < 360; yawDeg += 15 {
		yaw := float64(yawDeg) * math.Pi / 180
		cameraRight := [3]float32{float32(math.Cos(yaw)), 0, float32(math.Sin(yaw))}
		for _, sun := range suns {
			ray := normalize3(sun)
			right, up := ShadowSpriteAxes(0.0285, sun, cameraRight)
			for _, px := range [][2]float32{{0, 0}, {6, 7}, {-6, 7}, {0, -40}} {
				p := add3(feet, add3(scale3(right, px[0]), scale3(up, px[1])))
				before, ok1 := groundHitAlongRay(p, ray, feet[1])
				after, ok2 := groundHitAlongRay(add3(p, scale3(ray, push)), ray, feet[1])
				if ok1 != ok2 || (ok1 && length3(sub3(before, after)) > 1e-4) {
					t.Fatalf("yaw %d sun %v: push moved ground shadow of %v from %v to %v", yawDeg, sun, p, before, after)
				}
			}
		}
	}
}

func shadowSpriteShaderPush(t *testing.T) float32 {
	t.Helper()
	const prefix = "const SHADOW_SPRITE_PUSH: f32 = "
	i := strings.Index(shadowSpriteShaderWGSL, prefix)
	if i < 0 {
		t.Fatal("shadow sprite shader has no SHADOW_SPRITE_PUSH")
	}
	rest := shadowSpriteShaderWGSL[i+len(prefix):]
	end := strings.Index(rest, ";")
	var v float32
	if _, err := fmt.Sscanf(rest[:end], "%g", &v); err != nil {
		t.Fatalf("bad SHADOW_SPRITE_PUSH: %v", err)
	}
	return v
}
