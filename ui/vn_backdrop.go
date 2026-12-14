package ui

import (
	"bytes"
	"image"
	"image/color"
	_ "image/jpeg" // backdrops may be JPEG
	_ "image/png"  // backdrops may be PNG
	"path"
	"strings"
	"sync"

	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/res"
	xdraw "golang.org/x/image/draw"
)

// VNBackdropDir is the client-data folder that holds the visual-novel portrait
// backdrops. A backdrop is <VNBackdropDir><key>.png (or .jpg); see
// docs/vn-backdrops.md for the key convention and the art sizes.
const VNBackdropDir = "data/texture/goro/vn_backdrop/"

// vnBackdropDefaultKey is the last image tried before the generated gradient.
const vnBackdropDefaultKey = "default"

var vnBackdropExts = []string{".png", ".jpg"}

// vnBackdropGroupRules maps map names to a backdrop group. The first matching
// rule wins, so the map-type rules (dungeon, field) come before the towns:
// gef_dun00 is a dungeon, not Geffen. Patterns are path.Match globs over the
// lowercase map name.
var vnBackdropGroupRules = []struct{ pattern, group string }{
	{"*_dun*", "dungeon"},
	{"*_sewb*", "dungeon"},
	{"izlu2dun", "dungeon"},
	{"moc_pryd*", "dungeon"},
	{"gl_*", "dungeon"},
	{"anthell*", "dungeon"},
	{"orcsdun*", "dungeon"},
	{"abyss_*", "dungeon"},
	{"tha_t*", "dungeon"},
	{"treasure*", "dungeon"},
	{"juperos_*", "dungeon"},
	{"thor_v*", "dungeon"},
	{"odin_tem*", "dungeon"},
	{"*_fild*", "field"},
	{"*_field*", "field"},
	{"prt_*", "prontera"}, {"prontera", "prontera"},
	{"pay_*", "payon"}, {"payon", "payon"},
	{"gef_*", "geffen"}, {"geffen", "geffen"},
	{"moc_*", "morocc"}, {"morocc", "morocc"},
	{"alb_*", "alberta"}, {"alberta", "alberta"},
	{"izlude*", "izlude"},
	{"alde_*", "aldebaran"}, {"aldebaran", "aldebaran"},
	{"cmd_*", "comodo"}, {"comodo", "comodo"},
	{"yuno*", "yuno"},
	{"xmas*", "lutie"},
	{"ein_*", "einbroch"}, {"einbroch", "einbroch"}, {"einbech", "einbroch"},
	{"lhz_*", "lighthalzen"}, {"lighthalzen", "lighthalzen"},
	{"hu_*", "hugel"}, {"hugel", "hugel"},
	{"ra_*", "rachel"}, {"rachel", "rachel"},
	{"ve_*", "veins"}, {"veins", "veins"},
	{"um_*", "umbala"}, {"umbala", "umbala"},
	{"ama_*", "amatsu"}, {"amatsu", "amatsu"},
	{"gon_*", "gonryun"}, {"gonryun", "gonryun"},
	{"lou_*", "louyang"}, {"louyang", "louyang"},
	{"ayo_*", "ayothaya"}, {"ayothaya", "ayothaya"},
	{"nif_*", "niflheim"}, {"niflheim", "niflheim"},
	{"jawaii*", "jawaii"},
	{"bra_*", "brasilis"}, {"brasilis", "brasilis"},
	{"dic_*", "dicastes"}, {"dicastes*", "dicastes"},
	{"mosk_*", "moscovia"}, {"moscovia", "moscovia"},
	{"dew_*", "dewata"}, {"dewata", "dewata"},
	{"ecl_*", "eclage"}, {"eclage*", "eclage"},
}

// VNBackdropGroups lists every group key the rules can return, sorted by first
// appearance. docs/vn-backdrops.md must name each of them.
func VNBackdropGroups() []string {
	seen := map[string]bool{}
	var out []string
	for _, rule := range vnBackdropGroupRules {
		if !seen[rule.group] {
			seen[rule.group] = true
			out = append(out, rule.group)
		}
	}
	return out
}

