package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
)

func itoa(n int) string { return strconv.Itoa(n) }

// Summary holds the headline numbers.
type Summary struct {
	MapsSeen          int            `json:"maps_seen"`
	ByClass           map[string]int `json:"maps_by_class"`
	OverworldMaps     int            `json:"overworld_maps"`
	OverworldMissing  []string       `json:"overworld_missing_gat"`
	PlacedMaps        int            `json:"placed_maps"`
	IsolatedOverworld []string       `json:"overworld_without_seams"`
	Components        int            `json:"components"`
	Warps             int            `json:"warps"`
	WarpsByKind       map[string]int `json:"warps_by_kind"`
	SeamPairs         int            `json:"seam_pairs"`
	Crossings         int            `json:"crossings"`
	CleanCrossings    int            `json:"clean_crossings"`
	ConflictCrossings int            `json:"conflicting_crossings"`
	CleanMaps         int            `json:"clean_placed_maps"`
	ConflictMaps      int            `json:"conflicting_maps"`
	KeepPortals       int            `json:"keep_portals"`
	KeepByReason      map[string]int `json:"keep_by_reason"`
	LoopEdges         int            `json:"loop_closing_edges"`
	LoopEdgesBad      int            `json:"loop_edges_error_gt3"`
	SharedSides       int            `json:"shared_sides"`
	NonNbrOverlaps    int            `json:"non_neighbour_overlaps"`
	IssueCounts       map[string]int `json:"crossing_issue_counts"`
	LocalCornerLoops  int            `json:"local_frame_corner_loops"`
	LocalOverlaps     int            `json:"local_frame_neighbour_overlaps"`
	LocalMapsAffected int            `json:"local_frame_maps_affected"`
	BorderLinked      []BorderLink   `json:"border_linked_non_overworld"`
	Edges             *EdgeFlatten   `json:"edge_flatten,omitempty"`
}

func (w *World) Summarize() Summary {
	s := Summary{ByClass: map[string]int{}, WarpsByKind: map[string]int{}, KeepByReason: map[string]int{}, IssueCounts: map[string]int{}}
	s.MapsSeen = len(w.Maps)
	for _, n := range sortedKeys(w.Maps) {
		m := w.Maps[n]
		s.ByClass[m.Class]++
		if isOverworld(m.Class) {
			s.OverworldMaps++
			if !m.HasGAT {
				s.OverworldMissing = append(s.OverworldMissing, n)
			} else if _, ok := w.Pos[n]; !ok {
				s.IsolatedOverworld = append(s.IsolatedOverworld, n)
			}
		}
	}
	s.PlacedMaps = len(w.Pos)
	s.Components = len(w.Components)
	s.Warps = len(w.Warps)
	for _, wp := range w.Warps {
		s.WarpsByKind[wp.Kind]++
	}
	s.SeamPairs = len(w.Pairs)
	s.Crossings = len(w.Crossings)
	for _, c := range w.Crossings {
		for _, is := range c.Issues {
			s.IssueCounts[is]++
		}
		if len(c.Issues) == 0 {
			s.CleanCrossings++
		} else {
			s.ConflictCrossings++
		}
	}
	for n := range w.Pos {
		if w.Conflicting(n) {
			s.ConflictMaps++
		} else {
			s.CleanMaps++
		}
	}
	s.KeepPortals = len(w.Keep)
	for _, k := range w.Keep {
		r := k.Reason
		s.KeepByReason[r]++
	}
	for _, p := range w.Pairs {
		if !p.TreeEdge {
			s.LoopEdges++
			if p.LoopError > 3 {
				s.LoopEdgesBad++
			}
		}
	}
	for _, sides := range w.SideNbrs {
		for _, nb := range sides {
			if len(nb) > 1 {
				s.SharedSides++
			}
		}
	}
	for _, o := range w.Overlaps {
		if !o.Adjacent {
			s.NonNbrOverlaps++
		}
	}
	aff := map[string]bool{}
	for _, lc := range w.LocalFrames() {
		aff[lc.Map] = true
		if lc.Kind == "corner loop" {
			s.LocalCornerLoops++
		} else {
			s.LocalOverlaps++
		}
	}
	s.LocalMapsAffected = len(aff)
	s.BorderLinked = w.borderLinked()
	s.Edges = w.Edges
	return s
}

type layoutEntry struct {
	X         int     `json:"x"`
	Y         int     `json:"y"`
	Z         float64 `json:"z"`
	W         int     `json:"w"`
	H         int     `json:"h"`
	Class     string  `json:"class"`
	Component int     `json:"component"`
	Mobs      int     `json:"mobs"`
	Conflict  bool    `json:"needs_edit"`
}

