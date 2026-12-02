package main

import (
	"math"
	"testing"
)

// TestUntiltKeepsTerraceAndHill: a diagonal floor plus an 8-unit terrace
// and a 20-unit hill; after untilt the plane is gone and both local
// rises remain.
func TestUntiltKeepsTerraceAndHill(t *testing.T) {
	m := box("m", 80, 80)
	for y := 0; y < 80; y++ {
		for x := 0; x < 80; x++ {
			h := 0.25*float64(x) + 0.20*float64(y)
			if x >= 40 {
				h += 8
			}
			if x >= 55 && x < 65 && y >= 55 && y < 65 {
				h += 20
			}
			m.Height[y*80+x] = float32(h)
		}
	}
	pl := fitRobustFloorPlane(m, 0)
	if pl.rise < 15 {
		t.Fatalf("expected a large diagonal rise, got %+v", pl)
	}
	_, _, _ = untiltByPlane(m, 0, pl, percentile(walkableHeights(m, 0), 15))
	var west, east []float64
	for y := 5; y < 50; y++ {
		for x := 0; x < 30; x++ {
			west = append(west, float64(m.Height[y*80+x]))
		}
		for x := 50; x < 75; x++ {
			east = append(east, float64(m.Height[y*80+x]))
		}
	}
	if percentile(west, 95)-percentile(west, 5) > 3 {
		t.Fatalf("west terrace still sloped: %.2f..%.2f", percentile(west, 5), percentile(west, 95))
	}
	if percentile(east, 95)-percentile(east, 5) > 3 {
		t.Fatalf("east terrace still sloped: %.2f..%.2f", percentile(east, 5), percentile(east, 95))
	}
	step := median(east) - median(west)
	if math.Abs(step-8) > 1.5 {
		t.Fatalf("terrace step %.2f, want ~8", step)
	}
	hill := float64(m.Height[60*80+60])
	around := float64(m.Height[60*80+50])
	if hill-around < 15 {
		t.Fatalf("hill rise %.2f, want ~20", hill-around)
	}
}

// TestUntiltLeavesFlatPlain: the south is a flat plain and the north
// climbs toward the far corner. A raw plane subtract would tilt the
// plain the other way; the faded plane subtract must leave it nearly flat
// and still take the climb off the north, keeping a local bump.
func TestUntiltLeavesFlatPlain(t *testing.T) {
	m := box("m", 80, 80)
	for y := 0; y < 80; y++ {
		for x := 0; x < 80; x++ {
			h := 0.0
			if y >= 30 {
				h = 0.5 * float64(y-30)
			}
			if x >= 55 && x < 70 && y >= 55 && y < 70 {
				h += 12
			}
			m.Height[y*80+x] = float32(h)
		}
	}
	pl := fitRobustFloorPlane(m, 0)
	_, _, _ = untiltByPlane(m, 0, pl, percentile(walkableHeights(m, 0), 15))
	var south []float64
	for y := 0; y < 10; y++ {
		for x := 0; x < 80; x++ {
			south = append(south, float64(m.Height[y*80+x]))
		}
	}
	lo, hi := percentile(south, 5), percentile(south, 95)
	if hi-lo > 3 || math.Abs(median(south)) > 4 {
		t.Fatalf("south plain became %.2f..%.2f (median %.2f)", lo, hi, median(south))
	}
	corner := float64(m.Height[75*80+10])
	if corner-median(south) > 8 {
		t.Fatalf("north still climbs: corner %.2f above south %.2f", corner, median(south))
	}
	bump := float64(m.Height[62*80+62]) - float64(m.Height[62*80+40])
	if bump < 8 {
		t.Fatalf("north bump %.2f, want ~12", bump)
	}
}
