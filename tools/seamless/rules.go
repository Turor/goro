package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Rule checklist (t493u): rules-*.yaml lists machine-checkable layout
// rules; the plan run evaluates them on the finished world and reports
// PASS/FAIL per rule. Boxes are drawn-edge boxes (furthest authored
// terrain, world cells, inclusive); heights are world heights.
//
// kinds:
//
//	flush       a's side (N/S/E/W, or inferred) abuts b: drawn gap within tol (default 0), lateral overlap >= min
//	connect     a (or one of its extension strips a_*) abuts b (or b_*), gap 0, no generated transition
//	            trans_a_b between them, and the walk across that seam is smooth (pct/max as seam_walk)
//	align       a's edge (N/S/E/W) is on the same world line as b's, within tol
//	no_overlap  drawn boxes of a and b (or every pair in maps) share no cells (tol cells allowed)
//	tilt        median local slope of the planar 20-cell tiles, scaled to the map: rise <= max (default 10);
//	            axis "ns" or "ew" checks one component only
//	seam_walk   walkable ground on both sides of the a/b seam: |step| at percentile pct (default 50) <= max (default 2)
//	water_only  the water-table solve moved only maps in allow
//	ridge       a/b both wet at the seam: no ground standing above the water line across the seam (max, default 0.5)
//	no_gaps     no 1..3-cell uncovered drawn gap between neighbouring maps in maps
//	square      maps [nw, ne, sw, se] form a 2x2 block: all four seams flush (tol) and outer edges aligned (max)
//	portal      the a/b portal pair lines up across the seam: |lateral offset - portal offset| <= tol
//
// maps: ["*"] means every original (not generated) placed map; seam_walk
// and ridge with maps check every abutting pair in the list.
type RuleFile struct {
	Version int    `yaml:"version"`
	Request string `yaml:"request"`
	Rules   []Rule `yaml:"rules"`
}

// Rule is one checklist item.
type Rule struct {
	ID    string   `yaml:"id"`
	Text  string   `yaml:"text"`
	Kind  string   `yaml:"kind"`
	A     string   `yaml:"a,omitempty"`
	B     string   `yaml:"b,omitempty"`
	Side  string   `yaml:"side,omitempty"`
	Edge  string   `yaml:"edge,omitempty"`
	Axis  string   `yaml:"axis,omitempty"`
	Maps  []string `yaml:"maps,omitempty"`
	Allow []string `yaml:"allow,omitempty"`
	Tol   float64  `yaml:"tol,omitempty"`
	Max   float64  `yaml:"max,omitempty"`
	Min   int      `yaml:"min,omitempty"`
	Pct   float64  `yaml:"pct,omitempty"` // seam_walk / connect percentile of the per-line step (default 50)
	// Superseded names a plan option that retires the rule (no_extensions):
	// with that option on, the rule is listed as SKIP and not counted.
	Superseded string `yaml:"superseded,omitempty"`
	skip       bool
	skipWhy    string
}

// RuleResult is one rule's verdict.
type RuleResult struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Text   string `json:"text"`
	Pass   bool   `json:"pass"`
	Value  string `json:"value"`
	Detail string `json:"detail,omitempty"`
	// Skipped marks a rule superseded by a plan option; it counts neither way.
	Skipped bool `json:"skipped,omitempty"`
}

func (r RuleResult) line() string {
	v := "FAIL"
	if r.Pass {
		v = "PASS"
	}
	if r.Skipped {
		v = "SKIP"
	}
	s := fmt.Sprintf("%-4s %-8s %s: %s", v, r.ID, r.Kind, r.Value)
	if r.Detail != "" {
		s += " (" + r.Detail + ")"
	}
	return s
}

// RuleReport is the checklist outcome.
type RuleReport struct {
	File    string       `json:"file"`
	Pass    int          `json:"pass"`
	Fail    int          `json:"fail"`
	Skipped int          `json:"skipped,omitempty"`
	Results []RuleResult `json:"results"`
}

