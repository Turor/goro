package main

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/kivutar/goro/res"
)

// Archive is a first-wins stack of GRFs (DATA.INI order) plus an optional
// loose directory that is checked first.
type Archive struct {
	loose string
	grfs  []*res.GRF
}

func OpenArchive(dataDir, loose string) (*Archive, error) {
	order, err := readDataINI(filepath.Join(dataDir, "DATA.INI"))
	if err != nil {
		return nil, fmt.Errorf("DATA.INI: %w", err)
	}
	a := &Archive{loose: loose}
	for _, name := range order {
		g, err := res.OpenGRF(filepath.Join(dataDir, name))
		if err != nil {
			continue
		}
		a.grfs = append(a.grfs, g)
	}
	if len(a.grfs) == 0 {
		return nil, fmt.Errorf("no GRF opened from %s", dataDir)
	}
	return a, nil
}

func (a *Archive) Has(name string) bool {
	if a.loose != "" {
		if _, err := os.Stat(filepath.Join(a.loose, name)); err == nil {
			return true
		}
	}
	for _, g := range a.grfs {
		if g.Has(name) {
			return true
		}
	}
	return false
}

func (a *Archive) Read(name string) ([]byte, error) {
	if a.loose != "" {
		if b, err := os.ReadFile(filepath.Join(a.loose, name)); err == nil {
			return b, nil
		}
	}
	for _, g := range a.grfs {
		if g.Has(name) {
			return g.ReadFile(name)
		}
	}
	return nil, os.ErrNotExist
}

func (a *Archive) Close() {
	for _, g := range a.grfs {
		g.Close()
	}
}

// Rect is an inclusive cell rectangle.
type Rect struct{ X0, Y0, X1, Y1 int }

func (r Rect) Empty() bool { return r.X1 < r.X0 || r.Y1 < r.Y0 }
func (r Rect) Add(dx, dy int) Rect {
	return Rect{r.X0 + dx, r.Y0 + dy, r.X1 + dx, r.Y1 + dy}
}
func (r Rect) Intersect(o Rect) Rect {
	return Rect{max(r.X0, o.X0), max(r.Y0, o.Y0), min(r.X1, o.X1), min(r.Y1, o.Y1)}
}

// MapInfo is one map's classification and (for overworld maps) its cells.
type MapInfo struct {
	Name     string    `json:"name"`
	Class    string    `json:"class"` // town, field, dungeon, interior, instance, other
	W        int       `json:"w"`
	H        int       `json:"h"`
	HasGAT   bool      `json:"has_gat"`
	HasRSW   bool      `json:"has_rsw"`
	HasGND   bool      `json:"has_gnd"`
	InList   bool      `json:"in_map_list"`
	Mobs     int       `json:"mobs"`
	Walkable int       `json:"walkable_cells"`
	BBox     Rect      `json:"walk_bbox"`
	Walk     []byte    `json:"-"` // 1 = walkable
	Height   []float32 `json:"-"` // mean of the 4 corner heights (up is positive)
	Models   int       `json:"rsw_models"`
	Water    []byte    `json:"-"` // 1 = GAT water cell
	// Flattened holds the stored height of every cell FlattenEdges moved
	// (index -> original), so raw views can restore them.
	Flattened map[int]float32 `json:"-"`
	// RimDips holds the stored height of every rim cell FillRimDips raised
	// (index -> original). Drawn-edge detection reads the original, so the
	// fix does not move any map in the layout.
	RimDips map[int]float32 `json:"-"`
	// FullDrawn makes the whole map count as authored terrain (drawn-edge
	// connector fields: their flat flanks are the valley's own ground)
	FullDrawn bool `json:"-"`
	// Carved holds the stored height of every blocked cell a valley made
	// walkable (index -> original height).
	Carved map[int]float32 `json:"-"`
	// Smoothed holds the stored height of every cell a seam blend moved
	// (index -> original); Hidden marks cells past a blended seam that the
	// neighbour owns (the viewer draws one surface there).
	Smoothed map[int]float32 `json:"-"`
	Hidden   map[int]bool    `json:"-"`
	// WalkOrig holds the GAT walk byte of hidden cells that took the
	// owner's walkability (index -> original)
	WalkOrig map[int]byte `json:"-"`
	// WallBand marks the cells a remove_walls entry opened or relaxed (the
	// viewer paints them with the ground around them)
	WallBand map[int]bool `json:"-"`
	// RemovedModels are RSW model indexes a remove_walls entry deleted
	RemovedModels map[int]bool `json:"-"`
	// Lake is set on a connector turned into a lake with a bridge
	Lake *LakeResult `json:"-"`
	// Fill is set on a void fill patch (class "fill")
	Fill *VoidFill `json:"-"`
	// Road marks cells a road (carve_region path or connector road) runs
	// over; the painter gives their tiles the road class
	Road map[int]bool `json:"-"`
	// Vanilla maps stay as shipped outside their seam strips: no edge
	// flatten and no repaint of original tiles (plan option vanilla)
	Vanilla bool `json:"-"`
	// NoCarve marks cells no carve may open (walls, pond, tree trunks)
	NoCarve map[int]bool `json:"-"`
	// Decor lists models the plan adds (houses, trees, walls, bridges):
	// the client edit list and the viewer's boxes
	Decor []Decor `json:"-"`
	// PondLevel is the local water level of a designed field's pond
	PondLevel *float64 `json:"-"`
	// WaterLevel is the map's water plane (GND, else RSW; cells, up
	// positive) and WaterType its texture set, when the map has one
	WaterLevel *float64 `json:"-"`
	WaterType  int      `json:"-"`
	// HadWater is set at load when the source map actually shows water
	// (20+ GAT water cells or cells under the plane; a plane that only sits
	// near the ground does not count). Height edits
	// must not drop that plane; the viewer adds the map z so it moves
	// with the terrain.
	HadWater bool `json:"-"`
	// Projected marks an extension strip made by projecting its parent's edge terrain (t506u)
	Projected bool `json:"-"`
}

