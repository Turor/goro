package main

import "testing"

// paddedField is a GAT with a flat unwalkable rim and authored terrain
// inside it. rise cells on the east and west of the walkable deck are
// unwalkable cliff faces (height differs from the pad).
func paddedField(name string, w, h, padW, padE, padS, padN int, floor float32) *MapInfo {
	m := box(name, w, h)
	for i := range m.Walk {
		m.Walk[i] = 0
		m.Height[i] = 0 // pad fill
	}
	for y := padS; y < h-padN; y++ {
		for x := padW; x < w-padE; x++ {
			i := y*w + x
			m.Height[i] = floor
			// deck is walkable except a 2-cell cliff face on the east and west
			if x == padW || x == w-padE-1 {
				m.Height[i] = floor + 8
				m.Walk[i] = 0
			} else {
				m.Walk[i] = 1
			}
		}
	}
	return m
}

func TestDetectDrawnBox(t *testing.T) {
	m := paddedField("a", 80, 60, 8, 5, 3, 4, 6)
	d := detectDrawnBox(m)
	if d.West != 8 || d.East != 80-1-5 || d.South != 3 || d.North != 60-1-4 {
		t.Fatalf("drawn %+v want W8 E74 S3 N55", d)
	}
	if d.PadW != 8 || d.PadE != 5 || d.PadS != 3 || d.PadN != 4 {
		t.Fatalf("pad %+v", d)
	}
	// flatten-artifact cells on the GAT rim stay padding even if their
	// (flattened) height now matches the interior.
	m2 := paddedField("b", 40, 40, 4, 4, 4, 4, 2)
	m2.Flattened = map[int]float32{}
	for y := 0; y < 40; y++ {
		for x := 0; x < 4; x++ {
			i := y*40 + x
			m2.Height[i] = 2
			m2.Flattened[i] = 20
		}
	}
	d2 := detectDrawnBox(m2)
	if d2.West != 4 {
		t.Fatalf("flattened rim counted as drawn: %+v", d2)
	}
}

func TestDrawnEdgeAbutAndShift(t *testing.T) {
	// A has 6 cells of east padding, B has 10 of west padding. A ridge
	// (walkable deck interrupted by a high wall band) sits at y=20-29 on A
	// and y=25-34 on B, so the correspondence shift should be -5.
	a := paddedField("a", 100, 80, 2, 6, 2, 2, 4)
	b := paddedField("b", 100, 80, 10, 2, 2, 2, 4)
	for y := 20; y <= 29; y++ {
		for x := 3; x <= 93; x++ {
			if a.Walk[y*100+x] != 0 {
				a.Height[y*100+x] = 12
			}
		}
	}
	for y := 25; y <= 34; y++ {
		for x := 11; x <= 97; x++ {
			if b.Walk[y*100+x] != 0 {
				b.Height[y*100+x] = 12
			}
		}
	}
	// portals still sit near the GAT rim, both at y=50, so portal tiling
	// would use Offset (97, 0) with pairWarps (A x=98, B x=1).
	ws := pairWarps("a", "b", 0)
	maps := map[string]*MapInfo{"a": a, "b": b}
	portal := BuildWorldOpts(maps, ws, 10, "a", Options{Tiling: "portal"})
	if portal.Pos["b"] != (Pt{97, 0}) && portal.Pairs[0].Offset != (Pt{97, 0}) {
		t.Logf("portal offset %v posB %v (pairWarps convention)", portal.Pairs[0].Offset, portal.Pos["b"])
	}
	if portal.Pairs[0].Offset.X != 97 || portal.Pairs[0].Offset.Y != 0 {
		t.Fatalf("portal offset %+v want (97,0)", portal.Pairs[0].Offset)
	}

	edge := BuildWorldOpts(maps, ws, 10, "a", Options{Tiling: "drawn_edge"})
	off := edge.Pairs[0].Offset
	// A drawn east = 100-1-6 = 93; B drawn west = 10; axial = 93+1-10 = 84
	if off.X != 84 {
		t.Fatalf("axial offset %v want 84 (abut drawn edges)", off)
	}
	// portals both at y=50 stay on the same world row (not the ridge shift)
	if off.Y != 0 {
		t.Fatalf("portal plane Y %v want 0", off)
	}
	if edge.Pos["b"] != off {
		t.Fatalf("pos B %v want %v", edge.Pos["b"], off)
	}
	wa := edge.Pos["a"].Add(edge.Crossings[0].PortalA)
	wb := edge.Pos["b"].Add(edge.Crossings[0].PortalB)
	// A portal (98,50), B portal (1,50), posB (84,0) => world B (85,50)
	// dist from (98,50) to (85,50) = 13, same Y
	if edge.Crossings[0].PortalGap < 12.5 || edge.Crossings[0].PortalGap > 13.5 {
		t.Fatalf("portal gap %.2f world A %v B %v, want 13", edge.Crossings[0].PortalGap, wa, wb)
	}
	if wa.Y != wb.Y {
		t.Fatalf("portals not on the same Y: A %v B %v", wa, wb)
	}
	if len(edge.PortalGaps) != 1 || edge.PortalGaps[0].Dist != edge.Crossings[0].PortalGap {
		t.Fatalf("gaps %+v", edge.PortalGaps)
	}
	if edge.DrawnPairs[0].Gap != 0 {
		t.Fatalf("drawn gap %d want 0 (abut)", edge.DrawnPairs[0].Gap)
	}
}

