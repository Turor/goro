package maps

import "testing"

func TestLightmapGlowDefaultAndOverride(t *testing.T) {
	cases := map[string]float32{"": lightmapGlowStrength, "x": lightmapGlowStrength, "-1": lightmapGlowStrength, "9": lightmapGlowStrength, "0": 0, "0.5": 0.5}
	for in, want := range cases {
		if got := parseLightmapGlow(in); got != want {
			t.Fatalf("parseLightmapGlow(%q) = %v, want %v", in, got, want)
		}
	}
	if lightmapGlowStrength != 0.3 {
		t.Fatalf("default glow %v, want 0.3", lightmapGlowStrength)
	}
}
