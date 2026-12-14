package ui

import (
	"image"
	"image/color"
	"sort"
	"testing"

	"github.com/kivutar/goro/res"
)

func TestVNBackdropEmbeddedArtDecodes(t *testing.T) {
	entries, err := vnBackdropEmbeddedFS.ReadDir("vn_backdrop")
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, e := range entries {
		data, err := vnBackdropEmbeddedFS.ReadFile("vn_backdrop/" + e.Name())
		if err != nil {
			t.Fatal(err)
		}
		img, ok := vnBackdropDecode(data)
		if !ok {
			t.Errorf("%s: does not decode", e.Name())
			continue
		}
		if b := img.Bounds(); b.Dx() != 1024 || b.Dy() != 576 {
			t.Errorf("%s: %dx%d, want 1024x576", e.Name(), b.Dx(), b.Dy())
		}
		keys = append(keys, e.Name())
	}
	sort.Strings(keys)
	want := []string{"default.jpg", "dungeon.jpg", "field.jpg", "geffen.jpg", "payon.jpg", "prontera.jpg"}
	if len(keys) != len(want) {
		t.Fatalf("embedded files = %v, want %v", keys, want)
	}
	for i := range want {
		if keys[i] != want[i] {
			t.Fatalf("embedded files = %v, want %v", keys, want)
		}
	}
}

// sameImage reports whether two images have identical pixels.
func sameImage(a, b image.Image) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.Bounds() != b.Bounds() {
		return false
	}
	for y := a.Bounds().Min.Y; y < a.Bounds().Max.Y; y++ {
		for x := a.Bounds().Min.X; x < a.Bounds().Max.X; x++ {
			if a.At(x, y) != b.At(x, y) {
				return false
			}
		}
	}
	return true
}

func TestVNBackdropEmbeddedUsedWhenDataHasNoArt(t *testing.T) {
	vnBackdropReset()
	manager, err := res.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"prontera":   "prontera",
		"prt_church": "prontera",
		"geffen":     "geffen",
		"pay_arche":  "payon",
		"prt_fild08": "field",
		"gef_dun01":  "dungeon",
		"iz_dun04":   "dungeon",
		"morocc":     "default", // a town with no built-in art of its own
		"moc_pryd01": "dungeon",
	}
	for mapName, wantKey := range cases {
		img, key := vnBackdropFind(manager, mapName)
		if key != wantKey {
			t.Errorf("%s: key %q, want %q", mapName, key, wantKey)
			continue
		}
		if !sameImage(img, vnBackdropEmbedded(wantKey)) {
			t.Errorf("%s: image is not the embedded %s art", mapName, wantKey)
		}
	}
	// A nil manager has no client data at all and still gets the built-in art.
	if img, key := vnBackdropFind(nil, "payon"); key != "payon" || !sameImage(img, vnBackdropEmbedded("payon")) {
		t.Errorf("nil manager: key %q, want embedded payon", key)
	}
}

func TestVNBackdropDataOverridesEmbeddedArt(t *testing.T) {
	red := color.RGBA{R: 255, A: 255}
	blue := color.RGBA{B: 255, A: 255}
	green := color.RGBA{G: 255, A: 255}

	// Data art for the exact map beats the embedded group art.
	vnBackdropReset()
	root := t.TempDir()
	writeBackdropPNG(t, root, "prt_in", green)
	manager, err := res.NewManager(root)
	if err != nil {
		t.Fatal(err)
	}
	if img, key := vnBackdropFind(manager, "prt_in"); key != "prt_in" || sameImage(img, vnBackdropEmbedded("prontera")) {
		t.Fatalf("exact data art: key %q", key)
	}

	// Data art for the group beats the embedded group art.
	vnBackdropReset()
	root = t.TempDir()
	writeBackdropPNG(t, root, "prontera", red)
	manager, err = res.NewManager(root)
	if err != nil {
		t.Fatal(err)
	}
	img, key := vnBackdropFind(manager, "prontera")
	if key != "prontera" || sameImage(img, vnBackdropEmbedded("prontera")) {
		t.Fatalf("group data art: key %q", key)
	}
	if r, _, _, _ := img.At(1, 1).RGBA(); r>>8 != 255 {
		t.Fatalf("group data art not used: %v", img.At(1, 1))
	}

	// Data default art beats embedded art for a more specific key: the whole
	// data chain is searched before any embedded art.
	vnBackdropReset()
	root = t.TempDir()
	writeBackdropPNG(t, root, "default", blue)
	manager, err = res.NewManager(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, mapName := range []string{"prontera", "prt_in", "payon", "iz_dun04", "prt_fild08", "morocc"} {
		img, key := vnBackdropFind(manager, mapName)
		if key != "default" {
			t.Errorf("%s: key %q, want data default", mapName, key)
			continue
		}
		if _, _, b, _ := img.At(1, 1).RGBA(); b>>8 != 255 || sameImage(img, vnBackdropEmbedded("default")) {
			t.Errorf("%s: data default art not used", mapName)
		}
	}

	// Data group art also beats the embedded default for a map whose group
	// has no built-in art.
	vnBackdropReset()
	root = t.TempDir()
	writeBackdropPNG(t, root, "morocc", red)
	manager, err = res.NewManager(root)
	if err != nil {
		t.Fatal(err)
	}
	if img, key := vnBackdropFind(manager, "morocc"); key != "morocc" || sameImage(img, vnBackdropEmbedded("default")) {
		t.Fatalf("morocc data art: key %q", key)
	}
}
