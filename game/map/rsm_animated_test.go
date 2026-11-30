package maps

import (
	"image/color"
	"testing"
	"time"

	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/res"
)

// animatedShopRSM mirrors the shape of Prontera's tool shop and trading post:
// a static root node that samples two textures and a child node with rotation
// keyframes (the swinging sign). Any node keyframe sends the whole model down
// the animated draw path.
func animatedShopRSM() *res.RSM {
	quad := func(textureIDs ...uint16) ([]res.RSMVector3, []res.RSMTextureVertex, []res.RSMFace) {
		vertices := []res.RSMVector3{{X: 0, Y: 0, Z: 0}, {X: 4, Y: 0, Z: 0}, {X: 0, Y: 4, Z: 0}, {X: 4, Y: 4, Z: 0}}
		uvs := []res.RSMTextureVertex{
			{Color: [4]float32{1, 1, 1, 1}, U: 0, V: 0},
			{Color: [4]float32{1, 1, 1, 1}, U: 1, V: 0},
			{Color: [4]float32{1, 1, 1, 1}, U: 0, V: 1},
			{Color: [4]float32{1, 1, 1, 1}, U: 1, V: 1},
		}
		faces := []res.RSMFace{
			{VertexIndices: [3]uint16{0, 1, 2}, TextureVertexIndices: [3]uint16{0, 1, 2}, TextureID: textureIDs[0]},
			{VertexIndices: [3]uint16{1, 3, 2}, TextureVertexIndices: [3]uint16{3, 2, 1}, TextureID: textureIDs[len(textureIDs)-1]},
		}
		return vertices, uvs, faces
	}
	rootVerts, rootUVs, rootFaces := quad(0, 1)
	childVerts, childUVs, childFaces := quad(0)
	return &res.RSM{
		MainNodeName: "root",
		AnimLength:   1000,
		ShadeType:    2,
		Alpha:        1,
		Textures:     []string{"shop-wall.bmp", "shop-roof.bmp"},
		Nodes: []res.RSMNode{
			{
				Name:            "root",
				Matrix:          identityRSMMatrix(),
				Scale:           res.RSMVector3{X: 1, Y: 1, Z: 1},
				TextureRefs:     []res.RSMTextureRef{{Index: 0}, {Index: 1}},
				Vertices:        rootVerts,
				TextureVertices: rootUVs,
				Faces:           rootFaces,
			},
			{
				Name:            "sign",
				ParentName:      "root",
				Matrix:          identityRSMMatrix(),
				Position:        res.RSMVector3{Y: -2},
				Scale:           res.RSMVector3{X: 1, Y: 1, Z: 1},
				TextureRefs:     []res.RSMTextureRef{{Index: 1}},
				Vertices:        childVerts,
				TextureVertices: childUVs,
				Faces:           childFaces,
				RotationKeyframes: []res.RSMRotationKeyframe{
					{Frame: 0, Quaternion: [4]float32{0, 0, 0, 1}},
					{Frame: 1000, Quaternion: [4]float32{0, 0.70710677, 0, 0.70710677}},
				},
			},
		},
	}
}

func solidTexture(w, h int, c color.Color) *render.Image {
	img := render.NewImage(w, h)
	img.Fill(c)
	return img
}

// TestAnimatedRSMDrawsEveryFaceWithItsTexture is the regression for buildings
// that only showed their baked shadow (Prontera tool shop and trading post):
// every face of an animated model must reach the frame with its own texture
// and pixel-space UVs, and two placements of one RSM must both be drawn.
func TestAnimatedRSMDrawsEveryFaceWithItsTexture(t *testing.T) {
	rsm := animatedShopRSM()
	if _, animated := RSMAnimationFrame(rsm, res.RSWModel{}, timeZero()); !animated {
		t.Fatal("test model should take the animated path")
	}
	wall := solidTexture(8, 8, color.RGBA{R: 200, A: 255})
	roof := solidTexture(32, 16, color.RGBA{G: 200, A: 255})
	system := &System{Textures: map[string]*render.Image{"shop-wall.bmp": wall, "shop-roof.bmp": roof}}
	rsw := &res.RSW{}
	placements := []ModelPlacement{
		{Index: 0, Model: res.RSWModel{Filename: "shop.rsm", Scale: res.RSWVector3{X: 1, Y: 1, Z: 1}}, BaseX: 20, BaseY: 20},
		{Index: 1, Model: res.RSWModel{Filename: "shop.rsm", Scale: res.RSWVector3{X: 1, Y: 1, Z: 1}}, BaseX: 120, BaseY: 20},
	}
	screen := newRetainScreen()
	for _, placement := range placements {
		system.DrawAnimatedRSMPlacement(screen, nil, rsw, rsm, placement, 0)
	}
	commands := screen.WorldCommands()
	if len(screen.WorldMeshes()) != 0 {
		t.Fatalf("animated model submitted %d shared retained meshes", len(screen.WorldMeshes()))
	}
	triangles := map[*render.Image]int{}
	minX, maxX := 1e9, -1e9
	for _, cmd := range commands {
		if cmd.Texture == system.WhitePixel {
			t.Fatal("textured face fell back to the white pixel")
		}
		triangles[cmd.Texture] += len(cmd.Indices) / 3
		w, h := float32(cmd.Texture.Bounds().Dx()), float32(cmd.Texture.Bounds().Dy())
		var maxU, maxV float32
		for _, v := range cmd.Vertices {
			maxU = max(maxU, v.SrcX)
			maxV = max(maxV, v.SrcY)
			minX = min(minX, float64(v.X))
			maxX = max(maxX, float64(v.X))
		}
		if maxU != w || maxV != h {
			t.Fatalf("texture %dx%d sampled up to (%.2f, %.2f); UVs are not in pixel space", int(w), int(h), maxU, maxV)
		}
	}
	// Per placement: root has one wall and one roof face, the sign two roof faces.
	if triangles[wall] != 2 || triangles[roof] != 6 {
		t.Fatalf("triangles per texture wall=%d roof=%d, want 2 and 6", triangles[wall], triangles[roof])
	}
	if minX > 40 || maxX < 100 {
		t.Fatalf("placements drawn over x=[%.1f, %.1f]; both instances should appear", minX, maxX)
	}

	screen.BeginFrame()
	system.DrawAnimatedRSMPlacement(screen, nil, rsw, rsm, placements[0], 0)
	early := screen.WorldCommands()
	screen.BeginFrame()
	system.DrawAnimatedRSMPlacement(screen, nil, rsw, rsm, placements[0], 500)
	late := screen.WorldCommands()
	if sameWorldVertices(early, late) {
		t.Fatal("animated sign did not move between frames 0 and 500")
	}
}

func sameWorldVertices(a, b []render.WorldCommand) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if len(a[i].Vertices) != len(b[i].Vertices) {
			return false
		}
		for j := range a[i].Vertices {
			if a[i].Vertices[j].X != b[i].Vertices[j].X || a[i].Vertices[j].Z != b[i].Vertices[j].Z {
				return false
			}
		}
	}
	return true
}

func timeZero() time.Time { return time.UnixMilli(0) }
