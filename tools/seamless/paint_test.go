package main

import (
	"image"
	"image/color"
	"testing"

	"github.com/kivutar/goro/res"
)

func solidTex(c color.RGBA) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for i := 0; i < 64; i++ {
		img.SetRGBA(i%8, i/8, c)
	}
	return img
}

// srcGND is a 2-cell-per-tile ground: grass on the west half, a road
// column, rock on the east quarter.
func srcGND(tw, th int) *res.GND {
	g := &res.GND{Width: tw, Height: th, Textures: []string{"grass01.bmp", "rock01.bmp", "road01.bmp"}, Lightmaps: []res.GNDLightmap{{}}}
	for k := 0; k < 3; k++ {
		g.Surfaces = append(g.Surfaces, res.GNDSurface{U: [4]float32{0, 1, 0, 1}, V: [4]float32{0, 0, 1, 1}, TextureID: k, Color: color.RGBA{255, 255, 255, 255}})
	}
	for ty := 0; ty < th; ty++ {
		for tx := 0; tx < tw; tx++ {
			top := 0
			switch {
			case tx >= tw*3/4:
				top = 1
			case tx == tw/2:
				top = 2
			}
			g.Cells = append(g.Cells, res.GNDCell{Top: top, Front: -1, Right: -1})
		}
	}
	return g
}

func paintWorld(t *testing.T) (*painter, *MapInfo, *MapInfo) {
	t.Helper()
	src, tgt := box("src", 40, 40), box("tgt", 40, 40)
	// a steep slope on the target's east part, a road along its middle row
	for y := 0; y < 40; y++ {
		for x := 26; x < 40; x++ {
			tgt.Height[y*40+x] = float32(2 * (x - 26))
		}
	}
	tgt.Road = map[int]bool{}
	for x := 0; x < 24; x++ {
		for y := 19; y <= 21; y++ {
			tgt.Road[y*40+x] = true
		}
	}
	w := &World{Maps: map[string]*MapInfo{"src": src, "tgt": tgt}, Pos: map[string]Pt{"src": {0, 0}, "tgt": {40, 0}},
		Component: map[string]int{"src": 0, "tgt": 0}, Z: map[string]float64{}, Components: [][]string{{"src", "tgt"}}}
	tc := &texCache{imgs: map[string]image.Image{
		"grass01.bmp": solidTex(color.RGBA{60, 140, 50, 255}),
		"rock01.bmp":  solidTex(color.RGBA{120, 110, 100, 255}),
		"road01.bmp":  solidTex(color.RGBA{150, 120, 80, 255}),
	}}
	p := newPainter(w, tc)
	p.addSource(src, srcGND(20, 20), nil)
	p.addTarget(tgt, "new", nil, false, "")
	return p, src, tgt
}

func TestPaintEveryTileValid(t *testing.T) {
	p, _, tgt := paintWorld(t)
	p.run()
	tg := p.tgts["tgt"]
	if p.stats.Unpainted != 0 {
		t.Fatalf("%d tiles unpainted", p.stats.Unpainted)
	}
	for i := range tg.want {
		r := tg.assign[i]
		if !p.valid(r) {
			t.Fatalf("tile %d: invalid source %+v", i, r)
		}
		s := p.maps[r.m]
		sf := s.surf[s.top[int(r.y)*s.tw+int(r.x)]]
		if sf.TextureID < 0 || sf.TextureID >= len(s.tex) {
			t.Fatalf("tile %d: texture id %d out of range", i, sf.TextureID)
		}
	}
	_ = tgt
}

func TestPaintSlopeRockAndRoad(t *testing.T) {
	p, _, tgt := paintWorld(t)
	p.run()
	tg := p.tgts["tgt"]
	steep, onRock, road, onRoad := 0, 0, 0, 0
	for i := range tg.want {
		tx, ty := i%tg.tw, i/tg.tw
		s := p.maps[tg.assign[i].m]
		sc := s.cls[int(tg.assign[i].y)*s.tw+int(tg.assign[i].x)]
		if tileSlope(tgt, tx, ty) > paintRockSlope {
			steep++
			if sc == clsRock {
				onRock++
			}
		}
		if tg.cls[i] == clsRoad {
			road++
			if sc == clsRoad {
				onRoad++
			}
		}
	}
	if steep == 0 || onRock != steep {
		t.Fatalf("steep tiles on rock %d/%d", onRock, steep)
	}
	if road == 0 || onRoad*10 < road*9 {
		t.Fatalf("road tiles on road texture %d/%d", onRoad, road)
	}
}

