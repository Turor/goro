package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Metrics are the headline numbers compared before and after a plan.
type Metrics struct {
	Placed          int     `json:"placed_maps"`
	Groups          int     `json:"groups"`
	LargestGroup    int     `json:"largest_group"`
	Pairs           int     `json:"pairs"`
	LinkPairs       int     `json:"plan_link_pairs"`
	Loops           int     `json:"independent_loops"` // pairs - maps + groups
	LoopEdgesBad    int     `json:"loop_edges_error_gt3"`
	LateralBad      int     `json:"crossings_lateral_error_gt3"`
	CornerLoops     int     `json:"local_corner_loops"`
	LocalOverlaps   int     `json:"local_neighbour_overlaps"`
	NonNbrOverlaps  int     `json:"global_non_neighbour_overlaps"`
	NonNbrCells     int     `json:"global_non_neighbour_overlap_cells"`
	WorstCornerLoop float64 `json:"worst_corner_loop_cells"`
}

func (w *World) metrics() Metrics {
	m := Metrics{Placed: len(w.Pos), Groups: len(w.Components), Pairs: len(w.Pairs)}
	if len(w.Components) > 0 {
		m.LargestGroup = len(w.Components[0])
	}
	for _, p := range w.Pairs {
		if p.Link != "" {
			m.LinkPairs++
		}
		if !p.TreeEdge && p.LoopError > 3 {
			m.LoopEdgesBad++
		}
	}
	m.Loops = m.Pairs - m.Placed + m.Groups
	for _, c := range w.Crossings {
		if abs(c.LateralErr) > 3 {
			m.LateralBad++
		}
	}
	for _, l := range w.LocalFrames() {
		if l.Kind == "corner loop" {
			m.CornerLoops++
			m.WorstCornerLoop = math.Max(m.WorstCornerLoop, l.Error)
		} else {
			m.LocalOverlaps++
		}
	}
	for _, o := range w.Overlaps {
		if !o.Adjacent {
			m.NonNbrOverlaps++
			m.NonNbrCells += o.Cells
		}
	}
	return m
}

// PlanReport is plan-report.json.
type PlanReport struct {
	Plan          string          `json:"plan"`
	Entries       []PlanResult    `json:"entries"`
	Before        Metrics         `json:"before"` // scan without the plan
	After         Metrics         `json:"after"`  // keep_portal + links applied
	ClosedLoops   []LinkClosure   `json:"closed_loops"`
	ProblemCorner []LocalConflict `json:"problem_corners"`
	NewOverlaps   []Overlap       `json:"new_non_neighbour_overlaps"`
	EstCellsTotal int             `json:"est_cells_total"`
	Alternatives  []Alternative   `json:"alternatives,omitempty"`
}

// Alternative is the layout with one link moved to its searched offset.
type Alternative struct {
	ID      string  `json:"id"`
	Offset  Pt      `json:"offset"`
	Metrics Metrics `json:"metrics"`
}

// LinkClosure is a plan link that closes a loop with existing portals.
type LinkClosure struct {
	ID       string  `json:"id"`
	A        string  `json:"a"`
	B        string  `json:"b"`
	Closure  float64 `json:"closure_cells"`  // link offset vs existing portal path
	Residual float64 `json:"residual_cells"` // after the re-solve
}