func (m *MapInfo) walk(x, y int) bool {
	return x >= 0 && y >= 0 && x < m.W && y < m.H && m.Walk[y*m.W+x] != 0
}

func (m *MapInfo) height(x, y int) float32 {
	if x < 0 || y < 0 || x >= m.W || y >= m.H {
		return 0
	}
	return m.Height[y*m.W+x]
}

var (
	reField    = regexp.MustCompile(`(fild\d*|^mjolnir_\d+$|^izlu2dun$|^pay_arche$|^prt_monk$|^nameless_i$|^xmas_fild\d+$)`)
	reInstance = regexp.MustCompile(`(^\d@|@)`)
	reVariant  = regexp.MustCompile(`fild\d+[a-z]$`) // prt_fild08a..d: per-player copies of a field
	reInterior = regexp.MustCompile(`(_in\d*$|_in_\d+|^in_|_cas\d+|castle|church|_ship|_room|house|_inn|^que_|^job_|^job\d|arena|^gld|^guild_|_alde$|^gef_tower$|_jail|^sec_|^turbo_|^force_|^pvp_|^bat_|^evt_|^poring_|^ordeal|_bath|^tha_scene|^gm_)`)
	reDungeon  = regexp.MustCompile(`(dun\d*|pryd|tower|sewb|maze|cave|tem\d*$|_san\d|sanctu|abyss|^gl_|^glast|^ice_|juperos_|^kh_|thor_v|^lhz_dun|^odin|^anthell|^orcsdun|^treasure|^c_tower|^alde_alch|^ein_dun|^mag_dun|^ra_san|^abbey|^nyd_|^dic_dun|^ecl_tdun|^mosk_dun|^moc_pryd|^iz_dun|^beach_dun|^man_|^spl_|^ama_dun|^gon_dun|^lou_dun|^ayo_dun|^tur_dun|^xmas_dun|^dew_dun|^mal_dun|^bra_dun|^jupe_)`)
)

// classify decides whether a map is part of the seamless overworld.
func classify(name string, town bool, overrides map[string]string) string {
	if c, ok := overrides[name]; ok {
		return c
	}
	switch {
	case reInstance.MatchString(name):
		return "instance"
	case reVariant.MatchString(name):
		return "variant"
	case town && !reInterior.MatchString(name):
		return "town"
	case reField.MatchString(name) && !reInterior.MatchString(name):
		return "field"
	case reInterior.MatchString(name):
		return "interior"
	case reDungeon.MatchString(name):
		return "dungeon"
	}
	return "other"
}

func isOverworld(class string) bool { return class == "town" || class == "field" }

//go:embed classes_default.txt
var defaultClasses string

