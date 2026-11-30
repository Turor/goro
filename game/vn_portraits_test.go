package game

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/kivutar/goro/game/sprites"
	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/res"
	"github.com/kivutar/goro/session"
	gameui "github.com/kivutar/goro/ui"
)

// Kafra Employee (4_F_KAFRA1), the usual Prontera/Payon right-hand NPC.
const vnFacingShotKafraJob = 117

func TestVNPortraitWorldDirectionsMapToCameraFacingACTSlots(t *testing.T) {
	player, npc := gameui.VNPortraitFacing()
	if got := sprites.DirectionForCamera(player, 0); got != 7 {
		t.Fatalf("player world direction %d renders ACT slot %d, want 7 (SE, face the camera and slightly right)", player, got)
	}
	if got := sprites.DirectionForCamera(npc, 0); got != 1 {
		t.Fatalf("NPC world direction %d renders ACT slot %d, want 1 (SW, face the camera and slightly left)", npc, got)
	}
	// The previous tokens were the ACT slots themselves, which face away.
	if got := sprites.DirectionForCamera(7, 0); got != 5 {
		t.Fatalf("world direction 7 renders ACT slot %d, want 5 (NE, facing away)", got)
	}
	if got := sprites.DirectionForCamera(1, 0); got != 3 {
		t.Fatalf("world direction 1 renders ACT slot %d, want 3 (NW, facing away)", got)
	}
}

func TestVNPortraitPreviewFacingRendersCameraFacingSprites(t *testing.T) {
	playerDir, npcDir := gameui.VNPortraitFacing()
	root := os.Getenv("GORO_DATA_DIR")
	if root == "" {
		t.Skip("set GORO_DATA_DIR to render real VN portrait facings")
	}
	manager, err := res.NewManager(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, archive := range manager.Archives {
		t.Cleanup(func() { _ = archive.Close() })
	}

	player, status := sprites.LoadPlayer(manager, session.Character{Job: 7, Hair: 2}, 1, false)
	if player == nil {
		t.Fatalf("load swordman player: %s", status)
	}
	npc, status := sprites.LoadNonPC(manager, vnFacingShotKafraJob, "kafra")
	if npc == nil {
		t.Fatalf("load kafra job %d: %s", vnFacingShotKafraJob, status)
	}

	const size = 192
	renderPlayer := func(direction int) image.Image {
		img := render.NewImage(size, size)
		drawVNHumanoidPreview(img, player, 0, 0, size, size, direction)
		out := img.RGBA()
		if !previewHasOpaquePixels(out) {
			t.Fatalf("player world direction %d drew no opaque pixels", direction)
		}
		return out
	}
	renderNPC := func(direction int) image.Image {
		img := render.NewImage(size, size)
		drawVNSpritePreview(img, npc, 0, 0, size, size, direction)
		out := img.RGBA()
		if !previewHasOpaquePixels(out) {
			t.Fatalf("NPC world direction %d drew no opaque pixels", direction)
		}
		return out
	}

	playerByDir := make([]image.Image, 8)
	npcByDir := make([]image.Image, 8)
	for d := 0; d < 8; d++ {
		playerByDir[d] = renderPlayer(d)
		npcByDir[d] = renderNPC(d)
	}

	fixedPlayer := playerByDir[playerDir]
	fixedNPC := npcByDir[npcDir]
	brokenPlayer := playerByDir[7]
	brokenNPC := npcByDir[1]
	if previewImagesEqual(fixedPlayer, brokenPlayer) {
		t.Fatalf("fixed player facing (world %d) is identical to the old world-7 back view", playerDir)
	}
	if previewImagesEqual(fixedNPC, brokenNPC) {
		t.Fatalf("fixed NPC facing (world %d) is identical to the old world-1 back view", npcDir)
	}

	if dir := os.Getenv("GORO_VN_FACING_SHOT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		writePNG := func(name string, img image.Image) {
			t.Helper()
			path := filepath.Join(dir, name)
			f, err := os.Create(path)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, img); err != nil {
				t.Fatal(err)
			}
		}
		writePNG("contact-player-world-dirs.png", facingContactSheet(playerByDir, "player world dir"))
		writePNG("contact-npc-world-dirs.png", facingContactSheet(npcByDir, "npc world dir"))
		writePNG("pair-broken-world-7-1.png", facingPairSheet(brokenPlayer, brokenNPC, "broken: world 7 + 1 (backs)"))
		writePNG("pair-fixed-world-5-3.png", facingPairSheet(fixedPlayer, fixedNPC, "fixed: world 5 + 3 (ACT 7 + 1)"))
		writePNG("player-fixed-world-5.png", fixedPlayer)
		writePNG("npc-fixed-world-3.png", fixedNPC)
	}
}

