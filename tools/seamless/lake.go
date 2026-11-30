package main

import (
	"math"
	"sort"
)

// lake: a valley connector turned into a lake with a bridge (t410u, "Payon
// field 12 should be a bridge across the lake connecting the two zones").
// The carved channel stays the one walkable strip, the bridge deck; every
// other cell of the field is water at one level (or the shore rows next to
// the two maps it joins, which slope from their edge down to the water).
// The bridge is reported as client models (a Payon wooden bridge, ends and
// middle pieces like pay_fild04's) and drawn as boxes in the viewer.

// LakeResult is the lake and bridge of one connector field.
type LakeResult struct {
	Map        string        `json:"map"`
	Level      float64       `json:"water_level"` // local cells (up positive), the world level adds the map's z
	Bed        float64       `json:"lake_bed"`
	Water      int           `json:"water_cells"`
	Shore      int           `json:"shore_rows"`
	Deck       int           `json:"deck_cells"`
	DeckWidth  [2]int        `json:"deck_width"` // narrowest and widest row of the deck over the water
	DeckLow    float64       `json:"deck_low"`   // lowest deck cell over the water (local)
	Clearance  float64       `json:"clearance"`  // deck_low - water_level
	MaxDeckRow float64       `json:"max_deck_step"`
	Models     []BridgeModel `json:"bridge_models"` // client edit list (RSW models to add)
	Boxes      int           `json:"viewer_boxes"`
}

// BridgeModel is one RSW model to add in the client.
type BridgeModel struct {
	Name  string  `json:"name"`
	X     float64 `json:"x"` // GAT cells of the field, north-up
	Y     float64 `json:"y"`
	Z     float64 `json:"z"` // deck height (local cells)
	Rot   float64 `json:"rot_y"`
	Scale float64 `json:"scale"`
}

const (
	bridgeEnd = "외부소품\\나무다리.rsm"   // Payon wooden bridge end (pay_fild04)
	bridgeMid = "외부소품\\나무다리중간.rsm" // its middle piece, about every 5.5 cells
)

// makeLake turns nm (a carved valley connector, sd the side Far lies on
// from Near) into a lake crossed by the carved channel. ramp holds the
// field's heights before the banks were raised (the ramp between the two
// edges); shore is the number of rows next to each joined edge that slope
// down to the water.
func makeLake(nm *MapInfo, sd Side, ramp []float32, shore int) *LakeResult {
	W, H := nm.W, nm.H
	ns := sd == North || sd == South
	along := func(x, y int) (int, int) { // (position along the bridge, its length)
		if ns {
			return y, H
		}
		return x, W
	}
	edgeDist := func(x, y int) int {
		p, n := along(x, y)
		return min(p, n-1-p)
	}
	lr := &LakeResult{Map: nm.Name, Shore: shore}
	// the deck over the water: its lowest cell sets the level
	low := math.Inf(1)
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			i := y*W + x
			if nm.Walk[i] != 0 && edgeDist(x, y) >= shore {
				low = math.Min(low, float64(nm.Height[i]))
			}
		}
	}
	if math.IsInf(low, 1) {
		return nil
	}
	lr.Level = round2(low - 1.5)
	lr.Bed = round2(lr.Level - 3)
	lr.DeckLow = round2(low)
	lr.Clearance = round2(low - lr.Level)
	if nm.Water == nil {
		nm.Water = make([]byte, W*H)
	}
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			i := y*W + x
			if nm.Walk[i] != 0 {
				lr.Deck++
				continue
			}
			d := edgeDist(x, y)
			if d >= shore {
				nm.Height[i] = float32(lr.Bed)
				nm.Water[i] = 1
				lr.Water++
				continue
			}
			// shore: from the joined map's edge height down under the water
			t := float64(d) / float64(shore)
			t = t * t * (3 - 2*t)
			nm.Height[i] = float32(float64(ramp[i]) + (lr.Bed-float64(ramp[i]))*t)
			if float64(nm.Height[i]) < lr.Level-0.2 {
				nm.Water[i] = 1
				lr.Water++
			}
		}
	}
	// the deck's centre line, row by row along the bridge
	type row struct {
		p     int
		cx, h float64
		n     int
	}
	var rows []row
	n := H
	if !ns {
		n = W
	}
	lr.DeckWidth = [2]int{1 << 30, 0}
	for p := 0; p < n; p++ {
		var sx, sh float64
		k := 0
		cross := W
		if !ns {
			cross = H
		}
		for q := 0; q < cross; q++ {
			x, y := q, p
			if !ns {
				x, y = p, q
			}
			i := y*W + x
			if nm.Walk[i] == 0 {
				continue
			}
			sx += float64(q)
			sh += float64(nm.Height[i])
			k++
		}
		if k == 0 {
			continue
		}
		rows = append(rows, row{p, sx / float64(k), sh / float64(k), k})
		if p >= shore && p < n-shore {
			lr.DeckWidth[0], lr.DeckWidth[1] = min(lr.DeckWidth[0], k), max(lr.DeckWidth[1], k)
		}
	}
	for i := 1; i < len(rows); i++ {
		lr.MaxDeckRow = math.Max(lr.MaxDeckRow, math.Abs(rows[i].h-rows[i-1].h))
	}
	lr.MaxDeckRow = round2(lr.MaxDeckRow)
	// models over the water and shore: an end piece where the deck leaves
	// each shore, middle pieces every 5.5 cells between
	var span []row
	for _, r := range rows {
		if p := r.p; p >= shore/2 && p < n-shore/2 {
			span = append(span, r)
		}
	}
	if len(span) < 2 {
		return lr
	}
	rot := 90.0 // pay_fild04's north-south bridges
	if !ns {
		rot = 0
	}
	at := func(f float64) (float64, float64, float64) { // centre at along position f
		k := sort.Search(len(span), func(i int) bool { return float64(span[i].p) >= f })
		k = max(1, min(k, len(span)-1))
		a, b := span[k-1], span[k]
		t := 0.0
		if b.p != a.p {
			t = (f - float64(a.p)) / float64(b.p-a.p)
		}
		t = math.Max(0, math.Min(1, t))
		return a.cx + (b.cx-a.cx)*t, a.h + (b.h-a.h)*t, float64(b.n)
	}
	p0, p1 := float64(span[0].p)+2, float64(span[len(span)-1].p)-2
	add := func(name string, f float64) {
		c, h, _ := at(f)
		x, y := c, f
		if !ns {
			x, y = f, c
		}
		lr.Models = append(lr.Models, BridgeModel{name, round2(x + 0.5), round2(y + 0.5), round2(h), rot, 0.1})
	}
	add(bridgeEnd, p0)
	for f := p0 + 5.5; f < p1-3; f += 5.5 {
		add(bridgeMid, f)
	}
	add(bridgeEnd, p1)
	nm.Lake = lr
	bridgeBoxes(nm)
	return lr
}

