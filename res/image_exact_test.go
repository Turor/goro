package res

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"golang.org/x/image/bmp"
)

func TestLoadImageExactSkipsArchiveSuffixScan(t *testing.T) {
	makeBMP := func() []byte {
		var buf bytes.Buffer
		img := image.NewRGBA(image.Rect(0, 0, 8, 8))
		img.Set(0, 0, color.RGBA{R: 255, A: 255})
		if err := bmp.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	manager := &Manager{Root: t.TempDir(), Archives: []*GRF{resourceAliasTestArchive(t, map[string][]byte{
		"data/texture/item/hidden_icon.bmp": makeBMP(),
	})}}
	candidates := []string{"hidden_icon.bmp"}
	if _, _, err := LoadImage(manager, candidates); err != nil {
		t.Fatalf("LoadImage suffix fallback should find hidden_icon.bmp: %v", err)
	}
	if _, _, err := LoadImageExact(manager, candidates); err == nil {
		t.Fatal("LoadImageExact should not suffix-scan the archive for hidden_icon.bmp")
	}
}
