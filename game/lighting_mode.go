package game

import (
	"time"

	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/render"
)

func lightingModeFrom(ctx client.Context) (enhanced bool, starlight bool, quality string) {
	enhanced = ctx.Config.Render.EnhancedLighting
	starlight = ctx.Config.Render.StarlightNight
	quality = ctx.Config.Render.ShadowQuality
	if ctx.Runtime != nil {
		enhanced = ctx.Runtime.EnhancedLighting()
		starlight = ctx.Runtime.StarlightNight()
		quality = ctx.Runtime.ShadowQuality()
	}
	return enhanced, starlight, quality
}

// applyLightingMode copies the current Enhanced setting onto the map system
// before any meshes are built. A mid-load toggle invalidates cached bakes.
func (m *WorldMode) applyLightingMode(ctx client.Context) (enhanced bool, quality string) {
	if m == nil {
		return false, ""
	}
	enhanced, starlight, quality := lightingModeFrom(ctx)
	if ctx.World != nil {
		ctx.World.UnbakedLighting = enhanced
	}
	m.mapScene.SetUnbakedLighting(enhanced)
	m.mapScene.StarlightNight = starlight
	return enhanced, quality
}

// publishFrameLighting keeps the GPU lighting uniform on the current model
// even while the map is loading or textures are still uploading, so a zone
// change cannot leave Classic baked uniforms in the buffer used by the
// first world frame.
func (m *WorldMode) publishFrameLighting(ctx client.Context, screen *render.Frame, enhanced bool, quality string) {
	if m == nil || screen == nil {
		return
	}
	if ctx.World != nil && (ctx.World.GND != nil || ctx.World.RSW != nil) {
		width, height := screen.Bounds().Dx(), screen.Bounds().Dy()
		m.mapScene.SubmitMapLighting(screen, ctx.World.GND, ctx.World.RSW, m.sceneProjection(ctx, width, height, time.Now()), enhanced, quality)
		return
	}
	screen.SetEnhancedLighting(enhanced)
}
