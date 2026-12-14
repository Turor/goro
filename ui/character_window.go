package ui

import (
	"fmt"
	"image"
	"math"
	"strconv"
	"strings"

	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/state"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/db"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/session"
	"github.com/kivutar/goro/ui/rotheme"
)

// Follow window.screen_margin; recomputeWindowScreenMargins updates them on reload.
var (
	characterWindowX = windowScreenMargin
	characterWindowY = windowScreenMargin
)

type CharacterWindow struct {
	Window
	snapshot        string
	compact         bool
	title           state.Signal[string]
	body            *characterInfoBody
	portrait        image.Image
	portraitKey     string
	portraitGenSize int // size the current portrait image was generated at
	deferPortrait   bool
}

func (w *CharacterWindow) Update(ctx Context, assets AssetProvider) bool {
	w.ctx = ctx
	w.EnsureWindow(characterWindowWidth, w.windowHeight())
	w.CloseOnEsc = false
	if ctx.Session == nil {
		w.Close()
		w.Publish(ctx)
		return false
	}
	if !w.IsOpen() {
		w.snapshot = characterWindowSnapshot(ctx.Session)
		w.portrait = nil
		w.portraitKey = ""
		w.portraitGenSize = 0
		w.deferPortrait = true
		w.SetAutoPosition(characterWindowX, characterWindowY)
		w.Open(ctx, w.widgetTree(ctx))
		w.bindLayoutReload()
	}
	appearance := characterPortraitAppearanceKey(ctx)
	size := w.portraitSize()
	needsPortrait := assets != nil && !w.deferPortrait && (w.portrait == nil || appearance != w.portraitKey || size != w.portraitGenSize)
	w.deferPortrait = false
	if needsPortrait {
		w.portrait = assets.CharacterPortraitImage(ctx, size, size)
		w.portraitKey = appearance
		w.portraitGenSize = size
	}
	nextSnapshot := characterWindowSnapshot(ctx.Session)
	if nextSnapshot != w.snapshot || needsPortrait {
		w.snapshot = nextSnapshot
		if title := characterWindowTitle(ctx.Session, w.compact); title != w.title.Get() {
			w.title.Set(title)
		}
		w.body.replace(windowWidgetContext(ctx), w.bodyTree(ctx))
		invalidateWindowLayout(ctx)
		if overlay := w.positionedOverlay(); overlay != nil {
			invalidateWindowRect(ctx, overlay.markFrameDirty())
		}
	}
	if !w.holdsUserSize() && w.baseHeight() != w.windowHeight() {
		w.SetSize(characterWindowWidth, w.windowHeight())
		w.SetContent(w.widgetTree(ctx))
	}
	consumed := w.Window.Update(ctx)
	w.Publish(ctx)
	return consumed
}

func (w *CharacterWindow) Rebind(ctx Context, assets AssetProvider) {
	if !w.IsOpen() {
		return
	}
	w.SetSize(characterWindowWidth, w.windowHeight())
	w.snapshot = characterWindowSnapshot(ctx.Session)
	if assets != nil && !w.deferPortrait {
		size := w.portraitSize()
		w.portrait = assets.CharacterPortraitImage(ctx, size, size)
		w.portraitKey = characterPortraitAppearanceKey(ctx)
		w.portraitGenSize = size
	}
	w.RebindContent(ctx, w.widgetTree(ctx))
	w.bindLayoutReload()
}

func (w *CharacterWindow) bindLayoutReload() {
	w.OnLayoutReload(func() {
		if !w.IsOpen() {
			return
		}
		w.SetSize(characterWindowWidth, w.windowHeight())
		w.snapshot = characterWindowSnapshot(w.ctx.Session)
		w.SetContent(w.widgetTree(w.ctx))
	})
}

// portraitSize is the portrait's pixel size in the current view.
func (w *CharacterWindow) portraitSize() int {
	if w.compact {
		return characterCompactPortraitSize
	}
	return characterPortraitSize
}

func (w *CharacterWindow) windowHeight() int {
	return characterWindowOuterHeight(w.compact, characterWindowShowsAP(w.ctx.Session))
}