// vnBackdropMapKey normalises a map name to its backdrop file stem.
func vnBackdropMapKey(mapName string) string {
	name := strings.ToLower(strings.TrimSpace(mapName))
	for _, suffix := range []string{".gat", ".rsw", ".gnd"} {
		name = strings.TrimSuffix(name, suffix)
	}
	if strings.ContainsAny(name, "/\\:") || strings.Contains(name, "..") {
		return ""
	}
	return name
}

// VNBackdropGroup returns the group a map belongs to ("prontera", "dungeon",
// "field", ...), or "" when no rule matches.
func VNBackdropGroup(mapName string) string {
	name := vnBackdropMapKey(mapName)
	if name == "" {
		return ""
	}
	for _, rule := range vnBackdropGroupRules {
		if ok, _ := path.Match(rule.pattern, name); ok {
			return rule.group
		}
	}
	return ""
}

// VNBackdropKeys lists the backdrop keys tried for a map, best first: the exact
// map, its group, then the default.
func VNBackdropKeys(mapName string) []string {
	var keys []string
	if name := vnBackdropMapKey(mapName); name != "" {
		keys = append(keys, name)
		if group := VNBackdropGroup(name); group != "" && group != name {
			keys = append(keys, group)
		}
	}
	return append(keys, vnBackdropDefaultKey)
}

// VNBackdropCandidates lists the client-data paths tried for one key.
func VNBackdropCandidates(key string) []string {
	out := make([]string, 0, len(vnBackdropExts))
	for _, ext := range vnBackdropExts {
		out = append(out, VNBackdropDir+key+ext)
	}
	return out
}

type vnBackdropSourceKey struct {
	manager *res.Manager
	key     string
}

var vnBackdropSources = struct {
	sync.Mutex
	images map[vnBackdropSourceKey]image.Image // nil: looked up, no art
}{images: map[vnBackdropSourceKey]image.Image{}}

// vnBackdropReset drops every cached source image (tests, and after the
// resources are reloaded).
func vnBackdropReset() {
	vnBackdropSources.Lock()
	vnBackdropSources.images = map[vnBackdropSourceKey]image.Image{}
	vnBackdropSources.Unlock()
	vnBackdropComposites.Lock()
	vnBackdropComposites.images = map[vnBackdropCompositeKey]*image.RGBA{}
	vnBackdropComposites.Unlock()
}

func vnBackdropLoad(manager *res.Manager, key string) image.Image {
	if manager == nil {
		return nil
	}
	id := vnBackdropSourceKey{manager: manager, key: key}
	vnBackdropSources.Lock()
	img, cached := vnBackdropSources.images[id]
	vnBackdropSources.Unlock()
	if cached {
		return img
	}
	img = nil
	for _, candidate := range VNBackdropCandidates(key) {
		data, err := manager.ReadFileExact(candidate)
		if err != nil {
			continue
		}
		// Backdrops are opaque artwork: no sprite magenta keying.
		if decoded, ok := vnBackdropDecode(data); ok {
			img = decoded
			break
		}
	}
	vnBackdropSources.Lock()
	vnBackdropSources.images[id] = img
	vnBackdropSources.Unlock()
	return img
}

// vnBackdropFind returns the best backdrop for a map and the key it came from.
// key is "" when no art exists and the generated gradient applies.
//
// Client data comes first for the whole key chain (exact map, group, default).
// Only when the data has none of them is the built-in art tried, along the
// same chain, so any data backdrop overrides the embedded art. With neither,
// key is "" and the generated gradient applies.
func vnBackdropFind(manager *res.Manager, mapName string) (img image.Image, key string) {
	keys := VNBackdropKeys(mapName)
	for _, candidate := range keys {
		if art := vnBackdropLoad(manager, candidate); art != nil {
			return art, candidate
		}
	}
	for _, candidate := range keys {
		if art := vnBackdropEmbedded(candidate); art != nil {
			return art, candidate
		}
	}
	return nil, ""
}

