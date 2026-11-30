package maps

import (
	"os"
	"strconv"
	"sync"
)

// lightmapGlowStrength is how much of the GND lightmap colour, the lamp glow
// Classic bakes into the ground, Enhanced adds back on top of its own lights.
// Colour only: the baked shadows stay out. Korangar adds none; at 0.3 the
// dungeons keep their torch-lit warmth without reaching Classic's flat glow.
const lightmapGlowStrength = 0.3

// lightmapGlowEnv overrides the strength for development (0 turns it off).
const lightmapGlowEnv = "GORO_DEV_LIGHTMAP_GLOW"

var lightmapGlowOnce = sync.OnceValue(func() float32 {
	return parseLightmapGlow(os.Getenv(lightmapGlowEnv))
})

func lightmapGlow() float32 {
	return lightmapGlowOnce()
}

func parseLightmapGlow(value string) float32 {
	if v, err := strconv.ParseFloat(value, 32); err == nil && v >= 0 && v <= 4 {
		return float32(v)
	}
	return lightmapGlowStrength
}
