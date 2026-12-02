package main

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/kivutar/goro/res"
)

// Tile painting (t411u, t412u): the ground the plan adds or opens - void
// fill patches, connector and extension strips, valleys, opened wall bands,
// carved channels and tiles the original maps leave without a surface - is
// painted with real GND tiles (texture, UVs, vertex colour) copied from the
// maps around it, not with blended colours. Every target tile gets a class
// from rules (water, rock on steep ground, shore next to water, road on a
// carved path, ground otherwise) and the tile is picked by coherent,
// neighbourhood-matched synthesis: candidates are the continuations of the
// already painted or original neighbour tiles (so a source patch, with its
// own transition tiles, keeps going) plus source tiles whose 3x3 class
// pattern matches the target's; the score adds a class cost, a context
// cost, a texture-coherence cost and a reuse penalty (seeded per map).

type pClass uint8

const (
	clsGround pClass = iota
	clsRoad
	clsRock
	clsShore
	clsWater
	nCls
	clsNone pClass = 255
)

var clsNames = [nCls]string{"ground", "road", "rock", "shore", "water"}

// paintRockSlope is the rise per cell (GAT height units per cell) above
// which ground counts as steep and takes rock tiles.
const paintRockSlope = 0.9

// classCost[target][source]
var classCost = [nCls][nCls]float64{
	clsGround: {0, 1.2, 3, 0.8, 6},
	clsRoad:   {1.2, 0, 3, 1.0, 6},
	clsRock:   {2.5, 3, 0, 2.5, 6},
	clsShore:  {0.7, 1.0, 2.5, 0, 4},
	clsWater:  {6, 6, 6, 3, 0},
}

// tref is one source tile: map index and tile position.
type tref struct {
	m    int32
	x, y int16
}

var noRef = tref{m: -1}

type srcMap struct {
	name    string
	tw, th  int
	top     []int32 // surface index, -1 when not usable as a source
	surf    []res.GNDSurface
	tex     []string // raw (EUC-KR) names
	texKey  []int32
	lmA     []uint8 // per-lightmap mean shadow
	lmC     []color.RGBA
	cls     []pClass
	pool    [nCls][]int32
	sig     map[uint32][]int32
	targets map[int]bool // tiles painted over (never sources)
}

// paintTarget is one map whose tiles (all or some) get painted.
type paintTarget struct {
	name    string
	kind    string // existing, new, extension, valley, lake, fill
	m       *MapInfo
	tw, th  int
	want    map[int]bool // tile indexes to paint (nil = every tile with a visible cell)
	roadAll bool         // valley/lake maps: walkable floor is road
	cls     []pClass
	assign  []tref
	src     int // its own source map index (-1 for new maps)
	extOf   string
	proj    bool           // projected extension strip: paint from the parent's interior patterns, not a mirror of its edge column
	allow   map[int32]bool // paint_style: only these source maps (nil = any)
	allowL  []int32
}

type painter struct {
	w      *World
	tc     *texCache
	maps   []*srcMap
	idx    map[string]int
	texIDs map[string]int32
	tgts   map[string]*paintTarget
	bucket map[[3]int][]string
	stats  PaintStats
}

// PaintStats summarises a painting run (report and tests).
type PaintStats struct {
	Maps        int            `json:"maps"`
	Tiles       int            `json:"tiles"`
	ByKind      map[string]int `json:"tiles_by_kind"`
	ByClass     map[string]int `json:"tiles_by_class"`
	ClassMatch  int            `json:"class_matched"`  // tiles whose source tile has the wanted class
	Steep       int            `json:"steep_tiles"`    // target tiles over the rock slope
	SteepRock   int            `json:"steep_rock"`     // of those, painted with rock
	Coherent    int            `json:"coherent"`       // tiles continuing a neighbour's source patch
	Distinct    int            `json:"distinct_tiles"` // distinct source tiles used
	MaxUse      int            `json:"max_use"`        // most uses of one source tile
	Unpainted   int            `json:"unpainted"`
	Backside    int            `json:"backside_tiles"` // original tiles with a black/backside texture repainted
	Untextured  int            `json:"untextured_tiles"`
	WallBand    int            `json:"wall_band_tiles"`
	Carved      int            `json:"carved_tiles"`
	SourceMaps  int            `json:"source_maps"`
	InvalidTex  int            `json:"invalid_texture_ids"`
	PoolByClass map[string]int `json:"source_pool_by_class"`
}

func isBackside(name string) bool {
	return strings.Contains(strings.ToLower(name), "backside")
}

