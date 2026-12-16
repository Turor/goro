package render

import (
	"math"
	"testing"
)

var sunViewTestRays = [][3]float32{
	{0.3, -0.9, 0.2}, {-0.6, -0.5, 0.6}, {0.8, -0.25, -0.4}, {-0.2, -0.3, -0.9},
	{0.5, -0.5, 0}, {0, -0.6, 0.8}, {-0.7, -0.4, -0.1}, {0.05, -0.8, -0.6},
}

func near3(a, b [3]float32, eps float64) bool {
	for i := range a {
		if math.Abs(float64(a[i]-b[i])) > eps {
			return false
		}
	}
	return true
}

// TestSunViewYawMatchesCameraBasis checks the sun view is a scene camera
// looking along the sun ray: scene.Projection.CameraBasis gives yaw a
// forward (-sin, 0, cos) and right (cos, 0, sin). The right must also be the
// shadow sprite shader's side axis, cross(up, ray), so the caster drawn with
// the sun-view frame lands unmirrored.
func TestSunViewYawMatchesCameraBasis(t *testing.T) {
	for _, ray := range sunViewTestRays {
		yaw, right, ok := SunViewYaw(ray)
		if !ok {
			t.Fatalf("ray %v: no sun view", ray)
		}
		rad := yaw * math.Pi / 180
		h := normalize3([3]float32{ray[0], 0, ray[2]})
		forward := [3]float32{float32(-math.Sin(rad)), 0, float32(math.Cos(rad))}
		if !near3(forward, h, 1e-5) {
			t.Fatalf("ray %v: yaw %.2f forward %v, want the ray's horizontal direction %v", ray, yaw, forward, h)
		}
		camRight := [3]float32{float32(math.Cos(rad)), 0, float32(math.Sin(rad))}
		if !near3(camRight, right, 1e-5) {
			t.Fatalf("ray %v: right %v, camera right %v", ray, right, camRight)
		}
		side := normalize3(cross3([3]float32{0, 1, 0}, normalize3(ray)))
		if !near3(side, right, 1e-5) {
			t.Fatalf("ray %v: right %v is not the shader side axis %v", ray, right, side)
		}
		if yaw < 0 || yaw >= 360 {
			t.Fatalf("yaw %.2f outside [0, 360)", yaw)
		}
	}
	for _, ray := range [][3]float32{{}, {0, -1, 0}, {0.1, -1, 0.1}} {
		if _, _, ok := SunViewYaw(ray); ok {
			t.Fatalf("ray %v: want no sun view for a zero or overhead sun", ray)
		}
	}
}

// TestSunViewCasterIsNotMirroredForAnyCameraYaw checks the light-facing
// shadow card keeps the sun-view right axis for every camera yaw. The old
// caster took the camera-view frame and flipped its right axis toward the
// camera's right, which flips the silhouette when the camera turns past the
// sun's side.
func TestSunViewCasterIsNotMirroredForAnyCameraYaw(t *testing.T) {
	const scale = float32(0.0285)
	for _, ray := range sunViewTestRays {
		_, sunRight, _ := SunViewYaw(ray)
		input := scale3(sunRight, scale)
		right, up := LightFacingAxes(scale, ray, input)
		if !near3(right, input, 1e-6) {
			t.Fatalf("ray %v: shadow right %v, want the sun view right %v", ray, right, input)
		}
		if dot3(up, normalize3(ray)) > 1e-5 || up[1] >= 0 {
			t.Fatalf("ray %v: card up %v must stay perpendicular to the ray, head up", ray, up)
		}
		// Old behaviour: the right axis follows the camera, so it depends on yaw.
		flips := 0
		for yawDeg := 0; yawDeg < 360; yawDeg += 15 {
			rad := float64(yawDeg) * math.Pi / 180
			camRight := [3]float32{float32(math.Cos(rad)), 0, float32(math.Sin(rad))}
			old, _ := LightFacingAxes(scale, ray, scale3(camRight, scale))
			if dot3(old, input) < 0 {
				flips++
			}
		}
		if flips == 0 {
			t.Fatalf("ray %v: expected the camera-driven right axis to mirror for some yaws", ray)
		}
	}
}

func TestReplaceSunCastersFrom(t *testing.T) {
	img := NewImage(4, 8)
	ray := [3]float32{-0.6, -0.5, 0.6}
	_, sunRight, _ := SunViewYaw(ray)
	caster := func(x float32) WorldBillboardCommand {
		return WorldBillboardCommand{Texture: img, Width: 4, Height: 8, Center: [3]float32{x, 0, 0}, RightAxis: [3]float32{0.03, 0, 0}, Options: DrawTrianglesOptions{CastShadow: true, DepthWrite: true}}
	}
	f := NewFrame(64, 64)
	f.SetMapLighting(SunLight{Direction: ray}, nil, IdentityViewProjection(), IdentityViewProjection(), true)
	f.DrawWorldBillboard(caster(1))
	mark := f.BillboardMark()
	f.DrawWorldBillboard(caster(2))
	glow := caster(2)
	glow.Options.CastShadow = false
	f.DrawWorldBillboard(glow)

	scratch := NewFrame(1, 1)
	scratch.DrawWorldBillboard(glow)
	if n := f.ReplaceSunCastersFrom(mark, scratch); n != 0 {
		t.Fatalf("scratch without casters replaced %d", n)
	}
	sunCaster := caster(2)
	sunCaster.RightAxis = [3]float32{0, 0, -0.03}
	scratch.DrawWorldBillboard(sunCaster)
	if n := f.ReplaceSunCastersFrom(mark, scratch); n != 1 {
		t.Fatalf("replaced %d casters, want 1", n)
	}
	got := sunShadowCasters(f)
	if len(got) != 2 || got[0].Center[0] != 1 || got[1].Center[0] != 2 {
		t.Fatalf("sun casters %+v, want the untouched actor and the sun-view caster", got)
	}
	if !near3(got[1].RightAxis, scale3(sunRight, 0.03), 1e-6) {
		t.Fatalf("sun-view caster right %v, want sun right %v", got[1].RightAxis, scale3(sunRight, 0.03))
	}
	// The visible billboard keeps casting lamp shadows.
	if all := shadowCasterBillboards(f.worldBillboards); len(all) != 2 {
		t.Fatalf("lamp casters %d, want both visible actors", len(all))
	}
	f.BeginFrame()
	if len(f.sunViewCasters) != 0 || len(f.sunViewSkip) != 0 {
		t.Fatal("BeginFrame kept sun-view casters")
	}
	over := NewFrame(64, 64)
	over.SetMapLighting(SunLight{Direction: [3]float32{0, -1, 0}}, nil, IdentityViewProjection(), IdentityViewProjection(), true)
	over.DrawWorldBillboard(caster(1))
	if n := over.ReplaceSunCastersFrom(0, scratch); n != 0 {
		t.Fatal("an overhead sun must keep the camera-view caster")
	}
}
