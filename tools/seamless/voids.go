package main

import (
	"fmt"
	"math"
	"sort"
)

// Voids: black gaps between placed zones. Inside each placement group the
// map rectangles are rasterised; uncovered cells that cannot be reached
// from outside the group (holes) and uncovered cells in the strip between
// two joined maps whose rectangles do not meet (gaps up to maxGap cells)
// are voids. Each connected void becomes a fill patch: heights, walkable
// share and (in the viewer) ground colour are harmonic interpolations of
// the surrounding maps' edge cells, so the zones meet smoothly with no
// hole between them.

// VoidStats counts the voids of a world.
type VoidStats struct {
	HoleCells int        `json:"hole_cells"`
	GapCells  int        `json:"gap_cells"` // between joined maps, not already a hole
	Cells     int        `json:"void_cells"`
	Patches   int        `json:"patches"`
	PerGroup  []int      `json:"per_group,omitempty"`
	Fills     []VoidFill `json:"fills,omitempty"`
}

// VoidFill is one fill patch.
type VoidFill struct {
	Name       string   `json:"name"`
	Group      int      `json:"group"`
	Origin     Pt       `json:"origin"` // placement frame
	W          int      `json:"w"`
	H          int      `json:"h"`
	Cells      int      `json:"cells"`
	Walkable   int      `json:"walkable_cells"`
	Water      int      `json:"water_cells,omitempty"` // next to a lake
	WaterLevel *float64 `json:"water_level,omitempty"`
	Neighbours []string `json:"neighbours"`
	HeightLo   float64  `json:"height_min"`
	HeightHi   float64  `json:"height_max"`
	MaxSlope   float64  `json:"max_slope"`
	// Edge lists the covered cells around the patch (world placement
	// frame, owning map and its local cell) the viewer reads colours from
	Edge []voidEdge `json:"-"`
}

type voidEdge struct {
	at   Pt // placement frame
	m    string
	cell Pt
}

type covGrid struct {
	r     Rect // inclusive
	w, h  int
	cover []int16 // count of rectangles over the cell
}

func (g *covGrid) idx(x, y int) int { return (y-g.r.Y0)*g.w + x - g.r.X0 }

// findVoids rasterises one group and returns the void mask over its grid.
func findVoids(w *World, comp []string, maxGap int) (*covGrid, []bool, int, int) {
	r := Rect{math.MaxInt32, math.MaxInt32, math.MinInt32, math.MinInt32}
	for _, n := range comp {
		q := rectOf(w, n)
		r = Rect{min(r.X0, q.X0), min(r.Y0, q.Y0), max(r.X1, q.X1), max(r.Y1, q.Y1)}
	}
	r = Rect{r.X0 - 1, r.Y0 - 1, r.X1 + 1, r.Y1 + 1}
	g := &covGrid{r: r, w: r.X1 - r.X0 + 1, h: r.Y1 - r.Y0 + 1}
	g.cover = make([]int16, g.w*g.h)
	for _, n := range comp {
		q := rectOf(w, n)
		for y := q.Y0; y <= q.Y1; y++ {
			for x := q.X0; x <= q.X1; x++ {
				g.cover[g.idx(x, y)]++
			}
		}
	}
	out := make([]bool, g.w*g.h)
	// flood the uncovered outside from the frame
	var st []int
	for x := 0; x < g.w; x++ {
		st = append(st, x, (g.h-1)*g.w+x)
	}
	for y := 0; y < g.h; y++ {
		st = append(st, y*g.w, y*g.w+g.w-1)
	}
	for len(st) > 0 {
		i := st[len(st)-1]
		st = st[:len(st)-1]
		if out[i] || g.cover[i] > 0 {
			continue
		}
		out[i] = true
		x, y := i%g.w, i/g.w
		if x > 0 {
			st = append(st, i-1)
		}
		if x < g.w-1 {
			st = append(st, i+1)
		}
		if y > 0 {
			st = append(st, i-g.w)
		}
		if y < g.h-1 {
			st = append(st, i+g.w)
		}
	}
	void := make([]bool, g.w*g.h)
	holes := 0
	for i := range void {
		if g.cover[i] == 0 && !out[i] {
			void[i] = true
			holes++
		}
	}
	in := map[string]bool{}
	for _, n := range comp {
		in[n] = true
	}
	gaps := 0
	for _, p := range w.Pairs {
		if !in[p.A] || !in[p.B] {
			continue
		}
		a, b := rectOf(w, p.A), rectOf(w, p.B)
		var s Rect
		switch {
		case a.X0 <= b.X1 && b.X0 <= a.X1: // shared x span, gap in y
			s = Rect{max(a.X0, b.X0), 0, min(a.X1, b.X1), 0}
			if a.Y1 < b.Y0 {
				s.Y0, s.Y1 = a.Y1+1, b.Y0-1
			} else if b.Y1 < a.Y0 {
				s.Y0, s.Y1 = b.Y1+1, a.Y0-1
			} else {
				continue
			}
		case a.Y0 <= b.Y1 && b.Y0 <= a.Y1:
			s = Rect{0, max(a.Y0, b.Y0), 0, min(a.Y1, b.Y1)}
			if a.X1 < b.X0 {
				s.X0, s.X1 = a.X1+1, b.X0-1
			} else if b.X1 < a.X0 {
				s.X0, s.X1 = b.X1+1, a.X0-1
			} else {
				continue
			}
		default:
			continue
		}
		if s.X1-s.X0+1 > maxGap && s.Y1-s.Y0+1 > maxGap {
			continue
		}
		if min(s.X1-s.X0, s.Y1-s.Y0)+1 > maxGap {
			continue
		}
		for y := s.Y0; y <= s.Y1; y++ {
			for x := s.X0; x <= s.X1; x++ {
				i := g.idx(x, y)
				if g.cover[i] == 0 && !void[i] {
					void[i] = true
					gaps++
				}
			}
		}
	}
	return g, void, holes, gaps
}

