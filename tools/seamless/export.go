package main

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Viewer data for the offline 3D pilot (tools/seamless/viewer). index.json
// lists every placed map with its world offset and height offset, numbered
// seam markers and the jump-list groups; maps/<name>.swm is a heightfield:
//
//	"SWM1" u16 w u16 h u16 step, then w*h int16 heights (cells*4, local,
//	add the map z), then w*h bytes (1 = walkable).
//
// Groups (placement components) are laid side by side along +x so they do
// not overlap; world +y is north, heights are in cells.
type viewerIndex struct {
	Version int           `json:"version"`
	Step    int           `json:"step"`
	Maps    []viewerMap   `json:"maps"`
	Seams   []viewerSeam  `json:"seams"`
	Groups  []viewerGroup `json:"groups"`
	// Presets are alternative height views: Raw drops the solved per-map
	// offsets (terrain as stored), Drop lowers named maps on top.
	Presets []viewerPreset `json:"presets,omitempty"`
}

type viewerPreset struct {
	Name string             `json:"name"`
	Raw  bool               `json:"raw"`
	Drop map[string]float64 `json:"drop,omitempty"`
}

type viewerMap struct {
	Name  string  `json:"name"`
	Class string  `json:"class"`
	Group int     `json:"group"`
	X     int     `json:"x"`
	Y     int     `json:"y"`
	Z     float64 `json:"z"`
	W     int     `json:"w"`
	H     int     `json:"h"`
	File  string  `json:"file"`
}

type viewerSeam struct {
	N      int      `json:"n"`
	Kind   string   `json:"kind"` // crossing, plan
	Label  string   `json:"label"`
	Maps   []string `json:"maps"`
	X      float64  `json:"x"`
	Y      float64  `json:"y"`
	Z      float64  `json:"z"`
	Issues []string `json:"issues,omitempty"`
}

type viewerGroup struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	Seams []int  `json:"seams"`
}

