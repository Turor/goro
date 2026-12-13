package ui

import (
	"slices"
	"strings"
	"testing"

	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/uitest"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/db"
	"github.com/kivutar/goro/session"
	"github.com/kivutar/goro/ui/rotheme"
)

func linkTestEntry(position int, id uint16, level int) skillGridEntry {
	skill := session.Skill{ID: id, Level: level}
	return skillGridEntry{position: position, skill: skill, display: skill, name: skillDisplayName(nil, skill)}
}

func TestSkillGridLinksFollowPrerequisitesOnTheSameTab(t *testing.T) {
	entries := []skillGridEntry{
		linkTestEntry(0, db.SkillKNSpearmastery, 1),
		linkTestEntry(1, db.SkillKNPierce, 3),
		linkTestEntry(2, db.SkillKNSpearstab, 0),
		linkTestEntry(9, db.SkillKNSpearboomerang, 0),
	}
	got := skillGridLinks(db.JobKnight, entries)
	want := map[[2]int]bool{{0, 1}: true, {1, 2}: false, {1, 9}: true}
	if len(got) != len(want) {
		t.Fatalf("links = %+v, want %d links", got, len(want))
	}
	for _, link := range got {
		met, ok := want[[2]int{link.from, link.to}]
		if !ok || met != link.met {
			t.Fatalf("link %d->%d met=%t, want met=%t (known=%t)", link.from, link.to, link.met, met, ok)
		}
	}
}

func TestSkillGridLinksIgnorePrerequisitesOnOtherTabs(t *testing.T) {
	// Bowling Bash needs Bash, Magnum Break and others from the first tab.
	got := skillGridLinks(db.JobKnight, []skillGridEntry{linkTestEntry(3, db.SkillKNBowlingbash, 0)})
	if len(got) != 0 {
		t.Fatalf("links to skills with no cell here: %+v", got)
	}
}

func TestSkillGridLinkPathRunsAlongTheColumnBoundaryNextToTheTarget(t *testing.T) {
	grid := newSkillGridWidget(skillGridConfig{})
	grid.laidW, grid.laidH = float32(skillGridCellW), float32(skillGridCellH)
	cell := grid.cellBounds
	for _, tc := range []struct {
		name     string
		from, to int
		points   int
	}{
		{"same row to the right", 0, 3, 2},
		{"down and right", 0, 8, 4},
		{"down and left", 4, 7, 4},
		{"same column", 0, 7, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := skillGridLinkPath(cell(tc.from), cell(tc.to))
			if len(path) != tc.points {
				t.Fatalf("path has %d points, want %d: %v", len(path), tc.points, path)
			}
			fromSlot, toSlot := skillGridSlotBounds(cell(tc.from)), skillGridSlotBounds(cell(tc.to))
			if !fromSlot.Contains(geometry.Pt(path[0].X-1, path[0].Y)) && !fromSlot.Contains(geometry.Pt(path[0].X+1, path[0].Y)) {
				t.Fatalf("path starts at %v, off the required slot %v", path[0], fromSlot)
			}
			end := path[len(path)-1]
			if !toSlot.Contains(geometry.Pt(end.X-1, end.Y)) && !toSlot.Contains(geometry.Pt(end.X+1, end.Y)) {
				t.Fatalf("path ends at %v, off the dependent slot %v", end, toSlot)
			}
			for i := 1; i < len(path); i++ {
				if path[i].X != path[i-1].X && path[i].Y != path[i-1].Y {
					t.Fatalf("segment %v -> %v is diagonal", path[i-1], path[i])
				}
			}
			if len(path) == 4 && tc.name != "same column" {
				toCell := cell(tc.to)
				if lane := path[1].X; lane != toCell.Min.X && lane != toCell.Max.X {
					t.Fatalf("lane x = %v, want a boundary of the target cell %v", lane, toCell)
				}
			}
		})
	}
}

func TestSkillGridLinkCellsCoverTheRowThenTheColumn(t *testing.T) {
	grid := newSkillGridWidget(skillGridConfig{})
	got := grid.linkCells(skillGridLink{from: 1, to: 17}) // col 1 row 0 -> col 3 row 2
	want := []int{1, 2, 3, 10, 17}
	if !slices.Equal(got, want) {
		t.Fatalf("cells = %v, want %v", got, want)
	}
	got = grid.linkCells(skillGridLink{from: 17, to: 8}) // col 3 row 2 -> col 1 row 1
	want = []int{17, 16, 15, 8}
	if !slices.Equal(got, want) {
		t.Fatalf("cells = %v, want %v", got, want)
	}
}

