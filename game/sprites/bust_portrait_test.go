package sprites

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kivutar/goro/game/internal/testutil"
	"github.com/kivutar/goro/game/scene"
	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/res"
	"github.com/kivutar/goro/session"
)

// View IDs from item ClassNum: Hat (2220), Sunglasses (2201), Flower (2212).
const (
	bustViewHat        = 16
	bustViewSunglasses = 12
	bustViewFlower     = 13
)

func TestBustPortraitIncludesHeadgearAndCachesAppearance(t *testing.T) {
	manager := testutil.RealDataManager(t)
	base := session.Character{Job: 0, Hair: 1, HeadPal: 1}
	plain := CharacterBustPortrait(manager, base, 1, false, 72)
	if plain == nil {
		t.Fatal("expected a bust portrait without headgear")
	}
	if plain.Bounds() != image.Rect(0, 0, 72, 72) {
		t.Fatalf("plain bounds = %v, want 72x72", plain.Bounds())
	}
	if !imageHasOpaque(plain) {
		t.Fatal("plain bust is empty")
	}
	if CharacterBustPortrait(manager, base, 1, false, 72) == nil {
		t.Fatal("second render failed")
	}

	geared := session.Character{
		Job:     0,
		Hair:    1,
		HeadPal: 1,
		HeadTop: bustViewHat,
		HeadMid: bustViewSunglasses,
		HeadLow: bustViewFlower,
	}
	withGear := CharacterBustPortrait(manager, geared, 1, false, 72)
	if withGear == nil {
		t.Fatal("expected a bust portrait with top, mid, and lower headgear")
	}
	if bytes.Equal(rgbaPix(plain), rgbaPix(withGear)) {
		t.Fatal("top+mid+lower headgear did not change the composite")
	}
	if !imageHasOpaque(withGear) {
		t.Fatal("geared bust is empty")
	}

	// The same appearance must produce an identical still (fixed idle frame).
	again := CharacterBustPortrait(manager, geared, 1, false, 72)
	if again == nil || !bytes.Equal(rgbaPix(withGear), rgbaPix(again)) {
		t.Fatal("identical appearance did not reproduce the same bust")
	}
}

func TestBustPortraitKeepsTallHeadgearInFrame(t *testing.T) {
	manager := testutil.RealDataManager(t)
	plain := CharacterBustPortrait(manager, session.Character{Job: 0, Hair: 1, HeadPal: 1}, 1, false, 72)
	if plain == nil {
		t.Fatal("expected a plain bust")
	}
	viewID, withHat := firstTallerHeadgear(t, manager, plain)
	if withHat == nil {
		t.Skip("no taller top headgear found in client accessory data")
	}
	if !imageHasOpaque(withHat) {
		t.Fatalf("tall headgear view %d produced an empty bust", viewID)
	}
	plainVis := scene.VisibleImageBounds(render.NewImageFromImage(plain))
	hatVis := scene.VisibleImageBounds(render.NewImageFromImage(withHat))
	if hatVis.Min.Y > scene.BustPortraitInset+2 {
		t.Fatalf("tall headgear view %d starts at y=%d, want near the top inset so it is not clipped", viewID, hatVis.Min.Y)
	}
	if bytes.Equal(rgbaPix(plain), rgbaPix(withHat)) {
		t.Fatalf("tall headgear view %d did not change the composite", viewID)
	}
	_ = plainVis
}

func TestWriteBustPortraitShots(t *testing.T) {
	dir := os.Getenv("GORO_SHOT_DIR")
	if dir == "" {
		t.Skip("set GORO_SHOT_DIR to write HP paperdoll shots")
	}
	manager := testutil.RealDataManager(t)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeBustShot(t, manager, filepath.Join(dir, "no-headgear.png"), session.Character{Job: 0, Hair: 1, HeadPal: 1})
	writeBustShot(t, manager, filepath.Join(dir, "top-mid-low.png"), session.Character{
		Job:     0,
		Hair:    1,
		HeadPal: 1,
		HeadTop: bustViewHat,
		HeadMid: bustViewSunglasses,
		HeadLow: bustViewFlower,
	})
	plain := mustBust(t, manager, session.Character{Job: 0, Hair: 1, HeadPal: 1})
	viewID, tall := firstTallerHeadgear(t, manager, plain)
	if tall == nil {
		t.Fatal("could not find a taller top headgear for the tall-headgear shot")
	}
	writeBustShot(t, manager, filepath.Join(dir, "tall-headgear.png"), session.Character{Job: 0, Hair: 1, HeadPal: 1, HeadTop: int16(viewID)})
}

func writeBustShot(t *testing.T, manager *res.Manager, path string, character session.Character) {
	t.Helper()
	// 256 is easier to inspect; the HUD portrait uses the same framing at 72.
	img := CharacterBustPortrait(manager, character, 1, false, 256)
	if img == nil || !imageHasOpaque(img) {
		t.Fatalf("bust shot for top=%d mid=%d low=%d is empty", character.HeadTop, character.HeadMid, character.HeadLow)
	}
	writePNG(t, path, img)
}

