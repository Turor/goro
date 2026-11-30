package maps

import (
	"testing"

	"github.com/kivutar/goro/game/internal/testutil"
	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/res"
	"golang.org/x/text/encoding/korean"
)

// TestPronteraAnimatedBuildingsRealData draws Prontera's tool shop and trading
// post from the real archives. Both carry a keyframed sign node; before the
// fix they showed only their baked ground shadow.
func TestPronteraAnimatedBuildingsRealData(t *testing.T) {
	manager := testutil.RealDataManager(t)
	rswData, err := manager.ReadFile("data\\prontera.rsw")
	if err != nil {
		t.Skipf("prontera.rsw unavailable: %v", err)
	}
	rsw, err := res.ParseRSW(rswData)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"프론테라\\도구점.rsm", "프론테라\\교역소.rsm"} {
		t.Run(name, func(t *testing.T) {
			encoded, err := korean.EUCKR.NewEncoder().String(name)
			if err != nil {
				t.Fatal(err)
			}
			index := -1
			for i, model := range rsw.Models {
				if model.Filename == encoded {
					index = i
					break
				}
			}
			if index < 0 {
				t.Skipf("%s is not placed in this prontera.rsw", name)
			}
			rsm, err := LoadRSMModel(manager, encoded)
			if err != nil {
				t.Fatal(err)
			}
			if _, animated := RSMAnimationFrame(rsm, rsw.Models[index], timeZero()); !animated {
				t.Fatalf("%s is expected to have node keyframes", name)
			}
			system := &System{Textures: make(map[string]*render.Image), TextureMiss: make(map[string]struct{})}
			placement := ModelPlacement{Index: index, Model: rsw.Models[index], BaseX: 150, BaseY: 200}
			screen := newRetainScreen()
			system.DrawAnimatedRSMPlacement(screen, manager, rsw, rsm, placement, 0)

			faces := 0
			want := map[string]bool{}
			for n := range rsm.Nodes {
				node := &rsm.Nodes[n]
				faces += len(node.Faces)
				for _, face := range node.Faces {
					textureName, _ := rsmFaceTexture(rsm, node, face)
					want[textureName] = true
				}
			}
			drawn := 0
			used := map[*render.Image]bool{}
			for _, cmd := range screen.WorldCommands() {
				drawn += len(cmd.Indices) / 3
				used[cmd.Texture] = true
				if cmd.Texture == system.WhitePixel {
					t.Fatal("face drawn untextured")
				}
			}
			if drawn != faces {
				t.Fatalf("drew %d triangles, model has %d faces", drawn, faces)
			}
			if len(system.TextureMiss) != 0 {
				t.Fatalf("missing textures: %v", system.TextureMiss)
			}
			for textureName := range want {
				if !used[system.Textures[textureName]] {
					t.Fatalf("texture %q was never drawn", textureName)
				}
			}
			t.Logf("%s: %d nodes, %d faces, %d textures drawn", name, len(rsm.Nodes), drawn, len(used))
		})
	}
}