type crossingOut struct {
	A        string   `json:"a"`
	B        string   `json:"b"`
	PortalA  Pt       `json:"portal_a"`
	PortalB  Pt       `json:"portal_b"`
	ArriveA  Pt       `json:"arrive_a"`
	ArriveB  Pt       `json:"arrive_b"`
	SideA    Side     `json:"side_a"`
	SideB    Side     `json:"side_b"`
	Offset   Pt       `json:"offset_b_in_a"`
	Residual float64  `json:"residual"`
	SeamMM   string   `json:"seam_walk_mismatch"`
	SeamDH   float64  `json:"seam_roughness"`
	CutDist  int      `json:"cut_cells_from_portal"`
	SeamDZ   float64  `json:"seam_height_offset"`
	Axial    int      `json:"axial_error"`
	Lateral  int      `json:"lateral_error"`
	ZRes     float64  `json:"height_loop_residual"`
	DepthA   int      `json:"portal_depth_a"`
	DepthB   int      `json:"portal_depth_b"`
	AtPortal string   `json:"walk_mismatch_if_cut_at_portal"`
	Issues   []string `json:"issues,omitempty"`
	WarpA    string   `json:"warp_a"`
	WarpB    string   `json:"warp_b"`
}

func (w *World) warpRef(id int) string {
	wp := w.Warps[id]
	return fmt.Sprintf("%s:%d %s", wp.File, wp.Line, wp.Name)
}

// WriteOutputs writes layout.json, crossings.json, keep-portals.json,
// conflicts.md and summary.json into dir.
func (w *World) WriteOutputs(dir string) (Summary, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Summary{}, err
	}
	sum := w.Summarize()
	layout := map[string]layoutEntry{}
	for n, p := range w.Pos {
		m := w.Maps[n]
		layout[n] = layoutEntry{p.X, p.Y, round2(w.Z[n]), m.W, m.H, m.Class, w.Component[n], m.Mobs, w.Conflicting(n)}
	}
	var cs []crossingOut
	for _, c := range w.Crossings {
		cs = append(cs, crossingOut{c.A, c.B, c.PortalA, c.PortalB, c.ArriveA, c.ArriveB, c.SideA, c.SideB, c.Offset,
			round2(c.Residual), fmt.Sprintf("%d/%d", c.SeamWalkMM, c.SeamCells), round2(c.SeamDH), c.CutDist, round2(c.SeamDZ), c.AxialErr, c.LateralErr, round2(c.ZResidual), c.DepthA, c.DepthB,
			fmt.Sprintf("%d/%d", c.PortalDead, c.PortalCells), c.Issues,
			w.warpRef(c.WarpA), w.warpRef(c.WarpB)})
	}
	type keepOut struct {
		KeepPortal
		Where string `json:"where"`
	}
	var ks []keepOut
	for _, k := range w.Keep {
		ks = append(ks, keepOut{k, w.warpRef(k.Warp)})
	}
	files := map[string]any{"layout.json": layout, "crossings.json": cs, "keep-portals.json": ks, "summary.json": sum, "scores.json": w.Scores, "local-frames.json": w.LocalFrames()}
	for name, v := range files {
		b, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			return sum, err
		}
		if err := os.WriteFile(dir+"/"+name, append(b, '\n'), 0o644); err != nil {
			return sum, err
		}
	}
	return sum, os.WriteFile(dir+"/conflicts.md", []byte(w.markdown(sum)), 0o644)
}

func round2(f float64) float64 { return math.Round(f*100) / 100 }

