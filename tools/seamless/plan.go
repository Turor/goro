package main

import (
	"fmt"
	"math"
	"os"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// PlanFile is the machine-readable edit plan (plan.yaml): the connections
// and map edits the designer asked for. The plan command resolves every
// entry against the scanned maps (offsets, closest walkable cells, tile
// regions, estimated edit size) and re-solves the layout with the links.
type PlanFile struct {
	Version int `yaml:"version"`
	Width   int `yaml:"width"` // default corridor width in cells
	Band    int `yaml:"band"`  // default search depth from the facing edge
	// FillVoids fills every black void between placed zones (holes in a
	// group, and gaps up to VoidGap cells between joined maps) with
	// interpolated terrain; VoidGap defaults to 64.
	FillVoids bool `yaml:"fill_voids"`
	VoidGap   int  `yaml:"void_gap"`
	// MatchCliffs joins the cliffs on both sides of every crossing (t427u).
	MatchCliffs bool `yaml:"match_cliffs"`
	// WidenCrossings opens every crossing to max(6, min floor gap) (t448u).
	WidenCrossings bool `yaml:"widen_crossings"`
	// SeamCut cuts every seam along the rows where the two maps' water,
	// cliffs and heights correspond instead of the straight line (t450u);
	// SeamCutSkip lists "a/b" pairs kept straight (per-seam fallback).
	SeamCut     bool     `yaml:"seam_cut"`
	SeamCutSkip []string `yaml:"seam_cut_skip"`
	// WaterAlign moves whole maps up or down so maps sharing a body of
	// water show it at one level (t465u)
	WaterAlign bool `yaml:"water_align"`
	// ValleyCliffs runs flanking entrance walls through every generated
	// corridor to the far side (t469u, t470u)
	ValleyCliffs bool `yaml:"valley_cliffs"`
	// Tiling is "portal" (default) or "drawn_edge" (t473u).
	Tiling string `yaml:"tiling,omitempty"`
	// Vanilla lists maps kept as shipped outside their seam strips (t447u).
	Vanilla []string `yaml:"vanilla"`
	// Sculpt lists hand-sculpt overrides (sculpt.go, relative to this
	// file), applied in order after the seam sync (t471u).
	Sculpt []string `yaml:"sculpt"`
	// LayoutOverride is a yaml of whole-map world translations (cells)
	// applied after the layout solve, relative to this file (t493u; the
	// viewer's tile editor exports this format).
	LayoutOverride string `yaml:"layout_override,omitempty"`
	// ZOverride is a yaml of whole-map vertical offsets (z_offsets, cells,
	// relative to this file) added to the solved height offsets (t508u; the
	// viewer's height editor exports this format). Cumulative: applying it
	// twice, or naming the layout override file too, does not stack.
	ZOverride string `yaml:"z_override,omitempty"`
	// WaterAlignOnly limits water-table alignment to these maps (t493u);
	// every other map is offset to meet its neighbours at the entrances
	// (EntranceAlign).
	WaterAlignOnly []string `yaml:"water_align_only,omitempty"`
	EntranceAlign  bool     `yaml:"entrance_align,omitempty"`
	// Rules is a rule checklist (rules-*.yaml, relative to this file)
	// evaluated on the finished world; PASS/FAIL per rule in the report.
	Rules string `yaml:"rules,omitempty"`
	// ExtendGaps names drawn gaps that must be filled by growing parent
	// (an ext:parent strip over the whole gap), not by a transition zone
	// or a split extension (t493u)
	ExtendGaps []ExtendGap `yaml:"extend_gaps,omitempty"`
	// NoExtensions drops every ext:parent strip after the layout solve and
	// leaves the drawn gaps unfilled (t500u: the tile layout is authoritative
	// and extensions are chosen afterwards, one gap at a time). The layout
	// is solved with the strips present so the override offsets stay valid.
	NoExtensions bool `yaml:"no_extensions,omitempty"`
	// PortalOnly lists maps that leave the seamless tiling after the layout
	// solve (their classic portals stay), and RemoveMaps lists generated maps
	// the plan no longer creates (t501u). Both are removed after the solve so
	// the override offsets, measured from the full solved layout, stay valid.
	PortalOnly []string `yaml:"portal_only,omitempty"`
	// PortalPairs lists pairs of maps that keep their classic warps while both maps stay in the tiling
	// (t525u). Unlike portal_only they take no map out: the layout is solved as before and the maps stay where
	// it put them, but the pair's warps are kept portals (no crossing, seam join, extension or strip between them).
	PortalPairs []PortalPair `yaml:"portal_pairs,omitempty"`
	RemoveMaps  []string     `yaml:"remove_maps,omitempty"`
	// Islands lists groups of maps kept in the world as a small detached
	// tile set (t503u: moc_fild19 + moc_ruins). The first map keeps its
	// layout position; the others are placed flush against it by the
	// drawn-edge pair offset and the layout override on them is ignored.
	// No generated connector or held link ties an island to the rest.
	Islands [][]string `yaml:"islands,omitempty"`
	// LayoutSnaps is a second layout override (same format, relative to this
	// file) added on top of LayoutOverride: small whole-map snaps that close
	// slivers between neighbours (t505u). The tile editor shows the sum.
	LayoutSnaps string `yaml:"layout_snaps,omitempty"`
	// FillGaps lists the drawn gaps filled even under NoExtensions (t505u):
	// Parent grows over the whole gap, or the algorithm picks the side when
	// Parent is empty. No other gap gets an extension or a transition zone.
	FillGaps []FillGap   `yaml:"fill_gaps,omitempty"`
	Entries  []PlanEntry `yaml:"entries"`
	Focus    []PlanFocus `yaml:"focus"`
}

// PortalPair is one pair whose warps stay classic portals (t525u).
type PortalPair struct {
	Maps [2]string `yaml:"maps"`
	Why  string    `yaml:"why,omitempty"`
}

// portalPairKeys is the pair rules as a lookup.
func (p *PlanFile) portalPairKeys() map[[2]string]bool {
	out := map[[2]string]bool{}
	for _, q := range p.PortalPairs {
		if q.Maps[0] != "" && q.Maps[1] != "" && q.Maps[0] != q.Maps[1] {
			out[pairKey(q.Maps[0], q.Maps[1])] = true
		}
	}
	return out
}

// FillGap names one drawn gap to fill with an extension (t505u).
type FillGap struct {
	Maps   [2]string `yaml:"maps"`
	Parent string    `yaml:"parent,omitempty"`
	// Mode "project" (default) extrudes the parent map's edge terrain across
	// the gap; "blend" keeps the generated lerp between both edges (t506u).
	Mode string `yaml:"mode,omitempty"`
}

// PlanEntry is one requested edit.
type PlanEntry struct {
	ID      string   `yaml:"id"`
	Request string   `yaml:"request"` // the designer's words
	Type    string   `yaml:"type"`
	Maps    []string `yaml:"maps"`
	// link types: closest-walkable search hints
	Facing       map[string]string `yaml:"facing,omitempty"`           // map -> N/S/E/W edge to search near
	Near         string            `yaml:"near,omitempty"`             // top/bottom/left/right part of both maps
	AnchorPortal string            `yaml:"anchor_portal,omitempty"`    // map whose portal toward the other map is the fixed end
	Place        *Placement        `yaml:"place,omitempty"`            // explicit abutting placement of maps[1] next to maps[0]
	Offset       *Pt               `yaml:"offset,omitempty"`           // explicit origin of maps[1] in maps[0]'s frame
	FromWarp     bool              `yaml:"offset_from_warp,omitempty"` // offset from a one-way warp maps[0] -> maps[1]
	AvoidPortals bool              `yaml:"avoid_portals,omitempty"`    // look for a connection away from the existing portals
	Band         int               `yaml:"band,omitempty"`
	Search       *OffsetSearch     `yaml:"search,omitempty"`       // try other offsets around the given one (maps in different groups)
	Match        map[string]string `yaml:"match,omitempty"`        // height_offset: raise/lower these set maps so their contact with the named map meets (world heights); the rest of the set ramps between
	Replaces     string            `yaml:"replaces,omitempty"`     // new_map: the link entry this map replaces
	SeamOverlap  int               `yaml:"seam_overlap,omitempty"` // new_map: rows shared with each neighbour
	Width        int               `yaml:"width,omitempty"`
	Side         string            `yaml:"side,omitempty"` // portal_move: edge the portal moves to
	Notes        string            `yaml:"notes,omitempty"`
	Connectors   []Connector       `yaml:"connectors,omitempty"`  // new_maps: connector fields placed together
	Align        *AlignSpec        `yaml:"align,omitempty"`       // new_maps: pull the shift toward this relation
	Clear        *ClearSpec        `yaml:"clear,omitempty"`       // new_maps: shift exactly far enough that A no longer overlaps B
	MatchAt      map[string]Pt     `yaml:"match_at,omitempty"`    // height_offset match: target origin in the matched map's frame when the two are not placed together
	CheckOnly    bool              `yaml:"check_only,omitempty"`  // carve_region: walk the joins without carving
	RectWeight   float64           `yaml:"rect_weight,omitempty"` // new_maps: cost per cell of a connector field's rectangle over other maps' rectangles
	Models       []string          `yaml:"models,omitempty"`      // remove_walls: RSW model name substrings (decoded from EUC-KR)
	Radius       int               `yaml:"radius,omitempty"`      // remove_walls: cells opened around each wall model
	JoinWidth    map[string]int    `yaml:"join_width,omitempty"`  // carve_region: channel width per join ("a - b"), e.g. a cleared path
	Edges        map[string]string `yaml:"edges,omitempty"`       // remove_walls: more maps whose walls go only near these sides ("e w n s")
	EdgeBand     int               `yaml:"edge_band,omitempty"`   // remove_walls: depth of an edges side in cells (default 32)
	Smooth       int               `yaml:"smooth,omitempty"`      // carve_region: feather band (cells) of the terrain blend at every join
	SmoothMax    int               `yaml:"smooth_max,omitempty"`  // carve_region: widest feather for a big step (keeps the blend grade low)
	Paths        []PathSpec        `yaml:"paths,omitempty"`       // carve_region: explicit joins (carved, walked)
	Roads        bool              `yaml:"roads,omitempty"`       // carve_region: connector joins are carved and marked road
	Wind         float64           `yaml:"wind,omitempty"`        // carve_region roads: meander cost
	Crops        []CropSpec        `yaml:"crops,omitempty"`       // crop: cells taken out of a map
	Field        *FieldSpec        `yaml:"field,omitempty"`       // new_field: a connector field placed by offset
	Fill         *FillSpec         `yaml:"fill,omitempty"`        // fill_style: a void fill patch restyled
	Guards       []GuardSpec       `yaml:"guards,omitempty"`
	Level        *LevelSpec        `yaml:"level,omitempty"`       // level: re-seat a map's floor, offset or land against neighbours (t485u)
	Regrade      *RegradeSpec      `yaml:"regrade,omitempty"`     // regrade: a field's floor re-graded between two neighbours (t449u)      // walls: guarded entrances walled off
	Decor        *DecorSpec        `yaml:"decor,omitempty"`       // decorate: models added along a map
	WalledJoin   *WalledJoinSpec   `yaml:"walled_join,omitempty"` // walled_join: corridor + cliffs on an existing edge
	Bridge       *BridgeSpec       `yaml:"bridge,omitempty"`      // bridge: a deck between two walkable areas
	Design       *DesignSpec       `yaml:"design,omitempty"`      // design: a hand-shaped connector field
	Sources      []string          `yaml:"sources,omitempty"`     // paint_style: source maps for maps' painting
	Lake         bool              `yaml:"lake,omitempty"`        // new_map: a lake crossed by a bridge (Width deck)
	Shore        int               `yaml:"shore,omitempty"`       // new_map lake: shore rows
	From         *Pt               `yaml:"from,omitempty"`        // new_map: the channel's end on maps[1] (local) when the pair has no portal
	To           *Pt               `yaml:"to,omitempty"`          // new_map: the channel's end on maps[2] (local)
}

// PaintStyle limits the painting of Targets to tiles from Sources.
type PaintStyle struct {
	Targets []string `json:"targets"`
	Sources []string `json:"sources"`
}

// ClearSpec fixes a new_maps shift on one axis to the width of the overlap
// between A (far side) and B (near side) map rectangles in the restored
// layout, plus Margin cells, moving A away from B.
type ClearSpec struct {
	A      string `yaml:"a"`
	B      string `yaml:"b"`
	Axis   string `yaml:"axis"` // x or y
	Margin int    `yaml:"margin,omitempty"`
}

// AlignSpec asks a new_maps search to keep B (far side) at Offset in A's
// (near side) frame; each cell off costs Weight doubly claimed cells.
type AlignSpec struct {
	A      string  `yaml:"a"`
	B      string  `yaml:"b"`
	Offset Pt      `yaml:"offset"`
	Weight float64 `yaml:"weight"`
	Why    string  `yaml:"why,omitempty"`
}

// Placement puts maps[1] on Side of maps[0] with their walkable boxes
// overlapping by Overlap cells, centres aligned and moved by Shift along the
// shared edge.
type Placement struct {
	Side    string `yaml:"side"`
	Overlap int    `yaml:"overlap"`
	Shift   int    `yaml:"shift"`
}

// OffsetSearch scans offsets around a link's offset for the one whose two
// groups claim the fewest walkable cells twice, keeping the two maps within
// MaxGap cells of each other.
type OffsetSearch struct {
	DX     [2]int  `yaml:"dx"`
	DY     [2]int  `yaml:"dy"`
	Step   int     `yaml:"step"`
	MaxGap float64 `yaml:"max_gap"`
}

// PlanFocus is a close-up image the plan command renders.
type PlanFocus struct {
	Name   string   `yaml:"name"`
	Title  string   `yaml:"title"`
	Maps   []string `yaml:"maps"`
	Margin int      `yaml:"margin"`
}

// linkTypes add a walkable connection (and a placement constraint when the
// two maps have no portal pair yet).
var linkTypes = map[string]bool{"link": true, "extend_path": true, "valley": true, "plateau": true, "beach": true, "walkable_overlap": true}

var planTypes = map[string]bool{"keep_portal": true, "merge": true, "bridge_move": true, "portal_move": true, "extend_plain": true, "reclassify": true, "height_offset": true, "new_map": true, "new_maps": true, "carve_region": true, "remove_walls": true, "drop": true, "crop": true, "new_field": true, "fill_style": true, "walls": true, "decorate": true, "bridge": true, "design": true, "paint_style": true, "regrade": true, "walled_join": true, "level": true}

func LoadPlan(path string) (*PlanFile, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var p PlanFile
	if err := yaml.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	if p.Width == 0 {
		p.Width = 6
	}
	if p.Band == 0 {
		p.Band = 120
	}
	tl, err := resolveTiling(p.Tiling)
	if err != nil {
		return nil, err
	}
	p.Tiling = tl
	seen := map[string]bool{}
	for _, e := range p.Entries {
		if e.ID == "" || seen[e.ID] {
			return nil, fmt.Errorf("plan entry id %q missing or duplicate", e.ID)
		}
		seen[e.ID] = true
		if !linkTypes[e.Type] && !planTypes[e.Type] {
			return nil, fmt.Errorf("%s: unknown type %q", e.ID, e.Type)
		}
		if len(e.Maps) == 0 {
			return nil, fmt.Errorf("%s: no maps", e.ID)
		}
	}
	return &p, nil
}

// keepPairs is what keep_portal entries take out of the seam solve.
func (p *PlanFile) keepPairs() map[[2]string]string {
	out := map[[2]string]string{}
	for _, e := range p.Entries {
		if e.Type == "keep_portal" && len(e.Maps) >= 2 {
			out[pairKey(e.Maps[0], e.Maps[1])] = "kept by plan " + e.ID
		}
		if e.Type == "new_maps" {
			for _, c := range e.Connectors {
				out[pairKey(c.Near, c.Far)] = "replaced by connector field " + c.Name + " (plan " + e.ID + ")"
			}
		}
	}
	return out
}

// PlanResult is one resolved entry.
type PlanResult struct {
	ID            string          `json:"id"`
	Type          string          `json:"type"`
	Request       string          `json:"request"`
	Maps          []string        `json:"maps"`
	Status        string          `json:"status"` // ok, unresolved
	OffsetSource  string          `json:"offset_source,omitempty"`
	Offset        *Pt             `json:"offset,omitempty"` // origin of maps[1] in maps[0]'s frame
	Anchors       map[string]Pt   `json:"anchors,omitempty"`
	Gap           float64         `json:"gap_cells"`
	DZ            float64         `json:"height_step,omitempty"`
	OverlapCells  int             `json:"overlap_walkable_cells,omitempty"`
	LoopClosure   float64         `json:"loop_closure_cells,omitempty"` // disagreement with the existing portal path
	Regions       map[string]Rect `json:"regions,omitempty"`            // tile region on each map (local cells)
	EstCells      int             `json:"est_cells"`
	NewLink       bool            `json:"adds_link"`
	Height        *HeightResult   `json:"height,omitempty"`
	NewMap        *NewMapResult   `json:"new_map,omitempty"`
	NewMaps       []NewMapResult  `json:"new_maps,omitempty"`
	Carves        []CarveResult   `json:"carves,omitempty"`       // valley connector fields of a new_maps entry
	Region        *CarveRegion    `json:"carve_region,omitempty"` // carve_region: seams carved and A* checks
	Walls         []WallResult    `json:"walls,omitempty"`        // remove_walls: per map
	Feature       any             `json:"feature,omitempty"`      // crop, new_field, fill_style, walls, decorate, bridge, design, drop: what was done
	GlobalGap     float64         `json:"global_sheet_gap_cells"` // same link on the global sheet (-1: same offset)
	Contact       int             `json:"contact_width_cells"`    // lateral cells where both maps are walkable within 3 cells of each other
	GlobalOverlap int             `json:"global_sheet_overlap_cells,omitempty"`
	GroupOverlap  int             `json:"group_overlap_cells,omitempty"` // walkable cells claimed by both joined groups
	BestOffset    *Pt             `json:"search_best_offset,omitempty"`
	BestOverlap   int             `json:"search_best_overlap_cells,omitempty"`
	BestGap       float64         `json:"search_best_gap_cells,omitempty"`
	Detail        string          `json:"detail,omitempty"`
}

// graphPath finds the shortest pair path from a to b and composes the pair
// offsets (origin of b in a's frame).
func (w *World) graphPath(a, b string, skip [2]string) (Pt, []string, bool) {
	adj := map[string][]*Pair{}
	for _, p := range w.Pairs {
		if pairKey(p.A, p.B) == skip {
			continue
		}
		adj[p.A] = append(adj[p.A], p)
		adj[p.B] = append(adj[p.B], p)
	}
	type st struct {
		off  Pt
		prev string
	}
	seen := map[string]st{a: {}}
	q := []string{a}
	for len(q) > 0 {
		n := q[0]
		q = q[1:]
		if n == b {
			path := []string{b}
			for c := b; c != a; {
				c = seen[c].prev
				path = append([]string{c}, path...)
			}
			return seen[b].off, path, true
		}
		ps := adj[n]
		sort.Slice(ps, func(i, j int) bool { return ps[i].A+ps[i].B < ps[j].A+ps[j].B })
		for _, p := range ps {
			o, d := p.B, p.Offset
			if n == p.B {
				o, d = p.A, Pt{-p.Offset.X, -p.Offset.Y}
			}
			if _, ok := seen[o]; ok {
				continue
			}
			seen[o] = st{seen[n].off.Add(d), n}
			q = append(q, o)
		}
	}
	return Pt{}, nil, false
}

func abutOffset(a, b *MapInfo, pl Placement) (Pt, error) {
	ca := Pt{(a.BBox.X0 + a.BBox.X1) / 2, (a.BBox.Y0 + a.BBox.Y1) / 2}
	cb := Pt{(b.BBox.X0 + b.BBox.X1) / 2, (b.BBox.Y0 + b.BBox.Y1) / 2}
	switch Side(strings.ToUpper(pl.Side)) {
	case East:
		return Pt{a.BBox.X1 + 1 - pl.Overlap - b.BBox.X0, ca.Y - cb.Y + pl.Shift}, nil
	case West:
		return Pt{a.BBox.X0 - 1 + pl.Overlap - b.BBox.X1, ca.Y - cb.Y + pl.Shift}, nil
	case North:
		return Pt{ca.X - cb.X + pl.Shift, a.BBox.Y1 + 1 - pl.Overlap - b.BBox.Y0}, nil
	case South:
		return Pt{ca.X - cb.X + pl.Shift, a.BBox.Y0 - 1 + pl.Overlap - b.BBox.Y1}, nil
	}
	return Pt{}, fmt.Errorf("placement side %q", pl.Side)
}

// facingSide is the edge of a (in a's frame) that faces b placed at off.
func facingSide(a, b *MapInfo, off Pt) Side {
	dx := float64(off.X+b.W/2) - float64(a.W/2)
	dy := float64(off.Y+b.H/2) - float64(a.H/2)
	if math.Abs(dx) >= math.Abs(dy) {
		if dx > 0 {
			return East
		}
		return West
	}
	if dy > 0 {
		return North
	}
	return South
}

// candidates lists walkable cells within band of side s, limited to the
// near part (top/bottom/left/right) of the map's walkable box.
func candidates(m *MapInfo, s Side, near string, band, step int) []Pt {
	var out []Pt
	for y := 0; y < m.H; y += step {
		for x := 0; x < m.W; x += step {
			if !m.walk(x, y) {
				continue
			}
			switch s {
			case East:
				if x < m.W-band {
					continue
				}
			case West:
				if x >= band {
					continue
				}
			case North:
				if y < m.H-band {
					continue
				}
			case South:
				if y >= band {
					continue
				}
			}
			// near is relative to the walkable box, not the map rectangle
			b := m.BBox
			bw, bh := b.X1-b.X0+1, b.Y1-b.Y0+1
			switch near {
			case "top":
				if y < b.Y0+bh*55/100 {
					continue
				}
			case "bottom":
				if y > b.Y0+bh*45/100 {
					continue
				}
			case "left":
				if x > b.X0+bw*45/100 {
					continue
				}
			case "right":
				if x < b.X0+bw*55/100 {
					continue
				}
			}
			out = append(out, Pt{x, y})
		}
	}
	return out
}

// closest finds the closest walkable cells of a and b (b at off in a's
// frame). fixedA/fixedB pin one end.
func closest(ca, cb []Pt, off Pt) (Pt, Pt, float64) {
	best := math.MaxFloat64
	var pa, pb Pt
	for _, p := range ca {
		for _, q := range cb {
			dx, dy := float64(q.X+off.X-p.X), float64(q.Y+off.Y-p.Y)
			if d := dx*dx + dy*dy; d < best {
				best, pa, pb = d, p, q
			}
		}
	}
	return pa, pb, math.Sqrt(best)
}

func near(c []Pt, p Pt, r int) []Pt {
	var out []Pt
	for _, q := range c {
		if abs(q.X-p.X) <= r && abs(q.Y-p.Y) <= r {
			out = append(out, q)
		}
	}
	return out
}

func clipRect(r Rect, m *MapInfo) Rect {
	return r.Intersect(Rect{0, 0, m.W - 1, m.H - 1})
}

func rectAround(p, q Pt, pad int) Rect {
	return Rect{min(p.X, q.X) - pad, min(p.Y, q.Y) - pad, max(p.X, q.X) + pad, max(p.Y, q.Y) + pad}
}

func walkOverlap(a, b *MapInfo, off Pt) int {
	in := a.BBox.Intersect(b.BBox.Add(off.X, off.Y))
	n := 0
	for y := in.Y0; y <= in.Y1; y++ {
		for x := in.X0; x <= in.X1; x++ {
			if a.walk(x, y) && b.walk(x-off.X, y-off.Y) {
				n++
			}
		}
	}
	return n
}

func unwalkableIn(m *MapInfo, r Rect) int {
	r = clipRect(r, m)
	n := 0
	for y := r.Y0; y <= r.Y1; y++ {
		for x := r.X0; x <= r.X1; x++ {
			if !m.walk(x, y) {
				n++
			}
		}
	}
	return n
}

// portalToward returns the first warp cell on m leading to other.
func (w *World) portalToward(m, other string) (Warp, bool) {
	for _, wp := range w.Warps {
		if wp.Src == m && wp.Dst == other {
			return wp, true
		}
	}
	return Warp{}, false
}

// resolveLink computes the offset, closest cells, gap and regions of a link
// entry against the base world.
func resolveLink(base *World, e PlanEntry, width, band int) PlanResult {
	r := PlanResult{ID: e.ID, Type: e.Type, Request: e.Request, Maps: e.Maps, Status: "ok", Anchors: map[string]Pt{}, Regions: map[string]Rect{}}
	if len(e.Maps) != 2 {
		r.Status, r.Detail = "unresolved", "link needs exactly two maps"
		return r
	}
	an, bn := e.Maps[0], e.Maps[1]
	a, b := base.Maps[an], base.Maps[bn]
	if a == nil || b == nil || a.Walk == nil || b.Walk == nil {
		r.Status, r.Detail = "unresolved", "map not loaded as overworld"
		return r
	}
	pathOff, path, havePath := base.graphPath(an, bn, [2]string{})
	_, direct := base.pairOffset(an, bn)
	_, pa0 := base.Pos[an]
	_, pb0 := base.Pos[bn]
	sameGroup := pa0 && pb0 && base.Component[an] == base.Component[bn]
	var off Pt
	switch {
	case e.Offset != nil:
		off, r.OffsetSource = *e.Offset, "explicit offset in the plan"
	case e.FromWarp:
		wp, ok := base.portalToward(an, bn)
		if !ok {
			r.Status, r.Detail = "unresolved", "no warp from "+an+" to "+bn
			return r
		}
		off = Pt{wp.X - wp.DX, wp.Y - wp.DY}
		r.OffsetSource = fmt.Sprintf("one-way warp %s (%d,%d -> %d,%d)", wp.Name, wp.X, wp.Y, wp.DX, wp.DY)
	case e.Place != nil:
		pl := *e.Place
		if strings.EqualFold(pl.Side, "auto") {
			if !havePath {
				r.Status, r.Detail = "unresolved", "side auto needs the maps to be connected"
				return r
			}
			pl.Side = string(facingSide(a, b, pathOff))
		}
		o, err := abutOffset(a, b, pl)
		if err != nil {
			r.Status, r.Detail = "unresolved", err.Error()
			return r
		}
		off = o
		r.OffsetSource = fmt.Sprintf("abutting placement (%s side, %d cells overlap)", pl.Side, pl.Overlap)
	case havePath && len(path) <= 3:
		// local placement (the chosen direction): the pair offset, or the
		// view from the common neighbour
		off = pathOff
		if direct {
			r.OffsetSource = "local frame (portal pair)"
		} else {
			r.OffsetSource = "local frame of " + path[1] + " (" + strings.Join(path, " > ") + ")"
		}
	case sameGroup:
		off = base.Pos[bn].Sub(base.Pos[an])
		r.OffsetSource = "global layout (no common neighbour; path " + strings.Join(path, " > ") + ")"
	default:
		r.Status, r.Detail = "unresolved", "maps are not connected and no placement given"
		return r
	}
	r.NewLink = !direct
	var globalOff *Pt
	if sameGroup {
		g := base.Pos[bn].Sub(base.Pos[an])
		globalOff = &g
		r.LoopClosure = round2(dist(off, g)) // how far the global sheet moves this pair
	}
	r.Offset = &off
	if width == 0 {
		width = 6
	}
	sa := facingSide(a, b, off)
	if s, ok := e.Facing[an]; ok {
		sa = Side(strings.ToUpper(s))
	}
	sb := facingSide(b, a, Pt{-off.X, -off.Y})
	if s, ok := e.Facing[bn]; ok {
		sb = Side(strings.ToUpper(s))
	}
	var ca, cb []Pt
	switch e.AnchorPortal {
	case an:
		if wp, ok := base.portalToward(an, bn); ok {
			ca = []Pt{{wp.X, wp.Y}}
		}
	case bn:
		if wp, ok := base.portalToward(bn, an); ok {
			cb = []Pt{{wp.X, wp.Y}}
		}
	}
	if e.Band > 0 {
		band = e.Band
	}
	var avoid [2][]Pt
	if e.AvoidPortals {
		for _, wp := range base.Warps {
			if pairKey(wp.Src, wp.Dst) != pairKey(an, bn) {
				continue
			}
			if wp.Src == an {
				avoid[0], avoid[1] = append(avoid[0], Pt{wp.X, wp.Y}), append(avoid[1], Pt{wp.DX, wp.DY})
			} else {
				avoid[1], avoid[0] = append(avoid[1], Pt{wp.X, wp.Y}), append(avoid[0], Pt{wp.DX, wp.DY})
			}
		}
	}
	cand := func(m *MapInfo, s Side, step int, av []Pt) []Pt {
		c := candidates(m, s, e.Near, band, step)
		if len(av) == 0 {
			return c
		}
		out := c[:0]
		for _, p := range c {
			ok := true
			for _, q := range av {
				if dist(p, q) < 40 {
					ok = false
					break
				}
			}
			if ok {
				out = append(out, p)
			}
		}
		return out
	}
	coarse := func(m *MapInfo, s Side) []Pt {
		if m == a {
			return cand(m, s, 3, avoid[0])
		}
		return cand(m, s, 3, avoid[1])
	}
	if ca == nil {
		ca = coarse(a, sa)
	}
	if cb == nil {
		cb = coarse(b, sb)
	}
	if len(ca) == 0 || len(cb) == 0 {
		r.Status, r.Detail = "unresolved", "no walkable cells near the facing edges"
		return r
	}
	refine := func(off Pt) (Pt, Pt, float64) {
		pa, pb, _ := closest(ca, cb, off)
		fa, fb := near(cand(a, sa, 1, avoid[0]), pa, 4), near(cand(b, sb, 1, avoid[1]), pb, 4)
		if len(ca) == 1 {
			fa = ca
		}
		if len(cb) == 1 {
			fb = cb
		}
		return closest(fa, fb, off)
	}
	pa, pb, d := refine(off)
	if globalOff != nil && *globalOff != off {
		_, _, gd := refine(*globalOff)
		r.GlobalGap = round2(math.Max(0, gd-1))
		r.GlobalOverlap = walkOverlap(a, b, *globalOff)
	} else {
		r.GlobalGap = -1
	}
	r.Anchors[an], r.Anchors[bn] = pa, pb
	r.Gap = round2(math.Max(0, d-1))
	r.DZ = round2((base.Z[an] + a.hgt(pa.X, pa.Y)) - (base.Z[bn] + b.hgt(pb.X, pb.Y)))
	r.OverlapCells = walkOverlap(a, b, off)
	r.Contact = contactWidth(a, b, off, sa)
	pbA := pb.Add(off)
	mid := Pt{(pa.X + pbA.X) / 2, (pa.Y + pbA.Y) / 2}
	r.Regions[an] = clipRect(rectAround(pa, mid, width/2+1), a)
	r.Regions[bn] = clipRect(rectAround(pb, mid.Sub(off), width/2+1), b)
	r.EstCells = int(math.Ceil(r.Gap))*width + r.OverlapCells
	if !sameGroup && pa0 && pb0 {
		r.GroupOverlap = groupOverlap(base, an, bn, off)
		if e.Search != nil {
			bo, bov, bg := searchOffset(base, a, b, off, *e.Search)
			r.BestOffset, r.BestOverlap, r.BestGap = &bo, bov, round2(bg)
		}
	}
	var notes []string
	if r.OverlapCells > 0 {
		notes = append(notes, fmt.Sprintf("%d walkable cells overlap under this offset: cut ownership through the overlap", r.OverlapCells))
	}
	if r.GroupOverlap > 0 {
		notes = append(notes, fmt.Sprintf("joining the two groups puts %d walkable cells under two maps that are not neighbours", r.GroupOverlap))
	}
	if r.BestOffset != nil {
		notes = append(notes, fmt.Sprintf("offset search: best %d,%d leaves %d doubly claimed cells with a %.0f-cell gap", r.BestOffset.X, r.BestOffset.Y, r.BestOverlap, r.BestGap))
	}
	notes = append(notes, fmt.Sprintf("walkable contact along the %s edge today: %d cells wide", sa, r.Contact))
	if r.Gap > 0 && math.Abs(r.DZ) > 0 {
		notes = append(notes, fmt.Sprintf("slope %.2f height per cell", math.Abs(r.DZ)/math.Max(1, r.Gap)))
	}
	if e.Notes != "" {
		notes = append(notes, e.Notes)
	}
	r.Detail = strings.Join(notes, "; ")
	return r
}

// resolveOther handles the non-link entry types.
func resolveOther(base *World, e PlanEntry, width int) PlanResult {
	r := PlanResult{ID: e.ID, Type: e.Type, Request: e.Request, Maps: e.Maps, Status: "ok", Anchors: map[string]Pt{}, Regions: map[string]Rect{}}
	get := func(n string) *MapInfo {
		m := base.Maps[n]
		if m == nil || m.Walk == nil {
			return nil
		}
		return m
	}
	for _, n := range e.Maps {
		if get(n) == nil && e.Type != "reclassify" {
			r.Status, r.Detail = "unresolved", n+" is not a loaded overworld map"
			return r
		}
	}
	switch e.Type {
	case "reclassify":
		var parts []string
		for _, n := range e.Maps {
			m := base.Maps[n]
			if m == nil {
				parts = append(parts, n+": unknown map")
				continue
			}
			if _, placed := base.Pos[n]; placed {
				parts = append(parts, fmt.Sprintf("%s: class %s, placed in group %d", n, m.Class, base.Component[n]))
			} else {
				parts = append(parts, fmt.Sprintf("%s: class %s, not placed", n, m.Class))
			}
		}
		r.Detail = strings.Join(parts, "; ")
	case "regrade":
		r.Detail = "applied after placement (heights)"
	case "keep_portal":
		var ws []string
		for _, wp := range base.Warps {
			if pairKey(wp.Src, wp.Dst) == pairKey(e.Maps[0], e.Maps[1]) {
				ws = append(ws, fmt.Sprintf("%s %s %d,%d -> %s %d,%d", wp.Name, wp.Src, wp.X, wp.Y, wp.Dst, wp.DX, wp.DY))
			}
		}
		r.Detail = "stays a classic portal, removed from the seam solve: " + strings.Join(ws, "; ")
	case "merge":
		a, b := get(e.Maps[0]), get(e.Maps[1])
		poff, path, ok := base.graphPath(a.Name, b.Name, pairKey(a.Name, b.Name))
		if !ok {
			r.Status, r.Detail = "unresolved", "no path between the maps other than their own portals"
			return r
		}
		off := base.Pos[b.Name].Sub(base.Pos[a.Name])
		r.Offset, r.OffsetSource = &off, "global layout (path "+strings.Join(path, " > ")+fmt.Sprintf(" gives %d,%d)", poff.X, poff.Y)
		u := Rect{min(0, off.X), min(0, off.Y), max(a.W-1, off.X+b.W-1), max(a.H-1, off.Y+b.H-1)}
		uw, uh := u.X1-u.X0+1, u.Y1-u.Y0+1
		walkU := Rect{min(a.BBox.X0, b.BBox.X0+off.X), min(a.BBox.Y0, b.BBox.Y0+off.Y), max(a.BBox.X1, b.BBox.X1+off.X), max(a.BBox.Y1, b.BBox.Y1+off.Y)}
		ww, wh := walkU.X1-walkU.X0+1, walkU.Y1-walkU.Y0+1
		r.OverlapCells = walkOverlap(a, b, off)
		r.EstCells = r.OverlapCells
		r.Detail = fmt.Sprintf("combined map %dx%d (%d cells; walkable box %dx%d = %d cells) vs Hercules MAX_MAP_SIZE 262144 (512x512): %s; spawn lines %d + %d mobs; %d walkable cells overlap",
			uw, uh, uw*uh, ww, wh, ww*wh, map[bool]string{true: "fits", false: "too big without raising MAX_MAP_SIZE"}[ww*wh <= 512*512 && ww <= 512 && wh <= 512], a.Mobs, b.Mobs, r.OverlapCells)
	case "bridge_move":
		mover, ref := get(e.Maps[0]), get(e.Maps[1])
		var parts []string
		for _, c := range base.Crossings {
			if pairKey(c.A, c.B) != pairKey(mover.Name, ref.Name) {
				continue
			}
			pr, pm, sr := c.PortalA, c.PortalB, c.SideA
			if c.A == mover.Name {
				pr, pm, sr = c.PortalB, c.PortalA, c.SideB
			}
			alongX := sr == North || sr == South
			rr0, rr1 := corridorNear(ref, pr, alongX, sr)
			mr0, mr1 := corridorNear(mover, pm, alongX, opposite(sr))
			lat := func(p Pt, m string) int {
				q := p.Add(base.Pos[m])
				if alongX {
					return q.X
				}
				return q.Y
			}
			var refC, movC float64
			if alongX {
				refC = float64(rr0+rr1)/2 + float64(base.Pos[ref.Name].X)
				movC = float64(mr0+mr1)/2 + float64(base.Pos[mover.Name].X)
			} else {
				refC = float64(rr0+rr1)/2 + float64(base.Pos[ref.Name].Y)
				movC = float64(mr0+mr1)/2 + float64(base.Pos[mover.Name].Y)
			}
			shift := int(math.Round(refC - movC))
			wid := max(rr1-rr0+1, mr1-mr0+1)
			const depth = 40
			ms := opposite(sr)
			var reg Rect
			lo, hi := min(mr0, mr0+shift)-2, max(mr1, mr1+shift)+2
			switch ms {
			case North:
				reg = Rect{lo, mover.H - depth, hi, mover.H - 1}
			case South:
				reg = Rect{lo, 0, hi, depth - 1}
			case East:
				reg = Rect{mover.W - depth, lo, mover.W - 1, hi}
			case West:
				reg = Rect{0, lo, depth - 1, hi}
			}
			reg = clipRect(reg, mover)
			r.Regions[mover.Name] = reg
			r.Anchors[mover.Name], r.Anchors[ref.Name] = pm, pr
			r.EstCells += (abs(shift) + wid) * depth
			parts = append(parts, fmt.Sprintf("crossing %s %d,%d / %s %d,%d: walkway on %s spans %d..%d, on %s %d..%d (world lateral %d vs %d); move %s's bridge by %+d cells (pair-frame lateral error %+d)",
				c.A, c.PortalA.X, c.PortalA.Y, c.B, c.PortalB.X, c.PortalB.Y, ref.Name, rr0, rr1, mover.Name, mr0, mr1, lat(pr, ref.Name), lat(pm, mover.Name), mover.Name, shift, c.LateralErr))
		}
		if len(parts) == 0 {
			r.Status, r.Detail = "unresolved", "no crossing between the maps"
			return r
		}
		r.Detail = strings.Join(parts, "; ")
	case "extend_plain":
		city := get(e.Maps[0])
		ring := 20
		cr := Rect{city.BBox.X0 - ring, city.BBox.Y0 - ring, city.BBox.X1 + ring, city.BBox.Y1 + ring}
		inMap := clipRect(cr, city)
		grow := (cr.X1-cr.X0+1)*(cr.Y1-cr.Y0+1) - (inMap.X1-inMap.X0+1)*(inMap.Y1-inMap.Y0+1)
		cityFill := unwalkableIn(city, inMap) - unwalkableIn(city, city.BBox) + grow
		r.Regions[city.Name] = cr
		r.EstCells = max(0, cityFill)
		note := ""
		if grow > 0 {
			note = fmt.Sprintf("; the walkable box reaches the map edge, so the map grows to %dx%d (%d new cells, portal and NPC coordinates shift by %d)", cr.X1-cr.X0+1, cr.Y1-cr.Y0+1, grow, ring)
		}
		parts := []string{fmt.Sprintf("%s: %d cells to fill for a %d-cell plain ring around the walkable box (map %dx%d, walkable box %d..%d x %d..%d)%s", city.Name, cityFill, ring, city.W, city.H, city.BBox.X0, city.BBox.X1, city.BBox.Y0, city.BBox.Y1, note)}
		for _, n := range e.Maps[1:] {
			m := get(n)
			off, ok := base.Pos[n].Sub(base.Pos[city.Name]), base.Component[n] == base.Component[city.Name]
			if _, placed := base.Pos[n]; !placed {
				ok = false
			}
			if !ok {
				parts = append(parts, n+": not connected")
				continue
			}
			s := facingSide(m, city, Pt{-off.X, -off.Y})
			const depth = 40
			// city walkable box in m's frame, widened by the ring
			cb := city.BBox.Add(-off.X, -off.Y)
			var reg Rect
			switch s {
			case North:
				reg = Rect{cb.X0 - ring, m.H - depth, cb.X1 + ring, m.H - 1}
			case South:
				reg = Rect{cb.X0 - ring, 0, cb.X1 + ring, depth - 1}
			case East:
				reg = Rect{m.W - depth, cb.Y0 - ring, m.W - 1, cb.Y1 + ring}
			case West:
				reg = Rect{0, cb.Y0 - ring, depth - 1, cb.Y1 + ring}
			}
			reg = clipRect(reg, m)
			fill := 0
			if !reg.Empty() {
				fill = unwalkableIn(m, reg)
			}
			r.Regions[n] = reg
			r.EstCells += fill
			ca, cc := candidates(m, s, "", 120, 2), candidates(city, opposite(s), "", 120, 2)
			gap := 0.0
			if len(ca) > 0 && len(cc) > 0 {
				_, _, d := closest(ca, cc, Pt{-off.X, -off.Y})
				gap = math.Max(0, d-1)
			}
			parts = append(parts, fmt.Sprintf("%s: %s edge faces the city, %d unwalkable cells in the %d-deep band region, closest walkable gap to the city %.0f cells", n, s, fill, depth, gap))
		}
		r.Detail = strings.Join(parts, "; ")
	case "portal_move":
		field, city := get(e.Maps[0]), get(e.Maps[1])
		side := Side(strings.ToUpper(e.Side))
		wp, ok := base.portalToward(field.Name, city.Name)
		if !ok {
			r.Status, r.Detail = "unresolved", "no portal from "+field.Name+" to "+city.Name
			return r
		}
		from := Pt{wp.X, wp.Y}
		to := edgeTarget(field, from, side)
		blocked := lineBlocked(field, from, to)
		r.Anchors[field.Name] = to
		r.Regions[field.Name] = clipRect(rectAround(from, to, width/2+1), field)
		r.EstCells = blocked * width
		parts := []string{fmt.Sprintf("%s portal %s at %d,%d (%d cells from the %s edge) moves to about %d,%d; %d unwalkable cells on the straight path",
			field.Name, wp.Name, from.X, from.Y, distToEdge(field, from, side), side, to.X, to.Y, blocked)}
		if cw, ok := base.portalToward(city.Name, field.Name); ok {
			cf := Pt{cw.X, cw.Y}
			ct := edgeTarget(city, cf, side)
			cb := lineBlocked(city, cf, ct)
			r.Regions[city.Name] = clipRect(rectAround(cf, ct, width/2+1), city)
			r.Anchors[city.Name] = ct
			r.EstCells += max(cb, distToEdge(city, cf, side)/2) * width
			parts = append(parts, fmt.Sprintf("%s portal %s at %d,%d; a bridge from there to the %s edge (about %d,%d) crosses %d unwalkable cells of %d", city.Name, cw.Name, cf.X, cf.Y, side, ct.X, ct.Y, cb, distToEdge(city, cf, side)))
		}
		r.Detail = strings.Join(parts, "; ")
	}
	if e.Notes != "" {
		r.Detail += "; " + e.Notes
	}
	return r
}

// corridor returns the walkable run along the seam direction through (or
// nearest to) p, in lateral cell coordinates.
func corridor(m *MapInfo, p Pt, alongX bool) (int, int) {
	at := func(l int) bool {
		if alongX {
			return m.walk(l, p.Y)
		}
		return m.walk(p.X, l)
	}
	c, n := p.X, m.W
	if !alongX {
		c, n = p.Y, m.H
	}
	best := -1
	for d := 0; d < n && best < 0; d++ {
		for _, l := range []int{c - d, c + d} {
			if l >= 0 && l < n && at(l) {
				best = l
				break
			}
		}
	}
	if best < 0 {
		return c, c
	}
	lo, hi := best, best
	for lo > 0 && at(lo-1) {
		lo--
	}
	for hi < n-1 && at(hi+1) {
		hi++
	}
	return lo, hi
}

// corridorNear looks for the walkway at the portal, stepping up to 20 lines
// inward from the edge s when the portal cell itself is not walkable.
func corridorNear(m *MapInfo, p Pt, alongX bool, s Side) (int, int) {
	in := Pt{}
	switch s {
	case North:
		in = Pt{0, -1}
	case South:
		in = Pt{0, 1}
	case East:
		in = Pt{-1, 0}
	case West:
		in = Pt{1, 0}
	}
	c := p.Y
	if alongX {
		c = p.X
	}
	for d := 0; d <= 20; d++ {
		q := Pt{p.X + d*in.X, p.Y + d*in.Y}
		lo, hi := corridor(m, q, alongX)
		if (alongX && m.walk(lo, q.Y)) || (!alongX && m.walk(q.X, lo)) {
			if abs((lo+hi)/2-c) <= 30 {
				return lo, hi
			}
		}
	}
	return c, c
}

func distToEdge(m *MapInfo, p Pt, s Side) int {
	switch s {
	case North:
		return m.H - 1 - p.Y
	case South:
		return p.Y
	case East:
		return m.W - 1 - p.X
	case West:
		return p.X
	}
	return 0
}

// edgeTarget is the walkable cell nearest the s edge in line with p (or p's
// lateral position on that edge when nothing is walkable there).
func edgeTarget(m *MapInfo, p Pt, s Side) Pt {
	const margin = 8
	var t Pt
	switch s {
	case North:
		t = Pt{p.X, m.H - 1 - margin}
	case South:
		t = Pt{p.X, margin}
	case East:
		t = Pt{m.W - 1 - margin, p.Y}
	case West:
		t = Pt{margin, p.Y}
	default:
		return p
	}
	best, bd := t, math.MaxFloat64
	for y := max(0, t.Y-30); y <= min(m.H-1, t.Y+30); y++ {
		for x := max(0, t.X-30); x <= min(m.W-1, t.X+30); x++ {
			if m.walk(x, y) && distToEdge(m, Pt{x, y}, s) <= margin+10 {
				if d := dist(Pt{x, y}, t); d < bd {
					best, bd = Pt{x, y}, d
				}
			}
		}
	}
	return best
}

func lineBlocked(m *MapInfo, a, b Pt) int {
	n := max(abs(b.X-a.X), abs(b.Y-a.Y))
	blocked := 0
	for i := 0; i <= n; i++ {
		t := 0.0
		if n > 0 {
			t = float64(i) / float64(n)
		}
		x := int(math.Round(float64(a.X) + t*float64(b.X-a.X)))
		y := int(math.Round(float64(a.Y) + t*float64(b.Y-a.Y)))
		if !m.walk(x, y) {
			blocked++
		}
	}
	return blocked
}

// groupOverlap counts walkable cells claimed by a map of a's group and a map
// of b's group (other than a/b themselves) when b sits at off from a.
func groupOverlap(base *World, an, bn string, off Pt) int {
	ga, gb := base.Component[an], base.Component[bn]
	shift := base.Pos[an].Add(off).Sub(base.Pos[bn])
	n := 0
	for _, x := range base.Components[ga] {
		mx := base.Maps[x]
		rx := mx.BBox.Add(base.Pos[x].X, base.Pos[x].Y)
		for _, y := range base.Components[gb] {
			if x == an && y == bn {
				continue
			}
			my := base.Maps[y]
			py := base.Pos[y].Add(shift)
			in := rx.Intersect(my.BBox.Add(py.X, py.Y))
			for yy := in.Y0; yy <= in.Y1; yy += 2 {
				for xx := in.X0; xx <= in.X1; xx += 2 {
					if mx.walk(xx-base.Pos[x].X, yy-base.Pos[x].Y) && my.walk(xx-py.X, yy-py.Y) {
						n += 4
					}
				}
			}
		}
	}
	return n
}

func searchOffset(base *World, a, b *MapInfo, off Pt, s OffsetSearch) (Pt, int, float64) {
	if s.Step <= 0 {
		s.Step = 10
	}
	if s.MaxGap == 0 {
		s.MaxGap = 20
	}
	best, bestOv := off, math.MaxInt
	for dy := s.DY[0]; dy <= s.DY[1]; dy += s.Step {
		for dx := s.DX[0]; dx <= s.DX[1]; dx += s.Step {
			o := off.Add(Pt{dx, dy})
			// the walkable boxes have to touch (within MaxGap) and must not
			// swallow each other
			in := a.BBox.Intersect(b.BBox.Add(o.X, o.Y))
			gx := max(0, max(a.BBox.X0-(b.BBox.X1+o.X), (b.BBox.X0+o.X)-a.BBox.X1))
			gy := max(0, max(a.BBox.Y0-(b.BBox.Y1+o.Y), (b.BBox.Y0+o.Y)-a.BBox.Y1))
			if float64(max(gx, gy)) > s.MaxGap || (!in.Empty() && min(in.X1-in.X0, in.Y1-in.Y0) > 40) {
				continue
			}
			ov := groupOverlap(base, a.Name, b.Name, o) + 4*walkOverlap(a, b, o)
			if ov < bestOv {
				best, bestOv = o, ov
			}
		}
	}
	if bestOv == math.MaxInt {
		return off, 0, 0
	}
	ca, cb := candidates(a, Interior, "", 0, 3), candidates(b, Interior, "", 0, 3)
	_, _, d := closest(near2(ca, b, best, true), near2(cb, a, best, false), best)
	return best, bestOv, math.Max(0, d-1)
}

// near2 keeps the cells of one map within 60 cells of the other map's walkable box.
func near2(c []Pt, other *MapInfo, off Pt, otherIsB bool) []Pt {
	r := other.BBox
	if otherIsB {
		r = r.Add(off.X, off.Y)
	} else {
		r = r.Add(-off.X, -off.Y)
	}
	r = Rect{r.X0 - 60, r.Y0 - 60, r.X1 + 60, r.Y1 + 60}
	var out []Pt
	for _, p := range c {
		if inRect(r, p) {
			out = append(out, p)
		}
	}
	return out
}

// contactWidth counts the lateral positions along a's s edge band (40
// cells) where a and b (at off) are walkable within 3 cells of each other:
// how wide the walkable connection is today.
func contactWidth(a, b *MapInfo, off Pt, s Side) int {
	const band, r = 40, 3
	seen := map[int]bool{}
	for y := 0; y < a.H; y++ {
		for x := 0; x < a.W; x++ {
			if !a.walk(x, y) || distToEdge(a, Pt{x, y}, s) >= band {
				continue
			}
			lat := y
			if s == North || s == South {
				lat = x
			}
			if seen[lat] {
				continue
			}
		probe:
			for dy := -r; dy <= r; dy++ {
				for dx := -r; dx <= r; dx++ {
					if b.walk(x+dx-off.X, y+dy-off.Y) {
						seen[lat] = true
						break probe
					}
				}
			}
		}
	}
	return len(seen)
}

// ExtendGap is one forced extension: Parent grows across the drawn gap to To.
type ExtendGap struct {
	Parent string `yaml:"parent"`
	To     string `yaml:"to"`
}