func (w *CharacterWindow) ToggleCompact() {
	if !w.IsOpen() {
		return
	}
	w.SetCompact(!w.compact)
}

func (w *CharacterWindow) Compact() bool { return w.compact }

func (w *CharacterWindow) SetCompact(compact bool) {
	if w.compact == compact {
		return
	}
	w.compact = compact
	if w.width != 0 {
		w.SetSize(characterWindowWidth, w.windowHeight())
	}
	if !w.IsOpen() {
		return
	}
	if !w.compact {
		_, screenH := w.ctx.ScreenSize()
		maxY := maxInt(windowScreenMargin, screenH-w.height-w.dragBottom-windowScreenMargin)
		w.setPosition(w.ctx, w.x, min(w.y, maxY))
	}
	w.SetContent(w.widgetTree(w.ctx))
	w.Publish(w.ctx)
}

func (w *CharacterWindow) widgetTree(ctx Context) widget.Widget {
	kind := rotheme.IconButtonMinus
	if w.compact {
		kind = rotheme.IconButtonPlus
	}
	w.title = state.NewSignal(characterWindowTitle(ctx.Session, w.compact))
	w.body = newCharacterInfoBody(w.bodyTree(ctx))
	return Win(
		TitleSignal(w.title),
		TitleButton(kind, w.ToggleCompact),
		CloseButton(false),
		Size(float32(characterWindowWidth), float32(w.windowHeight())),
		Content(w.body),
	)
}

func characterWindowTitle(s *session.Session, compact bool) string {
	character := selectedCharacter(s)
	name := strings.TrimSpace(character.Name)
	if name == "" {
		name = "Player"
	}
	jobName := strings.TrimSpace(db.JobDisplayName(int(character.Job)))
	title := trimRunes(name, 20)
	if !compact && jobName != "" {
		title = trimRunes(fmt.Sprintf("%s (%s)", name, jobName), 32)
	}
	return title
}

func (w *CharacterWindow) bodyTree(ctx Context) *primitives.BoxWidget {
	character, vitals, progress, inventory := characterWindowData(ctx.Session)
	contentWidth := float32(characterWindowWidth) - characterBodyPadX*2
	if w.compact {
		jobName := strings.TrimSpace(db.JobDisplayName(int(character.Job)))
		baseEXP := math.Floor(ratioInt64(progress.BaseExp, progress.NextBaseExp)*1000) / 10
		compactRows := []widget.Widget{
			primitives.Box(
				rotheme.Text(fmt.Sprintf("Lv. %d / %s / Lv. %d / Exp. %.1f%%", progress.BaseLevel, jobName, progress.JobLevel, baseEXP)).
					MaxLines(1).Ellipsis(),
			).Height(characterNameLineH).CrossAlign(primitives.CrossAxisStretch),
		}
		compactRows = append(compactRows, characterResourceBars(vitals, contentWidth-float32(characterCompactPortraitSize)-characterHeaderGap)...)
		// The portrait stays in the layout while its image is still loading, so
		// the rows do not move when it arrives.
		return primitives.Box(
			primitives.HBox(
				characterPortraitFrameSized(w.portrait, characterCompactPortraitSize),
				primitives.Box(compactRows...).Gap(characterVitalsGap).CrossAlign(primitives.CrossAxisStretch),
			).Gap(characterHeaderGap).CrossAlign(primitives.CrossAxisStart),
		).PaddingXY(characterBodyPadX, characterBodyPadY)
	}
	name := strings.TrimSpace(character.Name)
	if name == "" {
		name = "Player"
	}
	resourceCol := append([]widget.Widget{
		characterNameRow(name, ctx.Session),
	}, characterResourceBars(vitals, contentWidth-float32(characterPortraitSize)-characterHeaderGap)...)
	return primitives.Box(
		primitives.HBox(
			characterPortraitFrameSized(w.portrait, characterPortraitSize),
			primitives.Box(resourceCol...).Gap(characterVitalsGap).CrossAlign(primitives.CrossAxisStretch),
		).Gap(characterHeaderGap).CrossAlign(primitives.CrossAxisStart),
		characterEXPPanel(progress, contentWidth),
		primitives.HBox(
			characterAlignedTextCell(
				fmt.Sprintf("Weight : %d / %d", displayWeight(inventory.Weight), displayWeight(inventory.MaxWeight)),
				characterStatCellW,
				weightPressureColor(inventory.Weight, inventory.MaxWeight),
				primitives.TextAlignStart,
			),
			characterAlignedTextCell(fmt.Sprintf("Zeny : %s", formatHUDNumber(inventory.Zeny)), characterStatCellW, rotheme.Default.Colors.Text, primitives.TextAlignEnd),
		),
	).PaddingXY(characterBodyPadX, characterBodyPadY).Gap(characterBodyGap)
}

