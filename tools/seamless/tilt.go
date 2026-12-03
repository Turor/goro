package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// Planar tilt (t524u). The height editor (viewer/editor/height.html) tips a whole map up or down:
// two slopes per map, tilts: {map: {x: <slope>, y: <slope>}} in the layout / z-override file, in
// height per cell (+x raises the east side, +y the north), about the map centre ((W-1)/2, (H-1)/2)
// so a map's offset keeps its meaning. The plane is added to the cell heights once, right after the
// z offsets and before the cliff matching, the strips and every edit that reads the heights, so it
// composes with z_offsets (a constant) and the level / untilt entries (earlier).
//
// A map with a water plane keeps that plane level (the map format cannot tilt water): land above it
// moves by the plane scaled by its height over the water divided by |plane|+1, clamped to [0, 1], so
// the shore and the sea floor stay where they are and the land never sinks under the water. The
// editor preview (proj-lib.js tiltDelta, the shader) is the same formula.
//
// Like z_offsets the file is absolute and cumulative: it lists the tilts the editor shows (the ones
// already in the build plus the editor's), so the same file can be named by layout_override: and
// z_override: without stacking (z_override wins per map). Generated maps (strips, connectors,
// fills, lakes) follow their neighbours; tilts for them, for maps outside the tiling and for
// unknown names are ignored and reported.

// maxTilt bounds a slope (height per cell); 1 is a 45 degree plane.
const maxTilt = 1.0

// TiltXY is one map's tilt: height change per cell along +x (east) and +y (north).
type TiltXY struct {
	X float64 `yaml:"x" json:"x"`
	Y float64 `yaml:"y" json:"y"`
}

// zero is whether the tilt changes nothing (the file writes six decimals).
func (t TiltXY) zero() bool { return math.Abs(t.X) < 5e-7 && math.Abs(t.Y) < 5e-7 }

// TiltReport says what applyTilts did.
type TiltReport struct {
	Applied map[string]TiltXY  `json:"applied,omitempty"`
	Cells   map[string]int     `json:"cells,omitempty"`
	MaxRise map[string]float64 `json:"max_delta,omitempty"`
	Ignored map[string]string  `json:"ignored,omitempty"`
}

func (r TiltReport) summary() string {
	return fmt.Sprintf("%d tilts applied, %d ignored", len(r.Applied), len(r.Ignored))
}

func parseTilts(raw []byte, name string) (map[string]TiltXY, error) {
	var lo LayoutOverride
	if err := yaml.Unmarshal(raw, &lo); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	for n, t := range lo.Tilts {
		for _, v := range []float64{t.X, t.Y} {
			if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > maxTilt {
				return nil, fmt.Errorf("%s: tilts[%s] = %v is out of range (|slope| <= %v)", name, n, t, maxTilt)
			}
		}
	}
	return lo.Tilts, nil
}

// loadTilts merges tilts of the layout override file with the z_override file (which wins per
// map); nil when neither names tilts.
func loadTilts(p *PlanFile, planPath string) (map[string]TiltXY, error) {
	dir := filepath.Dir(planPath)
	var out map[string]TiltXY
	for _, f := range []string{p.LayoutOverride, p.ZOverride} {
		if f == "" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, f))
		if err != nil {
			return nil, err
		}
		t, err := parseTilts(raw, filepath.Base(f))
		if err != nil {
			return nil, err
		}
		for n, v := range t {
			if out == nil {
				out = map[string]TiltXY{}
			}
			out[n] = v
		}
	}
	return out, nil
}

// tiltWaterLevel is the water plane the exported map keeps (mapWaterPlane without the baked
// terrain): the plane of a pond, lake or fill, or the source map's own water. nil on dry maps.
func tiltWaterLevel(m *MapInfo) *float64 {
	switch {
	case m.PondLevel != nil:
		return m.PondLevel
	case m.Lake != nil:
		l := m.Lake.Level
		return &l
	case m.Fill != nil && m.Fill.WaterLevel != nil:
		return m.Fill.WaterLevel
	case m.WaterLevel != nil && m.HadWater:
		return m.WaterLevel
	}
	return nil
}

// tiltDelta is the height the tilt adds at cell (x, y) of a w x h map whose cell there is hgt high
// (before the tilt) under a water plane at wl (nil when dry). The same formula as tiltDelta in
// viewer/editor/proj-lib.js.
func tiltDelta(t TiltXY, w, h, x, y int, hgt float64, wl *float64) float64 {
	d := t.X*(float64(x)-float64(w-1)/2) + t.Y*(float64(y)-float64(h-1)/2)
	if wl == nil {
		return d
	}
	return d * math.Min(1, math.Max(0, (hgt-*wl)/(math.Abs(d)+1)))
}

// tiltMap adds the plane to every cell of m; it returns the cells changed and the largest change.
func tiltMap(m *MapInfo, t TiltXY) (cells int, maxd float64) {
	wl := tiltWaterLevel(m)
	for y := 0; y < m.H; y++ {
		for x := 0; x < m.W; x++ {
			i := y*m.W + x
			d := tiltDelta(t, m.W, m.H, x, y, float64(m.Height[i]), wl)
			if d == 0 {
				continue
			}
			m.Height[i] += float32(d)
			cells++
			maxd = math.Max(maxd, math.Abs(d))
		}
	}
	return cells, round2(maxd)
}

// applyTilts adds each map's tilt to its heights, once (w.TiltOverride marks that it has run).
func applyTilts(w *World, isNew map[string]bool, tilts map[string]TiltXY) TiltReport {
	rep := TiltReport{Applied: map[string]TiltXY{}, Cells: map[string]int{}, MaxRise: map[string]float64{}, Ignored: map[string]string{}}
	if w.TiltOverride != nil {
		for _, n := range sortedKeys(tilts) {
			rep.Ignored[n] = "tilts already applied"
		}
		return rep
	}
	w.TiltOverride = map[string]TiltXY{}
	for _, n := range sortedKeys(tilts) {
		t := tilts[n]
		m := w.Maps[n]
		switch _, placed := w.Pos[n]; {
		case m == nil || !placed:
			rep.Ignored[n] = "not a placed real map (portal-only, removed, generated later or unknown)"
		case isNew[n] || w.Projected[n] || m.Class == "fill" || m.Lake != nil:
			rep.Ignored[n] = "generated map follows its neighbours"
		case t.zero():
			// nothing to add
		default:
			cells, maxd := tiltMap(m, t)
			w.TiltOverride[n] = t
			rep.Applied[n], rep.Cells[n], rep.MaxRise[n] = t, cells, maxd
		}
	}
	return rep
}