func runPlan(args []string) error {
	fs := flag.NewFlagSet("plan", flag.ExitOnError)
	var c common
	c.flags(fs)
	planPath := fs.String("plan", "tools/seamless/plan.yaml", "edit plan")
	export := fs.String("export", "", "write 3D viewer data (index.json + per-map heightfields) here")
	step := fs.Int("step", 2, "viewer heightfield sampling step in cells")
	width := fs.Int("width", 2600, "overview width in pixels")
	fs.Parse(args)
	p, err := LoadPlan(*planPath)
	if err != nil {
		return err
	}
	maps, warps, a, err := c.loadMaps()
	if err != nil {
		return err
	}
	defer a.Close()
	before := BuildWorld(maps, warps, c.thresh, c.anchor)
	keep := p.keepPairs()
	base := BuildWorldOpts(maps, warps, c.thresh, c.anchor, Options{Keep: keep})
	var res []PlanResult
	var links []Link
	for _, e := range p.Entries {
		var r PlanResult
		if linkTypes[e.Type] {
			wd := e.Width
			if wd == 0 {
				wd = p.Width
			}
			r = resolveLink(base, e, wd, p.Band)
			if r.Status == "ok" && r.NewLink {
				links = append(links, Link{ID: e.ID, A: e.Maps[0], B: e.Maps[1], Offset: *r.Offset})
			}
		} else {
			r = resolveOther(base, e, p.Width)
		}
		res = append(res, r)
	}
	after := BuildWorldOpts(maps, warps, c.thresh, c.anchor, Options{Keep: keep, Links: links})
	rep := PlanReport{Plan: *planPath, Entries: res, Before: before.metrics(), After: after.metrics()}
	for _, r := range res {
		rep.EstCellsTotal += r.EstCells
	}
	for _, pr := range after.Pairs {
		if pr.Link == "" {
			continue
		}
		var cl float64
		for _, r := range res {
			if r.ID == pr.Link {
				cl = r.LoopClosure
			}
		}
		rep.ClosedLoops = append(rep.ClosedLoops, LinkClosure{pr.Link, pr.A, pr.B, cl, round2(pr.Residual)})
	}
	for _, l := range after.LocalFrames() {
		if l.Kind == "corner loop" {
			rep.ProblemCorner = append(rep.ProblemCorner, l)
		}
	}
	sort.SliceStable(rep.ProblemCorner, func(i, j int) bool { return rep.ProblemCorner[i].Error > rep.ProblemCorner[j].Error })
	old := map[[2]string]bool{}
	for _, o := range before.Overlaps {
		if !o.Adjacent {
			old[pairKey(o.A, o.B)] = true
		}
	}
	for _, o := range after.Overlaps {
		if !o.Adjacent && !old[pairKey(o.A, o.B)] {
			rep.NewOverlaps = append(rep.NewOverlaps, o)
		}
	}
	out := c.out
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	if _, err := after.WriteOutputs(filepath.Join(out, "plan")); err != nil {
		return err
	}
	if err := RenderWorld(after, filepath.Join(out, "plan", "overview.png"), *width); err != nil {
		return err
	}
	for _, f := range p.Focus {
		if err := RenderFocus(after, f, res, filepath.Join(out, "plan", "focus-"+f.Name+".png"), 1800); err != nil {
			return fmt.Errorf("focus %s: %w", f.Name, err)
		}
	}
	for _, r := range res {
		if r.BestOffset == nil || !r.NewLink {
			continue
		}
		alt := append([]Link(nil), links...)
		for i := range alt {
			if alt[i].ID == r.ID {
				alt[i].Offset = *r.BestOffset
			}
		}
		aw := BuildWorldOpts(maps, warps, c.thresh, c.anchor, Options{Keep: keep, Links: alt})
		rep.Alternatives = append(rep.Alternatives, Alternative{r.ID, *r.BestOffset, aw.metrics()})
		for _, f := range p.Focus {
			if hasAll(f.Maps, r.Maps) {
				f.Name += "-best"
				f.Title += fmt.Sprintf(" - searched offset %d,%d", r.BestOffset.X, r.BestOffset.Y)
				if err := RenderFocus(aw, f, res, filepath.Join(out, "plan", "focus-"+f.Name+".png"), 1800); err != nil {
					return err
				}
			}
		}
	}
	b, _ := json.MarshalIndent(rep, "", "  ")
	if err := os.WriteFile(filepath.Join(out, "plan-report.json"), append(b, '\n'), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "plan-report.md"), []byte(rep.markdown()), 0o644); err != nil {
		return err
	}
	if *export != "" {
		if err := ExportViewer(after, res, p.Focus, *export, *step); err != nil {
			return err
		}
	}
	fmt.Printf("plan: %d entries, %d new links; groups %d->%d, placed %d->%d, corner loops %d->%d (worst %.1f), lateral>3 %d->%d, est cells %d\n",
		len(res), len(links), rep.Before.Groups, rep.After.Groups, rep.Before.Placed, rep.After.Placed,
		rep.Before.CornerLoops, rep.After.CornerLoops, rep.After.WorstCornerLoop, rep.Before.LateralBad, rep.After.LateralBad, rep.EstCellsTotal)
	return nil
}

func hasAll(set, want []string) bool {
	in := map[string]bool{}
	for _, s := range set {
		in[s] = true
	}
	for _, w := range want {
		if !in[w] {
			return false
		}
	}
	return true
}

