package game

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/kivutar/goro/res"
	"github.com/kivutar/goro/session"
	gameui "github.com/kivutar/goro/ui"
)

// The bag finds the card splash through this interface on the assets it gets.
var _ gameui.CardIllustrationSource = (*WorldMode)(nil)

// cardArtRoot is a resource tree with one card (4001) whose collection picture
// is the shared generic card and whose cardbmp is its own art, plus a potion
// (501) with only a collection picture.
func cardArtRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	write := func(name string, c color.NRGBA, w, h int) {
		img := image.NewNRGBA(image.Rect(0, 0, w, h))
		for i := 0; i < len(img.Pix); i += 4 {
			img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
		}
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}
	write("collection/generic_card.bmp", color.NRGBA{200, 200, 200, 255}, 75, 100)
	write("collection/red_potion.bmp", color.NRGBA{220, 30, 30, 255}, 75, 100)
	write("cardbmp/poring_card.bmp", color.NRGBA{30, 60, 220, 255}, 300, 400)
	for name, body := range map[string]string{
		"idnum2itemresnametable.txt":  "4001#generic_card#\n4002#generic_card#\n501#red_potion#\n",
		"num2cardillustnametable.txt": "4001#poring_card#\n4002#missing_card#\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func centrePixel(t *testing.T, img image.Image) color.RGBA {
	t.Helper()
	if img == nil {
		t.Fatal("nil image")
	}
	b := img.Bounds()
	return color.RGBAModel.Convert(img.At(b.Min.X+b.Dx()/2, b.Min.Y+b.Dy()/2)).(color.RGBA)
}

func TestItemInfoIllustrationShowsTheCardsOwnArt(t *testing.T) {
	manager := &res.Manager{Root: cardArtRoot(t)}
	m := &WorldMode{}
	card := session.InventoryItem{ItemID: 4001, Identified: true}
	img := m.ItemInfoIllustrationImage(manager, card, 75, 100)
	if c := centrePixel(t, img); c.B < 200 || c.R > 60 {
		t.Fatalf("card pane centre = %v, want the card's blue art, not the shared card", c)
	}
	if again := m.ItemInfoIllustrationImage(manager, card, 75, 100); again != img {
		t.Fatal("the composed pane picture is not cached")
	}
}

func TestItemInfoIllustrationFallsBackToTheSharedCard(t *testing.T) {
	manager := &res.Manager{Root: cardArtRoot(t)}
	m := &WorldMode{}
	// 4002 names an illustration that is not in the data.
	img := m.ItemInfoIllustrationImage(manager, session.InventoryItem{ItemID: 4002, Identified: true}, 75, 100)
	if c := centrePixel(t, img); c.R != 200 || c.G != 200 || c.B != 200 {
		t.Fatalf("missing card art centre = %v, want the shared card picture", c)
	}
	potion := m.ItemInfoIllustrationImage(manager, session.InventoryItem{ItemID: 501, Identified: true}, 75, 100)
	if c := centrePixel(t, potion); c.R < 200 || c.B > 60 {
		t.Fatalf("potion centre = %v, want its own collection picture", c)
	}
}

func TestCardIllustrationTextureIsFittedAndCached(t *testing.T) {
	manager := &res.Manager{Root: cardArtRoot(t)}
	m := &WorldMode{}
	tex, done := m.CardIllustrationTexture(manager, 4001, 150, 200)
	if !done || tex == nil {
		t.Fatalf("card texture = %v done=%v", tex, done)
	}
	if b := tex.Bounds(); b.Dx() != 150 || b.Dy() != 200 {
		t.Fatalf("card texture size = %v, want 150x200", b)
	}
	if again, _ := m.CardIllustrationTexture(manager, 4001, 150, 200); again != tex {
		t.Fatal("fitted card texture is not cached")
	}
	if tex, done := m.CardIllustrationTexture(manager, 501, 150, 200); tex != nil || !done {
		t.Fatalf("potion texture = %v done=%v, want none", tex, done)
	}
	if tex, done := m.CardIllustrationTexture(manager, 4002, 150, 200); tex != nil || !done {
		t.Fatalf("missing card art = %v done=%v, want none", tex, done)
	}
}
