package res

import (
	"errors"
	"sort"
	"strings"
)

// MapModelAudit summarises how a map's RSM placements resolve against the
// loaded archives: models that cannot be read or parsed, texture names that
// resolve to no image, and models whose nodes carry keyframes (these take the
// animated draw path).
type MapModelAudit struct {
	Map               string
	Placements        int
	Models            int
	MissingModels     []string
	ParseErrors       []string
	Textures          int
	UnresolvedTexture []string // sampled by a face but no image resolves
	UnresolvedUnused  []string // listed in the texture table, never sampled
	AnimatedModels    []string
	RSM2Models        int
}

// AuditMapModels reads mapName.rsw and checks every unique model and texture
// it references. Names are reported as stored in the archive (CP949 bytes).
func AuditMapModels(manager *Manager, mapName string) (MapModelAudit, error) {
	audit := MapModelAudit{Map: mapName}
	if manager == nil {
		return audit, errors.New("no resource manager")
	}
	var rswData []byte
	var err error
	for _, candidate := range []string{"data\\" + mapName + ".rsw", mapName + ".rsw"} {
		if rswData, err = manager.ReadFile(candidate); err == nil {
			break
		}
	}
	if err != nil {
		return audit, err
	}
	rsw, err := ParseRSW(rswData)
	if err != nil {
		return audit, err
	}
	seenModel := map[string]bool{}
	seenTexture := map[string]bool{}
	for _, placement := range rsw.Models {
		if placement.Filename == "" {
			continue
		}
		audit.Placements++
		if seenModel[placement.Filename] {
			continue
		}
		seenModel[placement.Filename] = true
		audit.Models++
		var data []byte
		for _, candidate := range RSMModelCandidates(placement.Filename) {
			if data, err = manager.ReadFile(candidate); err == nil {
				break
			}
		}
		if data == nil {
			audit.MissingModels = append(audit.MissingModels, placement.Filename)
			continue
		}
		rsm, err := ParseRSM(data)
		if err != nil {
			audit.ParseErrors = append(audit.ParseErrors, placement.Filename+": "+err.Error())
			continue
		}
		if rsm.VersionMajor >= 2 {
			audit.RSM2Models++
		}
		if rsmHasKeyframes(rsm) {
			audit.AnimatedModels = append(audit.AnimatedModels, placement.Filename)
		}
		sampled := map[string]bool{}
		for _, name := range rsmReferencedTextures(rsm) {
			sampled[name] = true
		}
		for _, name := range rsm.Textures {
			key := strings.ToLower(strings.ReplaceAll(name, "/", "\\"))
			if name == "" || seenTexture[key] {
				continue
			}
			seenTexture[key] = true
			audit.Textures++
			if _, _, err := LoadImage(manager, GroundTextureCandidates(name)); err == nil {
				continue
			}
			if sampled[name] {
				audit.UnresolvedTexture = append(audit.UnresolvedTexture, name)
			} else {
				audit.UnresolvedUnused = append(audit.UnresolvedUnused, name)
			}
		}
	}
	sort.Strings(audit.MissingModels)
	sort.Strings(audit.ParseErrors)
	sort.Strings(audit.UnresolvedTexture)
	sort.Strings(audit.UnresolvedUnused)
	sort.Strings(audit.AnimatedModels)
	return audit, nil
}

// rsmReferencedTextures lists the texture names faces can actually sample.
func rsmReferencedTextures(rsm *RSM) []string {
	var out []string
	seen := map[int32]bool{}
	for i := range rsm.Nodes {
		node := &rsm.Nodes[i]
		for _, face := range node.Faces {
			if int(face.TextureID) >= len(node.TextureRefs) {
				continue
			}
			index := node.TextureRefs[face.TextureID].Index
			if seen[index] || index < 0 || int(index) >= len(rsm.Textures) {
				continue
			}
			seen[index] = true
			out = append(out, rsm.Textures[index])
		}
	}
	return out
}

func rsmHasKeyframes(rsm *RSM) bool {
	for i := range rsm.Nodes {
		node := &rsm.Nodes[i]
		if len(node.PositionKeyframes) > 0 || len(node.RotationKeyframes) > 1 || len(node.ScaleKeyframes) > 0 {
			return true
		}
	}
	return false
}
