package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Viewer data for the offline 3D pilot (tools/seamless/viewer). index.json
// lists every placed map with its world offset and height offset, numbered
// seam markers and the jump-list groups; maps/<name>.swm is one map, all
// little-endian, fetched one by one so the web viewer can stream:
//
//	"SWM2" u16 w u16 h u16 step u16 flags (1 = raw heights follow)
//	w*h int16 heights (cells*4, local, edge artifacts flattened; add the map z)
//	w*h bytes (bit 0 = walkable, bit 1 = hidden: past a blended seam, the
//	neighbour map draws the one surface there)
//	[flags&1] w*h int16 raw heights (as stored, before edge flattening)
//	f32 water plane height in cells (NaN = no water)
//	u32 n, n*7 f32 model boxes: cx cy (cells) z (cells, up) w d h (cells) rotY (deg)
//	u32 len, JPEG ground albedo (TexPx px per cell, row 0 = north)
//	u32 len, PNG GAT grid overlay (1 px per cell, row 0 = north; see grid.go)
//
// Groups (placement components) are laid side by side along +x so they do
// not overlap; world +y is north, heights are in cells.
type viewerIndex struct {
	Version int           `json:"version"`
	Step    int           `json:"step"`
	TexPx   int           `json:"tex_px"`
	Maps    []viewerMap   `json:"maps"`
	Seams   []viewerSeam  `json:"seams"`
	Groups  []viewerGroup `json:"groups"`
	// Presets are alternative height views: Raw drops the solved per-map
	// offsets (terrain as stored), Drop lowers named maps on top.
	Presets []viewerPreset `json:"presets,omitempty"`
	// Override is the layout override already applied (tile editor input:
	// it exports these plus the moves made in the editor). Drawn is each
	// map's drawn-edge box, local cells [west, south, east, north].
	Override map[string][2]int `json:"override,omitempty"`
	// LayoutSnaps is the share of Override that came from layout_snaps: the plan
	// adds those again on top of layout_override, so an editor export subtracts
	// them (t510u).
	LayoutSnaps map[string][2]int `json:"layout_snaps,omitempty"`
	Drawn       map[string][4]int `json:"drawn,omitempty"`
	// ZOverride is the vertical offsets already applied (height editor
	// input: it exports these plus its own edits); ZSeams are the joins
	// whose floor heights the editor compares live (t508u).
	ZOverride map[string]float64 `json:"z_override,omitempty"`
	// TiltOverride is the planar tilts already added to the cell heights (and so baked into the .swm files):
	// the height editor exports these plus its own tilt edits (t524u).
	TiltOverride map[string]TiltXY `json:"tilt_override,omitempty"`
	ZSeams       []ZSeam           `json:"z_seams,omitempty"`
}

type viewerPreset struct {
	Name string             `json:"name"`
	Raw  bool               `json:"raw"`
	Set  map[string]float64 `json:"set,omitempty"` // replaces the map offset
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
	// Wl is the map's water plane in local height (add Z for the world
	// plane); WList marks the maps on the water-table list (t508u).
	Wl    *float64 `json:"wl,omitempty"`
	WList bool     `json:"wlist,omitempty"`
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
	Walk   string   `json:"walk,omitempty"` // carve_region A* check of this join: ok or blocked
}

type viewerGroup struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	Seams []int  `json:"seams"`
}

// ExportViewer writes the viewer data for w, whose Z is the height baseline
// (mode); sets are other whole offset sets (seam solve, anchored) offered
// as presets.
func ExportViewer(a *Archive, w *World, res []PlanResult, focus []PlanFocus, dir string, step int, sets map[string]map[string]float64, mode string) (*ExportStats, error) {
	st := &ExportStats{}
	return st, exportViewer(a, w, res, focus, dir, step, sets, mode, st)
}

// ExportStats counts what the viewer export baked.
type ExportStats struct {
	Maps, Textured, Water, Models int
	Paint                         PaintStats // tile painting (paint.go)
	Grid                          GridStats
	Valleys                       int // maps with carved valley cells
	// RSW axis check, used [0] vs mirrored [1]: model centres on walkable
	// cells and the mean |model base - ground height|
	ModelOnWalk [2]int
	ModelZFit   [2]float64 // mean |model base - ground| for the two signs
}

