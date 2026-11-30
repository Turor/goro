package main

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/kivutar/goro/res"
	"golang.org/x/text/encoding/korean"
)

// remove_walls: city walls standing in a field (Geffen's ring in
// gef_fild00/04/07) are taken out. Every RSW model whose name matches one
// of the patterns is dropped from the map (viewer export and the client
// edit list), the blocked cells under and between the wall segments (a
// disc of radius cells around each one) become walkable, and the wall
// terrace there is relaxed into a ramp between the ground on both sides.

// WallResult is one map of a remove_walls entry.
type WallResult struct {
	Map     string         `json:"map"`
	Models  int            `json:"models_removed"`
	Names   map[string]int `json:"names"`
	Opened  int            `json:"cells_opened"`  // blocked cells made walkable
	Relaxed int            `json:"cells_relaxed"` // cells whose height moved
	Before  float64        `json:"max_step_before"`
	After   float64        `json:"max_step_after"` // steepest cell-to-cell step inside the wall band
	List    []RemovedModel `json:"removed"`
}

// RemovedModel is one RSW model to delete in the client.
type RemovedModel struct {
	Index int     `json:"rsw_index"`
	Name  string  `json:"name"`
	X     float32 `json:"x"` // GAT cells, north-up
	Y     float32 `json:"y"`
	Rot   float32 `json:"rot_y"`
}

func decodeName(s string) string {
	if d, err := korean.EUCKR.NewDecoder().String(s); err == nil {
		return d
	}
	return s
}

// removeWalls applies a remove_walls entry to the loaded maps.
func removeWalls(a *Archive, maps map[string]*MapInfo, e PlanEntry) PlanResult {
	r := PlanResult{ID: e.ID, Type: e.Type, Request: e.Request, Maps: e.Maps, Status: "ok"}
	rad := e.Radius
	if rad <= 0 {
		rad = 6
	}
	band := e.EdgeBand
	if band <= 0 {
		band = 32
	}
	var notes []string
	all := append([]string{}, e.Maps...)
	var extra []string
	for n := range e.Edges {
		if !containsStr(e.Maps, n) {
			extra = append(extra, n)
		}
	}
	sort.Strings(extra)
	all = append(all, extra...)
	for _, n := range all {
		m := maps[n]
		if m == nil || a == nil {
			notes = append(notes, n+" not loaded")
			continue
		}
		raw, err := a.Read("data/" + n + ".rsw")
		if err != nil {
			notes = append(notes, n+" has no rsw")
			continue
		}
		rsw, err := res.ParseRSW(raw)
		if err != nil {
			notes = append(notes, n+": "+err.Error())
			continue
		}
		wr := WallResult{Map: n, Names: map[string]int{}}
		var pts [][2]float64
		for i, md := range rsw.Models {
			name := decodeName(md.Filename)
			hit := false
			for _, p := range e.Models {
				if strings.Contains(name, p) {
					hit = true
				}
			}
			if !hit {
				continue
			}
			x, y := md.Position.X+float32(m.W)/2, md.Position.Z+float32(m.H)/2
			if sides, ok := e.Edges[n]; ok && !nearSide(sides, float64(x), float64(y), m.W, m.H, edgeDepth(sides, band)) {
				continue
			}
			wr.List = append(wr.List, RemovedModel{i, name, x, y, md.Rotation.Y})
			wr.Names[name]++
			if m.RemovedModels == nil {
				m.RemovedModels = map[int]bool{}
			}
			m.RemovedModels[i] = true
			pts = append(pts, [2]float64{float64(x), float64(y)})
		}
		wr.Models = len(wr.List)
		if wr.Models == 0 {
			notes = append(notes, n+": no model matched")
			r.Walls = append(r.Walls, wr)
			continue
		}
		openWallBand(m, pts, rad, e.Edges[n], edgeDepth(e.Edges[n], band), &wr)
		r.Walls = append(r.Walls, wr)
	}
	tot := 0
	for _, w := range r.Walls {
		tot += w.Models
	}
	if tot == 0 {
		r.Status = "unresolved"
	}
	r.Detail = fmt.Sprintf("%d wall models removed", tot)
	for _, w := range r.Walls {
		r.Detail += fmt.Sprintf("; %s: %d models, %d cells opened, step %.1f -> %.1f", w.Map, w.Models, w.Opened, w.Before, w.After)
	}
	if len(notes) > 0 {
		r.Detail += " (" + strings.Join(notes, "; ") + ")"
	}
	return r
}

