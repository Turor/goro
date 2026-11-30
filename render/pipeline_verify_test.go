package render

import (
	"encoding/binary"
	"image/color"
	"math"
	"strings"
	"testing"
)

func TestFrameSubmission(t *testing.T) {
	empty := NewFrame(8, 8)
	empty.BeginFrame()
	renderer := &gpuRenderer{textureArrays: true}
	emptySub := renderer.recordFrameSubmission(empty)
	if len(emptySub.BillboardDraws) != 0 || len(emptySub.MeshDraws) != 0 {
		t.Fatalf("empty frame draws billboards=%d meshes=%d", len(emptySub.BillboardDraws), len(emptySub.MeshDraws))
	}

	red := solidImage(2, 2, color.RGBA{R: 255, A: 255})
	blue := solidImage(2, 2, color.RGBA{B: 255, A: 255})
	screen := NewFrame(64, 64)
	fillSubmissionFrame(screen, red, blue, 0)
	arrays := &gpuRenderer{textureArrays: true, sampleCount: 1}
	packed := arrays.recordFrameSubmission(screen)
	if len(packed.BillboardDraws) != 1 || packed.BillboardDraws[0].Kind != "instanced" || len(packed.BillboardDraws[0].Textures) != 2 {
		t.Fatalf("texture arrays billboards = %#v", packed.BillboardDraws)
	}
	if len(packed.MeshDraws) != 1 || !packed.MeshDraws[0].MultiDraw || len(packed.MeshDraws[0].Textures) != 2 {
		t.Fatalf("texture arrays meshes = %#v", packed.MeshDraws)
	}

	splitRenderer := &gpuRenderer{sampleCount: 1}
	split := splitRenderer.recordFrameSubmission(screen)
	if len(split.BillboardDraws) != 2 {
		t.Fatalf("per-texture billboards = %#v", split.BillboardDraws)
	}
	for _, draw := range split.BillboardDraws {
		if draw.Kind != "texture" || len(draw.Textures) != 1 {
			t.Fatalf("per-texture billboard draw = %#v", draw)
		}
	}
	if len(split.MeshDraws) != 2 {
		t.Fatalf("per-texture meshes = %#v", split.MeshDraws)
	}
	t.Logf("empty draws=0 array billboards=%d meshes=%d split billboards=%d meshes=%d", len(packed.BillboardDraws), len(packed.MeshDraws), len(split.BillboardDraws), len(split.MeshDraws))
}

func TestDynamicUpload(t *testing.T) {
	red := solidImage(2, 2, color.RGBA{R: 255, A: 255})
	blue := solidImage(2, 2, color.RGBA{B: 255, A: 255})
	screen := NewFrame(64, 64)
	renderer := &gpuRenderer{textureArrays: true, sampleCount: 1}
	fillSubmissionFrame(screen, red, blue, 0.25)
	first := renderer.recordFrameSubmission(screen)
	firstBillboards := append([]byte(nil), renderer.dynamicUploads.Bytes(DynamicBillboards, first.BillboardSlot)...)
	firstTriangles := append([]byte(nil), renderer.dynamicUploads.Bytes(DynamicTriangles, first.TriangleSlot)...)
	if len(firstBillboards) == 0 || len(firstTriangles) == 0 {
		t.Fatalf("first frame dynamic bytes billboards=%d triangles=%d", len(firstBillboards), len(firstTriangles))
	}

	renderer.frameSerial = 1
	fillSubmissionFrame(screen, red, blue, 0.75)
	second := renderer.recordFrameSubmission(screen)
	if first.BillboardSlot == second.BillboardSlot || first.TriangleSlot == second.TriangleSlot {
		t.Fatalf("slots did not rotate billboard %d->%d triangle %d->%d", first.BillboardSlot, second.BillboardSlot, first.TriangleSlot, second.TriangleSlot)
	}
	keptBillboards := renderer.dynamicUploads.Bytes(DynamicBillboards, first.BillboardSlot)
	keptTriangles := renderer.dynamicUploads.Bytes(DynamicTriangles, first.TriangleSlot)
	nextBillboards := renderer.dynamicUploads.Bytes(DynamicBillboards, second.BillboardSlot)
	nextTriangles := renderer.dynamicUploads.Bytes(DynamicTriangles, second.TriangleSlot)
	if &keptBillboards[0] == &nextBillboards[0] || &keptTriangles[0] == &nextTriangles[0] {
		t.Fatal("second frame reused the buffer written by the first frame")
	}
	if string(keptBillboards) != string(firstBillboards) || string(keptTriangles) != string(firstTriangles) {
		t.Fatal("second frame overwrote the first frame slot")
	}
	if string(nextTriangles) == string(firstTriangles) {
		t.Fatal("second frame triangle payload did not change")
	}
	t.Logf("frame0 slots billboard=%d triangle=%d frame1 slots billboard=%d triangle=%d", first.BillboardSlot, first.TriangleSlot, second.BillboardSlot, second.TriangleSlot)
}