func ExportViewer(w *World, res []PlanResult, focus []PlanFocus, dir string, step int) error {
	if step < 1 {
		step = 1
	}
	if err := os.MkdirAll(filepath.Join(dir, "maps"), 0o755); err != nil {
		return err
	}
	// lay groups side by side
	shift := make([]Pt, len(w.Components))
	cursor, baseY := 0, 0
	for i, comp := range w.Components {
		r := Rect{math.MaxInt32, math.MaxInt32, math.MinInt32, math.MinInt32}
		for _, n := range comp {
			p, m := w.Pos[n], w.Maps[n]
			r = Rect{min(r.X0, p.X), min(r.Y0, p.Y), max(r.X1, p.X+m.W), max(r.Y1, p.Y+m.H)}
		}
		if i == 0 {
			shift[0], cursor, baseY = Pt{}, r.X1+600, r.Y0
			continue
		}
		shift[i] = Pt{cursor - r.X0, baseY - r.Y0}
		cursor += r.X1 - r.X0 + 400
	}
	world := func(n string, p Pt) Pt { return p.Add(w.Pos[n]).Add(shift[w.Component[n]]) }
	idx := viewerIndex{Version: 1, Step: step}
	isNew := map[string]bool{}
	idx.Presets = append(idx.Presets, viewerPreset{Name: "solved per-map offsets (runtime)"}, viewerPreset{Name: "raw terrain (no offsets)", Raw: true})
	for _, e := range res {
		if e.NewMap != nil {
			isNew[e.NewMap.Name] = true
		}
		if h := e.Height; h != nil && e.Status == "ok" {
			label := setLabel(h.Maps)
			idx.Presets = append(idx.Presets,
				viewerPreset{Name: fmt.Sprintf("%s lowered by %.0f (to the fields around it)", h.Anchor, h.WorldDrop[h.Anchor]), Drop: map[string]float64{h.Anchor: h.WorldDrop[h.Anchor]}},
				viewerPreset{Name: fmt.Sprintf("%s flattened to its neighbours (per map)", label), Drop: h.WorldDrop},
				viewerPreset{Name: fmt.Sprintf("raw terrain, %s per-map drops", label), Raw: true, Drop: h.PerMap})
		}
	}
	names := sortedKeys(w.Pos)
	for _, n := range names {
		m := w.Maps[n]
		o := world(n, Pt{})
		file := "maps/" + n + ".swm"
		cls := m.Class
		if isNew[n] {
			cls = "new"
		}
		idx.Maps = append(idx.Maps, viewerMap{n, cls, w.Component[n], o.X, o.Y, round2(w.Z[n]), m.W, m.H, file})
		if err := writeSWM(filepath.Join(dir, file), m, step); err != nil {
			return err
		}
	}
	zAt := func(n string, p Pt) float64 { return round2(w.Z[n] + w.Maps[n].hgt(p.X, p.Y)) }
	for _, c := range w.Crossings {
		if _, ok := w.Pos[c.A]; !ok {
			continue
		}
		a, b := world(c.A, c.PortalA), world(c.B, c.PortalB)
		idx.Seams = append(idx.Seams, viewerSeam{Kind: "crossing", Label: c.A + " / " + c.B, Maps: []string{c.A, c.B},
			X: float64(a.X+b.X) / 2, Y: float64(a.Y+b.Y) / 2, Z: zAt(c.A, c.PortalA), Issues: c.Issues})
	}
	for _, e := range res {
		if e.Status != "ok" || len(e.Anchors) == 0 {
			continue
		}
		var sx, sy, sz float64
		k := 0
		for _, n := range e.Maps {
			a, ok := e.Anchors[n]
			if _, placed := w.Pos[n]; !ok || !placed {
				continue
			}
			p := world(n, a)
			sx, sy, sz = sx+float64(p.X), sy+float64(p.Y), sz+zAt(n, a)
			k++
		}
		if k == 0 {
			continue
		}
		idx.Seams = append(idx.Seams, viewerSeam{Kind: "plan", Label: fmt.Sprintf("%s %s %v", e.ID, e.Type, e.Maps), Maps: e.Maps,
			X: sx / float64(k), Y: sy / float64(k), Z: round2(sz / float64(k))})
	}
	sort.SliceStable(idx.Seams, func(i, j int) bool {
		if idx.Seams[i].Kind != idx.Seams[j].Kind {
			return idx.Seams[i].Kind == "plan"
		}
		return idx.Seams[i].Label < idx.Seams[j].Label
	})
	for i := range idx.Seams {
		idx.Seams[i].N = i + 1
	}
	for _, f := range focus {
		in := map[string]bool{}
		for _, n := range f.Maps {
			in[n] = true
		}
		g := viewerGroup{Name: f.Name, Title: f.Title}
		for _, s := range idx.Seams {
			hit := 0
			for _, n := range s.Maps {
				if in[n] {
					hit++
				}
			}
			if hit >= 2 || (hit == 1 && len(s.Maps) == 1) {
				g.Seams = append(g.Seams, s.N)
			}
		}
		idx.Groups = append(idx.Groups, g)
	}
	b, err := json.Marshal(idx)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "index.json"), b, 0o644)
}

func writeSWM(path string, m *MapInfo, step int) error {
	w, h := (m.W+step-1)/step, (m.H+step-1)/step
	buf := make([]byte, 0, 10+w*h*3)
	buf = append(buf, "SWM1"...)
	buf = binary.LittleEndian.AppendUint16(buf, uint16(w))
	buf = binary.LittleEndian.AppendUint16(buf, uint16(h))
	buf = binary.LittleEndian.AppendUint16(buf, uint16(step))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := math.Round(m.hgt(min(x*step, m.W-1), min(y*step, m.H-1)) * 4)
			v = math.Max(-32768, math.Min(32767, v))
			buf = binary.LittleEndian.AppendUint16(buf, uint16(int16(v)))
		}
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var c byte
			for dy := 0; dy < step && c == 0; dy++ {
				for dx := 0; dx < step; dx++ {
					if m.walk(x*step+dx, y*step+dy) {
						c = 1
						break
					}
				}
			}
			buf = append(buf, c)
		}
	}
	return os.WriteFile(path, buf, 0o644)
}

// setLabel names a map set by its common prefix ("yuno" for yuno,
// yuno_fild01..12).
func setLabel(maps []string) string {
	if len(maps) == 0 {
		return ""
	}
	p := maps[0]
	for _, n := range maps[1:] {
		for !strings.HasPrefix(n, p) {
			p = p[:len(p)-1]
		}
	}
	p = strings.TrimRight(p, "_")
	if p == "" {
		return fmt.Sprintf("%d maps", len(maps))
	}
	return strings.ToUpper(p[:1]) + p[1:]
}
