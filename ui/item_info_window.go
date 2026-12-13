package ui

import (
	"fmt"
	"image"
	"image/color"
	"strings"

	"github.com/gogpu/ui/core/scrollview"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/db"
	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/res"
	"github.com/kivutar/goro/session"
	"github.com/kivutar/goro/ui/rotheme"
)

type ItemInfoWindow struct {
	Window
	item            session.InventoryItem
	title           string
	lines           []itemInfoTextLine
	illustration    image.Image
	bookAvailable   bool
	readBookRequest ItemInfoReadBookRequest
	cardArtRequest  ItemInfoCardIllustrationRequest
	cardInfoRequest itemInfoCardRequest
	tooltip         tooltipState
	slotIcons       map[string]image.Image
	slotIconMiss    map[string]struct{}
	// skill marks a skill description: the illustration is the skill icon
	// and there is no item artwork to load.
	skill bool
	// examineSkill is the skill this window examines (right click in the skill
	// window), or 0 for every other description.
	examineSkill uint16
	// placeAt, when set, chooses the position from the window size instead
	// of opening beside the pointer; the hover description uses it.
	placeAt func(width, height int) (int, int)
}

type ItemInfoReadBookRequest struct {
	ItemID uint32
	Title  string
}

type ItemInfoCardIllustrationRequest struct {
	ItemID uint32
	Title  string
}

type itemInfoCardRequest struct {
	ItemID uint32
	X, Y   int
}

// showsIllustration reports whether the window has the picture column. The
// skill info window opened by right-clicking a skill in the skill window has
// none, so its text uses the whole width.
func (w *ItemInfoWindow) showsIllustration() bool { return w.examineSkill == 0 }

// windowWidth is the width this window opens at.
func (w *ItemInfoWindow) windowWidth() int {
	if w.showsIllustration() {
		return itemInfoWindowWidth
	}
	return itemInfoExamineWidth
}

// descriptionWidth is the width of the text column.
func (w *ItemInfoWindow) descriptionWidth() int {
	if w.showsIllustration() {
		return itemInfoDescriptionW
	}
	return itemInfoExamineWidth - itemInfoWindowPad*2
}

func (w *ItemInfoWindow) openItem(ctx Context, item session.InventoryItem, mouseX, mouseY int) {
	if item.ItemID == 0 {
		return
	}
	w.EnsureWindow(w.windowWidth(), itemInfoWindowMaxHeight)
	w.item = item
	w.examineSkill = 0
	w.title = ItemDisplayName(ctx.Resources, item)
	w.lines = itemInfoDescriptionLines(ctx, item)
	w.illustration = nil
	w.bookAvailable = itemInfoShowsReadBook(ctx, item)
	w.readBookRequest = ItemInfoReadBookRequest{}
	w.cardArtRequest = ItemInfoCardIllustrationRequest{}
	w.cardInfoRequest = itemInfoCardRequest{}
	w.tooltip.Hide()

	height := w.windowHeight(ctx)
	w.SetSize(itemInfoWindowWidth, height)
	screenW, screenH := ctx.ScreenSize()
	x := clampWindowInt(mouseX+itemInfoOpenOffsetX, windowScreenMargin, maxInt(windowScreenMargin, screenW-itemInfoWindowWidth-windowScreenMargin))
	y := clampWindowInt(mouseY-itemInfoOpenOffsetY, windowScreenMargin, maxInt(windowScreenMargin, screenH-height-windowScreenMargin))
	if w.placeAt != nil {
		x, y = w.placeAt(w.width, w.height)
	}
	if w.IsOpen() && w.positionedOverlay() != nil {
		// Reused window (the hover description): move, then swap content.
		w.setPosition(ctx, x, y)
	}
	w.OpenAt(x, y, w.widgetTree(ctx))
	w.bindLayoutReload(ctx)
	w.Publish(ctx)
	w.ShowOverlay(ctx)
}

func (w *ItemInfoWindow) openSkill(ctx Context, skill session.Skill, icon image.Image, mouseX, mouseY int) {
	w.openSkillWithHeader(ctx, skill, icon, mouseX, mouseY, nil)
}

