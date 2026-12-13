package ui

import (
	"strings"
	"testing"

	"github.com/kivutar/goro/db"
	"github.com/kivutar/goro/session"
)

func examineContext() Context {
	return Context{
		ScreenW: 1280, ScreenH: 720,
		Session: &session.Session{
			Selected: session.Character{Job: db.JobSwordman},
			Skills: session.Skills{Points: 1, List: []session.Skill{
				{ID: db.SkillSMBash, Level: 3, SPCost: 8, Range: 1},
				{ID: db.SkillSMMagnum, Level: 0},
			}},
		},
	}
}

func headerText(lines []itemInfoTextLine) string {
	var out []string
	for _, line := range lines {
		var b strings.Builder
		for _, run := range line.Runs {
			b.WriteString(run.Text)
		}
		out = append(out, b.String())
	}
	return strings.Join(out, "\n")
}

func TestSkillExamineHeaderListsLevelCostAndPrerequisites(t *testing.T) {
	ctx := examineContext()
	bash := headerText(skillExamineHeader(ctx, session.Skill{ID: db.SkillSMBash, Level: 3, SPCost: 8, Range: 1}))
	for _, want := range []string{"Level: 3 /", "SP Cost: 8", "Range: 1"} {
		if !strings.Contains(bash, want) {
			t.Fatalf("Bash header missing %q:\n%s", want, bash)
		}
	}
	magnum := skillExamineHeader(ctx, session.Skill{ID: db.SkillSMMagnum})
	text := headerText(magnum)
	if !strings.Contains(text, "Not learned (max Lv") || !strings.Contains(text, "Requires:") || !strings.Contains(text, "Lv 5") {
		t.Fatalf("Magnum Break header = %q", text)
	}
	// Bash is only Lv 3, so the Lv 5 prerequisite is in the themed unmet colour.
	last := magnum[len(magnum)-1]
	if last.Runs[0].Color != widgetColorRGBA(skillGridPrereqText) {
		t.Fatalf("unmet prerequisite colour = %+v", last.Runs[0].Color)
	}
	ctx.Session.Skills.List[0].Level = 5
	met := skillExamineHeader(ctx, session.Skill{ID: db.SkillSMMagnum})
	if met[len(met)-1].Runs[0].Color.A != 0 {
		t.Fatalf("met prerequisite should use the body text colour, got %+v", met[len(met)-1].Runs[0].Color)
	}
}

func TestSkillExamineWindowIsSingleReplacedAndToggled(t *testing.T) {
	ctx := examineContext()
	windows := &ItemWindows{}
	bash := session.Skill{ID: db.SkillSMBash, Level: 3}
	magnum := session.Skill{ID: db.SkillSMMagnum}
	open := func() []*ItemInfoWindow {
		var out []*ItemInfoWindow
		for _, info := range windows.descriptions {
			if info.IsOpen() && info.examineSkill != 0 {
				out = append(out, info)
			}
		}
		return out
	}

	windows.examineSkill(ctx, bash, nil, 300, 200)
	if got := open(); len(got) != 1 || got[0].examineSkill != db.SkillSMBash {
		t.Fatalf("after first right click: %d windows", len(got))
	}
	if !strings.Contains(headerText(open()[0].lines), "Level: 3") {
		t.Fatalf("window lines = %q", headerText(open()[0].lines))
	}

	windows.examineSkill(ctx, magnum, nil, 320, 220)
	if got := open(); len(got) != 1 || got[0].examineSkill != db.SkillSMMagnum {
		t.Fatalf("examining another skill must replace the window, have %d", len(got))
	}

	windows.examineSkill(ctx, magnum, nil, 320, 220)
	if got := open(); len(got) != 0 {
		t.Fatalf("examining the same skill again must close it, have %d", len(got))
	}

	// A hotbar description stays independent of the examine window.
	windows.openSkill(ctx, bash, nil, 100, 100)
	windows.examineSkill(ctx, bash, nil, 300, 200)
	windows.examineSkill(ctx, magnum, nil, 300, 200)
	windows.pruneClosed()
	if len(windows.descriptions) != 2 {
		t.Fatalf("hotbar description was closed by examine: %d windows", len(windows.descriptions))
	}
}

func TestSkillExamineWindowHasNoIconAndUsesTheWidth(t *testing.T) {
	ctx := examineContext()
	windows := &ItemWindows{}
	bash := session.Skill{ID: db.SkillSMBash, Level: 3, SPCost: 8, Range: 1}

	windows.examineSkill(ctx, bash, nil, 300, 200)
	var examine *ItemInfoWindow
	for _, info := range windows.descriptions {
		if info.examineSkill == db.SkillSMBash {
			examine = info
		}
	}
	if examine == nil {
		t.Fatal("no examine window")
	}
	if examine.showsIllustration() {
		t.Fatal("the skill info window still shows the icon column")
	}
	if len(examine.contentPanels(ctx)) != 1 {
		t.Fatalf("examine content has %d panels, want only the text", len(examine.contentPanels(ctx)))
	}
	if examine.width != itemInfoExamineWidth {
		t.Fatalf("examine window width = %d, want %d", examine.width, itemInfoExamineWidth)
	}
	if got, want := examine.descriptionWidth(), itemInfoExamineWidth-itemInfoWindowPad*2; got != want {
		t.Fatalf("examine text width = %d, want %d", got, want)
	}
	if examine.descriptionWidth() <= itemInfoDescriptionW {
		t.Fatalf("examine text width %d is not wider than the column beside an icon (%d)", examine.descriptionWidth(), itemInfoDescriptionW)
	}

	// The hotbar description keeps its icon column and the usual width.
	hotbar := &ItemInfoWindow{}
	hotbar.openSkill(ctx, bash, nil, 100, 100)
	if !hotbar.showsIllustration() || len(hotbar.contentPanels(ctx)) != 2 {
		t.Fatal("the hotbar skill description lost its icon column")
	}
	if hotbar.width != itemInfoWindowWidth || hotbar.descriptionWidth() != itemInfoDescriptionW {
		t.Fatalf("hotbar description width = %d / text %d", hotbar.width, hotbar.descriptionWidth())
	}
	if hotbar.examineSkill != 0 {
		t.Fatal("hotbar description marked as an examine window")
	}
}
