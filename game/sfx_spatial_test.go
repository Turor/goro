package game

import (
	"math"
	"testing"
)

func TestReferenceSpatialSoundPanFollowsLateralOffset(t *testing.T) {
	cases := []struct {
		name    string
		sourceX float64
		want    float64
	}{
		{name: "center", sourceX: 0, want: 0},
		{name: "right max", sourceX: referenceSoundMaxDistanceCells, want: 1},
		{name: "left max", sourceX: -referenceSoundMaxDistanceCells, want: -1},
		{name: "half right", sourceX: referenceSoundMaxDistanceCells / 2, want: 0.5},
		{name: "clamped right", sourceX: referenceSoundMaxDistanceCells * 2, want: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := referenceSpatialSoundPan(0, 0, tc.sourceX, 0)
			if math.Abs(got-tc.want) > 0.0001 {
				t.Fatalf("pan = %.4f, want %.4f", got, tc.want)
			}
		})
	}
}
