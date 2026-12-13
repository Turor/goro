//go:build shots

package game

import (
	"image"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/db"
	"github.com/kivutar/goro/game/scene"
	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/res"
	"github.com/kivutar/goro/session"
	gameui "github.com/kivutar/goro/ui"
)

type skillShotAssets struct{ shotAssets }

func (skillShotAssets) SkillIconImage(manager *res.Manager, skill session.Skill) image.Image {
	if manager == nil || skill.ID == 0 {
		return nil
	}
	name, ok := manager.SkillResourceName(int(skill.ID))
	if !ok {
		return nil
	}
	img, _, err := res.LoadTextureExactWithin(manager, res.SkillIconTextureCandidates(name, int(skill.ID)), scene.FrameRemoteBudget)
	if err != nil {
		return nil
	}
	return img
}

var _ = render.NewImage

func skillShotSession(job int) *session.Session {
	s := &session.Session{Sex: 1}
	s.Selected = session.Character{ID: 2000102, Name: "Tester", Job: int16(job), Level: 99, JobLevel: 50}
	s.Skills.Points = 9
	seen := map[uint16]bool{}
	n := 0
	for _, g := range db.SkillTreeSkillGroups(job) {
		for _, id := range g.SkillIDs {
			if seen[id] {
				continue
			}
			seen[id] = true
			n++
			if n%3 == 0 {
				continue // not yet learned: stays locked
			}
			maxLv, _ := db.SkillMaxLevel(id)
			lv := 1 + n%4
			if maxLv > 0 && lv > maxLv {
				lv = maxLv
			}
			s.Skills.List = append(s.Skills.List, session.Skill{ID: id, Level: lv, MaxLevel: maxLv, Upgradable: n%2 == 0})
		}
	}
	return s
}

func TestRenderSkillWindowShots(t *testing.T) {
	out := os.Getenv("GORO_SHOT_OUT")
	if out == "" {
		t.Fatal("GORO_SHOT_OUT is required")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	manager := shotResourceManager(t)
	assets := skillShotAssets{}
	for _, jobSpec := range strings.Split(os.Getenv("GORO_SHOT_JOBS"), ",") {
		job, err := strconv.Atoi(jobSpec)
		if err != nil {
			continue
		}
		ctx := client.Context{Session: skillShotSession(job), Resources: manager, ScreenW: 1280, ScreenH: 720}
		manager.EnsureSkillTree()
		for _, tree := range []bool{false, true} {
			w := &gameui.SkillWindow{}
			w.SetTreeMode(ctx, tree)
			w.Toggle(ctx)
			for tab := 0; tab < 5; tab++ {
				w.ShotSetTab(tab)
				root := w.ShotWidget(ctx, assets, nil)
				sw, sh := w.ShotSize()
				mode := "list"
				if tree {
					mode = "tree"
				}
				writeShot(t, filepath.Join(out, "job"+jobSpec+"-"+mode+"-tab"+strconv.Itoa(tab)+".png"), root, sw+48, sh+48)
			}
		}
	}
}
