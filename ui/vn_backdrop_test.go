package ui

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/kivutar/goro/res"
)

func TestVNBackdropGroup(t *testing.T) {
	cases := map[string]string{
		"prontera":     "prontera",
		"prt_in":       "prontera",
		"prt_church":   "prontera",
		"prt_fild08":   "field",
		"prt_sewb2":    "dungeon",
		"payon":        "payon",
		"pay_dun01":    "dungeon",
		"pay_arche":    "payon",
		"geffen":       "geffen",
		"gef_dun02":    "dungeon",
		"gef_fild10":   "field",
		"moc_fild01":   "field",
		"morocc":       "morocc",
		"PRONTERA.gat": "prontera",
		"ra_fild02":    "field",
		"ra_san01":     "rachel",
		"nowhere":      "",
		"":             "",
		"../prontera":  "",
	}
	for name, want := range cases {
		if got := VNBackdropGroup(name); got != want {
			t.Errorf("VNBackdropGroup(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestVNBackdropKeysOrder(t *testing.T) {
	if got, want := VNBackdropKeys("Prt_Fild08"), []string{"prt_fild08", "field", "default"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("keys = %v, want %v", got, want)
	}
	if got, want := VNBackdropKeys("prontera"), []string{"prontera", "default"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("keys = %v, want %v", got, want)
	}
	if got, want := VNBackdropKeys("nowhere"), []string{"nowhere", "default"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("keys = %v, want %v", got, want)
	}
	if got, want := VNBackdropKeys(""), []string{"default"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("keys = %v, want %v", got, want)
	}
}

func TestVNBackdropDocNamesEveryGroup(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "docs", "vn-backdrops.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, group := range append(VNBackdropGroups(), vnBackdropDefaultKey) {
		if !strings.Contains(text, "`"+group+"`") {
			t.Errorf("docs/vn-backdrops.md does not list the %q backdrop", group)
		}
	}
	if !strings.Contains(text, VNBackdropDir) {
		t.Errorf("docs/vn-backdrops.md does not name %s", VNBackdropDir)
	}
}

func vnBackdropTestStyle() vnBackdropStyle {
	return vnBackdropStyle{
		Fill:     color.RGBA{R: 200, G: 210, B: 230, A: 255},
		Overlay:  0.35,
		Vignette: 0.25,
		Light:    0.1,
		Dark:     0.22,
	}
}

func luma(c color.RGBA) int { return int(c.R) + int(c.G) + int(c.B) }

func TestVNBackdropFallbackIsGradientNotBlank(t *testing.T) {
	img := vnBackdropCompose(nil, 64, 64, 0.5, vnBackdropTestStyle())
	top, bottom := img.RGBAAt(32, 1), img.RGBAAt(32, 62)
	if luma(top) <= luma(bottom) {
		t.Fatalf("top %v should be lighter than bottom %v", top, bottom)
	}
	if corner, centre := img.RGBAAt(0, 32), img.RGBAAt(32, 32); luma(corner) >= luma(centre) {
		t.Fatalf("vignette: corner %v should be darker than centre %v", corner, centre)
	}
	for _, c := range []color.RGBA{top, bottom, img.RGBAAt(0, 0), img.RGBAAt(63, 63)} {
		if c.A != 255 {
			t.Fatalf("fallback must be opaque, got %v", c)
		}
	}
}

func TestVNBackdropOverlayDarkensBottom(t *testing.T) {
	flat := image.NewRGBA(image.Rect(0, 0, 40, 40))
	for i := range flat.Pix {
		flat.Pix[i] = 255
	}
	style := vnBackdropTestStyle()
	style.Vignette = 0
	off := style
	off.Overlay = 0
	withOverlay := vnBackdropCompose(flat, 40, 40, 0.5, style)
	without := vnBackdropCompose(flat, 40, 40, 0.5, off)
	if without.RGBAAt(20, 39) != (color.RGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("no overlay must leave the art alone, got %v", without.RGBAAt(20, 39))
	}
	if luma(withOverlay.RGBAAt(20, 39)) >= luma(withOverlay.RGBAAt(20, 0)) {
		t.Fatal("overlay should darken the bottom more than the top")
	}
	if withOverlay.RGBAAt(20, 0) != without.RGBAAt(20, 0) {
		t.Fatalf("overlay should not touch the top row")
	}
}

func TestVNBackdropCoverCropAnchors(t *testing.T) {
	// 200x100 art: left half red, right half blue. A square frame is a
	// cover-crop of a 100x100 window.
	art := image.NewRGBA(image.Rect(0, 0, 200, 100))
	for y := 0; y < 100; y++ {
		for x := 0; x < 200; x++ {
			if x < 100 {
				art.SetRGBA(x, y, color.RGBA{R: 255, A: 255})
			} else {
				art.SetRGBA(x, y, color.RGBA{B: 255, A: 255})
			}
		}
	}
	style := vnBackdropTestStyle()
	style.Overlay, style.Vignette = 0, 0
	left := vnBackdropCompose(art, 50, 50, vnBackdropAnchorPlayer, style)
	right := vnBackdropCompose(art, 50, 50, vnBackdropAnchorNPC, style)
	if c := left.RGBAAt(25, 25); c.R < 240 || c.B > 15 {
		t.Fatalf("player frame should show the red half, got %v", c)
	}
	if c := right.RGBAAt(25, 25); c.B < 240 || c.R > 15 {
		t.Fatalf("NPC frame should show the blue half, got %v", c)
	}
	// Taller art than the frame crops top and bottom.
	tall := image.NewRGBA(image.Rect(0, 0, 100, 300))
	for y := 0; y < 300; y++ {
		for x := 0; x < 100; x++ {
			c := color.RGBA{G: 255, A: 255}
			if y < 100 || y >= 200 {
				c = color.RGBA{R: 255, A: 255}
			}
			tall.SetRGBA(x, y, c)
		}
	}
	mid := vnBackdropCompose(tall, 40, 40, 0.5, style)
	if c := mid.RGBAAt(20, 0); c.G < 240 {
		t.Fatalf("vertical centre crop should be all green, got %v", c)
	}
	if c := mid.RGBAAt(20, 39); c.G < 240 {
		t.Fatalf("vertical centre crop should be all green at the bottom, got %v", c)
	}
}

func writeBackdropPNG(t *testing.T, root, key string, c color.RGBA) {
	t.Helper()
	dir := filepath.Join(root, "data", "texture", "goro", "vn_backdrop")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 64, 36))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	f, err := os.Create(filepath.Join(dir, key+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func TestVNBackdropFindPrefersExactThenGroupThenDefault(t *testing.T) {
	vnBackdropReset()
	root := t.TempDir()
	writeBackdropPNG(t, root, "prontera", color.RGBA{R: 255, A: 255})
	writeBackdropPNG(t, root, "prt_in", color.RGBA{G: 255, A: 255})
	writeBackdropPNG(t, root, "default", color.RGBA{B: 255, A: 255})
	manager, err := res.NewManager(root)
	if err != nil {
		t.Fatal(err)
	}
	pixel := func(mapName string) (color.RGBA, string) {
		img, key := vnBackdropFind(manager, mapName)
		if img == nil {
			return color.RGBA{}, key
		}
		r, g, b, _ := img.At(1, 1).RGBA()
		return color.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: 255}, key
	}
	if c, key := pixel("prt_in"); key != "prt_in" || c.G != 255 {
		t.Fatalf("exact map art: key %q colour %v", key, c)
	}
	if c, key := pixel("prt_fild08"); key != "default" || c.B != 255 {
		// prt_fild08 is a field; there is no field art, so the default wins.
		t.Fatalf("field map without art: key %q colour %v", key, c)
	}
	if c, key := pixel("prt_church"); key != "prontera" || c.R != 255 {
		t.Fatalf("group art: key %q colour %v", key, c)
	}
	if c, key := pixel("somewhere"); key != "default" || c.B != 255 {
		t.Fatalf("default art: key %q colour %v", key, c)
	}
	// Lookups are cached: removing the files does not change the answer.
	if err := os.RemoveAll(filepath.Join(root, "data")); err != nil {
		t.Fatal(err)
	}
	if _, key := pixel("prt_in"); key != "prt_in" {
		t.Fatalf("cached lookup lost its art, key %q", key)
	}
}

func TestVNBackdropFindWithoutArtFallsBack(t *testing.T) {
	vnBackdropReset()
	manager, err := res.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// No client data: the built-in art for the map's group is used.
	if img, key := vnBackdropFind(manager, "prontera"); img == nil || key != "prontera" {
		t.Fatalf("expected the embedded prontera art, got key %q (nil=%v)", key, img == nil)
	}
	frame := vnBackdropFrameImage(manager, "prontera", 48, 48, 0)
	if frame == nil || frame.Bounds().Dx() != 48 || frame.Bounds().Dy() != 48 {
		t.Fatal("fallback frame image missing")
	}
	if frame != vnBackdropFrameImage(manager, "prontera", 48, 48, 0) {
		t.Fatal("frame image should be cached")
	}
	if vnBackdropFrameImage(nil, "prontera", 0, 10, 0) != nil {
		t.Fatal("empty frame must return nil")
	}
	if vnBackdropFrameImage(nil, "prontera", 10, 10, 0) == nil {
		t.Fatal("a nil resource manager still gets a backdrop")
	}
}

func TestVNBackdropRejectsBadFiles(t *testing.T) {
	if _, ok := vnBackdropDecode([]byte("not an image")); ok {
		t.Fatal("garbage decoded")
	}
}

func TestVNBandDrawsBackdropBehindEachPortrait(t *testing.T) {
	vnBackdropReset()
	layout := vnBandLayoutFor(1280, 720)
	player := vnOpaqueArt(color.NRGBA{R: 200, G: 10, B: 10, A: 255})
	npc := vnOpaqueArt(color.NRGBA{R: 10, G: 10, B: 200, A: 255})
	dialog := &NPCDialog{action: npcDialogActionNext, vnPlayerArt: player, vnNPCArt: npc}

	// With no resources the gradient is drawn first in each frame, then the sprite.
	canvas := vnDrawBand(t, dialog, layout)
	if len(canvas.Images) != 4 {
		t.Fatalf("drew %d images, want backdrop+sprite for both frames (4)", len(canvas.Images))
	}
	for i, frame := range []vnPortraitFrame{layout.PlayerFrame, layout.NPCFrame} {
		backdrop, sprite := canvas.Images[i*2], canvas.Images[i*2+1]
		if _, ok := backdrop.Image.(*image.RGBA); !ok {
			t.Fatalf("frame %d: first image is %T, want the generated backdrop", i, backdrop.Image)
		}
		if sprite.Image.Bounds().Dx() == backdrop.Image.Bounds().Dx() && backdrop.Image == sprite.Image {
			t.Fatalf("frame %d: sprite drawn as backdrop", i)
		}
		wantX := frame.Left - layout.Band.Margin + float32(vnFrameBorder)
		if !vnNear(backdrop.At.X, wantX) {
			t.Fatalf("frame %d: backdrop x = %v, want %v", i, backdrop.At.X, wantX)
		}
		b := backdrop.Image.Bounds()
		if float32(b.Dx()) > frame.Size-float32(vnFrameBorder*2) {
			t.Fatalf("frame %d: backdrop %v overflows the frame interior", i, b)
		}
		if c := backdrop.Image.(*image.RGBA).RGBAAt(b.Dx()/2, b.Dy()/2); c.A != 255 {
			t.Fatalf("frame %d: backdrop not opaque: %v", i, c)
		}
	}

	// backdrop_enabled = 0 restores the flat frame fill.
	defer func(v int) { vnBackdropEnabled = v }(vnBackdropEnabled)
	vnBackdropEnabled = 0
	if got := len(vnDrawBand(t, dialog, layout).Images); got != 2 {
		t.Fatalf("disabled: drew %d images, want only the 2 sprites", got)
	}
}