// openSkillExamine opens the skill info window of the skill window: the level,
// cost and prerequisites above the client's own description text.
func (w *ItemInfoWindow) openSkillExamine(ctx Context, skill session.Skill, icon image.Image, mouseX, mouseY int) {
	w.examineSkill = skill.ID
	w.openSkillWithHeader(ctx, skill, icon, mouseX, mouseY, skillExamineHeader(ctx, skill))
	w.examineSkill = skill.ID
}

func (w *ItemInfoWindow) openSkillWithHeader(ctx Context, skill session.Skill, icon image.Image, mouseX, mouseY int, header []itemInfoTextLine) {
	w.EnsureWindow(w.windowWidth(), itemInfoWindowMaxHeight)
	w.item = session.InventoryItem{}
	w.skill = true
	w.title = skillDisplayName(ctx.Resources, skill)
	w.lines = append([]itemInfoTextLine(nil), header...)
	if ctx.Resources != nil {
		if raw, ok := ctx.Resources.SkillDescription(int(skill.ID)); ok {
			if len(header) > 0 {
				w.lines = append(w.lines, itemInfoTextLine{})
			}
			for _, line := range raw {
				w.lines = append(w.lines, parseItemInfoTextLine(line))
			}
		}
	}
	w.illustration = icon
	w.bookAvailable = false
	w.tooltip.Hide()
	height := w.windowHeight(ctx)
	w.SetSize(w.windowWidth(), height)
	screenW, screenH := ctx.ScreenSize()
	x := clampWindowInt(mouseX+itemInfoOpenOffsetX, windowScreenMargin, maxInt(windowScreenMargin, screenW-w.windowWidth()-windowScreenMargin))
	y := clampWindowInt(mouseY-itemInfoOpenOffsetY, windowScreenMargin, maxInt(windowScreenMargin, screenH-height-windowScreenMargin))
	w.OpenAt(x, y, w.widgetTree(ctx))
	w.bindLayoutReload(ctx)
	w.Publish(ctx)
	w.ShowOverlay(ctx)
}

// skillExamineHeader lists what the skill window knows about a skill: its
// level and maximum, SP cost and range when the server sent them, and its
// prerequisites. A prerequisite the character has not reached is drawn in the
// skill grid's prerequisite colour.
func skillExamineHeader(ctx Context, skill session.Skill) []itemInfoTextLine {
	plain := func(text string) itemInfoTextLine {
		return itemInfoTextLine{Runs: []itemInfoTextRun{{Text: text}}}
	}
	var lines []itemInfoTextLine
	maxLevel := skillMaxLevel(skill)
	switch {
	case skill.Level > 0 && maxLevel > 0:
		lines = append(lines, plain(fmt.Sprintf("Level: %d / %d", skill.Level, maxLevel)))
	case skill.Level > 0:
		lines = append(lines, plain(fmt.Sprintf("Level: %d", skill.Level)))
	case maxLevel > 0:
		lines = append(lines, plain(fmt.Sprintf("Not learned (max Lv %d)", maxLevel)))
	default:
		lines = append(lines, plain("Not learned"))
	}
	if skill.SPCost > 0 {
		lines = append(lines, plain(fmt.Sprintf("SP Cost: %d", skill.SPCost)))
	}
	if skill.Range > 0 {
		lines = append(lines, plain(fmt.Sprintf("Range: %d", skill.Range)))
	}
	if ctx.Resources != nil && ctx.Resources.SkillIsQuest(int(skill.ID)) {
		lines = append(lines, plain("Quest skill: learned from its quest NPC."))
	}
	for _, requirement := range db.SkillRequirementsForJob(selectedJob(ctx.Session), skill.ID) {
		name := skillDisplayName(ctx.Resources, session.Skill{ID: requirement.SkillID})
		line := plain(fmt.Sprintf("Requires: %s Lv %d", name, requirement.Level))
		if skillLevelOf(ctx.Session, requirement.SkillID) < requirement.Level {
			line.Runs[0].Color = widgetColorRGBA(skillGridPrereqText)
		}
		lines = append(lines, line)
	}
	return lines
}