// measureVoids counts the voids of every group of w.
func measureVoids(w *World, maxGap int) VoidStats {
	var vs VoidStats
	for _, comp := range w.Components {
		if len(comp) < 2 {
			vs.PerGroup = append(vs.PerGroup, 0)
			continue
		}
		_, _, h, g := findVoids(w, comp, maxGap)
		vs.HoleCells += h
		vs.GapCells += g
		vs.PerGroup = append(vs.PerGroup, h+g)
	}
	vs.Cells = vs.HoleCells + vs.GapCells
	return vs
}

// coverAt is the map (and its local cell) drawn at placement cell p among
// comp: a walkable cell wins.
func coverAt(w *World, comp []string, p Pt) (string, Pt, bool) {
	best, bc, found := "", Pt{}, false
	for _, n := range comp {
		m := w.Maps[n]
		q := p.Sub(w.Pos[n])
		if q.X < 0 || q.Y < 0 || q.X >= m.W || q.Y >= m.H {
			continue
		}
		if m.Hidden[q.Y*m.W+q.X] && found {
			continue
		}
		if !found || m.walk(q.X, q.Y) {
			best, bc, found = n, q, true
			if m.walk(q.X, q.Y) && !m.Hidden[q.Y*m.W+q.X] {
				return best, bc, true
			}
		}
	}
	return best, bc, found
}

