package render

import (
	"image"
	"image/color"
	"math"
	"time"
)

// Frame is the per-frame screen target. It owns draw command buffers and
// frame-only state; Image is only CPU texture data.
type Frame struct {
	width  int
	height int

	screenScaleX float32
	screenScaleY float32

	commands        []DrawCommand
	worldCommands   []WorldCommand
	worldMeshes     []WorldMeshCommand
	worldBillboards []WorldBillboardCommand
	uiTextBoxes     []UITextBoxCommand
	uiTextLabels    []UITextLabelCommand
	uiActorLabels   []UIActorLabelCommand
	imageUploads    []*Image

	clear              color.RGBA
	camera             Camera3D
	hallucination      bool
	hallucinationPhase float32

	sunLight      SunLight
	pointLights   []PointLight
	viewProj      [16]float32
	shadowVP      [16]float32
	cascades      ShadowCascades
	hasCascades   bool
	hasMapLight   bool
	enhancedLight bool
	lightDebug    bool
	shadowQuality string

	// sunViewCasters replace the sun shadow casters of the world billboards
	// in sunViewSkip (half-open index ranges): see ReplaceSunCastersFrom.
	sunViewCasters []WorldBillboardCommand
	sunViewSkip    [][2]int
}

func NewFrame(width, height int) *Frame {
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	return &Frame{
		width:        width,
		height:       height,
		screenScaleX: 1,
		screenScaleY: 1,
	}
}

func (f *Frame) Bounds() image.Rectangle {
	if f == nil {
		return image.Rectangle{}
	}
	return image.Rect(0, 0, f.width, f.height)
}

func (f *Frame) BeginFrame() {
	if f == nil {
		return
	}
	f.commands = f.commands[:0]
	f.worldCommands = f.worldCommands[:0]
	f.worldMeshes = f.worldMeshes[:0]
	f.worldBillboards = f.worldBillboards[:0]
	f.sunViewCasters = f.sunViewCasters[:0]
	f.sunViewSkip = f.sunViewSkip[:0]
	f.uiTextBoxes = f.uiTextBoxes[:0]
	f.uiTextLabels = f.uiTextLabels[:0]
	f.uiActorLabels = f.uiActorLabels[:0]
	clear(f.imageUploads)
	f.imageUploads = f.imageUploads[:0]
	f.camera = Camera3D{}
	f.hallucination = false
	f.hallucinationPhase = 0
	f.sunLight = SunLight{}
	f.pointLights = f.pointLights[:0]
	f.viewProj = [16]float32{}
	f.shadowVP = [16]float32{}
	f.cascades = ShadowCascades{}
	f.hasCascades = false
	f.hasMapLight = false
	f.enhancedLight = false
	f.lightDebug = false
	f.shadowQuality = ""
}

// SetLightDebug turns on the light tile heatmap for this frame.
func (f *Frame) SetLightDebug(enabled bool) {
	if f == nil {
		return
	}
	f.lightDebug = enabled
}

// SetMapLighting publishes the map sun, point lights, and shadow matrix for this frame.
func (f *Frame) SetMapLighting(sun SunLight, points []PointLight, viewProj, shadowVP [16]float32, enhanced bool) {
	if f == nil {
		return
	}
	f.sunLight = sun
	f.pointLights = append(f.pointLights[:0], points...)
	f.viewProj = viewProj
	f.shadowVP = shadowVP
	f.hasMapLight = true
	f.enhancedLight = enhanced
}

// EnhancedLighting reports whether this frame is using the Korangar pipeline.
func (f *Frame) EnhancedLighting() bool {
	return f != nil && f.enhancedLight
}

// SetEnhancedLighting records the lighting model for this frame even when the
// map is still loading and no sun has been published yet. BeginFrame clears it.
func (f *Frame) SetEnhancedLighting(enabled bool) {
	if f == nil {
		return
	}
	f.enhancedLight = enabled
}

// MapSunLight is the sun published by SetMapLighting for this frame.
func (f *Frame) MapSunLight() SunLight {
	if f == nil {
		return SunLight{}
	}
	return f.sunLight
}

// SetShadowQuality records the Enhanced shadow quality for this frame
// (off, low, or high). Lamp shadow cards use it to decide how many
// nearby lights cast a character card.
func (f *Frame) SetShadowQuality(value string) {
	if f == nil {
		return
	}
	quality, _ := ParseShadowQuality(value)
	f.shadowQuality = quality
}

// ShadowQuality is the Enhanced shadow quality published for this frame.
func (f *Frame) ShadowQuality() string {
	if f == nil || f.shadowQuality == "" {
		return DefaultShadowQuality
	}
	return f.shadowQuality
}