func TestPaintRestrictSources(t *testing.T) {
	p, _, _ := paintWorld(t)
	other := box("other", 40, 40)
	p.w.Maps["other"], p.w.Pos["other"], p.w.Component["other"] = other, Pt{80, 0}, 0
	p.addSource(other, srcGND(20, 20), nil)
	p.restrict([]string{"tgt"}, []string{"other"})
	p.run()
	tg := p.tgts["tgt"]
	oi := int32(p.idx["other"])
	for i := range tg.want {
		if tg.assign[i].m != oi {
			t.Fatalf("tile %d painted from map %d, want only %d", i, tg.assign[i].m, oi)
		}
	}
}

func TestWallBlocksGuardCorridor(t *testing.T) {
	m := box("f", 60, 60)
	// a corridor 6 wide (x 27..32) to the north edge, the rest blocked near it
	for y := 40; y < 60; y++ {
		for x := 0; x < 60; x++ {
			if x < 27 || x > 32 {
				m.Walk[y*60+x] = 0
			}
		}
	}
	w := &World{Maps: map[string]*MapInfo{"f": m}, Pos: map[string]Pt{"f": {}}, Component: map[string]int{"f": 0}, Z: map[string]float64{}}
	p := &PlanFile{Entries: []PlanEntry{{ID: "W", Type: "walls", Guards: []GuardSpec{{Map: "f", NPC: "g", X: 30, Y: 48}}}}}
	res := []PlanResult{{ID: "W"}}
	walledMaps = map[string]bool{}
	applyWalls(p, res, w)
	gw := res[0].Feature.([]GuardWall)
	if len(gw) != 1 || !gw[0].Blocked || gw[0].Models == 0 {
		t.Fatalf("wall %+v", gw)
	}
	if reachEdge(m, Pt{30, 30}, "N", 3, 0, 59) {
		t.Fatal("the edge is still reachable")
	}
}

func TestBridgeDeckWalkable(t *testing.T) {
	m := box("b", 40, 40)
	for y := 15; y < 25; y++ { // a ravine
		for x := 0; x < 40; x++ {
			m.Walk[y*40+x], m.Height[y*40+x] = 0, -8
		}
	}
	m.Hidden = map[int]bool{}
	w := &World{Maps: map[string]*MapInfo{"b": m}, Pos: map[string]Pt{"b": {}}, Component: map[string]int{"b": 0}, Z: map[string]float64{"b": 0}}
	p := &PlanFile{Entries: []PlanEntry{{ID: "B", Type: "bridge", Bridge: &BridgeSpec{Map: "b", From: Pt{20, 12}, To: Pt{20, 28}, Width: 5}}}}
	res := []PlanResult{{ID: "B"}}
	applyBridges(p, res, w)
	j := valleyJoin{maps: []string{"b"}, from: Pt{20, 5}, to: Pt{20, 35}, width: 5}
	if pc := checkJoin(w, map[string]float64{}, j); !pc.Found || pc.MaxStep > 0.5 {
		t.Fatalf("bridge not walkable: %+v", pc)
	}
	if br := res[0].Feature.(BridgeResult); len(br.Models) < 3 || len(m.Decor) == 0 {
		t.Fatalf("bridge models %+v", br)
	}
}