// loadOverrides returns the built-in class overrides plus "map class" lines
// from path (# comments allowed); the file wins.
func loadOverrides(path string) (map[string]string, error) {
	out := map[string]string{}
	parseOverrides(defaultClasses, out)
	if path == "" {
		return out, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	parseOverrides(string(raw), out)
	return out, nil
}

func parseOverrides(raw string, out map[string]string) {
	for _, l := range strings.Split(raw, "\n") {
		if i := strings.IndexByte(l, '#'); i >= 0 {
			l = l[:i]
		}
		f := strings.Fields(l)
		if len(f) >= 2 {
			out[f[0]] = f[1]
		}
	}
}

// LoadMaps classifies every map that appears in a warp or the map list and
// loads GAT cells for the overworld ones.
func LoadMaps(a *Archive, h *HercData, overrides map[string]string) (map[string]*MapInfo, error) {
	names := map[string]bool{}
	for _, w := range h.Warps {
		names[w.Src] = true
		names[w.Dst] = true
	}
	for m := range h.Maps {
		names[m] = true
	}
	out := map[string]*MapInfo{}
	keys := sortedKeys(names)
	sort.Strings(keys)
	for _, n := range keys {
		mi := &MapInfo{Name: n, InList: h.Maps[n], Mobs: h.MobsOn[n]}
		mi.Class = classify(n, h.Towns[n], overrides)
		gatName := "data/" + n + ".gat"
		mi.HasGAT = a.Has(gatName)
		mi.HasRSW = a.Has("data/" + n + ".rsw")
		mi.HasGND = a.Has("data/" + n + ".gnd")
		if isOverworld(mi.Class) && mi.HasGAT {
			if err := loadCells(a, mi); err != nil {
				return nil, fmt.Errorf("%s: %w", n, err)
			}
		}
		out[n] = mi
	}
	return out, nil
}

func loadCells(a *Archive, mi *MapInfo) error {
	raw, err := a.Read("data/" + mi.Name + ".gat")
	if err != nil {
		return err
	}
	gat, err := res.ParseGAT(raw)
	if err != nil {
		return err
	}
	mi.W, mi.H = gat.Width, gat.Height
	mi.Walk = make([]byte, mi.W*mi.H)
	mi.Height = make([]float32, mi.W*mi.H)
	mi.Water = make([]byte, mi.W*mi.H)
	mi.BBox = Rect{mi.W, mi.H, -1, -1}
	for i, c := range gat.Cells {
		if c.Type&res.GATTypeWater != 0 {
			mi.Water[i] = 1
		}
		mi.Height[i] = (c.Heights[0] + c.Heights[1] + c.Heights[2] + c.Heights[3]) / 4
		if c.Type&res.GATTypeWalkable != 0 {
			mi.Walk[i] = 1
			mi.Walkable++
			x, y := i%mi.W, i/mi.W
			mi.BBox.X0 = min(mi.BBox.X0, x)
			mi.BBox.Y0 = min(mi.BBox.Y0, y)
			mi.BBox.X1 = max(mi.BBox.X1, x)
			mi.BBox.Y1 = max(mi.BBox.Y1, y)
		}
	}
	if raw, err := a.Read("data/" + mi.Name + ".gnd"); err == nil {
		if g, err := res.ParseGND(raw); err == nil && g.Water.Present {
			lvl := float64(g.Water.Level)
			mi.WaterLevel, mi.WaterType = &lvl, int(g.Water.Type)
		}
	}
	if raw, err := a.Read("data/" + mi.Name + ".rsw"); err == nil {
		if rsw, err := res.ParseRSW(raw); err == nil {
			mi.Models = len(rsw.Models)
			if mi.WaterLevel == nil {
				lvl := float64(rsw.Water.Level)
				mi.WaterLevel, mi.WaterType = &lvl, int(rsw.Water.Type)
			}
		}
	}
	mi.HadWater = hasSourceWater(mi)
	return nil
}

// hasSourceWater is true when the source map itself shows water: at least 20
// cells that GAT marks as water or that lie under the water level. Unlike
// hasVisibleWater it does not count a level that merely sits near the ground
// (phantom planes of dry towns), which would add planes to maps that never
// had any.
func hasSourceWater(m *MapInfo) bool {
	if m == nil {
		return false
	}
	wet := 0
	for i, h := range m.Height {
		if m.Water != nil && i < len(m.Water) && m.Water[i] != 0 {
			wet++
		} else if m.WaterLevel != nil && float64(h) < *m.WaterLevel-0.2 {
			wet++
		}
		if wet >= 20 {
			return true
		}
	}
	return false
}