// characterInfoBody lets the read-only stats refresh without unmounting the
// header and cancelling an in-progress click on its mode button.
type characterInfoBody struct {
	widget.WidgetBase
	child *primitives.BoxWidget
}

func newCharacterInfoBody(child *primitives.BoxWidget) *characterInfoBody {
	b := &characterInfoBody{child: child}
	b.SetVisible(true)
	child.SetParent(b)
	return b
}

func (b *characterInfoBody) replace(ctx widget.Context, child *primitives.BoxWidget) {
	widget.UnmountTree(b.child)
	b.child = child
	child.SetParent(b)
	if b.IsMounted() && ctx != nil {
		widget.MountTree(child, ctx)
	}
	b.MarkNeedsLayout()
	b.SetNeedsRedraw(true)
}

func (b *characterInfoBody) Layout(ctx widget.Context, constraints geometry.Constraints) geometry.Size {
	size := widget.LayoutChild(b.child, ctx, constraints)
	b.child.SetBounds(geometry.FromPointSize(geometry.Point{}, size))
	b.SetBounds(geometry.FromPointSize(b.Position(), size))
	return size
}

func (b *characterInfoBody) Draw(ctx widget.Context, canvas widget.Canvas) {
	if !b.IsVisible() {
		return
	}
	canvas.PushTransform(b.Bounds().Min)
	widget.StampScreenOrigin(b.child, canvas)
	widget.DrawChild(b.child, ctx, canvas)
	canvas.PopTransform()
}

func (b *characterInfoBody) Event(widget.Context, event.Event) bool { return false }

func (b *characterInfoBody) Children() []widget.Widget {
	return []widget.Widget{b.child}
}

// characterNameRow is the name line beside the portrait. Soul Reaper soul
// energy and Kagerou/Oboro charms sit at its right end, so they show without
// changing the window height.
func characterNameRow(name string, s *session.Session) widget.Widget {
	nameCell := primitives.Box(rotheme.Text(name).MaxLines(1).Ellipsis()).
		Height(characterNameLineH).
		CrossAlign(primitives.CrossAxisStretch)
	label := characterSpiritsLabel(s)
	if label == "" {
		return nameCell
	}
	return primitives.HBox(
		primitives.Expanded(nameCell),
		characterAlignedTextCell(label, characterSpiritsCellW, Color(characterSpiritsColor), primitives.TextAlignEnd),
	).Height(characterNameLineH)
}

// characterSpiritsLabel is "Souls 5" or "Fire ×3" (charm) while the local
// player holds any; empty otherwise.
func characterSpiritsLabel(s *session.Session) string {
	if s == nil {
		return ""
	}
	var parts []string
	if s.Spirits.SoulEnergy > 0 {
		parts = append(parts, fmt.Sprintf("Souls %d", s.Spirits.SoulEnergy))
	}
	if s.Spirits.CharmCount > 0 {
		parts = append(parts, fmt.Sprintf("%s ×%d", charmTypeName(s.Spirits.CharmType), s.Spirits.CharmCount))
	}
	return strings.Join(parts, " · ")
}

func charmTypeName(t uint16) string {
	switch t {
	case network.CharmTypeWater:
		return "Water"
	case network.CharmTypeLand:
		return "Earth"
	case network.CharmTypeFire:
		return "Fire"
	case network.CharmTypeWind:
		return "Wind"
	default:
		return "Charm"
	}
}