func (r RuleReport) summary() string {
	if r.Skipped > 0 {
		return fmt.Sprintf("%d of %d rules pass, %d superseded (%s)", r.Pass, r.Pass+r.Fail, r.Skipped, r.File)
	}
	return fmt.Sprintf("%d of %d rules pass (%s)", r.Pass, r.Pass+r.Fail, r.File)
}

func (r RuleReport) markdown() string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("## Rules (%s)\n\n%d of %d pass.\n\n| rule | kind | result | value | text |\n|---|---|---|---|---|\n", r.File, r.Pass, r.Pass+r.Fail))
	for _, x := range r.Results {
		v := "FAIL"
		if x.Pass {
			v = "PASS"
		}
		if x.Skipped {
			v = "SKIP"
		}
		val := x.Value
		if x.Detail != "" {
			val += "; " + x.Detail
		}
		b.WriteString(fmt.Sprintf("| %s | %s | %s | %s | %s |\n", x.ID, x.Kind, v, strings.ReplaceAll(val, "|", "/"), strings.ReplaceAll(x.Text, "|", "/")))
	}
	return b.String()
}

// LoadRules reads a rule file.
func LoadRules(path string) (*RuleFile, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f RuleFile
	if err := yaml.Unmarshal(raw, &f); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, r := range f.Rules {
		if r.ID == "" || seen[r.ID] {
			return nil, fmt.Errorf("rule id %q missing or duplicate", r.ID)
		}
		seen[r.ID] = true
	}
	return &f, nil
}

func checkRulesFile(path string, w *World, wa *WaterAlign, isNew map[string]bool, orig *World, superseded, dropped map[string]bool) (RuleReport, error) {
	f, err := LoadRules(path)
	if err != nil {
		return RuleReport{}, err
	}
	for i := range f.Rules {
		r := &f.Rules[i]
		if r.Superseded != "" && superseded[r.Superseded] {
			r.skip, r.skipWhy = true, "superseded by "+r.Superseded
			continue
		}
		// t501u: a rule about a map that left the tiling (portal-only or
		// removed) is superseded; region lists just lose those maps
		for _, n := range []string{r.A, r.B} {
			if n != "" && dropped[n] {
				r.skip, r.skipWhy = true, "superseded: "+n+" is portal-only or removed"
			}
		}
		if !r.skip && len(r.Maps) > 0 && r.Maps[0] != "*" {
			var keep, gone []string
			for _, n := range r.Maps {
				if dropped[n] {
					gone = append(gone, n)
				} else {
					keep = append(keep, n)
				}
			}
			switch {
			case len(gone) == 0:
			case r.Kind == "square" || len(keep) < 2 && r.Kind != "tilt":
				r.skip, r.skipWhy = true, "superseded: "+strings.Join(gone, ", ")+" portal-only or removed"
			default:
				r.Maps = keep
			}
		}
	}
	o := map[string]bool{}
	if orig != nil {
		for n := range orig.Maps {
			o[n] = true
		}
	}
	rep := checkRules(f, w, wa, o)
	rep.File = filepath.Base(path)
	return rep, nil
}

// LayoutOverride is the tile editor's export: whole-map world moves.
type LayoutOverride struct {
	Version int           `yaml:"version"`
	Moves   map[string]Pt `yaml:"moves"`
	// ZOffsets are whole-map vertical offsets (t508u), see zoffsets.go
	ZOffsets map[string]float64 `yaml:"z_offsets"`
	// Tilts are whole-map planar tilts (t524u), see tilt.go
	Tilts map[string]TiltXY `yaml:"tilts"`
}

func loadLayoutOverride(p *PlanFile, planPath string) (map[string]Pt, error) {
	if p.LayoutOverride == "" {
		return nil, nil
	}
	return loadLayoutMoves(filepath.Join(filepath.Dir(planPath), p.LayoutOverride))
}

func loadLayoutMoves(path string) (map[string]Pt, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var lo LayoutOverride
	if err := yaml.Unmarshal(raw, &lo); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return lo.Moves, nil
}

