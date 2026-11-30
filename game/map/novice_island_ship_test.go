package maps

import (
	"os"
	"testing"

	"github.com/kivutar/goro/game/scene"
	"github.com/kivutar/goro/res"
)

func noviceDataManager(t *testing.T) *res.Manager {
	t.Helper()
	root := os.Getenv("GORO_DATA_DIR")
	if root == "" {
		t.Skip("set GORO_DATA_DIR to run novice island ship tests")
	}
	manager, err := res.NewManager(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, archive := range manager.Archives {
			_ = archive.Close()
		}
	})
	return manager
}

func readMapFile(t *testing.T, manager *res.Manager, name string) []byte {
	t.Helper()
	for _, candidate := range []string{name, "data\\" + name, "data/" + name} {
		if data, err := manager.ReadFile(candidate); err == nil {
			return data
		}
	}
	t.Fatalf("missing %s", name)
	return nil
}

func isNoviceIslandShip(rsm *res.RSM) bool {
	return rsm != nil && len(rsm.Textures) == 6 && len(rsm.Nodes) == 1 && len(rsm.Nodes[0].Vertices) == 529
}

func loadNoviceIslandShip(t *testing.T, manager *res.Manager) *res.RSM {
	t.Helper()
	rsw, err := res.ParseRSW(readMapFile(t, manager, "int_land.rsw"))
	if err != nil {
		t.Fatal(err)
	}
	var last error
	for _, model := range rsw.Models {
		for _, candidate := range res.RSMModelCandidates(model.Filename) {
			data, err := manager.ReadFile(candidate)
			if err != nil {
				last = err
				continue
			}
			rsm, err := res.ParseRSM(data)
			if err != nil {
				last = err
				continue
			}
			if isNoviceIslandShip(rsm) {
				return rsm
			}
		}
	}
	t.Fatalf("novice island sailing ship RSM not found: %v", last)
	return nil
}

func TestNoviceIslandShipLoadsAndHasBounds(t *testing.T) {
	manager := noviceDataManager(t)
	rsm := loadNoviceIslandShip(t, manager)
	if rsm.VersionMajor != 1 || rsm.VersionMinor != 4 {
		t.Fatalf("ship RSM version = %d.%d, want 1.4", rsm.VersionMajor, rsm.VersionMinor)
	}
	if got := len(rsm.Nodes[0].Faces); got != 696 {
		t.Fatalf("ship faces = %d, want 696", got)
	}
	indices := selectedRSMNodeIndices(rsm, "")
	bounds := calculateRSMBoundsForNodes(rsm, indices)
	if bounds.model.empty() {
		t.Fatal("ship model bounds are empty")
	}
	sizeX := bounds.model.max.X - bounds.model.min.X
	sizeY := bounds.model.max.Y - bounds.model.min.Y
	sizeZ := bounds.model.max.Z - bounds.model.min.Z
	if sizeX < 1 || sizeY < 1 || sizeZ < 1 {
		t.Fatalf("ship model bounds too small: %#v", bounds.model)
	}
	t.Logf("ship model bounds min=%v max=%v", bounds.model.min, bounds.model.max)
}

func TestNoviceIslandShipVisibleAtArrival(t *testing.T) {
	manager := noviceDataManager(t)
	rsw, err := res.ParseRSW(readMapFile(t, manager, "int_land.rsw"))
	if err != nil {
		t.Fatal(err)
	}
	gnd, err := res.ParseGND(readMapFile(t, manager, "int_land.gnd"))
	if err != nil {
		t.Fatal(err)
	}
	sys := &System{}
	models := map[string]*res.RSM{}
	var docked *ModelPlacement
	for i, model := range rsw.Models {
		rsm := sys.rsmModelForPlacement(manager, models, model)
		if !isNoviceIslandShip(rsm) {
			continue
		}
		placement := ModelPlacement{
			Index: i,
			Model: model,
			BaseX: float64(model.Position.X) + float64(gnd.Width),
			BaseY: float64(model.Position.Z) + float64(gnd.Height),
		}
		bounds, ok := sys.rsmWorldBoundsForPlacement(rsm, rsw, placement)
		if !ok {
			t.Fatalf("placement %d: empty world bounds", i)
		}
		t.Logf("ship idx=%d scale=%v base=(%.2f,%.2f) AABB min=%v max=%v", i, model.Scale, placement.BaseX, placement.BaseY, bounds.min, bounds.max)
		if model.Scale.X < 0 {
			if bounds.min.X > 85 || bounds.max.X < 85 || bounds.min.Z > 107 || bounds.max.Z < 107 {
				t.Fatalf("docked ship AABB does not cover official arrival 85,107: min=%v max=%v", bounds.min, bounds.max)
			}
			copy := placement
			docked = &copy
		}
	}
	if docked == nil {
		t.Fatal("docked (negatively scaled) novice island ship placement not found")
	}

	proj := scene.NewProjection(1280, 720, 85, 107, 0, scene.DefaultSceneCameraYaw, scene.DefaultSceneCameraPitch, scene.DefaultSceneCameraZoom)
	if proj.VisibleForTriangle(docked.BaseX, docked.BaseY, 0) {
		t.Fatal("docked ship origin should stay outside the point frustum; the box test is what keeps it")
	}
	if !sys.rsmPlacementInsideFrustum(proj, *docked, rsw, manager, models) {
		t.Fatal("docked ship world box should be inside the frustum at arrival")
	}
	visible := sys.visibleRSMPlacements(rsw, gnd, proj, manager, models)
	found := false
	for _, placement := range visible {
		if placement.Index == docked.Index {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("docked ship idx=%d was culled at official arrival 85,107; visible=%d", docked.Index, len(visible))
	}
}
