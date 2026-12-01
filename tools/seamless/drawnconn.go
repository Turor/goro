package main

import "fmt"

// resizeDrawnConnectors re-sizes every connector marked drawn (t483u) to the
// layout the solver actually produced: it abuts the drawn edge of Near and of
// Far and spans the overlap of their drawn widths. The field's links are
// rewritten to the new rectangle and the world is solved again, until the
// solver leaves the rectangle where it is (a connector that sits on a loop
// shifts the loop's residual, so one pass is not always enough). It returns
// one line per resized field for the plan notes.
func resizeDrawnConnectors(maps map[string]*MapInfo, newMaps []*MapInfo, newSide map[string]connSide, links []Link, res []PlanResult, build func([]Link) *World) []string {
	var drawn []*MapInfo
	for _, nm := range newMaps {
		if newSide[nm.Name].Drawn {
			drawn = append(drawn, nm)
		}
	}
	if len(drawn) == 0 {
		return nil
	}
	for _, nm := range drawn {
		nm.FullDrawn = true
	}
	var notes []string
	for iter := 0; iter < 6; iter++ {
		for _, nm := range drawn {
			nm.Hidden = nil // marks from a pass at another size would index the wrong cells
		}
		w := build(links)
		changed := false
		notes = notes[:0]
		for _, nm := range drawn {
			cs := newSide[nm.Name]
			pn, okN := w.Pos[cs.Near]
			pf, okF := w.Pos[cs.Far]
			if !okN || !okF || maps[cs.Near] == nil || maps[cs.Far] == nil {
				notes = append(notes, fmt.Sprintf("%s: %s/%s not placed, kept its size", nm.Name, cs.Near, cs.Far))
				continue
			}
			off := pf.Sub(pn)
			rect, ok := gapRectDrawn(maps[cs.Near], maps[cs.Far], off, cs.Side)
			if !ok {
				notes = append(notes, fmt.Sprintf("%s: the drawn edges of %s and %s leave no 20-cell gap, kept its size", nm.Name, cs.Near, cs.Far))
				continue
			}
			ww, hh := rect.X1-rect.X0+1, rect.Y1-rect.Y0+1
			org := Pt{rect.X0, rect.Y0}
			for i := range links {
				l := &links[i]
				switch {
				case l.A == nm.Name && l.B == cs.Near:
					if l.Offset != (Pt{-org.X, -org.Y}) {
						changed = true
					}
					l.Offset = Pt{-org.X, -org.Y}
				case l.A == nm.Name && l.B == cs.Far:
					if l.Offset != off.Sub(org) {
						changed = true
					}
					l.Offset = off.Sub(org)
				}
			}
			if ww != nm.W || hh != nm.H {
				changed = true
				nm.W, nm.H = ww, hh
				nm.Walk = make([]byte, ww*hh)
				nm.Height = make([]float32, ww*hh)
				nm.BBox = Rect{0, 0, ww - 1, hh - 1}
				nm.Walkable = ww * hh
			}
			for i := range res {
				for j := range res[i].NewMaps {
					if r := &res[i].NewMaps[j]; r.Name == nm.Name {
						r.W, r.H, r.Origin, r.Shift = ww, hh, org, off
					}
				}
			}
			notes = append(notes, fmt.Sprintf("%s %dx%d abuts the drawn edges of %s and %s", nm.Name, ww, hh, cs.Near, cs.Far))
		}
		if !changed {
			for _, nm := range drawn {
				nm.Hidden = nil
			}
			return notes
		}
	}
	notes = append(notes, "drawn connector sizes did not settle in 6 passes")
	return notes
}
