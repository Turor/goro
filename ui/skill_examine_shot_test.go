//go:build shots

package ui

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/gogpu/ui/offscreen"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/db"
	"github.com/kivutar/goro/res"
	"github.com/kivutar/goro/session"
)

func TestSkillExamineWindowShot(t *testing.T) {
	out := os.Getenv("GORO_SHOT_OUT")
	if out == "" {
		t.Skip("GORO_SHOT_OUT not set")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx := examineContext()
	if dir := os.Getenv("GORO_SHOT_DATA"); dir != "" {
		manager, err := res.NewManager(dir)
		if err != nil {
			t.Fatal(err)
		}
		ctx.Resources = manager
	}
	bash := session.Skill{ID: db.SkillSMMagnum, Level: 1, SPCost: 15, Range: 1}
	for _, tc := range []struct {
		name string
		open func(w *ItemInfoWindow)
	}{
		{"skill-info-no-icon", func(w *ItemInfoWindow) { w.openSkillExamine(ctx, bash, nil, 10, 40) }},
		{"hotbar-skill-description-with-icon", func(w *ItemInfoWindow) { w.openSkill(ctx, bash, nil, 10, 40) }},
	} {
		w := &ItemInfoWindow{}
		tc.open(w)
		root := w.widgetTree(ctx)
		r := offscreen.NewRenderer(w.windowWidth()+48, w.windowHeight(ctx)+48, offscreen.WithBackground(widget.Color{R: 0.18, G: 0.19, B: 0.22, A: 1}), offscreen.WithScale(2))
		r.Render(root)
		f, err := os.Create(filepath.Join(out, tc.name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, r.Image()); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
}
