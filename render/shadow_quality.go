package render

import "strings"

// Shadow quality for Enhanced lighting. Classic ignores this setting.
const (
	ShadowQualityOff  = "off"
	ShadowQualityLow  = "low"
	ShadowQualityHigh = "high"
)

// DefaultShadowQuality is the current Enhanced cascade setup (three maps).
const DefaultShadowQuality = ShadowQualityHigh

// ParseShadowQuality accepts off, low, or high (any case). Empty becomes high.
func ParseShadowQuality(value string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", ShadowQualityHigh:
		return ShadowQualityHigh, true
	case ShadowQualityLow:
		return ShadowQualityLow, true
	case ShadowQualityOff:
		return ShadowQualityOff, true
	default:
		return DefaultShadowQuality, false
	}
}

// ShadowCascadeCountFor is how many directional shadow maps this quality draws.
// Off draws none; low draws one mid-range cascade; high draws all three.
func ShadowCascadeCountFor(quality string) int {
	switch quality {
	case ShadowQualityOff:
		return 0
	case ShadowQualityLow:
		return 1
	default:
		return ShadowCascadeCount
	}
}

// ShadowLowExtent is the single cascade half-width (scene units) used at
// low quality, the same mid split as the high-quality second cascade.
const ShadowLowExtent float32 = 28

func (r *gpuRenderer) shadowCascadeCount() int {
	if r == nil {
		return 0
	}
	return ShadowCascadeCountFor(r.shadowQuality)
}