// harmonic fills the unknown cells of a w*h grid (known[i] false) with the
// solution of Laplace's equation held at the known cells, per channel:
// nearest-known seed, then over-relaxed Gauss-Seidel.
func harmonic(w, h int, inside, known []bool, vals [][]float64, iters int) {
	// seed from the nearest known cell (BFS)
	dist := make([]int32, w*h)
	for i := range dist {
		dist[i] = -1
	}
	var q []int
	for i := range known {
		if known[i] {
			dist[i] = 0
			q = append(q, i)
		}
	}
	for len(q) > 0 {
		i := q[0]
		q = q[1:]
		x, y := i%w, i/w
		for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			nx, ny := x+d[0], y+d[1]
			if nx < 0 || ny < 0 || nx >= w || ny >= h {
				continue
			}
			j := ny*w + nx
			if dist[j] >= 0 || !inside[j] {
				continue
			}
			dist[j] = dist[i] + 1
			for c := range vals {
				vals[c][j] = vals[c][i]
			}
			q = append(q, j)
		}
	}
	// SOR over the free cells with the optimal factor for the void's
	// depth, until the largest change is under 1e-3 (at least iters sweeps)
	maxD := int32(1)
	var free []int
	for i := range inside {
		if inside[i] && !known[i] && dist[i] >= 0 {
			free = append(free, i)
			if dist[i] > maxD {
				maxD = dist[i]
			}
		}
	}
	nbrs := make([][4]int32, len(free))
	for f, i := range free {
		x, y := i%w, i/w
		for d, o := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			nbrs[f][d] = -1
			nx, ny := x+o[0], y+o[1]
			if nx < 0 || ny < 0 || nx >= w || ny >= h {
				continue
			}
			if j := ny*w + nx; (inside[j] || known[j]) && dist[j] >= 0 {
				nbrs[f][d] = int32(j)
			}
		}
	}
	n := float64(2*maxD + 2)
	omega := 2 / (1 + math.Sin(math.Pi/n))
	limit := max(iters, int(8*n))
	for it := 0; it < limit; it++ {
		var dmax float64
		for f, i := range free {
			for c := range vals {
				var s float64
				k := 0
				for _, j := range nbrs[f] {
					if j >= 0 {
						s += vals[c][j]
						k++
					}
				}
				if k > 0 {
					d := omega * (s/float64(k) - vals[c][i])
					vals[c][i] += d
					dmax = math.Max(dmax, math.Abs(d))
				}
			}
		}
		if it >= iters && dmax < 1e-3 {
			break
		}
	}
}