func previewHasOpaquePixels(img image.Image) bool {
	if img == nil {
		return false
	}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			_, _, _, a := img.At(x, y).RGBA()
			if a > 0x2000 {
				return true
			}
		}
	}
	return false
}

func previewImagesEqual(a, b image.Image) bool {
	if a == nil || b == nil {
		return a == b
	}
	ab, bb := a.Bounds(), b.Bounds()
	if ab.Dx() != bb.Dx() || ab.Dy() != bb.Dy() {
		return false
	}
	for y := 0; y < ab.Dy(); y++ {
		for x := 0; x < ab.Dx(); x++ {
			if a.At(ab.Min.X+x, ab.Min.Y+y) != b.At(bb.Min.X+x, bb.Min.Y+y) {
				return false
			}
		}
	}
	return true
}

func facingContactSheet(frames []image.Image, title string) image.Image {
	if len(frames) == 0 {
		return image.NewRGBA(image.Rect(0, 0, 1, 1))
	}
	cell := frames[0].Bounds().Dx()
	label := 24
	cols := 8
	sheet := image.NewRGBA(image.Rect(0, 0, cell*cols, cell+label))
	draw.Draw(sheet, sheet.Bounds(), &image.Uniform{C: color.RGBA{R: 40, G: 44, B: 52, A: 255}}, image.Point{}, draw.Src)
	for i, frame := range frames {
		if frame == nil {
			continue
		}
		r := image.Rect(i*cell, label, (i+1)*cell, label+cell)
		draw.Draw(sheet, r, frame, frame.Bounds().Min, draw.Over)
		stampLabel(sheet, i*cell+6, 4, fmt.Sprintf("%d", i))
	}
	_ = title
	return sheet
}

func facingPairSheet(left, right image.Image, caption string) image.Image {
	cell := 192
	if left != nil {
		cell = left.Bounds().Dx()
	}
	label := 28
	gap := 16
	w := cell*2 + gap + 24
	h := cell + label + 12
	sheet := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(sheet, sheet.Bounds(), &image.Uniform{C: color.RGBA{R: 236, G: 244, B: 252, A: 255}}, image.Point{}, draw.Src)
	if left != nil {
		r := image.Rect(8, label, 8+cell, label+cell)
		draw.Draw(sheet, r, left, left.Bounds().Min, draw.Over)
	}
	if right != nil {
		r := image.Rect(8+cell+gap, label, 8+cell+gap+cell, label+cell)
		draw.Draw(sheet, r, right, right.Bounds().Min, draw.Over)
	}
	stampLabel(sheet, 8, 6, caption)
	return sheet
}

// stampLabel draws a tiny 5x7 hexadecimal-friendly caption using a built-in
// bitmap so the test needs no font file.
func stampLabel(dst *image.RGBA, x, y int, text string) {
	ink := color.RGBA{R: 30, G: 40, B: 50, A: 255}
	for i, r := range text {
		bits, ok := tinyGlyph[r]
		if !ok {
			continue
		}
		for row := 0; row < 7; row++ {
			rowBits := bits[row]
			for col := 0; col < 5; col++ {
				if rowBits&(1<<uint(4-col)) != 0 {
					dst.Set(x+i*6+col, y+row, ink)
				}
			}
		}
	}
}

