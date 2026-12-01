package game

import (
	"image/color"
	"testing"

	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/config"
	"github.com/kivutar/goro/game/internal/testutil"
	maps "github.com/kivutar/goro/game/map"
	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/res"
	worldstate "github.com/kivutar/goro/world"
)

type lightingRuntime struct {
	enhanced  bool
	starlight bool
	quality   string
}

func (r *lightingRuntime) Fullscreen() bool           { return false }
func (r *lightingRuntime) SetFullscreen(bool)         {}
func (r *lightingRuntime) VSync() bool                { return false }
func (r *lightingRuntime) SetVSync(bool)              {}
func (r *lightingRuntime) FPS() bool                  { return false }
func (r *lightingRuntime) SetFPS(bool)                {}
func (r *lightingRuntime) Anisotropy() int            { return 0 }
func (r *lightingRuntime) SetAnisotropy(int)          {}
func (r *lightingRuntime) TextureUpscaling() bool     { return false }
func (r *lightingRuntime) SetTextureUpscaling(bool)   {}
func (r *lightingRuntime) SmoothSprites() bool        { return false }
func (r *lightingRuntime) SetSmoothSprites(bool)      {}
func (r *lightingRuntime) MSAA() bool                 { return false }
func (r *lightingRuntime) SetMSAA(bool)               {}
func (r *lightingRuntime) Bloom() bool                { return false }
func (r *lightingRuntime) SetBloom(bool)              {}
func (r *lightingRuntime) SSAO() bool                 { return false }
func (r *lightingRuntime) SetSSAO(bool)               {}
func (r *lightingRuntime) FXAA() bool                 { return false }
func (r *lightingRuntime) SetFXAA(bool)               {}
func (r *lightingRuntime) EnhancedLighting() bool     { return r != nil && r.enhanced }
func (r *lightingRuntime) SetEnhancedLighting(v bool) { r.enhanced = v }
func (r *lightingRuntime) StarlightNight() bool       { return r != nil && r.starlight }
func (r *lightingRuntime) SetStarlightNight(v bool)   { r.starlight = v }
func (r *lightingRuntime) ShadowQuality() string {
	if r == nil || r.quality == "" {
		return "high"
	}
	return r.quality
}
func (r *lightingRuntime) SetShadowQuality(v string) { r.quality = v }

func zoneWorld(name string) *worldstate.World {
	w := worldstate.New()
	w.MapName = name
	w.GND = &res.GND{
		Width:     4,
		Height:    4,
		Textures:  []string{"missing.png"},
		Lightmaps: []res.GNDLightmap{{}},
		Surfaces:  []res.GNDSurface{{TextureID: 0, LightmapID: -1, Color: color.RGBA{R: 200, G: 180, B: 160, A: 255}}},
		Cells:     make([]res.GNDCell, 16),
	}
	for i := range w.GND.Cells {
		w.GND.Cells[i] = res.GNDCell{Top: 0}
	}
	w.RSW = &res.RSW{Light: res.RSWLight{
		Longitude: 45,
		Latitude:  45,
		Diffuse:   [3]float32{1, 1, 1},
		Ambient:   [3]float32{0.2, 0.2, 0.2},
	}}
	return w
}

func zoneReady(t *testing.T, mode *WorldMode, runtime *lightingRuntime, mapName string) client.Context {
	t.Helper()
	ctx := testutil.MapTextureContext(t)
	ctx.Runtime = runtime
	ctx.Config.Render.EnhancedLighting = false
	ctx.Config.Render.ShadowQuality = "high"
	ctx.ScreenW, ctx.ScreenH = 128, 128
	ctx.World.MapName = mapName
	if ctx.World.GND != nil && len(ctx.World.GND.Surfaces) == 0 {
		ctx.World.GND.Surfaces = []res.GNDSurface{{TextureID: 0, LightmapID: -1, Color: color.RGBA{R: 200, G: 180, B: 160, A: 255}}}
	}
	if mode.mapScene.Textures == nil {
		mode.mapScene.Textures = make(map[string]*render.Image)
		mode.mapScene.TextureMiss = make(map[string]struct{})
	}
	if ctx.World != nil {
		ctx.World.RSM = nil
		if ctx.World.RSW != nil {
			ctx.World.RSW.Models = nil
		}
	}
	return ctx
}