func TestSkillGridDrawsOneArrowPerLinkAndFadesHiddenOnes(t *testing.T) {
	entries := []skillGridEntry{
		linkTestEntry(0, db.SkillKNSpearmastery, 1),
		linkTestEntry(1, db.SkillKNPierce, 3),
		linkTestEntry(2, db.SkillKNSpearstab, 0),
		linkTestEntry(8, db.SkillKNSpearboomerang, 0),
	}
	grid := newSkillGridWidget(skillGridConfig{job: db.JobKnight, entries: entries})
	ctx := widget.NewContext()
	grid.Layout(ctx, geometry.Tight(geometry.Sz(float32(skillGridViewW), float32(skillGridViewH))))
	canvas := &uitest.MockCanvas{}
	grid.Draw(ctx, canvas)
	if len(canvas.Lines) == 0 {
		t.Fatal("no prerequisite arrows drawn")
	}
	// Nothing sits between the ends of these links, so none is faded.
	for _, line := range canvas.Lines {
		if line.Color.A != rotheme.Default.Colors.InputFocus.A*skillGridLinkAlpha &&
			line.Color.A != rotheme.Default.Colors.FooterLine.A*skillGridLinkAlpha {
			t.Fatalf("arrow alpha %v, want the plain link alpha", line.Color.A)
		}
	}
	// A skill between the two ends of a link fades it.
	crossing := newSkillGridWidget(skillGridConfig{job: db.JobKnight, entries: []skillGridEntry{
		linkTestEntry(0, db.SkillKNPierce, 3), linkTestEntry(5, db.SkillKNRiding, 1), linkTestEntry(6, db.SkillKNSpearboomerang, 0),
	}})
	if !crossing.linkCrossesSkills(crossing.links[0]) {
		t.Fatal("a skill between the ends of an arrow was not noticed")
	}
	if grid.linkCrossesSkills(grid.links[0]) {
		t.Fatal("adjacent cells reported as crossing")
	}
}

func TestSkillGridHoverDrawsItsPrerequisiteArrowsBold(t *testing.T) {
	entries := []skillGridEntry{linkTestEntry(0, db.SkillKNPierce, 3), linkTestEntry(1, db.SkillKNSpearboomerang, 0), linkTestEntry(2, db.SkillKNSpearstab, 0)}
	grid := newSkillGridWidget(skillGridConfig{job: db.JobKnight, entries: entries})
	ctx := widget.NewContext()
	grid.Layout(ctx, geometry.Tight(geometry.Sz(float32(skillGridViewW), float32(skillGridViewH))))
	widths := func() []float32 {
		canvas := &uitest.MockCanvas{}
		grid.Draw(ctx, canvas)
		var out []float32
		for _, line := range canvas.Lines {
			out = append(out, line.StrokeWidth)
		}
		return out
	}
	plain := widths()
	grid.setHover(ctx, 1, skillGridPartCell, true)
	hovered := widths()
	if len(plain) == 0 || len(plain) != len(hovered) {
		t.Fatalf("line counts %d and %d", len(plain), len(hovered))
	}
	bold := 0
	for i := range plain {
		if hovered[i] > plain[i] {
			bold++
		}
	}
	// Only the arrow into the hovered skill gets heavier, not Pierce -> Spear Stab.
	if bold == 0 || bold == len(plain) {
		t.Fatalf("%d of %d arrow segments are bold, want only the hovered skill's", bold, len(plain))
	}
}

func TestSkillGridWrapNameFitsLinesAndKeepsEveryWord(t *testing.T) {
	canvas := &uitest.MockCanvas{}
	size := rotheme.Default.Typography.TextSize
	measure := func(s string) float32 { return rotheme.MeasureText(canvas, s, size, false) }
	name := "Two-Handed Sword Mastery"
	width := measure("Two-Handed") + 1
	lines := skillGridWrapName(canvas, name, width, size, 3)
	if strings.Join(lines, " ") != name {
		t.Fatalf("wrapped %q, lost text: %q", name, lines)
	}
	for _, line := range lines {
		if measure(line) > width {
			t.Fatalf("line %q is %.1f wide, limit %.1f", line, measure(line), width)
		}
	}
	short := skillGridWrapName(canvas, "Bash", width, size, 2)
	if len(short) != 1 || short[0] != "Bash" {
		t.Fatalf("short name wrapped to %q", short)
	}
}

func TestSkillGridWrapNameEndsInEllipsisWhenItDoesNotFit(t *testing.T) {
	canvas := &uitest.MockCanvas{}
	size := rotheme.Default.Typography.TextSize
	width := rotheme.MeasureText(canvas, "Two-Handed", size, false) + 1
	lines := skillGridWrapName(canvas, "Two-Handed Sword Mastery Of Doom", width, size, 2)
	if len(lines) != 2 || !strings.HasSuffix(lines[1], "...") {
		t.Fatalf("lines = %q, want 2 lines ending in an ellipsis", lines)
	}
	for _, line := range lines {
		if rotheme.MeasureText(canvas, line, size, false) > width {
			t.Fatalf("line %q is wider than %.1f", line, width)
		}
	}
	// One endless word is split instead of overflowing.
	lines = skillGridWrapName(canvas, "Supercalifragilisticexpialidocious", width, size, 3)
	if len(lines) < 2 {
		t.Fatalf("long word not split: %q", lines)
	}
}

