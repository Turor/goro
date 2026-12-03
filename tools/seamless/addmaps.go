package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"sort"
)

// addMapSpec is one classic field to splice into an already published viewer
// export without moving or re-baking any map that is already there (t516u–t521u, t526u).
type addMapSpec struct {
	Name       string
	X, Y       int    // world origin (south-west), same frame as the published index
	Anchor     string // existing neighbour the layout override is copied from
	Neighbours []string
	Note       string
}

// classicFieldsToAdd is the t516u–t521u, t526u set: maps Matthew asked to add that
// were not already in the published world. yuno_fild09 and hu_fild05 were
// already placed and already in his draft, so they are not listed here.
//
// Positions are the classic pre-re world-map slots flush with the published
// neighbours, without moving those neighbours. ein_fild02's official slot
// (west of yuno_fild04 / south of ein_fild01 / north of ein_fild05) is already
// occupied by ein_fild01, so it sits in the empty cell west of ein_fild01.
// ra_fild11 cannot sit flush with both ra_fild07 and ve_fild01 (the published
// gap is ~280 cells); it stays on the ra_fild12 row and overlaps ve_fild01.
// ra_fild13 sits flush south of ra_fild12 and abuts ve_fild02 on the west
// (the official same-Y east-west join is staggered because ra_fild12 already
// sits 117 cells south of a tight pack with ve_fild02).
var classicFieldsToAdd = []addMapSpec{
	{Name: "yuno_fild05", X: 6306, Y: 2205, Anchor: "yuno_fild04", Neighbours: []string{"yuno_fild04", "yuno_fild06"}, Note: "north of yuno_fild04, west of yuno_fild06 (pre-re warps)"},
	{Name: "ein_fild02", X: 5513, Y: 1810, Anchor: "ein_fild01", Neighbours: []string{"ein_fild01", "ein_fild04"}, Note: "west of ein_fild01, north of ein_fild04; official slot west of yuno_fild04 is occupied by ein_fild01"},
	{Name: "ra_fild02", X: 3122, Y: 1412, Anchor: "ra_fild03", Neighbours: []string{"ra_fild03"}, Note: "west of ra_fild03 (pre-re warp)"},
	{Name: "ra_fild07", X: 3122, Y: 1015, Anchor: "ra_fild03", Neighbours: []string{"ra_fild02"}, Note: "south of ra_fild02, west of the ra_fild08 row"},
	{Name: "ra_fild09", X: 4318, Y: 1015, Anchor: "ra_fild08", Neighbours: []string{"ra_fild08", "ra_fild05"}, Note: "east of ra_fild08, south of ra_fild05"},
	{Name: "ra_fild11", X: 3122, Y: 618, Anchor: "ra_fild12", Neighbours: []string{"ra_fild07", "ra_fild10", "ve_fild01"}, Note: "south of ra_fild07, aligned with ra_fild12; the published gap down to ve_fild01 is ~280 cells so the two overlap"},
	{Name: "ra_fild10", X: 2722, Y: 618, Anchor: "ra_fild12", Neighbours: []string{"ra_fild11"}, Note: "west of ra_fild11 (pre-re warp)"},
	{Name: "ra_fild13", X: 3918, Y: 221, Anchor: "ra_fild12", Neighbours: []string{"ra_fild12", "ve_fild02"}, Note: "south of ra_fild12 (pre-re warp), abutting ve_fild02 on the west"},
	{Name: "ve_fild05", X: 2723, Y: -459, Anchor: "ve_fild03", Neighbours: []string{"ve_fild03", "ve_fild06"}, Note: "south of ve_fild03, west of ve_fild06 (pre-re warps); veins stays portal-detached"},
	{Name: "hu_fild03", X: 7497, Y: 2591, Anchor: "hu_fild02", Neighbours: []string{"hu_fild02", "hu_fild05"}, Note: "east of hu_fild02, north of hu_fild05 (pre-re warps hugel010-hugel013)"},
	{Name: "hu_fild07", X: 7497, Y: 1801, Anchor: "yuno_fild02", Neighbours: []string{"yuno_fild02", "hu_fild05", "yuno_fild09"}, Note: "east of yuno_fild02, south of hu_fild05, north of yuno_fild09 (pre-re warps hu007-hu010)"},
	{Name: "yuno_fild10", X: 7889, Y: 1405, Anchor: "yuno_fild09", Neighbours: []string{"yuno_fild09"}, Note: "east of yuno_fild09 (pre-re warp hugel014)"},
}

// groupFixes reassigns a published map to another viewer group without
// moving it (t522u: bif_fild01 sits with bif_fild02 in group 3, not the
// Splendide set in group 2). Position, height and .swm are unchanged.
var groupFixes = map[string]int{
	"bif_fild01": 3,
}

