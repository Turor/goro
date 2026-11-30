package maps

import (
	"math"
	"testing"

	"github.com/kivutar/goro/game/scene"
	"github.com/kivutar/goro/res"
)

func TestUnbakedLightingDropsCPUBakesAndUsesKorangarSun(t *testing.T) {
	rsw := &res.RSW{}
	rsw.Light.Longitude = 90
	rsw.Light.Latitude = 30
	rsw.Light.Diffuse = [3]float32{0.8, 0.7, 0.6}
	rsw.Light.Ambient = [3]float32{0.3, 0.3, 0.3}
	m := &System{}
	baked := m.Lighting(rsw)
	if baked.Unbaked() || baked.groundScale(scene.Point3{Y: 1}) == (scene.Point3{X: 1, Y: 1, Z: 1}) || baked.heightShade(10) == 1 {
		t.Fatal("default lighting lost its CPU bake")
	}
	m.gndMeshCache = &gndRetainedMeshCache{}
	m.SetUnbakedLighting(true)
	if m.gndMeshCache != nil {
		t.Fatal("switching the lighting model kept the baked ground meshes")
	}
	l := m.Lighting(rsw)
	one := scene.Point3{X: 1, Y: 1, Z: 1}
	if !l.Unbaked() || l.groundScale(scene.Point3{Y: 1}) != one || l.modelScaleFromWeight(0.2) != one || l.heightShade(10) != 1 {
		t.Fatalf("unbaked lighting still scales vertex colours: %+v", l)
	}
	lat := 30 * math.Pi / 180
	want := scene.Point3{X: math.Sin(lat), Y: -math.Cos(lat), Z: 0}
	got := l.Direction()
	if math.Abs(got.X-want.X) > 1e-9 || math.Abs(got.Y-want.Y) > 1e-9 || math.Abs(got.Z-want.Z) > 1e-9 {
		t.Fatalf("sun ray %+v, want Korangar %+v", got, want)
	}
	m.gndMeshCache = &gndRetainedMeshCache{}
	m.SetUnbakedLighting(true)
	if m.gndMeshCache == nil {
		t.Fatal("setting the same lighting model rebuilt the meshes")
	}
}
