package app

import (
	"sync/atomic"

	"github.com/kivutar/goro/config"
)

type runtimeSettings struct {
	fullscreen       atomic.Bool
	vsync            atomic.Bool
	fps              atomic.Bool
	anisotropy       atomic.Int32
	textureUpscaling atomic.Bool
	smoothSprites    atomic.Bool
	msaa             atomic.Bool
	bloom            atomic.Bool
	ssao             atomic.Bool
	fxaa             atomic.Bool
	enhancedLighting atomic.Bool
	starlightNight   atomic.Bool
	shadowQuality    atomic.Value // string
}

func newRuntimeSettings(cfg config.Config) *runtimeSettings {
	settings := &runtimeSettings{}
	settings.fullscreen.Store(cfg.Window.Fullscreen)
	settings.vsync.Store(cfg.Render.VSync)
	settings.fps.Store(cfg.Render.FPS)
	settings.SetAnisotropy(cfg.Render.Anisotropy)
	settings.SetTextureUpscaling(cfg.Render.TextureUpscaling)
	settings.SetSmoothSprites(cfg.Render.SmoothSprites)
	settings.SetMSAA(cfg.Render.MSAA)
	settings.SetBloom(cfg.Render.Bloom)
	settings.SetSSAO(cfg.Render.SSAO)
	settings.SetFXAA(cfg.Render.FXAA)
	settings.SetEnhancedLighting(cfg.Render.EnhancedLighting)
	settings.SetStarlightNight(cfg.Render.StarlightNight)
	settings.SetShadowQuality(cfg.Render.ShadowQuality)
	return settings
}

func (s *runtimeSettings) TextureUpscaling() bool {
	return s != nil && s.textureUpscaling.Load()
}

func (s *runtimeSettings) SetTextureUpscaling(value bool) {
	if s != nil {
		s.textureUpscaling.Store(value)
	}
}

func (s *runtimeSettings) SmoothSprites() bool {
	return s == nil || s.smoothSprites.Load()
}

func (s *runtimeSettings) SetSmoothSprites(value bool) {
	if s != nil {
		s.smoothSprites.Store(value)
	}
}

func (s *runtimeSettings) Anisotropy() int {
	if s == nil {
		return 0
	}
	return int(s.anisotropy.Load())
}

func (s *runtimeSettings) SetAnisotropy(value int) {
	if s != nil {
		s.anisotropy.Store(int32(value))
	}
}

func (s *runtimeSettings) Fullscreen() bool {
	if s == nil {
		return false
	}
	return s.fullscreen.Load()
}

func (s *runtimeSettings) SetFullscreen(value bool) {
	if s != nil {
		s.fullscreen.Store(value)
	}
}

func (s *runtimeSettings) VSync() bool {
	if s == nil {
		return false
	}
	return s.vsync.Load()
}

func (s *runtimeSettings) SetVSync(value bool) {
	if s != nil {
		s.vsync.Store(value)
	}
}

func (s *runtimeSettings) FPS() bool {
	if s == nil {
		return false
	}
	return s.fps.Load()
}

func (s *runtimeSettings) SetFPS(value bool) {
	if s != nil {
		s.fps.Store(value)
	}
}

func (s *runtimeSettings) MSAA() bool {
	return s != nil && s.msaa.Load()
}

func (s *runtimeSettings) SetMSAA(value bool) {
	if s != nil {
		s.msaa.Store(value)
	}
}

func (s *runtimeSettings) Bloom() bool {
	return s != nil && s.bloom.Load()
}

func (s *runtimeSettings) SetBloom(value bool) {
	if s != nil {
		s.bloom.Store(value)
	}
}

func (s *runtimeSettings) SSAO() bool {
	return s != nil && s.ssao.Load()
}

func (s *runtimeSettings) SetSSAO(value bool) {
	if s != nil {
		s.ssao.Store(value)
	}
}

func (s *runtimeSettings) FXAA() bool {
	return s != nil && s.fxaa.Load()
}

func (s *runtimeSettings) SetFXAA(value bool) {
	if s != nil {
		s.fxaa.Store(value)
	}
}

func (s *runtimeSettings) EnhancedLighting() bool {
	return s != nil && s.enhancedLighting.Load()
}

func (s *runtimeSettings) SetEnhancedLighting(value bool) {
	if s != nil {
		s.enhancedLighting.Store(value)
	}
}

func (s *runtimeSettings) StarlightNight() bool {
	return s != nil && s.starlightNight.Load()
}

func (s *runtimeSettings) SetStarlightNight(value bool) {
	if s != nil {
		s.starlightNight.Store(value)
	}
}

func (s *runtimeSettings) ShadowQuality() string {
	if s == nil {
		return "high"
	}
	if value, ok := s.shadowQuality.Load().(string); ok && value != "" {
		return value
	}
	return "high"
}

func (s *runtimeSettings) SetShadowQuality(value string) {
	if s == nil {
		return
	}
	switch value {
	case "off", "low", "high":
		s.shadowQuality.Store(value)
	default:
		s.shadowQuality.Store("high")
	}
}
