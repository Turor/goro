//go:build shots

package ui

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/gogpu/ui/offscreen"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/session"
)

func TestGuildAllianceWindowShot(t *testing.T) {
	out := os.Getenv("GORO_SHOT_OUT")
	if out == "" {
		t.Skip("GORO_SHOT_OUT not set")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx := Context{
		Session: &session.Session{
			AccountID:     2000049,
			CharID:        150069,
			Selected:      session.Character{Name: "kgap27"},
			GuildID:       4,
			GuildName:     "KgapGuild",
			EmblemVersion: 1,
			Guild: session.Guild{
				ID: 4, IsMaster: true, Right: 0x111, MenuAccess: 0xd7,
				Level: 3, UserNum: 2, MaxUserNum: 16, UserAverageLevel: 40,
				Exp: 12000, MaxExp: 2000000, Point: 8, EmblemVersion: 1,
				Name: "KgapGuild", MasterName: "kgap27", ManageLand: "Two Castles",
				Relations: []session.GuildRelation{
					{Relation: session.GuildRelationAlliance, GuildID: 11, Name: "AlliedGuild"},
					{Relation: session.GuildRelationAlliance, GuildID: 12, Name: "FriendsOfKgap"},
					{Relation: session.GuildRelationOpposition, GuildID: 22, Name: "EnemyGuild"},
				},
				Castles: []session.GuildCastle{
					{ID: 1, Economy: 32, Defense: 18, HasInvestment: true},
					{ID: 16, Economy: 11, Defense: 9, HasInvestment: true},
				},
			},
		},
		ScreenW: 1280,
		ScreenH: 720,
	}
	w := &GuildWindow{selectedCastle: 1}
	w.OpenWindow(ctx)
	root := w.widgetTree(ctx)
	r := offscreen.NewRenderer(guildWindowWidth+48, guildWindowHeight+48, offscreen.WithBackground(widget.Color{R: 0.18, G: 0.19, B: 0.22, A: 1}), offscreen.WithScale(1))
	r.Render(root)
	path := filepath.Join(out, "guild-alliances.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, r.Image()); err != nil {
		t.Fatal(err)
	}
}