// skillLevelOf is the learned level of a skill in the session, 0 when unknown.
func skillLevelOf(s *session.Session, id uint16) int {
	if s == nil {
		return 0
	}
	for _, skill := range s.Skills.List {
		if skill.ID == id {
			return skill.Level
		}
	}
	return 0
}

func (w *ItemInfoWindow) Update(ctx Context, assets AssetProvider) bool {
	w.EnsureWindow(w.windowWidth(), itemInfoWindowMaxHeight)
	if !w.IsOpen() {
		w.tooltip.Hide()
		return false
	}
	w.SetSize(w.windowWidth(), w.windowHeight(ctx))
	// A card shows its own illustration here. The picture is nil while a
	// remote read is pending, so try again on a later update and rebuild only
	// once it arrives.
	if w.illustration == nil && assets != nil && !w.skill {
		if img := assets.ItemInfoIllustrationImage(ctx.Resources, w.item, itemInfoIllustrationWidth, itemInfoIllustrationH); img != nil {
			w.illustration = img
			w.SetContent(w.widgetTree(ctx))
		}
	}
	consumed := w.Window.Update(ctx)
	if !w.IsOpen() {
		w.tooltip.Hide()
		w.Publish(ctx)
		return consumed
	}
	w.Publish(ctx)
	return consumed
}

func (w *ItemInfoWindow) Rebind(ctx Context, assets AssetProvider) {
	w.EnsureWindow(w.windowWidth(), itemInfoWindowMaxHeight)
	if !w.IsOpen() {
		return
	}
	w.bookAvailable = itemInfoShowsReadBook(ctx, w.item)
	w.SetSize(w.windowWidth(), w.windowHeight(ctx))
	if assets != nil && !w.skill {
		w.illustration = assets.ItemInfoIllustrationImage(ctx.Resources, w.item, itemInfoIllustrationWidth, itemInfoIllustrationH)
	}
	w.SetContent(w.widgetTree(ctx))
	w.bindLayoutReload(ctx)
	w.Publish(ctx)
}

func (w *ItemInfoWindow) bindLayoutReload(ctx Context) {
	w.OnLayoutReload(func() {
		if !w.IsOpen() {
			return
		}
		w.SetSize(w.windowWidth(), w.windowHeight(ctx))
		w.SetContent(w.widgetTree(ctx))
	})
}

func (w *ItemInfoWindow) widgetTree(ctx Context) widget.Widget {
	options := []WindowOption{
		Title(w.title),
		CloseButton(true),
		OnClose(func() {
			w.tooltip.Hide()
			w.Window.Close()
			w.Publish(ctx)
		}),
		Size(float32(w.windowWidth()), float32(w.windowHeight(ctx))),
		Content(
			primitives.HBox(
				w.contentPanels(ctx)...,
			).
				Padding(float32(itemInfoWindowPad)).
				Gap(float32(itemInfoPanelGap)),
		),
	}
	if w.footerHeight(ctx) > 0 {
		options = append(options,
			Footer(w.footerWidgets(ctx)...),
		)
	}
	return Win(options...)
}

// contentPanels is the picture column (when there is one) and the text column.
func (w *ItemInfoWindow) contentPanels(ctx Context) []widget.Widget {
	if !w.showsIllustration() {
		return []widget.Widget{w.infoPanel(ctx)}
	}
	return []widget.Widget{w.illustrationPanel(), w.infoPanel(ctx)}
}

func (w *ItemInfoWindow) illustrationPanel() widget.Widget {
	return primitives.Box(
		newStaticImageWidget(w.illustration, itemInfoIllustrationWidth, itemInfoIllustrationH),
	).
		Height(float32(itemInfoIllustrationH)).
		Width(float32(itemInfoIllustrationWidth)).
		Background(rotheme.Default.Colors.PanelBody).
		BorderStyle(1, rotheme.Default.Colors.WindowBorder)
}

