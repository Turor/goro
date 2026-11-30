package ui

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kivutar/goro/res"
	"github.com/kivutar/goro/session"
)

// questText is the display text for one quest, merged from
// questid2display.txt and the renewal QuestInfoList when present.
type questText struct {
	res.QuestMetadata
	Rewards []string
}

func questMetadata(ctx Context, id uint32) res.QuestMetadata {
	return questDisplayText(ctx, id).QuestMetadata
}

func questDisplayText(ctx Context, id uint32) questText {
	var text questText
	text.QuestMetadata, _ = ctx.Resources.QuestMetadata(id)
	if info, ok := ctx.Resources.QuestInfo(id); ok {
		if text.Title == "" {
			text.Title = info.Title
		}
		if text.Summary == "" {
			text.Summary = info.Summary
		}
		if text.Description == "" {
			text.Description = info.Description
		}
		text.Rewards = questRewardLines(ctx, info)
	}
	text.Title = stripItemInfoColorCodes(text.Title)
	if text.Title == "" {
		text.Title = fmt.Sprintf("Quest #%d", id)
	}
	if text.Description == "" {
		text.Description = "No description available."
	}
	if text.Icon == "" {
		text.Icon = "SG_FEEL"
	}
	if text.Image == "" {
		text.Image = "QUE_NOIMAGE"
	}
	return text
}

func questRewardLines(ctx Context, info res.QuestInfo) []string {
	var lines []string
	if info.RewardEXP != "" {
		lines = append(lines, "Base EXP: "+info.RewardEXP)
	}
	if info.RewardJobEXP != "" {
		lines = append(lines, "Job EXP: "+info.RewardJobEXP)
	}
	for _, item := range info.RewardItems {
		name, ok := ctx.Resources.ItemDisplayName(item.ItemID, true)
		if !ok || name == "" {
			name = fmt.Sprintf("Item #%d", item.ItemID)
		}
		if item.Count > 1 {
			name = fmt.Sprintf("%s x %d", name, item.Count)
		}
		lines = append(lines, name)
	}
	return lines
}

// questBrief is the tracker summary: the first one or two sentences of the
// description, without color codes, cut at maxRunes.
func questBrief(meta res.QuestMetadata, maxRunes int) string {
	text := strings.Join(strings.Fields(stripItemInfoColorCodes(meta.Description)), " ")
	if text == "" || text == "No description available." {
		text = strings.Join(strings.Fields(stripItemInfoColorCodes(meta.Summary)), " ")
	}
	sentences := 0
	for i, r := range text {
		if r != '.' && r != '!' && r != '?' {
			continue
		}
		next := i + utf8.RuneLen(r)
		if next < len(text) && text[next] != ' ' {
			continue
		}
		if r == '.' && questAbbreviationEnd(text[:i]) {
			continue // "St. Capitolina", "Lv. 10" and "..." do not end a sentence.
		}
		sentences++
		if sentences == 2 { // theme:ok sentence count, not a size
			text = text[:next]
			break
		}
	}
	if maxRunes > 0 && utf8.RuneCountInString(text) > maxRunes {
		runes := []rune(text)
		cut := strings.TrimRight(string(runes[:maxRunes-1]), " ,;:")
		if space := strings.LastIndexByte(cut, ' '); space > len(cut)/2 { // theme:ok keep at least half the text when backing up to a word
			cut = cut[:space]
		}
		text = cut + "…"
	}
	return text
}

// questAbbreviationEnd reports whether a period after head belongs to an
// ellipsis or a short capitalised abbreviation rather than ending a sentence.
func questAbbreviationEnd(head string) bool {
	if strings.HasSuffix(head, ".") {
		return true
	}
	word := head[strings.LastIndexByte(head, ' ')+1:]
	if len(word) < len("St") || len(word) > len("Mrs") || word[0] < 'A' || word[0] > 'Z' {
		return false
	}
	// "St", "Lv", "Mrs" are abbreviations; "NPC" or "Al" style names are not
	// told apart perfectly, so only mixed-case short words count.
	return strings.ToLower(word[1:]) == word[1:]
}

func questObjectiveName(objective session.QuestObjective) string {
	name := strings.TrimSpace(objective.Name)
	switch objective.MonsterID {
	case session.QuestMapWideMonsterID:
		if name == "" {
			name = "Monsters on this map"
		} else {
			name = "Monsters in " + name
		}
	case session.QuestMobTypeMonsterID:
		if name == "" {
			name = "Monsters"
		}
	}
	if name == "" {
		name = fmt.Sprintf("Monster #%d", objective.MonsterID)
	}
	if objective.LevelMin > 0 && objective.LevelMax > 0 {
		name = fmt.Sprintf("%s (Lv. %d-%d)", name, objective.LevelMin, objective.LevelMax)
	} else if objective.LevelMin > 0 {
		name = fmt.Sprintf("%s (Lv. %d+)", name, objective.LevelMin)
	}
	return name
}

func questObjectiveText(objective session.QuestObjective) string {
	name := questObjectiveName(objective)
	if objective.Required == 0 {
		return fmt.Sprintf("%s: %d", name, objective.Current)
	}
	return fmt.Sprintf("%s: %d / %d", name, objective.Current, objective.Required)
}

func questTimeRemaining(deadline uint32, now time.Time) string {
	seconds := int64(deadline) - now.Unix()
	if seconds <= 0 {
		return "Time limit expired"
	}
	return fmt.Sprintf("Time left: %02d:%02d:%02d", seconds/3600, seconds/60%60, seconds%60)
}
