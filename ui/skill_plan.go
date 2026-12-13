package ui

import (
	"sort"

	"github.com/kivutar/goro/db"
)

// skillPlanner stages skill points the way the roBrowser skill tree does:
// raising a skill also raises every prerequisite it is missing, and the whole
// change is refused when it cannot be afforded or a prerequisite cannot be
// raised (a quest skill that is not learned).
//
// A plan maps a skill to the level it will have once applied. It lists only
// skills the plan raises.
type skillPlanner struct {
	job int
	// owned is the level the server reports for each learned skill.
	owned  map[uint16]int
	points int
	// maxLevel returns a skill's highest level, or 0 when it is unknown.
	maxLevel func(uint16) int
	// isQuest reports a skill that only a quest teaches.
	isQuest func(uint16) bool
	// requirements lists the prerequisites of a skill for the job.
	requirements func(job int, skill uint16) []db.SkillRequirement
}

type skillPlan map[uint16]int

func (p skillPlanner) requirementsOf(skill uint16) []db.SkillRequirement {
	if p.requirements != nil {
		return p.requirements(p.job, skill)
	}
	return db.SkillRequirementsForJob(p.job, skill)
}

func (p skillPlanner) cap(skill uint16) int {
	if p.maxLevel == nil {
		return 0
	}
	return p.maxLevel(skill)
}

func (p skillPlanner) quest(skill uint16) bool {
	return p.isQuest != nil && p.isQuest(skill)
}

// levelIn is the level skill has under plan.
func (p skillPlanner) levelIn(plan skillPlan, skill uint16) int {
	if level, ok := plan[skill]; ok && level > p.owned[skill] {
		return level
	}
	return p.owned[skill]
}

// cost is how many points plan spends.
func (p skillPlanner) cost(plan skillPlan) int {
	total := 0
	for skill, level := range plan {
		if level > p.owned[skill] {
			total += level - p.owned[skill]
		}
	}
	return total
}

// stage returns plan with one more level on skill and the levels its
// prerequisites need. The input plan is not changed. ok is false when the
// skill is at its maximum, is a quest skill, a prerequisite cannot be raised,
// or the total would exceed the points available.
func (p skillPlanner) stage(plan skillPlan, skill uint16) (skillPlan, bool) {
	next := make(skillPlan, len(plan)+1)
	for id, level := range plan {
		next[id] = level
	}
	visiting := make(map[uint16]bool)
	var raise func(id uint16, required int) bool
	raise = func(id uint16, required int) bool {
		if visiting[id] {
			return false
		}
		current := p.levelIn(next, id)
		if required > 0 && current >= required {
			// Already there, owned or staged: its own prerequisites hold.
			return true
		}
		if p.quest(id) {
			// Points never raise a quest skill: it must already be learned
			// to the level that is asked for.
			return required > 0 && current >= required
		}
		requirements := p.requirementsOf(id)
		if _, listed := p.owned[id]; !listed && len(requirements) == 0 {
			// The server never offered this skill, so it is not in the
			// character's tree.
			return false
		}
		target := current + 1
		if required > 0 {
			target = maxInt(current, required)
		}
		if limit := p.cap(id); limit > 0 && target > limit {
			return false
		}
		if target > current {
			next[id] = target
		}
		visiting[id] = true
		defer delete(visiting, id)
		for _, requirement := range requirements {
			if !raise(requirement.SkillID, requirement.Level) {
				return false
			}
		}
		return true
	}
	if !raise(skill, 0) || p.cost(next) > p.points {
		return nil, false
	}
	return next, true
}

// unstage returns plan with one level taken off skill. ok is false when the
// plan holds nothing for skill, or another staged skill still needs the level.
func (p skillPlanner) unstage(plan skillPlan, skill uint16) (skillPlan, bool) {
	level := p.levelIn(plan, skill)
	if level <= p.owned[skill] {
		return nil, false
	}
	level--
	for id, target := range plan {
		if id == skill || target <= p.owned[id] {
			continue
		}
		for _, requirement := range p.requirementsOf(id) {
			if requirement.SkillID == skill && requirement.Level > level {
				return nil, false
			}
		}
	}
	next := make(skillPlan, len(plan))
	for id, target := range plan {
		next[id] = target
	}
	if level <= p.owned[skill] {
		delete(next, skill)
	} else {
		next[skill] = level
	}
	return next, true
}

// valid reports whether every skill in plan has its prerequisites at the
// planned levels, stays within its maximum and the total fits the points.
func (p skillPlanner) valid(plan skillPlan) bool {
	if p.cost(plan) > p.points {
		return false
	}
	for id, level := range plan {
		if level < p.owned[id] || p.quest(id) && level > p.owned[id] {
			return false
		}
		if limit := p.cap(id); limit > 0 && level > limit {
			return false
		}
		for _, requirement := range p.requirementsOf(id) {
			if p.levelIn(plan, requirement.SkillID) < requirement.Level {
				return false
			}
		}
	}
	return true
}

// order lists one skill ID per upgrade packet, every prerequisite before the
// skills that need it. ok is false when the plan is not valid.
func (p skillPlanner) order(plan skillPlan) ([]uint16, bool) {
	if !p.valid(plan) {
		return nil, false
	}
	ids := make([]uint16, 0, len(plan))
	for id := range plan {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	var out []uint16
	done := make(map[uint16]bool, len(plan))
	visiting := make(map[uint16]bool)
	var visit func(id uint16) bool
	visit = func(id uint16) bool {
		if done[id] {
			return true
		}
		if visiting[id] {
			return false
		}
		visiting[id] = true
		for _, requirement := range p.requirementsOf(id) {
			if _, staged := plan[requirement.SkillID]; staged && !visit(requirement.SkillID) {
				return false
			}
		}
		delete(visiting, id)
		done[id] = true
		for level := p.owned[id]; level < plan[id]; level++ {
			out = append(out, id)
		}
		return true
	}
	for _, id := range ids {
		if !visit(id) {
			return nil, false
		}
	}
	return out, true
}