func TestSSAOPass(t *testing.T) {
	screen := NewFrame(64, 64)
	screen.BeginFrame()
	screen.SetCamera3D(Camera3D{Enabled: true})
	renderer := &gpuRenderer{ssaoEnabled: true, sampleCount: 1}
	renderer.recordFrameSubmission(screen)
	if OpaqueGeometrySubmissions(renderer.framePasses) != 1 {
		t.Fatalf("opaque submissions = %d, want 1", OpaqueGeometrySubmissions(renderer.framePasses))
	}
	estimate, ok := PassByName(renderer.framePasses, "ssao-estimate")
	if !ok || estimate.DepthInput != "opaque-depth" || estimate.SubmitsOpaqueGeometry {
		t.Fatalf("ssao estimate = %#v ok=%t", estimate, ok)
	}
	if _, ok := PassByName(renderer.framePasses, "ssao-composite"); !ok {
		t.Fatal("ssao composite pass missing")
	}
	t.Logf("passes=%v opaque=%d", passNames(renderer.framePasses), OpaqueGeometrySubmissions(renderer.framePasses))
}

func TestFXAAPass(t *testing.T) {
	screen := NewFrame(64, 64)
	screen.BeginFrame()
	screen.SetCamera3D(Camera3D{Enabled: true})
	renderer := &gpuRenderer{fxaaEnabled: true, sampleCount: 1}
	renderer.recordFrameSubmission(screen)
	if !FXAAFollowsResolve(renderer.framePasses) {
		t.Fatalf("fxaa on passes = %v", passNames(renderer.framePasses))
	}
	renderer.fxaaEnabled = false
	renderer.recordFrameSubmission(screen)
	if FXAAFollowsResolve(renderer.framePasses) {
		t.Fatalf("fxaa off passes = %v", passNames(renderer.framePasses))
	}
	if _, ok := PassByName(renderer.framePasses, "fxaa"); ok {
		t.Fatal("fxaa pass present while disabled")
	}
	t.Logf("fxaa off passes=%v", passNames(renderer.framePasses))
}