// fillVoids adds a fill patch for every connected void of every group to a
// copy of w's placement (maps are added to the returned world only).
func fillVoids(w *World, z map[string]float64, maxGap int) (*World, VoidStats) {
	vs := measureVoids(w, maxGap)
	nw := *w
	nw.Pos = map[string]Pt{}
	nw.Maps = map[string]*MapInfo{}
	nw.Component = map[string]int{}
	nw.Z = map[string]float64{}
	for k, v := range w.Pos {
		nw.Pos[k] = v
	}
	for k, v := range w.Maps {
		nw.Maps[k] = v
	}
	for k, v := range w.Component {
		nw.Component[k] = v
	}
	for k, v := range w.Z {
		nw.Z[k] = v
	}
	nw.Components = make([][]string, len(w.Components))
	for ci, comp := range w.Components {
		nw.Components[ci] = append([]string(nil), comp...)
		if len(comp) < 2 {
			continue
		}
		g, void, _, _ := findVoids(w, comp, maxGap)
		seen := make([]bool, len(void))
		k := 0
		for start := range void {
			if !void[start] || seen[start] {
				continue
			}
			// one connected void (8-way)
			var cells []int
			st := []int{start}
			seen[start] = true
			bb := Rect{math.MaxInt32, math.MaxInt32, math.MinInt32, math.MinInt32}
			for len(st) > 0 {
				i := st[len(st)-1]
				st = st[:len(st)-1]
				cells = append(cells, i)
				x, y := i%g.w, i/g.w
				bb = Rect{min(bb.X0, x), min(bb.Y0, y), max(bb.X1, x), max(bb.Y1, y)}
				for dy := -1; dy <= 1; dy++ {
					for dx := -1; dx <= 1; dx++ {
						nx, ny := x+dx, y+dy
						if nx < 0 || ny < 0 || nx >= g.w || ny >= g.h {
							continue
						}
						j := ny*g.w + nx
						if void[j] && !seen[j] {
							seen[j] = true
							st = append(st, j)
						}
					}
				}
			}
			// patch = void bounding box plus a 1-cell rim of neighbour cells
			bb = Rect{bb.X0 - 1, bb.Y0 - 1, bb.X1 + 1, bb.Y1 + 1}
			pw, ph := bb.X1-bb.X0+1, bb.Y1-bb.Y0+1
			org := Pt{g.r.X0 + bb.X0, g.r.Y0 + bb.Y0}
			name := fmt.Sprintf("void_g%d_%d", ci, k)
			k++
			inside := make([]bool, pw*ph)
			known := make([]bool, pw*ph)
			hv := make([]float64, pw*ph)
			wv := make([]float64, pw*ph)
			for _, i := range cells {
				x, y := i%g.w-bb.X0, i/g.w-bb.Y0
				inside[y*pw+x] = true
			}
			vf := VoidFill{Name: name, Group: ci, Origin: org, W: pw, H: ph, Cells: len(cells)}
			lake := math.Inf(-1)
			nb := map[string]bool{}
			hid := map[int]bool{}
			for y := 0; y < ph; y++ {
				for x := 0; x < pw; x++ {
					i := y*pw + x
					if inside[i] {
						continue
					}
					n, c, ok := coverAt(w, comp, org.Add(Pt{x, y}))
					if !ok {
						continue
					}
					m := w.Maps[n]
					hv[i] = z[n] + float64(m.Height[c.Y*m.W+c.X])
					hid[i] = true
					// only cells touching the void hold the solution
					touch := false
					for _, d := range nbr8 {
						xx, yy := x+d.X, y+d.Y
						if xx >= 0 && yy >= 0 && xx < pw && yy < ph && inside[yy*pw+xx] {
							touch = true
						}
					}
					if touch && m.Lake != nil && m.Water != nil && m.Water[c.Y*m.W+c.X] != 0 {
						lake = math.Max(lake, z[n]+m.Lake.Level) // a lake connector's water runs on
					}
					if touch {
						known[i] = true
						if m.walk(c.X, c.Y) {
							wv[i] = 1
						}
						nb[n] = true
						vf.Edge = append(vf.Edge, voidEdge{org.Add(Pt{x, y}), n, c})
					}
				}
			}
			if len(vf.Edge) == 0 {
				continue
			}
			harmonic(pw, ph, inside, known, [][]float64{hv, wv}, 300)
			nm := &MapInfo{Name: name, Class: "fill", W: pw, H: ph, HasGAT: true, Walk: make([]byte, pw*ph), Height: make([]float32, pw*ph), Hidden: map[int]bool{}}
			vf.HeightLo, vf.HeightHi = math.Inf(1), math.Inf(-1)
			for i := range inside {
				nm.Height[i] = float32(hv[i])
				if !inside[i] {
					nm.Hidden[i] = true
					continue
				}
				vf.HeightLo, vf.HeightHi = math.Min(vf.HeightLo, hv[i]), math.Max(vf.HeightHi, hv[i])
				if wv[i] >= 0.5 {
					nm.Walk[i] = 1
					nm.Walkable++
					vf.Walkable++
				}
			}
			for y := 0; y < ph; y++ {
				for x := 0; x+1 < pw; x++ {
					i := y*pw + x
					if (inside[i] || hid[i]) && (inside[i+1] || hid[i+1]) && (inside[i] || inside[i+1]) {
						vf.MaxSlope = math.Max(vf.MaxSlope, math.Abs(hv[i]-hv[i+1]))
					}
				}
			}
			for y := 0; y+1 < ph; y++ {
				for x := 0; x < pw; x++ {
					i := y*pw + x
					j := i + pw
					if (inside[i] || hid[i]) && (inside[j] || hid[j]) && (inside[i] || inside[j]) {
						vf.MaxSlope = math.Max(vf.MaxSlope, math.Abs(hv[i]-hv[j]))
					}
				}
			}
			if !math.IsInf(lake, -1) {
				// next to a lake the low ground is water at the lake's level
				nm.Water = make([]byte, pw*ph)
				lv := round2(lake)
				vf.WaterLevel = &lv
				for i := range inside {
					if inside[i] && hv[i] < lake-0.2 {
						nm.Water[i] = 1
						vf.Water++
						if nm.Walk[i] != 0 {
							nm.Walk[i] = 0
							nm.Walkable--
							vf.Walkable--
						}
					}
				}
			}
			vf.HeightLo, vf.HeightHi, vf.MaxSlope = round2(vf.HeightLo), round2(vf.HeightHi), round2(vf.MaxSlope)
			for n := range nb {
				vf.Neighbours = append(vf.Neighbours, n)
			}
			sort.Strings(vf.Neighbours)
			fc := vf
			nm.Fill = &fc
			nw.Pos[name] = org
			nw.Maps[name] = nm
			nw.Component[name] = ci
			nw.Z[name] = 0
			nw.Components[ci] = append(nw.Components[ci], name)
			vs.Fills = append(vs.Fills, vf)
			vs.Patches++
		}
	}
	return &nw, vs
}
