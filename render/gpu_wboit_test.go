package render

import (
	"testing"

	"github.com/gogpu/gputypes"
)

func TestWboitEligibleIsOrderedSourceOverAlpha(t *testing.T) {
	for _, tc := range []struct {
		opts DrawTrianglesOptions
		want bool
	}{
		{DrawTrianglesOptions{DepthTest: true}, true},
		{DrawTrianglesOptions{}, true},
		{DrawTrianglesOptions{DepthTest: true, DepthWrite: true}, false},
		{DrawTrianglesOptions{DepthTest: true, AfterBillboards: true}, false},
		{DrawTrianglesOptions{DepthTest: true, Blend: BlendLighter}, false},
		{DrawTrianglesOptions{DepthTest: true, Blend: BlendSrcAlphaDstAlpha}, false},
	} {
		if got := wboitEligible(tc.opts); got != tc.want {
			t.Fatalf("wboitEligible(%+v) = %v, want %v", tc.opts, got, tc.want)
		}
	}
}

// Every alpha draw lands in exactly one pass: eligible ones in the WBOIT
// pass, the rest in the ordered pass; with WBOIT off nothing is skipped.
func TestWboitSkipSplitsPasses(t *testing.T) {
	eligible := DrawTrianglesOptions{DepthTest: true}
	additive := DrawTrianglesOptions{DepthTest: true, Blend: BlendLighter}
	r := &gpuRenderer{}
	if r.wboitSkip(eligible) || r.wboitSkip(additive) {
		t.Fatal("inactive WBOIT skipped a draw")
	}
	r.wboit.active = true
	if !r.wboitSkip(eligible) || r.wboitSkip(additive) {
		t.Fatal("ordered pass must leave out only eligible draws")
	}
	r.wboit.drawing = true
	if r.wboitSkip(eligible) || !r.wboitSkip(additive) {
		t.Fatal("WBOIT pass must draw only eligible draws")
	}
}

func TestWboitBlendStates(t *testing.T) {
	accum, reveal := wboitBlendStates()
	if accum.Color.SrcFactor != gputypes.BlendFactorOne || accum.Color.DstFactor != gputypes.BlendFactorOne {
		t.Fatalf("accumulation must add: %+v", accum)
	}
	if reveal.Color.SrcFactor != gputypes.BlendFactorZero || reveal.Color.DstFactor != gputypes.BlendFactorOneMinusSrc {
		t.Fatalf("revealage must multiply by 1 - alpha: %+v", reveal)
	}
	resolve := wboitResolveBlend()
	if resolve.Color.SrcFactor != gputypes.BlendFactorOneMinusSrcAlpha || resolve.Color.DstFactor != gputypes.BlendFactorSrcAlpha {
		t.Fatalf("resolve must blend by revealage: %+v", resolve)
	}
}

// The CPU mirror of the resolve: two layers composite like ordered blending
// when they share a colour, whatever their order.
func TestWboitResolveMatchesOrderedForSameColour(t *testing.T) {
	bg := float32(0.2)
	c := float32(0.8)
	alphas := []float32{0.5, 0.3}
	weights := []float32{7, 2}
	var accumC, accumA float32
	reveal := float32(1)
	for i, a := range alphas {
		accumC += c * a * weights[i]
		accumA += a * weights[i]
		reveal *= 1 - a
	}
	got := accumC/accumA*(1-reveal) + bg*reveal
	ordered := bg
	for _, a := range alphas {
		ordered = c*a + ordered*(1-a)
	}
	if d := got - ordered; d > 1e-5 || d < -1e-5 {
		t.Fatalf("resolve %v, ordered %v", got, ordered)
	}
}
