package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Warp is one map-to-map transition found in the Hercules NPC scripts.
type Warp struct {
	ID     int    `json:"id"`
	Src    string `json:"src"`
	X      int    `json:"x"`
	Y      int    `json:"y"`
	SpanX  int    `json:"span_x"`
	SpanY  int    `json:"span_y"`
	Dst    string `json:"dst"`
	DX     int    `json:"dx"`
	DY     int    `json:"dy"`
	Name   string `json:"name"`
	Kind   string `json:"kind"` // warp, warp2, duplicate, script, script-multi
	File   string `json:"file"`
	Line   int    `json:"line"`
	Source string `json:"-"`
}

// HercData is everything the scan needs from a Hercules checkout.
type HercData struct {
	Files   []string
	Warps   []Warp
	Towns   map[string]bool
	Maps    map[string]bool // map_list from conf/map/maps.conf
	MobsOn  map[string]int  // monsters spawned per map (sum of amounts)
	Skipped int             // warp-like lines that could not be parsed
}

var (
	reInclude   = regexp.MustCompile(`@include\s+"([^"]+)"`)
	reQuoted    = regexp.MustCompile(`"([^"]+\.txt)"`)
	reWarpLine  = regexp.MustCompile(`^([^,\t ]+),(\d+),(\d+)(?:,\d+)?\t+(warp2?)\t+([^\t]+)\t+(\d+),(\d+),([^,\s]+),(\d+),(\d+)`)
	reDupLine   = regexp.MustCompile(`^([^,\t ]+),(\d+),(\d+)(?:,\d+)?\t+duplicate\(([^)]+)\)\t+([^\t]+)\t+(.*)$`)
	reScriptHdr = regexp.MustCompile(`^([^,\t ]+),(\d+),(\d+),\d+\t+script\t+([^\t]+)\t+([^,{\t]+),\s*(\d+),\s*(\d+)\s*,\s*\{`)
	reAnyScript = regexp.MustCompile(`^([^,\t ]+),(\d+),(\d+),\d+\t+script\t+([^\t]+)\t+[^{]*\{`)
	reWarpCmd   = regexp.MustCompile(`\bwarp\s*\(?\s*"([^"]+)"\s*,\s*(\d+)\s*,\s*(\d+)`)
	reTown      = regexp.MustCompile(`^([^\t ]+)\t+mapflag\t+town\b`)
	reMob       = regexp.MustCompile(`^([^,\t ]+),\d+,\d+(?:,\d+,\d+)?\t+(?:boss_)?monster\t+[^\t]+\t+\d+,(\d+)`)
	reMapList   = regexp.MustCompile(`"([A-Za-z0-9_@\-]+)"`)
)

func stripComments(s string) string {
	var b strings.Builder
	inBlock, inStr := false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inBlock {
			if c == '*' && i+1 < len(s) && s[i+1] == '/' {
				inBlock = false
				i++
			} else if c == '\n' {
				b.WriteByte('\n')
			}
			continue
		}
		if c == '"' {
			inStr = !inStr
		}
		if c == '\n' {
			inStr = false
		}
		if !inStr && c == '/' && i+1 < len(s) {
			if s[i+1] == '*' {
				inBlock = true
				i++
				continue
			}
			if s[i+1] == '/' {
				for i < len(s) && s[i] != '\n' {
					i++
				}
				if i < len(s) {
					b.WriteByte('\n')
				}
				continue
			}
		}
		b.WriteByte(c)
	}
	return b.String()
}

