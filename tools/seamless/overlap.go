package main

import (
	"fmt"
	"sort"
	"strings"
)

// OverlapOwner is how one authored overlap between two maps was resolved.
type OverlapOwner struct {
	A, B       string
	Cells      int    // world cells both drawn boxes cover
	MaxDepth   int    // deepest overlap, cells, across the thinner axis
	HiddenA    int    // cells of A hidden under B
	HiddenB    int    // cells of B hidden under A
	Ties       int    // cells decided by the name tie-break
	Preset     int    // cells decided by city/vanilla/real-over-generated precedence or an already hidden cell
	Pre        int    // cells already hidden by an earlier seam or overlap
	Rule       string // the rule that decided most cells
	Ambiguous  bool
	AmbiguousW string
}

// overlapOwnerDeepOnly is the overlap depth (cells across the thinner axis)
// beyond which a bad edge band alone no longer explains the overlap.
const overlapDeep = 40

// hideAuthoredOverlaps resolves every overlap between two maps' drawn boxes
// so the composite takes one map's cells (t505u). The layout is the
// designer's: an overlap is deliberate, made so a map's bad edge cells fall
// past the neighbour's edge. So a cell belongs to the map it is deeper inside
// of (its own interior), the other map's cell is hidden and follows the
// owner's ground and walkability, like a blended seam (smooth.go). City and
// vanilla maps own their overlap, a cell already hidden never owns, and a
// tie goes to the alphabetically first map and is counted.
func hideAuthoredOverlaps(w *World, z map[string]float64, generated map[string]bool) []OverlapOwner {
	if w == nil || w.Tiling != "drawn_edge" {
		return nil
	}
	names := sortedKeys(w.Pos)
	boxes := map[string]wbox{}
	for _, n := range names {
		m := w.Maps[n]
		if m == nil || m.Walk == nil || len(m.Height) != m.W*m.H {
			continue
		}
		if b, ok := drawnWorld(w, n); ok {
			boxes[n] = b
		}
	}
	// depth of a cell inside a map's drawn box along the overlap's thin axis:
	// the distance to that map's own edge on that axis (the seam normal)
	depth := func(b wbox, x, y int, crossX bool) int {
		if crossX {
			return min(x-b.X0, b.X1-x)
		}
		return min(y-b.Y0, b.Y1-y)
	}
	var out []OverlapOwner
	for i, a := range names {
		ba, ok := boxes[a]
		if !ok {
			continue
		}
		for _, b := range names[i+1:] {
			bb, ok := boxes[b]
			if !ok {
				continue
			}
			in := ba.inter(bb)
			if in.area() == 0 || !sameComponent(w, a, b) {
				continue
			}
			ma, mb := w.Maps[a], w.Maps[b]
			pa, pb := w.Pos[a], w.Pos[b]
			if ma.Hidden == nil {
				ma.Hidden = map[int]bool{}
			}
			if mb.Hidden == nil {
				mb.Hidden = map[int]bool{}
			}
			iw, ih := in.X1-in.X0+1, in.Y1-in.Y0+1
			crossX := iw <= ih
			o := OverlapOwner{A: a, B: b, Cells: in.area(), MaxDepth: min(iw, ih)}
			fa, fb := fixedTerrain(ma) || ma.Vanilla, fixedTerrain(mb) || mb.Vanilla
			for y := in.Y0; y <= in.Y1; y++ {
				for x := in.X0; x <= in.X1; x++ {
					ia := (y-pa.Y)*ma.W + (x - pa.X)
					ib := (y-pb.Y)*mb.W + (x - pb.X)
					hA, hB := ma.Hidden[ia], mb.Hidden[ib]
					var ownerA bool
					switch {
					case hA && hB:
						continue
					case hA:
						ownerA = false
						o.Pre++
					case hB:
						ownerA = true
						o.Pre++
					case generated[a] != generated[b]:
						ownerA = !generated[a] // a real map beats a generated strip
						o.Preset++
					case fa != fb:
						ownerA = fa
						o.Preset++
					default:
						da, db := depth(ba, x, y, crossX), depth(bb, x, y, crossX)
						switch {
						case da > db:
							ownerA = true
						case db > da:
							ownerA = false
						default:
							ownerA = true // a < b by name
							o.Ties++
						}
					}
					lm, om, li, oi, lz, oz := mb, ma, ib, ia, z[b], z[a]
					if !ownerA {
						lm, om, li, oi, lz, oz = ma, mb, ia, ib, z[a], z[b]
					}
					if lm.Hidden[li] {
						continue // already under another map
					}
					if ownerA {
						o.HiddenB++
					} else {
						o.HiddenA++
					}
					lm.Hidden[li] = true
					// the hidden copy follows the owner's ground and walkability
					lm.Height[li] = float32(oz + float64(om.Height[oi]) - lz)
					lm.Walk[li] = om.Walk[oi]
				}
			}
			switch {
			case o.Preset > o.Cells/2:
				o.Rule = "a city/vanilla map, or a real map over a generated strip, owns"
			default:
				o.Rule = "deeper inside its own map owns (midline of the overlap)"
			}
			var why []string
			if o.MaxDepth > overlapDeep {
				why = append(why, fmt.Sprintf("overlap %d cells deep, more than a bad edge band", o.MaxDepth))
			}
			if iw >= 8 && ih >= 8 && max(iw, ih) < 3*min(iw, ih) {
				why = append(why, fmt.Sprintf("a %dx%d corner overlap, not a strip: the seam axis is a guess", iw, ih))
			}
			if len(why) > 0 {
				o.Ambiguous, o.AmbiguousW = true, strings.Join(why, "; ")
			}
			out = append(out, o)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Cells > out[j].Cells })
	return out
}