var (
	rockKW  = []string{"절벽", "언덕", "바위", "벽", "cliff", "rock", "wall", "pillar"}
	waterKW = []string{"물"}
	roadKW  = []string{"길", "연결", "흙", "모래", "road", "path", "sand", "gef_0", "바닥-", "바닥2"}
	grassKW = []string{"풀", "초원", "잔디", "grass"}
)

func hasAny(s string, kw []string) bool {
	for _, k := range kw {
		if strings.Contains(s, k) {
			return true
		}
	}
	return false
}

// tileSlope is the steepest rise per cell over the tile's 2x2 cells
// (central differences, clamped at the map edge).
func tileSlope(m *MapInfo, tx, ty int) float64 {
	s := 0.0
	h := func(x, y int) float64 {
		return float64(m.Height[clampi(y, 0, m.H-1)*m.W+clampi(x, 0, m.W-1)])
	}
	for d := 0; d < 4; d++ {
		x, y := 2*tx+d%2, 2*ty+d/2
		if x >= m.W || y >= m.H {
			continue
		}
		gx := (h(x+1, y) - h(x-1, y)) / 2
		gy := (h(x, y+1) - h(x, y-1)) / 2
		s = math.Max(s, math.Hypot(gx, gy))
	}
	return s
}

// tileCells counts the tile's cells inside the map, the water ones and
// the walkable ones.
func tileCells(m *MapInfo, tx, ty int) (in, water, walk, carved int) {
	for d := 0; d < 4; d++ {
		x, y := 2*tx+d%2, 2*ty+d/2
		if x >= m.W || y >= m.H {
			continue
		}
		i := y*m.W + x
		in++
		if m.Water != nil && m.Water[i] != 0 {
			water++
		}
		if m.Walk[i] != 0 {
			walk++
		}
		if _, ok := m.Carved[i]; ok {
			carved++
		}
	}
	return
}

// darkSurface: the tile renders (near) black - a black texture area or a
// black vertex colour, which multiplies the texture.
func darkSurface(tex image.Image, s res.GNDSurface) bool {
	c := meanTileColour(tex, s)
	lit := float64(c.R)*float64(s.Color.R)/255 + float64(c.G)*float64(s.Color.G)/255 + float64(c.B)*float64(s.Color.B)/255
	return int(c.R)+int(c.G)+int(c.B) < 45 || lit < 45
}

func meanTileColour(tex image.Image, s res.GNDSurface) color.RGBA {
	if tex == nil {
		return color.RGBA{}
	}
	b := tex.Bounds()
	var r, g, bl, k float64
	for j := 0; j < 3; j++ {
		for i := 0; i < 3; i++ {
			fs, ft := (float32(i)+0.5)/3, (float32(j)+0.5)/3
			u := lerp(lerp(s.U[0], s.U[1], fs), lerp(s.U[2], s.U[3], fs), ft)
			v := lerp(lerp(s.V[0], s.V[1], fs), lerp(s.V[2], s.V[3], fs), ft)
			px := b.Min.X + clampi(int(u*float32(b.Dx())), 0, b.Dx()-1)
			py := b.Min.Y + clampi(int(v*float32(b.Dy())), 0, b.Dy()-1)
			cr, cg, cb, _ := tex.At(px, py).RGBA()
			r, g, bl, k = r+float64(cr>>8), g+float64(cg>>8), bl+float64(cb>>8), k+1
		}
	}
	return color.RGBA{u8(r / k), u8(g / k), u8(bl / k), 255}
}

// sourceClass classifies an original tile from its texture name, its
// colour and the map's GAT cells under it.
func sourceClass(name string, c color.RGBA, slope float64, water int) pClass {
	switch {
	case water >= 2:
		return clsWater
	case hasAny(name, rockKW) || slope > paintRockSlope:
		return clsRock
	case hasAny(name, waterKW):
		return clsShore
	case hasAny(name, grassKW):
		return clsGround
	case hasAny(name, roadKW):
		return clsRoad
	}
	// untagged textures: green-dominant ground is grass, the rest packed
	// earth, sand or paving
	if float64(c.G) > 1.04*math.Max(float64(c.R), float64(c.B)) {
		return clsGround
	}
	return clsRoad
}

func newPainter(w *World, tc *texCache) *painter {
	p := &painter{w: w, tc: tc, idx: map[string]int{}, texIDs: map[string]int32{}, tgts: map[string]*paintTarget{}, bucket: map[[3]int][]string{}}
	p.stats.ByKind, p.stats.ByClass, p.stats.PoolByClass = map[string]int{}, map[string]int{}, map[string]int{}
	for n, m := range w.Maps {
		pos, ok := w.Pos[n]
		if !ok {
			continue
		}
		c := w.Component[n]
		for by := floorDiv(pos.Y, 64); by <= floorDiv(pos.Y+m.H-1, 64); by++ {
			for bx := floorDiv(pos.X, 64); bx <= floorDiv(pos.X+m.W-1, 64); bx++ {
				k := [3]int{c, bx, by}
				p.bucket[k] = append(p.bucket[k], n)
			}
		}
	}
	for k := range p.bucket {
		sort.Strings(p.bucket[k])
	}
	return p
}