// collectNPCFiles expands a Hercules scripts_*.conf tree into the ordered list
// of NPC files it loads, minus anything named in npc_removed_list.
func collectNPCFiles(root, conf string) ([]string, error) {
	seen := map[string]bool{}
	removed := map[string]bool{}
	var out []string
	var walk func(rel string, depth int) error
	walk = func(rel string, depth int) error {
		if depth > 16 {
			return fmt.Errorf("include depth exceeded at %s", rel)
		}
		raw, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			return err
		}
		text := stripComments(string(raw))
		inRemoved := false
		for _, line := range strings.Split(text, "\n") {
			if strings.Contains(line, "npc_removed_list") {
				inRemoved = true
			}
			if m := reInclude.FindStringSubmatch(line); m != nil {
				if err := walk(m[1], depth+1); err != nil {
					return err
				}
				continue
			}
			for _, m := range reQuoted.FindAllStringSubmatch(line, -1) {
				p := m[1]
				if inRemoved {
					removed[p] = true
					continue
				}
				if !seen[p] {
					seen[p] = true
					out = append(out, p)
				}
			}
			if inRemoved && strings.Contains(line, ")") {
				inRemoved = false
			}
		}
		return nil
	}
	if err := walk(conf, 0); err != nil {
		return nil, err
	}
	kept := out[:0]
	for _, p := range out {
		if !removed[p] {
			kept = append(kept, p)
		}
	}
	return kept, nil
}

func atoi(s string) int { n, _ := strconv.Atoi(strings.TrimSpace(s)); return n }

type scriptPortal struct {
	targets [][3]string
	touch   bool
}

// parseNPCText extracts warps, town flags and mob spawns from one NPC file.
func parseNPCText(file, text string, d *HercData, scripts map[string]scriptPortal, dups *[]Warp) {
	lines := strings.Split(stripComments(text), "\n")
	for i := 0; i < len(lines); i++ {
		line := strings.TrimRight(lines[i], "\r ")
		if m := reWarpLine.FindStringSubmatch(line); m != nil {
			d.Warps = append(d.Warps, Warp{Src: m[1], X: atoi(m[2]), Y: atoi(m[3]), Kind: m[4], Name: m[5],
				SpanX: atoi(m[6]), SpanY: atoi(m[7]), Dst: m[8], DX: atoi(m[9]), DY: atoi(m[10]), File: file, Line: i + 1})
			continue
		}
		if m := reDupLine.FindStringSubmatch(line); m != nil {
			w := Warp{Src: m[1], X: atoi(m[2]), Y: atoi(m[3]), Kind: "duplicate", Name: m[5], Source: strings.TrimSpace(m[4]), File: file, Line: i + 1}
			parts := strings.Split(m[6], ",")
			// warp duplicates: "xs,ys[,map,x,y]"; script duplicates: "sprite,xs,ys"
			if len(parts) >= 5 {
				w.SpanX, w.SpanY, w.Dst, w.DX, w.DY = atoi(parts[0]), atoi(parts[1]), strings.TrimSpace(parts[2]), atoi(parts[3]), atoi(parts[4])
			} else if len(parts) == 3 {
				w.SpanX, w.SpanY = atoi(parts[1]), atoi(parts[2])
			} else if len(parts) == 2 {
				w.SpanX, w.SpanY = atoi(parts[0]), atoi(parts[1])
			}
			*dups = append(*dups, w)
			continue
		}
		if m := reTown.FindStringSubmatch(line); m != nil {
			d.Towns[m[1]] = true
			continue
		}
		if m := reMob.FindStringSubmatch(line); m != nil {
			d.MobsOn[m[1]] += atoi(m[2])
			continue
		}
		hdr := reScriptHdr.FindStringSubmatch(line)
		anyHdr := reAnyScript.FindStringSubmatch(line)
		if hdr == nil && anyHdr == nil {
			continue
		}
		// capture the script body by brace depth
		depth := 0
		var body strings.Builder
		j := i
		for ; j < len(lines); j++ {
			l := lines[j]
			inStr := false
			for k := 0; k < len(l); k++ {
				switch l[k] {
				case '"':
					if k == 0 || l[k-1] != '\\' {
						inStr = !inStr
					}
				case '{':
					if !inStr {
						depth++
					}
				case '}':
					if !inStr {
						depth--
					}
				}
			}
			body.WriteString(l)
			body.WriteByte('\n')
			if depth <= 0 {
				break
			}
		}
		bs := body.String()
		sp := scriptPortal{touch: strings.Contains(bs, "OnTouch")}
		seenT := map[string]bool{}
		for _, wm := range reWarpCmd.FindAllStringSubmatch(bs, -1) {
			k := wm[1] + "," + wm[2] + "," + wm[3]
			if !seenT[k] {
				seenT[k] = true
				sp.targets = append(sp.targets, [3]string{wm[1], wm[2], wm[3]})
			}
		}
		name := ""
		if anyHdr != nil {
			name = anyHdr[4]
		}
		if hdr != nil {
			name = hdr[4]
		}
		base := strings.SplitN(name, "::", 2)
		key := base[len(base)-1]
		if len(base) == 2 {
			scripts[key] = sp
		}
		scripts[name] = sp
		if hdr != nil && sp.touch && len(sp.targets) > 0 && hdr[1] != "-" {
			kind := "script"
			if len(sp.targets) > 1 {
				kind = "script-multi"
			}
			t := sp.targets[0]
			d.Warps = append(d.Warps, Warp{Src: hdr[1], X: atoi(hdr[2]), Y: atoi(hdr[3]), SpanX: atoi(hdr[6]), SpanY: atoi(hdr[7]),
				Dst: t[0], DX: atoi(t[1]), DY: atoi(t[2]), Name: name, Kind: kind, File: file, Line: i + 1})
		}
		i = j
	}
}