func characterTextCell(text string, width float32, color widget.Color) widget.Widget {
	return characterAlignedTextCell(text, width, color, primitives.TextAlignStart)
}

func characterAlignedTextCell(text string, width float32, color widget.Color, align primitives.TextAlign) widget.Widget {
	return primitives.Box(
		rotheme.Text(text).
			Color(color).
			Align(align),
	).Width(width).Height(characterNameLineH).CrossAlign(primitives.CrossAxisStretch)
}

func characterWindowData(s *session.Session) (session.Character, session.Vitals, session.Progress, session.Inventory) {
	character := selectedCharacter(s)
	if s == nil {
		return character, session.Vitals{}, session.Progress{}, session.Inventory{}
	}
	vitals := s.Vitals
	if vitals.HP == 0 && vitals.MaxHP == 0 && vitals.SP == 0 && vitals.MaxSP == 0 {
		ap, maxAP := vitals.AP, vitals.MaxAP
		vitals = sessionVitalsFromCharacter(character)
		vitals.AP, vitals.MaxAP = ap, maxAP
	}
	progress := s.Progress
	if progress.BaseLevel == 0 {
		progress = sessionProgressFromCharacter(character)
		progress.BaseExp = s.Progress.BaseExp
		progress.NextBaseExp = s.Progress.NextBaseExp
		progress.JobExp = s.Progress.JobExp
		progress.NextJobExp = s.Progress.NextJobExp
	}
	if progress.JobLevel == 0 && character.JobLevel > 0 {
		progress.JobLevel = int(character.JobLevel)
	}
	return character, vitals, progress, s.Inventory
}

func characterPortraitAppearanceKey(ctx Context) string {
	if ctx.Session == nil {
		return ""
	}
	character := selectedCharacter(ctx.Session)
	effect := character.Option
	if ctx.World != nil {
		if ctx.World.Player.HasState {
			effect = ctx.World.Player.EffectState
		} else if ctx.World.Player.EffectState != 0 {
			effect = ctx.World.Player.EffectState
		}
	}
	palette := int(character.HeadPal)
	if palette == 0 {
		palette = int(character.HairColor)
	}
	return fmt.Sprintf("job=%d;hair=%d;pal=%d;body=%d;top=%d;mid=%d;low=%d;wp=%d;sh=%d;sex=%d;fx=%d;up=%t",
		character.Job,
		character.Hair,
		palette,
		character.BodyPal,
		character.HeadTop,
		character.HeadMid,
		character.HeadLow,
		character.Weapon,
		character.Shield,
		ctx.Session.Sex,
		effect,
		settingsTextureUpscaling(ctx),
	)
}

func characterWindowSnapshot(s *session.Session) string {
	character, vitals, progress, inventory := characterWindowData(s)
	return fmt.Sprintf(
		"name=%s;job=%d;%s;hp=%d/%d;sp=%d/%d;ap=%d/%d;bl=%d;jl=%d;bexp=%d/%d;jexp=%d/%d;zeny=%d;weight=%d/%d;spirits=%s",
		character.Name,
		character.Job,
		db.JobDisplayName(int(character.Job)),
		vitals.HP,
		vitals.MaxHP,
		vitals.SP,
		vitals.MaxSP,
		vitals.AP,
		vitals.MaxAP,
		progress.BaseLevel,
		progress.JobLevel,
		progress.BaseExp,
		progress.NextBaseExp,
		progress.JobExp,
		progress.NextJobExp,
		inventory.Zeny,
		inventory.Weight,
		inventory.MaxWeight,
		characterSpiritsLabel(s),
	)
}

func characterEXPLabel(kind string, level int, current, next int64) string {
	return fmt.Sprintf("%s Lv. %d · %s", kind, level, formatEXPPercent(current, next))
}

func characterLevelProgressRow(label string, level int, current, next int64, fill widget.Color, width float32) widget.Widget {
	return newCharacterResourceBar(ratioInt64(current, next), fill, characterEXPLabel(label, level, current, next), width, characterEXPBarHeight, false)
}