func (w *World) markdown(s Summary) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Seamless overworld scan\n\n")
	fmt.Fprintf(&b, "- Maps seen: %d (%s)\n", s.MapsSeen, classLine(s.ByClass))
	fmt.Fprintf(&b, "- Overworld maps (town+field): %d, placed in the world graph: %d in %d connected groups\n", s.OverworldMaps, s.PlacedMaps, s.Components)
	fmt.Fprintf(&b, "- Warps parsed: %d (%s)\n", s.Warps, classLine(s.WarpsByKind))
	fmt.Fprintf(&b, "- Seam pairs: %d, crossings: %d (clean %d, with issues %d)\n", s.SeamPairs, s.Crossings, s.CleanCrossings, s.ConflictCrossings)
	fmt.Fprintf(&b, "- Crossing issues: %s\n", classLine(s.IssueCounts))
	fmt.Fprintf(&b, "- Placed maps clean: %d, needing edits: %d\n", s.CleanMaps, s.ConflictMaps)
	fmt.Fprintf(&b, "- Loop-closing edges: %d (%d with closure error > 3 cells)\n", s.LoopEdges, s.LoopEdgesBad)
	fmt.Fprintf(&b, "- Shared sides: %d, overlaps with non-neighbours: %d\n", s.SharedSides, s.NonNbrOverlaps)
	fmt.Fprintf(&b, "- Local frames (neighbours placed by pair offset, as a player sees them): %d corner loops > 3 cells, %d neighbour overlaps, on %d maps\n", s.LocalCornerLoops, s.LocalOverlaps, s.LocalMapsAffected)
	fmt.Fprintf(&b, "- Portals that stay portals: %d (%s)\n", s.KeepPortals, classLine(s.KeepByReason))
	if e := s.Edges; e != nil && e.Band > 0 {
		fmt.Fprintf(&b, "- Edge artifacts: border walls within %d cells that jump more than %.0f against the inner height were flattened: %d cells (%d walkable) on %d maps\n", e.Band, e.Thresh, e.Cells, e.Walk, e.Maps)
	}
	fmt.Fprintf(&b, "\n")
	if len(s.BorderLinked) > 0 {
		fmt.Fprintf(&b, "## Non-overworld maps with border portals to the overworld\n\nDungeon/other maps joined to a town or field by edge portals both ways: candidates for a missing town/field class (add them to classes_default.txt or -classes).\n\n| Map | Class | Overworld partner | Border warps |\n|---|---|---|---|\n")
		for _, l := range s.BorderLinked {
			fmt.Fprintf(&b, "| %s | %s | %s | %d |\n", l.Map, l.Class, l.Partner, l.Warps)
		}
		fmt.Fprintf(&b, "\n")
	}
	fmt.Fprintf(&b, "## Maps ranked by editing needed\n\n| # | Map | Score | Why |\n|---|---|---|---|\n")
	for i, sc := range w.Scores {
		if i >= 60 {
			break
		}
		fmt.Fprintf(&b, "| %d | %s | %.0f | %s |\n", i+1, sc.Map, sc.Score, strings.Join(dedupe(sc.Reasons), "; "))
	}
	fmt.Fprintf(&b, "\n## Crossing edit plan (worst 80 by edit size)\n\n")
	fmt.Fprintf(&b, "Axial = pad or trim this many border cells; lateral = move the road/portal this many cells along the seam; z = height offset the map gets at runtime; hard edge = cosmetic blend columns.\n\n")
	fmt.Fprintf(&b, "| A | B | Sides | Axial | Lateral | Cut | z | Rough | Hard edge | Issues |\n|---|---|---|---|---|---|---|---|---|---|\n")
	cs := append([]*Crossing(nil), w.Crossings...)
	sort.Slice(cs, func(i, j int) bool {
		ei := abs(cs[i].LateralErr)*3 + abs(cs[i].AxialErr) + len(cs[i].Issues)
		ej := abs(cs[j].LateralErr)*3 + abs(cs[j].AxialErr) + len(cs[j].Issues)
		return ei > ej
	})
	for i, c := range cs {
		if i >= 80 {
			break
		}
		fmt.Fprintf(&b, "| %s | %s | %s/%s | %d | %d | %+d | %.1f | %.1f | %d/%d | %s |\n", c.A, c.B, c.SideA, c.SideB, c.AxialErr, c.LateralErr,
			c.CutDist, c.SeamDZ, c.SeamDH, c.SeamWalkMM, c.SeamCells, strings.Join(c.Issues, "; "))
	}
	fmt.Fprintf(&b, "\n## Loop closure errors (non-tree edges)\n\n| Pair | Error (cells) |\n|---|---|\n")
	ps := append([]*Pair(nil), w.Pairs...)
	sort.Slice(ps, func(i, j int) bool { return ps[i].LoopError > ps[j].LoopError })
	for i, p := range ps {
		if p.TreeEdge || i >= 40 {
			continue
		}
		fmt.Fprintf(&b, "| %s - %s | %.1f |\n", p.A, p.B, p.LoopError)
	}
	fmt.Fprintf(&b, "\n## Overlaps with non-neighbours\n\n| A | B | Walkable cells in both |\n|---|---|---|\n")
	for _, o := range w.Overlaps {
		if !o.Adjacent {
			fmt.Fprintf(&b, "| %s | %s | %d |\n", o.A, o.B, o.Cells)
		}
	}
	fmt.Fprintf(&b, "\n## Overworld maps with no seam\n\n%s\n", strings.Join(s.IsolatedOverworld, ", "))
	if len(s.OverworldMissing) > 0 {
		fmt.Fprintf(&b, "\nMissing client GAT: %s\n", strings.Join(s.OverworldMissing, ", "))
	}
	var other []string
	for _, n := range sortedKeys(w.Maps) {
		if w.Maps[n].Class == "other" {
			other = append(other, n)
		}
	}
	fmt.Fprintf(&b, "\n## Unclassified maps (treated as not overworld; add to classes.txt to change)\n\n%s\n", strings.Join(other, ", "))
	return b.String()
}

func classLine(m map[string]int) string {
	var parts []string
	for _, k := range sortedKeys(m) {
		parts = append(parts, fmt.Sprintf("%s %d", k, m[k]))
	}
	return strings.Join(parts, ", ")
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