const seamDepth = 24

type wbox struct{ X0, Y0, X1, Y1 int }

func (b wbox) area() int {
	if b.X1 < b.X0 || b.Y1 < b.Y0 {
		return 0
	}
	return (b.X1 - b.X0 + 1) * (b.Y1 - b.Y0 + 1)
}

func (b wbox) inter(o wbox) wbox {
	return wbox{max(b.X0, o.X0), max(b.Y0, o.Y0), min(b.X1, o.X1), min(b.Y1, o.Y1)}
}

// drawnWorld is n's drawn-edge box in world cells.
func drawnWorld(w *World, n string) (wbox, bool) {
	m := w.Maps[n]
	p, ok := w.Pos[n]
	if m == nil || !ok {
		return wbox{}, false
	}
	if d, ok := w.Drawn[n]; ok && d.East >= d.West && d.North >= d.South {
		return wbox{p.X + d.West, p.Y + d.South, p.X + d.East, p.Y + d.North}, true
	}
	return wbox{p.X, p.Y, p.X + m.W - 1, p.Y + m.H - 1}, true
}

// facing is how b sits next to a: a's side, the gap between the facing
// drawn edges (0 = abutting, negative = overlap) and the lateral overlap.
func facing(a, b wbox, side string) (string, int, int) {
	if side == "" {
		gx := max(b.X0-a.X1, a.X0-b.X1)
		gy := max(b.Y0-a.Y1, a.Y0-b.Y1)
		cx := float64(b.X0+b.X1-a.X0-a.X1) / 2
		cy := float64(b.Y0+b.Y1-a.Y0-a.Y1) / 2
		if gx > gy || (gx == gy && math.Abs(cx) > math.Abs(cy)) {
			side = "E"
			if cx < 0 {
				side = "W"
			}
		} else {
			side = "N"
			if cy < 0 {
				side = "S"
			}
		}
	}
	switch strings.ToUpper(side) {
	case "E":
		return "E", b.X0 - a.X1 - 1, min(a.Y1, b.Y1) - max(a.Y0, b.Y0) + 1
	case "W":
		return "W", a.X0 - b.X1 - 1, min(a.Y1, b.Y1) - max(a.Y0, b.Y0) + 1
	case "N":
		return "N", b.Y0 - a.Y1 - 1, min(a.X1, b.X1) - max(a.X0, b.X0) + 1
	default:
		return "S", a.Y0 - b.Y1 - 1, min(a.X1, b.X1) - max(a.X0, b.X0) + 1
	}
}

// family is n plus its generated extension strips (n_*), placed.
func family(w *World, orig map[string]bool, n string) []string {
	out := []string{n}
	for _, c := range sortedKeys(w.Pos) {
		if c != n && !orig[c] && strings.HasPrefix(c, n+"_") {
			out = append(out, c)
		}
	}
	return out
}

func (w *World) idx(n string, wx, wy int) int {
	p := w.Pos[n]
	return (wy-p.Y)*w.Maps[n].W + wx - p.X
}

func worldH(w *World, n string, wx, wy int) (float64, bool, bool) {
	m := w.Maps[n]
	p := w.Pos[n]
	x, y := wx-p.X, wy-p.Y
	if m == nil || x < 0 || y < 0 || x >= m.W || y >= m.H || len(m.Height) < m.W*m.H {
		return 0, false, false
	}
	walk := len(m.Walk) == m.W*m.H && m.Walk[y*m.W+x] != 0
	return float64(m.height(x, y)) + w.Z[n], walk, true
}

