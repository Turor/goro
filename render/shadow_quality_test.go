package render

import "testing"

func TestParseShadowQuality(t *testing.T) {
	cases := map[string]string{"": ShadowQualityHigh, "HIGH": ShadowQualityHigh, "low": ShadowQualityLow, "off": ShadowQualityOff}
	for in, want := range cases {
		got, ok := ParseShadowQuality(in)
		if !ok || got != want {
			t.Fatalf("ParseShadowQuality(%q) = %q, %v, want %q", in, got, ok, want)
		}
	}
	if _, ok := ParseShadowQuality("medium"); ok {
		t.Fatal("medium should be rejected")
	}
}

func TestShadowCascadeCountFor(t *testing.T) {
	if ShadowCascadeCountFor(ShadowQualityOff) != 0 || ShadowCascadeCountFor(ShadowQualityLow) != 1 || ShadowCascadeCountFor(ShadowQualityHigh) != 3 {
		t.Fatalf("counts off/low/high = %d/%d/%d", ShadowCascadeCountFor(ShadowQualityOff), ShadowCascadeCountFor(ShadowQualityLow), ShadowCascadeCountFor(ShadowQualityHigh))
	}
}

func TestDirectionalShadowCascadesForQuality(t *testing.T) {
	center := [3]float32{10, 0, 10}
	dir := [3]float32{-0.4, -0.8, -0.3}
	off := DirectionalShadowCascadesFor(center, dir, ShadowQualityOff)
	if off.ActiveCount() != 0 {
		t.Fatalf("off count = %d", off.ActiveCount())
	}
	low := DirectionalShadowCascadesFor(center, dir, ShadowQualityLow)
	if low.ActiveCount() != 1 || low.TexelWorld[0] == 0 {
		t.Fatalf("low cascades = %+v", low)
	}
	high := DirectionalShadowCascadesFor(center, dir, ShadowQualityHigh)
	if high.ActiveCount() != 3 || high.TexelWorld[2] == 0 {
		t.Fatalf("high cascades = %+v", high)
	}
}

func TestPlanFramePassesGatesShadows(t *testing.T) {
	enhanced := PlanFramePasses(PassOptions{Enhanced: true, Shadows: true})
	if _, ok := PassByName(enhanced, "directional-shadow"); !ok {
		t.Fatal("enhanced+shadows has no shadow pass")
	}
	off := PlanFramePasses(PassOptions{Enhanced: true, Shadows: false})
	if _, ok := PassByName(off, "directional-shadow"); ok {
		t.Fatal("enhanced with shadows off still has a shadow pass")
	}
	classic := PlanFramePasses(PassOptions{})
	if _, ok := PassByName(classic, "directional-shadow"); ok {
		t.Fatal("classic has a shadow pass")
	}
}
