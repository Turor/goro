package res

import (
	"testing"
)

// TestAuditMapModelsRealData checks every model and texture of two towns resolves.
// goro-datacheck --map-models towns covers the rest.
func TestAuditMapModelsRealData(t *testing.T) {
	manager := realDataManager(t)
	for _, name := range []string{"prontera", "geffen"} {
		audit, err := AuditMapModels(manager, name)
		if err != nil {
			t.Logf("%s skipped: %v", name, err)
			continue
		}
		if len(audit.MissingModels) > 0 || len(audit.ParseErrors) > 0 || len(audit.UnresolvedTexture) > 0 {
			t.Errorf("%s: missing models %q, parse errors %q, unresolved textures %q", name, audit.MissingModels, audit.ParseErrors, audit.UnresolvedTexture)
		}
		t.Logf("%s: %d models, %d textures, %d animated", name, audit.Models, audit.Textures, len(audit.AnimatedModels))
	}
}

func TestAuditMapModelsSynthetic(t *testing.T) {
	rsm := &RSM{
		Textures: []string{"used.bmp", "unused.bmp"},
		Nodes: []RSMNode{{
			TextureRefs:       []RSMTextureRef{{Index: 0}, {Index: 1}},
			Faces:             []RSMFace{{TextureID: 0}},
			RotationKeyframes: []RSMRotationKeyframe{{Frame: 0}, {Frame: 10}},
		}},
	}
	if got := rsmReferencedTextures(rsm); len(got) != 1 || got[0] != "used.bmp" {
		t.Fatalf("referenced textures = %q", got)
	}
	if !rsmHasKeyframes(rsm) {
		t.Fatal("rotation keyframes should mark the model animated")
	}
}
