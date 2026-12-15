package maps

import (
	"math"
	"testing"

	"github.com/kivutar/goro/game/internal/testutil"
	"github.com/kivutar/goro/game/scene"
	"github.com/kivutar/goro/render"
	worldstate "github.com/kivutar/goro/world"
)

func TestGroundMarkerVertsFollowTerrain(t *testing.T) {
	world := worldstate.New()
	world.GAT = testutil.FlatWalkableGAT(8, 8)
	// A ramp rising along x inside the cell the marker sits in.
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			world.GAT.Cells[y*8+x].Heights = [4]float32{float32(x), float32(x + 1), float32(x), float32(x + 1)}
		}
	}
	px, pz := 3.4, 4.7
	verts := groundMarkerVerts(world, px, pz)
	n := groundMarkerSegments
	if len(verts) != (n+1)*(n+1) {
		t.Fatalf("vertex count = %d, want %d", len(verts), (n+1)*(n+1))
	}
	for i, v := range verts {
		if want := scene.TerrainHeightAtRenderPoint(world, v.X, v.Z); math.Abs(v.Y-want) > 1e-9 {
			t.Fatalf("vertex %d y = %.4f, want terrain height %.4f", i, v.Y, want)
		}
	}
	first, last := verts[0], verts[len(verts)-1]
	if math.Abs(first.X-(px-GroundMarkerRadius)) > 1e-9 || math.Abs(first.Z-(pz-GroundMarkerRadius)) > 1e-9 ||
		math.Abs(last.X-(px+GroundMarkerRadius)) > 1e-9 || math.Abs(last.Z-(pz+GroundMarkerRadius)) > 1e-9 {
		t.Fatalf("marker spans %.3f,%.3f to %.3f,%.3f, want it centred on %.3f,%.3f", first.X, first.Z, last.X, last.Z, px, pz)
	}
	// The ramp climbs one unit per cell, so the marker's far edge is higher.
	if rise := verts[n].Y - verts[0].Y; math.Abs(rise-2*GroundMarkerRadius) > 1e-6 {
		t.Fatalf("marker rise across x = %.4f, want %.4f", rise, 2*GroundMarkerRadius)
	}
}

func TestGroundMarkerStaysFlatAcrossACliff(t *testing.T) {
	world := worldstate.New()
	world.GAT = testutil.FlatWalkableGAT(8, 8)
	// Cells from x=4 on are 40 units above the ones before them.
	for y := 0; y < 8; y++ {
		for x := 4; x < 8; x++ {
			world.GAT.Cells[y*8+x].Heights = [4]float32{40, 40, 40, 40}
		}
	}
	verts := groundMarkerVerts(world, 3.9, 4.5)
	lo, hi := verts[0].Y, verts[0].Y
	for _, v := range verts {
		lo, hi = math.Min(lo, v.Y), math.Max(hi, v.Y)
	}
	if hi-lo > 2*groundMarkerMaxRise+1e-9 {
		t.Fatalf("marker spans %.2f of height across a cliff, want at most %.2f", hi-lo, 2*groundMarkerMaxRise)
	}
}

func TestGroundMarkerIndicesStayInsideTheGrid(t *testing.T) {
	n := groundMarkerSegments
	indices := groundMarkerIndices()
	if len(indices) != n*n*6 {
		t.Fatalf("index count = %d, want %d", len(indices), n*n*6)
	}
	for _, i := range indices {
		if int(i) >= (n+1)*(n+1) {
			t.Fatalf("index %d is outside the %dx%d vertex grid", i, n+1, n+1)
		}
	}
}

func TestGroundMarkerPointIsTheSentPoint(t *testing.T) {
	px, pz := GroundMarkerPoint(30*256+64, 20*256+192)
	if px != 30.25 || pz != 20.75 {
		t.Fatalf("marker point = %.3f,%.3f, want 30.250,20.750", px, pz)
	}
}

func TestGroundMarkerImageIsARingAroundADot(t *testing.T) {
	img := groundMarkerImage()
	alphaAt := func(r float64) uint8 {
		// The texture centre sits between pixels, so sample on the diagonal.
		c := float64(groundMarkerTexSize-1) / 2
		return img.NRGBAAt(int(math.Round(c+r)), int(math.Round(c))).A
	}
	if a := img.NRGBAAt(0, 0).A; a != 0 {
		t.Fatalf("corner alpha = %d, want transparent", a)
	}
	if a := alphaAt(21); a < 240 {
		t.Fatalf("ring alpha = %d, want opaque", a)
	}
	if a := alphaAt(2); a < 240 {
		t.Fatalf("dot alpha = %d, want opaque", a)
	}
	if a := alphaAt(12); a != 0 {
		t.Fatalf("gap between dot and ring alpha = %d, want transparent", a)
	}
	if a := alphaAt(30); a != 0 {
		t.Fatalf("outside the ring alpha = %d, want transparent", a)
	}
	ring := img.NRGBAAt(int(math.Round(float64(groundMarkerTexSize-1)/2+21)), groundMarkerTexSize/2)
	if ring.G < 200 {
		t.Fatalf("ring colour = %+v, want the tile cursor green", ring)
	}
}

func TestDrawGroundMarkerSkipsOffscreenAndInvalidPoints(t *testing.T) {
	world := worldstate.New()
	world.GAT = testutil.FlatWalkableGAT(8, 8)
	m := &System{}
	screen := render.NewFrame(64, 64)
	proj := scene.Projection{PlayerX: 4, PlayerY: 4}
	m.DrawGroundMarker(screen, nil, proj, 4, 4, 1)
	m.DrawGroundMarker(screen, world, proj, math.NaN(), 4, 1)
	m.DrawGroundMarker(screen, world, proj, 4, 4, 0)
	if m.groundMarker != nil {
		t.Fatal("a skipped marker still built its texture")
	}
}
