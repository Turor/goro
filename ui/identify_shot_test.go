//go:build shots

package ui

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/gogpu/ui/offscreen"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/db"
	"github.com/kivutar/goro/input"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/session"
	"github.com/kivutar/goro/ui/rotheme"
)

func TestRenderIdentifyAppraisalShots(t *testing.T) {
	outDir := os.Getenv("GORO_SHOT_OUT_DIR")
	if outDir == "" {
		t.Fatal("GORO_SHOT_OUT_DIR is required")
	}
	_ = rotheme.Default
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}

	unidentified := session.InventoryItem{Index: 5, ItemID: 1201, Type: db.ItemTypeWeapon, Amount: 1, Equip: true, Identified: false}
	knife := session.InventoryItem{Index: 7, ItemID: 1202, Type: db.ItemTypeWeapon, Amount: 1, Equip: true, Identified: false, Refine: 3}
	ctx := Context{
		Input:     input.NewState(),
		UIManager: NewManager(),
		ScreenW:   800,
		ScreenH:   600,
		Session:   &session.Session{Inventory: session.Inventory{Items: []session.InventoryItem{unidentified, knife}}},
	}
	var picker IdentifyWindow
	picker.OpenList(ctx, network.ItemIdentifyList{Indexes: []uint16{5, 7}})
	if !picker.IsOpen() {
		t.Fatal("identify window did not open")
	}
	writeIdentifyShot(t, picker.widgetTree(ctx), identifyWindowWidth, identifyWindowHeight, filepath.Join(outDir, "identify-list.png"))

	ctx.Session.Inventory.Items[0].Identified = true
	bag := &InventoryBagWindow{}
	bag.EnsureWindow(inventoryBagWidth, inventoryBagHeight)
	bag.SetSize(inventoryBagWidth, inventoryBagHeight)
	writeIdentifyShot(t, bag.widgetTree(ctx, nil), inventoryBagWidth, inventoryBagHeight, filepath.Join(outDir, "inventory-after-identify.png"))

	ctx.Session.Inventory.Items[0].Identified = false
	writeIdentifyShot(t, bag.widgetTree(ctx, nil), inventoryBagWidth, inventoryBagHeight, filepath.Join(outDir, "inventory-before-identify.png"))
}

func writeIdentifyShot(t *testing.T, root widget.Widget, width, height int, out string) {
	t.Helper()
	pad := 24
	r := offscreen.NewRenderer(width+pad, height+pad, offscreen.WithBackground(rotheme.Default.Colors.PanelBody), offscreen.WithScale(1))
	r.Render(root)
	img := r.Image()
	if img == nil {
		t.Fatalf("nil shot for %s", out)
	}
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s %dx%d", out, img.Bounds().Dx(), img.Bounds().Dy())
}
