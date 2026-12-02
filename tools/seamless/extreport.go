package main

import (
	"math"
	"sort"
	"strings"
)

// ExtSeam is what the walk looks like across one seam of an extension.
type ExtSeam struct {
	Map        string  `json:"map"`
	Lateral    int     `json:"lateral"`
	WalkCells  int     `json:"walk_cells"`
	P50        float64 `json:"step_p50"`
	P90        float64 `json:"step_p90"`
	Max        float64 `json:"step_max"`
	BankMatch  float64 `json:"bank_match"`   // blocked cells on one side that stay blocked on the other (0..1)
	NbDepthMin int     `json:"nb_depth_min"` // cells the neighbour is blocked inward from its drawn edge before the first walkable cell (min/max over walkable laterals)
	NbDepthMax int     `json:"nb_depth_max"`
	// WallCells blocked lanes at the seam stand at WallStepP50/Max apart in height (0 = the wall meets the neighbour's wall edge exactly)
	WallCells   int     `json:"wall_cells"`
	WallStepP50 float64 `json:"wall_step_p50"`
	WallStepMax float64 `json:"wall_step_max"`
}

// ExtReport is the t505 per-extension measurement: floor steps at both
// seams, bank continuity, and whether a path crosses parent -> strip -> far.
type ExtReport struct {
	Strip        string  `json:"strip"`
	Parent       string  `json:"parent"`
	Far          string  `json:"far"`
	Side         string  `json:"side"`
	W            int     `json:"w"`
	H            int     `json:"h"`
	WalkCells    int     `json:"walk_cells"`
	ParentSeam   ExtSeam `json:"parent_seam"`
	FarSeam      ExtSeam `json:"far_seam"`
	PathAnyStep  bool    `json:"path_any_step"`
	PathStep3    bool    `json:"path_step_le3"`
	PathLen      int     `json:"path_len,omitempty"`
	ValleyResult string  `json:"valley_cliffs,omitempty"`
	Mode         string  `json:"mode"`
	WallRise     float64 `json:"wall_rise_p90"` // p90 height of the strip's blocked cells above the nearest floor
	BlockedCells int     `json:"blocked_cells"`
	SheerFaces   int     `json:"sheer_faces"` // lane-to-lane walkable steps over 3 (vertical walls)
}

func measureExtSeam(w *World, strip, nb string) ExtSeam {
	out := ExtSeam{Map: nb}
	bs, _ := drawnWorld(w, strip)
	bn, ok := drawnWorld(w, nb)
	if !ok {
		return out
	}
	sd, _, lat := facing(bs, bn, "")
	out.Lateral = lat
	steps := seamSteps(w, strip, nb, sd)
	out.WalkCells = len(steps)
	if len(steps) > 0 {
		out.P50, out.P90 = percentile(steps, 50), percentile(steps, 90)
		out.Max = steps[0]
		for _, s := range steps {
			out.Max = math.Max(out.Max, s)
		}
	}
	// bank match: lateral positions where either side is blocked in the
	// 3 cells next to the seam; matched when both are.
	lo, hi := max(bs.Y0, bn.Y0), min(bs.Y1, bn.Y1)
	horiz := sd == "E" || sd == "W"
	if !horiz {
		lo, hi = max(bs.X0, bn.X0), min(bs.X1, bn.X1)
	}
	blocked := func(n string, bx wbox, edge int, inward int, t int) bool {
		for d := 0; d < 3; d++ {
			pos := edge + inward*d
			wx, wy := pos, t
			if !horiz {
				wx, wy = t, pos
			}
			_, walk, ok := worldH(w, n, wx, wy)
			if ok && walk {
				return false
			}
		}
		return true
	}
	var edgeS, edgeN, inS, inN int
	switch sd {
	case "E":
		edgeS, edgeN, inS, inN = bs.X1, bn.X0, -1, 1
	case "W":
		edgeS, edgeN, inS, inN = bs.X0, bn.X1, 1, -1
	case "N":
		edgeS, edgeN, inS, inN = bs.Y1, bn.Y0, -1, 1
	default:
		edgeS, edgeN, inS, inN = bs.Y0, bn.Y1, 1, -1
	}
	out.NbDepthMin = 1 << 20
	for t := lo; t <= hi; t++ {
		for d := 0; d < seamDepth; d++ {
			pos := edgeN + inN*d
			wx, wy := pos, t
			if !horiz {
				wx, wy = t, pos
			}
			if _, walk, ok := worldH(w, nb, wx, wy); ok && walk {
				out.NbDepthMin, out.NbDepthMax = min(out.NbDepthMin, d), max(out.NbDepthMax, d)
				break
			}
		}
	}
	if out.NbDepthMin == 1<<20 {
		out.NbDepthMin = -1
	}
	one, both := 0, 0
	var wsteps []float64
	for t := lo; t <= hi; t++ {
		a, b := blocked(strip, bs, edgeS, inS, t), blocked(nb, bn, edgeN, inN, t)
		if a || b {
			one++
			if a && b {
				both++
				sx, sy := at2(horiz, edgeS, t)
				nx, ny := at2(horiz, edgeN, t)
				hs, _, ok1 := worldH(w, strip, sx, sy)
				hn, _, ok2 := worldH(w, nb, nx, ny)
				if ok1 && ok2 {
					wsteps = append(wsteps, math.Abs(hs-hn))
				}
			}
		}
	}
	out.WallCells = len(wsteps)
	if len(wsteps) > 0 {
		out.WallStepP50, out.WallStepMax = percentile(wsteps, 50), percentile(wsteps, 100)
	}
	if one > 0 {
		out.BankMatch = float64(both) / float64(one)
	} else {
		out.BankMatch = 1
	}
	return out
}