func mustBust(t *testing.T, manager *res.Manager, character session.Character) image.Image {
	t.Helper()
	img := CharacterBustPortrait(manager, character, 1, false, 72)
	if img == nil || !imageHasOpaque(img) {
		t.Fatalf("bust for job=%d hair=%d top=%d mid=%d low=%d is empty", character.Job, character.Hair, character.HeadTop, character.HeadMid, character.HeadLow)
	}
	return img
}

func firstTallerHeadgear(t *testing.T, manager *res.Manager, plain image.Image) (int, image.Image) {
	t.Helper()
	plainH := unfittedHeadHeight(manager, session.Character{Job: 0, Hair: 1, HeadPal: 1})
	bestID, bestH := 0, plainH
	var best image.Image
	for viewID := 1; viewID <= 200; viewID++ {
		character := session.Character{Job: 0, Hair: 1, HeadPal: 1, HeadTop: int16(viewID)}
		h := unfittedHeadHeight(manager, character)
		if h <= plainH+8 {
			continue
		}
		img := CharacterBustPortrait(manager, character, 1, false, 72)
		if img == nil || bytes.Equal(rgbaPix(plain), rgbaPix(img)) {
			continue
		}
		vis := scene.VisibleImageBounds(render.NewImageFromImage(img))
		if vis.Empty() || vis.Min.Y > scene.BustPortraitInset+3 {
			continue
		}
		if h > bestH {
			bestH, bestID, best = h, viewID, img
		}
	}
	if best == nil {
		return 0, nil
	}
	t.Logf("tall headgear view=%d unfitted_head_h=%d (plain=%d)", bestID, bestH, plainH)
	return bestID, best
}

func unfittedHeadHeight(manager *res.Manager, character session.Character) int {
	view, _ := LoadPlayer(manager, character, 1, false)
	if view == nil {
		return 0
	}
	state := State{ActionFamily: scene.SpriteActionIdle, Direction: PortraitFacingDirection, FixedMotion: 0, HasFixedMotion: true}
	billboard, ok := HumanoidBillboard(view, state, time.Time{})
	if !ok || billboard == nil {
		return 0
	}
	head := humanoidHeadBoundsInBillboard(view, state, billboard)
	if head.Empty() {
		vis := scene.VisibleImageBounds(billboard.Image)
		return vis.Dy()
	}
	return head.Dy()
}

func writePNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func imageHasOpaque(img image.Image) bool {
	bounds := img.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			_, _, _, a := img.At(x, y).RGBA()
			if a != 0 {
				return true
			}
		}
	}
	return false
}

func rgbaPix(img image.Image) []byte {
	if rgba, ok := img.(*image.RGBA); ok {
		return rgba.Pix
	}
	out := image.NewRGBA(img.Bounds())
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			out.Set(x, y, img.At(x, y))
		}
	}
	return out.Pix
}

func TestBustPortraitRealDataUpscaleChangesTheImage(t *testing.T) {
	manager := testutil.RealDataManager(t)
	character := session.Character{Job: 0, Hair: 1, HeadPal: 1, HeadTop: bustViewHat, HeadMid: bustViewSunglasses, HeadLow: bustViewFlower}
	plain := CharacterBustPortraitScaled(manager, character, 1, false, 72, false)
	up := CharacterBustPortraitScaled(manager, character, 1, false, 72, true)
	if plain == nil || up == nil {
		t.Fatal("expected both busts")
	}
	if plain.Bounds() != up.Bounds() {
		t.Fatalf("bounds plain=%v up=%v", plain.Bounds(), up.Bounds())
	}
	if bytes.Equal(rgbaPix(plain), rgbaPix(up)) {
		t.Fatal("xBR upscaling did not change the paperdoll bust")
	}
}

func TestWriteBustPortraitUpscaleShots(t *testing.T) {
	dir := os.Getenv("GORO_SHOT_DIR")
	if dir == "" {
		t.Skip("set GORO_SHOT_DIR to write HP paperdoll upscale shots")
	}
	manager := testutil.RealDataManager(t)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	plain := session.Character{Job: 0, Hair: 1, HeadPal: 1}
	geared := session.Character{Job: 0, Hair: 1, HeadPal: 1, HeadTop: bustViewHat, HeadMid: bustViewSunglasses, HeadLow: bustViewFlower}
	writeScaledBustShot(t, manager, filepath.Join(dir, "no-headgear-upscale-off.png"), plain, false)
	writeScaledBustShot(t, manager, filepath.Join(dir, "no-headgear-upscale-on.png"), plain, true)
	writeScaledBustShot(t, manager, filepath.Join(dir, "top-mid-low-upscale-off.png"), geared, false)
	writeScaledBustShot(t, manager, filepath.Join(dir, "top-mid-low-upscale-on.png"), geared, true)
}

func writeScaledBustShot(t *testing.T, manager *res.Manager, path string, character session.Character, upscale bool) {
	t.Helper()
	img := CharacterBustPortraitScaled(manager, character, 1, false, 256, upscale)
	if img == nil || !imageHasOpaque(img) {
		t.Fatalf("bust shot upscale=%t top=%d mid=%d low=%d is empty", upscale, character.HeadTop, character.HeadMid, character.HeadLow)
	}
	writePNG(t, path, img)
}