func floorDiv(a, b int) int {
	if a < 0 {
		return -((-a + b - 1) / b)
	}
	return a / b
}

// addSource registers an original map's GND tiles; targets are the tile
// indexes that will be painted over (excluded from the pool).
func (p *painter) addSource(m *MapInfo, g *res.GND, targets map[int]bool) *srcMap {
	s := &srcMap{name: m.Name, tw: g.Width, th: g.Height, surf: g.Surfaces, tex: g.Textures, targets: targets}
	s.top = make([]int32, s.tw*s.th)
	s.cls = make([]pClass, s.tw*s.th)
	s.texKey = make([]int32, len(g.Textures))
	for i, t := range g.Textures {
		k := strings.ToLower(decodeName(t))
		id, ok := p.texIDs[k]
		if !ok {
			id = int32(len(p.texIDs))
			p.texIDs[k] = id
		}
		s.texKey[i] = id
	}
	s.lmA = make([]uint8, len(g.Lightmaps))
	s.lmC = make([]color.RGBA, len(g.Lightmaps))
	for i, lm := range g.Lightmaps {
		var a, r, gg, b float64
		for y := 1; y < 7; y++ {
			for x := 1; x < 7; x++ {
				a += float64(lm.Alpha[y][x])
				c := lm.Color[y][x]
				r, gg, b = r+float64(c.R), gg+float64(c.G), b+float64(c.B)
			}
		}
		s.lmA[i] = u8(a / 36)
		s.lmC[i] = color.RGBA{u8(r / 36), u8(gg / 36), u8(b / 36), 255}
	}
	for ty := 0; ty < s.th; ty++ {
		for tx := 0; tx < s.tw; tx++ {
			i := ty*s.tw + tx
			s.top[i], s.cls[i] = -1, clsNone
			cell, ok := g.Cell(tx, ty)
			if !ok || cell.Top < 0 || int(cell.Top) >= len(g.Surfaces) {
				continue
			}
			sf := g.Surfaces[cell.Top]
			if sf.TextureID < 0 || sf.TextureID >= len(g.Textures) || isBackside(g.Textures[sf.TextureID]) {
				continue
			}
			img := p.tc.get(g.Textures[sf.TextureID])
			if img == nil {
				continue
			}
			if darkSurface(img, sf) {
				continue // a black texture area or vertex colour reads as a void
			}
			col := meanTileColour(img, sf)
			if 2*tx >= m.W || 2*ty >= m.H {
				continue
			}
			_, water, _, _ := tileCells(m, tx, ty)
			s.top[i] = int32(cell.Top)
			s.cls[i] = sourceClass(decodeName(g.Textures[sf.TextureID]), col, tileSlope(m, tx, ty), water)
		}
	}
	// shore: ground or road within 2 tiles of water
	shore := make([]bool, len(s.cls))
	for ty := 0; ty < s.th; ty++ {
		for tx := 0; tx < s.tw; tx++ {
			c := s.cls[ty*s.tw+tx]
			if c != clsGround && c != clsRoad {
				continue
			}
			for dy := -2; dy <= 2 && !shore[ty*s.tw+tx]; dy++ {
				for dx := -2; dx <= 2; dx++ {
					x, y := tx+dx, ty+dy
					if x >= 0 && y >= 0 && x < s.tw && y < s.th && s.cls[y*s.tw+x] == clsWater {
						shore[ty*s.tw+tx] = true
						break
					}
				}
			}
		}
	}
	for i, sh := range shore {
		if sh {
			s.cls[i] = clsShore
		}
	}
	for i, c := range s.cls {
		if c != clsNone && !targets[i] {
			s.pool[c] = append(s.pool[c], int32(i))
		}
	}
	p.idx[m.Name] = len(p.maps)
	p.maps = append(p.maps, s)
	for c := pClass(0); c < nCls; c++ {
		p.stats.PoolByClass[clsNames[c]] += len(s.pool[c])
	}
	return s
}

func (s *srcMap) clsAt(x, y int, def pClass) pClass {
	if x < 0 || y < 0 || x >= s.tw || y >= s.th {
		return def
	}
	if c := s.cls[y*s.tw+x]; c != clsNone {
		return c
	}
	return def
}

