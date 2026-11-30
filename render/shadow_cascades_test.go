package render

import (
	"math"
	"testing"
)

func clipOf(m [16]float32, p [3]float32) [4]float32 {
	return [4]float32{
		m[0]*p[0] + m[4]*p[1] + m[8]*p[2] + m[12],
		m[1]*p[0] + m[5]*p[1] + m[9]*p[2] + m[13],
		m[2]*p[0] + m[6]*p[1] + m[10]*p[2] + m[14],
		m[3]*p[0] + m[7]*p[1] + m[11]*p[2] + m[15],
	}
}

func TestShadowCascadeDepthRange(t *testing.T) {
	dir := [3]float32{-0.5, -0.7, -0.5}
	center := [3]float32{210, -4, 160}
	c := DirectionalShadowCascades(center, dir)
	ray := normalize3(dir)
	for i, m := range c.ViewProj {
		mid := clipOf(m, center)
		if math.Abs(float64(mid[2]-0.5)) > 0.001 || mid[3] != 1 {
			t.Fatalf("cascade %d centre depth %v, want 0.5", i, mid)
		}
		above := clipOf(m, add3(center, scale3(ray, -100)))
		below := clipOf(m, add3(center, scale3(ray, 100)))
		if !(above[2] < mid[2] && mid[2] < below[2]) || above[2] < 0 || below[2] > 1 {
			t.Fatalf("cascade %d depth order %v %v %v: toward the sun must be nearer", i, above[2], mid[2], below[2])
		}
		if math.Abs(float64(mid[0])) > 2/float64(shadowCascadeSize) || math.Abs(float64(mid[1])) > 2/float64(shadowCascadeSize) {
			t.Fatalf("cascade %d centre at %v, want within a texel of the middle", i, mid)
		}
		if want := 2 * ShadowCascadeExtents[i] / shadowCascadeSize; c.TexelWorld[i] != want {
			t.Fatalf("cascade %d texel %v, want %v", i, c.TexelWorld[i], want)
		}
	}
	if !(ShadowCascadeExtents[0] < ShadowCascadeExtents[1] && ShadowCascadeExtents[1] < ShadowCascadeExtents[2]) {
		t.Fatal("cascades must grow outward")
	}
}

// Texel snapping: a fixed world point keeps its sub-texel phase as the
// centre moves.
func TestShadowCascadeTexelSnap(t *testing.T) {
	dir := [3]float32{-0.3, -0.8, 0.4}
	p := [3]float32{201.37, 3.2, 155.81}
	phase := func(center [3]float32) (float64, float64) {
		m := shadowCascadeMatrix(center, dir, 12, shadowDepthReach, shadowCascadeSize)
		cp := clipOf(m, p)
		half := float64(shadowCascadeSize) / 2
		x, y := float64(cp[0])*half, float64(cp[1])*half
		return x - math.Floor(x), y - math.Floor(y)
	}
	x0, y0 := phase([3]float32{200, 0, 150})
	for _, c := range [][3]float32{{200.013, 0, 150.2}, {201.5, 0.4, 149.37}, {199.91, -1, 152.03}} {
		x, y := phase(c)
		dx, dy := math.Abs(x-x0), math.Abs(y-y0)
		dx, dy = math.Min(dx, 1-dx), math.Min(dy, 1-dy)
		if dx > 0.02 || dy > 0.02 {
			t.Fatalf("centre %v moved the texel phase by %.3f, %.3f", c, dx, dy)
		}
	}
}
