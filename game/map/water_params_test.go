package maps

import (
	"testing"
	"time"

	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/res"
)

func TestWaterTextureRepeatAndOpacity(t *testing.T) {
	for _, waterType := range []int32{0, 1, 2, 3, 5, 7, 10} {
		if got := WaterTextureRepeat(waterType); got != 4 {
			t.Fatalf("type %d repeat=%v, want 4", waterType, got)
		}
		if got := WaterOpacity(waterType, false); got != 204.0/255.0 {
			t.Fatalf("type %d classic opacity=%v, want 204/255", waterType, got)
		}
		if got := WaterOpacity(waterType, true); got != WaterOpacityKorangar {
			t.Fatalf("type %d enhanced opacity=%v, want 144/255", waterType, got)
		}
	}
	for _, waterType := range []int32{4, 6} {
		if got := WaterTextureRepeat(waterType); got != 16 {
			t.Fatalf("type %d repeat=%v, want 16", waterType, got)
		}
		if got := WaterOpacity(waterType, false); got != 1 {
			t.Fatalf("type %d classic opacity=%v, want 1", waterType, got)
		}
		if got := WaterOpacity(waterType, true); got != 1 {
			t.Fatalf("type %d enhanced opacity=%v, want 1", waterType, got)
		}
	}
}

func TestWaterWaveUniformsMapRSWParams(t *testing.T) {
	water := res.RSWWater{Type: 1, WaveHeight: 0.4, WaveSpeed: 2, WavePitch: 50, AnimSpeed: 3}
	now := time.UnixMilli(2000) // 120 frames at 60 Hz
	got := WaterWaveUniforms(water, now)
	if got.PhaseShift != 240 || got.Amplitude != 0.4 || got.Frequency != 50 || got.RepeatRcp != 0.25 {
		t.Fatalf("uniforms=%+v, want phase 240, amp 0.4, freq 50, repeat 1/4", got)
	}
	water.Type = 6
	got = WaterWaveUniforms(water, now)
	if got.RepeatRcp != 1.0/16.0 {
		t.Fatalf("type 6 repeat rcp=%v, want 1/16", got.RepeatRcp)
	}
}

func TestWaterModeSwitchClassicKeepsUVEnhancedUsesWaves(t *testing.T) {
	water := res.RSWWater{Level: -2, Type: 1, WaveHeight: 1, WaveSpeed: 2, WavePitch: 50, AnimSpeed: 3}
	now := time.UnixMilli(1000)
	classic := render.WaterWaveParams{}
	enhanced := WaterWaveUniforms(water, now)
	if classic.RepeatRcp != 0 {
		t.Fatal("classic wave uniforms must stay zero so the shader keeps the texture-only path")
	}
	if enhanced.RepeatRcp == 0 || enhanced.PhaseShift == 0 || enhanced.Amplitude != 1 {
		t.Fatalf("enhanced uniforms=%+v, want non-zero phase, amp 1, and a repeat", enhanced)
	}
	classicUV := waterOffsetForTime(water, now) / 360
	if classicUV == 0 {
		t.Fatal("classic UV offset should animate")
	}
	later := WaterWaveUniforms(water, time.UnixMilli(2000))
	if later.PhaseShift <= enhanced.PhaseShift {
		t.Fatalf("enhanced phase did not advance: %v -> %v", enhanced.PhaseShift, later.PhaseShift)
	}
	if later.RepeatRcp != enhanced.RepeatRcp || later.Amplitude != enhanced.Amplitude {
		t.Fatalf("repeat or amplitude changed across frames: %+v -> %+v", enhanced, later)
	}
}

func TestMapWaterPlanesUsesGNDZones(t *testing.T) {
	gnd := &res.GND{
		Width:  8,
		Height: 4,
		Water: res.GNDWater{
			Present:     true,
			Level:       -4,
			Type:        1,
			WaveHeight:  1,
			WaveSpeed:   2,
			WavePitch:   50,
			AnimSpeed:   3,
			SplitWidth:  2,
			SplitHeight: 1,
			Zones: []res.GNDWaterZone{
				{Level: -2, Type: 1, WaveHeight: 0.5, WaveSpeed: 2, WavePitch: 50, AnimSpeed: 3},
				{Level: -6, Type: 6, WaveHeight: 0, WaveSpeed: 1, WavePitch: 10, AnimSpeed: 4},
			},
		},
	}
	planes := mapWaterPlanes(gnd, nil)
	if len(planes) != 2 {
		t.Fatalf("planes=%d, want 2", len(planes))
	}
	if planes[0].water.Level != -2 || planes[0].x0 != 0 || planes[0].x1 != 3 || planes[0].y0 != 0 || planes[0].y1 != 3 {
		t.Fatalf("plane 0=%+v", planes[0])
	}
	if planes[1].water.Level != -6 || planes[1].water.Type != 6 || planes[1].x0 != 4 || planes[1].x1 != 7 {
		t.Fatalf("plane 1=%+v", planes[1])
	}
	if !planes[0].covers(3, 2) || planes[0].covers(4, 2) || !planes[1].covers(4, 0) {
		t.Fatal("zone coverage is wrong")
	}
}

func TestMapWaterPlanesFallsBackToHeader(t *testing.T) {
	gnd := &res.GND{Water: res.GNDWater{Present: true, Level: -4, Type: 3, WaveHeight: 2, AnimSpeed: 6}}
	rsw := &res.RSW{Water: res.RSWWater{Level: -1, Type: 1}}
	planes := mapWaterPlanes(gnd, rsw)
	if len(planes) != 1 || planes[0].water.Level != -4 || planes[0].water.Type != 3 {
		t.Fatalf("header plane=%+v", planes)
	}
	if planes[0].x1 >= planes[0].x0 {
		t.Fatal("header plane should cover the whole map")
	}
}

func TestGndWaterZoneCells(t *testing.T) {
	x0, x1, y0, y1, ok := gndWaterZoneCells(10, 10, 2, 2, 3)
	if !ok || x0 != 5 || x1 != 9 || y0 != 5 || y1 != 9 {
		t.Fatalf("zone 3=%d,%d,%d,%d ok=%t, want 5,9,5,9", x0, x1, y0, y1, ok)
	}
	if _, _, _, _, ok := gndWaterZoneCells(10, 10, 2, 2, 4); ok {
		t.Fatal("index 4 should be out of range")
	}
}
