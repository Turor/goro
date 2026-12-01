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