func sigOf(at func(dx, dy int) pClass) uint32 {
	var k uint32
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			k = k*uint32(nCls) + uint32(at(dx, dy))
		}
	}
	return k
}

func (s *srcMap) sigIndex() map[uint32][]int32 {
	if s.sig != nil {
		return s.sig
	}
	s.sig = map[uint32][]int32{}
	for c := range s.pool {
		for _, i := range s.pool[c] {
			x, y := int(i)%s.tw, int(i)/s.tw
			k := sigOf(func(dx, dy int) pClass { return s.clsAt(x+dx, y+dy, s.cls[i]) })
			s.sig[k] = append(s.sig[k], i)
		}
	}
	return s.sig
}

func (p *painter) valid(r tref) bool {
	if r.m < 0 || int(r.m) >= len(p.maps) {
		return false
	}
	s := p.maps[r.m]
	x, y := int(r.x), int(r.y)
	if x < 0 || y < 0 || x >= s.tw || y >= s.th {
		return false
	}
	i := y*s.tw + x
	return s.top[i] >= 0 && !s.targets[i]
}

func (p *painter) clsOf(r tref) pClass {
	s := p.maps[r.m]
	return s.cls[int(r.y)*s.tw+int(r.x)]
}

// addTarget registers a map to paint. want = nil paints every tile that
// has a visible (not hidden) cell.
func (p *painter) addTarget(m *MapInfo, kind string, want map[int]bool, roadAll bool, extOf string) *paintTarget {
	t := &paintTarget{name: m.Name, kind: kind, m: m, tw: (m.W + 1) / 2, th: (m.H + 1) / 2, roadAll: roadAll, src: -1, extOf: extOf, proj: m.Projected}
	if si, ok := p.idx[m.Name]; ok {
		t.src = si
	}
	if want == nil {
		want = map[int]bool{}
		for ty := 0; ty < t.th; ty++ {
			for tx := 0; tx < t.tw; tx++ {
				vis := false
				for d := 0; d < 4; d++ {
					x, y := 2*tx+d%2, 2*ty+d/2
					if x < m.W && y < m.H && !m.Hidden[y*m.W+x] {
						vis = true
					}
				}
				if vis {
					want[ty*t.tw+tx] = true
				}
			}
		}
	}
	t.want = want
	t.assign = make([]tref, t.tw*t.th)
	for i := range t.assign {
		t.assign[i] = noRef
	}
	t.cls = make([]pClass, t.tw*t.th)
	lvl := math.Inf(-1)
	if m.Lake != nil {
		lvl = m.Lake.Level
	}
	if m.Fill != nil && m.Fill.WaterLevel != nil {
		lvl = *m.Fill.WaterLevel
	}
	if m.PondLevel != nil {
		lvl = *m.PondLevel
	}
	water := make([]bool, len(t.cls))
	for ty := 0; ty < t.th; ty++ {
		for tx := 0; tx < t.tw; tx++ {
			in, wc, walk, carved := tileCells(m, tx, ty)
			road := 0
			for d := 0; d < 4; d++ {
				x, y := 2*tx+d%2, 2*ty+d/2
				if x < m.W && y < m.H && m.Road[y*m.W+x] && m.Walk[y*m.W+x] != 0 {
					road++
				}
			}
			under := 0
			for d := 0; d < 4; d++ {
				x, y := 2*tx+d%2, 2*ty+d/2
				if x < m.W && y < m.H && float64(m.Height[y*m.W+x]) < lvl-0.2 {
					under++
				}
			}
			c := clsGround
			switch {
			case in > 0 && (wc*2 >= in || under*2 >= in) && walk*2 < in:
				c = clsWater
				water[ty*t.tw+tx] = true
			case road*2 >= max(in, 1) && road > 0:
				c = clsRoad
			case carved > 0 && walk > 0 && kind != "fill":
				c = clsRoad
			case roadAll && walk*2 >= in && in > 0:
				c = clsRoad
			case tileSlope(m, tx, ty) > paintRockSlope:
				c = clsRock
			}
			t.cls[ty*t.tw+tx] = c
		}
	}
	for ty := 0; ty < t.th; ty++ {
		for tx := 0; tx < t.tw; tx++ {
			i := ty*t.tw + tx
			if t.cls[i] != clsGround && t.cls[i] != clsRoad {
				continue
			}
			for dy := -2; dy <= 2; dy++ {
				for dx := -2; dx <= 2; dx++ {
					x, y := tx+dx, ty+dy
					if x >= 0 && y >= 0 && x < t.tw && y < t.th && water[y*t.tw+x] {
						if t.cls[i] == clsGround {
							t.cls[i] = clsShore
						}
					}
				}
			}
		}
	}
	p.tgts[m.Name] = t
	return t
}

