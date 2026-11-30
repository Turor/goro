package render

import (
	"encoding/binary"
	"math"
	"strings"
	"testing"
)

func TestModelRecordPacksWaterWaveParams(t *testing.T) {
	identity := identityModelMatrix()
	empty := modelRecord(identity, [2]float32{}, WaterWaveParams{})
	if len(empty) != modelUniformStride {
		t.Fatalf("record size=%d, want stride %d", len(empty), modelUniformStride)
	}
	if modelUniformSize != 96 {
		t.Fatalf("modelUniformSize=%d, want 96 for matrix + uv + water_wave", modelUniformSize)
	}
	for off := 80; off < 96; off += 4 {
		if bits := binary.LittleEndian.Uint32(empty[off : off+4]); bits != 0 {
			t.Fatalf("default water param at %d = %d, want 0 so Classic meshes stay texture-only", off, bits)
		}
	}

	wave := WaterWaveParams{PhaseShift: 240, Amplitude: 0.4, Frequency: 50, RepeatRcp: 0.25}
	got := modelRecord(identity, [2]float32{0.1, 0}, wave)
	if math.Float32frombits(binary.LittleEndian.Uint32(got[64:68])) != 0.1 {
		t.Fatal("uv offset was overwritten")
	}
	if math.Float32frombits(binary.LittleEndian.Uint32(got[80:84])) != 240 {
		t.Fatalf("phase=%v, want 240", math.Float32frombits(binary.LittleEndian.Uint32(got[80:84])))
	}
	if math.Float32frombits(binary.LittleEndian.Uint32(got[84:88])) != 0.4 {
		t.Fatal("amplitude mismatch")
	}
	if math.Float32frombits(binary.LittleEndian.Uint32(got[88:92])) != 50 {
		t.Fatal("frequency mismatch")
	}
	if math.Float32frombits(binary.LittleEndian.Uint32(got[92:96])) != 0.25 {
		t.Fatal("repeat rcp mismatch")
	}
}

func TestWorldMeshHasModelUniformsForWaterWaves(t *testing.T) {
	mesh := NewWorldMeshWithLightmap(nil, nil, nil, nil, nil)
	if mesh.hasModelUniforms() {
		t.Fatal("empty mesh should use the identity model slot")
	}
	mesh.SetUVOffset([2]float32{0.2, 0})
	if !mesh.hasModelUniforms() {
		t.Fatal("classic UV animation should take its own model slot")
	}
	mesh.SetUVOffset([2]float32{})
	mesh.SetWaterWave(WaterWaveParams{RepeatRcp: 0.25, Amplitude: 1})
	if !mesh.hasModelUniforms() {
		t.Fatal("enhanced water should take its own model slot")
	}
}

func TestWorldShaderIncludesKorangarWater(t *testing.T) {
	for _, needle := range []string{
		"water_wave: vec4<f32>",
		"fn water_phase(",
		"fn water_height(",
		"fn water_normal(",
		"input.water_mode != 0.0",
		"sun_ndotl(input.wave_normal)",
	} {
		if !strings.Contains(worldShaderWGSL, needle) {
			t.Fatalf("world shader missing %q", needle)
		}
	}
	if strings.Contains(worldShaderWGSL, "input.water_mode != 0.0") && !strings.Contains(worldShaderWGSL, "lighting.sun_dir.w != 0.0 && input.water_mode != 0.0") {
		t.Fatal("water lighting is not gated on Enhanced")
	}
}