// PointLights is the Enhanced point-light set published for this frame.
func (f *Frame) PointLights() []PointLight {
	if f == nil {
		return nil
	}
	return f.pointLights
}

// SetShadowCascades publishes this frame's sun shadow cascades. Without them
// Enhanced draws no sun shadow.
func (f *Frame) SetShadowCascades(c ShadowCascades) {
	if f == nil {
		return
	}
	f.cascades = c
	f.hasCascades = true
}

func (f *Frame) SetHallucination(elapsed time.Duration) {
	if f == nil {
		return
	}
	f.hallucination = true
	// Seven degrees per original 60 Hz tick, independent of rendering FPS.
	f.hallucinationPhase = float32(math.Mod(max(0, elapsed.Seconds())*420, 360) * math.Pi / 180)
}

// PrepareImage uploads a texture with this frame without drawing it. Callers
// wait for FrameSubmitted before considering the upload complete.
func (f *Frame) PrepareImage(img *Image) {
	if f == nil || img == nil || img.pix == nil {
		return
	}
	f.imageUploads = append(f.imageUploads, img)
}

func (f *Frame) clearUIOverlayCommands() {
	if f == nil {
		return
	}
	f.uiTextBoxes = f.uiTextBoxes[:0]
	f.uiTextLabels = f.uiTextLabels[:0]
	f.uiActorLabels = f.uiActorLabels[:0]
}

func (f *Frame) SetScreenScale(x, y float32) {
	if f == nil {
		return
	}
	if x <= 0 || math.IsNaN(float64(x)) || math.IsInf(float64(x), 0) {
		x = 1
	}
	if y <= 0 || math.IsNaN(float64(y)) || math.IsInf(float64(y), 0) {
		y = 1
	}
	f.screenScaleX = x
	f.screenScaleY = y
}

func (f *Frame) SetCamera3D(camera Camera3D) {
	if f == nil {
		return
	}
	f.camera = camera
}

func (f *Frame) Fill(c color.Color) {
	if f == nil {
		return
	}
	f.clear = color.RGBAModel.Convert(c).(color.RGBA)
}