// extPath is a 4-neighbour flood from the parent's walkable cells next to
// the strip across strip and far map, capped at maxStep per cell.
func extPath(w *World, parent, strip, far string, maxStep float64) (bool, int) {
	names := []string{parent, strip, far}
	x0, y0, x1, y1 := 1<<30, 1<<30, -1<<30, -1<<30
	for _, n := range names {
		m, p := w.Maps[n], w.Pos[n]
		if m == nil {
			return false, 0
		}
		x0, y0 = min(x0, p.X), min(y0, p.Y)
		x1, y1 = max(x1, p.X+m.W), max(y1, p.Y+m.H)
	}
	W, H := x1-x0, y1-y0
	hgt := make([]float32, W*H)
	own := make([]int8, W*H)
	for i := range own {
		own[i] = -1
	}
	for k, n := range []string{far, parent, strip} { // later wins; strip on top
		m, p := w.Maps[n], w.Pos[n]
		for y := 0; y < m.H; y++ {
			for x := 0; x < m.W; x++ {
				j := y*m.W + x
				if m.Hidden[j] || len(m.Walk) <= j || m.Walk[j] == 0 {
					continue
				}
				gi := (p.Y+y-y0)*W + (p.X + x - x0)
				own[gi] = int8(k)
				hgt[gi] = m.Height[j] + float32(w.Z[n])
			}
		}
	}
	sb, _ := drawnWorld(w, strip)
	dist := make([]int32, W*H)
	for i := range dist {
		dist[i] = -1
	}
	var q []int
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			gi := y*W + x
			if own[gi] != 1 {
				continue
			}
			wx, wy := x+x0, y+y0
			if wx >= sb.X0-3 && wx <= sb.X1+3 && wy >= sb.Y0-3 && wy <= sb.Y1+3 {
				dist[gi] = 0
				q = append(q, gi)
			}
		}
	}
	for h := 0; h < len(q); h++ {
		gi := q[h]
		if own[gi] == 0 {
			return true, int(dist[gi])
		}
		x, y := gi%W, gi/W
		for _, d := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			nx, ny := x+d[0], y+d[1]
			if nx < 0 || ny < 0 || nx >= W || ny >= H {
				continue
			}
			nj := ny*W + nx
			if own[nj] < 0 || dist[nj] >= 0 {
				continue
			}
			if maxStep > 0 && math.Abs(float64(hgt[nj]-hgt[gi])) > maxStep {
				continue
			}
			dist[nj] = dist[gi] + 1
			q = append(q, nj)
		}
	}
	return false, 0
}

func measureExtensions(w *World, gr *GapFillReport, vc *ValleyCliffReport) []ExtReport {
	if gr == nil {
		return nil
	}
	var out []ExtReport
	for _, s := range gr.Seams {
		for _, strip := range s.Maps {
			m := w.Maps[strip]
			if m == nil {
				continue
			}
			parent := strip
			if i := strings.Index(strip, "_ext_"); i > 0 {
				parent = strip[:i]
			}
			far := s.A
			if far == parent {
				far = s.B
			}
			r := ExtReport{Strip: strip, Parent: parent, Far: far, Side: string(s.Side), W: m.W, H: m.H}
			for _, v := range m.Walk {
				if v != 0 {
					r.WalkCells++
				}
			}
			r.Mode = "blend"
			if w.Projected[strip] {
				r.Mode = "project"
				r.WallRise, r.SheerFaces = wallRise(m), sheerFaces(m)
				for _, v := range m.Walk {
					if v == 0 {
						r.BlockedCells++
					}
				}
			}
			r.ParentSeam = measureExtSeam(w, strip, parent)
			r.FarSeam = measureExtSeam(w, strip, far)
			r.PathAnyStep, r.PathLen = extPath(w, parent, strip, far, 0)
			r.PathStep3, _ = extPath(w, parent, strip, far, 3)
			if vc != nil {
				for _, z := range vc.Zones {
					if z.Map == strip {
						r.ValleyResult = z.After
					}
				}
			}
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Strip < out[j].Strip })
	return out
}