func (w *ItemInfoWindow) infoPanel(ctx Context) widget.Widget {
	children := []widget.Widget{
		w.descriptionPanel(ctx),
	}
	return primitives.Box(children...).
		Width(float32(w.descriptionWidth())).
		Gap(float32(itemInfoInfoGap))
}

func (w *ItemInfoWindow) descriptionPanel(ctx Context) widget.Widget {
	lines := w.wrappedLines(itemInfoDescriptionRunes(w.descriptionWidth()))
	if len(lines) == 0 {
		lines = []itemInfoTextLine{parseItemInfoTextLine("No description available.")}
	}
	textLines := make([]widget.Widget, 0, len(lines))
	for _, line := range lines {
		textLines = append(textLines, itemInfoTextLineWidget(line))
	}
	return primitives.Box(
		scrollview.New(
			primitives.Box(
				primitives.Box(textLines...).
					Gap(0),
			).
				PaddingRight(float32(ROScrollbarGutter)),
			scrollview.DirectionOpt(scrollview.Vertical),
			scrollview.ScrollbarOpt(scrollview.ScrollbarAuto),
			scrollview.ScrollStep(float32(itemInfoLineH)),
		),
	).
		Height(float32(w.descriptionHeight(ctx)))
}

func itemInfoTextLineWidget(line itemInfoTextLine) widget.Widget {
	if len(line.Runs) == 0 {
		return rotheme.Text(" ").
			Color(itemInfoWidgetColor(color.RGBA{})).
			LineHeight(float32(itemInfoLineH) / rotheme.Default.Typography.TextSize)
	}
	runs := make([]widget.Widget, 0, len(line.Runs))
	for _, run := range line.Runs {
		if run.Text == "" {
			continue
		}
		runs = append(runs,
			rotheme.Text(run.Text).
				Color(itemInfoWidgetColor(run.Color)).
				LineHeight(float32(itemInfoLineH)/rotheme.Default.Typography.TextSize),
		)
	}
	if len(runs) == 0 {
		return rotheme.Text(" ").
			Color(itemInfoWidgetColor(color.RGBA{})).
			LineHeight(float32(itemInfoLineH) / rotheme.Default.Typography.TextSize)
	}
	return primitives.HBox(runs...).
		CrossAlign(primitives.CrossAxisStart).
		Height(float32(itemInfoLineH))
}

func (w *ItemInfoWindow) cardSlotsFooter(ctx Context) []widget.Widget {
	slots := make([]widget.Widget, 0, 4)
	slotCount, _ := ctx.Resources.ItemSlotCount(int(w.item.ItemID))
	for i := 0; i < 4; i++ {
		cardID := w.cardSlotCardID(i)
		slots = append(slots,
			newItemInfoCardSlotWidget(
				w.cardSlotIcon(ctx, i, slotCount),
				itemInfoSlotIcon,
				itemInfoSlotIcon,
				uint32(cardID),
				func(cardID uint32) { w.showCardTooltip(ctx, cardID) },
				func() { w.tooltip.Hide() },
				func(cardID uint32, x, y int) { w.openCard(ctx, cardID, x, y) },
			),
		)
	}
	return slots
}

func (w *ItemInfoWindow) footerWidgets(ctx Context) []widget.Widget {
	children := make([]widget.Widget, 0, 6)
	if itemInfoShowsCardIllustration(ctx, w.item) {
		children = append(children, rotheme.Button("View", w.requestCardIllustration))
	}
	if w.bookAvailable {
		children = append(children, rotheme.Button("Read", func() {
			w.readBookRequest = ItemInfoReadBookRequest{ItemID: w.item.ItemID, Title: w.title}
		}))
	}
	if itemInfoShowsCardSlots(ctx, w.item) {
		children = append(children, w.cardSlotsFooter(ctx)...)
	}
	return children
}

func (w *ItemInfoWindow) requestCardIllustration() {
	w.cardArtRequest = ItemInfoCardIllustrationRequest{ItemID: w.item.ItemID, Title: w.title}
}

