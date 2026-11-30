package res

import (
	"image"
	"sync"
	"sync/atomic"
)

type iconUpscaleState struct {
	enabled atomic.Bool
	mu      sync.Mutex
	cache   map[image.Image]image.Image
}

// SetIconUpscaling records the live texture-upscaling setting for item and
// skill icons. Changing it does not drop cached sources; the next draw picks
// the matching result.
func (m *Manager) SetIconUpscaling(enabled bool) {
	if m != nil {
		m.icons.enabled.Store(enabled)
	}
}

// IconUpscaling reports whether item and skill icons should be upscaled.
func (m *Manager) IconUpscaling() bool {
	return m != nil && m.icons.enabled.Load()
}

// CachedIconUpscale returns a previously computed result for img, or stores
// the value produced by upscale. The source image is never modified. A nil
// receiver or nil source is a no-op.
func (m *Manager) CachedIconUpscale(img image.Image, upscale func(image.Image) image.Image) image.Image {
	if m == nil || img == nil || upscale == nil {
		return img
	}
	m.icons.mu.Lock()
	defer m.icons.mu.Unlock()
	if m.icons.cache == nil {
		m.icons.cache = make(map[image.Image]image.Image)
	}
	if cached, ok := m.icons.cache[img]; ok {
		return cached
	}
	out := upscale(img)
	m.icons.cache[img] = out
	return out
}
