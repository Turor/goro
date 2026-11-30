package main

import (
	"fmt"
	"math"
	"strings"
)

// Castle gates (t426u): with gef_fild13 out of the seamless plan, the
// Britoniah castles (gefg_cas01-05) get a gate plaza on gef_fild07. A
// portal_cluster entry opens a flat plaza (road tiles) at Center, carves a
// road to it from From (the arrival a player walks in from, e.g. Geffen's
// west gate), puts one pad per portal on a ring around the plaza with a
// short spur, and stands the gate models behind each pad. A* checks every
// pad from From; the pads are the cells the server warps would sit on (the
// warp lines are documented in the report, not applied).

// ClusterSpec is a portal_cluster entry.
type ClusterSpec struct {
	Map    string     `yaml:"map"`
	From   Pt         `yaml:"from"`             // local cell the road starts at (an arrival)
	Center Pt         `yaml:"center"`           // plaza centre (local)
	Radius int        `yaml:"radius,omitempty"` // plaza radius (default 12)
	Ring   int        `yaml:"ring,omitempty"`   // pads sit Radius+Ring from the centre (default 7)
	Road   int        `yaml:"road,omitempty"`   // road width (default 6)
	Wind   float64    `yaml:"wind,omitempty"`
	Pads   []PadSpec  `yaml:"pads"`
	Gate   []ModelDef `yaml:"gate,omitempty"` // models behind each pad: first centred, the rest alternate left/right
}

// PadSpec is one portal pad: the destination warp and the vanilla warps it
// stands in for.
type PadSpec struct {
	Name     string   `yaml:"name"`
	Dst      string   `yaml:"dst"`
	DX       int      `yaml:"dx"`
	DY       int      `yaml:"dy"`
	Replaces []string `yaml:"replaces,omitempty"`
}

// ClusterResult reports a portal cluster.
type ClusterResult struct {
	Map    string      `json:"map"`
	Center Pt          `json:"center"`
	Plaza  int         `json:"plaza_cells"`
	Opened int         `json:"cells_opened"`
	Level  float64     `json:"plaza_height"`
	Road   CarveResult `json:"road"`
	Pads   []PadResult `json:"pads"`
	Models int         `json:"gate_models"`
}

// PadResult is one pad: where it is, the arrival cell in front of it (where
// the castle's exit warp should land) and the A* walk from the cluster's
// From cell.
type PadResult struct {
	Name     string    `json:"name"`
	At       Pt        `json:"at"`      // local cell of the warp
	Arrival  Pt        `json:"arrival"` // local cell 3 cells toward the plaza
	Dst      string    `json:"dst"`
	DX       int       `json:"dx"`
	DY       int       `json:"dy"`
	Replaces []string  `json:"replaces,omitempty"`
	Path     PathCheck `json:"path"`
}

// applyClusters builds every portal_cluster entry and returns how many pads
// A* cannot reach.
func applyClusters(p *PlanFile, res []PlanResult, w *World, z map[string]float64) int {
	fail := 0
	for i, e := range p.Entries {
		if e.Type != "portal_cluster" || e.Cluster == nil {
			continue
		}
		c := e.Cluster
		m := w.Maps[c.Map]
		if _, placed := w.Pos[c.Map]; m == nil || !placed {
			res[i].Status, res[i].Detail = "unresolved", c.Map+" is not placed"
			continue
		}
		cr := buildCluster(e.ID, c, m, w, z)
		for _, pd := range cr.Pads {
			if !pd.Path.Found {
				fail++
			}
		}
		res[i].Feature = cr
		res[i].Status = "ok"
		var parts []string
		for _, pd := range cr.Pads {
			parts = append(parts, fmt.Sprintf("%s pad %d,%d (A* %v, %d steps, steepest %.2f)", pd.Name, pd.At.X, pd.At.Y, pd.Path.Found, pd.Path.Steps, pd.Path.MaxStep))
		}
		res[i].Detail = fmt.Sprintf("%s: plaza %d cells at %d,%d (%d opened, level %.2f), road %d cells from %d,%d, %d gate models; %s",
			c.Map, cr.Plaza, c.Center.X, c.Center.Y, cr.Opened, cr.Level, cr.Road.Route, c.From.X, c.From.Y, cr.Models, strings.Join(parts, "; "))
	}
	return fail
}

