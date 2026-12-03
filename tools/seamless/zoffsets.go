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

// Vertical offsets (t508u). The height editor (viewer/editor/height.html)
// exports z_offsets: whole-map vertical offsets in cells, added to the height
// offset the solve gives each map (water table / entrance alignment and the
// level and floor fixes), applied once after those and before the cliff
// matching, the strips and every other terrain edit that reads the offsets.
//
// The file is cumulative and absolute, like the layout override: it lists
// the offsets the editor shows (the ones already in the build plus the
// editor's), so applying the same file again gives the same world and the
// same file can be named by layout_override: and z_override: without
// stacking. A z_override file wins over z_offsets in the layout override
// for the same map. Generated maps (extension strips, connectors, fills,
// lakes) carry world heights and follow their neighbours; offsets for them,
// for maps outside the tiling and for unknown names are ignored and reported.

// maxZOffset bounds an offset (cells); the whole overworld spans about 150.
const maxZOffset = 400

// ZOffsetReport says what applyZOffsets did.
type ZOffsetReport struct {
	Applied map[string]float64 `json:"applied,omitempty"`
	Ignored map[string]string  `json:"ignored,omitempty"`
}

func (r ZOffsetReport) summary() string {
	return fmt.Sprintf("%d offsets applied, %d ignored", len(r.Applied), len(r.Ignored))
}

// loadZOffsetFile reads z_offsets from one yaml file.
func loadZOffsetFile(path string) (map[string]float64, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parseZOffsets(raw, filepath.Base(path))
}

func parseZOffsets(raw []byte, name string) (map[string]float64, error) {
	var lo LayoutOverride
	if err := yaml.Unmarshal(raw, &lo); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	for n, d := range lo.ZOffsets {
		if math.IsNaN(d) || math.IsInf(d, 0) || math.Abs(d) > maxZOffset {
			return nil, fmt.Errorf("%s: z_offsets[%s] = %v is out of range", name, n, d)
		}
	}
	return lo.ZOffsets, nil
}

// loadZOffsets merges z_offsets of the layout override file with the
// z_override file (which wins per map); nil when neither names offsets.
func loadZOffsets(p *PlanFile, planPath string) (map[string]float64, error) {
	dir := filepath.Dir(planPath)
	var out map[string]float64
	for _, f := range []string{p.LayoutOverride, p.ZOverride} {
		if f == "" {
			continue
		}
		z, err := loadZOffsetFile(filepath.Join(dir, f))
		if err != nil {
			return nil, err
		}
		for n, d := range z {
			if out == nil {
				out = map[string]float64{}
			}
			out[n] = d
		}
	}
	return out, nil
}

// applyZOffsets adds the offsets to z (the live offset map of w), once.
func applyZOffsets(w *World, z map[string]float64, isNew map[string]bool, off map[string]float64) ZOffsetReport {
	rep := ZOffsetReport{Applied: map[string]float64{}, Ignored: map[string]string{}}
	if w.ZOverride != nil {
		for _, n := range sortedKeys(off) {
			rep.Ignored[n] = "offsets already applied"
		}
		return rep
	}
	w.ZOverride = map[string]float64{}
	for _, n := range sortedKeys(off) {
		d := off[n]
		m := w.Maps[n]
		switch _, placed := w.Pos[n]; {
		case m == nil || !placed:
			rep.Ignored[n] = "not a placed real map (portal-only, removed, generated later or unknown)"
		case isNew[n] || w.Projected[n] || m.Class == "fill" || m.Lake != nil:
			rep.Ignored[n] = "generated map follows its neighbours"
		case d == 0:
			// nothing to add
		default:
			z[n] += d
			if w.Z != nil {
				w.Z[n] = z[n]
			}
			w.ZOverride[n] = d
			rep.Applied[n] = d
		}
	}
	return rep
}