func TestEnhancedShade(t *testing.T) {
	base := [3]float32{0.2, 0.2, 0.2}
	lightmap := [4]float32{0.25, 0.1, 0.05, 1}
	sun := SunLight{Direction: [3]float32{0, -1, 0}, Color: [3]float32{0.8, 0.2, 0.1}, Ambient: [3]float32{0.2, 0.3, 0.4}}
	facing := Shade(base, lightmap, [3]float32{0, 1, 0}, sun, nil, [3]float32{}, false, true)
	away := Shade(base, lightmap, [3]float32{0, -1, 0}, sun, nil, [3]float32{}, false, true)
	if facing[0] <= away[0] {
		t.Fatalf("sun-facing red %.3f is not brighter than away %.3f", facing[0], away[0])
	}
	occluded := Shade(base, lightmap, [3]float32{0, 1, 0}, sun, nil, [3]float32{}, true, true)
	if occluded[0] >= facing[0] {
		t.Fatalf("occluded red %.3f is not darker than lit %.3f", occluded[0], facing[0])
	}
	if !ShadowOccludes(0.5, 0.4, 0) || ShadowOccludes(0.4, 0.4, ShadowBias) {
		t.Fatal("shadow occlusion compare did not match the shader rule")
	}
	points := make([]PointLight, 10)
	for i := range points {
		points[i] = PointLight{Position: [3]float32{float32(i), 0, 0}, Color: [3]float32{1, 1, 1}, Range: 4, Intensity: float32(i + 1)}
	}
	const strongestCap = 8
	selected := SelectPointLights(points, strongestCap)
	if len(selected) != strongestCap {
		t.Fatalf("selected %d lights, cap %d", len(selected), strongestCap)
	}
	if !pointLightIn(selected, points[len(points)-1]) || pointLightIn(selected, points[0]) {
		t.Fatalf("selection kept a weak light or dropped the strongest: %#v", selected)
	}
	near := []PointLight{{Position: [3]float32{}, Color: [3]float32{1, 1, 1}, Range: 0.05, Intensity: 1}}
	tiles := AssignTileLights(near, IdentityViewProjection(), LightTileCount, LightTileCount)
	if len(tiles[0]) != 0 {
		t.Fatalf("tile 0 contains a light that misses it: %v", tiles[0])
	}
	if !tileHasLight(tiles) {
		t.Fatal("point light was absent from every tile")
	}
	off := Shade(base, lightmap, [3]float32{0, 1, 0}, sun, selected, [3]float32{1, 0, 0}, true, false)
	lightmapOnly := Shade(base, lightmap, [3]float32{}, SunLight{}, nil, [3]float32{}, false, false)
	if off != lightmapOnly {
		t.Fatalf("enhanced off = %#v, lightmap only = %#v", off, lightmapOnly)
	}
	if lightmapOnly[0] <= base[0] {
		t.Fatalf("lightmap did not contribute: %#v", lightmapOnly)
	}
	rawOff := EncodeLightingUniform(sun, points, IdentityViewProjection(), IdentityViewProjection(), 1024, 1024, false, false)
	rawOn := EncodeLightingUniform(sun, points, IdentityViewProjection(), IdentityViewProjection(), 1024, 1024, true, false)
	if math.Float32frombits(binary.LittleEndian.Uint32(rawOff[12:16])) != 0 {
		t.Fatal("enhanced off still sets the sun enable flag")
	}
	if math.Float32frombits(binary.LittleEndian.Uint32(rawOn[12:16])) != 1 {
		t.Fatal("enhanced on does not set the sun enable flag")
	}
	if math.Float32frombits(binary.LittleEndian.Uint32(rawOn[lightingParamsOffset:lightingParamsOffset+4])) != float32(len(points)) {
		t.Fatal("uniform light count exceeds or misses the cap")
	}
	tx, ty, _ := LightTileGrid(1024, 1024)
	encodedTiles := AssignTileLights(SelectPointLights(points, MaxPointLights), IdentityViewProjection(), tx, ty)
	packed := EncodeLightTiles(points, IdentityViewProjection(), 1024, 1024)
	if packedTileCount(packed, 0) != uint32(len(encodedTiles[0])) {
		t.Fatalf("tile 0 count %d does not match AssignTileLights %d", packedTileCount(packed, 0), len(encodedTiles[0]))
	}
	if math.Float32frombits(binary.LittleEndian.Uint32(rawOn[28:32])) != srgbToLinear(sun.Ambient[2]) {
		t.Fatal("ambient blue is not packed in sun_color.w")
	}
	if math.Float32frombits(binary.LittleEndian.Uint32(rawOn[lightingParamsOffset+8:lightingParamsOffset+12])) != srgbToLinear(sun.Ambient[0]) || math.Float32frombits(binary.LittleEndian.Uint32(rawOn[lightingParamsOffset+12:lightingParamsOffset+16])) != srgbToLinear(sun.Ambient[1]) {
		t.Fatal("ambient red/green are not packed in shadow_params.zw")
	}
	ignored := Shade([3]float32{1, 1, 1}, [4]float32{1, 0, 0, 0}, [3]float32{0, 1, 0}, SunLight{}, nil, [3]float32{}, false, true)
	if ignored != ([3]float32{}) {
		t.Fatalf("enhanced on kept the lightmap: %#v", ignored)
	}
	hot := PointLight{Position: [3]float32{0, 0.2, 0}, Color: [3]float32{1, 1, 1}, Range: 8, Intensity: 10}
	white := Shade([3]float32{1, 1, 1}, lightmap, [3]float32{0, 1, 0}, sun, []PointLight{hot}, [3]float32{}, false, true)
	for i, channel := range white {
		if channel > 1 {
			t.Fatalf("enhanced shade channel %d blew out to %.3f", i, channel)
		}
	}
	dim := Shade(base, lightmap, [3]float32{0, 1, 0}, sun, []PointLight{hot}, [3]float32{}, false, true)
	for i, channel := range dim {
		if channel > base[i] {
			t.Fatalf("enhanced shade channel %d %.3f exceeds base %.3f", i, channel, base[i])
		}
	}
	above := Shade(base, [4]float32{}, [3]float32{0, 1, 0}, SunLight{}, []PointLight{{Position: [3]float32{0, 2, 0}, Color: [3]float32{1, 1, 1}, Range: 10, Intensity: 1}}, [3]float32{}, false, true)
	below := Shade(base, [4]float32{}, [3]float32{0, 1, 0}, SunLight{}, []PointLight{{Position: [3]float32{0, -2, 0}, Color: [3]float32{1, 1, 1}, Range: 10, Intensity: 1}}, [3]float32{}, false, true)
	if above[0] <= below[0] || below[0] != 0 {
		t.Fatalf("point N·L above %.3f below %.3f", above[0], below[0])
	}
	t.Logf("facing=%.3f away=%.3f occluded=%.3f selected=%d tile0=%d", facing[0], away[0], occluded[0], len(selected), len(tiles[0]))
}

