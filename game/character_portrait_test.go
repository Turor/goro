package game

import (
	"bytes"
	"image"
	"testing"

	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/db"
	"github.com/kivutar/goro/game/internal/testutil"
	"github.com/kivutar/goro/res"
	"github.com/kivutar/goro/session"
	worldstate "github.com/kivutar/goro/world"
)

func TestCharacterPortraitImageCachesUntilAppearanceChanges(t *testing.T) {
	manager := testutil.RealDataManager(t)
	mode := &WorldMode{}
	ctx := client.Context{
		Resources: manager,
		Session: &session.Session{
			Sex:      1,
			Selected: session.Character{ID: 1, Name: "Kgap02", Job: 0, Hair: 1, HeadPal: 1},
		},
	}
	first := mode.CharacterPortraitImage(ctx, 72, 72)
	if first == nil {
		t.Fatal("expected a paperdoll bust portrait")
	}
	if first.Bounds() != image.Rect(0, 0, 72, 72) {
		t.Fatalf("portrait bounds = %v, want 72x72", first.Bounds())
	}
	if mode.CharacterPortraitImage(ctx, 72, 72) != first {
		t.Fatal("unchanged appearance was not cached")
	}

	ctx.Session.Selected.HeadTop = 16
	second := mode.CharacterPortraitImage(ctx, 72, 72)
	if second == nil {
		t.Fatal("expected a portrait after equipping a hat")
	}
	if second == first || bytes.Equal(first.(*image.RGBA).Pix, second.(*image.RGBA).Pix) {
		t.Fatal("headgear change did not rebuild the portrait")
	}

	ctx.Session.Selected.Hair = 2
	third := mode.CharacterPortraitImage(ctx, 72, 72)
	if third == nil || third == second || bytes.Equal(second.(*image.RGBA).Pix, third.(*image.RGBA).Pix) {
		t.Fatal("hair change did not rebuild the portrait")
	}

	ctx.Resources = &res.Manager{Root: t.TempDir()}
	if mode.CharacterPortraitImage(ctx, 72, 72) != nil {
		t.Fatal("portrait reused after changing client assets")
	}
}

func TestCharacterPortraitImageUsesMountedVisualJob(t *testing.T) {
	manager := testutil.RealDataManager(t)
	mode := &WorldMode{}
	character := session.Character{ID: 1, Name: "Kgap02", Job: int16(db.JobKnight), Hair: 1, HeadPal: 1, Option: 0}
	ctx := client.Context{
		Resources: manager,
		Session:   &session.Session{Sex: 1, Selected: character},
	}
	plain := mode.CharacterPortraitImage(ctx, 72, 72)
	if plain == nil {
		t.Fatal("expected a knight bust")
	}
	ctx.World = &worldstate.World{}
	ctx.World.Player.HasState = true
	ctx.World.Player.EffectState = db.EffectStateRiding
	mounted := mode.CharacterPortraitImage(ctx, 72, 72)
	if mounted == nil {
		t.Fatal("expected a mounted bust using the rider torso of the mount sprite")
	}
	if mounted == plain || bytes.Equal(plain.(*image.RGBA).Pix, mounted.(*image.RGBA).Pix) {
		t.Fatal("mount effect state did not change the portrait")
	}
}

func TestCharacterPortraitImageRebuildsWhenUpscalingToggles(t *testing.T) {
	manager := testutil.RealDataManager(t)
	mode := &WorldMode{}
	runtime := &upscaleRuntime{}
	ctx := client.Context{
		Resources: manager,
		Runtime:   runtime,
		Session: &session.Session{
			Sex:      1,
			Selected: session.Character{ID: 1, Name: "Kgap02", Job: 0, Hair: 1, HeadPal: 1},
		},
	}
	off := mode.CharacterPortraitImage(ctx, 72, 72)
	if off == nil {
		t.Fatal("expected a portrait with upscaling off")
	}
	if mode.CharacterPortraitImage(ctx, 72, 72) != off {
		t.Fatal("unchanged upscaling setting was not cached")
	}
	runtime.on = true
	on := mode.CharacterPortraitImage(ctx, 72, 72)
	if on == nil {
		t.Fatal("expected a portrait with upscaling on")
	}
	if on == off || bytes.Equal(off.(*image.RGBA).Pix, on.(*image.RGBA).Pix) {
		t.Fatal("toggling upscaling did not rebuild the portrait")
	}
	if mode.CharacterPortraitImage(ctx, 72, 72) != on {
		t.Fatal("upscaled portrait was not cached")
	}
	runtime.on = false
	if mode.CharacterPortraitImage(ctx, 72, 72) != off {
		t.Fatal("turning upscaling off did not restore the cached unscaled portrait")
	}
}

func TestEquipmentPreviewImageUsesUpscaling(t *testing.T) {
	manager := testutil.RealDataManager(t)
	mode := &WorldMode{}
	runtime := &upscaleRuntime{}
	ctx := client.Context{
		Resources: manager,
		Runtime:   runtime,
		Session: &session.Session{
			Sex:      1,
			Selected: session.Character{ID: 1, Name: "Kgap02", Job: 0, Hair: 1, HeadPal: 1},
		},
	}
	off := mode.EquipmentPreviewImage(ctx, 120, 180)
	runtime.on = true
	on := mode.EquipmentPreviewImage(ctx, 120, 180)
	if off == nil || on == nil {
		t.Fatal("expected gear previews with upscaling off and on")
	}
	if bytes.Equal(off.(*image.RGBA).Pix, on.(*image.RGBA).Pix) {
		t.Fatal("gear paperdoll did not use upscaling")
	}
}

type upscaleRuntime struct{ on bool }

func (r *upscaleRuntime) Fullscreen() bool           { return false }
func (r *upscaleRuntime) SetFullscreen(bool)         {}
func (r *upscaleRuntime) VSync() bool                { return false }
func (r *upscaleRuntime) SetVSync(bool)              {}
func (r *upscaleRuntime) FPS() bool                  { return false }
func (r *upscaleRuntime) SetFPS(bool)                {}
func (r *upscaleRuntime) Anisotropy() int            { return 0 }
func (r *upscaleRuntime) SetAnisotropy(int)          {}
func (r *upscaleRuntime) TextureUpscaling() bool     { return r.on }
func (r *upscaleRuntime) SetTextureUpscaling(v bool) { r.on = v }
func (r *upscaleRuntime) SmoothSprites() bool        { return false }
func (r *upscaleRuntime) SetSmoothSprites(bool)      {}
func (r *upscaleRuntime) MSAA() bool                 { return false }
func (r *upscaleRuntime) SetMSAA(bool)               {}
func (r *upscaleRuntime) Bloom() bool                { return false }
func (r *upscaleRuntime) SetBloom(bool)              {}
func (r *upscaleRuntime) SSAO() bool                 { return false }
func (r *upscaleRuntime) SetSSAO(bool)               {}
func (r *upscaleRuntime) FXAA() bool                 { return false }
func (r *upscaleRuntime) SetFXAA(bool)               {}
func (r *upscaleRuntime) EnhancedLighting() bool     { return false }
func (r *upscaleRuntime) SetEnhancedLighting(bool)   {}
func (r *upscaleRuntime) StarlightNight() bool       { return false }
func (r *upscaleRuntime) SetStarlightNight(bool)     {}
func (r *upscaleRuntime) ShadowQuality() string      { return "" }
func (r *upscaleRuntime) SetShadowQuality(string)    {}
