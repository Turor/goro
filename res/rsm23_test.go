package res

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// TestParseRSM23TexturesComeFromNodes: RSM 2.3 has no model texture table and
// lists root node names after the frame rate. Those names must not end up in
// Textures (they made map loading look up "root" as an image).
func TestParseRSM23TexturesComeFromNodes(t *testing.T) {
	var buf bytes.Buffer
	le := func(v any) { _ = binary.Write(&buf, binary.LittleEndian, v) }
	str := func(s string) { le(int32(len(s))); buf.WriteString(s) }
	buf.WriteString("GRSM")
	buf.WriteByte(2)
	buf.WriteByte(3)
	le(int32(1000)) // anim length
	le(int32(2))    // shade type
	buf.WriteByte(255)
	le(float32(30)) // frames per second
	le(int32(1))    // root node names
	str("root")
	le(int32(1)) // nodes
	str("root")
	str("")
	le(int32(2)) // node textures, by name
	str("model\\wall.bmp")
	str("model\\roof.bmp")
	for _, v := range []float32{1, 0, 0, 0, 1, 0, 0, 0, 1} {
		le(v)
	}
	le([3]float32{}) // offset
	le(int32(3))
	le([3]float32{0, 0, 0})
	le([3]float32{1, 0, 0})
	le([3]float32{0, 1, 0})
	le(int32(3))
	for i := 0; i < 3; i++ {
		le([4]byte{255, 255, 255, 255})
		le(float32(0))
		le(float32(0))
	}
	le(int32(1)) // faces
	le(int32(24))
	le([3]uint16{0, 1, 2})
	le([3]uint16{0, 1, 2})
	le(uint16(1)) // second node texture
	le(uint16(0))
	le(int32(0))
	le(int32(0))
	le(int32(0)) // scale keyframes
	le(int32(0)) // rotation keyframes
	le(int32(0)) // position keyframes
	le(int32(0)) // texture animations
	le(int32(0)) // volume boxes

	rsm, err := ParseRSM(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(rsm.Textures) != 2 || rsm.Textures[0] != "model\\wall.bmp" || rsm.Textures[1] != "model\\roof.bmp" {
		t.Fatalf("textures = %q, want only the node texture names", rsm.Textures)
	}
	if rsm.MainNodeName != "root" {
		t.Fatalf("main node = %q", rsm.MainNodeName)
	}
	refs := rsm.Nodes[0].TextureRefs
	face := rsm.Nodes[0].Faces[0]
	if got := rsm.Textures[refs[face.TextureID].Index]; got != "model\\roof.bmp" {
		t.Fatalf("face samples %q", got)
	}
}
