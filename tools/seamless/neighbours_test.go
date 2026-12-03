package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

type nbFixture struct {
	Maps []struct {
		Name       string
		Group      int
		X, Y, W, H int
	}
	Drawn  map[string][4]int
	ZSeams []struct {
		A   string  `json:"a"`
		B   string  `json:"b"`
		Via string  `json:"via,omitempty"`
		N   int     `json:"n"`
		LA  float64 `json:"la"`
		LB  float64 `json:"lb"`
	} `json:"z_seams"`
}

func loadNbFixture(t *testing.T) (*nbFixture, *World) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "neighbours-index.json"))
	if err != nil {
		t.Fatal(err)
	}
	var f nbFixture
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	w := &World{Maps: map[string]*MapInfo{}, Pos: map[string]Pt{}, Drawn: map[string]DrawnBox{}}
	for _, m := range f.Maps {
		w.Maps[m.Name] = &MapInfo{W: m.W, H: m.H}
		w.Pos[m.Name] = Pt{X: m.X, Y: m.Y}
		if d, ok := f.Drawn[m.Name]; ok {
			w.Drawn[m.Name] = DrawnBox{West: d[0], South: d[1], East: d[2], North: d[3]}
		}
	}
	return &f, w
}

func (f *nbFixture) box(i int) [4]int {
	m := f.Maps[i]
	d, ok := f.Drawn[m.Name]
	if !ok {
		d = [4]int{0, 0, m.W - 1, m.H - 1}
	}
	return [4]int{m.X + d[0], m.Y + d[1], m.X + d[2], m.Y + d[3]}
}

// bruteContacts is the adjacency spelled out from the rule alone (gap of at most 3 cells or
// any overlap, 6 or more cells shared), independent of boxesContact.
func bruteContacts(f *nbFixture) map[string][]string {
	out := map[string][]string{}
	for i, m := range f.Maps {
		out[m.Name] = nil
		for j, o := range f.Maps {
			if i == j {
				continue
			}
			a, c := f.box(i), f.box(j)
			gx := max(c[0]-a[2], a[0]-c[2]) - 1 // gap along x (negative = overlap)
			gy := max(c[1]-a[3], a[1]-c[3]) - 1
			touch := false
			if gx >= gy {
				touch = gx <= 3 && min(a[3], c[3])-max(a[1], c[1])+1 >= 6
			} else {
				touch = gy <= 3 && min(a[2], c[2])-max(a[0], c[0])+1 >= 6
			}
			if touch {
				out[m.Name] = append(out[m.Name], o.Name)
			}
		}
		sort.Strings(out[m.Name])
	}
	return out
}