func buildCluster(id string, c *ClusterSpec, m *MapInfo, w *World, z map[string]float64) ClusterResult {
	R := c.Radius
	if R <= 0 {
		R = 12
	}
	ring := c.Ring
	if ring <= 0 {
		ring = 7
	}
	road := c.Road
	if road <= 0 {
		road = 6
	}
	cr := ClusterResult{Map: c.Map, Center: c.Center}
	if m.Road == nil {
		m.Road = map[int]bool{}
	}
	if m.Carved == nil {
		m.Carved = map[int]float32{}
	}
	if m.Hidden == nil {
		m.Hidden = map[int]bool{}
	}
	// plaza level: mean walkable height inside the plaza
	var sum float64
	k := 0
	for y := c.Center.Y - R; y <= c.Center.Y+R; y++ {
		for x := c.Center.X - R; x <= c.Center.X+R; x++ {
			if (x-c.Center.X)*(x-c.Center.X)+(y-c.Center.Y)*(y-c.Center.Y) <= R*R && m.walk(x, y) {
				sum += float64(m.height(x, y))
				k++
			}
		}
	}
	lvl := float64(m.height(c.Center.X, c.Center.Y))
	if k > 0 {
		lvl = sum / float64(k)
	}
	cr.Level = round2(lvl)
	open := func(x, y int, f float64, walk bool) {
		if x < 0 || y < 0 || x >= m.W || y >= m.H {
			return
		}
		ci := y*m.W + x
		if _, ok := m.Carved[ci]; !ok {
			m.Carved[ci] = m.Height[ci]
		}
		h := float64(m.Carved[ci])
		m.Height[ci] = float32(h + (lvl-h)*f)
		if walk {
			if m.Walk[ci] == 0 {
				m.Walk[ci] = 1
				m.Walkable++
				cr.Opened++
			}
			m.Road[ci] = true
			delete(m.NoCarve, ci)
			m.Hidden[ci] = false
		}
	}
	// the plaza, faded into the ground over 4 cells
	for y := c.Center.Y - R - 4; y <= c.Center.Y+R+4; y++ {
		for x := c.Center.X - R - 4; x <= c.Center.X+R+4; x++ {
			d := math.Hypot(float64(x-c.Center.X), float64(y-c.Center.Y))
			if d > float64(R)+4 {
				continue
			}
			f := 1 - smoothstep((d-float64(R))/4)
			if d <= float64(R) {
				cr.Plaza++
			}
			open(x, y, f, d <= float64(R))
		}
	}
	// pads on a ring; the start angle is the one whose pads and gates land
	// on the most ground that is already walkable
	n := len(c.Pads)
	pr := float64(R + ring)
	padAt := func(a float64) (Pt, float64, float64) {
		ux, uy := math.Cos(a), math.Sin(a)
		return Pt{c.Center.X + int(math.Round(ux*pr)), c.Center.Y + int(math.Round(uy*pr))}, ux, uy
	}
	best, bestScore := 0.0, -1
	for s := 0; s < 72 && n > 0; s++ {
		a0 := float64(s) * 2 * math.Pi / 72
		score := 0
		for j := 0; j < n; j++ {
			pt, ux, uy := padAt(a0 + float64(j)*2*math.Pi/float64(n))
			for t := -2.0; t <= 6; t++ {
				if m.walk(pt.X+int(math.Round(ux*t)), pt.Y+int(math.Round(uy*t))) {
					score++
				}
			}
		}
		if score > bestScore {
			best, bestScore = a0, score
		}
	}
	type gateAt struct {
		x, y, rot float64
		d         ModelDef
	}
	var gates []gateAt
	for j, ps := range c.Pads {
		pt, ux, uy := padAt(best + float64(j)*2*math.Pi/float64(n))
		// spur from the plaza rim to the pad, 4 wide, at plaza level
		for t := float64(R) - 1; t <= pr+1.5; t += 0.5 {
			cx, cy := float64(c.Center.X)+ux*t, float64(c.Center.Y)+uy*t
			for s := -2.0; s <= 2; s += 0.5 {
				open(int(math.Round(cx-uy*s)), int(math.Round(cy+ux*s)), 1, true)
			}
		}
		// the pad itself (3x3)
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				open(pt.X+dx, pt.Y+dy, 1, true)
			}
		}
		arr := Pt{c.Center.X + int(math.Round(ux*(pr-3))), c.Center.Y + int(math.Round(uy*(pr-3)))}
		cr.Pads = append(cr.Pads, PadResult{Name: ps.Name, At: pt, Arrival: arr, Dst: ps.Dst, DX: ps.DX, DY: ps.DY, Replaces: ps.Replaces})
		// gate models behind the pad, facing the plaza
		rot := math.Atan2(-ux, -uy) * 180 / math.Pi
		for gi, g := range c.Gate {
			lat := 0.0
			if gi > 0 {
				lat = float64((gi+1)/2) * (g.W/2 + 3)
				if gi%2 == 0 {
					lat = -lat
				}
			}
			back := 2 + g.D/2
			gx, gy := float64(pt.X)+0.5+ux*back-uy*lat, float64(pt.Y)+0.5+uy*back+ux*lat
			gates = append(gates, gateAt{gx, gy, rot, g})
		}
	}
	// the road from the arrival to the plaza (carved where blocked)
	j := valleyJoin{entry: id, kind: "path", maps: []string{c.Map}, from: c.From, to: c.Center, width: road, road: true, wind: c.Wind}
	cr.Road = carveJoin(w, z, j)
	// gates block their footprint (never a pad, spur or the road)
	for _, g := range gates {
		hw, hd := g.d.W/2, g.d.D/2
		rad := g.rot * math.Pi / 180
		sx, sy := math.Cos(rad), -math.Sin(rad) // the model's local x axis in cells
		fx, fy := math.Sin(rad), math.Cos(rad)
		for y := int(g.y - hw - hd - 1); y <= int(g.y+hw+hd+1); y++ {
			for x := int(g.x - hw - hd - 1); x <= int(g.x+hw+hd+1); x++ {
				px, py := float64(x)+0.5-g.x, float64(y)+0.5-g.y
				if math.Abs(px*sx+py*sy) > hw || math.Abs(px*fx+py*fy) > hd || x < 0 || y < 0 || x >= m.W || y >= m.H {
					continue
				}
				ci := y*m.W + x
				if m.Road[ci] {
					continue
				}
				if m.Walk[ci] != 0 {
					m.Walk[ci] = 0
					m.Walkable--
				}
			}
		}
		h := float64(m.height(int(g.x), int(g.y)))
		m.Decor = append(m.Decor, Decor{Model: g.d.Name, Kind: "gate", X: round2(g.x), Y: round2(g.y), Z: round2(h), Rot: round2(g.rot), W: g.d.W, D: g.d.D, H: g.d.H})
		cr.Models++
	}
	for pi := range cr.Pads {
		pd := &cr.Pads[pi]
		pd.Path = checkJoin(w, z, valleyJoin{entry: id, kind: "pad", maps: []string{c.Map}, from: c.From, to: pd.At})
		pd.Path.Join = pd.Name + " pad on " + c.Map
	}
	return cr
}

// clusterWarps lists the server changes a cluster needs (documented only).
func clusterWarps(cr ClusterResult) []string {
	var out []string
	for _, pd := range cr.Pads {
		out = append(out, fmt.Sprintf("%s,%d,%d,0\twarp\t%s_gate\t1,1,%s,%d,%d", cr.Map, pd.At.X, pd.At.Y, pd.Name, pd.Dst, pd.DX, pd.DY))
	}
	return out
}
