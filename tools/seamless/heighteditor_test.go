package main

import (
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
)

// runHeightLib runs the pure helpers of viewer/editor/sync.js and height.html (the zlib
// script) in node and returns the JSON the snippet prints. Skipped when node
// is not installed.
func runHeightLib(t *testing.T, snippet string) []byte {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	html, err := os.ReadFile(filepath.Join("viewer", "editor", "height.html"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?s)<script id="zlib">(.*?)</script>`).FindSubmatch(html)
	if m == nil {
		t.Fatal("no zlib script in height.html")
	}
	sync, err := os.ReadFile(filepath.Join("viewer", "editor", "sync.js"))
	if err != nil {
		t.Fatal(err)
	}
	d := t.TempDir()
	lib := filepath.Join(d, "lib.js")
	if err := os.WriteFile(lib, append(append(sync, 10), m[1]...), 0o644); err != nil {
		t.Fatal(err)
	}
	prog := `const vm=require('vm'),fs=require('fs');
const ctx=vm.createContext({});vm.runInContext(fs.readFileSync(process.argv[1],'utf8'),ctx);
const f=new Function('L','with(L){'+process.argv[2]+'}');
console.log(JSON.stringify(f(ctx)));`
	out, err := exec.Command(node, "-e", prog, lib, snippet).CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
	return out
}

// What the editor writes, the pipeline reads; what the pipeline's writer
// produces, the editor reads back.
func TestHeightEditorYamlMatchesPipeline(t *testing.T) {
	off := map[string]float64{"moc_fild12": 1.25, "prt_fild10": -3, "pay_fild03": 0.5, "gef_fild02": 0.001}
	b, _ := json.Marshal(off)
	out := runHeightLib(t, `return zExport(`+string(b)+`)`)
	var txt string
	if err := json.Unmarshal(out, &txt); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	got, err := parseZOffsets([]byte(txt), "editor.yaml")
	if err != nil {
		t.Fatalf("%v\n%s", err, txt)
	}
	if len(got) != 3 || got["moc_fild12"] != 1.25 || got["prt_fild10"] != -3 || got["pay_fild03"] != 0.5 {
		t.Fatalf("pipeline read %v from\n%s", got, txt)
	}
	if txt != formatZOffsets(off) {
		t.Fatalf("editor and Go writers differ:\n%s---\n%s", txt, formatZOffsets(off))
	}
	// the other way round: Go's file read by the editor, with a moves block alongside
	goTxt := "version: 1\nmoves:\n  a: {x: 3, y: -4}\n" + formatZOffsets(off)
	j, _ := json.Marshal(goTxt)
	out = runHeightLib(t, `return zImport(`+string(j)+`)`)
	var back map[string]float64
	if err := json.Unmarshal(out, &back); err != nil {
		t.Fatal(err)
	}
	if len(back) != 3 || back["moc_fild12"] != 1.25 || back["prt_fild10"] != -3 {
		t.Fatalf("editor read %v", back)
	}
}

// The editor's seam step and match helper agree with the pipeline's seam
// floors: matching either side zeroes the step.
func TestHeightEditorMatchHelper(t *testing.T) {
	out := runHeightLib(t, `
const s={a:'a',b:'b',la:10,lb:14,n:50};
const step0=seamStep(s,1,3);                 // (14+3)-(10+1)
const dB=matchDelta(s,'b',1,3), dA=matchDelta(s,'a',1,3);
return {step0, afterB:seamStep(s,1,3+dB), afterA:seamStep(s,1+dA,3), cls:[0.2,1,2.9,3.5,-4].map(stepClass)};`)
	var r struct {
		Step0, AfterB, AfterA float64
		Cls                   []string
	}
	if err := json.Unmarshal(out, &r); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if math.Abs(r.Step0-6) > 1e-9 || math.Abs(r.AfterB) > 1e-9 || math.Abs(r.AfterA) > 1e-9 {
		t.Fatalf("%+v", r)
	}
	want := []string{"ok", "mid", "warn", "bad", "bad"}
	for i := range want {
		if r.Cls[i] != want[i] {
			t.Fatalf("classes %v", r.Cls)
		}
	}
}