// ExtCarve is one opening cut through a neighbour's blocked border band so
// the walkable floor reaches the extension strip.
type ExtCarve struct {
	Strip string `json:"strip"`
	Map   string `json:"map"`
	Cells int    `json:"cells"`
	Lats  int    `json:"laterals"`
	Depth int    `json:"max_depth"`
}

// carveExtensionEntrances (t505) opens the blocked border band of a map
// that faces an extension. Fields keep a 12-24 cell blocked margin before
// their first walkable cell; without an opening the strip would end in a
// wall. At every lateral where the neighbour has a walkable cell within
// seamDepth of its drawn edge, the cells between the edge and that cell
// are made walkable at that cell's height (a step of zero), so the walk
// reaches the strip. Cities are never edited.
func carveExtensionEntrances(w *World, z map[string]float64, gr *GapFillReport) []ExtCarve {
	if gr == nil {
		return nil
	}
	var out []ExtCarve
	for _, s := range gr.Seams {
		for _, strip := range s.Maps {
			// t506u: a projected strip is only opened when it does not already walk
			if w.Projected[strip] {
				parent := strip
				if i := strings.Index(strip, "_ext_"); i > 0 {
					parent = strip[:i]
				}
				far := s.A
				if far == parent {
					far = s.B
				}
				if ok, _ := extPath(w, parent, strip, far, 3); ok {
					continue
				}
			}
			bs, ok := drawnWorld(w, strip)
			if !ok {
				continue
			}
			for _, nb := range []string{s.A, s.B} {
				m := w.Maps[nb]
				if m == nil || fixedTerrain(m) || len(m.Walk) != m.W*m.H || len(m.Height) != m.W*m.H {
					continue
				}
				bn, ok := drawnWorld(w, nb)
				if !ok {
					continue
				}
				sd, _, _ := facing(bs, bn, "")
				horiz := sd == "E" || sd == "W"
				lo, hi := max(bs.Y0, bn.Y0), min(bs.Y1, bn.Y1)
				edgeN, inN := 0, 0
				switch sd {
				case "E":
					edgeN, inN = bn.X0, 1
				case "W":
					edgeN, inN = bn.X1, -1
				case "N":
					edgeN, inN = bn.Y0, 1
				default:
					edgeN, inN = bn.Y1, -1
				}
				if !horiz {
					lo, hi = max(bs.X0, bn.X0), min(bs.X1, bn.X1)
				}
				p := w.Pos[nb]
				rec := ExtCarve{Strip: strip, Map: nb}
				pls := portalLaterals(w, s.A, s.B, horiz)
				// deep entrance scan only for an edge with almost no lane
				lanes := 0
				for t := lo; t <= hi; t++ {
					for d := 0; d < seamDepth; d++ {
						wx, wy := edgeN+inN*d, t
						if !horiz {
							wx, wy = t, edgeN+inN*d
						}
						x, y := wx-p.X, wy-p.Y
						if x < 0 || y < 0 || x >= m.W || y >= m.H {
							break
						}
						if m.Walk[y*m.W+x] != 0 && !m.Hidden[y*m.W+x] {
							lanes++
							break
						}
					}
				}
				if lanes >= 3 {
					pls = nil
				}
				for t := lo; t <= hi; t++ {
					found := -1
					for d := 0; d < laneDepth(t, pls); d++ {
						wx, wy := edgeN+inN*d, t
						if !horiz {
							wx, wy = t, edgeN+inN*d
						}
						x, y := wx-p.X, wy-p.Y
						if x < 0 || y < 0 || x >= m.W || y >= m.H {
							break
						}
						if m.Walk[y*m.W+x] != 0 && !m.Hidden[y*m.W+x] {
							found = d
							break
						}
					}
					if found <= 0 {
						continue
					}
					wx, wy := edgeN+inN*found, t
					if !horiz {
						wx, wy = t, edgeN+inN*found
					}
					h := m.Height[(wy-p.Y)*m.W+(wx-p.X)]
					for d := 0; d < found; d++ {
						wx, wy := edgeN+inN*d, t
						if !horiz {
							wx, wy = t, edgeN+inN*d
						}
						i := (wy-p.Y)*m.W + (wx - p.X)
						if m.Walk[i] == 0 {
							rec.Cells++
						}
						m.Walk[i] = 1
						m.Height[i] = h
					}
					rec.Lats++
					rec.Depth = max(rec.Depth, found)
				}
				if rec.Cells > 0 {
					m.Walkable += rec.Cells
					out = append(out, rec)
				}
			}
		}
	}
	return out
}