// seamSteps walks the a/b seam (a's side) and returns |step| between the
// first walkable cell on each side (within seamDepth of the drawn edge:
// map borders are usually blocked), per lateral cell.
func seamSteps(w *World, a, b string, side string) []float64 {
	ba, _ := drawnWorld(w, a)
	bb, _ := drawnWorld(w, b)
	sd, _, _ := facing(ba, bb, side)
	var out []float64
	lo, hi := max(ba.Y0, bb.Y0), min(ba.Y1, bb.Y1)
	if sd == "N" || sd == "S" {
		lo, hi = max(ba.X0, bb.X0), min(ba.X1, bb.X1)
	}
	for t := lo; t <= hi; t++ {
		find := func(n string, bx wbox, outward int, edge int) (float64, bool) {
			for d := 0; d < seamDepth; d++ {
				var wx, wy int
				pos := edge - outward*d
				if sd == "N" || sd == "S" {
					wx, wy = t, pos
				} else {
					wx, wy = pos, t
				}
				if h, walk, ok := worldH(w, n, wx, wy); ok && walk && !w.Maps[n].Hidden[w.idx(n, wx, wy)] {
					return h, true
				}
			}
			return 0, false
		}
		var ha, hb float64
		var oka, okb bool
		switch sd {
		case "E":
			ha, oka = find(a, ba, 1, ba.X1)
			hb, okb = find(b, bb, -1, bb.X0)
		case "W":
			ha, oka = find(a, ba, -1, ba.X0)
			hb, okb = find(b, bb, 1, bb.X1)
		case "N":
			ha, oka = find(a, ba, 1, ba.Y1)
			hb, okb = find(b, bb, -1, bb.Y0)
		default:
			ha, oka = find(a, ba, -1, ba.Y0)
			hb, okb = find(b, bb, 1, bb.Y1)
		}
		if oka && okb {
			out = append(out, math.Abs(ha-hb))
		}
	}
	return out
}

// robustTilt is the map-wide tilt as the median local slope: a plane is
// fit to the walkable dry cells (above the water plane) of every 20-cell
// tile, tiles that are not planar (rms > 1.5: cliffs, terrace steps,
// hills) are dropped, and the median x and y gradients of the rest are
// scaled to the map size. A tilted floor tilts every tile; terraces and
// steps only tilt the few tiles they cross, so they are relief, not tilt.
func robustTilt(w *World, n string) (dx, dy float64, ok bool) {
	m := w.Maps[n]
	if m == nil {
		return 0, 0, false
	}
	ax, ay, ok := localSlope(m)
	return round2(ax * float64(m.W-1)), round2(ay * float64(m.H-1)), ok
}

// localSlope is the median per-cell gradient of the planar tiles (see
// robustTilt); the untilt plane "local" removes exactly this.
func localSlope(m *MapInfo) (ax, ay float64, ok bool) {
	if len(m.Walk) != m.W*m.H || len(m.Height) != m.W*m.H {
		return 0, 0, false
	}
	const ts = 20
	var gx, gy []float64
	for ty := 0; ty+ts <= m.H; ty += ts {
		for tx := 0; tx+ts <= m.W; tx += ts {
			var sx, sy, sz, sxx, syy, sxy, sxz, syz, nn float64
			var xs, ys, zs []float64
			for y := ty; y < ty+ts; y++ {
				for x := tx; x < tx+ts; x++ {
					i := y*m.W + x
					if m.Walk[i] == 0 || isWater(m, i) || (m.WaterLevel != nil && float64(m.Height[i]) <= *m.WaterLevel) {
						continue
					}
					fx, fy, fz := float64(x-tx), float64(y-ty), float64(m.Height[i])
					xs, ys, zs = append(xs, fx), append(ys, fy), append(zs, fz)
					sx, sy, sz = sx+fx, sy+fy, sz+fz
					sxx, syy, sxy = sxx+fx*fx, syy+fy*fy, sxy+fx*fy
					sxz, syz = sxz+fx*fz, syz+fy*fz
					nn++
				}
			}
			if nn < ts*ts/3 {
				continue
			}
			ax, ay, c, ok := solve3(sxx, sxy, sx, sxz, sxy, syy, sy, syz, sx, sy, nn, sz)
			if !ok {
				continue
			}
			var ss float64
			for t := range zs {
				r := zs[t] - (ax*xs[t] + ay*ys[t] + c)
				ss += r * r
			}
			if math.Sqrt(ss/nn) > 1.5 {
				continue
			}
			gx, gy = append(gx, ax), append(gy, ay)
		}
	}
	if len(gx) < 6 {
		return 0, 0, false
	}
	return median(gx), median(gy), true
}