// refAt is the tile shown at tile (tx, ty) of map n, looking into the
// placed neighbours past n's rectangle (same group).
func (p *painter) refAt(n string, tx, ty int) tref {
	m := p.w.Maps[n]
	t := p.tgts[n]
	if tx >= 0 && ty >= 0 && 2*tx < m.W && 2*ty < m.H {
		i := ty*((m.W+1)/2) + tx
		if t != nil && t.want[i] {
			return t.assign[i]
		}
		if si, ok := p.idx[n]; ok {
			r := tref{int32(si), int16(tx), int16(ty)}
			if p.valid(r) {
				return r
			}
		}
		return noRef
	}
	pos, ok := p.w.Pos[n]
	if !ok {
		return noRef
	}
	wc := Pt{pos.X + 2*tx, pos.Y + 2*ty}
	comp := p.w.Component[n]
	for _, o := range p.bucket[[3]int{comp, floorDiv(wc.X, 64), floorDiv(wc.Y, 64)}] {
		if o == n {
			continue
		}
		op, om := p.w.Pos[o], p.w.Maps[o]
		lx, ly := wc.X-op.X, wc.Y-op.Y
		if lx < 0 || ly < 0 || lx >= om.W || ly >= om.H || om.Hidden[ly*om.W+lx] {
			continue
		}
		if r := p.refAt(o, lx/2, ly/2); r.m >= 0 {
			return r
		}
	}
	return noRef
}

func hashSeed(s string) int64 {
	h := fnv.New64a()
	h.Write([]byte(s))
	return int64(h.Sum64() & 0x7fffffffffffffff)
}

