//go:build shots

package game

import (
	"image"
	"image/draw"
	"os"
	"path/filepath"
	"testing"

	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/db"
	"github.com/kivutar/goro/session"
	gameui "github.com/kivutar/goro/ui"
)

// TestRenderInventoryHoverDescShot renders the bag with the pointer resting
// on a card: the card splash beside the pointer and the hover description
// placed where the client opens it, clear of both. Real client data.
func TestRenderInventoryHoverDescShot(t *testing.T) {
	out := os.Getenv("GORO_SHOT_OUT")
	if out == "" {
		t.Fatal("GORO_SHOT_OUT is required")
	}
	manager := shotResourceManager(t)
	sess := &session.Session{Selected: session.Character{Name: "Kgap02"}}
	for i, id := range []uint32{4001, 4002, 4121, 4128, 4047, 4302} {
		sess.Inventory.Items = append(sess.Inventory.Items, session.InventoryItem{Index: uint16(2 + i), ItemID: id, Type: db.ItemTypeCard, Identified: true, Amount: 1 + i%2})
	}
	const shotW, shotH = 1000, 440
	ctx := client.Context{Session: sess, Resources: manager, ScreenW: shotW, ScreenH: shotH}
	m := &WorldMode{}
	bag := &gameui.InventoryBagWindow{}
	bag.Toggle(ctx)
	bag.ShowEtcTabForShot()
	const hovered = 3 // Golden Thief Bug Card
	tree, centre := bag.InventoryShotWidget(ctx, hovered)
	img := renderShotImage(t, tree, shotW, shotH)
	mx, my := centre(hovered)
	item := sess.Inventory.Items[hovered]

	splash, _, _ := gameui.CardHoverSplashShotRects(shotW, shotH, mx, my)
	info, w, h := gameui.ItemInfoShotWidget(ctx, m, item)
	bagW, bagH := gameui.InventoryBagShotSize()
	at := gameui.ItemHoverPreviewShotRect(shotW, shotH, w, h, image.Rect(0, 0, bagW, bagH), splash, mx, my)
	if at.Overlaps(splash) || at.Overlaps(image.Rect(0, 0, bagW, bagH)) || !at.In(image.Rect(0, 0, shotW, shotH)) {
		t.Fatalf("description %v overlaps the splash %v or the bag, or leaves the shot", at, splash)
	}
	infoImg := renderShotImage(t, info, w, h)
	draw.Draw(img, at, infoImg, image.Point{}, draw.Over)
	shotCardSplashOverlay(t, m, ctx, img, item.ItemID, mx, my)
	t.Logf("pointer (%d,%d) splash %v description %v", mx, my, splash, at)
	if err := writePNG(filepath.Join(out, "inventory-hover-desc.png"), img); err != nil {
		t.Fatal(err)
	}
}
