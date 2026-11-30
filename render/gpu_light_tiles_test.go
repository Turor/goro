package render

import (
	"math"
	"testing"

	"github.com/gogpu/naga"
)

func TestPackLightTilesLayout(t *testing.T) {
	tiles := [][]int{{3, 1, 7, 9, 63}, nil, {2}}
	got := packLightTiles(tiles, 3, 1)
	if len(got) != 3*lightTileTexels {
		t.Fatalf("len %d", len(got))
	}
	if packedTileCount(got, 0) != 5 || packedTileLight(got, 0, 0) != 3 || packedTileLight(got, 0, 3) != 9 || packedTileLight(got, 0, 4) != 63 {
		t.Fatalf("tile 0 = %v", got[:lightTileTexels])
	}
	if packedTileCount(got, 1) != 0 || packedTileCount(got, 2) != 1 || packedTileLight(got, 2, 0) != 2 {
		t.Fatalf("tiles = %v", got)
	}
	var many []int
	for i := 0; i < MaxLightsPerTile+5; i++ {
		many = append(many, i)
	}
	capped := packLightTiles([][]int{many}, 1, 1)
	if packedTileCount(capped, 0) != MaxLightsPerTile || packedTileLight(capped, 0, MaxLightsPerTile-1) != MaxLightsPerTile-1 {
		t.Fatalf("cap = %v", capped)
	}
}

func TestInvertMatrix4(t *testing.T) {
	m := [16]float32{2, 0, 0, 0, 0, 0.5, 0, 0, 0, 0, -1.02, -1, 3, -4, 5, 6}
	inv, ok := invertMatrix4(m)
	if !ok {
		t.Fatal("not invertible")
	}
	for c := 0; c < 4; c++ {
		for r := 0; r < 4; r++ {
			var sum float32
			for k := 0; k < 4; k++ {
				sum += m[k*4+r] * inv[c*4+k]
			}
			want := float32(0)
			if r == c {
				want = 1
			}
			if math.Abs(float64(sum-want)) > 1e-5 {
				t.Fatalf("m*inv[%d][%d] = %v", r, c, sum)
			}
		}
	}
	if _, ok := invertMatrix4([16]float32{}); ok {
		t.Fatal("zero matrix inverted")
	}
}

func TestLightCullShaderParses(t *testing.T) {
	ast, err := naga.Parse(lightCullShaderWGSL)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if _, err := naga.Lower(ast); err != nil {
		t.Fatalf("lower: %v", err)
	}
}

