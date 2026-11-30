package main

import (
	"fmt"
	"os"
	"strings"

	"path"
	"sort"

	"github.com/kivutar/goro/res"
	"golang.org/x/text/encoding/korean"
)

// TownMaps is the default --map-models set: the main towns and cities.
var townMaps = []string{
	"prontera", "geffen", "payon", "morocc", "alberta", "izlude", "aldebaran",
	"yuno", "comodo", "umbala", "niflheim", "louyang", "ayothaya", "amatsu",
	"gonryun", "einbroch", "einbech", "lighthalzen", "hugel", "rachel", "veins",
	"moscovia", "brasilis", "dewata", "malangdo", "malaya", "eclage", "mora",
	"dicastes01", "mid_camp", "manuk", "splendide", "lasagna", "rockridge",
	"xmas", "jawaii", "lutie", "verus04", "harboro1", "rebel_in",
}

// runMapModels audits RSM models and textures for the named maps ("towns" for
// the built-in town list) and returns the exit code: 1 when any sampled
// texture or model fails to resolve.
func runMapModels(dataDir, spec string) int {
	manager, err := res.NewManager(dataDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	var maps []string
	for _, name := range strings.Split(spec, ",") {
		name = strings.TrimSpace(name)
		switch name {
		case "":
		case "towns":
			maps = append(maps, townMaps...)
		case "all":
			maps = append(maps, allMaps(manager)...)
		default:
			maps = append(maps, name)
		}
	}
	quiet := len(maps) > len(townMaps)
	failed := false
	var totals res.MapModelAudit
	fmt.Printf("%-14s %6s %6s %5s %5s %6s %8s %7s %8s %6s\n", "map", "placed", "models", "rsm2", "anim", "tex", "unres", "unused", "missing", "parse")
	for _, name := range maps {
		audit, err := res.AuditMapModels(manager, name)
		if err != nil {
			fmt.Printf("%-14s skipped: %s\n", name, strings.SplitN(err.Error(), "\n", 2)[0])
			continue
		}
		fmt.Printf("%-14s %6d %6d %5d %5d %6d %8d %7d %8d %6d\n", name, audit.Placements, audit.Models, audit.RSM2Models,
			len(audit.AnimatedModels), audit.Textures, len(audit.UnresolvedTexture), len(audit.UnresolvedUnused),
			len(audit.MissingModels), len(audit.ParseErrors))
		for _, model := range audit.AnimatedModels {
			if quiet {
				break
			}
			fmt.Printf("    animated   %s\n", displayName(model))
		}
		for _, texture := range audit.UnresolvedTexture {
			fmt.Printf("    unresolved %s\n", displayName(texture))
		}
		for _, texture := range audit.UnresolvedUnused {
			fmt.Printf("    unused     %s\n", displayName(texture))
		}
		for _, model := range audit.MissingModels {
			fmt.Printf("    missing    %s\n", displayName(model))
		}
		for _, failure := range audit.ParseErrors {
			fmt.Printf("    parse      %s\n", displayName(failure))
		}
		totals.Placements += audit.Placements
		totals.Models += audit.Models
		totals.RSM2Models += audit.RSM2Models
		totals.Textures += audit.Textures
		totals.AnimatedModels = append(totals.AnimatedModels, audit.AnimatedModels...)
		totals.UnresolvedTexture = append(totals.UnresolvedTexture, audit.UnresolvedTexture...)
		totals.UnresolvedUnused = append(totals.UnresolvedUnused, audit.UnresolvedUnused...)
		totals.MissingModels = append(totals.MissingModels, audit.MissingModels...)
		totals.ParseErrors = append(totals.ParseErrors, audit.ParseErrors...)
		if len(audit.UnresolvedTexture) > 0 || len(audit.MissingModels) > 0 || len(audit.ParseErrors) > 0 {
			failed = true
		}
	}
	fmt.Printf("%-14s %6d %6d %5d %5d %6d %8d %7d %8d %6d\n", "total", totals.Placements, totals.Models, totals.RSM2Models,
		len(totals.AnimatedModels), totals.Textures, len(totals.UnresolvedTexture), len(totals.UnresolvedUnused),
		len(totals.MissingModels), len(totals.ParseErrors))
	if failed {
		return 1
	}
	return 0
}

// displayName decodes the archive's CP949 bytes for the terminal.
func displayName(name string) string {
	decoded, err := korean.EUCKR.NewDecoder().String(name)
	if err != nil {
		return fmt.Sprintf("%q", name)
	}
	return decoded
}

// allMaps lists every RSW in the archives by map name.
func allMaps(manager *res.Manager) []string {
	seen := map[string]bool{}
	var out []string
	for _, archive := range manager.Archives {
		for _, name := range archive.Names() {
			lower := strings.ToLower(strings.ReplaceAll(name, "\\", "/"))
			if !strings.HasSuffix(lower, ".rsw") || !strings.HasPrefix(lower, "data/") || strings.Count(lower, "/") != 1 {
				continue
			}
			mapName := strings.TrimSuffix(path.Base(lower), ".rsw")
			if seen[mapName] {
				continue
			}
			seen[mapName] = true
			out = append(out, mapName)
		}
	}
	sort.Strings(out)
	return out
}