// vnBackdropStyle is everything besides the art that shapes a composited frame.
type vnBackdropStyle struct {
	Fill     color.RGBA
	Overlay  float32 // bottom darkening strength, 0..1
	Vignette float32 // edge darkening strength, 0..1
	Light    float32 // fallback gradient: top lightened by this much
	Dark     float32 // fallback gradient: bottom darkened by this much
}

func vnBackdropCurrentStyle() vnBackdropStyle {
	return vnBackdropStyle{
		Fill:     vnFrameFill,
		Overlay:  vnBackdropOverlay,
		Vignette: vnBackdropVignette,
		Light:    vnBackdropFallbackLight,
		Dark:     vnBackdropFallbackDark,
	}
}

type vnBackdropCompositeKey struct {
	manager *res.Manager
	key     string
	w, h    int
	anchor  float32
	style   vnBackdropStyle
}

var vnBackdropComposites = struct {
	sync.Mutex
	images map[vnBackdropCompositeKey]*image.RGBA
}{images: map[vnBackdropCompositeKey]*image.RGBA{}}

// vnBackdropFrameImage returns the finished backdrop for one portrait frame
// interior of w x h pixels. anchor (0 left .. 1 right) picks which part of a
// wide image the frame shows, so the two frames show different halves of it.
// The result is cached; callers must not modify it.
func vnBackdropFrameImage(manager *res.Manager, mapName string, w, h int, anchor float32) *image.RGBA {
	if w <= 0 || h <= 0 {
		return nil
	}
	art, key := vnBackdropFind(manager, mapName)
	id := vnBackdropCompositeKey{manager: manager, key: key, w: w, h: h, anchor: anchor, style: vnBackdropCurrentStyle()}
	vnBackdropComposites.Lock()
	if img, ok := vnBackdropComposites.images[id]; ok {
		vnBackdropComposites.Unlock()
		return img
	}
	vnBackdropComposites.Unlock()
	img := vnBackdropCompose(art, w, h, anchor, id.style)
	vnBackdropComposites.Lock()
	if len(vnBackdropComposites.images) >= vnBackdropCompositeLimit {
		vnBackdropComposites.images = map[vnBackdropCompositeKey]*image.RGBA{}
	}
	vnBackdropComposites.images[id] = img
	vnBackdropComposites.Unlock()
	return img
}

const vnBackdropCompositeLimit = 24 // theme:ok cache size

// vnBackdropCompose cover-crops art into a w x h frame (or draws the fallback
// gradient when art is nil), then applies the vignette and the bottom overlay.
func vnBackdropCompose(art image.Image, w, h int, anchor float32, style vnBackdropStyle) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	if art != nil && !art.Bounds().Empty() {
		xdraw.Draw(dst, dst.Bounds(), image.NewUniform(style.Fill), image.Point{}, xdraw.Src)
		sb := art.Bounds()
		sw, sh := float64(sb.Dx()), float64(sb.Dy())
		scale := float64(w) / sw
		if s := float64(h) / sh; s > scale {
			scale = s
		}
		cw, ch := float64(w)/scale, float64(h)/scale
		x0 := (sw - cw) * float64(clamp01(anchor))
		y0 := (sh - ch) / 2                                                                                             // theme:ok centre
		src := image.Rect(sb.Min.X+int(x0+0.5), sb.Min.Y+int(y0+0.5), sb.Min.X+int(x0+cw+0.5), sb.Min.Y+int(y0+ch+0.5)) // theme:ok rounding
		if src.Dx() < 1 || src.Dy() < 1 {
			src = sb
		}
		xdraw.CatmullRom.Scale(dst, dst.Bounds(), art, src, xdraw.Over, nil)
	} else {
		vnBackdropFallback(dst, style)
	}
	vnBackdropShade(dst, style)
	return dst
}

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func vnMixChannel(a, b uint8, t float32) uint8 {
	return uint8(float32(a) + (float32(b)-float32(a))*clamp01(t) + 0.5) // theme:ok rounding
}

