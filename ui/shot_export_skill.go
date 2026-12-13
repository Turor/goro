package ui

// ShotSetTab selects a skill tab for screenshots.
func (w *SkillWindow) ShotSetTab(tab int) {
	if tab >= 0 && tab < skillTabCount {
		w.tab = tab
	}
}
