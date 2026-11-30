package res

import (
	"testing"
	"testing/fstest"
)

func TestAchievementInfoEnglishOverlay(t *testing.T) {
	files := fstest.MapFS{
		"System/achievement_list.lub": &fstest.MapFile{Data: []byte(`
achievement_tbl = {
  [1001] = { title = "Korean title", summary = "Korean summary", contents = "Korean body", major = 1, minor = 2 }
}
`)},
		"SystemEN/achievements.lub": &fstest.MapFile{Data: []byte(`
achievement_tbl = {
  [1001] = { title = "First Hunt", summary = "Kill 10 porings", contents = "Hunt porings in town.", major = 1, minor = 2 }
}
`)},
	}
	manager, err := NewManagerFS(files)
	if err != nil {
		t.Fatal(err)
	}
	info, ok := manager.AchievementInfo(1001)
	if !ok {
		t.Fatal("missing achievement 1001")
	}
	if info.Title != "First Hunt" {
		t.Fatalf("title = %q", info.Title)
	}
	if info.Summary != "Kill 10 porings" {
		t.Fatalf("summary = %q", info.Summary)
	}
	if info.Major != 1 || info.Minor != 2 {
		t.Fatalf("major/minor = %d/%d", info.Major, info.Minor)
	}
}

func TestAttendanceRewardsFromLuaCalls(t *testing.T) {
	files := fstest.MapFS{
		"System/CheckAttendance.lub": &fstest.MapFile{Data: []byte(`
InsertCheckAttendanceReward(1, 501, 5)
InsertCheckAttendanceReward(2, 502, 10)
InsertCheckAttendanceReward(20, 512, 1)
`)},
	}
	manager, err := NewManagerFS(files)
	if err != nil {
		t.Fatal(err)
	}
	rewards := manager.AttendanceRewards()
	if len(rewards) != 3 {
		t.Fatalf("rewards = %#v", rewards)
	}
	if rewards[0] != (AttendanceReward{Day: 1, ItemID: 501, Quantity: 5}) {
		t.Fatalf("day 1 = %#v", rewards[0])
	}
	if rewards[2].Day != 20 || rewards[2].ItemID != 512 {
		t.Fatalf("day 20 = %#v", rewards[2])
	}
}

func TestAttendanceRewardsFromOfficialTable(t *testing.T) {
	files := fstest.MapFS{
		"System/CheckAttendance.turoran1.lub": &fstest.MapFile{Data: []byte(`
Config = {
	EvendOnOff = 1,
	StartDate = 20261021,
	EndDate = 20991231
}
Reward = {
	{ 1, 12211, 5 },
	{ 2, 608, 3 },
	{ 20, 616, 2 }
}
function main()
	result, msg = InsertCheckAttendanceConfig(Config.EvendOnOff, Config.StartDate, Config.EndDate)
	if not result then
		return false, msg
	end
	for k, rewardtbl in pairs(Reward) do
		result, msg = InsertCheckAttendanceReward(rewardtbl[1], rewardtbl[2], rewardtbl[3])
		if not result then
			return false, msg
		end
	end
	return true, "success"
end
`)},
	}
	manager, err := NewManagerFS(files)
	if err != nil {
		t.Fatal(err)
	}
	rewards := manager.AttendanceRewards()
	if len(rewards) != 3 {
		t.Fatalf("rewards = %#v", rewards)
	}
	if rewards[0] != (AttendanceReward{Day: 1, ItemID: 12211, Quantity: 5}) {
		t.Fatalf("day 1 = %#v", rewards[0])
	}
	if rewards[2] != (AttendanceReward{Day: 20, ItemID: 616, Quantity: 2}) {
		t.Fatalf("day 20 = %#v", rewards[2])
	}
}

func TestAchievementInfoReadsClientTableShape(t *testing.T) {
	files := fstest.MapFS{
		"System/achievements.lub": &fstest.MapFile{Data: []byte(`
achievement_tbl = {
	[200000] = {
		UI_Type = 0,
		group = "GOAL_LEVEL",
		major = 1,
		minor = 0,
		title = "Acquire the first aura!",
		content = {
			summary = "Achieve Base Level 99!",
			details = "Achieve Base Level 99."
		},
		resource = { [1] = { text = "Base Level 99" }, [2] = { text = "Stranger", count = 3000 } },
		reward = { title = 1000, buff = 10, item = 12549 },
		score = 50
	},
	[120001] = {
		UI_Type = 1,
		group = "ADVENTURE",
		major = 2,
		minor = 3,
		title = "North Prontera Field Exploration(1)",
		content = { summary = "Discover hidden treasure", details = "Discover treasure" },
		resource = { [1] = { text = "Discover treasure in north Prontera field" } },
		reward = {},
		score = 10
	}
}
`)},
		"data/luafiles514/lua files/datainfo/titletable.lub": &fstest.MapFile{Data: []byte(`
title_tbl = {
	[1000] = "Junction of life",
	[1001] = "Specialist",
}
`)},
	}
	manager, err := NewManagerFS(files)
	if err != nil {
		t.Fatal(err)
	}
	info, ok := manager.AchievementInfo(200000)
	if !ok {
		t.Fatal("missing achievement 200000")
	}
	if info.Summary != "Achieve Base Level 99!" || info.Details != "Achieve Base Level 99." {
		t.Fatalf("content = %q / %q", info.Summary, info.Details)
	}
	if info.Group != "GOAL_LEVEL" || info.Major != 1 || info.Minor != 0 || info.Score != 50 {
		t.Fatalf("meta = %+v", info)
	}
	if len(info.Goals) != 2 || info.Goals[0].Text != "Base Level 99" || info.Goals[1].Count != 3000 {
		t.Fatalf("goals = %+v", info.Goals)
	}
	if info.Reward != (AchievementReward{Item: 12549, Buff: 10, Title: 1000}) {
		t.Fatalf("reward = %+v", info.Reward)
	}
	other, _ := manager.AchievementInfo(120001)
	if other.UIType != 1 || other.Minor != 3 || !other.Reward.Empty() {
		t.Fatalf("other = %+v", other)
	}
	ids := manager.AchievementIDs()
	if len(ids) != 2 || ids[0] != 120001 || ids[1] != 200000 {
		t.Fatalf("ids = %v", ids)
	}
	if name, ok := manager.TitleName(1000); !ok || name != "Junction of life" {
		t.Fatalf("title 1000 = %q %v", name, ok)
	}
	if _, ok := manager.TitleName(42); ok {
		t.Fatal("unknown title resolved")
	}
}
