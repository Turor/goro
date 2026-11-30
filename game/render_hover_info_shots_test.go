//go:build shots

package game

import (
	"image"
	"image/draw"
	"os"
	"path/filepath"
	"testing"

	"github.com/gogpu/ui/offscreen"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/db"
	"github.com/kivutar/goro/session"
	gameui "github.com/kivutar/goro/ui"
)

// TestRenderHoverInfoShots renders the bag and the cart with the pointer
// resting on a card. Hovering shows only the item information window, with
// the card's own illustration inside it, placed where the client opens it.
// Real client data.
func TestRenderHoverInfoShots(t *testing.T) {
	out := os.Getenv("GORO_SHOT_OUT")
	if out == "" {
		t.Fatal("GORO_SHOT_OUT is required")
	}
	manager := shotResourceManager(t)
	var cards []session.InventoryItem
	for i, id := range []uint32{4001, 4002, 4121, 4128, 4047, 4302} {
		cards = append(cards, session.InventoryItem{Index: uint16(2 + i), ItemID: id, Type: db.ItemTypeCard, Identified: true, Amount: 1 + i%2})
	}
	sess := &session.Session{Selected: session.Character{Name: "Kgap02"}}
	sess.Inventory.Items = cards
	sess.Cart.Items = cards
	sess.Cart.MaxWeight = 80000
	const shotW, shotH = 900, 400
	ctx := client.Context{Session: sess, Resources: manager, ScreenW: shotW, ScreenH: shotH}
	m := &WorldMode{}
	const hovered = 3 // Golden Thief Bug Card

	bag := &gameui.InventoryBagWindow{}
	bag.Toggle(ctx)
	bag.ShowEtcTabForShot()
	tree, centre := bag.InventoryShotWidget(ctx, hovered)
	bagW, bagH := gameui.InventoryBagShotSize()
	shotHoverInfo(t, m, ctx, tree, centre, cards[hovered], image.Rect(0, 0, bagW, bagH), shotW, shotH, filepath.Join(out, "hover-info-only-bag.png"))

	cart := &gameui.CartWindow{}
	cart.OpenWindow(ctx)
	tree, centre = cart.CartShotWidget(ctx, hovered)
	cartW, cartH := gameui.CartShotSize()
	shotHoverInfo(t, m, ctx, tree, centre, cards[hovered], image.Rect(0, 0, cartW, cartH), shotW, shotH, filepath.Join(out, "hover-info-only-cart.png"))
}

func shotHoverInfo(t *testing.T, m *WorldMode, ctx client.Context, tree widget.Widget, centre func(int) (int, int), item session.InventoryItem, owner image.Rectangle, shotW, shotH int, path string) {
	t.Helper()
	img := renderShotImage(t, tree, shotW, shotH)
	mx, my := centre(3)
	info, w, h := gameui.ItemInfoShotWidget(ctx, m, item)
	at := gameui.ItemHoverPreviewShotRect(shotW, shotH, w, h, owner, mx, my)
	if at.Overlaps(owner) || !at.In(image.Rect(0, 0, shotW, shotH)) {
		t.Fatalf("description %v covers the window %v or leaves the shot", at, owner)
	}
	draw.Draw(img, at, renderShotImage(t, info, w, h), image.Point{}, draw.Over)
	t.Logf("%s: pointer (%d,%d) description %v", filepath.Base(path), mx, my, at)
	if err := writePNG(path, img); err != nil {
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
