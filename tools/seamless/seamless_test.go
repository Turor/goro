package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseWarpsAndScripts(t *testing.T) {
	d := &HercData{Towns: map[string]bool{}, Maps: map[string]bool{}, MobsOn: map[string]int{}}
	scripts := map[string]scriptPortal{}
	var dups []Warp
	text := "prontera,156,22,0\twarp\tprt001\t3,2,prt_fild08,170,375\n" +
		"// prontera,1,1,0\twarp\tcommented\t1,1,x,1,1\n" +
		"prontera\tmapflag\ttown\n" +
		"prt_fild08,0,0,0,0\tmonster\tPoring\t1002,60,0,0,0\n" +
		"alberta,10,20,0\tscript\tdoor#a\tWARPNPC,2,2,{\nOnTouch:\n\twarp \"alb_ship\",30,40;\n\tend;\n}\n" +
		"alberta,11,21,0\tduplicate(door#a)\tdoor#b\tWARPNPC,1,1\n" +
		"izlude,5,5,0\tduplicate(prt001)\tprt001b\t2,2\n"
	parseNPCText("t.txt", text, d, scripts, &dups)
	if len(d.Warps) != 2 {
		t.Fatalf("warps=%d %+v", len(d.Warps), d.Warps)
	}
	w := d.Warps[0]
	if w.Src != "prontera" || w.Dst != "prt_fild08" || w.X != 156 || w.DY != 375 || w.SpanX != 3 {
		t.Fatalf("bad warp %+v", w)
	}
	if s := d.Warps[1]; s.Kind != "script" || s.Dst != "alb_ship" || s.DX != 30 {
		t.Fatalf("bad script warp %+v", s)
	}
	if !d.Towns["prontera"] || d.MobsOn["prt_fild08"] != 60 {
		t.Fatalf("town/mob parse failed %v %v", d.Towns, d.MobsOn)
	}
	if len(dups) != 2 {
		t.Fatalf("dups=%d", len(dups))
	}
}

func TestCollectNPCFiles(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "npc"), 0o755)
	os.WriteFile(filepath.Join(dir, "npc/main.conf"), []byte("@include \"npc/sub.conf\"\n\"npc/a.txt\",\n//\"npc/off.txt\",\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "npc/sub.conf"), []byte("npc_global_list: (\n\"npc/b.txt\",\n/* \"npc/c.txt\", */\n)\n"), 0o644)
	got, err := collectNPCFiles(dir, "npc/main.conf")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "npc/b.txt" || got[1] != "npc/a.txt" {
		t.Fatalf("got %v", got)
	}
}

func box(name string, w, h int) *MapInfo {
	m := &MapInfo{Name: name, Class: "field", W: w, H: h, HasGAT: true, Walk: make([]byte, w*h), Height: make([]float32, w*h)}
	for i := range m.Walk {
		m.Walk[i] = 1
	}
	m.BBox = Rect{0, 0, w - 1, h - 1}
	return m
}

func TestSolveSquareAndResidual(t *testing.T) {
	// a | b side by side (E/W), c north of a, d north of b; d is shifted by 6
	// so the a-b-d-c loop does not close.
	maps := map[string]*MapInfo{"a": box("a", 100, 100), "b": box("b", 100, 100), "c": box("c", 100, 100), "d": box("d", 100, 100)}
	ws := []Warp{
		{Src: "a", X: 98, Y: 50, Dst: "b", DX: 5, DY: 50}, {Src: "b", X: 1, Y: 50, Dst: "a", DX: 94, DY: 50},
		{Src: "a", X: 50, Y: 98, Dst: "c", DX: 50, DY: 5}, {Src: "c", X: 50, Y: 1, Dst: "a", DX: 50, DY: 94},
		{Src: "b", X: 50, Y: 98, Dst: "d", DX: 50, DY: 5}, {Src: "d", X: 50, Y: 1, Dst: "b", DX: 50, DY: 94},
		{Src: "c", X: 98, Y: 50, Dst: "d", DX: 5, DY: 56}, {Src: "d", X: 1, Y: 56, Dst: "c", DX: 94, DY: 50},
	}
	for i := range ws {
		ws[i].ID = i
	}
	w := BuildWorld(maps, ws, 10, "a")
	if len(w.Crossings) != 4 || len(w.Keep) != 0 {
		t.Fatalf("crossings=%d keep=%d", len(w.Crossings), len(w.Keep))
	}
	if p := w.Pos["b"]; dist(p, Pt{97, 0}) > 2 { // least squares spreads the 6-cell loop error
		t.Fatalf("b at %v", p)
	}
	var loop float64
	for _, p := range w.Pairs {
		if !p.TreeEdge {
			loop = p.LoopError
		}
	}
	if loop < 5.5 || loop > 6.5 {
		t.Fatalf("loop error %v, want ~6", loop)
	}
	for _, c := range w.Crossings {
		if c.SideB != opposite(c.SideA) {
			t.Fatalf("sides %v %v", c.SideA, c.SideB)
		}
	}
}

func TestSideOfInterior(t *testing.T) {
	m := box("m", 200, 200)
	if s, _ := sideOf(m, 100, 100, 14); s != Interior {
		t.Fatalf("center side %v", s)
	}
	if s, _ := sideOf(m, 100, 3, 14); s != South {
		t.Fatalf("south side %v", s)
	}
}

func TestClassify(t *testing.T) {
	cases := map[string]string{"prt_fild08": "field", "prontera": "town", "prt_in": "interior", "prt_sewb1": "dungeon", "1@tower": "instance", "mjolnir_04": "field"}
	towns := map[string]bool{"prontera": true}
	for n, want := range cases {
		if got := classify(n, towns[n], nil); got != want {
			t.Errorf("%s: got %s want %s", n, got, want)
		}
	}
}