func TestDrawnEdgePortalPlane(t *testing.T) {
	a := paddedField("a", 100, 80, 2, 6, 2, 2, 4)
	b := paddedField("b", 100, 80, 10, 2, 2, 2, 4)
	ws := []Warp{
		{ID: 0, Src: "a", X: 98, Y: 50, Dst: "b", DX: 5, DY: 40},
		{ID: 1, Src: "b", X: 1, Y: 40, Dst: "a", DX: 94, DY: 50},
	}
	w := BuildWorldOpts(map[string]*MapInfo{"a": a, "b": b}, ws, 10, "a", Options{Tiling: "drawn_edge"})
	off := w.Pairs[0].Offset
	if off != (Pt{84, 10}) {
		t.Fatalf("offset %+v want (84,10) (abut + same Y row)", off)
	}
	wa := w.Pos["a"].Add(Pt{98, 50})
	wb := w.Pos["b"].Add(Pt{1, 40})
	if wa.Y != wb.Y || wa.Y != 50 {
		t.Fatalf("shared row A %v B %v", wa, wb)
	}
}

func TestDrawnEdgeLoopGap(t *testing.T) {
	// a-b-d-c loop: a has 10 cells of east padding, b has 10 of west, so
	// a-b abuts at offset 80 while c-d (no pad) abuts at 100. Relax must
	// not overlap authored terrain; the leftover 20 cells of gap is a
	// future transition zone, not generated here.
	a := paddedField("a", 100, 100, 0, 10, 0, 0, 4)
	b := paddedField("b", 100, 100, 10, 0, 0, 0, 4)
	c := box("c", 100, 100)
	d := box("d", 100, 100)
	// paddedField with padW=0 treats the west cliff as the outer pad
	// height; force a walkable authored column at the GAT rim so the
	// west/south/north sides of a and the east of b count as drawn.
	for _, m := range []*MapInfo{a, b} {
		for y := 0; y < 100; y++ {
			if a == m {
				m.Walk[y*100+0] = 1
				m.Height[y*100+0] = 4
			}
			if b == m {
				m.Walk[y*100+99] = 1
				m.Height[y*100+99] = 4
			}
			m.Walk[0*100+y] = 1
			m.Height[0*100+y] = 4
			m.Walk[99*100+y] = 1
			m.Height[99*100+y] = 4
		}
	}
	ws := []Warp{
		{Src: "a", X: 98, Y: 50, Dst: "b", DX: 5, DY: 50}, {Src: "b", X: 1, Y: 50, Dst: "a", DX: 94, DY: 50},
		{Src: "a", X: 50, Y: 98, Dst: "c", DX: 50, DY: 5}, {Src: "c", X: 50, Y: 1, Dst: "a", DX: 50, DY: 94},
		{Src: "b", X: 50, Y: 98, Dst: "d", DX: 50, DY: 5}, {Src: "d", X: 50, Y: 1, Dst: "b", DX: 50, DY: 94},
		{Src: "c", X: 98, Y: 50, Dst: "d", DX: 5, DY: 50}, {Src: "d", X: 1, Y: 50, Dst: "c", DX: 94, DY: 50},
	}
	for i := range ws {
		ws[i].ID = i
	}
	w := BuildWorldOpts(map[string]*MapInfo{"a": a, "b": b, "c": c, "d": d}, ws, 10, "a", Options{Tiling: "drawn_edge"})
	var gaps, trans, overlaps int
	for _, p := range w.DrawnPairs {
		if p.Gap < 0 {
			overlaps++
		}
		if p.Transition > 0 {
			trans += p.Transition
		}
		if (p.A == "a" && p.B == "b") || (p.A == "c" && p.B == "d") || (p.A == "a" && p.B == "c") || (p.A == "b" && p.B == "d") {
			gaps += max(0, p.Gap)
		}
		t.Logf("%s-%s side %s off %v gap %d axis %.1f loop %v", p.A, p.B, p.SideA, p.Offset, p.Gap, p.AxisErr, p.Loop)
	}
	// tree edges abut (gap 0). The 20-cell shortfall lands on the loop
	// edge as an overlap, reported as a conflict, not stretched into a
	// multi-thousand-cell transition on some other seam.
	if overlaps != 1 {
		t.Fatalf("loop overlaps: %d want 1 (the closing edge)", overlaps)
	}
	if gaps != 0 {
		t.Fatalf("tree-edge drawn gaps sum %d want 0 (abut)", gaps)
	}
	found := false
	for _, c := range w.DrawnConflicts {
		if c.Kind == "drawn overlap" && c.Residual == 20 {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing 20-cell loop overlap conflict: %+v", w.DrawnConflicts)
	}
}

func TestDrawnEdgeDefaultIsPortal(t *testing.T) {
	maps := map[string]*MapInfo{"a": box("a", 100, 100), "b": box("b", 100, 100)}
	w := BuildWorld(maps, pairWarps("a", "b", 0), 10, "a")
	if w.Tiling != "portal" {
		t.Fatalf("tiling %q", w.Tiling)
	}
	if w.Pairs[0].Offset != (Pt{97, 0}) {
		t.Fatalf("offset %+v", w.Pairs[0].Offset)
	}
}

func TestDrawnEdgeAbutHasZeroGapCells(t *testing.T) {
	// Two padded fields whose authored edges must share a boundary: no
	// world cell between them, and no unhidden padding halo after placement.
	a := paddedField("a", 80, 60, 4, 3, 2, 2, 6)
	b := paddedField("b", 80, 60, 5, 2, 2, 2, 6)
	ws := pairWarps("a", "b", 0)
	maps := map[string]*MapInfo{"a": a, "b": b}
	w := BuildWorldOpts(maps, ws, 10, "a", Options{Tiling: "drawn_edge"})
	if w.Tiling != "drawn_edge" {
		t.Fatalf("tiling %s", w.Tiling)
	}
	var p *Pair
	for _, pp := range w.Pairs {
		if (pp.A == "a" && pp.B == "b") || (pp.A == "b" && pp.B == "a") {
			p = pp
			break
		}
	}
	if p == nil {
		t.Fatal("missing pair")
	}
	if !p.TreeEdge {
		t.Fatal("expected a tree edge")
	}
	g, side, ok := drawnSeamGap(w, p)
	if !ok {
		t.Fatal("drawnSeamGap failed")
	}
	if g != 0 {
		t.Fatalf("drawn gap %d on %s, want 0 (edges should abut)", g, side)
	}
	hideDrawnPadding(w)
	// padding rims must be hidden so they do not render as a 1-2 cell halo
	da := w.Drawn["a"]
	if !a.Hidden[0*a.W+0] && da.West > 0 {
		t.Fatalf("west pad of a should be hidden (drawn west %d)", da.West)
	}
	if v := authoredAbutGap(w, p); v != 0 {
		t.Fatalf("authored abut still has %d void cells between drawn edges", v)
	}
	// a 1- or 2-cell placement error (inclusive/exclusive or GND tile
	// rounding) would open a void here
	pa, pb := w.Pos["a"], w.Pos["b"]
	da, db := w.Drawn["a"], w.Drawn["b"]
	switch side {
	case East:
		if pb.X+db.West != pa.X+da.East+1 {
			t.Fatalf("east abut %d vs %d", pb.X+db.West, pa.X+da.East+1)
		}
	case West:
		if pa.X+da.West != pb.X+db.East+1 {
			t.Fatalf("west abut")
		}
	}
}

func authoredAbutGap(w *World, p *Pair) int {
	g, side, ok := drawnSeamGap(w, p)
	if !ok {
		return -1
	}
	da, db := w.Drawn[p.A], w.Drawn[p.B]
	pa, pb := w.Pos[p.A], w.Pos[p.B]
	// last unhidden cell of A toward the seam, first unhidden of B
	lastA, firstB := 0, 0
	switch side {
	case East:
		lastA, firstB = pa.X+da.East, pb.X+db.West
	case West:
		lastA, firstB = pb.X+db.East, pa.X+da.West
	case North:
		lastA, firstB = pa.Y+da.North, pb.Y+db.South
	case South:
		lastA, firstB = pb.Y+db.North, pa.Y+da.South
	}
	gap := firstB - lastA - 1
	if gap < 0 {
		return 0
	}
	if g != gap {
		return gap
	}
	return gap
}

// t483u: a drawn connector abuts the neighbours' drawn edges, not their
// walkable boxes, and spans the overlap of their drawn widths.
func TestGapRectDrawnAbutsDrawnEdges(t *testing.T) {
	// near: 120x100 with a 10-cell flat rim north and west
	near := paddedField("near", 120, 100, 10, 0, 0, 10, 4)
	far := paddedField("far", 80, 100, 0, 0, 10, 0, 4)
	// near's drawn box is x 10..119, y 0..89; far is placed 25 cells above
	// near's drawn edge (origin 115 in near's frame), x offset 30
	off := Pt{30, 115}
	rect, ok := gapRectDrawn(near, far, off, North)
	if !ok {
		t.Fatal("no rect")
	}
	// far's drawn south is its row 10 -> near-frame y 125; near's drawn north 89
	if rect.Y0 != 90 || rect.Y1 != 124 {
		t.Fatalf("rows %d..%d want 90..124 (abut both drawn edges)", rect.Y0, rect.Y1)
	}
	if rect.X0 != 30 || rect.X1 != 109 {
		t.Fatalf("cols %d..%d want 30..109 (overlap of the drawn widths)", rect.X0, rect.X1)
	}
	// a gap under 19 cells leaves no field
	if _, ok := gapRectDrawn(near, far, Pt{30, 95}, North); ok {
		t.Fatal("a 15-cell drawn gap must not make a field")
	}
	// a map that counts as fully drawn keeps its rim
	near.FullDrawn = true
	if d := detectDrawnBox(near); d.West != 0 || d.North != 99 {
		t.Fatalf("FullDrawn box %+v", d)
	}
}

func TestResizeDrawnConnectorsFollowsSolvedLayout(t *testing.T) {
	// two fields on a column; the connector is first sized for a 60-cell
	// walkable gap but the solved layout leaves 30 cells between the drawn edges
	a := paddedField("a", 100, 100, 0, 0, 0, 0, 4)
	b := paddedField("b", 100, 100, 0, 0, 0, 0, 4)
	nm := &MapInfo{Name: "c", Class: "field", W: 100, H: 60, HasGAT: true, Walk: make([]byte, 6000), Height: make([]float32, 6000)}
	nm.BBox = Rect{0, 0, 99, 59}
	maps := map[string]*MapInfo{"a": a, "b": b, "c": nm}
	links := []Link{
		{ID: "t-1a", A: "c", B: "a", Offset: Pt{0, -100}},
		{ID: "t-1b", A: "c", B: "b", Offset: Pt{0, 60}},
		{ID: "t-2", A: "a", B: "b", Offset: Pt{0, 130}}, // the solved relation: 30 cells apart
	}
	sides := map[string]connSide{"c": {Near: "a", Far: "b", Side: North, Drawn: true}}
	build := func(l []Link) *World {
		return BuildWorldOpts(maps, nil, 0, "", Options{Links: l, Tiling: "drawn_edge"})
	}
	notes := resizeDrawnConnectors(maps, []*MapInfo{nm}, sides, links, nil, build)
	if nm.H != 30 || nm.W != 98 {
		t.Fatalf("connector %dx%d want 98x30 (%v)", nm.W, nm.H, notes)
	}
	if nm.Hidden != nil {
		t.Fatal("stale hidden marks kept")
	}
	if links[0].Offset != (Pt{-1, -100}) || links[1].Offset != (Pt{-1, 30}) {
		t.Fatalf("links %+v", links)
	}
}

// t483u: a loop's closure error lands where the tree puts it; a closing edge
// that would overlap authored terrain by more than drawnOverlapMax is moved
// to another seam of the loop, where it opens a gap instead.
func TestDrawnEdgeTreeMovesBigOverlap(t *testing.T) {
	const W, H = 400, 100
	rim := func(m *MapInfo, west, east bool) {
		for y := 0; y < H; y++ {
			if west {
				m.Walk[y*W] = 1
				m.Height[y*W] = 4
			}
			if east {
				m.Walk[y*W+W-1] = 1
				m.Height[y*W+W-1] = 4
			}
		}
		for x := 0; x < W; x++ {
			m.Walk[x] = 1
			m.Height[x] = 4
			m.Walk[(H-1)*W+x] = 1
			m.Height[(H-1)*W+x] = 4
		}
	}
	// a has 120 cells of east padding, b 120 of west: a-b abuts at 160 while
	// c-d (no padding) abuts at 400, a 240-cell closure error
	a := paddedField("a", W, H, 0, 120, 0, 0, 4)
	b := paddedField("b", W, H, 120, 0, 0, 0, 4)
	c, d := box("c", W, H), box("d", W, H)
	rim(a, true, false)
	rim(b, false, true)
	ws := []Warp{
		{Src: "a", X: W - 122, Y: 50, Dst: "b", DX: 125, DY: 50}, {Src: "b", X: 121, Y: 50, Dst: "a", DX: W - 126, DY: 50},
		{Src: "a", X: 200, Y: 98, Dst: "c", DX: 200, DY: 5}, {Src: "c", X: 200, Y: 1, Dst: "a", DX: 200, DY: 94},
		{Src: "b", X: 200, Y: 98, Dst: "d", DX: 200, DY: 5}, {Src: "d", X: 200, Y: 1, Dst: "b", DX: 200, DY: 94},
		{Src: "c", X: W - 2, Y: 50, Dst: "d", DX: 5, DY: 50}, {Src: "d", X: 1, Y: 50, Dst: "c", DX: W - 6, DY: 50},
	}
	for i := range ws {
		ws[i].ID = i
	}
	w := BuildWorldOpts(map[string]*MapInfo{"a": a, "b": b, "c": c, "d": d}, ws, 10, "a", Options{Tiling: "drawn_edge"})
	big := 0
	for _, p := range w.DrawnPairs {
		t.Logf("%s-%s gap %d loop %v", p.A, p.B, p.Gap, p.Loop)
		if p.Gap < -drawnOverlapMax {
			big++
		}
	}
	if big != 0 {
		t.Fatalf("%d seams overlap authored terrain by more than %d cells; the closure error should sit on a gap", big, drawnOverlapMax)
	}
}
