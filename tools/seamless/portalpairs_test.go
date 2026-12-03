package main

import (
	"testing"
)

// t525u / t527u / t528u: pair rules and the group-3 portal-only maps in plan.yaml, and what a pair rule does
// to a world.

func TestPlanYamlPortalPairsAndGroup3(t *testing.T) {
	p, err := LoadPlan("plan.yaml")
	if err != nil {
		t.Fatal(err)
	}
	pp := p.portalPairKeys()
	for _, q := range [][2]string{{"ve_fild06", "veins"}, {"ve_fild05", "ve_fild04"}, {"mid_camp", "dali"}, {"dali", "dic_fild02"}, {"mid_camp", "dic_fild02"}, {"mid_camp", "dicastes01"}} {
		if !pp[pairKey(q[0], q[1])] || !pp[pairKey(q[1], q[0])] {
			t.Errorf("pair %v is not a portal-only pair", q)
		}
	}
	// a pair rule is not a whole-map rule: the maps themselves stay in the tiling
	only := map[string]bool{}
	for _, n := range p.PortalOnly {
		only[n] = true
	}
	for _, n := range []string{"ve_fild06", "veins", "ve_fild05", "ve_fild04", "mid_camp", "dali", "dic_fild02", "dicastes01"} {
		if only[n] {
			t.Errorf("%s must stay in the world: the pair rule only keeps its warps", n)
		}
	}
	// group 3: every map is reachable by portal only
	for _, n := range []string{"bif_fild01", "bif_fild02", "ecl_fild01", "eclage", "mora"} {
		if !only[n] {
			t.Errorf("group 3 map %s should be portal_only", n)
		}
	}
}

// a pair rule turns the pairs warps into kept portals and gives the pair no crossing