func vnMixColor(a, b color.RGBA, t float32) color.RGBA {
	return color.RGBA{R: vnMixChannel(a.R, b.R, t), G: vnMixChannel(a.G, b.G, t), B: vnMixChannel(a.B, b.B, t), A: 255} // theme:ok opaque
}

// vnBackdropFallback paints the no-art gradient: the frame fill, lightened at
// the top and darkened at the bottom.
func vnBackdropFallback(dst *image.RGBA, style vnBackdropStyle) {
	top := vnMixColor(style.Fill, color.RGBA{R: 255, G: 255, B: 255, A: 255}, style.Light) // theme:ok white
	bottom := vnMixColor(style.Fill, color.RGBA{A: 255}, style.Dark)                       // theme:ok black
	b := dst.Bounds()
	for y := 0; y < b.Dy(); y++ {
		t := float32(0)
		if b.Dy() > 1 {
			t = float32(y) / float32(b.Dy()-1)
		}
		row := vnMixColor(top, bottom, t)
		for x := 0; x < b.Dx(); x++ {
			dst.SetRGBA(x, y, row)
		}
	}
}

// vnBackdropShade applies the always-on legibility layers: a vignette toward
// the frame edges and a gradient that darkens the lower part of the frame
// where the sprite stands.
func vnBackdropShade(dst *image.RGBA, style vnBackdropStyle) {
	if style.Overlay <= 0 && style.Vignette <= 0 {
		return
	}
	shade := vnMixColor(style.Fill, color.RGBA{A: 255}, vnBackdropShadeDepth) // theme:ok black
	b := dst.Bounds()
	w, h := b.Dx(), b.Dy()
	for y := 0; y < h; y++ {
		ty := float32(0)
		if h > 1 {
			ty = float32(y) / float32(h-1)
		}
		dy := ty*2 - 1 // theme:ok centre
		for x := 0; x < w; x++ {
			tx := float32(0)
			if w > 1 {
				tx = float32(x) / float32(w-1)
			}
			dx := tx*2 - 1 // theme:ok centre
			c := dst.RGBAAt(x, y)
			if style.Vignette > 0 {
				c = vnMixColor(c, shade, style.Vignette*(dx*dx+dy*dy)/2) // theme:ok mean of squares
			}
			if style.Overlay > 0 {
				c = vnMixColor(c, shade, style.Overlay*ty)
			}
			dst.SetRGBA(x, y, c)
		}
	}
}

// vnBackdropShadeDepth is how far the shade colour sits from the frame fill
// toward black.
const vnBackdropShadeDepth float32 = 0.8 // theme:ok shade derived from the frame fill

// vnBackdropMaxDim bounds the width and height of a backdrop file.
const vnBackdropMaxDim = 4096 // theme:ok decoder safety limit

func vnBackdropDecode(data []byte) (image.Image, bool) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > vnBackdropMaxDim || cfg.Height > vnBackdropMaxDim {
		return nil, false
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, false
	}
	return img, true
}

// The player frame shows the left of a wide backdrop and the NPC frame the
// right, so a 16:9 image reads as one scene across both frames.
const (
	vnBackdropAnchorPlayer float32 = 0
	vnBackdropAnchorNPC    float32 = 1
)

// drawBackdrop fills a portrait frame interior with the map's backdrop (or the
// generated gradient) before the sprite is drawn on top.
func (w *vnBandWidget) drawBackdrop(canvas widget.Canvas, inner geometry.Rect, anchor float32) {
	if vnBackdropEnabled == 0 {
		return
	}
	mapName := ""
	if w.ctx.World != nil {
		mapName = w.ctx.World.MapName
	}
	img := vnBackdropFrameImage(w.ctx.Resources, mapName, int(inner.Width()), int(inner.Height()), anchor)
	if img == nil {
		return
	}
	canvas.DrawImage(img, inner.Min)
}