// bridgeBoxes are the viewer's simplified bridge: a deck slab per 2 rows,
// a rail on both sides and piers down to the lake bed every 6 rows.
func bridgeBoxes(nm *MapInfo) [][7]float32 {
	lr := nm.Lake
	if lr == nil {
		return nil
	}
	W, H := nm.W, nm.H
	ns := true
	if len(lr.Models) >= 2 {
		ns = lr.Models[0].Rot == 90
	}
	n, cross := H, W
	if !ns {
		n, cross = W, H
	}
	var out [][7]float32
	p0, p1 := 0.0, float64(n)
	if len(lr.Models) >= 2 {
		if ns {
			p0, p1 = lr.Models[0].Y-3, lr.Models[len(lr.Models)-1].Y+3
		} else {
			p0, p1 = lr.Models[0].X-3, lr.Models[len(lr.Models)-1].X+3
		}
	}
	for p := 0; p+1 < n; p += 2 {
		if float64(p) < p0 || float64(p) > p1 {
			continue
		}
		var sx, sh float64
		k, lo, hi := 0, 1<<30, -1
		for q := 0; q < cross; q++ {
			x, y := q, p
			if !ns {
				x, y = p, q
			}
			if i := y*W + x; nm.Walk[i] != 0 {
				sx += float64(q)
				sh += float64(nm.Height[i])
				k++
				lo, hi = min(lo, q), max(hi, q)
			}
		}
		if k == 0 {
			continue
		}
		c, h := sx/float64(k)+0.5, sh/float64(k)
		wd := float64(hi-lo+1) + 1
		put := func(across, alongPos, z, wAcross, dAlong, ht float64) {
			x, y := across, alongPos
			ww, dd := wAcross, dAlong
			if !ns {
				x, y = alongPos, across
				ww, dd = dAlong, wAcross
			}
			out = append(out, [7]float32{float32(x), float32(y), float32(z), float32(ww), float32(dd), float32(ht), 0})
		}
		put(c, float64(p)+1, h-0.5, wd, 2, 0.5)   // deck
		put(c-wd/2, float64(p)+1, h, 0.4, 2, 1.2) // rails
		put(c+wd/2, float64(p)+1, h, 0.4, 2, 1.2)
		if p%6 == 0 && h-0.5 > lr.Bed {
			for _, s := range []float64{c - wd/2 + 0.5, c + wd/2 - 0.5} {
				put(s, float64(p)+1, lr.Bed, 0.8, 0.8, h-0.5-lr.Bed) // piers
			}
		}
	}
	lr.Boxes = len(out)
	return out
}

// settleLake keeps the lake one water level after the seam blend moved
// the field: the level sits 1.5 under the lowest deck cell over the water,
// the open water stays at least 3 deep and the shore is water wherever it
// lies under the level.
func settleLake(nm *MapInfo) {
	lr := nm.Lake
	W, H := nm.W, nm.H
	ns := len(lr.Models) == 0 || lr.Models[0].Rot == 90
	edgeDist := func(x, y int) int {
		if ns {
			return min(y, H-1-y)
		}
		return min(x, W-1-x)
	}
	low := math.Inf(1)
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			if i := y*W + x; nm.Walk[i] != 0 && edgeDist(x, y) >= lr.Shore {
				low = math.Min(low, float64(nm.Height[i]))
			}
		}
	}
	if math.IsInf(low, 1) {
		return
	}
	lr.Level = round2(low - 1.5)
	lr.Bed = round2(lr.Level - 3)
	lr.DeckLow, lr.Clearance = round2(low), round2(low-lr.Level)
	lr.Water = 0
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			i := y*W + x
			nm.Water[i] = 0
			if nm.Walk[i] != 0 {
				continue
			}
			if edgeDist(x, y) >= lr.Shore {
				nm.Height[i] = float32(math.Min(float64(nm.Height[i]), lr.Bed))
			}
			if float64(nm.Height[i]) < lr.Level-0.2 {
				nm.Water[i] = 1
				lr.Water++
			}
		}
	}
	for k := range lr.Models {
		md := &lr.Models[k]
		x, y := int(md.X), int(md.Y)
		if x >= 0 && y >= 0 && x < W && y < H {
			md.Z = round2(float64(nm.Height[y*W+x]))
		}
	}
	bridgeBoxes(nm)
}
