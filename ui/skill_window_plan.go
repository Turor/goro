package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/kivutar/goro/db"
	"github.com/kivutar/goro/glog"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/session"
	"github.com/kivutar/goro/ui/rotheme"
)

// planner describes the character's skills for staging points. It reads the
// session and the client skill tables fresh each time, so a skill list update
// or a table reload is picked up without extra bookkeeping.
func (w *SkillWindow) planner(ctx Context) skillPlanner {
	owned := make(map[uint16]int)
	known := make(map[uint16]int)
	for _, skill := range sessionSkills(ctx.Session) {
		owned[skill.ID] = skill.Level
		known[skill.ID] = skill.MaxLevel
	}
	return skillPlanner{
		job:    selectedJob(ctx.Session),
		owned:  owned,
		points: sessionSkillPoints(ctx.Session),
		maxLevel: func(id uint16) int {
			if limit := skillMaxLevel(session.Skill{ID: id, MaxLevel: known[id]}); limit > 0 {
				return limit
			}
			if ctx.Resources != nil {
				if limit, ok := ctx.Resources.SkillMaxLevel(int(id)); ok {
					return limit
				}
			}
			return 0
		},
		isQuest: func(id uint16) bool {
			return ctx.Resources != nil && ctx.Resources.SkillIsQuest(int(id))
		},
	}
}

// currentPlan is the levels the staged points would give.
func (w *SkillWindow) currentPlan(p skillPlanner) skillPlan {
	plan := make(skillPlan, len(w.pending))
	for id, count := range w.pending {
		if count > 0 {
			plan[id] = p.owned[id] + count
		}
	}
	return plan
}

// setPlan replaces the staged points with plan.
func (w *SkillWindow) setPlan(p skillPlanner, plan skillPlan) {
	w.pending = nil
	w.pendingOrder = nil
	if len(plan) == 0 {
		return
	}
	w.pending = make(map[uint16]int, len(plan))
	order, ok := p.order(plan)
	if !ok {
		return
	}
	for _, id := range order {
		if w.pending[id] == 0 {
			w.pendingOrder = append(w.pendingOrder, id)
		}
		w.pending[id]++
	}
}

// stageSkillWithPrerequisites puts one more point on a skill and, in the same
// step, on every prerequisite it is missing. It reports whether anything was
// staged; a skill that cannot be afforded or reached stages nothing.
func (w *SkillWindow) stageSkillWithPrerequisites(ctx Context, skillID uint16) bool {
	planner := w.planner(ctx)
	plan, ok := planner.stage(w.currentPlan(planner), skillID)
	if !ok {
		return false
	}
	w.setPlan(planner, plan)
	return true
}

// unstageSkill takes back one staged point. It refuses while another staged
// skill still needs that level.
func (w *SkillWindow) unstageSkill(ctx Context, skillID uint16) bool {
	planner := w.planner(ctx)
	plan, ok := planner.unstage(w.currentPlan(planner), skillID)
	if !ok {
		return false
	}
	w.setPlan(planner, plan)
	return true
}

// viewToggleIcon is the title button that swaps the list and the tree: it
// offers the tree while the list shows, and the compact list while the tree
// shows.
func (w *SkillWindow) viewToggleIcon() rotheme.IconButtonKind {
	if w.gridMode {
		return rotheme.IconButtonCollapse
	}
	return rotheme.IconButtonExpand
}

// skillPointsLabel is the footer text: the points left, and how many of the
// total the staged changes use.
func skillPointsLabel(points, staged int) string {
	if staged > 0 {
		return fmt.Sprintf("Skill Points: %d (%d staged)", maxInt(0, points-staged), staged)
	}
	return fmt.Sprintf("Skill Points: %d", points)
}

// skillRequirementLines names the skills this one needs, with the levels, and
// marks a quest skill.
func skillRequirementLines(ctx Context, skill session.Skill) []string {
	var lines []string
	if ctx.Resources != nil && ctx.Resources.SkillIsQuest(int(skill.ID)) {
		lines = append(lines, "Quest skill: learned from its quest NPC.")
	}
	requirements := db.SkillRequirementsForJob(selectedJob(ctx.Session), skill.ID)
	if len(requirements) == 0 {
		return lines
	}
	parts := make([]string, 0, len(requirements))
	for _, requirement := range requirements {
		parts = append(parts, fmt.Sprintf("%s Lv %d", skillDisplayName(ctx.Resources, session.Skill{ID: requirement.SkillID}), requirement.Level))
	}
	return append(lines, "Requires: "+strings.Join(parts, ", "))
}

// skillDoubleClickTime is how soon a second click must follow to use a skill.
const skillDoubleClickTime = 360 * time.Millisecond // theme:ok double-click window

// skillUnlearnSupported reports whether the map server announced the skill
// unlearn packets for this session.
func skillUnlearnSupported(s *session.Session) bool {
	return s != nil && s.TuroranFeatures&network.TuroranFeatureSkillUnlearn != 0
}

// confirmUnlearn asks before taking one point back out of a learned skill.
func (w *SkillWindow) confirmUnlearn(ctx Context, skill session.Skill) {
	if !skillUnlearnSupported(ctx.Session) || skill.Level <= 0 || w.pendingFor(skill.ID) > 0 {
		return
	}
	name := skillDisplayName(ctx.Resources, skill)
	message := fmt.Sprintf("Take one point out of %s (Lv %d to Lv %d) and get the skill point back?", name, skill.Level, skill.Level-1)
	w.hideTooltip()
	w.hasHover = false
	if w.grid != nil {
		w.grid.resetHover()
	}
	w.Confirm.Open(ctx, "Unlearn Skill", message, func() {
		if ctx.Network == nil {
			glog.Warnf("skill unlearn failed id=%d: not connected", skill.ID)
			return
		}
		if err := ctx.Network.SendSkillUnlearn(skill.ID); err != nil {
			glog.Warnf("skill unlearn failed id=%d: %v", skill.ID, err)
		}
	}, nil)
}

// UnlearnResultMessage is the chat line for the server's answer to an
// unlearn request.
func (w *SkillWindow) UnlearnResultMessage(ctx Context, result network.SkillUnlearnResult) string {
	name := skillDisplayName(ctx.Resources, session.Skill{ID: result.SkillID})
	switch result.Result {
	case network.SkillUnlearnOK:
		return fmt.Sprintf("%s is now Lv %d. 1 skill point refunded.", name, result.Level)
	case network.SkillUnlearnDisabled:
		return "Unlearning skills is turned off on this server."
	case network.SkillUnlearnNotLearned:
		return fmt.Sprintf("%s has no learned points to take back.", name)
	case network.SkillUnlearnNotAllowed:
		return fmt.Sprintf("%s cannot be unlearned (quest, granted, copied or Basic Skill).", name)
	case network.SkillUnlearnRequired:
		blocker := skillDisplayName(ctx.Resources, session.Skill{ID: result.Blocker})
		return fmt.Sprintf("%s cannot go lower: %s needs it at Lv %d.", name, blocker, result.Level)
	case network.SkillUnlearnBusy:
		return "You cannot unlearn skills right now."
	default:
		return fmt.Sprintf("%s could not be unlearned (code %d).", name, result.Result)
	}
}