// paint fills every wanted tile of t.
func (p *painter) paint(t *paintTarget, uses map[tref]int) {
	rng := rand.New(rand.NewSource(hashSeed(t.name)))
	n := t.tw * t.th
	dist := make([]int, n)
	home := make([]int32, n) // source map nearest along the fill order
	for i := range dist {
		dist[i], home[i] = -1, -1
	}
	var q []int
	// seed: wanted tiles next to a known tile
	for i := range t.want {
		tx, ty := i%t.tw, i/t.tw
		for _, d := range nbr8 {
			if r := p.refAt(t.name, tx+d.X, ty+d.Y); r.m >= 0 {
				dist[i], home[i] = 0, r.m
				break
			}
		}
		if dist[i] == 0 {
			q = append(q, i)
		}
	}
	sort.Ints(q)
	if len(q) == 0 && len(t.want) > 0 {
		// nothing painted around it: start from the first tile with the
		// nearest source map (its own, or any)
		keys := make([]int, 0, len(t.want))
		for i := range t.want {
			keys = append(keys, i)
		}
		sort.Ints(keys)
		h := int32(t.src)
		if h < 0 && len(p.maps) > 0 {
			h = 0
		}
		dist[keys[0]], home[keys[0]] = 0, h
		q = append(q, keys[0])
	}
	var orderList []int
	for len(q) > 0 {
		i := q[0]
		q = q[1:]
		orderList = append(orderList, i)
		tx, ty := i%t.tw, i/t.tw
		for _, d := range nbr8[:4] {
			x, y := tx+d.X, ty+d.Y
			if x < 0 || y < 0 || x >= t.tw || y >= t.th {
				continue
			}
			j := y*t.tw + x
			if !t.want[j] || dist[j] >= 0 {
				continue
			}
			dist[j], home[j] = dist[i]+1, home[i]
			q = append(q, j)
		}
	}
	// tiles cut off from any seed (islands inside a fill): paint them too
	for i := range t.want {
		if dist[i] < 0 {
			dist[i], home[i] = 1<<20, int32(max(t.src, 0))
			orderList = append(orderList, i)
		}
	}
	sort.SliceStable(orderList, func(a, b int) bool {
		if dist[orderList[a]] != dist[orderList[b]] {
			return dist[orderList[a]] < dist[orderList[b]]
		}
		return orderList[a] < orderList[b]
	})
	tcls := func(x, y int, def pClass) pClass {
		if x < 0 || y < 0 || x >= t.tw || y >= t.th {
			return def
		}
		return t.cls[y*t.tw+x]
	}
	for _, i := range orderList {
		tx, ty := i%t.tw, i/t.tw
		want := t.cls[i]
		sig := sigOf(func(dx, dy int) pClass { return tcls(tx+dx, ty+dy, want) })
		type nb struct {
			r    tref
			d    Pt
			tkey int32
			own  bool // a tile of this same target, painted earlier
		}
		var nbs []nb
		for _, d := range nbr8 {
			if r := p.refAt(t.name, tx+d.X, ty+d.Y); r.m >= 0 {
				s := p.maps[r.m]
				nbs = append(nbs, nb{r, d, s.texKey[s.surf[s.top[int(r.y)*s.tw+int(r.x)]].TextureID], tx+d.X >= 0 && ty+d.Y >= 0 && tx+d.X < t.tw && ty+d.Y < t.th})
			}
		}
		var cands []tref
		seen := map[tref]bool{}
		add := func(r tref) {
			if t.allow != nil && !t.allow[r.m] {
				return
			}
			if !seen[r] && p.valid(r) {
				seen[r] = true
				cands = append(cands, r)
			}
		}
		for _, b := range nbs {
			if t.proj && !b.own {
				// a projected strip is painted from its home map's interior
				// patterns, not by continuing or mirroring the edge column
				continue
			}
			// the neighbour's source patch continued, or mirrored back at
			// the source map's edge
			add(tref{b.r.m, b.r.x - int16(b.d.X), b.r.y - int16(b.d.Y)})
			if t.proj {
				continue
			}
			add(tref{b.r.m, b.r.x + int16(b.d.X), b.r.y + int16(b.d.Y)})
		}
		hm := home[i]
		if hm < 0 && len(nbs) > 0 {
			hm = nbs[0].r.m
		}
		if t.allow != nil && !t.allow[hm] && len(t.allowL) > 0 {
			hm = t.allowL[(tx/24+ty/24)%len(t.allowL)]
		}
		pools := []int32{}
		if hm >= 0 {
			pools = append(pools, hm)
		}
		for _, b := range nbs {
			if b.r.m != hm && (t.allow == nil || t.allow[b.r.m]) {
				pools = append(pools, b.r.m)
				break
			}
		}
		for _, pm := range pools {
			s := p.maps[pm]
			if l := s.sigIndex()[sig]; len(l) > 0 {
				for k := 0; k < 6; k++ {
					j := l[rng.Intn(len(l))]
					add(tref{pm, int16(int(j) % s.tw), int16(int(j) / s.tw)})
				}
			}
			cs := []pClass{want}
			if len(s.pool[want]) == 0 {
				cs = substitutes(want)
			}
			for _, c := range cs {
				if l := s.pool[c]; len(l) > 0 {
					for k := 0; k < 4; k++ {
						j := l[rng.Intn(len(l))]
						add(tref{pm, int16(int(j) % s.tw), int16(int(j) / s.tw)})
					}
					break
				}
			}
		}
		best, bestE := noRef, math.Inf(1)
		coherent := false
		for _, c := range cands {
			s := p.maps[c.m]
			ci := int(c.y)*s.tw + int(c.x)
			sc := s.cls[ci]
			e := classCost[want][sc]
			// context: the 3x3 class pattern around the source tile
			mis := 0
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					if (dx != 0 || dy != 0) && s.clsAt(int(c.x)+dx, int(c.y)+dy, sc) != tcls(tx+dx, ty+dy, want) {
						mis++
					}
				}
			}
			e += 0.22 * float64(mis)
			ck := s.texKey[s.surf[s.top[ci]].TextureID]
			coh := 0.0
			isCoh := false
			for _, b := range nbs {
				switch {
				case b.r.m == c.m && b.r.x-int16(b.d.X) == c.x && b.r.y-int16(b.d.Y) == c.y:
					isCoh = true
				case b.tkey == ck:
					coh += 0.3
				default:
					coh += 0.8
				}
			}
			if len(nbs) > 0 {
				e += 1.4 * coh / float64(len(nbs))
			}
			if c.m != hm && hm >= 0 {
				e += 0.25
			}
			e += 0.35*math.Sqrt(float64(uses[c])) + 0.02*rng.Float64()
			if e < bestE {
				best, bestE, coherent = c, e, isCoh
			}
		}
		if best.m < 0 {
			// no candidate at all: any tile of the wanted class anywhere
			for _, c := range append([]pClass{want}, substitutes(want)...) {
				for mi, s := range p.maps {
					if len(s.pool[c]) > 0 {
						j := s.pool[c][rng.Intn(len(s.pool[c]))]
						best = tref{int32(mi), int16(int(j) % s.tw), int16(int(j) / s.tw)}
						break
					}
				}
				if best.m >= 0 {
					break
				}
			}
		}
		t.assign[i] = best
		if best.m < 0 {
			p.stats.Unpainted++
			continue
		}
		uses[best]++
		p.stats.Tiles++
		p.stats.ByKind[t.kind]++
		p.stats.ByClass[clsNames[want]]++
		got := p.clsOf(best)
		if got == want {
			p.stats.ClassMatch++
		}
		if tileSlope(t.m, tx, ty) > paintRockSlope && want == clsRock {
			p.stats.Steep++
			if got == clsRock {
				p.stats.SteepRock++
			}
		}
		if coherent {
			p.stats.Coherent++
		}
	}
}