func checkRules(f *RuleFile, w *World, wa *WaterAlign, orig map[string]bool) RuleReport {
	var rep RuleReport
	var all []string
	for _, n := range sortedKeys(w.Pos) {
		if len(orig) == 0 || orig[n] {
			all = append(all, n)
		}
	}
	for _, r := range f.Rules {
		res := RuleResult{ID: r.ID, Kind: r.Kind, Text: r.Text}
		if r.skip {
			res.Skipped, res.Value = true, r.skipWhy
			rep.Skipped++
			rep.Results = append(rep.Results, res)
			continue
		}
		if len(r.Maps) == 1 && r.Maps[0] == "*" {
			r.Maps = all
		}
		pairsOf := func(ns []string) [][2]string {
			var out [][2]string
			for i, a := range ns {
				for _, b := range ns[i+1:] {
					ba, okA := drawnWorld(w, a)
					bb, okB := drawnWorld(w, b)
					if !okA || !okB {
						continue
					}
					if _, gap, lat := facing(ba, bb, ""); abs(gap) <= 1 && lat >= 40 {
						out = append(out, [2]string{a, b})
					}
				}
			}
			return out
		}
		missing := func(ns ...string) bool {
			var miss []string
			for _, n := range ns {
				if _, ok := w.Pos[n]; !ok {
					miss = append(miss, n)
				}
			}
			if len(miss) > 0 {
				res.Value = "not placed: " + strings.Join(miss, ", ")
				return true
			}
			return false
		}
		pct := r.Pct
		if pct <= 0 {
			pct = 50
		}
		maxOr := func(d float64) float64 {
			if r.Max > 0 {
				return r.Max
			}
			return d
		}
		switch r.Kind {
		case "flush":
			if missing(r.A, r.B) {
				break
			}
			ba, _ := drawnWorld(w, r.A)
			bb, _ := drawnWorld(w, r.B)
			sd, gap, lat := facing(ba, bb, r.Side)
			// t505u: an overlap between two real maps is the designer's
			// (bad edge cells pushed past the neighbour), so it abuts
			authored := gap < 0 && len(orig) > 0 && orig[r.A] && orig[r.B]
			res.Pass = (math.Abs(float64(gap)) <= r.Tol || authored) && lat >= max(1, r.Min)
			res.Value = fmt.Sprintf("%s side gap %d, lateral overlap %d", sd, gap, lat)
			if authored {
				res.Value += " (authored overlap, allowed)"
			}
		case "connect":
			if missing(r.A, r.B) {
				break
			}
			bestGap, bestA, bestB, bestSide, bestLat := 1<<30, "", "", "", 0
			for _, x := range family(w, orig, r.A) {
				for _, y := range family(w, orig, r.B) {
					bx, _ := drawnWorld(w, x)
					by, _ := drawnWorld(w, y)
					sd, gap, lat := facing(bx, by, "")
					if lat >= 10 && abs(gap) < abs(bestGap) {
						bestGap, bestA, bestB, bestSide, bestLat = gap, x, y, sd, lat
					}
				}
			}
			_, t1 := w.Pos["trans_"+r.A+"_"+r.B]
			_, t2 := w.Pos["trans_"+r.B+"_"+r.A]
			if bestA == "" {
				res.Value = "no facing pair"
				break
			}
			steps := seamSteps(w, bestA, bestB, bestSide)
			v := math.Inf(1)
			if len(steps) > 0 {
				v = percentile(steps, pct)
			}
			res.Pass = abs(bestGap) <= int(r.Tol) && !t1 && !t2 && v <= maxOr(2)
			res.Value = fmt.Sprintf("%s/%s %s gap %d lateral %d, walk p%.0f step %.2f over %d cells", bestA, bestB, bestSide, bestGap, bestLat, pct, v, len(steps))
			if t1 || t2 {
				res.Detail = "joined by a generated transition, not an extension"
			}
		case "align":
			if missing(r.A, r.B) {
				break
			}
			ba, _ := drawnWorld(w, r.A)
			bb, _ := drawnWorld(w, r.B)
			edge := func(b wbox) int {
				switch strings.ToUpper(r.Edge) {
				case "W":
					return b.X0
				case "E":
					return b.X1
				case "N":
					return b.Y1
				}
				return b.Y0
			}
			d := edge(ba) - edge(bb)
			res.Pass = math.Abs(float64(d)) <= r.Tol
			res.Value = fmt.Sprintf("%s edge %d vs %d (off %+d)", r.Edge, edge(ba), edge(bb), d)
		case "no_overlap":
			ns := r.Maps
			if len(ns) == 0 {
				ns = []string{r.A, r.B}
			}
			if missing(ns...) {
				break
			}
			// t505u: overlaps between two real maps are the designer's (a map's
			// bad edge cells pushed past its neighbour) and are allowed; only an
			// overlap that involves a generated map (extension, connector) fails
			var bad, authored []string
			for i, a := range ns {
				for _, b := range ns[i+1:] {
					if w.Component != nil && w.Component[a] != w.Component[b] {
						continue
					}
					ba, _ := drawnWorld(w, a)
					bb, _ := drawnWorld(w, b)
					if c := ba.inter(bb).area(); float64(c) > r.Tol {
						item := fmt.Sprintf("%s/%s %d", a, b, c)
						if len(orig) > 0 && orig[a] && orig[b] {
							authored = append(authored, item)
						} else {
							bad = append(bad, item)
						}
					}
				}
			}
			res.Pass = len(bad) == 0
			res.Value = "overlap cells: none"
			if len(bad) > 0 {
				res.Value = "overlap cells with a generated map: " + strings.Join(bad, ", ")
			} else if len(authored) > 0 {
				res.Value = fmt.Sprintf("%d authored overlaps allowed: %s", len(authored), strings.Join(authored, ", "))
			}
		case "tilt":
			if missing(r.A) {
				break
			}
			dx, dy, ok := robustTilt(w, r.A)
			if !ok {
				res.Value = "no walkable floor"
				break
			}
			v := math.Hypot(dx, dy)
			switch r.Axis {
			case "ns":
				v = math.Abs(dy)
			case "ew":
				v = math.Abs(dx)
			}
			res.Pass = v <= maxOr(10)
			res.Value = fmt.Sprintf("rise %.1f (x %+.1f, y %+.1f) %s", v, dx, dy, tiltDir(dx, dy))
		case "seam_walk":
			if len(r.Maps) > 0 {
				var bad []string
				n := 0
				for _, pr := range pairsOf(r.Maps) {
					steps := seamSteps(w, pr[0], pr[1], "")
					if len(steps) == 0 {
						continue
					}
					n++
					if v := percentile(steps, pct); v > maxOr(2) {
						bad = append(bad, fmt.Sprintf("%s/%s %.1f", pr[0], pr[1], v))
					}
				}
				res.Pass = len(bad) == 0 && n > 0
				res.Value = fmt.Sprintf("%d of %d walkable seams over p%.0f step %.1f", len(bad), n, pct, maxOr(2))
				res.Detail = strings.Join(bad, ", ")
				break
			}
			if missing(r.A, r.B) {
				break
			}
			steps := seamSteps(w, r.A, r.B, r.Side)
			if len(steps) == 0 {
				res.Value = "no walkable cells on both sides of the seam"
				break
			}
			sort.Float64s(steps)
			v := percentile(steps, pct)
			res.Pass = v <= maxOr(2)
			res.Value = fmt.Sprintf("p%.0f step %.2f, max %.2f over %d cells", pct, v, steps[len(steps)-1], len(steps))
		case "water_only":
			allow := map[string]bool{}
			for _, n := range r.Allow {
				allow[n] = true
			}
			var bad []string
			if wa != nil {
				for _, n := range sortedKeys(wa.Offsets) {
					if math.Abs(wa.Offsets[n]) > 0.05 && !allow[n] {
						bad = append(bad, n)
					}
				}
			}
			res.Pass = len(bad) == 0
			res.Value = fmt.Sprintf("%d maps moved by the water solve outside the list", len(bad))
			if len(bad) > 0 {
				res.Detail = strings.Join(bad, ", ")
			}
		case "ridge":
			if len(r.Maps) > 0 {
				var bad []string
				for _, pr := range pairsOf(r.Maps) {
					if c, worst := ridgeCols(w, pr[0], pr[1], maxOr(0.5)); c > 0 {
						bad = append(bad, fmt.Sprintf("%s/%s %d cells %.1f", pr[0], pr[1], c, worst))
					}
				}
				res.Pass = len(bad) == 0
				res.Value = fmt.Sprintf("%d wet seams with a ridge above the water line", len(bad))
				res.Detail = strings.Join(bad, ", ")
				break
			}
			if missing(r.A, r.B) {
				break
			}
			cols, worst := ridgeCols(w, r.A, r.B, maxOr(0.5))
			res.Pass = cols == 0
			res.Value = fmt.Sprintf("%d seam cells with ground above the water line, worst %.2f", cols, worst)
		case "no_gaps":
			if missing(r.Maps...) {
				break
			}
			var bad []string
			for i, a := range r.Maps {
				for _, b := range r.Maps[i+1:] {
					ba, _ := drawnWorld(w, a)
					bb, _ := drawnWorld(w, b)
					sd, gap, lat := facing(ba, bb, "")
					if gap < 1 || gap > 3 || lat < 40 {
						continue
					}
					if !gapCovered(w, ba, bb, sd, a, b) {
						bad = append(bad, fmt.Sprintf("%s/%s %s %d", a, b, sd, gap))
					}
				}
			}
			res.Pass = len(bad) == 0
			res.Value = fmt.Sprintf("%d uncovered 1-3 cell gaps", len(bad))
			if len(bad) > 0 {
				res.Detail = strings.Join(bad, ", ")
			}
		case "square":
			if len(r.Maps) != 4 || missing(r.Maps...) {
				if res.Value == "" {
					res.Value = "square needs maps [nw, ne, sw, se]"
				}
				break
			}
			b := make([]wbox, 4)
			for i, n := range r.Maps {
				b[i], _ = drawnWorld(w, n)
			}
			_, g1, _ := facing(b[0], b[1], "E")
			_, g2, _ := facing(b[2], b[3], "E")
			_, g3, _ := facing(b[0], b[2], "S")
			_, g4, _ := facing(b[1], b[3], "S")
			a1, a2 := b[0].X0-b[2].X0, b[1].X1-b[3].X1
			a3, a4 := b[0].Y1-b[1].Y1, b[2].Y0-b[3].Y0
			tol, et := int(r.Tol), int(r.Tol)
			if r.Max > 0 {
				et = int(r.Max) // outer edges: maps of different drawn size cannot line up exactly
			}
			res.Pass = abs(g1) <= tol && abs(g2) <= tol && abs(g3) <= tol && abs(g4) <= tol && abs(a1) <= et && abs(a2) <= et && abs(a3) <= et && abs(a4) <= et
			res.Value = fmt.Sprintf("seam gaps N %d S %d W %d E %d; edge offsets W %+d E %+d N %+d S %+d", g1, g2, g3, g4, a1, a2, a3, a4)
		case "portal":
			if missing(r.A, r.B) {
				break
			}
			var pr *Pair
			for _, x := range w.Pairs {
				if (x.A == r.A && x.B == r.B) || (x.A == r.B && x.B == r.A) {
					if len(x.Crossings) > 0 && x.Link == "" {
						pr = x
					}
				}
			}
			if pr == nil {
				res.Value = "no portal pair"
				break
			}
			want := pr.Offset
			got := w.Pos[pr.B].Sub(w.Pos[pr.A])
			ba, _ := drawnWorld(w, pr.A)
			bb, _ := drawnWorld(w, pr.B)
			sd, _, _ := facing(ba, bb, "")
			d := got.X - want.X
			if sd == "E" || sd == "W" {
				d = got.Y - want.Y
			}
			res.Pass = math.Abs(float64(d)) <= r.Tol
			res.Value = fmt.Sprintf("portal lateral offset %+d (seam %s of %s)", d, sd, pr.A)
		default:
			res.Value = "unknown rule kind"
		}
		if res.Pass {
			rep.Pass++
		} else {
			rep.Fail++
		}
		rep.Results = append(rep.Results, res)
	}
	return rep
}

