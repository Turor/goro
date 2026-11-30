package maps

import (
	"strings"

	"github.com/kivutar/goro/game/scene"
	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/res"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/transform"
)

// lampDedupeRadius is how close an RSW light may be to a model lamp head
// before that placement is treated as already lit, in scene units.
const lampDedupeRadius = 2.5

// lampEmitter is one curated lamp, lantern, torch, or brazier model.
// Offset is the light head in placement-local space: origin at the
// placement point, Y up, in raw RSM units (the same space the placement
// scale is applied to). Color is a 0-1 RSW-style intensity; Range is in
// scene units (RO units / 5), matching render.PointLight.
type lampEmitter struct {
	Filename string
	Offset   [3]float32
	Color    [3]float32
	Range    float32
}

// Street-lamp colours follow the warmer RSW lamps (Comodo, Einbroch).
var (
	lampWarm    = [3]float32{0.45, 0.35, 0.12}
	lampAmber   = [3]float32{0.40, 0.30, 0.10}
	lampOrange  = [3]float32{0.40, 0.25, 0.12}
	lampFire    = [3]float32{0.45, 0.18, 0.04}
	lampCandle  = [3]float32{0.50, 0.32, 0.10}
	lampIndoor  = [3]float32{0.40, 0.35, 0.20}
	lampWarning = [3]float32{0.60, 0.08, 0.02}
	lampHanging = [3]float32{0.42, 0.28, 0.08}
)

// lampEmitters lists the town lamp models. Names are UTF-8; RSW filenames
// are matched after EUC-KR decoding. "Pillar only", traffic lights, and
// lighthouse-island props are left out.
var lampEmitters = []lampEmitter{
	// Izlude / Prontera
	{`프론테라\휘장가로등.rsm`, [3]float32{0, 54, 0}, lampWarm, 16},
	{`외부소품\가로등01.rsm`, [3]float32{0, 36.5, 0}, lampWarm, 16},
	{`내부소품\실내등6.rsm`, [3]float32{0, 3.6, 0}, lampIndoor, 8},
	// Alberta, Geffen, Aldebaran, Yuno share 가로등01. Aldebaran wall lamps:
	{`외부소품\벽가로등.rsm`, [3]float32{0, 7.8, 0}, lampAmber, 8},
	// Einbroch / Einbech
	{`아인브로크\가로등.rsm`, [3]float32{0, 22.5, 0}, lampOrange, 12},
	{`아인브로크\등01.rsm`, [3]float32{0, 23.2, 0}, lampOrange, 12},
	{`아인브로크\경보등.rsm`, [3]float32{0, 6.3, 0}, lampWarning, 5},
	{`아인브로크\화로.rsm`, [3]float32{0, 11, 0}, lampFire, 8},
	// Comodo
	{`해변마을\해변가_등기둥1.rsm`, [3]float32{0, 25.2, 0}, lampWarm, 14},
	{`해변마을\해변가_등1.rsm`, [3]float32{0, 4.9, 0}, lampAmber, 10},
	{`해변마을\코모도화로.rsm`, [3]float32{0, 1.5, 0}, lampFire, 8},
	// Juno
	{`유노추가\유노_가로등.rsm`, [3]float32{0, 36, 0}, lampWarm, 16},
	// Hugel
	{`휘겔\휘겔_가로등01.rsm`, [3]float32{0, 23.3, 0}, lampWarm, 12},
	// Lighthalzen
	{`리히타르젠\가로등01.rsm`, [3]float32{0, 32.1, 0}, lampWarm, 16},
	{`리히타르젠\가로등02.rsm`, [3]float32{0, 27.3, 0}, lampWarm, 14},
	{`리히타르젠\가로등03.rsm`, [3]float32{0, 32.1, 0}, lampWarm, 16},
	{`리히타르젠\가로등04.rsm`, [3]float32{0, 32.1, 0}, lampWarm, 16},
	{`리히타르젠\가로등05.rsm`, [3]float32{0, 32.1, 0}, lampWarm, 16},
	// Payon
	{`페이욘\양초.rsm`, [3]float32{0, 3.2, 0}, lampCandle, 4},
	{`나무잡초꽃\모로코 나뭇등걸.rsm`, [3]float32{0, 1, 0}, lampHanging, 8},
	// Rachel
	{`라헬\가로등02.rsm`, [3]float32{0, 27.8, 0}, lampWarm, 14},
	{`라헬\가로등.rsm`, [3]float32{0, 24.1, 0}, lampWarm, 14},
	{`라헬\외부등.rsm`, [3]float32{0, 7.8, 0}, lampAmber, 8},
	{`라헬\둥근등.rsm`, [3]float32{0, 13.5, 0}, lampAmber, 8},
	{`라헬\촛대.rsm`, [3]float32{0, 16, 0}, lampCandle, 6},
	// Braziers used in towns
	{`내부소품\오크화로.rsm`, [3]float32{0, 90, 0}, lampFire, 8},
	{`중국\중국-화로.rsm`, [3]float32{0, 5.5, 0}, lampFire, 8},
	{`중국\중국-화로02.rsm`, [3]float32{0, 7, 0}, lampFire, 8},
	{`아요타야\화로.rsm`, [3]float32{0, 9.6, 0}, lampFire, 8},
	{`지하감옥\지하감옥_화로1.rsm`, [3]float32{0, 11.8, 0}, lampFire, 8},
	{`dewata\다약화로01.rsm`, [3]float32{0, 4.5, 0}, lampFire, 8},
}