func (w *ItemInfoWindow) PopReadBookRequest() ItemInfoReadBookRequest {
	request := w.readBookRequest
	w.readBookRequest = ItemInfoReadBookRequest{}
	return request
}

func (w *ItemInfoWindow) PopCardIllustrationRequest() ItemInfoCardIllustrationRequest {
	request := w.cardArtRequest
	w.cardArtRequest = ItemInfoCardIllustrationRequest{}
	return request
}

func (w *ItemInfoWindow) DrawTooltip(ctx Context, screen *render.Frame) {
	w.tooltip.Draw(ctx, screen)
}

func (w *ItemInfoWindow) showCardTooltip(ctx Context, cardID uint32) {
	if cardID == 0 || ctx.Input == nil {
		w.tooltip.Hide()
		return
	}
	card := session.InventoryItem{ItemID: cardID, Type: db.ItemTypeCard, Identified: true}
	w.tooltip.Show(ctx, inventoryItemDisplayName(ctx.Resources, card), ctx.Input.MouseX, ctx.Input.MouseY+itemInfoTooltipBelow, ctx.Input.MouseY-itemInfoTooltipAbove)
}

func (w *ItemInfoWindow) openCard(ctx Context, cardID uint32, mouseX, mouseY int) {
	if cardID == 0 {
		return
	}
	w.cardInfoRequest = itemInfoCardRequest{ItemID: cardID, X: mouseX, Y: mouseY}
}

func (w *ItemInfoWindow) cardSlotCardID(index int) uint32 {
	if index < 0 || index >= len(w.item.Cards) {
		return 0
	}
	cardID := w.item.Cards[index]
	if cardID == 0x00ff || cardID == 0x00fe || cardID == 0xff00 {
		return 0
	}
	return uint32(cardID)
}

func (w *ItemInfoWindow) cardSlotIcon(ctx Context, index, slotCount int) image.Image {
	if cardID := w.cardSlotCardID(index); cardID != 0 {
		return w.loadItemIcon(ctx.Resources, uint32(cardID))
	}
	if index < slotCount {
		return w.loadInterfaceIcon(ctx.Resources, "empty_card_slot")
	}
	return w.loadInterfaceIcon(ctx.Resources, "basic_interface\\coparison_disable_card_slot", "basic_interface\\comparison_disable_card_slot", "coparison_disable_card_slot", "comparison_disable_card_slot")
}

func (w *ItemInfoWindow) loadInterfaceIcon(manager *res.Manager, resources ...string) image.Image {
	var candidates []string
	for _, resource := range resources {
		candidates = append(candidates, res.InterfaceTextureCandidates(resource)...)
	}
	return w.loadSlotIcon(manager, "interface:"+strings.Join(resources, "|"), candidates)
}

func (w *ItemInfoWindow) loadItemIcon(manager *res.Manager, itemID uint32) image.Image {
	if manager == nil || itemID == 0 {
		return nil
	}
	resourceName, ok := manager.ItemResourceName(int(itemID), true)
	if !ok {
		return nil
	}
	return ApplyIconUpscaling(manager, w.loadSlotIcon(manager, "item:"+resourceName, res.ItemIconTextureCandidates(resourceName)))
}

func (w *ItemInfoWindow) loadSlotIcon(manager *res.Manager, key string, candidates []string) image.Image {
	if manager == nil || key == "" {
		return nil
	}
	if w.slotIcons == nil {
		w.slotIcons = make(map[string]image.Image)
	}
	if w.slotIconMiss == nil {
		w.slotIconMiss = make(map[string]struct{})
	}
	if img := w.slotIcons[key]; img != nil {
		return img
	}
	if _, ok := w.slotIconMiss[key]; ok {
		return nil
	}
	img, _, err := res.LoadImageExact(manager, candidates)
	if err != nil {
		w.slotIconMiss[key] = struct{}{}
		return nil
	}
	w.slotIcons[key] = img
	return img
}