func TestZoneChangeAppliesEnhancedLightingBeforeFirstDraw(t *testing.T) {
	runtime := &lightingRuntime{enhanced: true, quality: "high"}
	mode := NewWorldMode()
	ctx := zoneReady(t, mode, runtime, "map_a")
	if mode.mapScene.UnbakedLighting() {
		t.Fatal("new WorldMode defaulted to Enhanced")
	}
	mode.applyLightingMode(ctx)
	if !mode.mapScene.UnbakedLighting() || !ctx.World.UnbakedLighting {
		t.Fatal("Enhanced was not applied before map A built meshes")
	}

	next := mode.nextWorldMode()
	ctxB := zoneReady(t, next, runtime, "map_b")
	if next.mapScene.UnbakedLighting() {
		t.Fatal("zone change started a Classic map system")
	}
	next.applyLightingMode(ctxB)
	if !next.mapScene.UnbakedLighting() || !ctxB.World.UnbakedLighting {
		t.Fatal("map B did not pick up Enhanced before load")
	}
}

func TestLoadingAndUploadFramesKeepEnhancedUniforms(t *testing.T) {
	runtime := &lightingRuntime{enhanced: true, quality: "high"}
	mode := NewWorldMode()
	ctx := zoneReady(t, mode, runtime, "map_b")
	mode.applyLightingMode(ctx)
	mode.loading = maps.NewUnpreparedLoading()

	screen := render.NewFrame(128, 128)
	screen.BeginFrame()
	mode.Draw(ctx, screen)
	if !screen.EnhancedLighting() {
		t.Fatal("loading frame published Classic lighting uniforms")
	}
	if !screen.MapSunLight().Unbaked || screen.MapSunLight().LightmapGlow <= 0 {
		t.Fatalf("loading frame sun was not Enhanced: %+v", screen.MapSunLight())
	}

	mode.loading = nil
	blank := render.NewImage(2, 2)
	blank.Fill(color.RGBA{A: 255})
	mode.mapScene.Images.Uploads = []*render.Image{blank}
	screen = render.NewFrame(128, 128)
	screen.BeginFrame()
	mode.Draw(ctx, screen)
	if !screen.EnhancedLighting() {
		t.Fatal("texture upload frame published Classic lighting uniforms")
	}
	if len(screen.WorldMeshes()) != 0 {
		t.Fatal("upload frame drew the world before textures were ready")
	}

	mode.mapScene.Images.Uploads = nil
	screen = render.NewFrame(128, 128)
	screen.BeginFrame()
	enhanced, quality := mode.applyLightingMode(ctx)
	mode.publishFrameLighting(ctx, screen, enhanced, quality)
	if !screen.EnhancedLighting() || !screen.MapSunLight().Unbaked {
		t.Fatalf("first world frame after the load was not Enhanced: light=%t sun=%+v", screen.EnhancedLighting(), screen.MapSunLight())
	}
}

func TestToggleLightingMidLoadEndsCorrect(t *testing.T) {
	runtime := &lightingRuntime{enhanced: true, quality: "high"}
	mode := NewWorldMode()
	ctx := zoneReady(t, mode, runtime, "map_b")
	mode.applyLightingMode(ctx)
	mode.loading = maps.NewUnpreparedLoading()

	runtime.SetEnhancedLighting(false)
	mode.applyLightingMode(ctx)
	if mode.mapScene.UnbakedLighting() || ctx.World.UnbakedLighting {
		t.Fatal("mid-load toggle off left Enhanced meshes armed")
	}
	screen := render.NewFrame(128, 128)
	screen.BeginFrame()
	mode.Draw(ctx, screen)
	if screen.EnhancedLighting() || screen.MapSunLight().Unbaked {
		t.Fatal("mid-load Classic toggle still published Enhanced uniforms")
	}

	runtime.SetEnhancedLighting(true)
	mode.applyLightingMode(ctx)
	if !mode.mapScene.UnbakedLighting() {
		t.Fatal("toggling Enhanced back on mid-load did not take")
	}
	mode.loading = nil
	screen = render.NewFrame(128, 128)
	screen.BeginFrame()
	enhanced, quality := mode.applyLightingMode(ctx)
	mode.publishFrameLighting(ctx, screen, enhanced, quality)
	if !screen.EnhancedLighting() || !screen.MapSunLight().Unbaked {
		t.Fatal("first frame after a mid-load toggle was not Enhanced")
	}
}

func TestConfigEnhancedIsUsedWhenRuntimeIsNil(t *testing.T) {
	mode := NewWorldMode()
	cfg := config.Config{}
	cfg.Render.EnhancedLighting = true
	ctx := client.Context{Config: cfg, World: zoneWorld("map_a")}
	mode.applyLightingMode(ctx)
	if !mode.mapScene.UnbakedLighting() {
		t.Fatal("config Enhanced lighting was ignored without a runtime")
	}
}