// For every map in a full build, the neighbours the editor lists are exactly the maps whose drawn
// edges touch or overlap it, in any group (t512u: the build's measured seams alone missed about
// half of them, such as um_fild03 and cmd_fild01).
func TestEditorNeighboursEqualGeometricAdjacency(t *testing.T) {
	f, w := loadNbFixture(t)
	want := bruteContacts(f)

	// the pipeline's own rule agrees with the spelled-out one
	pipe := geoContactPairs(w)
	total := 0
	for n, ns := range want {
		total += len(ns)
		for _, o := range ns {
			if !pipe[pairKey(n, o)] {
				t.Errorf("geoContactPairs misses %s / %s", n, o)
			}
		}
	}
	if total/2 != len(pipe) {
		t.Errorf("geoContactPairs has %d pairs, the rule gives %d", len(pipe), total/2)
	}
	if len(f.Maps) < 100 || total < 200 {
		t.Fatalf("fixture too small: %d maps, %d directed contacts", len(f.Maps), total)
	}

	// the editor's neighbour sets (proj-lib.js neighbourSets over the same boxes and the
	// build's measured seams) equal it for every map
	type jb struct {
		Name string         `json:"name"`
		B    map[string]int `json:"b"`
	}
	var items []jb
	for i, m := range f.Maps {
		b := f.box(i)
		items = append(items, jb{m.Name, map[string]int{"x0": b[0], "y0": b[1], "x1": b[2], "y1": b[3]}})
	}
	ij, _ := json.Marshal(items)
	sj, _ := json.Marshal(f.ZSeams)
	out := runProjLib(t, "const items = "+string(ij)+"; const seams = "+string(sj)+"; return neighbourSets(items, seams);")
	var got map[string][]string
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	for _, m := range f.Maps {
		if g, wn := strings.Join(got[m.Name], ","), strings.Join(want[m.Name], ","); g != wn {
			t.Errorf("%s: editor shows [%s], geometry says [%s]", m.Name, g, wn)
		}
	}
	if len(got) != len(f.Maps) {
		t.Errorf("editor covers %d maps, want %d", len(got), len(f.Maps))
	}

	// the report: how many maps the old, measured-seams-only list was short for
	old := map[string]map[string]bool{}
	for _, s := range f.ZSeams {
		if s.Via != "" {
			continue
		}
		for _, p := range [][2]string{{s.A, s.B}, {s.B, s.A}} {
			if old[p[0]] == nil {
				old[p[0]] = map[string]bool{}
			}
			old[p[0]][p[1]] = true
		}
	}
	short := 0
	for _, m := range f.Maps {
		for _, o := range want[m.Name] {
			if !old[m.Name][o] {
				short++
				break
			}
		}
	}
	t.Logf("%d maps, %d touching pairs; the measured-seam list was short for %d maps", len(f.Maps), total/2, short)

	has := func(a, b string) bool {
		for _, n := range want[a] {
			if n == b {
				return true
			}
		}
		return false
	}
	if !has("um_fild03", "cmd_fild01") || !has("cmd_fild01", "um_fild03") || !has("um_fild03", "um_fild02") {
		t.Errorf("um_fild03 neighbours %v", want["um_fild03"])
	}
}

func TestBoxesContact(t *testing.T) {
	a := wbox{0, 0, 99, 99}
	for _, c := range []struct {
		name string
		b    wbox
		want bool
	}{
		{"flush", wbox{100, 20, 199, 119}, true},
		{"gap 3", wbox{103, 0, 199, 99}, true},
		{"gap 4", wbox{104, 0, 199, 99}, false},
		{"overlap 2", wbox{98, 0, 199, 99}, true},
		{"overlap 16 (deliberate)", wbox{84, 0, 183, 99}, true},
		{"corner only", wbox{100, 97, 199, 199}, false},
		{"5 shared", wbox{100, 95, 199, 199}, false},
		{"6 shared", wbox{100, 94, 199, 199}, true},
	} {
		if got := boxesContact(a, c.b); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
		if got := boxesContact(c.b, a); got != c.want {
			t.Errorf("%s reversed: %v", c.name, got)
		}
	}
}

// the editor's contactOf (JS) and the pipeline's boxesContact (Go) are the same rule
func TestContactRuleParityJSGo(t *testing.T) {
	a := wbox{0, 0, 99, 99}
	var bs []wbox
	for _, dx := range []int{-120, -99, -84, -50, -2, 0, 3, 4, 20, 100, 103, 104, 130} {
		for _, dy := range []int{-120, -100, -94, -95, -16, 0, 5, 40, 94, 95, 99, 100, 104, 150} {
			bs = append(bs, wbox{dx, dy, dx + 99, dy + 99}, wbox{dx, dy, dx + 40, dy + 150})
		}
	}
	type jb struct{ X0, Y0, X1, Y1 int }
	js := make([]jb, len(bs))
	for i, b := range bs {
		js[i] = jb{b.X0, b.Y0, b.X1, b.Y1}
	}
	in, _ := json.Marshal(js)
	out := runProjLib(t, `const bs = `+string(in)+`.map(b => ({ x0: b.X0, y0: b.Y0, x1: b.X1, y1: b.Y1 }));
const a = { x0: 0, y0: 0, x1: 99, y1: 99 };
return bs.map(b => !!contactOf(a, b) && !!contactOf(b, a));`)
	var got []bool
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	n := 0
	for i, b := range bs {
		want := boxesContact(a, b) && boxesContact(b, a)
		if got[i] != want {
			t.Errorf("box %+v: js %v go %v", b, got[i], want)
		}
		if want {
			n++
		}
	}
	if n < 20 || n > len(bs)-20 {
		t.Fatalf("degenerate sweep: %d of %d touch", n, len(bs))
	}
}