var tinyGlyph = map[rune][7]byte{
	'0': {0x0E, 0x11, 0x13, 0x15, 0x19, 0x11, 0x0E},
	'1': {0x04, 0x0C, 0x04, 0x04, 0x04, 0x04, 0x0E},
	'2': {0x0E, 0x11, 0x01, 0x06, 0x08, 0x10, 0x1F},
	'3': {0x0E, 0x11, 0x01, 0x06, 0x01, 0x11, 0x0E},
	'4': {0x02, 0x06, 0x0A, 0x12, 0x1F, 0x02, 0x02},
	'5': {0x1F, 0x10, 0x1E, 0x01, 0x01, 0x11, 0x0E},
	'6': {0x06, 0x08, 0x10, 0x1E, 0x11, 0x11, 0x0E},
	'7': {0x1F, 0x01, 0x02, 0x04, 0x08, 0x08, 0x08},
	' ': {0, 0, 0, 0, 0, 0, 0},
	':': {0x00, 0x04, 0x04, 0x00, 0x04, 0x04, 0x00},
	'+': {0x00, 0x04, 0x04, 0x1F, 0x04, 0x04, 0x00},
	'(': {0x02, 0x04, 0x08, 0x08, 0x08, 0x04, 0x02},
	')': {0x08, 0x04, 0x02, 0x02, 0x02, 0x04, 0x08},
	'A': {0x0E, 0x11, 0x11, 0x1F, 0x11, 0x11, 0x11},
	'B': {0x1E, 0x11, 0x11, 0x1E, 0x11, 0x11, 0x1E},
	'C': {0x0E, 0x11, 0x10, 0x10, 0x10, 0x11, 0x0E},
	'D': {0x1E, 0x11, 0x11, 0x11, 0x11, 0x11, 0x1E},
	'E': {0x1F, 0x10, 0x10, 0x1E, 0x10, 0x10, 0x1F},
	'F': {0x1F, 0x10, 0x10, 0x1E, 0x10, 0x10, 0x10},
	'I': {0x0E, 0x04, 0x04, 0x04, 0x04, 0x04, 0x0E},
	'K': {0x11, 0x12, 0x14, 0x18, 0x14, 0x12, 0x11},
	'L': {0x10, 0x10, 0x10, 0x10, 0x10, 0x10, 0x1F},
	'N': {0x11, 0x19, 0x15, 0x13, 0x11, 0x11, 0x11},
	'O': {0x0E, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0E},
	'P': {0x1E, 0x11, 0x11, 0x1E, 0x10, 0x10, 0x10},
	'R': {0x1E, 0x11, 0x11, 0x1E, 0x14, 0x12, 0x11},
	'S': {0x0E, 0x11, 0x10, 0x0E, 0x01, 0x11, 0x0E},
	'T': {0x1F, 0x04, 0x04, 0x04, 0x04, 0x04, 0x04},
	'W': {0x11, 0x11, 0x11, 0x15, 0x15, 0x15, 0x0A},
	'X': {0x11, 0x11, 0x0A, 0x04, 0x0A, 0x11, 0x11},
	'a': {0x00, 0x00, 0x0E, 0x01, 0x0F, 0x11, 0x0F},
	'b': {0x10, 0x10, 0x1E, 0x11, 0x11, 0x11, 0x1E},
	'c': {0x00, 0x00, 0x0E, 0x11, 0x10, 0x11, 0x0E},
	'd': {0x01, 0x01, 0x0F, 0x11, 0x11, 0x11, 0x0F},
	'e': {0x00, 0x00, 0x0E, 0x11, 0x1F, 0x10, 0x0E},
	'f': {0x06, 0x08, 0x08, 0x1C, 0x08, 0x08, 0x08},
	'g': {0x00, 0x00, 0x0F, 0x11, 0x0F, 0x01, 0x0E},
	'h': {0x10, 0x10, 0x1E, 0x11, 0x11, 0x11, 0x11},
	'i': {0x04, 0x00, 0x0C, 0x04, 0x04, 0x04, 0x0E},
	'k': {0x10, 0x10, 0x12, 0x14, 0x18, 0x14, 0x12},
	'l': {0x0C, 0x04, 0x04, 0x04, 0x04, 0x04, 0x0E},
	'm': {0x00, 0x00, 0x1A, 0x15, 0x15, 0x15, 0x15},
	'n': {0x00, 0x00, 0x1E, 0x11, 0x11, 0x11, 0x11},
	'o': {0x00, 0x00, 0x0E, 0x11, 0x11, 0x11, 0x0E},
	'p': {0x00, 0x00, 0x1E, 0x11, 0x1E, 0x10, 0x10},
	'r': {0x00, 0x00, 0x16, 0x19, 0x10, 0x10, 0x10},
	's': {0x00, 0x00, 0x0F, 0x10, 0x0E, 0x01, 0x1E},
	't': {0x00, 0x08, 0x1C, 0x08, 0x08, 0x08, 0x06},
	'u': {0x00, 0x00, 0x11, 0x11, 0x11, 0x11, 0x0F},
	'w': {0x00, 0x00, 0x11, 0x11, 0x15, 0x15, 0x0A},
	'x': {0x00, 0x00, 0x11, 0x0A, 0x04, 0x0A, 0x11},
	'y': {0x00, 0x00, 0x11, 0x11, 0x0F, 0x01, 0x0E},
	'z': {0x00, 0x00, 0x1F, 0x02, 0x04, 0x08, 0x1F},
}