func (w *ItemInfoWindow) windowHeight(ctx Context) int {
	return ROWindowTitleHeight + itemInfoWindowPad*2 + w.bodyHeight(ctx) + w.footerHeight(ctx)
}

func (w *ItemInfoWindow) bodyHeight(ctx Context) int {
	lineCount := len(w.wrappedLines(itemInfoDescriptionRunes(w.descriptionWidth())))
	if lineCount == 0 {
		lineCount = 1
	}
	descriptionH := lineCount * itemInfoLineH
	maxDescriptionH := itemInfoDescriptionMaxH - w.footerHeight(ctx)
	descriptionH = clampWindowInt(descriptionH, itemInfoLineH, maxDescriptionH)
	if !w.showsIllustration() {
		return descriptionH
	}
	return maxInt(itemInfoIllustrationH, descriptionH)
}

func (w *ItemInfoWindow) footerHeight(ctx Context) int {
	if w.bookAvailable || itemInfoShowsCardIllustration(ctx, w.item) || itemInfoShowsCardSlots(ctx, w.item) {
		return ROWindowFooterHeight
	}
	return 0
}

func itemInfoShowsCardIllustration(ctx Context, item session.InventoryItem) bool {
	if ctx.Resources == nil || item.ItemID == 0 || item.Type != db.ItemTypeCard {
		return false
	}
	_, ok := ctx.Resources.ItemCardIllustrationName(int(item.ItemID))
	return ok
}

func itemInfoShowsReadBook(ctx Context, item session.InventoryItem) bool {
	return ctx.Resources != nil && ctx.Resources.HasBook(item.ItemID)
}

func (w *ItemInfoWindow) descriptionHeight(ctx Context) int {
	return w.bodyHeight(ctx)
}

func (w *ItemInfoWindow) wrappedLines(maxRunes int) []itemInfoTextLine {
	return wrapItemInfoTextLines(w.lines, maxRunes)
}

func itemInfoDescriptionRunes(width int) int {
	runes := (width - itemInfoDescInset) / itemInfoRuneW
	if runes < 10 {
		return 10
	}
	return runes
}

func itemInfoShowsCardSlots(ctx Context, item session.InventoryItem) bool {
	if ctx.Resources == nil || !item.Identified || !inventoryItemCanShowCards(item) {
		return false
	}
	if item.Type == db.ItemTypeArmor && item.Location == 0 {
		return false
	}
	if !inventoryItemCanShowSlots(item) {
		return false
	}
	if slotCount, ok := ctx.Resources.ItemSlotCount(int(item.ItemID)); ok && slotCount > 0 {
		return true
	}
	for _, cardID := range item.Cards {
		if cardID != 0 {
			return true
		}
	}
	return false
}

func itemInfoDescriptionLines(ctx Context, item session.InventoryItem) []itemInfoTextLine {
	optionLines := itemRandomOptionLines(ctx.Resources, item)
	if ctx.Resources == nil {
		return optionLines
	}
	lines, ok := ctx.Resources.ItemDescription(int(item.ItemID), item.Identified)
	if !ok {
		return optionLines
	}
	out := make([]itemInfoTextLine, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(strings.ReplaceAll(line, "_", " "))
		if line == "" {
			out = append(out, itemInfoTextLine{})
			continue
		}
		out = append(out, parseItemInfoTextLine(line))
	}
	if len(optionLines) == 0 {
		return out
	}
	return append(optionLines, out...)
}

type itemInfoTextLine struct {
	Runs []itemInfoTextRun
}

type itemInfoTextRun struct {
	Text  string
	Color color.RGBA
}