func runAddMaps(args []string) error {
	fs := flag.NewFlagSet("addmaps", flag.ExitOnError)
	var c common
	c.flags(fs)
	pub := fs.String("from", "", "published viewer data dir (index.json + maps/)")
	out := fs.String("export", "", "directory to write the merged index and the new .swm files")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *pub == "" || *out == "" {
		return fmt.Errorf("addmaps: -from and -export are required")
	}
	idx, err := loadViewerIndex(filepath.Join(*pub, "index.json"))
	if err != nil {
		return err
	}
	maps, _, a, err := c.loadMaps()
	if err != nil {
		return err
	}
	defer a.Close()

	res, err := addMapsToIndex(idx, maps, a, *out)
	if err != nil {
		return err
	}
	for _, l := range res {
		fmt.Println(l)
	}
	return nil
}

func loadViewerIndex(path string) (*viewerIndex, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var idx viewerIndex
	if err := json.Unmarshal(raw, &idx); err != nil {
		return nil, err
	}
	return &idx, nil
}

func addMapsToIndex(idx *viewerIndex, maps map[string]*MapInfo, a *Archive, out string) ([]string, error) {
	var log []string
	log = append(log, applyGroupFixes(idx)...)
	specs, skip := selectAddSpecs(idx, maps)
	log = append(log, skip...)
	if len(specs) == 0 {
		return log, fmt.Errorf("nothing to add")
	}

	w := worldFromIndex(idx, maps)
	for _, s := range specs {
		m := maps[s.Name]
		w.Pos[s.Name] = Pt{s.X, s.Y}
		w.Drawn[s.Name] = detectDrawnBox(m)
		w.Component[s.Name] = 1
		w.Z[s.Name] = 0
	}
	// several new maps neighbour each other; iterate so later z values feed earlier ones
	for i := 0; i < 8; i++ {
		for _, s := range specs {
			z, used, err := entranceZFor(w, s.Name, s.Neighbours)
			if err != nil {
				return log, err
			}
			w.Z[s.Name] = z
			if i == 7 {
				log = append(log, fmt.Sprintf("place %s at %d,%d z=%.2f (matched %v) — %s", s.Name, s.X, s.Y, z, used, s.Note))
			}
		}
	}

	if err := os.MkdirAll(filepath.Join(out, "maps"), 0o755); err != nil {
		return log, err
	}
	tc := &texCache{a: a, imgs: map[string]image.Image{}}
	for _, s := range specs {
		m := maps[s.Name]
		t := BakeTerrain(a, tc, m)
		grid, _ := GridOverlay(w, nil, s.Name)
		file := "maps/" + s.Name + ".swm"
		if err := writeSWM(filepath.Join(out, file), m, idx.Step, t, grid); err != nil {
			return log, fmt.Errorf("write %s: %w", s.Name, err)
		}
		if idx.Override == nil {
			idx.Override = map[string][2]int{}
		}
		idx.Override[s.Name] = idx.Override[s.Anchor]
		if idx.Drawn == nil {
			idx.Drawn = map[string][4]int{}
		}
		d := w.Drawn[s.Name]
		idx.Drawn[s.Name] = [4]int{d.West, d.South, d.East, d.North}
		vm := viewerMap{Name: s.Name, Class: m.Class, Group: 1, X: s.X, Y: s.Y, Z: round2(w.Z[s.Name]), W: m.W, H: m.H, File: file, WList: false}
		if wl := mapWaterPlane(m, t); wl != nil {
			v := round2(*wl)
			vm.Wl = &v
		}
		idx.Maps = append(idx.Maps, vm)
	}
	sort.Slice(idx.Maps, func(i, j int) bool { return idx.Maps[i].Name < idx.Maps[j].Name })

	have := map[[2]string]bool{}
	for _, s := range idx.ZSeams {
		have[pairKey(s.A, s.B)] = true
	}
	newNames := map[string]bool{}
	for _, s := range specs {
		newNames[s.Name] = true
	}
	for _, zs := range zSeams(w, nil) {
		if !newNames[zs.A] && !newNames[zs.B] {
			continue
		}
		if have[pairKey(zs.A, zs.B)] {
			continue
		}
		idx.ZSeams = append(idx.ZSeams, zs)
		have[pairKey(zs.A, zs.B)] = true
	}

	raw, err := json.Marshal(idx)
	if err != nil {
		return log, err
	}
	tmp := filepath.Join(out, "index.json.new")
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return log, err
	}
	if err := os.Rename(tmp, filepath.Join(out, "index.json")); err != nil {
		return log, err
	}
	log = append(log, fmt.Sprintf("wrote %s (%d maps, +%d new)", filepath.Join(out, "index.json"), len(idx.Maps), len(specs)))
	return log, nil
}