// ExtBanks reports how many strip cells were walled so the neighbours'
// blocked borders continue into the strip.
type ExtBanks struct {
	Strip string `json:"strip"`
	Map   string `json:"map"`
	Cells int    `json:"cells"`
	Taper int    `json:"taper"`
}

// shapeExtensionBanks (t505) continues a neighbour's blocked border into
// the strip: where the neighbour is blocked at a lateral (no walkable cell
// in the 3 cells next to the seam), the strip's cells at that lateral nearest
// the seam are blocked too, their height running from the neighbour's edge
// height down to the strip floor over the taper, so cliffs meet at the seam
// and only the real entrance stays open.
func shapeExtensionBanks(w *World, z map[string]float64, gr *GapFillReport) []ExtBanks {
	if gr == nil {
		return nil
	}
	var out []ExtBanks
	for _, s := range gr.Seams {
		for _, strip := range s.Maps {
			sm := w.Maps[strip]
			if w.Projected[strip] {
				continue // projection already carries both banks
			}
			bs, ok := drawnWorld(w, strip)
			if sm == nil || !ok || len(sm.Walk) != sm.W*sm.H {
				continue
			}
			sp := w.Pos[strip]
			for _, nb := range []string{s.A, s.B} {
				bn, ok := drawnWorld(w, nb)
				if !ok || w.Maps[nb] == nil {
					continue
				}
				sd, _, _ := facing(bs, bn, "")
				horiz := sd == "E" || sd == "W"
				lo, hi := max(bs.Y0, bn.Y0), min(bs.Y1, bn.Y1)
				if !horiz {
					lo, hi = max(bs.X0, bn.X0), min(bs.X1, bn.X1)
				}
				depth := sm.W
				if !horiz {
					depth = sm.H
				}
				taper := min(max(8, depth/3), 24)
				edgeN, inN, edgeS, inS := 0, 0, 0, 0
				switch sd {
				case "E":
					edgeN, inN, edgeS, inS = bn.X0, 1, bs.X1, -1
				case "W":
					edgeN, inN, edgeS, inS = bn.X1, -1, bs.X0, 1
				case "N":
					edgeN, inN, edgeS, inS = bn.Y0, 1, bs.Y1, -1
				default:
					edgeN, inN, edgeS, inS = bn.Y1, -1, bs.Y0, 1
				}
				at := func(a, b int) (int, int) {
					if horiz {
						return a, b
					}
					return b, a
				}
				rec := ExtBanks{Strip: strip, Map: nb, Taper: taper}
				for t := lo; t <= hi; t++ {
					blockedN := true
					var edgeH float64
					for d := 0; d < 3; d++ {
						wx, wy := at(edgeN+inN*d, t)
						h, walk, ok := worldH(w, nb, wx, wy)
						if ok && walk {
							blockedN = false
							break
						}
						if d == 0 {
							edgeH = h
						}
					}
					if !blockedN {
						continue
					}
					// strip height at the far end of the taper
					wx, wy := at(edgeS+inS*(taper), t)
					x0, y0 := wx-sp.X, wy-sp.Y
					if x0 < 0 || y0 < 0 || x0 >= sm.W || y0 >= sm.H {
						continue
					}
					floor := float64(sm.Height[y0*sm.W+x0]) + z[strip]
					for k := 0; k < taper; k++ {
						wx, wy := at(edgeS+inS*k, t)
						x, y := wx-sp.X, wy-sp.Y
						if x < 0 || y < 0 || x >= sm.W || y >= sm.H {
							continue
						}
						i := y*sm.W + x
						u := float64(k) / float64(taper)
						if sm.Walk[i] != 0 {
							rec.Cells++
						}
						sm.Walk[i] = 0
						sm.Height[i] = float32(edgeH*(1-u) + floor*u - z[strip])
					}
				}
				if rec.Cells > 0 {
					out = append(out, rec)
				}
			}
			n := 0
			for _, v := range sm.Walk {
				if v != 0 {
					n++
				}
			}
			sm.Walkable = n
		}
	}
	return out
}

func at2(horiz bool, a, t int) (int, int) {
	if horiz {
		return a, t
	}
	return t, a
}