func characterEXPPanel(progress session.Progress, width float32) widget.Widget {
	rowWidth := max(float32(0), width-characterEXPPanelPaddingX*2)
	return primitives.Box(
		characterLevelProgressRow("Base", progress.BaseLevel, progress.BaseExp, progress.NextBaseExp, Color(characterWindowEXPColor), rowWidth),
		characterLevelProgressRow("Job", progress.JobLevel, progress.JobExp, progress.NextJobExp, Color(characterWindowJobEXPColor), rowWidth),
	).
		Width(width).
		PaddingXY(characterEXPPanelPaddingX, characterEXPPanelPaddingY).
		Gap(characterEXPPanelGap).
		Background(rotheme.Default.Colors.WindowFooter).
		Rounded(characterEXPPanelRadius)
}

func characterResourceBars(vitals session.Vitals, width float32) []widget.Widget {
	rows := []widget.Widget{
		newCharacterResourceBar(ratioInt(vitals.HP, vitals.MaxHP), Color(characterHPBarColor), fmt.Sprintf("HP %d / %d", vitals.HP, vitals.MaxHP), width, characterResourceBarH, true),
		newCharacterResourceBar(ratioInt(vitals.SP, vitals.MaxSP), Color(characterSPBarColor), fmt.Sprintf("SP %d / %d", vitals.SP, vitals.MaxSP), width, characterResourceBarH, true),
	}
	if vitals.MaxAP > 0 {
		rows = append(rows, newCharacterResourceBar(ratioInt(vitals.AP, vitals.MaxAP), Color(characterAPBarColor), fmt.Sprintf("AP %d / %d", vitals.AP, vitals.MaxAP), width, characterResourceBarH, false))
	}
	return rows
}

func characterPortraitFrameSized(img image.Image, size int) widget.Widget {
	inner := newStaticImageWidget(img, size, size)
	return primitives.Box(inner).
		Width(float32(size)).
		Height(float32(size)).
		Background(Color(characterBarTrackColor)).
		Rounded(characterPortraitRadius)
}

func weightPressureColor(weight, maxWeight int) widget.Color {
	if maxWeight > 0 && weight*100 >= maxWeight*characterWeightOverweightPct {
		return Color(characterWeightOverweightColor)
	}
	if maxWeight > 0 && weight*100 >= maxWeight*characterWeightCautionPct {
		return Color(characterWeightCautionColor)
	}
	return rotheme.Default.Colors.Text
}

type characterBarWidget struct {
	widget.WidgetBase
	ratio      float64
	fill       widget.Color
	background widget.Color
	label      string
	warnLow    bool
	width      float32
	height     float32
}

func newCharacterBarWidgetWithBackground(ratio float64, fill, background widget.Color, width, height float32) *characterBarWidget {
	return newCharacterResourceBar(ratio, fill, "", width, height, false).withBackground(background)
}

func newCharacterResourceBar(ratio float64, fill widget.Color, label string, width, height float32, warnLow bool) *characterBarWidget {
	w := &characterBarWidget{
		ratio:      ratio,
		fill:       fill,
		background: Color(characterBarTrackColor),
		label:      label,
		warnLow:    warnLow,
		width:      width,
		height:     height,
	}
	w.SetVisible(true)
	w.SetEnabled(false)
	return w
}

func (w *characterBarWidget) withBackground(background widget.Color) *characterBarWidget {
	w.background = background
	return w
}

func (w *characterBarWidget) Content() string {
	return w.label
}

func (w *characterBarWidget) Layout(ctx widget.Context, constraints geometry.Constraints) geometry.Size {
	size := constraints.Constrain(geometry.Sz(w.width*rotheme.ContentScale(), w.height*rotheme.ContentScale()))
	w.SetBounds(geometry.FromPointSize(w.Position(), size))
	return size
}