func selectAddSpecs(idx *viewerIndex, maps map[string]*MapInfo) (specs []addMapSpec, log []string) {
	by := map[string]viewerMap{}
	for _, m := range idx.Maps {
		by[m.Name] = m
	}
	for _, s := range classicFieldsToAdd {
		if _, ok := by[s.Name]; ok {
			log = append(log, fmt.Sprintf("skip %s: already in the published index", s.Name))
			continue
		}
		if maps != nil && (maps[s.Name] == nil || !maps[s.Name].HasGAT) {
			log = append(log, fmt.Sprintf("skip %s: not in the client data (no GAT)", s.Name))
			continue
		}
		specs = append(specs, s)
	}
	return specs, log
}

func applyGroupFixes(idx *viewerIndex) []string {
	var log []string
	for i := range idx.Maps {
		want, ok := groupFixes[idx.Maps[i].Name]
		if !ok || idx.Maps[i].Group == want {
			continue
		}
		log = append(log, fmt.Sprintf("group %s %d -> %d (position unchanged)", idx.Maps[i].Name, idx.Maps[i].Group, want))
		idx.Maps[i].Group = want
	}
	return log
}

func worldFromIndex(idx *viewerIndex, maps map[string]*MapInfo) *World {
	w := &World{
		Maps: maps, Pos: map[string]Pt{}, Z: map[string]float64{},
		Drawn: map[string]DrawnBox{}, Component: map[string]int{},
		WaterOnly: map[string]bool{},
	}
	for _, m := range idx.Maps {
		// generated extension strips are in the published index but not in
		// the GRF; give them a size stub so rectOf can measure neighbours
		if maps[m.Name] == nil {
			maps[m.Name] = &MapInfo{Name: m.Name, Class: m.Class, W: m.W, H: m.H}
		}
		w.Pos[m.Name] = Pt{m.X, m.Y}
		w.Z[m.Name] = m.Z
		w.Component[m.Name] = m.Group
		if m.WList {
			w.WaterOnly[m.Name] = true
		}
		if d, ok := idx.Drawn[m.Name]; ok {
			w.Drawn[m.Name] = DrawnBox{West: d[0], South: d[1], East: d[2], North: d[3]}
		} else if mi := maps[m.Name]; mi != nil {
			w.Drawn[m.Name] = detectDrawnBox(mi)
		}
	}
	return w
}

func entranceZFor(w *World, name string, neighbours []string) (float64, []string, error) {
	var sw, sd float64
	used := []string{}
	for _, o := range neighbours {
		if _, ok := w.Pos[o]; !ok {
			continue
		}
		fa, fb, n, ok := seamFloors(w, w.Z, name, o)
		tag := ""
		band := false
		if !ok {
			fa, fb, n, ok = edgeBandFloors(w, w.Z, name, o)
			tag = "band"
			band = true
		}
		if !ok {
			continue
		}
		// fa = local_a + z_a, fb = local_b + z_b; z_o stays fixed
		want := fb - (fa - w.Z[name])
		wt := float64(n)
		if band && wt > 8 {
			// a band samples interior cells; do not let it drown a real seam
			wt = 8
		}
		if wt < 1 {
			wt = 1
		}
		sw += wt
		sd += wt * want
		used = append(used, fmt.Sprintf("%s x%d%s", o, n, tag))
	}
	if sw == 0 {
		return 0, used, nil
	}
	return round2(sd / sw), used, nil
}

// edgeBandFloors is a looser entrance match than seamFloors: the median of
// every walkable dry cell within 40 of each drawn edge, along the shared
// span. Used when the official 6-sample seam floor cannot be measured
// (a narrow pass, or a wall sitting on the drawn edge).
func edgeBandFloors(w *World, z map[string]float64, a, b string) (float64, float64, int, bool) {
	e, ok := seamOf(w, a, b)
	ma, mb := w.Maps[a], w.Maps[b]
	if !ok || ma == nil || mb == nil || ma.Walk == nil || mb.Walk == nil {
		return 0, 0, 0, false
	}
	pa, pb := w.Pos[a], w.Pos[b]
	collect := func(m *MapInfo, p Pt, zz float64, edge, dir, t int, out *[]float64) {
		for d := 0; d < 40; d++ {
			wx, wy := e.cell(edge, dir, t, d)
			x, y := wx-p.X, wy-p.Y
			if x < 0 || y < 0 || x >= m.W || y >= m.H {
				return
			}
			i := y*m.W + x
			if m.Walk[i] != 0 && !isWater(m, i) && !m.Hidden[i] {
				*out = append(*out, zz+float64(m.Height[i]))
			}
		}
	}
	var ha, hb []float64
	for t := e.lo; t <= e.hi; t++ {
		collect(ma, pa, z[a], e.edgeA, e.dir, t, &ha)
		collect(mb, pb, z[b], e.edgeB, -e.dir, t, &hb)
	}
	n := min(len(ha), len(hb))
	if n < 1 {
		return 0, 0, n, false
	}
	return median(ha), median(hb), n, true
}
