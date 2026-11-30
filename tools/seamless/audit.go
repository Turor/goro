package main

import "sort"

// BorderLink is a map kept out of the overworld (dungeon/other class) that
// is joined to an overworld map by border portals in both directions, the
// shape of a missing seam: such a map may be a town or field the class rules
// missed (glast_01 was one).
type BorderLink struct {
	Map     string `json:"map"`
	Class   string `json:"class"`
	Partner string `json:"partner"`
	Warps   int    `json:"warps"` // border warps both ways
}

// borderLinked lists dungeon/other maps with border portal pairs to the
// overworld. Interiors, instances and variants are never candidates.
func (w *World) borderLinked() []BorderLink {
	type key struct{ m, o string }
	dir := map[key][2]int{} // [0]: m->o, [1]: o->m
	for _, wp := range w.Warps {
		a, b := w.Maps[wp.Src], w.Maps[wp.Dst]
		if a == nil || b == nil || !a.HasGAT || !b.HasGAT || wp.Src == wp.Dst || wp.Kind == "script-multi" {
			continue
		}
		var k key
		var d int
		switch {
		case candClass(a.Class) && isOverworld(b.Class):
			k, d = key{wp.Src, wp.Dst}, 0
		case isOverworld(a.Class) && candClass(b.Class):
			k, d = key{wp.Dst, wp.Src}, 1
		default:
			continue
		}
		if _, depth := sideOf(a, wp.X, wp.Y, 1<<30); depth > w.Thresh {
			continue
		}
		if _, depth := sideOf(b, wp.DX, wp.DY, 1<<30); depth > w.Thresh+5 {
			continue
		}
		c := dir[k]
		c[d]++
		dir[k] = c
	}
	var out []BorderLink
	for k, c := range dir {
		if c[0] > 0 && c[1] > 0 {
			out = append(out, BorderLink{k.m, w.Maps[k.m].Class, k.o, c[0] + c[1]})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Map != out[j].Map {
			return out[i].Map < out[j].Map
		}
		return out[i].Partner < out[j].Partner
	})
	return out
}

func candClass(c string) bool { return c == "dungeon" || c == "other" }