func TestSkillGridLevelTextShowsMaximumAndQuest(t *testing.T) {
	for _, tc := range []struct {
		name  string
		entry skillGridEntry
		want  string
	}{
		{"with maximum", skillGridEntry{display: session.Skill{Level: 2}, maxLevel: 9}, "Lv 2/9"},
		{"staged level counts", skillGridEntry{display: session.Skill{Level: 5}, staged: 3, maxLevel: 9}, "Lv 5/9"},
		{"unknown maximum", skillGridEntry{display: session.Skill{Level: 2}}, "Lv 2"},
		{"quest not learned", skillGridEntry{quest: true, maxLevel: 1}, "Quest"},
		{"quest learned", skillGridEntry{quest: true, display: session.Skill{Level: 1}, maxLevel: 1}, "Lv 1/1"},
	} {
		if got := skillGridLevelText(tc.entry); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestSkillGridDrawsRankBadgeOnlyWhereAPointFitsNow(t *testing.T) {
	skill := session.Skill{ID: db.SkillSMBash, Level: 1}
	chain := session.Skill{ID: db.SkillSMMagnum}
	other := session.Skill{ID: db.SkillSMProvoke, Level: 1}
	grid := newSkillGridWidget(skillGridConfig{entries: []skillGridEntry{
		{position: 0, skill: skill, display: skill, canStage: true, rankUp: true},
		// Stageable only with its prerequisites: no badge.
		{position: 1, skill: chain, display: chain, canStage: true},
		{position: 2, skill: other, display: other},
	}})
	ctx := widget.NewContext()
	grid.Layout(ctx, geometry.Tight(geometry.Sz(float32(skillGridViewW), float32(skillGridViewH))))
	canvas := &uitest.MockCanvas{}
	grid.Draw(ctx, canvas)
	badge := func(position int) geometry.Rect {
		return skillGridRankBadgeBounds(skillGridSlotBounds(grid.cellBounds(position)), grid.cellScale())
	}
	drew := func(b geometry.Rect) bool {
		return slices.ContainsFunc(canvas.RoundRects, func(c uitest.DrawRoundRectCall) bool {
			return c.Bounds == b && c.Color == skillGridRankBadgeColor
		})
	}
	if !drew(badge(0)) {
		t.Fatalf("no + badge at %v", badge(0))
	}
	for _, position := range []int{1, 2} {
		if drew(badge(position)) {
			t.Fatalf("+ badge drawn on position %d", position)
		}
	}
	// The badge overlaps the icon's bottom-right corner.
	slot := skillGridSlotBounds(grid.cellBounds(0))
	if b := badge(0); !(b.Min.X < slot.Max.X && b.Max.X > slot.Max.X && b.Min.Y < slot.Max.Y && b.Max.Y > slot.Max.Y) {
		t.Fatalf("badge %v does not overlap the slot corner %v", b, slot.Max)
	}
}

func TestSkillGridHoverHighlightsPrerequisitesWithTheirLevel(t *testing.T) {
	bash := session.Skill{ID: db.SkillSMBash, Level: 2}
	magnum := session.Skill{ID: db.SkillSMMagnum}
	grid := newSkillGridWidget(skillGridConfig{job: db.JobSwordman, entries: []skillGridEntry{
		{position: 0, skill: bash, display: bash, name: "Bash"},
		{position: 7, skill: magnum, display: magnum, name: "Magnum Break"},
	}})
	ctx := widget.NewContext()
	grid.Layout(ctx, geometry.Tight(geometry.Sz(float32(skillGridViewW), float32(skillGridViewH))))
	grid.setHover(ctx, 7, skillGridPartCell, true)
	canvas := &uitest.MockCanvas{}
	grid.Draw(ctx, canvas)
	slot := skillGridSlotBounds(grid.cellBounds(0))
	if !slices.ContainsFunc(canvas.StrokeRoundRects, func(c uitest.StrokeRoundRectCall) bool {
		return c.Bounds == slot && c.Color == skillGridPrereqOutline
	}) {
		t.Fatal("Bash is not outlined as Magnum Break's prerequisite")
	}
	if !slices.ContainsFunc(canvas.StyledTexts, func(c uitest.DrawStyledTextCall) bool {
		return c.Text == "Needs Lv 5" && c.Style.Color == skillGridPrereqText
	}) {
		t.Fatalf("no required level on Bash; texts: %+v", canvas.StyledTexts)
	}
	if !slices.ContainsFunc(canvas.Lines, func(c uitest.DrawLineCall) bool {
		return c.Color.A > 0 && c.Color.R == skillGridPrereqLink.R && c.Color.G == skillGridPrereqLink.G
	}) {
		t.Fatal("the arrow to Magnum Break is not in the prerequisite colour")
	}
}
