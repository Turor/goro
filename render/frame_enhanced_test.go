package render

import "testing"

func TestSetEnhancedLightingWithoutMapSun(t *testing.T) {
	f := NewFrame(8, 8)
	f.BeginFrame()
	if f.EnhancedLighting() {
		t.Fatal("BeginFrame left Enhanced on")
	}
	f.SetEnhancedLighting(true)
	if !f.EnhancedLighting() {
		t.Fatal("SetEnhancedLighting did not stick")
	}
	if (f.MapSunLight() != SunLight{}) {
		t.Fatal("SetEnhancedLighting published a sun")
	}
	f.BeginFrame()
	if f.EnhancedLighting() {
		t.Fatal("BeginFrame kept the previous lighting model")
	}
}
