package res

import "testing"

const testWorldviewList = `
World_List = {
	{ "Midgard", "worldtable_main", "worldtable_main_Dun", "worldmap.jpg" },
	{ "Far-Star", "worldtable_Doram", "worldtable_Doram_Dun", "pasta.jpg" },
}
`

const testWorldviewTable = `
worldtable_main = {
	{ 100, "niflheim.rsw", 10, 20, 40, 50, "Niflheim", "" },
	{ 1, "tha_t01.rsw", 100, 0, 200, 40, "Thanatos Tower F1", "110" },
	{ 1, "tha_t02.rsw", 100, 0, 200, 40, "Thanatos Tower F2", "110" },
	{ 1, "tha_t03.rsw", 100, 0, 200, 40, "Thanatos Tower F3", "110" },
	{ 100, "icecastle.rsw", 5, 5, 15, 15, "Town", "" },
	{ 2, "bad_rect.rsw", 10, 10, 10, 20, "Broken", "" },
}
worldtable_main_Dun = {
	{ 1, 210, 10, 230, 30, "Thanatos Tower", "110~130" },
}
worldtable_Doram = {
	{ 100, "lasagna.rsw", 1, 1, 51, 51, "Lasagna", "" },
}
worldtable_Doram_Dun = {
}
`

func TestWorldviewAtlasesFromChunks(t *testing.T) {
	atlases, err := worldviewAtlasesFromChunks([]byte(testWorldviewList), []byte(testWorldviewTable), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(atlases) != 2 {
		t.Fatalf("atlases = %d", len(atlases))
	}
	if atlases[0].ID != "worldmap.jpg" || atlases[0].Name != "Midgard" {
		t.Fatalf("midgard = %+v", atlases[0])
	}
	if atlases[1].ID != "pasta.jpg" || atlases[1].Name != "Lasagna" {
		t.Fatalf("lasagna atlas title = %+v", atlases[1])
	}
	midgard := map[string]WorldMapSection{}
	for _, section := range atlases[0].Maps {
		if _, ok := midgard[section.ID+"@"+section.Name]; ok && section.ID != "tha_t01" {
			t.Fatalf("duplicate section %s", section.ID)
		}
		midgard[section.ID] = section
	}
	nifl, ok := midgard["niflheim"]
	if !ok || nifl.Left != 10 || nifl.Top != 20 || nifl.Width != 30 || nifl.Height != 30 || nifl.Name != "Niflheim" {
		t.Fatalf("niflheim = %+v ok=%v", nifl, ok)
	}
	floors := 0
	icons := 0
	for _, section := range atlases[0].Maps {
		if section.ID == "tha_t01" {
			if section.Name == "Thanatos Tower" && section.Left == 210 {
				icons++
			} else if section.Left == 100 {
				floors++
			}
		}
		if section.ID == "tha_t02" || section.ID == "tha_t03" || section.ID == "bad_rect" {
			t.Fatalf("should have collapsed or skipped %s", section.ID)
		}
	}
	if floors != 1 || icons != 1 {
		t.Fatalf("thanatos floors=%d icons=%d maps=%v", floors, icons, midgard)
	}
	ice, ok := midgard["icecastle"]
	if !ok || ice.Name != "Ice Castle" {
		t.Fatalf("icecastle display name = %+v ok=%v", ice, ok)
	}
	if len(atlases[1].Maps) != 1 || atlases[1].Maps[0].ID != "lasagna" {
		t.Fatalf("doram maps = %+v", atlases[1].Maps)
	}
}

func TestWorldMapImageCandidatesIncludesLowercase(t *testing.T) {
	got := WorldMapImageCandidates("WorldMap_Pw-02.jpg")
	want := "data/texture/interface/worldmap_pw-02.jpg"
	found := false
	for _, name := range got {
		if name == want || name == "data/texture/유저인터페이스/worldmap_pw-02.jpg" || name == "worldmap_pw-02.jpg" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("missing lowercase image path in %v", got)
	}
}