func TestVillageKeepsPath(t *testing.T) {
	m := box("v", 60, 80)
	for y := 0; y < 80; y++ {
		for x := 0; x < 60; x++ {
			if x < 5 || x > 54 {
				m.Walk[y*60+x] = 0
			}
		}
	}
	m.Hidden = map[int]bool{}
	w := &World{Maps: map[string]*MapInfo{"v": m}, Pos: map[string]Pt{"v": {}}, Component: map[string]int{"v": 0}, Z: map[string]float64{"v": 0}}
	ds := &DecorSpec{Map: "v", Style: "village", Count: 12, Path: 6, Models: []ModelDef{{Name: "house", W: 9, D: 7, H: 8, Kind: "house"}, {Name: "jar", W: 1, D: 1, H: 1, Kind: "prop"}}}
	p := &PlanFile{Entries: []PlanEntry{{ID: "D", Type: "decorate", Decor: ds}}}
	res := []PlanResult{{ID: "D"}}
	applyDecor(p, res, w)
	dr := res[0].Feature.(DecorResult)
	if dr.Models["house"] == 0 {
		t.Fatalf("no houses: %+v", dr.Models)
	}
	j := valleyJoin{maps: []string{"v"}, from: Pt{30, 1}, to: Pt{30, 78}, width: 6}
	if pc := checkJoin(w, map[string]float64{}, j); !pc.Found {
		t.Fatal("the village path is blocked")
	}
}

func TestFillWaterAndMountain(t *testing.T) {
	a := box("a", 30, 60)
	nm := &MapInfo{Name: "void", Class: "fill", W: 40, H: 60, HasGAT: true, Walk: make([]byte, 2400), Height: make([]float32, 2400), Hidden: map[int]bool{}}
	vf := &VoidFill{Name: "void", W: 40, H: 60, Cells: 2400, Neighbours: []string{"a"}}
	for y := 0; y < 60; y++ {
		vf.Edge = append(vf.Edge, voidEdge{at: Pt{30, y}, m: "a", cell: Pt{29, y}})
	}
	nm.Fill = vf
	w := &World{Maps: map[string]*MapInfo{"a": a, "void": nm}, Pos: map[string]Pt{"a": {0, 0}, "void": {30, 0}},
		Component: map[string]int{"a": 0, "void": 0}, Z: map[string]float64{}, Components: [][]string{{"a", "void"}}}
	p := &PlanFile{Entries: []PlanEntry{{ID: "F", Type: "fill_style", Fill: &FillSpec{Match: []string{"a"}, Style: "water", Shore: 3, Mountain: "a", MountainR: 8, MountainH: 20}}}}
	res := []PlanResult{{ID: "F"}}
	applyFillStyles(p, res, w, map[string]float64{})
	fr := res[0].Feature.(FillStyleResult)
	if fr.Water == 0 || fr.Mountain == 0 || nm.Fill.WaterLevel == nil || nm.Walkable != 0 {
		t.Fatalf("fill %+v", fr)
	}
	// far from the mountain the patch is water below the level
	if c := 30*40 + 35; nm.Water[c] == 0 || float64(nm.Height[c]) >= *nm.Fill.WaterLevel {
		t.Fatalf("cell %d not water: h %.2f", c, nm.Height[c])
	}
}

// seal closes a step left on a seam line (a corner seam moved cells after
// the blend) half from each side, tapered into both maps.
func TestSealClosesStep(t *testing.T) {
	a, b := box("a", 100, 100), box("b", 100, 100)
	w := BuildWorld(map[string]*MapInfo{"a": a, "b": b}, pairWarps("a", "b", 0), 10, "a")
	g, ok := pairSeam(w, "a", "b")
	if !ok {
		t.Fatal("no overlap")
	}
	z := map[string]float64{"a": 0, "b": 0}
	for i := range b.Height {
		b.Height[i] = 1.5
	}
	if p := g.profile(w, z); p.MaxStep < 1.4 {
		t.Fatalf("before %+v", p)
	}
	g.seal(w, z, 6)
	if p := g.profile(w, z); p.MaxStep > 0.05 || p.MaxSlope > 0.5 {
		t.Fatalf("after %+v", p)
	}
}