func parseItemInfoTextLine(text string) itemInfoTextLine {
	runes := []rune(text)
	line := itemInfoTextLine{}
	currentColor := color.RGBA{} // A==0 means the theme body text token
	current := make([]rune, 0, len(runes))
	flush := func() {
		if len(current) == 0 {
			return
		}
		line.Runs = append(line.Runs, itemInfoTextRun{Text: string(current), Color: currentColor})
		current = current[:0]
	}
	for i := 0; i < len(runes); i++ {
		if runes[i] == '^' && i+6 < len(runes) { // theme:ok ^RRGGBB color code length
			if parsed, ok := rotheme.ParseColorCode(string(runes[i : i+7])); ok { // theme:ok ^RRGGBB color code length
				flush()
				currentColor = parsed
				i += 6
				continue
			}
		}
		current = append(current, runes[i])
	}
	flush()
	return line
}

func wrapItemInfoTextLines(lines []itemInfoTextLine, maxRunes int) []itemInfoTextLine {
	var out []itemInfoTextLine
	for _, line := range lines {
		if strings.TrimSpace(itemInfoLinePlainText(line)) == "" {
			out = append(out, itemInfoTextLine{})
			continue
		}
		out = append(out, wrapItemInfoTextLine(line, maxRunes)...)
	}
	return out
}

func wrapItemInfoTextLine(line itemInfoTextLine, maxRunes int) []itemInfoTextLine {
	words := itemInfoLineWords(line)
	if len(words) == 0 {
		return []itemInfoTextLine{{}}
	}
	if maxRunes <= 0 {
		return []itemInfoTextLine{line}
	}
	var out []itemInfoTextLine
	current := itemInfoTextLine{}
	currentLen := 0
	for _, word := range words {
		wordLen := runeLen(word.Text)
		if wordLen > maxRunes {
			if currentLen > 0 {
				out = append(out, current)
				current = itemInfoTextLine{}
				currentLen = 0
			}
			chunks := splitItemInfoTextRun(word, maxRunes)
			out = append(out, chunks[:len(chunks)-1]...)
			current = chunks[len(chunks)-1]
			currentLen = runeLen(itemInfoLinePlainText(current))
			continue
		}
		if currentLen == 0 {
			current.Runs = append(current.Runs, word)
			currentLen = wordLen
			continue
		}
		if currentLen+1+wordLen <= maxRunes {
			appendItemInfoWord(&current, itemInfoTextRun{Text: " ", Color: word.Color})
			appendItemInfoWord(&current, word)
			currentLen += 1 + wordLen
			continue
		}
		out = append(out, current)
		current = itemInfoTextLine{Runs: []itemInfoTextRun{word}}
		currentLen = wordLen
	}
	if currentLen > 0 {
		out = append(out, current)
	}
	return out
}

func splitItemInfoTextRun(run itemInfoTextRun, maxRunes int) []itemInfoTextLine {
	runes := []rune(run.Text)
	if maxRunes <= 0 || len(runes) <= maxRunes {
		return []itemInfoTextLine{{Runs: []itemInfoTextRun{run}}}
	}
	lines := make([]itemInfoTextLine, 0, (len(runes)+maxRunes-1)/maxRunes)
	for len(runes) > 0 {
		count := minInt(maxRunes, len(runes))
		lines = append(lines, itemInfoTextLine{Runs: []itemInfoTextRun{{Text: string(runes[:count]), Color: run.Color}}})
		runes = runes[count:]
	}
	return lines
}

func itemInfoLineWords(line itemInfoTextLine) []itemInfoTextRun {
	var words []itemInfoTextRun
	for _, run := range line.Runs {
		for _, word := range strings.Fields(run.Text) {
			words = append(words, itemInfoTextRun{Text: word, Color: run.Color})
		}
	}
	return words
}

func appendItemInfoWord(line *itemInfoTextLine, run itemInfoTextRun) {
	last := len(line.Runs) - 1
	if last >= 0 && line.Runs[last].Color == run.Color {
		line.Runs[last].Text += run.Text
		return
	}
	line.Runs = append(line.Runs, run)
}

func itemInfoLinePlainText(line itemInfoTextLine) string {
	var b strings.Builder
	for _, run := range line.Runs {
		b.WriteString(run.Text)
	}
	return b.String()
}

func stripItemInfoColorCodes(text string) string {
	return rotheme.StripColorCodes(text)
}

