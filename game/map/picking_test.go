package maps_test

import (
	"math"
	"testing"

	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/game/internal/testutil"
	maps "github.com/kivutar/goro/game/map"
	worldstate "github.com/kivutar/goro/world"
)

func TestHoveredWalkCellUsesRayWalkCell(t *testing.T) {
	world := worldstate.New()
	world.Player.X = 5
	world.Player.Y = 5
	world.GAT = testutil.FlatWalkableGAT(12, 12)
	projection := testutil.Projection(800, 600, 5.5, 5.5, 0)
	point := projection.Project(6.5, 5.5, 0)

	x, y, ok := maps.HoveredWalkCell(client.Context{World: world}, projection, int(point.X), int(point.Y))
	if !ok || x != 6 || y != 5 {
		t.Fatalf("hovered cell = %d,%d ok=%t, want 6,5 true", x, y, ok)
	}
	if _, _, ok := maps.HoveredWalkCell(client.Context{World: world}, projection, -10000, -10000); ok {
		t.Fatal("hover should not fall back to nearest cell outside the projected map")
	}
}

func TestClickedGroundPointMatchesTheClick(t *testing.T) {
	world := worldstate.New()
	world.GAT = testutil.FlatWalkableGAT(40, 40)
	ctx := client.Context{World: world}
	projection := testutil.Projection(1280, 720, 20.5, 20.5, 0)
	n := 0
	for wx := 17.0; wx < 24; wx += 0.37 {
		for wz := 17.0; wz < 24; wz += 0.41 {
			p := projection.Project(wx, wz, 0)
			x, y, fx, fy, ok := maps.ClickedGroundPoint(ctx, projection, int(math.Round(float64(p.X))), int(math.Round(float64(p.Y))))
			if !ok {
				t.Fatalf("click at %.2f,%.2f hit nothing", wx, wz)
			}
			n++
			if int(fx>>8) != x || int(fy>>8) != y {
				t.Fatalf("point %d,%d is outside its own cell %d,%d", fx, fy, x, y)
			}
			if err := math.Hypot(float64(fx)/256-wx, float64(fy)/256-wz); err > 0.05 {
				t.Fatalf("click at %.2f,%.2f resolved to %.3f,%.3f (%.3f cells off)", wx, wz, float64(fx)/256, float64(fy)/256, err)
			}
			cx, cy, _ := maps.ClickedWalkTarget(ctx, projection, int(math.Round(float64(p.X))), int(math.Round(float64(p.Y))))
			if cx != x || cy != y {
				t.Fatalf("walk cell %d,%d differs from ground cell %d,%d", cx, cy, x, y)
			}
		}
	}
	if n < 300 {
		t.Fatalf("only %d clicks checked", n)
	}
}

func TestClickedWalkPointClampsIntoTheGivenCell(t *testing.T) {
	world := worldstate.New()
	world.GAT = testutil.FlatWalkableGAT(40, 40)
	ctx := client.Context{World: world}
	projection := testutil.Projection(1280, 720, 20.5, 20.5, 0)
	p := projection.Project(21.5, 20.5, 0)
	mx, my := int(math.Round(float64(p.X))), int(math.Round(float64(p.Y)))
	fx, fy, ok := maps.ClickedWalkPoint(ctx, projection, mx, my, 20, 20)
	if !ok || int(fx>>8) != 20 || int(fy>>8) != 20 || fx != 20*256+255 {
		t.Fatalf("point for the wrong cell = %d,%d ok=%t, want it clamped into cell 20,20", fx, fy, ok)
	}
}

func TestClampFinePoint(t *testing.T) {
	for _, tc := range []struct {
		v    int32
		cell int
		want int32
	}{{5*256 + 40, 5, 5*256 + 40}, {5 * 256, 5, 5 * 256}, {5*256 + 255, 5, 5*256 + 255}, {6 * 256, 5, 5*256 + 255}, {5*256 - 1, 5, 5 * 256}, {-4, 0, 0}} {
		if got := maps.ClampFinePoint(tc.v, tc.cell); got != tc.want {
			t.Fatalf("ClampFinePoint(%d, %d) = %d, want %d", tc.v, tc.cell, got, tc.want)
		}
	}
}