// t426u: a portal cluster opens a plaza, lays a road to it, and every pad is reachable by A*
func TestPortalClusterReachable(t *testing.T) {
	m := box("g", 120, 120)
	for y := 35; y < 90; y++ { // a blocked rough block around the plaza site
		for x := 35; x < 90; x++ {
			i := y*120 + x
			m.Walk[i], m.Height[i] = 0, float32((x*7+y*3)%5)
		}
	}
	m.Hidden = map[int]bool{}
	w := &World{Maps: map[string]*MapInfo{"g": m}, Pos: map[string]Pt{"g": {}}, Component: map[string]int{"g": 0}, Z: map[string]float64{"g": 0}}
	gate := []ModelDef{{Name: "gate", W: 6, D: 4, H: 8}, {Name: "tower", W: 3, D: 3, H: 10}, {Name: "tower", W: 3, D: 3, H: 10}}
	var pads []PadSpec
	for i := 1; i <= 5; i++ {
		pads = append(pads, PadSpec{Name: "cas0" + string(rune('0'+i)), Dst: "cas", DX: 10, DY: 10})
	}
	p := &PlanFile{Entries: []PlanEntry{{ID: "C", Type: "portal_cluster", Cluster: &ClusterSpec{Map: "g", From: Pt{10, 10}, Center: Pt{62, 62}, Radius: 8, Ring: 7, Road: 5, Gate: gate, Pads: pads}}}}
	res := []PlanResult{{ID: "C"}}
	if fail := applyClusters(p, res, w, map[string]float64{}); fail != 0 {
		t.Fatalf("%d pads unreachable: %s", fail, res[0].Detail)
	}
	cr := res[0].Feature.(ClusterResult)
	if len(cr.Pads) != 5 || cr.Models != 15 || cr.Opened == 0 {
		t.Fatalf("cluster %+v", cr)
	}
	seen := map[Pt]bool{}
	for _, pd := range cr.Pads {
		if seen[pd.At] {
			t.Fatalf("two pads on %v", pd.At)
		}
		seen[pd.At] = true
		if !pd.Path.Found || pd.Path.MaxStep > 1.0 {
			t.Errorf("%s pad %v: %+v", pd.Name, pd.At, pd.Path)
		}
		if m.Walk[pd.At.Y*120+pd.At.X] == 0 || m.Walk[pd.Arrival.Y*120+pd.Arrival.X] == 0 {
			t.Errorf("%s pad %v or arrival %v blocked", pd.Name, pd.At, pd.Arrival)
		}
	}
	gates := 0
	for _, d := range m.Decor {
		if d.Kind == "gate" {
			gates++
		}
	}
	if gates != 15 {
		t.Fatalf("%d gate models in Decor", gates)
	}
	if ws := clusterWarps(cr); len(ws) != 5 {
		t.Fatalf("warps %v", ws)
	}
}

// t427u: the walls of a valley that reaches a seam on both maps, shifted
// along the seam, are paired by side and joined across the band; the
// crossing still walks
func TestCliffMatchJoinsWalls(t *testing.T) {
	valley := func(name string, y0, y1 int) *MapInfo {
		m := box(name, 100, 100)
		for y := 0; y < 100; y++ {
			for x := 0; x < 100; x++ {
				i := y*100 + x
				if y < y0 || y > y1 {
					m.Walk[i], m.Height[i] = 0, 8
				}
			}
		}
		m.Hidden = map[int]bool{}
		return m
	}
	a, b := valley("a", 40, 55), valley("b", 50, 65)
	w := BuildWorld(map[string]*MapInfo{"a": a, "b": b}, pairWarps("a", "b", 0), 10, "a")
	z := map[string]float64{"a": 0, "b": 0}
	rep := matchCliffs(w, z)
	if rep.Seams != 1 || len(rep.Results) != 1 {
		t.Fatalf("seams %+v", rep)
	}
	r := rep.Results[0]
	if len(r.Pairs) != 2 || r.Reverted || r.Cells == 0 {
		t.Fatalf("%+v", r)
	}
	sides := map[string]bool{}
	for _, p := range r.Pairs {
		sides[p.Side] = true
		if !p.Ok || p.A.Kind != "edge" || p.Shift != 10 {
			t.Errorf("pair %+v", p)
		}
	}
	if !sides["low"] || !sides["high"] {
		t.Fatalf("sides %v", sides)
	}
	if !r.After.Found || r.After.MaxStep > cliffStepTol {
		t.Fatalf("walk after %+v", r.After)
	}
	// on the seam line the floor sits between the two maps' floors
	g, _ := pairSeam(w, "a", "b")
	floor := 0
	for tt := g.t0; tt <= g.t1; tt++ {
		if g.walk(w, g.a, g.line, tt) || g.walk(w, g.b, g.line, tt) {
			floor++
		}
	}
	if floor < 10 || floor > 22 {
		t.Fatalf("%d floor cells on the line", floor)
	}
}