// formatZOffsets writes the editor's export format.
func formatZOffsets(off map[string]float64) string {
	var b strings.Builder
	b.WriteString("# seamless height editor export: whole-map vertical offsets (cells),\n# added to the solved offset of each map; cumulative, safe to apply twice\nversion: 1\nz_offsets:\n")
	names := make([]string, 0, len(off))
	for n, d := range off {
		if math.Abs(d) >= 0.005 {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	for _, n := range names {
		b.WriteString(fmt.Sprintf("  %s: %s\n", n, trimFloat(off[n])))
	}
	return b.String()
}

func trimFloat(v float64) string {
	s := fmt.Sprintf("%.2f", v)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "" || s == "-" || s == "-0" {
		return "0"
	}
	return s
}

// ZSeam is one height-relevant join between two placed maps, for the height
// editor: the median walkable dry floor on each side (local, i.e. without the
// map's offset) over the shared drawn edge. Via names the generated map
// (extension strip, connector) that bridges A and B when they do not touch.
type ZSeam struct {
	A   string  `json:"a"`
	B   string  `json:"b"`
	Via string  `json:"via,omitempty"`
	N   int     `json:"n"`
	LA  float64 `json:"la"`
	LB  float64 `json:"lb"`
}

// zSeams measures every seam between maps and, through each generated map
// that real maps meet, the pair it joins. gen names the generated maps (the
// value is the parent of an extension strip, "" otherwise).
func zSeams(w *World, gen map[string]string) []ZSeam {
	var out []ZSeam
	isGen := func(n string) bool { _, ok := gen[n]; return ok }
	// generated maps have no drawn box of their own: seamOf reads the whole map
	if w.Drawn == nil {
		w.Drawn = map[string]DrawnBox{}
	}
	for n := range gen {
		if m := w.Maps[n]; m != nil {
			if d, has := w.Drawn[n]; !has || d.East < d.West || d.North < d.South {
				w.Drawn[n] = DrawnBox{East: m.W - 1, North: m.H - 1}
				defer delete(w.Drawn, n)
			}
		}
	}
	local := func(a, b string) (float64, float64, int, bool) {
		fa, fb, n, ok := seamFloors(w, w.Z, a, b)
		if !ok {
			return 0, 0, n, false
		}
		return fa - w.Z[a], fb - w.Z[b], n, true
	}
	cand := waterNeighbors(w, nil)
	for k := range geoContactPairs(w) {
		cand[k] = true
	}
	pairs := sortedPairKeys(cand)
	via := map[string][]string{}
	for _, k := range pairs {
		a, b := k[0], k[1]
		// portal-linked maps that are not drawn side by side have no seam
		if !drawnTouch(w, a, b) {
			continue
		}
		switch {
		case !isGen(a) && !isGen(b):
			if la, lb, n, ok := local(a, b); ok {
				out = append(out, ZSeam{A: a, B: b, N: n, LA: round2(la), LB: round2(lb)})
			}
		case isGen(a) && !isGen(b):
			via[a] = append(via[a], b)
		case isGen(b) && !isGen(a):
			via[b] = append(via[b], a)
		}
	}
	for _, g := range sortedKeys(via) {
		// the real maps the generated map touches along a measurable seam,
		// strongest first; corner contacts are weak or unmeasured
		type cand struct {
			n   string
			cnt int
		}
		var cs []cand
		for _, n := range via[g] {
			if _, _, c, ok := local(g, n); ok {
				cs = append(cs, cand{n, c})
			}
		}
		sort.SliceStable(cs, func(i, j int) bool {
			if (cs[i].n == gen[g]) != (cs[j].n == gen[g]) {
				return cs[i].n == gen[g]
			}
			return cs[i].cnt > cs[j].cnt
		})
		if len(cs) < 2 {
			continue
		}
		a, b := cs[0].n, cs[1].n
		// the generated map starts from a's floor and ends on b's
		la, _, _, _ := local(a, g)
		_, lb, _, _ := local(g, b)
		out = append(out, ZSeam{A: a, B: b, Via: g, N: min(cs[0].cnt, cs[1].cnt), LA: round2(la), LB: round2(lb)})
	}
	return out
}

// boxesContact is whether two drawn boxes are neighbours: they face each other
// across a gap of at most 3 cells, or overlap by any amount (deliberate overlaps
// push one map's bad cells past the other's edge), with 6 or more cells shared
// along the seam. The facing axis is the one with the smaller penetration. The
// editor's contactOf (viewer/editor/proj-lib.js) is the same rule.
func boxesContact(a, b wbox) bool {
	gx := max(b.X0-a.X1, a.X0-b.X1) - 1
	gy := max(b.Y0-a.Y1, a.Y0-b.Y1) - 1
	if gx >= gy {
		return gx <= 3 && min(a.Y1, b.Y1)+1-max(a.Y0, b.Y0) >= 6
	}
	return gy <= 3 && min(a.X1, b.X1)+1-max(a.X0, b.X0) >= 6
}

// drawnTouch is whether the drawn edges of a and b are neighbours (boxesContact).
func drawnTouch(w *World, a, b string) bool {
	ba, ok1 := drawnWorld(w, a)
	bb, ok2 := drawnWorld(w, b)
	if !ok1 || !ok2 {
		return false
	}
	return boxesContact(ba, bb)
}

// geoContactPairs is every pair of placed maps (any group) whose drawn boxes are
// neighbours: the geometric adjacency the height editor lists for each map.
func geoContactPairs(w *World) map[[2]string]bool {
	out := map[[2]string]bool{}
	names := sortedKeys(w.Pos)
	for i, a := range names {
		for _, b := range names[i+1:] {
			if drawnTouch(w, a, b) {
				out[pairKey(a, b)] = true
			}
		}
	}
	return out
}