// cpuCullTile mirrors light_cull.wgsl for one tile so the test can check the
// GPU plane test is at least as inclusive as the CPU screen-rect binning.
func cpuCullTile(inv [16]float32, tx, ty, tilesX, tilesY int, light PointLight) bool {
	unproject := func(x, y, z float32) [3]float64 {
		var p [4]float64
		for i := 0; i < 4; i++ {
			p[i] = float64(inv[i]*x + inv[4+i]*y + inv[8+i]*z + inv[12+i])
		}
		return [3]float64{p[0] / p[3], p[1] / p[3], p[2] / p[3]}
	}
	x0 := float32(tx)/float32(tilesX)*2 - 1
	x1 := float32(tx+1)/float32(tilesX)*2 - 1
	y0 := 1 - float32(ty)/float32(tilesY)*2
	y1 := 1 - float32(ty+1)/float32(tilesY)*2
	n00, n10, n11, n01 := unproject(x0, y0, -1), unproject(x1, y0, -1), unproject(x1, y1, -1), unproject(x0, y1, -1)
	f00, f10, f11 := unproject(x0, y0, 1), unproject(x1, y0, 1), unproject(x1, y1, 1)
	f01 := unproject(x0, y1, 1)
	var inside [3]float64
	for _, p := range [][3]float64{n00, n10, n11, n01, f00, f10, f11, f01} {
		for i := range inside {
			inside[i] += p[i] / 8
		}
	}
	sub := func(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
	dot := func(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
	cross := func(a, b [3]float64) [3]float64 {
		return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
	}
	c := [3]float64{float64(light.Position[0]), float64(light.Position[1]), float64(light.Position[2])}
	for _, tri := range [][3][3]float64{{n00, n01, f00}, {n10, n11, f10}, {n00, n10, f00}, {n01, n11, f01}, {n00, n10, n11}, {f00, f10, f11}} {
		n := cross(sub(tri[1], tri[0]), sub(tri[2], tri[0]))
		l := math.Sqrt(dot(n, n))
		if l < 1e-12 {
			continue
		}
		n = [3]float64{n[0] / l, n[1] / l, n[2] / l}
		d := -dot(n, tri[0])
		if dot(n, inside)+d < 0 {
			n, d = [3]float64{-n[0], -n[1], -n[2]}, -d
		}
		if dot(n, c)+d < -float64(light.Range) {
			return false
		}
	}
	return true
}

func TestGPUCullCoversCPUBinning(t *testing.T) {
	// A perspective camera looking down -z from (0, 5, 10).
	proj := perspectiveTest(60, 16.0/9.0, 1, 200)
	view := lookAtTest([3]float32{0, 5, 10}, [3]float32{0, 0, 0}, [3]float32{0, 1, 0})
	vp := mulTest(proj, view)
	inv, ok := invertMatrix4(vp)
	if !ok {
		t.Fatal("vp not invertible")
	}
	lights := []PointLight{
		{Position: [3]float32{0, 0, 0}, Range: 2, Intensity: 1, Color: [3]float32{1, 1, 1}},
		{Position: [3]float32{-6, 1, -3}, Range: 1.5, Intensity: 1, Color: [3]float32{1, 1, 1}},
		{Position: [3]float32{4, 0, 2}, Range: 3, Intensity: 1, Color: [3]float32{1, 1, 1}},
	}
	tx, ty, _ := LightTileGrid(320, 180)
	cpu := AssignTileLights(lights, vp, tx, ty)
	gpuHits, cpuHits := 0, 0
	for tile, list := range cpu {
		x, y := tile%tx, tile/tx
		for li, light := range lights {
			gpu := cpuCullTile(inv, x, y, tx, ty, light)
			if gpu {
				gpuHits++
			}
			inCPU := false
			for _, idx := range list {
				if idx == li {
					inCPU = true
				}
			}
			if inCPU {
				cpuHits++
			}
			// A tile whose centre pixel is lit must be kept by the GPU test.
			if pixelLit(vp, inv, x, y, tx, ty, light) && !gpu {
				t.Fatalf("GPU cull dropped light %d from lit tile %d,%d", li, x, y)
			}
		}
	}
	if gpuHits == 0 || gpuHits > cpuHits*2 {
		t.Fatalf("gpu hits %d cpu hits %d", gpuHits, cpuHits)
	}
}

// pixelLit reports whether the light sphere touches the tile-centre ray.
func pixelLit(vp, inv [16]float32, tx, ty, tilesX, tilesY int, light PointLight) bool {
	x := (float32(tx)+0.5)/float32(tilesX)*2 - 1
	y := 1 - (float32(ty)+0.5)/float32(tilesY)*2
	un := func(z float32) [3]float64 {
		var p [4]float64
		for i := 0; i < 4; i++ {
			p[i] = float64(inv[i]*x + inv[4+i]*y + inv[8+i]*z + inv[12+i])
		}
		return [3]float64{p[0] / p[3], p[1] / p[3], p[2] / p[3]}
	}
	a, b := un(-1), un(1)
	d := [3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]}
	c := [3]float64{float64(light.Position[0]) - a[0], float64(light.Position[1]) - a[1], float64(light.Position[2]) - a[2]}
	dd := d[0]*d[0] + d[1]*d[1] + d[2]*d[2]
	s := (c[0]*d[0] + c[1]*d[1] + c[2]*d[2]) / dd
	if s < 0 {
		s = 0
	}
	if s > 1 {
		s = 1
	}
	q := [3]float64{a[0] + d[0]*s - float64(light.Position[0]), a[1] + d[1]*s - float64(light.Position[1]), a[2] + d[2]*s - float64(light.Position[2])}
	return math.Sqrt(q[0]*q[0]+q[1]*q[1]+q[2]*q[2]) < float64(light.Range)
}

func perspectiveTest(fovDeg, aspect, near, far float64) [16]float32 {
	f := 1 / math.Tan(fovDeg*math.Pi/360)
	return [16]float32{
		float32(f / aspect), 0, 0, 0,
		0, float32(f), 0, 0,
		0, 0, float32((far + near) / (near - far)), -1,
		0, 0, float32(2 * far * near / (near - far)), 0,
	}
}

func lookAtTest(eye, center, up [3]float32) [16]float32 {
	norm := func(v [3]float64) [3]float64 {
		l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
		return [3]float64{v[0] / l, v[1] / l, v[2] / l}
	}
	cross := func(a, b [3]float64) [3]float64 {
		return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
	}
	e := [3]float64{float64(eye[0]), float64(eye[1]), float64(eye[2])}
	f := norm([3]float64{float64(center[0]) - e[0], float64(center[1]) - e[1], float64(center[2]) - e[2]})
	s := norm(cross(f, [3]float64{float64(up[0]), float64(up[1]), float64(up[2])}))
	u := cross(s, f)
	dot := func(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
	return [16]float32{
		float32(s[0]), float32(u[0]), float32(-f[0]), 0,
		float32(s[1]), float32(u[1]), float32(-f[1]), 0,
		float32(s[2]), float32(u[2]), float32(-f[2]), 0,
		float32(-dot(s, e)), float32(-dot(u, e)), float32(dot(f, e)), 1,
	}
}

func mulTest(a, b [16]float32) [16]float32 {
	var out [16]float32
	for c := 0; c < 4; c++ {
		for r := 0; r < 4; r++ {
			var sum float32
			for k := 0; k < 4; k++ {
				sum += a[k*4+r] * b[c*4+k]
			}
			out[c*4+r] = sum
		}
	}
	return out
}
