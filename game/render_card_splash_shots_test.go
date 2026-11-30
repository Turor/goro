//go:build shots

package game

import (
	"image"
	"image/draw"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gogpu/ui/offscreen"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/db"
	"github.com/kivutar/goro/session"
	gameui "github.com/kivutar/goro/ui"
)

// TestRenderCardSplashShots renders the bag with the pointer on a card and
// that card's description, from real client data. GORO_SHOT_PREFIX names the
// files (card-splash-before or card-splash-after).
func TestRenderCardSplashShots(t *testing.T) {
	out := os.Getenv("GORO_SHOT_OUT")
	prefix := os.Getenv("GORO_SHOT_PREFIX")
	if out == "" || prefix == "" {
		t.Fatal("GORO_SHOT_OUT and GORO_SHOT_PREFIX are required")
	}
	manager := shotResourceManager(t)
	sess := &session.Session{Selected: session.Character{Name: "Kgap02"}}
	cards := []uint32{4001, 4002, 4121, 4128, 4047, 4302}
	for i, id := range cards {
		sess.Inventory.Items = append(sess.Inventory.Items, session.InventoryItem{Index: uint16(2 + i), ItemID: id, Type: db.ItemTypeCard, Identified: true, Amount: 1 + i%2})
	}
	sess.Inventory.Items = append(sess.Inventory.Items,
		session.InventoryItem{Index: 20, ItemID: 501, Type: db.ItemTypeHealing, Identified: true, Amount: 25},
		session.InventoryItem{Index: 21, ItemID: 1201, Type: db.ItemTypeWeapon, Identified: true, Amount: 1})
	ctx := client.Context{Session: sess, Resources: manager, ScreenW: 1280, ScreenH: 720}
	m := &WorldMode{}

	started := time.Now()
	manager.ItemDisplayName(501, true)
	t.Logf("first item metadata load: %v", time.Since(started))
	bag := &gameui.InventoryBagWindow{}
	started = time.Now()
	bag.Toggle(ctx)
	t.Logf("cold bag open with real data: %v", time.Since(started))
	bag.ShowEtcTabForShot()
	const hovered = 3 // Golden Thief Bug Card
	tree, centre := bag.InventoryShotWidget(ctx, hovered)
	const shotW, shotH = 560, 420
	img := renderShotImage(t, tree, shotW, shotH)
	mx, my := centre(hovered)
	shotCardSplashOverlay(t, m, ctx, img, sess.Inventory.Items[hovered].ItemID, mx, my)
	if err := writePNG(filepath.Join(out, prefix+"-hover.png"), img); err != nil {
		t.Fatal(err)
	}

	info, w, h := gameui.ItemInfoShotWidget(ctx, m, sess.Inventory.Items[hovered])
	infoImg := renderShotImage(t, info, w+48, h+48)
	if err := writePNG(filepath.Join(out, prefix+"-iteminfo.png"), infoImg); err != nil {
		t.Fatal(err)
	}
}

func renderShotImage(t *testing.T, root widget.Widget, width, height int) *image.RGBA {
	t.Helper()
	r := offscreen.NewRenderer(width, height, offscreen.WithBackground(widget.Color{R: 0.18, G: 0.19, B: 0.22, A: 1}), offscreen.WithScale(1))
	r.Render(root)
	img := r.Image()
	if img == nil || nearlyBlank(img) {
		t.Fatal("blank shot")
	}
	out := image.NewRGBA(img.Bounds())
	draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
	return out
}
