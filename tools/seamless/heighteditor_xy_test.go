package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// The combined layout + height file the editor writes is read by the pipeline's two loaders
// (moves and z_offsets), and with the plan's layout_snaps added on top the layout is exactly the
// one the editor showed plus the edits: the snaps are not applied twice.
func TestHeightEditorLayoutExportIngestsWithoutDoubleSnaps(t *testing.T) {
	// the build: layout_override moves + layout_snaps summed (what index.json "override" holds)
	fileMovesNow := map[string][2]int{"um_fild02": {105, 191}, "um_fild03": {101, 206}, "cmd_fild01": {107, 222}}
	snaps := map[string][2]int{"um_fild02": {-4, 0}, "yuno_fild12": {0, 4}}
	override := map[string][2]int{}
	for n, v := range fileMovesNow {
		override[n] = v
	}
	for n, s := range snaps {
		o := override[n]
		override[n] = [2]int{o[0] + s[0], o[1] + s[1]}
	}
	edits := map[string][2]int{"cmd_fild01": {3, -2}, "um_fild02": {1, 0}, "yuno_fild12": {-2, 0}}
	zoff := map[string]float64{"cmd_fild01": 1.25, "um_fild03": -0.5}
	oj, _ := json.Marshal(override)
	sj, _ := json.Marshal(snaps)
	ej, _ := json.Marshal(edits)
	zj, _ := json.Marshal(zoff)
	out := runHeightLib(t, `
const moves = fileMoves(`+string(oj)+`, `+string(sj)+`, `+string(ej)+`);
const txt = lxExport(moves, `+string(zj)+`, 'test');
const back = lxImport(txt);
const ed2 = editsFromMoves(back.moves, `+string(oj)+`, `+string(sj)+`);
return { txt, moves, back, ed2, none: fileMoves(`+string(oj)+`, `+string(sj)+`, {}) };`)
	var r struct {
		Txt   string
		Moves map[string][2]int
		Back  struct {
			Moves    map[string][2]int
			Z        map[string]float64
			HasMoves bool
		}
		Ed2  map[string][2]int
		None map[string][2]int
	}
	if err := json.Unmarshal(out, &r); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	// no edits: the export is the layout_override file as it is now (snaps removed again)
	for n, v := range fileMovesNow {
		if r.None[n] != v {
			t.Errorf("unedited export of %s = %v, the file has %v", n, r.None[n], v)
		}
	}
	if len(r.None) != len(fileMovesNow) {
		t.Errorf("unedited export has extra moves: %v", r.None)
	}

	// the pipeline's loaders read the same file
	f := filepath.Join(t.TempDir(), "layout.yaml")
	if err := os.WriteFile(f, []byte(r.Txt), 0o644); err != nil {
		t.Fatal(err)
	}
	mv, err := loadLayoutMoves(f)
	if err != nil {
		t.Fatalf("%v\n%s", err, r.Txt)
	}
	zo, err := loadZOffsetFile(f)
	if err != nil {
		t.Fatal(err)
	}
	if zo["cmd_fild01"] != 1.25 || zo["um_fild03"] != -0.5 || len(zo) != 2 {
		t.Fatalf("z_offsets %v\n%s", zo, r.Txt)
	}
	// planrun adds the snaps on top of the file's moves: that must be the displayed layout + edits
	total := map[string]Pt{}
	for n, p := range mv {
		total[n] = p
	}
	for n, s := range snaps {
		total[n] = total[n].Add(Pt{s[0], s[1]})
	}
	for _, n := range []string{"um_fild02", "um_fild03", "cmd_fild01", "yuno_fild12"} {
		want := Pt{override[n][0] + edits[n][0], override[n][1] + edits[n][1]}
		if total[n] != want {
			t.Errorf("%s: pipeline places it at move %v, the editor showed %v + edit %v = %v", n, total[n], override[n], edits[n], want)
		}
	}
	// importing the file back restores the edits exactly
	for n, e := range edits {
		if r.Ed2[n] != e {
			t.Errorf("import edit of %s = %v, want %v", n, r.Ed2[n], e)
		}
	}
	if len(r.Ed2) != len(edits) {
		t.Errorf("import edits %v", r.Ed2)
	}
	// um_fild03 was not edited: its move is exactly the one in the file now
	if mv["um_fild03"] != (Pt{101, 206}) {
		t.Errorf("um_fild03 move changed: %v", mv["um_fild03"])
	}
}
