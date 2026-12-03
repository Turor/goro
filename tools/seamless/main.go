// Command seamless analyses how GoRO's overworld maps can be stitched into
// one loading-screen-free world. It reads a Hercules NPC tree (warps) and the
// client GRFs (GAT cells), builds the overworld connection graph, solves a
// world layout and reports what has to be edited.
//
//	go run ./tools/seamless scan -herc <hercules root> -data <dir with DATA.INI> -out <dir>
//	go run ./tools/seamless seam -herc ... -data ... -a prontera -b prt_fild08 -out <dir>
//	go run ./tools/seamless plan -herc ... -data ... -plan tools/seamless/plan.yaml -out <dir> [-export <viewer data dir>]
//
// Nothing here writes to the Hercules tree or the GRFs.
package main

import (
	"flag"
	"fmt"
	"os"
)

type common struct {
	herc, conf, data, loose, out, classes, anchor string
	thresh                                        int
	edgeBand                                      int
	edgeThresh                                    float64
	edges                                         *EdgeFlatten
	vanilla                                       map[string]bool // maps kept as shipped (no edge flatten)
}

func (c *common) flags(fs *flag.FlagSet) {
	fs.StringVar(&c.herc, "herc", "", "Hercules root (read-only)")
	fs.StringVar(&c.conf, "conf", "npc/re/scripts_main.conf", "NPC load list, relative to -herc")
	fs.StringVar(&c.data, "data", "", "client data dir with DATA.INI and GRFs")
	fs.StringVar(&c.loose, "loose", "", "optional loose client dir checked before the GRFs")
	fs.StringVar(&c.out, "out", "seamless-out", "output dir")
	fs.StringVar(&c.classes, "classes", "", "optional map class overrides (\"map class\" per line)")
	fs.StringVar(&c.anchor, "anchor", "prontera", "map placed at world origin")
	fs.IntVar(&c.thresh, "border", 40, "max cells from the map edge for a portal to count as a border portal")
	fs.IntVar(&c.edgeBand, "edge-band", 8, "treat steep walls within this many cells of an overworld map edge as artifacts and flatten them to the inner height (0 = off)")
	fs.Float64Var(&c.edgeThresh, "edge-thresh", 8, "height jump (cell units) against the cell edge-band cells further in that counts as an edge artifact")
}

func (c *common) load() (*World, func(), *Archive, error) {
	maps, warps, a, err := c.loadMaps()
	if err != nil {
		return nil, nil, nil, err
	}
	return BuildWorld(maps, warps, c.thresh, c.anchor), a.Close, a, nil
}

// loadMaps reads warps and classified maps without building the world.
func (c *common) loadMaps() (map[string]*MapInfo, []Warp, *Archive, error) {
	if c.herc == "" || c.data == "" {
		return nil, nil, nil, fmt.Errorf("-herc and -data are required")
	}
	h, err := LoadHercules(c.herc, c.conf)
	if err != nil {
		return nil, nil, nil, err
	}
	a, err := OpenArchive(c.data, c.loose)
	if err != nil {
		return nil, nil, nil, err
	}
	ov, err := loadOverrides(c.classes)
	if err != nil {
		return nil, nil, nil, err
	}
	maps, err := LoadMaps(a, h, ov)
	if err != nil {
		return nil, nil, nil, err
	}
	for n := range c.vanilla {
		if m := maps[n]; m != nil {
			m.Vanilla = true
		}
	}
	c.edges = flattenAll(maps, c.edgeBand, c.edgeThresh)
	return maps, h.Warps, a, nil
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: seamless scan|seam|plan|addmaps [flags]")
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "scan":
		err = runScan(os.Args[2:])
	case "seam":
		err = runSeam(os.Args[2:])
	case "plan":
		err = runPlan(os.Args[2:])
	case "addmaps":
		err = runAddMaps(os.Args[2:])
	default:
		err = fmt.Errorf("unknown command %q", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "seamless:", err)
		os.Exit(1)
	}
}

func runScan(args []string) error {
	fs := flag.NewFlagSet("scan", flag.ExitOnError)
	var c common
	c.flags(fs)
	png := fs.String("png", "", "write the stitched overview PNG here (default <out>/overview.png)")
	width := fs.Int("width", 3200, "target overview width in pixels")
	fs.Parse(args)
	w, done, _, err := c.load()
	if err != nil {
		return err
	}
	defer done()
	w.Edges = c.edges
	sum, err := w.WriteOutputs(c.out)
	if err != nil {
		return err
	}
	if *png == "" {
		*png = c.out + "/overview.png"
	}
	if err := RenderWorld(w, *png, *width); err != nil {
		return err
	}
	fmt.Printf("overworld %d placed %d groups %d pairs %d crossings %d clean %d issues %d maps clean %d needing edits %d keep-portals %d\n",
		sum.OverworldMaps, sum.PlacedMaps, sum.Components, sum.SeamPairs, sum.Crossings, sum.CleanCrossings, sum.ConflictCrossings,
		sum.CleanMaps, sum.ConflictMaps, sum.KeepPortals)
	return nil
}