func TestLightFacingAxes(t *testing.T) {
	ray := [3]float32{1, 0, 0}
	right, up := LightFacingAxes(2, ray, [3]float32{})
	if absDot(right, ray) > 1e-4 || absDot(up, ray) > 1e-4 || absDot(right, up) > 1e-4 {
		t.Fatalf("light basis is not perpendicular to +X: right %v up %v", right, up)
	}
	rightLen := math.Sqrt(float64(dot3(right, right)))
	upLen := math.Sqrt(float64(dot3(up, up)))
	if math.Abs(rightLen-2) > 1e-4 || math.Abs(upLen-2) > 1e-4 {
		t.Fatalf("axis length right %.4f up %.4f, want 2", rightLen, upLen)
	}
	assertShadowPixelAxes(t, ray, 2, right, up)
	noon := [3]float32{0, -1, 0}
	noonRight, noonUp := LightFacingAxes(2, noon, [3]float32{})
	assertShadowPixelAxes(t, noon, 2, noonRight, noonUp)
	if zr, zu := LightFacingAxes(2, [3]float32{}, [3]float32{}); zr != ([3]float32{}) || zu != ([3]float32{}) {
		t.Fatalf("zero ray returned %v %v", zr, zu)
	}
}

func TestShadowSpriteMatchesVisibleOrientation(t *testing.T) {
	// The visible sprite maps increasing texture x along camera right. The
	// light-facing shadow card must put that same "right-hand" pixel on the
	// same side, even when the sun sits in front of the camera (the case
	// that used to mirror the pose).
	cameraRight := [3]float32{1, 0, 0}
	const scale, pixelX float32 = 2, 4
	suns := []struct {
		name string
		ray  [3]float32
	}{
		{"behind camera", [3]float32{0.3, -0.7, -0.6}},
		{"in front of camera", [3]float32{0.3, -0.7, 0.6}},
		{"noon", [3]float32{0, -1, 0}},
		{"east of camera", [3]float32{1, -0.4, 0}},
		{"west of camera", [3]float32{-1, -0.4, 0}},
	}
	for _, tc := range suns {
		t.Run(tc.name, func(t *testing.T) {
			unaligned, _ := LightFacingAxes(scale, tc.ray, [3]float32{})
			right, up := LightFacingAxes(scale, tc.ray, cameraRight)
			if absDot(right, tc.ray) > 1e-3 || absDot(up, tc.ray) > 1e-3 || absDot(right, up) > 1e-3 {
				t.Fatalf("axes not perpendicular to the sun: right %v up %v", right, up)
			}
			shadow := scale3(right, pixelX)
			if dot3(shadow, cameraRight) < -1e-4 {
				t.Fatalf("right-hand pixel offset %v is mirrored across the camera", shadow)
			}
			// When the unaligned sun-camera right already opposes the
			// visible sprite, alignment must flip it.
			if dot3(scale3(unaligned, pixelX), cameraRight) < -1e-4 && close3(right, unaligned) {
				t.Fatalf("sun %v still uses the mirrored unaligned right %v", tc.ray, unaligned)
			}
		})
	}
}