// openWallBand opens the blocked cells within rad of the wall points and
// relaxes the heights over that band (plus a 3-cell margin), holding the
// ground outside fixed.
//
// On an edges map (sides set) the wall stands on a terrace that runs out to
// the map edge, so the band also reaches from each wall point to the near
// side(s) within depth cells.
func openWallBand(m *MapInfo, pts [][2]float64, rad int, sides string, depth int, wr *WallResult) {
	band := make([]bool, m.W*m.H)
	margin := make([]bool, m.W*m.H)
	mark := func(x, y int, inBand bool) {
		if x < 0 || y < 0 || x >= m.W || y >= m.H {
			return
		}
		if inBand {
			band[y*m.W+x] = true
		}
		margin[y*m.W+x] = true
	}
	for _, p := range pts {
		cx, cy := int(math.Round(p[0])), int(math.Round(p[1]))
		R := rad + 3
		for dy := -R; dy <= R; dy++ {
			for dx := -R; dx <= R; dx++ {
				d2 := dx*dx + dy*dy
				if d2 <= R*R {
					mark(cx+dx, cy+dy, d2 <= rad*rad)
				}
			}
		}
		if i := strings.Index(sides, "/"); i >= 0 {
			sides = sides[:i]
		}
		for _, f := range strings.Fields(sides) {
			if !nearSide(f, p[0], p[1], m.W, m.H, depth) {
				continue
			}
			x0, x1, y0, y1 := cx-R, cx+R, cy-R, cy+R
			switch f {
			case "e":
				x1 = m.W - 1
			case "w":
				x0 = 0
			case "n":
				y1 = m.H - 1
			case "s":
				y0 = 0
			}
			for y := y0; y <= y1; y++ {
				for x := x0; x <= x1; x++ {
					in := true
					if f == "e" || f == "w" {
						in = y >= cy-rad && y <= cy+rad
					} else {
						in = x >= cx-rad && x <= cx+rad
					}
					mark(x, y, in)
				}
			}
		}
	}
	step := func() float64 {
		mx := 0.0
		for y := 0; y < m.H; y++ {
			for x := 0; x < m.W; x++ {
				i := y*m.W + x
				if !band[i] {
					continue
				}
				for _, d := range [][2]int{{1, 0}, {0, 1}} {
					j := (y+d[1])*m.W + x + d[0]
					if x+d[0] < m.W && y+d[1] < m.H && band[j] {
						mx = math.Max(mx, math.Abs(float64(m.Height[i]-m.Height[j])))
					}
				}
			}
		}
		return round2(mx)
	}
	if m.WallBand == nil {
		m.WallBand = map[int]bool{}
	}
	for i, b := range margin {
		if b {
			m.WallBand[i] = true
		}
	}
	wr.Before = step()
	for i, b := range band {
		if b && m.Walk[i] == 0 && (m.Water == nil || m.Water[i] == 0) {
			if m.Carved == nil {
				m.Carved = map[int]float32{}
			}
			if _, ok := m.Carved[i]; !ok {
				m.Carved[i] = m.Height[i]
			}
			m.Walk[i] = 1
			wr.Opened++
		}
	}
	orig := append([]float32(nil), m.Height...)
	h := append([]float32(nil), m.Height...)
	nx := make([]float32, len(h))
	for it := 0; it < 400; it++ {
		copy(nx, h)
		for y := 0; y < m.H; y++ {
			for x := 0; x < m.W; x++ {
				i := y*m.W + x
				if !margin[i] {
					continue
				}
				var sum float32
				k := 0
				for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
					if xx, yy := x+d[0], y+d[1]; xx >= 0 && yy >= 0 && xx < m.W && yy < m.H {
						sum += h[yy*m.W+xx]
						k++
					}
				}
				avg := sum / float32(k)
				a := float32(0.9)
				if !band[i] {
					a = 0.35 // margin: blend into the fixed ground
				}
				nx[i] = h[i] + a*(avg-h[i])
			}
		}
		h, nx = nx, h
	}
	for i := range h {
		if math.Abs(float64(h[i]-orig[i])) < 1e-4 {
			continue
		}
		if m.Smoothed == nil {
			m.Smoothed = map[int]float32{}
		}
		if _, ok := m.Smoothed[i]; !ok {
			m.Smoothed[i] = orig[i]
		}
		m.Height[i] = h[i]
		wr.Relaxed++
	}
	wr.After = step()
	sort.Slice(wr.List, func(i, j int) bool { return wr.List[i].Index < wr.List[j].Index })
}

// edgeDepth reads an edges value's depth ("e w n/40"), else def.
func edgeDepth(sides string, def int) int {
	if i := strings.Index(sides, "/"); i >= 0 {
		var d int
		if _, err := fmt.Sscanf(sides[i+1:], "%d", &d); err == nil && d > 0 {
			return d
		}
	}
	return def
}

// nearSide reports whether (x, y) lies within band cells of one of the
// listed sides ("e w n s"; north is +y).
func nearSide(sides string, x, y float64, w, h, band int) bool {
	b := float64(band)
	if i := strings.Index(sides, "/"); i >= 0 {
		sides = sides[:i]
	}
	for _, f := range strings.Fields(sides) {
		switch f {
		case "e":
			if x >= float64(w)-b {
				return true
			}
		case "w":
			if x < b {
				return true
			}
		case "n":
			if y >= float64(h)-b {
				return true
			}
		case "s":
			if y < b {
				return true
			}
		}
	}
	return false
}