func substitutes(c pClass) []pClass {
	switch c {
	case clsRoad:
		return []pClass{clsGround, clsShore, clsRock}
	case clsRock:
		return []pClass{clsGround, clsRoad}
	case clsShore:
		return []pClass{clsGround, clsRoad, clsWater}
	case clsWater:
		return []pClass{clsShore, clsGround}
	}
	return []pClass{clsRoad, clsShore, clsRock}
}

// run paints the targets: maps with original ground first, then new
// strips and valleys, then fill patches (each reads what came before).
func (p *painter) run() {
	uses := map[tref]int{}
	rank := map[string]int{"existing": 0, "extension": 1, "new": 1, "valley": 1, "lake": 1, "fill": 2}
	names := sortedKeys(p.tgts)
	sort.SliceStable(names, func(a, b int) bool { return rank[p.tgts[names[a]].kind] < rank[p.tgts[names[b]].kind] })
	for _, n := range names {
		t := p.tgts[n]
		if len(t.want) == 0 {
			continue
		}
		p.paint(t, uses)
		p.stats.Maps++
	}
	p.stats.Distinct = len(uses)
	for _, u := range uses {
		p.stats.MaxUse = max(p.stats.MaxUse, u)
	}
	p.stats.SourceMaps = len(p.maps)
}

// render bakes the painted tiles into img (TexPx pixels per cell) with
// the BakeTerrain formula; the source tile's lightmap is reduced to its
// mean (no copied shadows) and kept out of deep shade.
func (p *painter) render(t *paintTarget, img *image.RGBA) {
	m := t.m
	per := 2 * TexPx
	H := m.H * TexPx
	for i, r := range t.assign {
		if !t.want[i] || r.m < 0 {
			continue
		}
		s := p.maps[r.m]
		sf := s.surf[s.top[int(r.y)*s.tw+int(r.x)]]
		tex := p.tc.get(s.tex[sf.TextureID])
		sh, lc := 1.0, color.RGBA{}
		if sf.LightmapID >= 0 && sf.LightmapID < len(s.lmA) {
			sh, lc = math.Max(0.6, float64(s.lmA[sf.LightmapID])/255), s.lmC[sf.LightmapID]
		}
		tx, ty := i%t.tw, i/t.tw
		for j := 0; j < per; j++ {
			for k := 0; k < per; k++ {
				X, Y := tx*per+k, H-1-(ty*per+j)
				if X >= m.W*TexPx || Y < 0 {
					continue
				}
				fs, ft := (float32(k)+0.5)/float32(per), (float32(j)+0.5)/float32(per)
				u := lerp(lerp(sf.U[0], sf.U[1], fs), lerp(sf.U[2], sf.U[3], fs), ft)
				v := lerp(lerp(sf.V[0], sf.V[1], fs), lerp(sf.V[2], sf.V[3], fs), ft)
				cr, cg, cb := 150.0, 150.0, 150.0
				if tex != nil {
					bb := tex.Bounds()
					px := bb.Min.X + clampi(int(u*float32(bb.Dx())), 0, bb.Dx()-1)
					py := bb.Min.Y + clampi(int(v*float32(bb.Dy())), 0, bb.Dy()-1)
					a, b, c, _ := tex.At(px, py).RGBA()
					cr, cg, cb = float64(a>>8), float64(b>>8), float64(c>>8)
				}
				cr, cg, cb = cr*float64(sf.Color.R)/255, cg*float64(sf.Color.G)/255, cb*float64(sf.Color.B)/255
				f := 0.35 + 0.65*sh
				img.SetRGBA(X, Y, color.RGBA{u8(cr*f + float64(lc.R)*0.5), u8(cg*f + float64(lc.G)*0.5), u8(cb*f + float64(lc.B)*0.5), 255})
			}
		}
	}
}

// paintFile is the client-edit record of one painted map: every painted
// tile (GND tile coordinates of the target map, x east, y north) points
// at a source tile, whose texture, UVs, vertex colour and lightmap the
// client GND edit copies.
type paintFile struct {
	Map      string      `json:"map"`
	Kind     string      `json:"kind"`
	ExtOf    string      `json:"extension_of,omitempty"`
	TilesW   int         `json:"tiles_w"`
	TilesH   int         `json:"tiles_h"`
	Sources  []string    `json:"sources"`
	Textures []string    `json:"textures"` // decoded (UTF-8) names
	Classes  []string    `json:"classes"`
	Uniq     []paintUniq `json:"uniq"`
	// Tiles is a flat list: x, y, uniq index, target class
	Tiles []int `json:"tiles"`
}

