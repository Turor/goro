package session

import "fmt"

// Official siege castle names keyed by the CastleID values sent in
// ZC_GUILD_AGIT_INFO (0x0B27).
var guildCastleNames = map[uint8]string{
	1:  "Kriemhild",
	2:  "Swanhild",
	3:  "Fadhgridh",
	4:  "Skoegul",
	5:  "Gondul",
	6:  "Neuschwanstein",
	7:  "Hohenschwangau",
	8:  "Nuernberg",
	9:  "Wuerzburg",
	10: "Rothenburg",
	11: "Repherion",
	12: "Eeyolbriggar",
	13: "Yesnelph",
	14: "Bergel",
	15: "Mersetzdeitz",
	16: "Bright Arbor",
	17: "Scarlet Palace",
	18: "Holy Shadow",
	19: "Sacred Altar",
	20: "Bamboo Grove Hill",
	21: "Mardol",
	22: "Cyr",
	23: "Horn",
	24: "Gefn",
	25: "Bandis",
	26: "Himinn",
	27: "Andlangr",
	28: "Viblainn",
	29: "Hljod",
	30: "Skidbladnir",
	31: "Fire",
	32: "Earth",
	33: "Air",
	34: "Water",
	35: "Kafragarten 1",
	36: "Kafragarten 2",
	37: "Kafragarten 3",
	38: "Kafragarten 4",
	39: "Kafragarten 5",
	40: "Gloria 1",
	41: "Gloria 2",
	42: "Gloria 3",
	43: "Gloria 4",
	44: "Gloria 5",
}

func GuildCastleName(id uint8) string {
	if name, ok := guildCastleNames[id]; ok {
		return name
	}
	return fmt.Sprintf("Castle %d", id)
}

func GuildCastleLabel(castle GuildCastle) string {
	name := GuildCastleName(castle.ID)
	if !castle.HasInvestment {
		return name
	}
	return fmt.Sprintf("%s  E%d D%d", name, castle.Economy, castle.Defense)
}
