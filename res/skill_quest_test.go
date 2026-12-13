package res

import "testing"

func TestSkillInfoListMarksQuestSkills(t *testing.T) {
	m := loadSkillTreeFixture(t, map[string]string{
		skillTreeFixtureDir + "skillinfolist.lub": `SKILL_INFO_LIST = {
			[SKID.NV_BASIC] = { "NV_BASIC", SkillName = "Basic Skill", MaxLv = 9, Type = "Passive" },
			[SKID.SM_SWORD] = { "SM_SWORD", SkillName = "Sword Mastery", MaxLv = 10 },
			[SKID.SM_BASH] = { "SM_BASH", SkillName = "Bash", MaxLv = 1, Type = "Quest" },
			[SKID.SM_MAGNUM] = { "SM_MAGNUM", SkillName = "Magnum Break", MaxLv = 10, Type = "quest" },
		}`,
	})
	for id, want := range map[int]bool{1: false, 2: false, 5: true, 7: true, 9999: false} {
		if got := m.SkillIsQuest(id); got != want {
			t.Errorf("SkillIsQuest(%d) = %t, want %t", id, got, want)
		}
	}
	var none *Manager
	if none.SkillIsQuest(5) {
		t.Error("a nil manager reported a quest skill")
	}
}
