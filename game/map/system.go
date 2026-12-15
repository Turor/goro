package maps

import (
	"time"

	"github.com/kivutar/goro/game/scene"
	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/res"
)

type System struct {
	lightStats          LightStats
	pointLights         []render.PointLight
	pointLightRSWCount  int
	pointLightsRSW      *res.RSW
	pointLightsGND      *res.GND
	lightDebugLines     []string
	lightDebugAt        time.Time
	WhitePixel          *render.Image
	tileCursor          *render.Image
	groundMarker        *render.Image
	Textures            map[string]*render.Image
	Images              Textures
	UpscaleTextures     bool // Captured when loading the map; cached meshes keep matching UVs.
	TextureMiss         map[string]struct{}
	rsmMeshCache        map[int][]retainedWorldMesh
	rsmWorldBoundsCache map[int]modelBounds
	rsmNodeMatrices     map[*res.RSM]map[string]scene.Mat4
	rsmAnimNodes        map[*res.RSM]animatedRSMNodeCache
	rsmBoundsCache      map[rsmBoundsCacheKey]rsmBounds
	rsmFaceMetaCache    map[*res.RSM]map[*res.RSMNode][]rsmFaceMeta
	rsmAnimScratch      animatedRSMScratch
	rsmPlacementGrid    *rsmPlacementGrid
	runtimeRSMModels    map[string]*res.RSM
	gndMeshCache        *gndRetainedMeshCache
	gndNormalSource     *res.GND
	gndTopNormals       [][4]scene.Point3
	MapSoundNext        map[int]time.Time
	rswEffectSource     *res.RSW
	rswEffects          []rswEffectEmitter
	Night               bool
	lampMixRSW          *res.RSW
	lampMixAt           time.Time
	lampMix             float32
	unbakedLighting     bool
	// StarlightNight draws Enhanced nights as cool moonlight (starlight.go).
	StarlightNight bool
	skyClock       SkyClock
	skyRSW         *res.RSW
	waterRetain    *waterRetainCache
}

func (m *System) ResetGeometry() {
	m.rsmMeshCache = make(map[int][]retainedWorldMesh)
	m.rsmWorldBoundsCache = make(map[int]modelBounds)
	m.rsmNodeMatrices = make(map[*res.RSM]map[string]scene.Mat4)
	m.rsmAnimNodes = make(map[*res.RSM]animatedRSMNodeCache)
	m.rsmBoundsCache = make(map[rsmBoundsCacheKey]rsmBounds)
	m.rsmFaceMetaCache = make(map[*res.RSM]map[*res.RSMNode][]rsmFaceMeta)
	m.rsmAnimScratch.reset()
	m.rsmPlacementGrid = nil
	m.gndMeshCache = nil
	m.waterRetain = nil
}

// SetUnbakedLighting switches the Korangar lighting model (Enhanced only): no
// CPU-baked light in vertex colours, Korangar's sun direction. Cached meshes
// are rebuilt when it changes.
func (m *System) SetUnbakedLighting(enabled bool) {
	if m == nil || m.unbakedLighting == enabled {
		return
	}
	m.unbakedLighting = enabled
	m.InvalidateLighting()
}

func (m *System) UnbakedLighting() bool {
	return m != nil && m.unbakedLighting
}

func (m *System) InvalidateLighting() {
	m.gndMeshCache = nil
	m.rsmMeshCache = make(map[int][]retainedWorldMesh)
	m.waterRetain = nil
}
