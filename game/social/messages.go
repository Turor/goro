package social

import (
	"fmt"
	"image/color"
	"strings"

	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/res"
	gameui "github.com/kivutar/goro/ui"
)

func FormatConsoleMessage(manager *res.Manager, chat network.ChatMessage) string {
	if chat.Text != "" {
		return chat.Text
	}
	if chat.MessageID < 0 {
		return ""
	}
	text := ""
	if manager != nil {
		text, _ = manager.MsgString(chat.MessageID)
	}
	if text == "" {
		text = fmt.Sprintf("message #%d", chat.MessageID)
	}
	if chat.FormatArg != "" {
		text = applyFormatArg(text, chat.FormatArg)
	}
	if chat.Value != 0 {
		if strings.Contains(text, "%") {
			text = fmt.Sprintf(text, chat.Value)
		} else {
			text = fmt.Sprintf("%s %d", text, chat.Value)
		}
	}
	if chat.SkillID != 0 {
		text = fmt.Sprintf("skill %d: %s", chat.SkillID, text)
	}
	return text
}

func AddConsoleMessage(console *gameui.ChatConsole, manager *res.Manager, chat network.ChatMessage) {
	if console == nil {
		return
	}
	text := FormatConsoleMessage(manager, chat)
	if text == "" {
		return
	}
	if chat.HasColor {
		console.AddColoredMessage(ROClientColor(chat.Color), "%s", text)
		return
	}
	if chat.Text == "" || !strings.Contains(text, " : ") {
		console.AddSystemMessage("%s", text)
		return
	}
	console.AddMessage("%s", text)
}

func ROClientColor(value uint32) color.RGBA {
	return color.RGBA{
		R: uint8(value),
		G: uint8(value >> 8),
		B: uint8(value >> 16),
		A: 255,
	}
}

func AddWhisperMessage(console *gameui.ChatConsole, whisper network.WhisperMessage) {
	if console == nil {
		return
	}
	if whisper.Sender == "" || whisper.Message == "" {
		return
	}
	console.AddBlueMessage("[ From %s ] : %s", whisper.Sender, whisper.Message)
}

func AddWhisperAck(console *gameui.ChatConsole, manager *res.Manager, ack network.WhisperAck) {
	if console == nil || ack.Result == 0 {
		return
	}
	console.AddErrorMessage("%s", whisperAckMessage(manager, ack))
}

func AddWhisperIgnoreAck(console *gameui.ChatConsole, ack network.WhisperIgnoreAck) {
	if console == nil {
		return
	}
	if ack.Result != 0 {
		console.AddErrorMessage("%s", whisperIgnoreAckFailure(ack))
		return
	}
	console.AddSystemMessage("%s", whisperIgnoreAckSuccess(ack))
}

func AddWhisperIgnoreList(console *gameui.ChatConsole, manager *res.Manager, names []string) {
	if console == nil {
		return
	}
	messageID, heading := 63, "Whisper block list:"
	if len(names) == 0 {
		messageID, heading = 62, "Your whisper block list is empty."
	}
	if manager != nil {
		if text, ok := manager.MsgString(messageID); ok && text != "" {
			heading = text
		}
	}
	messageColor := color.RGBA{G: 255, B: 255, A: 255}
	console.AddColoredMessage(messageColor, "%s", heading)
	for _, name := range names {
		console.AddColoredMessage(messageColor, "%s", name)
	}
}

func whisperIgnoreAckSuccess(ack network.WhisperIgnoreAck) string {
	if ack.TargetAll {
		if ack.Allow {
			return "Whispers from everyone are allowed."
		}
		return "Whispers from everyone are blocked."
	}
	if ack.Allow {
		return "Whispers from that player are allowed."
	}
	return "Whispers from that player are blocked."
}

func whisperIgnoreAckFailure(ack network.WhisperIgnoreAck) string {
	if !ack.TargetAll && ack.Result == 2 {
		return "Whisper block list is full."
	}
	if ack.TargetAll {
		if ack.Allow {
			return "Allow all whispers failed."
		}
		return "Block all whispers failed."
	}
	if ack.Allow {
		return "Allow whisper failed."
	}
	return "Block whisper failed."
}

func applyFormatArg(template, arg string) string {
	if strings.Contains(template, "%s") {
		return strings.Replace(template, "%s", arg, 1)
	}
	return strings.TrimSpace(template + " " + arg)
}

func applyFormatArgs(template string, args ...string) string {
	text := template
	for _, arg := range args {
		if strings.Contains(text, "%s") {
			text = strings.Replace(text, "%s", arg, 1)
			continue
		}
		text = strings.TrimSpace(text + " " + arg)
	}
	return text
}

func messageOrFallback(manager *res.Manager, id int, fallback string) string {
	if manager != nil {
		if text, ok := manager.MsgString(id); ok && strings.TrimSpace(text) != "" {
			return text
		}
	}
	return fallback
}

func itemDisplayName(manager *res.Manager, itemID uint32) string {
	if manager != nil {
		if name, ok := manager.ItemDisplayName(int(itemID), true); ok && name != "" {
			return name
		}
	}
	return fmt.Sprintf("item %d", itemID)
}

// FormatPackageItemAnnounce builds the official broadcast line for 0x0BBA.
// Box obtains use msgstringtable 1628 ("%s has opened [%s] and received [%s].");
// monster/NPC obtains use 1276 ("%s has acquired %s.").
func FormatPackageItemAnnounce(manager *res.Manager, announce network.PackageItemAnnounce) string {
	item := itemDisplayName(manager, announce.ItemID)
	if announce.RefineLevel > 0 {
		item = fmt.Sprintf("+%d %s", announce.RefineLevel, item)
	}
	name := announce.Name
	if name == "" {
		name = "Someone"
	}
	switch announce.Type {
	case network.ItemObtainTypeBoxItem:
		box := itemDisplayName(manager, announce.BoxItemID)
		return applyFormatArgs(messageOrFallback(manager, 1628, "%s has opened [%s] and received [%s]."), name, box, item)
	default:
		return applyFormatArgs(messageOrFallback(manager, 1276, "%s has acquired %s."), name, item)
	}
}

func PackageItemAnnounceChat(manager *res.Manager, announce network.PackageItemAnnounce) network.ChatMessage {
	// Same default yellow as ZC_BROADCAST (0x0000FFFF in BGR / ROClientColor).
	return network.ChatMessage{
		Text:         FormatPackageItemAnnounce(manager, announce),
		Color:        0x0000FFFF,
		HasColor:     true,
		Announcement: true,
	}
}

func whisperAckMessage(manager *res.Manager, ack network.WhisperAck) string {
	message := ""
	if manager != nil {
		message, _ = manager.MsgString(int(147 + ack.Result))
	}
	if message == "" {
		message = "Whisper failed."
	}
	return message
}