func (r PlanReport) markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Seamless edit plan report\n\nPlan: `%s`. Cells are GAT cells; regions are inclusive local cell boxes `x0,y0..x1,y1`.\n\n", r.Plan)
	b.WriteString("Gaps are measured in the frame named under *offset from*: the local frame (portal pair or the common neighbour's view, the chosen direction) when there is one. *Global gap* is the same link on the single global sheet.\n\n")
	b.WriteString("| id | type | maps | offset from | gap | global gap | est cells | regions | notes |\n|---|---|---|---|---|---|---|---|---|\n")
	for _, e := range r.Entries {
		var regs []string
		for _, n := range e.Maps {
			if g, ok := e.Regions[n]; ok && !g.Empty() {
				regs = append(regs, fmt.Sprintf("%s %d,%d..%d,%d", n, g.X0, g.Y0, g.X1, g.Y1))
			}
		}
		st := e.Detail
		if e.Status != "ok" {
			st = "**" + e.Status + "**: " + st
		}
		gg := ""
		if e.GlobalGap >= 0 && linkTypes[e.Type] && e.Status == "ok" {
			gg = fmt.Sprintf("%.0f", e.GlobalGap)
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %.0f | %s | %d | %s | %s |\n", e.ID, e.Type, strings.Join(e.Maps, ", "), e.OffsetSource, e.Gap, gg, e.EstCells, strings.Join(regs, "; "), strings.ReplaceAll(st, "|", "/"))
	}
	fmt.Fprintf(&b, "\nEstimated cells to edit in total: %d\n\n", r.EstCellsTotal)
	b.WriteString("## Before / after\n\n| metric | before | after |\n|---|---|---|\n")
	row := func(n string, x, y any) { fmt.Fprintf(&b, "| %s | %v | %v |\n", n, x, y) }
	row("placed maps", r.Before.Placed, r.After.Placed)
	row("groups", r.Before.Groups, r.After.Groups)
	row("largest group", r.Before.LargestGroup, r.After.LargestGroup)
	row("pairs (plan links)", fmt.Sprintf("%d (%d)", r.Before.Pairs, r.Before.LinkPairs), fmt.Sprintf("%d (%d)", r.After.Pairs, r.After.LinkPairs))
	row("independent loops", r.Before.Loops, r.After.Loops)
	row("loop edges error >3", r.Before.LoopEdgesBad, r.After.LoopEdgesBad)
	row("crossings lateral error >3", r.Before.LateralBad, r.After.LateralBad)
	row("local corner loops (worst cells)", fmt.Sprintf("%d (%.1f)", r.Before.CornerLoops, r.Before.WorstCornerLoop), fmt.Sprintf("%d (%.1f)", r.After.CornerLoops, r.After.WorstCornerLoop))
	row("local neighbour overlaps", r.Before.LocalOverlaps, r.After.LocalOverlaps)
	row("global non-neighbour overlaps (cells)", fmt.Sprintf("%d (%d)", r.Before.NonNbrOverlaps, r.Before.NonNbrCells), fmt.Sprintf("%d (%d)", r.After.NonNbrOverlaps, r.After.NonNbrCells))
	for _, a := range r.Alternatives {
		fmt.Fprintf(&b, "| with %s at searched offset %d,%d: global non-neighbour overlaps (cells) | | %d (%d) |\n", a.ID, a.Offset.X, a.Offset.Y, a.Metrics.NonNbrOverlaps, a.Metrics.NonNbrCells)
	}
	b.WriteString("\n## Plan links in the solve\n\n| id | maps | global sheet vs link offset | residual after solve |\n|---|---|---|---|\n")
	for _, l := range r.ClosedLoops {
		fmt.Fprintf(&b, "| %s | %s, %s | %.1f | %.1f |\n", l.ID, l.A, l.B, l.Closure, l.Residual)
	}
	b.WriteString("\n## Remaining corner loops (local frames)\n\n| map | neighbours | error cells |\n|---|---|---|\n")
	for i, l := range r.ProblemCorner {
		if i >= 25 {
			break
		}
		fmt.Fprintf(&b, "| %s | %s, %s | %.1f |\n", l.Map, l.N1, l.N2, l.Error)
	}
	if len(r.NewOverlaps) > 0 {
		b.WriteString("\n## New global overlaps (non-neighbours)\n\n| maps | walkable cells |\n|---|---|\n")
		for _, o := range r.NewOverlaps {
			fmt.Fprintf(&b, "| %s, %s | %d |\n", o.A, o.B, o.Cells)
		}
	}
	return b.String()
}