func (w *characterBarWidget) Draw(ctx widget.Context, canvas widget.Canvas) {
	if !w.IsVisible() {
		return
	}
	bounds := w.Bounds()
	radius := characterBarRadius * rotheme.ContentScale()
	fill := w.fill
	if w.warnLow && w.ratio > 0 && w.ratio < float64(characterVitalLowRatio) {
		fill = Color(characterWeightOverweightColor)
	}
	canvas.DrawRoundRect(bounds, w.background, radius)
	if w.ratio > 0 {
		inset := characterBarInset * rotheme.ContentScale()
		inner := geometry.NewRect(bounds.Min.X+inset, bounds.Min.Y+inset, max(float32(0), bounds.Width()-inset*2), max(float32(0), bounds.Height()-inset*2))
		fillW := float32(math.Round(float64(inner.Width()) * w.ratio))
		if fillW < 1 {
			fillW = 1
		}
		if fillW > inner.Width() {
			fillW = inner.Width()
		}
		canvas.PushClipRoundRect(inner, radius)
		canvas.DrawRect(geometry.NewRect(inner.Min.X, inner.Min.Y, fillW, inner.Height()), fill)
		canvas.PopClip()
	}
	canvas.StrokeRoundRect(bounds, rotheme.Default.Colors.WindowBorder, radius, 1)
	if w.label == "" {
		return
	}
	shadow := characterBarTextShadow * rotheme.ContentScale()
	if shadow > 0 {
		shifted := geometry.NewRect(bounds.Min.X+shadow, bounds.Min.Y+shadow, bounds.Width(), bounds.Height())
		rotheme.DrawText(canvas, w.label, shifted, rotheme.Default.Typography.TextSize, Color(characterBarTextShadowColor), false, widget.TextAlignCenter)
	}
	rotheme.DrawText(canvas, w.label, bounds, rotheme.Default.Typography.TextSize, Color(characterBarTextColor), false, widget.TextAlignCenter)
}

func (w *characterBarWidget) Event(ctx widget.Context, e event.Event) bool {
	return false
}

func displayWeight(raw int) int {
	return raw / 10
}

func ratioInt(current, maxValue int) float64 {
	if maxValue <= 0 {
		return 0
	}
	return clampUnit(float64(current) / float64(maxValue))
}

func ratioInt64(current, maxValue int64) float64 {
	if maxValue <= 0 {
		return 0
	}
	return clampUnit(float64(current) / float64(maxValue))
}

func sessionVitalsFromCharacter(character session.Character) session.Vitals {
	return session.Vitals{
		HP:    int(character.HP),
		MaxHP: int(character.MaxHP),
		SP:    int(character.SP),
		MaxSP: int(character.MaxSP),
	}
}

func sessionProgressFromCharacter(character session.Character) session.Progress {
	return session.Progress{
		BaseLevel: int(character.Level),
		JobLevel:  int(character.JobLevel),
	}
}

func formatEXPPercent(current, next int64) string {
	if next <= 0 {
		return "--"
	}
	percent := 100 * float64(current) / float64(next)
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}
	return fmt.Sprintf("%.1f%%", math.Floor(percent*10)/10)
}

func formatHUDNumber(value int64) string {
	sign := ""
	if value < 0 {
		sign = "-"
		value = -value
	}
	text := strconv.FormatInt(value, 10)
	if len(text) <= 3 {
		return sign + text
	}
	var b strings.Builder
	prefix := len(text) % 3
	if prefix == 0 {
		prefix = 3 // theme:ok thousands grouping
	}
	b.WriteString(text[:prefix])
	for i := prefix; i < len(text); i += 3 {
		b.WriteByte(',')
		b.WriteString(text[i : i+3]) // theme:ok thousands grouping
	}
	return sign + b.String()
}

func characterWindowShowsAP(s *session.Session) bool {
	_, vitals, _, _ := characterWindowData(s)
	return vitals.MaxAP > 0
}

func characterAPText(vitals session.Vitals) string {
	if vitals.MaxAP <= 0 {
		return ""
	}
	return fmt.Sprintf("AP %d / %d", vitals.AP, vitals.MaxAP)
}

func characterVitalRows(vitals session.Vitals, width float32) []widget.Widget {
	rows := []widget.Widget{
		vitalsRow("HP", vitals.HP, vitals.MaxHP, width),
		vitalsRow("SP", vitals.SP, vitals.MaxSP, width),
	}
	if vitals.MaxAP > 0 {
		rows = append(rows, vitalsRow("AP", vitals.AP, vitals.MaxAP, width))
	}
	return rows
}