// LoadHercules reads the NPC tree that conf (relative to root) loads.
func LoadHercules(root, conf string) (*HercData, error) {
	files, err := collectNPCFiles(root, conf)
	if err != nil {
		return nil, err
	}
	d := &HercData{Files: files, Towns: map[string]bool{}, Maps: map[string]bool{}, MobsOn: map[string]int{}}
	scripts := map[string]scriptPortal{}
	var dups []Warp
	for _, f := range files {
		raw, err := os.ReadFile(filepath.Join(root, f))
		if err != nil {
			d.Skipped++
			continue
		}
		parseNPCText(f, string(raw), d, scripts, &dups)
	}
	// resolve duplicates against warps and touch scripts
	byName := map[string]Warp{}
	for _, w := range d.Warps {
		byName[w.Name] = w
		if p := strings.SplitN(w.Name, "#", 2); len(p) == 2 {
			if _, ok := byName[p[0]]; !ok {
				byName[p[0]] = w
			}
		}
	}
	for _, w := range dups {
		if w.Dst != "" {
			d.Warps = append(d.Warps, w)
			continue
		}
		if src, ok := byName[w.Source]; ok && (src.Kind == "warp" || src.Kind == "warp2") {
			w.Dst, w.DX, w.DY = src.Dst, src.DX, src.DY
			if w.SpanX == 0 {
				w.SpanX, w.SpanY = src.SpanX, src.SpanY
			}
			d.Warps = append(d.Warps, w)
			continue
		}
		if sp, ok := scripts[w.Source]; ok && sp.touch && len(sp.targets) > 0 && w.Src != "-" {
			t := sp.targets[0]
			w.Dst, w.DX, w.DY = t[0], atoi(t[1]), atoi(t[2])
			if len(sp.targets) > 1 {
				w.Kind = "script-multi"
			}
			d.Warps = append(d.Warps, w)
		}
	}
	for i := range d.Warps {
		d.Warps[i].ID = i
	}
	// map_list
	if raw, err := os.ReadFile(filepath.Join(root, "conf/map/maps.conf")); err == nil {
		text := stripComments(string(raw))
		if i := strings.Index(text, "map_list"); i >= 0 {
			for _, m := range reMapList.FindAllStringSubmatch(text[i:], -1) {
				d.Maps[m[1]] = true
			}
		}
	}
	return d, nil
}

func sortedKeys[T any](m map[string]T) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func readDataINI(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	type kv struct {
		n int
		v string
	}
	var items []kv
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if eq := strings.IndexByte(l, '='); eq > 0 {
			if n, err := strconv.Atoi(l[:eq]); err == nil {
				items = append(items, kv{n, strings.TrimSpace(l[eq+1:])})
			}
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].n < items[j].n })
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.v
	}
	return out, sc.Err()
}
