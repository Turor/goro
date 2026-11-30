package render

import "math"

// Frustum culling for world meshes that are drawn one at a time: the sun
// shadow pass, posed (moved or animated) models, and alpha meshes. A mesh
// whose bounding box lies wholly outside one clip plane rasterizes nothing,
// so skipping its draw leaves every pixel unchanged.

// meshBounds returns the model-space box of every vertex position.
func meshBounds(vertices []Vertex3D) (lo, hi [3]float32, ok bool) {
	if len(vertices) == 0 {
		return lo, hi, false
	}
	inf := float32(math.Inf(1))
	lo = [3]float32{inf, inf, inf}
	hi = [3]float32{-inf, -inf, -inf}
	for _, v := range vertices {
		p := [3]float32{v.X, v.Y, v.Z}
		for i, value := range p {
			f := float64(value)
			if math.IsNaN(f) || math.IsInf(f, 0) {
				return [3]float32{}, [3]float32{}, false
			}
			lo[i] = min(lo[i], value)
			hi[i] = max(hi[i], value)
		}
	}
	return lo, hi, true
}

// boxOutsideClip reports whether the box lo..hi, placed by model and projected
// by viewProj (column-major, as the shaders use them), lies wholly outside one
// clip plane. depth adds the near and far planes. A box with no bounds or a
// non-finite corner is never culled.
func boxOutsideClip(viewProj, model [16]float32, lo, hi [3]float32, depth bool) bool {
	mvp := mulMat4(viewProj, model)
	var outside [6]int
	for corner := 0; corner < 8; corner++ {
		x, y, z := lo[0], lo[1], lo[2]
		if corner&1 != 0 {
			x = hi[0]
		}
		if corner&2 != 0 {
			y = hi[1]
		}
		if corner&4 != 0 {
			z = hi[2]
		}
		cx := mvp[0]*x + mvp[4]*y + mvp[8]*z + mvp[12]
		cy := mvp[1]*x + mvp[5]*y + mvp[9]*z + mvp[13]
		cz := mvp[2]*x + mvp[6]*y + mvp[10]*z + mvp[14]
		cw := mvp[3]*x + mvp[7]*y + mvp[11]*z + mvp[15]
		if !finite32(cx) || !finite32(cy) || !finite32(cz) || !finite32(cw) {
			return false
		}
		if cx < -cw {
			outside[0]++
		}
		if cx > cw {
			outside[1]++
		}
		if cy < -cw {
			outside[2]++
		}
		if cy > cw {
			outside[3]++
		}
		// The GPU keeps 0 <= z <= w. Testing against -w keeps a little more
		// than needed, which is always safe.
		if depth && cz < -cw {
			outside[4]++
		}
		if depth && cz > cw {
			outside[5]++
		}
	}
	for _, count := range outside {
		if count == 8 {
			return true
		}
	}
	return false
}

func finite32(v float32) bool {
	f := float64(v)
	return !math.IsNaN(f) && !math.IsInf(f, 0)
}

// drawModelMatrix is the model matrix the GPU will use for mesh this frame.
// A mesh past the model-uniform slots is drawn with the identity slot.
func (r *gpuRenderer) drawModelMatrix(mesh *WorldMesh) [16]float32 {
	if r != nil && mesh != nil {
		if _, ok := r.modelOffset[mesh]; ok {
			return mesh.ModelMatrix()
		}
	}
	return identityModelMatrix()
}

// meshOutsideView reports whether mesh is wholly off screen. Only the side
// planes are tested: world shaders take depth from a separate position.
func (r *gpuRenderer) meshOutsideView(mesh *WorldMesh) bool {
	if r == nil || mesh == nil || !r.frameCullView || !mesh.boundsOK {
		return false
	}
	if boxOutsideClip(r.frameViewProj, r.drawModelMatrix(mesh), mesh.boundsMin, mesh.boundsMax, false) {
		r.frameCull.WorldCulled++
		return true
	}
	return false
}

// meshOutsideShadow reports whether mesh is wholly outside the sun shadow volume.
func (r *gpuRenderer) meshOutsideShadow(mesh *WorldMesh) bool {
	if r == nil || mesh == nil || !r.frameShadowValid || !mesh.boundsOK {
		return false
	}
	return boxOutsideClip(r.frameShadowVP, r.drawModelMatrix(mesh), mesh.boundsMin, mesh.boundsMax, true)
}

// cullStats counts the draws frustum culling kept and skipped in one frame.
type cullStats struct {
	ShadowDrawn  int
	ShadowCulled int
	// ShadowBatches counts shadow-pass DrawIndexed calls for world meshes.
	ShadowBatches int
	WorldCulled   int
}