func wrapItemInfoLines(lines []string, maxRunes int) []string {
	var out []string
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			out = append(out, "")
			continue
		}
		out = append(out, wrapItemInfoLine(line, maxRunes)...)
	}
	return out
}

func wrapItemInfoLine(line string, maxRunes int) []string {
	words := strings.Fields(line)
	if len(words) == 0 {
		return []string{""}
	}
	var out []string
	current := ""
	for _, word := range words {
		if current == "" {
			current = word
			continue
		}
		if runeLen(stripItemInfoColorCodes(current))+1+runeLen(stripItemInfoColorCodes(word)) <= maxRunes {
			current += " " + word
			continue
		}
		out = append(out, current)
		current = word
	}
	if current != "" {
		out = append(out, current)
	}
	return out
}

func runeLen(text string) int {
	return len([]rune(text))
}

func itemInfoWidgetColor(c color.RGBA) widget.Color {
	if c.A == 0 || (c.R == 0 && c.G == 0 && c.B == 0) {
		c = rotheme.DescriptionText()
	} else {
		c = rotheme.DescriptionContrastColor(c)
	}
	return widget.Color{
		R: float32(c.R) / 255,
		G: float32(c.G) / 255,
		B: float32(c.B) / 255,
		A: float32(c.A) / 255,
	}
}

type itemInfoCardSlotWidget struct {
	widget.WidgetBase
	image   image.Image
	width   int
	height  int
	cardID  uint32
	onHover func(uint32)
	onLeave func()
	onOpen  func(uint32, int, int)
}

func newItemInfoCardSlotWidget(img image.Image, width, height int, cardID uint32, onHover func(uint32), onLeave func(), onOpen func(uint32, int, int)) *itemInfoCardSlotWidget {
	w := &itemInfoCardSlotWidget{
		image:   img,
		width:   width,
		height:  height,
		cardID:  cardID,
		onHover: onHover,
		onLeave: onLeave,
		onOpen:  onOpen,
	}
	w.SetVisible(true)
	w.SetEnabled(true)
	return w
}

func (w *itemInfoCardSlotWidget) Layout(ctx widget.Context, constraints geometry.Constraints) geometry.Size {
	size := constraints.Constrain(geometry.Sz(float32(w.width)*rotheme.ContentScale(), float32(w.height)*rotheme.ContentScale()))
	w.SetBounds(geometry.FromPointSize(w.Position(), size))
	return size
}

func (w *itemInfoCardSlotWidget) Draw(ctx widget.Context, canvas widget.Canvas) {
	if !w.IsVisible() || w.image == nil {
		return
	}
	drawFittedImage(canvas, w.image, w.Bounds())
}

func (w *itemInfoCardSlotWidget) Event(ctx widget.Context, e event.Event) bool {
	if !w.IsVisible() || !w.IsEnabled() {
		return false
	}
	mouse, ok := e.(*event.MouseEvent)
	if !ok {
		return false
	}
	switch mouse.MouseType {
	case event.MouseEnter, event.MouseMove:
		if w.cardID == 0 {
			if w.onLeave != nil {
				w.onLeave()
			}
			return false
		}
		if w.onHover != nil {
			w.onHover(w.cardID)
		}
		ctx.SetCursor(widget.CursorPointer)
		return true
	case event.MouseLeave:
		if w.onLeave != nil {
			w.onLeave()
		}
		ctx.SetCursor(widget.CursorDefault)
	case event.MousePress:
		if w.cardID != 0 && mouse.Button == event.ButtonRight {
			if w.onOpen != nil {
				w.onOpen(w.cardID, int(mouse.GlobalPosition.X), int(mouse.GlobalPosition.Y))
			}
			return true
		}
	}
	return false
}

func widgetColorRGBA(c widget.Color) color.RGBA {
	channel := func(v float32) uint8 { return uint8(max(0, min(1, v))*255 + 0.5) } // theme:ok float colour to 8-bit channel
	return color.RGBA{R: channel(c.R), G: channel(c.G), B: channel(c.B), A: channel(c.A)}
}