// gapCovered is true when another placed map's drawn box fills the middle
// of the gap between a and b.
func gapCovered(w *World, ba, bb wbox, sd, a, b string) bool {
	var g wbox
	switch sd {
	case "E":
		g = wbox{ba.X1 + 1, max(ba.Y0, bb.Y0), bb.X0 - 1, min(ba.Y1, bb.Y1)}
	case "W":
		g = wbox{bb.X1 + 1, max(ba.Y0, bb.Y0), ba.X0 - 1, min(ba.Y1, bb.Y1)}
	case "N":
		g = wbox{max(ba.X0, bb.X0), ba.Y1 + 1, min(ba.X1, bb.X1), bb.Y0 - 1}
	default:
		g = wbox{max(ba.X0, bb.X0), bb.Y1 + 1, min(ba.X1, bb.X1), ba.Y0 - 1}
	}
	need := g.area()
	got := 0
	for n := range w.Pos {
		if n == a || n == b {
			continue
		}
		bx, _ := drawnWorld(w, n)
		got += g.inter(bx).area()
	}
	return need > 0 && got*10 >= need*9
}

// ridgeCols counts seam cells where both maps are under water a few cells
// back from the seam but the ground at the seam stands above the higher
// water line by more than tol.
func ridgeCols(w *World, a, b string, tol float64) (int, float64) {
	la, okA := waterLevel(w, w.Z, a)
	lb, okB := waterLevel(w, w.Z, b)
	if !okA || !okB {
		return 0, 0
	}
	ba, _ := drawnWorld(w, a)
	bb, _ := drawnWorld(w, b)
	sd, _, _ := facing(ba, bb, "")
	lv := math.Max(la, lb)
	lo, hi := max(ba.Y0, bb.Y0), min(ba.Y1, bb.Y1)
	if sd == "N" || sd == "S" {
		lo, hi = max(ba.X0, bb.X0), min(ba.X1, bb.X1)
	}
	var ea, eb, da int // a's edge line, b's edge line, step into a
	switch sd {
	case "E":
		ea, eb, da = ba.X1, bb.X0, -1
	case "W":
		ea, eb, da = ba.X0, bb.X1, 1
	case "N":
		ea, eb, da = ba.Y1, bb.Y0, -1
	default:
		ea, eb, da = ba.Y0, bb.Y1, 1
	}
	at := func(n string, t, line int) (float64, bool) {
		var h float64
		var ok bool
		if sd == "N" || sd == "S" {
			h, _, ok = worldH(w, n, t, line)
		} else {
			h, _, ok = worldH(w, n, line, t)
		}
		return h, ok
	}
	cols, worst := 0, 0.0
	for t := lo; t <= hi; t++ {
		h1, ok1 := at(a, t, ea+6*da)
		h2, ok2 := at(b, t, eb-6*da)
		if !ok1 || !ok2 || h1 >= la || h2 >= lb {
			continue
		}
		top := math.Inf(-1)
		for d := 0; d <= 3; d++ {
			if h, ok := at(a, t, ea+d*da); ok {
				top = math.Max(top, h)
			}
			if h, ok := at(b, t, eb-d*da); ok {
				top = math.Max(top, h)
			}
		}
		if r := top - lv; r > tol {
			cols++
			worst = math.Max(worst, r)
		}
	}
	return cols, round2(worst)
}
