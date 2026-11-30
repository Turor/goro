package scene_test

import (
	"testing"

	"github.com/kivutar/goro/game/scene"
)

func TestVisibleForBoxKeepsLargeModelWhoseOriginIsOffScreen(t *testing.T) {
	// Same camera as the offline map preview: 1280x720, default pitch and zoom,
	// looking at the official int_land arrival cell.
	proj := scene.NewProjection(1280, 720, 85, 107, 0, scene.DefaultSceneCameraYaw, scene.DefaultSceneCameraPitch, scene.DefaultSceneCameraZoom)
	if !proj.VisibleForTriangle(85, 107, 0) {
		t.Fatal("look-at point should be visible")
	}
	// World-space box of the docked Alberta sailing ship on int_land. Its
	// placement origin is far enough from the camera target that an origin-only
	// test rejects it, even though the hull covers the arrival cell.
	originX, originY := 112.23, 83.67
	if proj.VisibleForTriangle(originX, originY, 0) {
		t.Fatalf("ship origin at %.2f,%.2f unexpectedly passed the point test", originX, originY)
	}
	min := scene.Point3{X: 78.94, Y: -15.61, Z: 45.59}
	max := scene.Point3{X: 134.85, Y: 30.23, Z: 119.08}
	if !proj.VisibleForBox(min, max) {
		t.Fatal("docked ship world box should intersect the frustum at arrival")
	}
	behind := scene.Point3{X: 85, Y: 0, Z: 0}
	behindMax := scene.Point3{X: 86, Y: 1, Z: 10}
	if proj.VisibleForBox(behind, behindMax) {
		t.Fatal("box well behind the camera should be culled")
	}
	open := scene.Projection{PlayerX: 85, PlayerY: 107}
	if !open.VisibleForBox(min, max) {
		t.Fatal("zero view matrix should keep the box visible")
	}
}
