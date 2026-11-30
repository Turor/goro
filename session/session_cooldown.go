package session

import "time"

// SkillCooldown is a skill's reuse delay (ZC_SKILL_POSTDELAY and the login
// list). End is when the skill can be used again; Total is the full delay,
// so a display can show how much is left.
type SkillCooldown struct {
	Total time.Duration
	End   time.Time
}

// SetCooldown records a reuse delay. A zero remaining delay clears it.
func (s *Skills) SetCooldown(id uint16, total, remaining time.Duration, now time.Time) {
	if id == 0 {
		return
	}
	if remaining <= 0 {
		delete(s.Cooldowns, id)
		return
	}
	if total < remaining {
		total = remaining
	}
	if s.Cooldowns == nil {
		s.Cooldowns = make(map[uint16]SkillCooldown)
	}
	s.Cooldowns[id] = SkillCooldown{Total: total, End: now.Add(remaining)}
}

// Cooldown reports the time left on a skill's reuse delay.
func (s Skills) Cooldown(id uint16, now time.Time) (remaining, total time.Duration, ok bool) {
	cd, found := s.Cooldowns[id]
	if !found || !now.Before(cd.End) {
		return 0, 0, false
	}
	return cd.End.Sub(now), cd.Total, true
}

// ActiveCooldowns reports whether any skill is still cooling down.
func (s Skills) ActiveCooldowns(now time.Time) bool {
	for _, cd := range s.Cooldowns {
		if now.Before(cd.End) {
			return true
		}
	}
	return false
}

// PruneCooldowns drops expired entries.
func (s *Skills) PruneCooldowns(now time.Time) {
	for id, cd := range s.Cooldowns {
		if !now.Before(cd.End) {
			delete(s.Cooldowns, id)
		}
	}
}

// Spirits are the local player's Soul Reaper soul energy and Kagerou/Oboro
// charm (ZC_SOULENERGY 0x0B73 and 0x08CF).
type Spirits struct {
	SoulEnergy int
	CharmType  uint16
	CharmCount int
}
