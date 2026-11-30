package render

import "testing"

func shadowTestMesh(depthWrite bool, x float32) *WorldMesh {
	verts := []Vertex3D{{X: x, Y: 0, Z: 0}, {X: x + 1, Y: 0, Z: 0}, {X: x, Y: 1, Z: 0}}
	tex := NewImage(1, 1)
	return NewWorldMeshWithLightmap(verts, []uint16{0, 1, 2}, tex, nil, &DrawTrianglesOptions{DepthWrite: depthWrite})
}

func TestShadowCasterBatchPacksPositionsAndIndices(t *testing.T) {
	a, b, alpha := shadowTestMesh(true, 0), shadowTestMesh(true, 10), shadowTestMesh(false, 20)
	posed := shadowTestMesh(true, 30)
	posed.SetModel([16]float32{2, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1})
	var batch shadowCasterBatch
	cmds := []WorldMeshCommand{{Mesh: a}, {Mesh: nil}, {Mesh: alpha}, {Mesh: posed}, {Mesh: b}}
	if !batch.rebuild(cmds) {
		t.Fatal("first rebuild should report a change")
	}
	if len(batch.ranges) != 2 || batch.ranges[0].mesh != a || batch.ranges[1].mesh != b {
		t.Fatalf("ranges = %+v", batch.ranges)
	}
	if len(batch.posed) != 1 || batch.posed[0] != posed {
		t.Fatalf("posed = %v", batch.posed)
	}
	if got := len(batch.positions); got != 18 {
		t.Fatalf("positions = %d, want 18", got)
	}
	if batch.positions[9] != 10 {
		t.Fatalf("second mesh x = %v", batch.positions[9])
	}
	want := []uint32{0, 1, 2, 3, 4, 5}
	for i, v := range want {
		if batch.indices[i] != v {
			t.Fatalf("indices = %v", batch.indices)
		}
	}
	if batch.ranges[1].firstIndex != 3 || batch.ranges[1].indexCount != 3 {
		t.Fatalf("range 1 = %+v", batch.ranges[1])
	}
	if batch.rebuild(cmds) {
		t.Fatal("unchanged submission must not rebuild")
	}
	a.SetTexture(NewImage(2, 2))
	if !batch.rebuild(cmds) {
		t.Fatal("version bump must rebuild")
	}
}

func TestMergeShadowRunsCoalescesNeighbours(t *testing.T) {
	m := []*WorldMesh{shadowTestMesh(true, 0), shadowTestMesh(true, 1), shadowTestMesh(true, 2), shadowTestMesh(true, 3)}
	ranges := []shadowCasterRange{{m[0], 0, 3}, {m[1], 3, 6}, {m[2], 9, 3}, {m[3], 12, 3}}
	hidden := map[*WorldMesh]bool{m[2]: true}
	runs := mergeShadowRuns(nil, ranges, func(mesh *WorldMesh) bool { return !hidden[mesh] })
	if len(runs) != 2 || runs[0] != (shadowDrawRun{0, 9}) || runs[1] != (shadowDrawRun{12, 3}) {
		t.Fatalf("runs = %+v", runs)
	}
	runs = mergeShadowRuns(runs, ranges, func(*WorldMesh) bool { return true })
	if len(runs) != 1 || runs[0] != (shadowDrawRun{0, 15}) {
		t.Fatalf("all visible runs = %+v", runs)
	}
	runs = mergeShadowRuns(runs, ranges, func(*WorldMesh) bool { return false })
	if len(runs) != 0 {
		t.Fatalf("none visible runs = %+v", runs)
	}
}
