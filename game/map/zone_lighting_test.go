package maps

import (
	"image/color"
	"testing"

	"github.com/kivutar/goro/game/scene"
	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/res"
)

func zoneTestGND() *res.GND {
	gnd := &res.GND{
		Width:     4,
		Height:    4,
		Textures:  []string{"missing.png"},
		Lightmaps: []res.GNDLightmap{{}},
		Surfaces:  []res.GNDSurface{{TextureID: 0, LightmapID: -1, Color: color.RGBA{R: 200, G: 180, B: 160, A: 255}}},
		Cells:     make([]res.GNDCell, 16),
	}
	for i := range gnd.Cells {
		gnd.Cells[i] = res.GNDCell{Top: 0}
	}
	return gnd
}

func zoneTestRSW() *res.RSW {
	return &res.RSW{Light: res.RSWLight{
		Longitude: 45,
		Latitude:  45,
		Diffuse:   [3]float32{1, 1, 1},
		Ambient:   [3]float32{0.2, 0.2, 0.2},
	}}
}

func zoneMeshFixture(t *testing.T) (*System, *res.Manager, *res.GND, *res.RSW) {
	t.Helper()
	m, ctx := mapTextureFixture(t)
	gnd := zoneTestGND()
	gnd.Textures = []string{"ground.png"}
	rsw := zoneTestRSW()
	return m, ctx.Resources, gnd, rsw
}

func firstMeshTint(t *testing.T, m *System, manager *res.Manager, gnd *res.GND, rsw *res.RSW) render.Vertex3D {
	t.Helper()
	screen := render.NewFrame(128, 128)
	m.DrawGNDMeshes(screen, manager, gnd, rsw, scene.Projection{PlayerX: 4, PlayerY: 4})
	if m.gndMeshCache == nil || len(m.gndMeshCache.chunks) == 0 {
		t.Fatal("no ground chunks")
	}
	for _, meshes := range m.gndMeshCache.chunks {
		for _, mesh := range meshes {
			verts := mesh.mesh.Vertices()
			if len(verts) > 0 {
				return verts[0]
			}
		}
	}
	t.Fatal("no ground vertices")
	return render.Vertex3D{}
}

func TestGNDMeshCacheTracksLightingMode(t *testing.T) {
	m, manager, gnd, rsw := zoneMeshFixture(t)
	if m.UnbakedLighting() {
		t.Fatal("new map system defaulted to Enhanced")
	}
	classic := firstMeshTint(t, m, manager, gnd, rsw)
	if m.Lighting(rsw).groundScale(scene.Point3{Y: 1}) == (scene.Point3{X: 1, Y: 1, Z: 1}) {
		t.Fatal("classic lighting did not bake vertex scale")
	}
	if m.gndMeshCache == nil || m.gndMeshCache.unbaked {
		t.Fatal("classic cache was marked unbaked")
	}
	m.SetUnbakedLighting(true)
	if m.gndMeshCache != nil {
		t.Fatal("switching to Enhanced kept the classic cache")
	}
	unbaked := firstMeshTint(t, m, manager, gnd, rsw)
	if !m.gndMeshCache.unbaked || !m.UnbakedLighting() {
		t.Fatal("Enhanced cache did not record the lighting mode")
	}
	if unbaked.ColorR == classic.ColorR && unbaked.ColorG == classic.ColorG && unbaked.ColorB == classic.ColorB {
		t.Fatalf("Enhanced vertices kept Classic baked tints: classic=%v enhanced=%v", classic, unbaked)
	}
}

func TestPreloadedAtlasSurvivesWhenModeAppliedBeforeLoad(t *testing.T) {
	m, ctx := mapTextureFixture(t)
	m.SetUnbakedLighting(true)
	for _, load := range m.TextureLoadTasks(ctx) {
		load()
	}
	if m.gndMeshCache == nil || !m.gndMeshCache.unbaked {
		t.Fatal("preload did not record Enhanced")
	}
	atlas := m.gndMeshCache.lightmapAtlas.image
	if atlas == nil {
		t.Fatal("preload missing lightmap atlas")
	}
	m.SetUnbakedLighting(true)
	if m.gndMeshCache == nil || m.gndMeshCache.lightmapAtlas.image != atlas {
		t.Fatal("first Enhanced apply after preload rebuilt the lightmap atlas")
	}
}

func TestMapChangeRebuildsClassicPreloadWhenEnhancedIsAppliedLate(t *testing.T) {
	m, ctx := mapTextureFixture(t)
	for _, load := range m.TextureLoadTasks(ctx) {
		load()
	}
	if m.gndMeshCache == nil || m.gndMeshCache.unbaked {
		t.Fatal("default preload was not Classic")
	}
	atlas := m.gndMeshCache.lightmapAtlas.image
	m.SetUnbakedLighting(true)
	if m.gndMeshCache != nil {
		t.Fatal("applying Enhanced late kept the Classic preloaded atlas")
	}
	if atlas == nil {
		t.Fatal("missing classic atlas")
	}
}

func TestToggleLightingModeMidLoadEndsCorrect(t *testing.T) {
	m, manager, gnd, rsw := zoneMeshFixture(t)
	m.SetUnbakedLighting(true)
	_ = firstMeshTint(t, m, manager, gnd, rsw)
	if !m.gndMeshCache.unbaked {
		t.Fatal("expected Enhanced cache")
	}
	m.SetUnbakedLighting(false)
	classic := firstMeshTint(t, m, manager, gnd, rsw)
	if m.gndMeshCache.unbaked {
		t.Fatal("toggle off kept the Enhanced cache")
	}
	m.SetUnbakedLighting(true)
	enhanced := firstMeshTint(t, m, manager, gnd, rsw)
	if !m.gndMeshCache.unbaked {
		t.Fatal("toggle back on kept the Classic cache")
	}
	if enhanced.ColorR == classic.ColorR && enhanced.ColorG == classic.ColorG && enhanced.ColorB == classic.ColorB {
		t.Fatal("retoggled Enhanced reused Classic vertex tints")
	}
}

func TestNewMapKeepsEnhancedWhenModeSetBeforeMeshBuild(t *testing.T) {
	m, manager, gndA, rsw := zoneMeshFixture(t)
	m.SetUnbakedLighting(true)
	_ = firstMeshTint(t, m, manager, gndA, rsw)
	// A zone change starts a new system the same way nextWorldMode does.
	next, managerB, gndB, rswB := zoneMeshFixture(t)
	if next.UnbakedLighting() {
		t.Fatal("new map system was already Enhanced before apply")
	}
	next.SetUnbakedLighting(true)
	tint := firstMeshTint(t, next, managerB, gndB, rswB)
	rsw = rswB
	if !next.UnbakedLighting() || !next.gndMeshCache.unbaked {
		t.Fatal("map B meshes were not built in Enhanced")
	}
	one := next.Lighting(rsw).groundScale(scene.Point3{Y: 1})
	if one != (scene.Point3{X: 1, Y: 1, Z: 1}) {
		t.Fatalf("map B still CPU-bakes light: %+v", one)
	}
	if tint.ColorA == 0 {
		t.Fatal("map B produced empty vertices")
	}
}