func exportViewer(a *Archive, w *World, res []PlanResult, focus []PlanFocus, dir string, step int, sets map[string]map[string]float64, mode string, st *ExportStats) error {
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
	idx := viewerIndex{Version: 2, Step: step, TexPx: TexPx}
	isNew := map[string]bool{}
	extOf := map[string]string{} // connector strips folded into an existing map
	valley := map[string]bool{}  // connector fields made of hills and one channel
	base := "normalized (" + mode + " walkable height = 0)"
	if mode == "solved" {
		base = "solved per-map offsets"
	}
	plan := planDeltas(res)
	idx.Presets = append(idx.Presets, viewerPreset{Name: base}, viewerPreset{Name: base + " + plan deltas", Drop: plan},
		viewerPreset{Name: "raw terrain (no offsets)", Raw: true})
	for _, name := range sortedKeys(sets) {
		v := map[string]float64{}
		for k, z := range sets[name] {
			v[k] = round2(z)
		}
		idx.Presets = append(idx.Presets, viewerPreset{Name: name, Set: v})
	}
	for _, e := range res {
		if e.NewMap != nil {
			isNew[e.NewMap.Name] = true
		}
		for _, n := range e.NewMaps {
			isNew[n.Name] = true
			if n.Extension != nil {
				extOf[n.Name] = n.Extension.Map
			}
			if n.Valley {
				valley[n.Name] = true
			}
		}
		if h := e.Height; h != nil && e.Status == "ok" {
			label := setLabel(h.Maps)
			if h.Match {
				if strings.HasSuffix(label, " maps") {
					label = h.Anchor + " group"
				}
				idx.Presets = append(idx.Presets, viewerPreset{Name: fmt.Sprintf("%s raised (%s %+.0f)", label, h.Anchor, -h.WorldDrop[h.Anchor]), Drop: h.WorldDrop})
				continue
			}
			idx.Presets = append(idx.Presets,
				viewerPreset{Name: fmt.Sprintf("%s lowered by %.0f (to the fields around it)", h.Anchor, h.WorldDrop[h.Anchor]), Drop: map[string]float64{h.Anchor: h.WorldDrop[h.Anchor]}},
				viewerPreset{Name: fmt.Sprintf("%s flattened to its neighbours (per map)", label), Drop: h.WorldDrop},
				viewerPreset{Name: fmt.Sprintf("raw terrain, %s per-map drops", label), Raw: true, Drop: h.PerMap})
		}
	}
	names := sortedKeys(w.Pos)
	tc := &texCache{a: a, imgs: map[string]image.Image{}}
	// pass 1: bake the original ground of every map; pass 2: paint the
	// tiles the plan adds or opens (paint.go); pass 3: write the maps
	terr := map[string]*Terrain{}
	var pt *painter
	if a != nil {
		pt = newPainter(w, tc)
	}
	for _, n := range names {
		m := w.Maps[n]
		var t *Terrain
		if a != nil && m.Fill == nil && !isNew[n] {
			t = BakeTerrain(a, tc, m)
		}
		if t == nil && m.Lake != nil {
			// a lake connector: its water plane and the bridge boxes
			lvl := m.Lake.Level
			t = &Terrain{Water: &lvl, Models: bridgeBoxes(m)}
		}
		if m.Fill != nil {
			t = &Terrain{Water: m.Fill.WaterLevel}
		}
		terr[n] = t
		if pt == nil {
			continue
		}
		switch {
		case t != nil && t.gnd != nil:
			g := t.gnd
			t.gnd = nil
			if g.Width != (m.W+1)/2 || g.Height != (m.H+1)/2 {
				pt.addSource(m, g, nil)
				continue
			}
			want := map[int]bool{}
			for ty := 0; ty < g.Height; ty++ {
				for tx := 0; tx < g.Width; tx++ {
					i := ty*g.Width + tx
					vis, band, carved := false, false, false
					for d := 0; d < 4; d++ {
						x, y := 2*tx+d%2, 2*ty+d/2
						if x >= m.W || y >= m.H {
							continue
						}
						c := y*m.W + x
						vis = vis || !m.Hidden[c]
						band = band || m.WallBand[c]
						if _, ok := m.Carved[c]; ok && m.Walk[c] != 0 {
							carved = true
						}
					}
					if !vis {
						continue
					}
					cell, _ := g.Cell(tx, ty)
					switch {
					case m.Vanilla && !band && !carved:
						// kept as shipped: only the seam strip is repainted
					case band:
						want[i] = true
						pt.stats.WallBand++
					case carved:
						want[i] = true
						pt.stats.Carved++
					case cell.Top < 0 || cell.Top >= len(g.Surfaces):
						want[i] = true
						pt.stats.Untextured++
					default:
						sf := g.Surfaces[cell.Top]
						if sf.TextureID < 0 || sf.TextureID >= len(g.Textures) {
							want[i] = true
							pt.stats.Untextured++
						} else if isBackside(g.Textures[sf.TextureID]) {
							want[i] = true
							pt.stats.Backside++
						} else if img := tc.get(g.Textures[sf.TextureID]); img == nil {
							want[i] = true
							pt.stats.Untextured++
						} else if darkSurface(img, sf) {
							want[i] = true
							pt.stats.Backside++
						}
					}
				}
			}
			pt.addSource(m, g, want)
			pt.addTarget(m, "existing", want, false, "")
		case m.Fill != nil:
			pt.addTarget(m, "fill", nil, false, "")
		case isNew[n]:
			kind := "new"
			switch {
			case extOf[n] != "":
				kind = "extension"
			case m.Lake != nil:
				kind = "lake"
			case valley[n]:
				kind = "valley"
			}
			pt.addTarget(m, kind, nil, valley[n] || m.Lake != nil, extOf[n])
		}
	}
	if pt != nil {
		for _, e := range res {
			if ps, ok := e.Feature.(PaintStyle); ok {
				pt.restrict(ps.Targets, ps.Sources)
			}
		}
		pt.run()
		for _, n := range names {
			tg := pt.tgts[n]
			if tg == nil || len(tg.want) == 0 {
				continue
			}
			m := w.Maps[n]
			t := terr[n]
			if t == nil {
				t = &Terrain{}
				terr[n] = t
			}
			if t.Albedo == nil {
				t.Albedo = image.NewRGBA(image.Rect(0, 0, m.W*TexPx, m.H*TexPx))
				draw.Draw(t.Albedo, t.Albedo.Bounds(), &image.Uniform{color.RGBA{60, 64, 70, 255}}, image.Point{}, draw.Src)
			}
			pt.render(tg, t.Albedo)
		}
		st.Paint = pt.stats
		if err := pt.writeRecords(dir); err != nil {
			return err
		}
	}
	for _, n := range names {
		m := w.Maps[n]
		o := world(n, Pt{})
		file := "maps/" + n + ".swm"
		cls := m.Class
		if isNew[n] {
			cls = "new"
		}
		if valley[n] {
			cls = "valley"
		}
		if p, ok := extOf[n]; ok {
			cls = "ext:" + p
		}
		idx.Maps = append(idx.Maps, viewerMap{Name: n, Class: cls, Group: w.Component[n], X: o.X, Y: o.Y, Z: round2(w.Z[n]), W: m.W, H: m.H, File: file, WList: w.WaterOnly[n]})
		t := terr[n]
		grid, gs := GridOverlay(w, res, n)
		st.Grid.Valley += gs.Valley
		st.Maps++
		st.Grid.Double += gs.Double
		st.Grid.Seam += gs.Seam
		st.Grid.SeamWall += gs.SeamWall
		st.Grid.Edge += gs.Edge
		if t != nil {
			if t.Albedo != nil {
				st.Textured++
			}
			st.Models += len(t.Models)
			st.ModelOnWalk[0] += t.OnWalk[0]
			st.ModelOnWalk[1] += t.OnWalk[1]
			st.ModelZFit[0] += t.ZFit[0]
			st.ModelZFit[1] += t.ZFit[1]
		}
		if t == nil && (len(m.Decor) > 0 || mapWaterPlane(m, nil) != nil) {
			t = &Terrain{}
		}
		if t != nil && t.Water == nil {
			if lv := mapWaterPlane(m, nil); lv != nil {
				v := *lv
				t.Water = &v
			}
		}
		if t != nil && t.Water != nil {
			st.Water++
			wl := round2(*t.Water)
			idx.Maps[len(idx.Maps)-1].Wl = &wl
		}
		if t != nil && (len(m.Smoothed) > 0 || len(m.Hidden) > 0) {
			// models follow the blended ground; the ones past a blended
			// seam belong to the neighbour's surface and are dropped
			kept := t.Models[:0]
			for _, md := range t.Models {
				x, y := int(md[0]), int(md[1])
				if x >= 0 && y >= 0 && x < m.W && y < m.H {
					i := y*m.W + x
					if m.Hidden[i] {
						continue
					}
					if o, ok := m.Smoothed[i]; ok {
						md[2] += m.Height[i] - o
					}
				}
				kept = append(kept, md)
			}
			t.Models = kept
		}
		if len(m.Decor) > 0 {
			t.Models = append(t.Models, decorBoxes(m)...)
			st.Models += len(m.Decor)
		}
		if len(m.Carved) > 0 {
			st.Valleys++
		}
		if err := writeSWM(filepath.Join(dir, file), m, step, t, grid); err != nil {
			return err
		}
		terr[n] = nil // free the albedo once written
	}
	zAt := func(n string, p Pt) float64 { return round2(w.Z[n] + w.Maps[n].hgt(p.X, p.Y)) }
	walked := map[string]string{} // join (maps joined by " - ") -> ok/blocked
	for _, e := range res {
		if e.Region == nil {
			continue
		}
		for _, p := range e.Region.Paths {
			walked[p.Join] = map[bool]string{true: "ok", false: "blocked"}[p.Found]
			if p.Kind != "seam" && len(p.Maps) == 3 {
				cn := p.Maps[1]
				if _, ok := w.Pos[cn]; !ok {
					continue
				}
				m := w.Maps[cn]
				c := world(cn, Pt{m.W / 2, m.H / 2})
				idx.Seams = append(idx.Seams, viewerSeam{Kind: p.Kind, Label: p.Join, Maps: p.Maps, X: float64(c.X), Y: float64(c.Y),
					Z: zAt(cn, Pt{m.W / 2, m.H / 2}), Walk: walked[p.Join]})
			}
		}
	}
	for _, c := range w.Crossings {
		if _, ok := w.Pos[c.A]; !ok {
			continue
		}
		a, b := world(c.A, c.PortalA), world(c.B, c.PortalB)
		wk := walked[c.A+" - "+c.B]
		if wk == "" {
			wk = walked[c.B+" - "+c.A]
		}
		idx.Seams = append(idx.Seams, viewerSeam{Kind: "crossing", Label: c.A + " / " + c.B, Maps: []string{c.A, c.B},
			X: float64(a.X+b.X) / 2, Y: float64(a.Y+b.Y) / 2, Z: zAt(c.A, c.PortalA), Issues: c.Issues, Walk: wk})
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
	// seams of maps restored later (vanilla, t447u) go last so the numbers
	// of the other seams stay as they were
	late := func(s viewerSeam) bool {
		for _, n := range s.Maps {
			if m := w.Maps[n]; m != nil && m.Vanilla {
				return true
			}
		}
		return false
	}
	sort.SliceStable(idx.Seams, func(i, j int) bool {
		if li, lj := late(idx.Seams[i]), late(idx.Seams[j]); li != lj {
			return lj
		}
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
	if st.Models > 0 {
		st.ModelZFit[0] /= float64(st.Models)
		st.ModelZFit[1] /= float64(st.Models)
	}
	if len(w.Override) > 0 {
		idx.Override = map[string][2]int{}
		for n, d := range w.Override {
			idx.Override[n] = [2]int{d.X, d.Y}
		}
	}
	if len(w.Snaps) > 0 {
		idx.LayoutSnaps = map[string][2]int{}
		for n, d := range w.Snaps {
			if _, applied := w.Override[n]; applied {
				idx.LayoutSnaps[n] = [2]int{d.X, d.Y}
			}
		}
	}
	if len(w.ZOverride) > 0 {
		idx.ZOverride = map[string]float64{}
		for n, d := range w.ZOverride {
			idx.ZOverride[n] = d
		}
	}
	if len(w.TiltOverride) > 0 {
		idx.TiltOverride = map[string]TiltXY{}
		for n, t := range w.TiltOverride {
			idx.TiltOverride[n] = t
		}
	}
	gen := map[string]string{}
	for _, vm := range idx.Maps {
		if strings.HasPrefix(vm.Class, "ext:") {
			gen[vm.Name] = strings.TrimPrefix(vm.Class, "ext:")
		} else if vm.Class == "new" || vm.Class == "valley" || vm.Class == "fill" || vm.Class == "lake" || isNew[vm.Name] {
			gen[vm.Name] = ""
		}
	}
	idx.ZSeams = zSeams(w, gen)
	idx.Drawn = map[string][4]int{}
	for n, d := range w.Drawn {
		if _, ok := w.Pos[n]; ok && d.East >= d.West && d.North >= d.South {
			idx.Drawn[n] = [4]int{d.West, d.South, d.East, d.North}
		}
	}
	b, err := json.Marshal(idx)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "index.json"), b, 0o644)
}

// mapWaterPlane is the water height stored in the SWM, in the same local
// frame as the map's heights. The viewer adds the map z, so the plane
// moves with the terrain when a map is offset. Source maps that had
// visible water keep that plane even if later height edits lift every
// cell above it. Leftover GND/RSW levels on dry maps stay omitted, and so do
// generated strips (they have no source water).
func mapWaterPlane(m *MapInfo, t *Terrain) *float64 {
	if t != nil && t.Water != nil {
		return t.Water
	}
	if m == nil {
		return nil
	}
	if m.PondLevel != nil {
		return m.PondLevel
	}
	if m.Lake != nil {
		lvl := m.Lake.Level
		return &lvl
	}
	if m.Fill != nil && m.Fill.WaterLevel != nil {
		return m.Fill.WaterLevel
	}
	// only what the source map showed at load: re-testing the edited
	// terrain would add planes to dry towns whose leftover GND/RSW level
	// has a few cells under it (geffen, yuno) and to generated strips
	if m.WaterLevel != nil && m.HadWater {
		return m.WaterLevel
	}
	return nil
}

func writeSWM(path string, m *MapInfo, step int, t *Terrain, grid *image.NRGBA) error {
	w, h := (m.W+step-1)/step, (m.H+step-1)/step
	buf := make([]byte, 0, 32+w*h*5)
	buf = append(buf, "SWM2"...)
	var flags uint16
	if len(m.Flattened) > 0 {
		flags |= 1
	}
	for _, v := range []uint16{uint16(w), uint16(h), uint16(step), flags} {
		buf = binary.LittleEndian.AppendUint16(buf, v)
	}
	heights := func(at func(x, y int) float64) {
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				v := math.Round(at(min(x*step, m.W-1), min(y*step, m.H-1)) * 4)
				v = math.Max(-32768, math.Min(32767, v))
				buf = binary.LittleEndian.AppendUint16(buf, uint16(int16(v)))
			}
		}
	}
	heights(m.hgt)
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
			sx, sy := min(x*step, m.W-1), min(y*step, m.H-1)
			if m.Hidden[sy*m.W+sx] {
				c |= 2 // past a blended seam: the neighbour draws this cell
			}
			buf = append(buf, c)
		}
	}
	if flags&1 != 0 {
		heights(func(x, y int) float64 {
			if v, ok := m.Flattened[y*m.W+x]; ok {
				return float64(v)
			}
			return m.hgt(x, y)
		})
	}
	water := float32(math.NaN())
	if lv := mapWaterPlane(m, t); lv != nil {
		water = float32(*lv)
	}
	buf = binary.LittleEndian.AppendUint32(buf, math.Float32bits(water))
	var models [][7]float32
	var jpg []byte
	if t != nil {
		models = t.Models
		if t.Albedo != nil {
			jpg = encodeJPEG(t.Albedo)
		}
	}
	buf = binary.LittleEndian.AppendUint32(buf, uint32(len(models)))
	for _, md := range models {
		for _, f := range md {
			buf = binary.LittleEndian.AppendUint32(buf, math.Float32bits(f))
		}
	}
	buf = binary.LittleEndian.AppendUint32(buf, uint32(len(jpg)))
	buf = append(buf, jpg...)
	var pb bytes.Buffer
	if grid != nil {
		if err := png.Encode(&pb, grid); err != nil {
			return err
		}
	}
	buf = binary.LittleEndian.AppendUint32(buf, uint32(pb.Len()))
	buf = append(buf, pb.Bytes()...)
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
	if len(p) < 3 {
		return fmt.Sprintf("%d maps", len(maps))
	}
	return strings.ToUpper(p[:1]) + p[1:]
}