type paintUniq struct {
	Src      int        `json:"src"`
	SX       int        `json:"sx"`
	SY       int        `json:"sy"`
	Tex      int        `json:"tex"`
	Lightmap int        `json:"lightmap"`
	U        [4]float32 `json:"u"`
	V        [4]float32 `json:"v"`
	Color    [4]uint8   `json:"color"`
	Class    string     `json:"class"`
}

func (p *painter) record(t *paintTarget) paintFile {
	f := paintFile{Map: t.name, Kind: t.kind, ExtOf: t.extOf, TilesW: t.tw, TilesH: t.th, Classes: clsNames[:]}
	srcIdx, texIdx, uIdx := map[int32]int{}, map[string]int{}, map[tref]int{}
	keys := make([]int, 0, len(t.want))
	for i := range t.want {
		keys = append(keys, i)
	}
	sort.Ints(keys)
	for _, i := range keys {
		r := t.assign[i]
		if r.m < 0 {
			continue
		}
		u, ok := uIdx[r]
		if !ok {
			s := p.maps[r.m]
			si, ok := srcIdx[r.m]
			if !ok {
				si = len(f.Sources)
				srcIdx[r.m] = si
				f.Sources = append(f.Sources, s.name)
			}
			sf := s.surf[s.top[int(r.y)*s.tw+int(r.x)]]
			tn := decodeName(s.tex[sf.TextureID])
			ti, ok := texIdx[tn]
			if !ok {
				ti = len(f.Textures)
				texIdx[tn] = ti
				f.Textures = append(f.Textures, tn)
			}
			u = len(f.Uniq)
			uIdx[r] = u
			f.Uniq = append(f.Uniq, paintUniq{Src: si, SX: int(r.x), SY: int(r.y), Tex: ti, Lightmap: sf.LightmapID, U: sf.U, V: sf.V,
				Color: [4]uint8{sf.Color.R, sf.Color.G, sf.Color.B, sf.Color.A}, Class: clsNames[p.clsOf(r)]})
		}
		f.Tiles = append(f.Tiles, i%t.tw, i/t.tw, u, int(t.cls[i]))
	}
	return f
}

func (p *painter) writeRecords(dir string) error {
	if err := os.MkdirAll(filepath.Join(dir, "paint"), 0o755); err != nil {
		return err
	}
	for _, n := range sortedKeys(p.tgts) {
		t := p.tgts[n]
		if len(t.want) == 0 {
			continue
		}
		b, err := json.Marshal(p.record(t))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, "paint", n+".json"), b, 0o644); err != nil {
			return err
		}
	}
	b, _ := json.MarshalIndent(p.stats, "", "  ")
	return os.WriteFile(filepath.Join(dir, "paint", "summary.json"), append(b, '\n'), 0o644)
}

func (s PaintStats) summary() string {
	pct := func(a, b int) float64 {
		if b == 0 {
			return 100
		}
		return 100 * float64(a) / float64(b)
	}
	return fmt.Sprintf("%d tiles painted on %d maps from %d source maps (%s); class matched %.1f%%, steep tiles on rock %d/%d, %.1f%% continue a neighbour's source patch, %d distinct source tiles (max %d uses), %d unpainted; repainted originals: %d without a surface, %d black/backside, %d wall band, %d carved",
		s.Tiles, s.Maps, s.SourceMaps, kindList(s.ByKind), pct(s.ClassMatch, s.Tiles), s.SteepRock, s.Steep, pct(s.Coherent, s.Tiles), s.Distinct, s.MaxUse, s.Unpainted,
		s.Untextured, s.Backside, s.WallBand, s.Carved)
}

func kindList(m map[string]int) string {
	var parts []string
	for _, k := range sortedKeys(m) {
		parts = append(parts, fmt.Sprintf("%s %d", k, m[k]))
	}
	return strings.Join(parts, ", ")
}

// restrict limits the named targets' painting to tiles of the source maps.
func (p *painter) restrict(targets, sources []string) {
	for _, n := range targets {
		t := p.tgts[n]
		if t == nil {
			continue
		}
		t.allow = map[int32]bool{}
		t.allowL = nil
		for _, s := range sources {
			if si, ok := p.idx[s]; ok {
				t.allow[int32(si)] = true
				t.allowL = append(t.allowL, int32(si))
			}
		}
		if len(t.allowL) == 0 {
			t.allow = nil
		}
	}
}
