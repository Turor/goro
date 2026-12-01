package maps

import (
	"math"
	"testing"

	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/res"
	"golang.org/x/text/encoding/korean"
)

func TestLookupLampEmitterMatchesUTF8AndEUCKR(t *testing.T) {
	utf := `프론테라\휘장가로등.rsm`
	emitter, ok := lookupLampEmitter(utf)
	if !ok || emitter.Range != 16 || emitter.Offset != [3]float32{0, 54, 0} {
		t.Fatalf("utf-8 lookup = %+v ok=%v", emitter, ok)
	}
	if _, ok := lookupLampEmitter(`프론테라/휘장가로등.rsm`); !ok {
		t.Fatal("slash direction not normalised")
	}
	if _, ok := lookupLampEmitter(`프론테라\휘장가로등.RSM`); !ok {
		t.Fatal("case not normalised")
	}
	enc, err := korean.EUCKR.NewEncoder().String(utf)
	if err != nil {
		t.Fatal(err)
	}
	if enc == utf {
		t.Fatal("expected EUC-KR bytes to differ from UTF-8")
	}
	got, ok := lookupLampEmitter(enc)
	if !ok || got.Filename != utf {
		t.Fatalf("EUC-KR lookup = %+v ok=%v", got, ok)
	}
	if _, ok := lookupLampEmitter(`해변마을\해변가_등기둥만1.rsm`); ok {
		t.Fatal("pillar-only model should not emit")
	}
	if _, ok := lookupLampEmitter(`리히타르젠\신호등.rsm`); ok {
		t.Fatal("traffic light should not emit")
	}
	if _, ok := lookupLampEmitter(""); ok {
		t.Fatal("empty name matched")
	}
}

func TestLampEmitterTableCoversTownLamps(t *testing.T) {
	want := []string{
		`프론테라\휘장가로등.rsm`,
		`외부소품\가로등01.rsm`,
		`외부소품\벽가로등.rsm`,
		`아인브로크\가로등.rsm`,
		`해변마을\해변가_등1.rsm`,
		`유노추가\유노_가로등.rsm`,
		`휘겔\휘겔_가로등01.rsm`,
		`리히타르젠\가로등01.rsm`,
		`페이욘\양초.rsm`,
		`라헬\가로등02.rsm`,
	}
	for _, name := range want {
		if _, ok := lookupLampEmitter(name); !ok {
			t.Fatalf("missing %s", name)
		}
	}
}

func TestLampWorldPositionAppliesRotationAndScale(t *testing.T) {
	gnd := &res.GND{Width: 100, Height: 80}
	model := res.RSWModel{
		Position: res.RSWVector3{X: 3, Y: 2, Z: 5},
		Scale:    res.RSWVector3{X: 0.2, Y: 0.2, Z: 0.2},
	}
	pos := lampWorldPosition(gnd, model, [3]float32{0, 50, 0})
	want := [3]float32{103, 2 + 10, 85}
	if !near3(pos, want, 0.001) {
		t.Fatalf("unrotated scaled position %v, want %v", pos, want)
	}

	// 90° yaw: RotY maps +X toward -Z, then the 0.2 scale is applied first.
	model.Rotation.Y = 90
	pos = lampWorldPosition(gnd, model, [3]float32{10, 0, 0})
	want = [3]float32{103, 2, 85 - 2}
	if !near3(pos, want, 0.001) {
		t.Fatalf("yaw 90 position %v, want %v", pos, want)
	}

	// Negative X scale mirrors the offset.
	model.Rotation = res.RSWVector3{}
	model.Scale = res.RSWVector3{X: -0.2, Y: 0.2, Z: 0.2}
	pos = lampWorldPosition(gnd, model, [3]float32{10, 0, 0})
	want = [3]float32{103 - 2, 2, 85}
	if !near3(pos, want, 0.001) {
		t.Fatalf("mirrored scale position %v, want %v", pos, want)
	}
}

func TestModelLampLightsDedupeNearbyRSWLights(t *testing.T) {
	gnd := &res.GND{Width: 50, Height: 40}
	model := res.RSWModel{
		Filename: `외부소품\가로등01.rsm`,
		Position: res.RSWVector3{X: 1, Y: 0, Z: 2},
		Scale:    res.RSWVector3{X: 0.2, Y: 0.2, Z: 0.2},
	}
	rsw := &res.RSW{Models: []res.RSWModel{model, model}}
	lights := modelLampLights(gnd, rsw, nil)
	if len(lights) != 1 {
		t.Fatalf("duplicate placements not deduped: %d", len(lights))
	}
	head := lampWorldPosition(gnd, model, [3]float32{0, 36.5, 0})
	if !near3(lights[0].Position, head, 0.001) {
		t.Fatalf("light at %v, want head %v", lights[0].Position, head)
	}
	existing := []render.PointLight{{Position: head, Range: 20, Intensity: 1, Color: [3]float32{1, 1, 1}}}
	if got := modelLampLights(gnd, rsw, existing); len(got) != 0 {
		t.Fatalf("did not respect nearby RSW light: %d", len(got))
	}
	far := []render.PointLight{{Position: [3]float32{head[0] + 20, head[1], head[2]}, Range: 20, Intensity: 1}}
	if got := modelLampLights(gnd, rsw, far); len(got) != 1 {
		t.Fatalf("far RSW light suppressed the lamp: %d", len(got))
	}
}

func TestMapPointLightsIncludesModelLamps(t *testing.T) {
	gnd := &res.GND{Width: 10, Height: 10}
	rsw := &res.RSW{
		Lights: []res.RSWObjectLight{{
			Position: res.RSWVector3{X: 0, Y: 1, Z: 0},
			ColorF:   [3]float32{0.1, 0.1, 0.1},
			Range:    50,
		}},
		Models: []res.RSWModel{{
			Filename: `외부소품\가로등01.rsm`,
			Position: res.RSWVector3{X: 8, Y: 0, Z: 8},
			Scale:    res.RSWVector3{X: 0.2, Y: 0.2, Z: 0.2},
		}},
	}
	m := &System{}
	lights := m.mapPointLights(gnd, rsw)
	if len(lights) != 2 {
		t.Fatalf("got %d lights, want RSW + model lamp", len(lights))
	}
	if lights[0].Range != 10 {
		t.Fatalf("RSW range %v", lights[0].Range)
	}
	if lights[1].Range != 16 || lights[1].Color != lampWarm {
		t.Fatalf("model lamp %+v", lights[1])
	}
}

func near3(got, want [3]float32, eps float32) bool {
	for i := range got {
		if float32(math.Abs(float64(got[i]-want[i]))) > eps {
			return false
		}
	}
	return true
}
