package render

import (
	"math"
	"testing"
)

func cullTestMesh(lo, hi [3]float32) *WorldMesh {
	verts := []Vertex3D{{X: lo[0], Y: lo[1], Z: lo[2]}, {X: hi[0], Y: hi[1], Z: hi[2]}}
	return NewWorldMeshWithLightmap(verts, []uint16{0, 1, 0}, nil, nil, nil)
}

func TestMeshBoundsFromVertices(t *testing.T) {
	mesh := cullTestMesh([3]float32{-1, 2, 3}, [3]float32{4, 5, 6})
	if !mesh.boundsOK || mesh.boundsMin != [3]float32{-1, 2, 3} || mesh.boundsMax != [3]float32{4, 5, 6} {
		t.Fatalf("bounds = %v %v %v", mesh.boundsMin, mesh.boundsMax, mesh.boundsOK)
	}
	nan := float32(math.NaN())
	if _, _, ok := meshBounds([]Vertex3D{{X: nan}}); ok {
		t.Fatal("NaN vertex gave bounds")
	}
	if _, _, ok := meshBounds(nil); ok {
		t.Fatal("empty mesh gave bounds")
	}
}

func TestBoxOutsideClipSidePlanes(t *testing.T) {
	id := identityModelMatrix()
	cases := []struct {
		name   string
		lo, hi [3]float32
		want   bool
	}{
		{"inside", [3]float32{-0.5, -0.5, 0.2}, [3]float32{0.5, 0.5, 0.4}, false},
		{"straddles right edge", [3]float32{0.9, 0, 0.5}, [3]float32{1.5, 0.2, 0.5}, false},
		{"wholly right", [3]float32{1.1, 0, 0.5}, [3]float32{3, 0.2, 0.5}, true},
		{"wholly left", [3]float32{-3, 0, 0.5}, [3]float32{-1.1, 0.2, 0.5}, true},
		{"wholly above", [3]float32{0, 1.2, 0.5}, [3]float32{0.2, 4, 0.5}, true},
		{"wholly below", [3]float32{0, -4, 0.5}, [3]float32{0.2, -1.2, 0.5}, true},
		{"wider than view", [3]float32{-5, -5, 0.5}, [3]float32{5, 5, 0.5}, false},
	}
	for _, tc := range cases {
		if got := boxOutsideClip(id, id, tc.lo, tc.hi, false); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
	// Depth planes only count when asked.
	far := [3]float32{0, 0, 2}
	if boxOutsideClip(id, id, far, far, false) {
		t.Error("depth culled with depth off")
	}
	if !boxOutsideClip(id, id, far, far, true) {
		t.Error("box past the far plane kept with depth on")
	}
	if boxOutsideClip(id, id, [3]float32{0, 0, -0.5}, [3]float32{0, 0, -0.5}, true) {
		t.Error("box between -w and 0 culled; the -w test must stay conservative")
	}
}

func TestBoxOutsideClipUsesModelMatrix(t *testing.T) {
	id := identityModelMatrix()
	moved := id
	moved[12] = 10 // translate x by 10
	lo, hi := [3]float32{-0.1, -0.1, 0.5}, [3]float32{0.1, 0.1, 0.5}
	if boxOutsideClip(id, id, lo, hi, true) {
		t.Fatal("centred box culled")
	}
	if !boxOutsideClip(id, moved, lo, hi, true) {
		t.Fatal("box moved off screen by its model matrix kept")
	}
}

func TestBoxOutsideClipNeverCullsNonFinite(t *testing.T) {
	var vp [16]float32
	for i := range vp {
		vp[i] = float32(math.NaN())
	}
	if boxOutsideClip(vp, identityModelMatrix(), [3]float32{5, 5, 5}, [3]float32{6, 6, 6}, true) {
		t.Fatal("NaN matrix culled")
	}
}

func TestShadowVolumeCull(t *testing.T) {
	center := [3]float32{100, 0, 100}
	shadow := DirectionalShadowMatrix(center, [3]float32{-0.5, -0.7, -0.5}, 64)
	r := &gpuRenderer{frameShadowVP: shadow, frameShadowValid: true}
	near := cullTestMesh([3]float32{95, 0, 95}, [3]float32{105, 20, 105})
	far := cullTestMesh([3]float32{400, 0, 400}, [3]float32{410, 20, 410})
	if r.meshOutsideShadow(near) {
		t.Fatal("caster at the shadow centre culled")
	}
	if !r.meshOutsideShadow(far) {
		t.Fatal("caster 300 units away kept")
	}
	// Past the model slots the GPU draws with identity, so culling must too.
	moved := cullTestMesh([3]float32{-5, 0, -5}, [3]float32{5, 20, 5})
	model := identityModelMatrix()
	model[12], model[14] = 100, 100
	moved.SetModel(model)
	if !r.meshOutsideShadow(moved) {
		t.Fatal("mesh without a model slot culled with its own matrix")
	}
	r.modelOffset = map[*WorldMesh]uint32{moved: 256}
	if r.meshOutsideShadow(moved) {
		t.Fatal("mesh with a model slot culled at its origin")
	}
}

func TestShadowCullNeedsUploadedMatrix(t *testing.T) {
	r := &gpuRenderer{}
	far := cullTestMesh([3]float32{400, 0, 400}, [3]float32{410, 20, 410})
	if r.meshOutsideShadow(far) {
		t.Fatal("culled before the shadow matrix was uploaded this frame")
	}
}

func TestViewCullNeedsCamera(t *testing.T) {
	r := &gpuRenderer{}
	off := cullTestMesh([3]float32{50, 50, 0.5}, [3]float32{60, 60, 0.5})
	if r.meshOutsideView(off) {
		t.Fatal("culled with no camera this frame")
	}
	r.frameCullView = true
	r.frameViewProj = identityModelMatrix()
	if !r.meshOutsideView(off) || r.frameCull.WorldCulled != 1 {
		t.Fatalf("off-screen mesh kept, culled=%d", r.frameCull.WorldCulled)
	}
}