func assertShadowPixelAxes(t *testing.T, ray [3]float32, scale float32, right, up [3]float32) {
	t.Helper()
	dir := normalize3(ray)
	hint := [3]float32{0, 1, 0}
	if math.Abs(float64(dot3(dir, hint))) > 0.95 {
		hint = [3]float32{0, 0, 1}
	}
	view := lookAt([3]float32{}, dir, hint)
	camRight := [3]float32{view[0], view[4], view[8]}
	camUp := [3]float32{view[1], view[5], view[9]}
	wantRight := scale3(camRight, scale)
	wantUp := scale3(camUp, -scale)
	if !close3(right, wantRight) || !close3(up, wantUp) {
		t.Fatalf("pixel axes right %v up %v, want shadow-camera right %v and negated up %v", right, up, wantRight, wantUp)
	}
}

func close3(a, b [3]float32) bool {
	const eps = 1e-4
	return math.Abs(float64(a[0]-b[0])) < eps && math.Abs(float64(a[1]-b[1])) < eps && math.Abs(float64(a[2]-b[2])) < eps
}

func absDot(a, b [3]float32) float64 {
	return math.Abs(float64(dot3(a, b)))
}

func TestShadowCasterBillboards(t *testing.T) {
	img := solidImage(2, 2, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	cmds := []WorldBillboardCommand{
		{Texture: img, Width: 4, Height: 8, Options: DrawTrianglesOptions{CastShadow: true, DepthWrite: true}},
		{Texture: img, Width: 4, Height: 8, Options: DrawTrianglesOptions{DepthWrite: true}},
		{Texture: img, Width: 4, Height: 8, Options: DrawTrianglesOptions{CastShadow: true}},
		{Width: 4, Height: 8, Options: DrawTrianglesOptions{CastShadow: true}},
	}
	got := shadowCasterBillboards(cmds)
	if len(got) != 2 {
		t.Fatalf("casters = %d, want the two textured CastShadow quads", len(got))
	}
}

func TestEnhancedLightShader(t *testing.T) {
	wantWorld := "enhanced_light(color.rgb, n, input.world_pos, input.clip.xy, true)"
	// Sprites go through billboard_light: the default model is the
	// unshadowed enhanced_light, the Korangar one is sprite_light.
	wantSprite := "billboard_light(color.rgb, input.normal, input.world_pos, input.sprite_normal, input.sprite_pos, input.clip.xy, input.feet)"
	if !strings.Contains(lightingShaderWGSL, "return enhanced_light(base, normal, world_pos, pixel, false);") {
		t.Fatal("default sprite lighting receives billboard shadows")
	}
	if !strings.Contains(worldShaderWGSL, wantWorld) {
		t.Fatal("world shader does not use clamped enhanced light")
	}
	if !strings.Contains(worldShaderWGSL, "fn water_phase(") || !strings.Contains(worldShaderWGSL, "input.water_mode != 0.0") {
		t.Fatal("world shader is missing Korangar water waves")
	}
	if !strings.Contains(worldBillboardShaderWGSL, wantSprite) || !strings.Contains(worldBillboardArrayShaderWGSL, wantSprite) {
		t.Fatal("sprite shaders still add light or receive billboard shadows")
	}
	if strings.Contains(lightingShaderWGSL, "sun_scale(") {
		t.Fatal("sun_scale is still in the enhanced shader")
	}
	if !strings.Contains(lightingShaderWGSL, "lighting.shadow_params.z, lighting.shadow_params.w, lighting.sun_color.w") {
		t.Fatal("ambient is not read from the packed uniform holes")
	}
	if !strings.Contains(shadowSpriteShaderWGSL, "color.a < 0.5") || !strings.Contains(shadowSpriteShaderWGSL, "fn light_facing(") {
		t.Fatal("sprite shadow shader does not alpha-test a light-facing quad")
	}
	if !strings.Contains(shadowSpriteShaderWGSL, "dot(right, camera_right)") {
		t.Fatal("sprite shadow shader does not align its right axis with the visible sprite")
	}
}

func TestTileRowMatchesShader(t *testing.T) {
	const screen = float32(LightTileCount * LightTilePixels)
	bottom := PointLight{Position: [3]float32{0, -1, 0}, Color: [3]float32{1, 1, 1}, Range: 0.05, Intensity: 1}
	if !strings.Contains(lightingShaderWGSL, "pixel.y / screen.y * tiles.y") {
		t.Fatal("shader tile row does not read framebuffer y from the top")
	}
	pixelY := (1 - float32(-1)) * screen * 0.5
	if pixelY >= screen {
		pixelY = screen - 0.5
	}
	col, row := ShaderFramebufferTile(screen*0.5, pixelY, screen, screen, LightTileCount, LightTileCount)
	if row == 0 {
		t.Fatal("bottom framebuffer pixel mapped to tile row 0")
	}
	tiles := AssignTileLights([]PointLight{bottom}, IdentityViewProjection(), LightTileCount, LightTileCount)
	if !tileRowHas(tiles, row) {
		t.Fatalf("light at NDC y=-1 is absent from shader row %d", row)
	}
	if tileRowHas(tiles, 0) {
		t.Fatal("light at NDC y=-1 was assigned to the top tile row")
	}
	raw := EncodeLightTiles([]PointLight{bottom}, IdentityViewProjection(), int(screen), int(screen))
	tile := row*LightTileCount + col
	if packedTileCount(raw, tile) == 0 {
		t.Fatalf("uniform tile %d (row %d) does not carry the bottom light", tile, row)
	}
	if packedTileCount(raw, col) != 0 {
		t.Fatal("uniform top row carries the bottom light")
	}
	t.Logf("NDC y=-1 shader row %d tile %d count %d", row, tile, packedTileCount(raw, tile))
}

func tileRowHas(tiles [][]int, row int) bool {
	for x := 0; x < LightTileCount; x++ {
		slot := row*LightTileCount + x
		if slot >= 0 && slot < len(tiles) && len(tiles[slot]) > 0 {
			return true
		}
	}
	return false
}

func fillSubmissionFrame(screen *Frame, red, blue *Image, triX float32) {
	screen.BeginFrame()
	screen.SetCamera3D(Camera3D{Enabled: true})
	opts := &DrawTrianglesOptions{DepthTest: true, DepthWrite: true}
	verts := []Vertex3D{
		{X: 0, Y: 0, Z: 0, ColorR: 1, ColorG: 1, ColorB: 1, ColorA: 1},
		{X: 1, Y: 0, Z: 0, SrcX: 1, ColorR: 1, ColorG: 1, ColorB: 1, ColorA: 1},
		{X: 0, Y: 1, Z: 0, SrcY: 1, ColorR: 1, ColorG: 1, ColorB: 1, ColorA: 1},
	}
	for _, img := range []*Image{red, blue} {
		screen.DrawWorldBillboard(WorldBillboardCommand{Texture: img, Width: 4, Height: 4, Options: DrawTrianglesOptions{DepthTest: true}})
		screen.DrawWorldMesh(NewWorldMeshWithLightmap(verts, []uint16{0, 1, 2}, img, nil, opts))
	}
	screen.DrawTriangles3D([]Vertex3D{
		{X: triX, Y: 0, Z: 0, ColorA: 1},
		{X: triX + 1, Y: 0, Z: 0, ColorA: 1},
		{X: triX, Y: 1, Z: 0, ColorA: 1},
	}, []uint16{0, 1, 2}, red, nil)
}

func solidImage(width, height int, c color.RGBA) *Image {
	img := NewImage(width, height)
	img.Fill(c)
	return img
}

func passNames(passes []Pass) []string {
	names := make([]string, len(passes))
	for i, pass := range passes {
		names[i] = pass.Name
	}
	return names
}

func pointLightIn(lights []PointLight, want PointLight) bool {
	for _, light := range lights {
		if light == want {
			return true
		}
	}
	return false
}

func tileHasLight(tiles [][]int) bool {
	for _, lights := range tiles {
		if len(lights) > 0 {
			return true
		}
	}
	return false
}