func (f *Frame) DrawImage(src *Image, opts *DrawImageOptions) {
	if f == nil || src == nil || src.pix == nil {
		return
	}
	var o DrawImageOptions
	if opts != nil {
		o = *opts
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	r, g, b, a := o.ColorScale.rgba()
	p0x, p0y := o.GeoM.apply(0, 0)
	p1x, p1y := o.GeoM.apply(float64(w), 0)
	p2x, p2y := o.GeoM.apply(0, float64(h))
	p3x, p3y := o.GeoM.apply(float64(w), float64(h))
	vertices := []Vertex{
		{DstX: float32(p0x), DstY: float32(p0y), SrcX: 0, SrcY: 0, ColorR: r, ColorG: g, ColorB: b, ColorA: a},
		{DstX: float32(p1x), DstY: float32(p1y), SrcX: float32(w), SrcY: 0, ColorR: r, ColorG: g, ColorB: b, ColorA: a},
		{DstX: float32(p2x), DstY: float32(p2y), SrcX: 0, SrcY: float32(h), ColorR: r, ColorG: g, ColorB: b, ColorA: a},
		{DstX: float32(p3x), DstY: float32(p3y), SrcX: float32(w), SrcY: float32(h), ColorR: r, ColorG: g, ColorB: b, ColorA: a},
	}
	f.DrawTrianglesOwned(vertices, quadIndices012213, src, &DrawTrianglesOptions{Filter: o.Filter, Address: AddressClampToZero, Blend: o.Blend})
}

func (f *Frame) DrawTriangles(vertices []Vertex, indices []uint16, texture *Image, opts *DrawTrianglesOptions) {
	if f == nil || texture == nil || texture.pix == nil {
		return
	}
	var o DrawTrianglesOptions
	if opts != nil {
		o = *opts
	}
	f.DrawTrianglesOwned(append([]Vertex(nil), vertices...), append([]uint16(nil), indices...), texture, &o)
}

func (f *Frame) DrawTrianglesOwned(vertices []Vertex, indices []uint16, texture *Image, opts *DrawTrianglesOptions) {
	if f == nil || texture == nil || texture.pix == nil {
		return
	}
	var o DrawTrianglesOptions
	if opts != nil {
		o = *opts
	}
	f.commands = append(f.commands, DrawCommand{
		Vertices: vertices,
		Indices:  indices,
		Texture:  texture,
		Options:  o,
	})
}

func (f *Frame) DrawTriangles3D(vertices []Vertex3D, indices []uint16, texture *Image, opts *DrawTrianglesOptions) {
	if f == nil || texture == nil || texture.pix == nil {
		return
	}
	var o DrawTrianglesOptions
	if opts != nil {
		o = *opts
	}
	f.DrawTriangles3DOwned(append([]Vertex3D(nil), vertices...), append([]uint16(nil), indices...), texture, &o)
}

func (f *Frame) DrawTriangles3DOwned(vertices []Vertex3D, indices []uint16, texture *Image, opts *DrawTrianglesOptions) {
	if f == nil || texture == nil || texture.pix == nil {
		return
	}
	var o DrawTrianglesOptions
	if opts != nil {
		o = *opts
	}
	f.worldCommands = append(f.worldCommands, WorldCommand{
		Vertices: vertices,
		Indices:  indices,
		Texture:  texture,
		Options:  o,
	})
}

func (f *Frame) DrawWorldMesh(mesh *WorldMesh) {
	if f == nil || mesh == nil || mesh.texture == nil || mesh.texture.pix == nil || len(mesh.vertices) == 0 || len(mesh.indices) == 0 {
		return
	}
	f.worldMeshes = append(f.worldMeshes, WorldMeshCommand{Mesh: mesh})
}

func (f *Frame) DrawWorldBillboard(cmd WorldBillboardCommand) {
	if f == nil || cmd.Texture == nil || cmd.Texture.pix == nil || cmd.Width <= 0 || cmd.Height <= 0 {
		return
	}
	f.worldBillboards = append(f.worldBillboards, cmd)
}

// BillboardMark is the number of world billboards submitted so far. Pass it
// to ReplaceSunCastersFrom after drawing an actor.
func (f *Frame) BillboardMark() int {
	if f == nil {
		return 0
	}
	return len(f.worldBillboards)
}

// ReplaceSunCastersFrom makes the sun shadow casters drawn into scratch the
// sun shadow casters of the world billboards submitted since mark. Those
// billboards still draw and still cast lamp shadows, but the sun shadow map
// uses the scratch casters instead. scratch holds the same actor drawn with
// the sprite frame a camera looking along the sun ray would see (SunViewYaw),
// so the shadow silhouette faces the way the character faces from the sun.
// Each caster's right axis is set to that sun camera's right, which keeps the
// silhouette unmirrored. It returns how many casters were taken; with none,
// nothing changes.
func (f *Frame) ReplaceSunCastersFrom(mark int, scratch *Frame) int {
	if f == nil || scratch == nil || mark < 0 || mark >= len(f.worldBillboards) {
		return 0
	}
	_, right, ok := SunViewYaw(f.sunLight.Direction)
	if !ok {
		return 0
	}
	casters := shadowCasterBillboards(scratch.worldBillboards)
	if len(casters) == 0 {
		return 0
	}
	for _, cmd := range casters {
		cmd.RightAxis = scale3(right, length3(cmd.RightAxis))
		f.sunViewCasters = append(f.sunViewCasters, cmd)
	}
	f.sunViewSkip = append(f.sunViewSkip, [2]int{mark, len(f.worldBillboards)})
	return len(casters)
}

// sunShadowCasters is the sun shadow map's sprite casters: the frame's
// casting billboards, with any replaced by ReplaceSunCastersFrom swapped for
// their sun-view casters.
func sunShadowCasters(screen *Frame) []WorldBillboardCommand {
	if len(screen.sunViewSkip) == 0 {
		return shadowCasterBillboards(screen.worldBillboards)
	}
	kept := make([]WorldBillboardCommand, 0, len(screen.worldBillboards))
	next := 0
	for _, r := range screen.sunViewSkip {
		if r[0] > next {
			kept = append(kept, screen.worldBillboards[next:r[0]]...)
		}
		if r[1] > next {
			next = r[1]
		}
	}
	if next < len(screen.worldBillboards) {
		kept = append(kept, screen.worldBillboards[next:]...)
	}
	out := shadowCasterBillboards(kept)
	return append(out, screen.sunViewCasters...)
}

// WorldCommands returns a copy of the immediate 3D triangle draws submitted
// this frame.
func (f *Frame) WorldCommands() []WorldCommand {
	if f == nil {
		return nil
	}
	out := make([]WorldCommand, len(f.worldCommands))
	copy(out, f.worldCommands)
	return out
}

// WorldMeshes returns a copy of the retained meshes submitted this frame.
func (f *Frame) WorldMeshes() []WorldMeshCommand {
	if f == nil {
		return nil
	}
	out := make([]WorldMeshCommand, len(f.worldMeshes))
	copy(out, f.worldMeshes)
	return out
}

// WorldBillboards returns a copy of the billboards submitted this frame.
func (f *Frame) WorldBillboards() []WorldBillboardCommand {
	if f == nil {
		return nil
	}
	out := make([]WorldBillboardCommand, len(f.worldBillboards))
	copy(out, f.worldBillboards)
	return out
}