var lampEmitterByName = func() map[string]lampEmitter {
	out := make(map[string]lampEmitter, len(lampEmitters))
	for _, emitter := range lampEmitters {
		out[lampNameKey(emitter.Filename)] = emitter
	}
	return out
}()

func lampNameKey(name string) string {
	return strings.ToLower(strings.ReplaceAll(name, "\\", "/"))
}

func decodeLampFilename(name string) string {
	decoded, _, err := transform.String(korean.EUCKR.NewDecoder(), name)
	if err != nil || decoded == "" {
		return name
	}
	return decoded
}

// lookupLampEmitter finds the curated emitter for an RSW model filename.
// The filename may be UTF-8 (tests, already-decoded) or the EUC-KR bytes
// stored in the RSW.
func lookupLampEmitter(filename string) (lampEmitter, bool) {
	if filename == "" {
		return lampEmitter{}, false
	}
	if emitter, ok := lampEmitterByName[lampNameKey(filename)]; ok {
		return emitter, true
	}
	if decoded := decodeLampFilename(filename); decoded != filename {
		if emitter, ok := lampEmitterByName[lampNameKey(decoded)]; ok {
			return emitter, true
		}
	}
	return lampEmitter{}, false
}

// lampWorldPosition transforms a model-space emitter offset by the
// placement's position, rotation, and scale, the same order as
// buildRSMInstanceMatrix (without the RSM 2.2 node extras).
func lampWorldPosition(gnd *res.GND, model res.RSWModel, offset [3]float32) [3]float32 {
	baseX := float64(model.Position.X)
	baseZ := float64(model.Position.Z)
	if gnd != nil {
		baseX += float64(gnd.Width)
		baseZ += float64(gnd.Height)
	}
	matrix := scene.Mat4Identity()
	matrix = scene.Mat4Translate(matrix, scene.Point3{X: baseX, Y: float64(model.Position.Y), Z: baseZ})
	matrix = scene.Mat4RotateZ(matrix, scene.DegreesToRadians(float64(-model.Rotation.Z)))
	matrix = scene.Mat4RotateX(matrix, scene.DegreesToRadians(float64(-model.Rotation.X)))
	matrix = scene.Mat4RotateY(matrix, scene.DegreesToRadians(float64(model.Rotation.Y)))
	matrix = scene.Mat4Scale(matrix, vectorFromRSW(model.Scale))
	point := scene.Mat4TransformPoint(matrix, scene.Point3{
		X: float64(offset[0]),
		Y: float64(offset[1]),
		Z: float64(offset[2]),
	})
	return [3]float32{float32(point.X), float32(point.Y), float32(point.Z)}
}

func lampScaleIsZero(scale res.RSWVector3) bool {
	return scale.X == 0 && scale.Y == 0 && scale.Z == 0
}

func lightNearby(lights []render.PointLight, pos [3]float32, radius float32) bool {
	if radius <= 0 {
		return false
	}
	r2 := radius * radius
	for _, light := range lights {
		dx := light.Position[0] - pos[0]
		dy := light.Position[1] - pos[1]
		dz := light.Position[2] - pos[2]
		if dx*dx+dy*dy+dz*dz <= r2 {
			return true
		}
	}
	return false
}

// modelLampLights places a point light at each curated lamp model on the
// map, skipping placements that already have an RSW light nearby.
func modelLampLights(gnd *res.GND, rsw *res.RSW, existing []render.PointLight) []render.PointLight {
	if rsw == nil || gnd == nil {
		return nil
	}
	var lights []render.PointLight
	for _, model := range rsw.Models {
		emitter, ok := lookupLampEmitter(model.Filename)
		if !ok || lampScaleIsZero(model.Scale) || emitter.Range <= 0 {
			continue
		}
		pos := lampWorldPosition(gnd, model, emitter.Offset)
		if lightNearby(existing, pos, lampDedupeRadius) || lightNearby(lights, pos, lampDedupeRadius) {
			continue
		}
		lights = append(lights, render.PointLight{
			Position:  pos,
			Color:     emitter.Color,
			Range:     emitter.Range,
			Intensity: pointLightIntensity,
		})
	}
	return lights
}
