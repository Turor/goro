package ui

import (
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/state"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/config"
	"github.com/kivutar/goro/input"
	"github.com/kivutar/goro/ui/rotheme"
)

type WindowOption func(*windowConfig)

type windowConfig struct {
	title        string
	titleSignal  state.ReadonlySignal[string]
	closeButton  bool
	titleButtons []windowTitleButton
	content      widget.Widget
	footer       widget.Widget
	onClose      func()
	width        float32
	height       float32
	titleBar     bool
	radius       float32
	radiusSet    bool
	background   *widget.Color
}

type windowTitleButton struct {
	kind    rotheme.IconButtonKind
	onClick func()
}

// windowFrame retains the title-bar close action for keyboard closing too.
// This preserves each window's cleanup and server cancellation behavior.
// It also re-reads the frame's layout tokens (body color, border, radius)
// when a reloaded ui-layout.ini changes them, so open windows follow edits.
type windowFrame struct {
	*primitives.BoxWidget
	onClose    func()
	background *widget.Color
	radiusSet  bool
	titleBar   bool
	// heightDelta is how much the title and footer tokens changed the
	// window's height from the size it asked for.
	heightDelta int
	opacity     float32
	layoutGen   uint64
	title       *primitives.TextWidget
	// titleStyle is what the theme last gave the title; a title restyled by
	// its window since then keeps its own color or size across reloads.
	titleColor   widget.Color
	titleSize    float32
	fillUserSize bool
	hasFooter    bool
	// designW and designH are the token frame size. contentScale fits the
	// elements into a player resize. Zero means the window is still at that token.
	designW      float32
	designH      float32
	contentScale float32
	scaleTokens  map[widget.Widget]*scaleToken
	// clipped is reused so wrapping the canvas does not allocate every draw.
	clipped clipFillCanvas
}

func (f *windowFrame) applyBackground() {
	color := windowBodyColor(f.opacity)
	if f.background != nil {
		color = *f.background
		color.A *= f.opacity
	}
	f.BoxWidget.Background(color)
}

// refreshLayoutTokens reapplies token-driven frame styling after a reload.
func (f *windowFrame) refreshLayoutTokens() {
	gen := rotheme.Generation()
	if f.layoutGen == gen {
		return
	}
	f.layoutGen = gen
	f.applyBackground()
	f.BoxWidget.BorderStyle(windowBorderWidth, rotheme.Default.Colors.WindowBorder)
	if !f.radiusSet {
		f.BoxWidget.Rounded(WindowRadius)
	}
	if f.title != nil {
		style := f.title.Style()
		if style.Color == f.titleColor {
			f.titleColor = rotheme.Default.Colors.TitleText
			f.title.Color(f.titleColor)
		}
		if style.FontSize == f.titleSize {
			f.titleSize = rotheme.Default.Typography.TextSize
			f.title.FontSize(f.titleSize)
		}
	}
	f.BoxWidget.SetNeedsRedraw(true)
}

func (f *windowFrame) Layout(ctx widget.Context, constraints geometry.Constraints) geometry.Size {
	f.refreshLayoutTokens()
	if f.fillUserSize {
		if content := windowFrameContent(f.BoxWidget); content != nil {
			width := f.Style().ExplicitWidth
			height := f.Style().ExplicitHeight
			if f.titleBar {
				height -= float32(windowTitleHeight)
			}
			if f.hasFooter {
				height -= float32(windowFooterHeight)
			}
			if height < 0 {
				height = 0
			}
			_, _ = width, height
			f.applyContentScale()
		}
	}
	var size geometry.Size
	f.withContentScale(func() {
		size = f.BoxWidget.Layout(ctx, constraints)
	})
	return size
}

func (f *windowFrame) Draw(ctx widget.Context, canvas widget.Canvas) {
	f.withContentScale(func() {
		f.clipped.Canvas = canvas
		f.BoxWidget.Draw(ctx, &f.clipped)
	})
}

func windowFrameContent(frame *primitives.BoxWidget) widget.Widget {
	if frame == nil {
		return nil
	}
	for _, child := range frame.Children() {
		if expanded, ok := child.(*primitives.ExpandedWidget); ok {
			return expanded.Child()
		}
	}
	return nil
}

// ROWindowTitleHeight and ROWindowFooterHeight are the base heights the
// window sizes are written against. The live heights are the layout tokens
// windowTitleHeight and windowFooterHeight; Win grows or shrinks a window by
// the difference, so the content area keeps its size.
// theme:ok compiled baselines other window heights add as consts; live sizes are title_height and footer_height
const (
	ROWindowTitleHeight  = 28
	ROWindowFooterHeight = 42
)

func Win(options ...WindowOption) widget.Widget {
	cfg := windowConfig{
		width:    300,
		height:   240,
		titleBar: true,
		radius:   WindowRadius,
	}
	for _, option := range options {
		option(&cfg)
	}

	children := make([]widget.Widget, 0, 3)
	var titleText *primitives.TextWidget
	if cfg.titleBar {
		titleText = rotheme.Title(cfg.title)
		var title widget.Widget = titleText
		if cfg.titleSignal != nil {
			titleText = rotheme.Title("").ContentSignal(cfg.titleSignal)
			title = &windowTitleText{
				TextWidget: titleText,
				signal:     cfg.titleSignal,
			}
		}
		titleContent := primitives.HBox(
			title,
			primitives.Expanded(primitives.Box()),
			windowTitleButtons(cfg.titleButtons, cfg.closeButton, cfg.onClose),
		).
			CrossAlign(primitives.CrossAxisCenter).
			PaddingLeft(windowTitlePadL).
			PaddingRight(float32(windowTitleButtonPadR)).
			Height(float32(windowTitleHeight))
		children = append(children, roTitleBar(titleContent))
	}
	if cfg.content != nil {
		children = append(children, primitives.Expanded(cfg.content))
	}
	if cfg.footer != nil {
		footerBody := primitives.Box(
			primitives.Expanded(primitives.Box()),
			cfg.footer,
			primitives.Expanded(primitives.Box()),
		).
			CrossAlign(primitives.CrossAxisStretch).
			PaddingXY(float32(ROWindowFooterPadding), 0).
			Height(float32(windowFooterHeight - 1))
		footer := primitives.Box(
			primitives.HBox(
				primitives.Expanded(
					primitives.Box().
						Height(1).
						Background(rotheme.Default.Colors.FooterLine),
				),
			).
				Height(1),
			&roFooterWidget{BoxWidget: footerBody},
		).
			CrossAlign(primitives.CrossAxisStretch)
		children = append(children,
			footer,
		)
	}

	background := rotheme.Default.Colors.WindowBody
	if cfg.background != nil {
		background = *cfg.background
	}
	heightDelta := 0
	if cfg.titleBar {
		heightDelta += windowTitleHeight - ROWindowTitleHeight
	}
	if cfg.footer != nil {
		heightDelta += windowFooterHeight - ROWindowFooterHeight
	}
	box := primitives.Box(children...).
		CrossAlign(primitives.CrossAxisStretch).
		Width(cfg.width).
		Height(cfg.height+float32(heightDelta)).
		Background(background).
		BorderStyle(windowBorderWidth, rotheme.Default.Colors.WindowBorder).
		Rounded(cfg.radius)
	return &windowFrame{
		BoxWidget:   box,
		onClose:     cfg.onClose,
		background:  cfg.background,
		radiusSet:   cfg.radiusSet,
		titleBar:    cfg.titleBar,
		hasFooter:   cfg.footer != nil,
		heightDelta: heightDelta,
		opacity:     1,
		layoutGen:   rotheme.Generation(),
		title:       titleText,
		titleColor:  rotheme.Default.Colors.TitleText,
		titleSize:   rotheme.Default.Typography.TextSize,
	}
}

// Unlike a paint-only text binding, a title change also affects header layout.
type windowTitleText struct {
	*primitives.TextWidget
	signal state.ReadonlySignal[string]
}

func (t *windowTitleText) Mount(ctx widget.Context) {
	if scheduler := ctx.Scheduler(); scheduler != nil {
		t.AddBinding(state.BindToSchedulerLayout(t.signal, t, scheduler))
	}
}

func windowBodyColor(opacity float32) widget.Color {
	color := rotheme.Default.Colors.WindowBody
	color.A *= opacity
	return color
}

func Title(title string) WindowOption {
	return func(cfg *windowConfig) {
		cfg.title = title
	}
}

// TitleSignal updates the title without rebuilding the header's controls.
func TitleSignal(title state.ReadonlySignal[string]) WindowOption {
	return func(cfg *windowConfig) {
		cfg.titleSignal = title
	}
}

func CloseButton(enabled bool) WindowOption {
	return func(cfg *windowConfig) {
		cfg.closeButton = enabled
	}
}

func TitleButton(kind rotheme.IconButtonKind, onClick func()) WindowOption {
	return func(cfg *windowConfig) {
		cfg.titleButtons = append(cfg.titleButtons, windowTitleButton{
			kind:    kind,
			onClick: onClick,
		})
	}
}

func OnClose(onClose func()) WindowOption {
	return func(cfg *windowConfig) {
		cfg.onClose = onClose
	}
}

func Content(content widget.Widget) WindowOption {
	return func(cfg *windowConfig) {
		cfg.content = content
	}
}

func Footer(children ...widget.Widget) WindowOption {
	return func(cfg *windowConfig) {
		if len(children) == 0 {
			cfg.footer = primitives.Box()
			return
		}
		cfg.footer = primitives.HBox(children...).
			Gap(float32(ROWindowFooterGap)).
			CrossAlign(primitives.CrossAxisCenter)
	}
}

func footerLabel(text string) widget.Widget {
	return primitives.Box(
		rotheme.Text(text),
	).
		Height(rotheme.Default.Typography.TextSize + rotheme.ButtonPaddingY*2).
		PaddingTop(rotheme.ButtonPaddingY)
}

func Size(width, height float32) WindowOption {
	return func(cfg *windowConfig) {
		cfg.width = width
		cfg.height = height
	}
}

func TitleBar(enabled bool) WindowOption {
	return func(cfg *windowConfig) {
		cfg.titleBar = enabled
	}
}

func Radius(radius float32) WindowOption {
	return func(cfg *windowConfig) {
		cfg.radius = radius
		cfg.radiusSet = true
	}
}

func Background(color widget.Color) WindowOption {
	return func(cfg *windowConfig) {
		cfg.background = &color
	}
}

func windowTitleButtons(buttons []windowTitleButton, closeButton bool, onClose func()) widget.Widget {
	children := make([]widget.Widget, 0, len(buttons)+1)
	for _, button := range buttons {
		children = append(children, windowTitleIconButton(button.kind, button.onClick))
	}
	if closeButton || len(buttons) == 0 {
		children = append(children, windowCloseButton(closeButton, onClose))
	}
	return primitives.HBox(children...).
		Gap(float32(windowTitleButtonGap)).
		CrossAlign(primitives.CrossAxisCenter)
}

func windowCloseButton(enabled bool, onClose func()) widget.Widget {
	if !enabled {
		return primitives.Box().Width(float32(windowTitleButtonSize)).Height(float32(windowTitleHeight))
	}
	return windowTitleIconButton(rotheme.IconButtonClose, onClose)
}

func windowTitleIconButton(kind rotheme.IconButtonKind, onClick func()) widget.Widget {
	return primitives.Box(
		primitives.Expanded(primitives.Box()),
		rotheme.IconButton(kind, onClick),
		primitives.Expanded(primitives.Box()),
	).
		Width(float32(windowTitleButtonSize)).
		Height(float32(windowTitleHeight))
}

type Window struct {
	open        bool
	x           int
	y           int
	width       int
	height      int
	titleHeight int
	dragBounds  geometry.Rect
	// dragAllowed, when set, further restricts where a press in dragBounds
	// can start a window move. Coordinates are local to the window origin.
	dragAllowed   func(localX, localY int) bool
	positioned    bool
	userMoved     bool
	userSized     bool
	userWidth     int
	userHeight    int
	looseDesignW  float32
	looseDesignH  float32
	looseTokens   map[widget.Widget]*scaleToken
	dragging      bool
	dragPending   bool
	dragPressX    int
	dragPressY    int
	resizing      bool
	resizeStartW  int
	resizeStartH  int
	resizeAnchorX int
	resizeAnchorY int
	dragLayer     bool
	dragDX        int
	dragDY        int
	dragBottom    int
	titleButtons  int
	heightDelta   int
	content       widget.Widget
	placed        widget.Widget
	published     widget.Widget
	opacity       float32
	background    *widget.Color
	fullRedraw    bool
	CloseOnEsc    bool
	ctx           client.Context
	// layoutRebuild rebuilds the content after a layout reload; layoutGen is
	// the token generation the content was last built with.
	layoutRebuild func()
	layoutGen     uint64
	// resizeConstrain, when set, replaces the free corner-drag clamp; the
	// hotbar uses it to lock the drag to its grid aspect.
	resizeConstrain func(width, height int) (int, int)
}

func (w *Window) EnsureWindow(width, height int) bool {
	if w.width != 0 {
		return false
	}
	position := w.SavedPosition()
	*w = NewWindow(width, height)
	if position.Set {
		w.x, w.y = position.X, position.Y
		w.userMoved, w.positioned = true, true
		if position.Width > 0 && position.Height > 0 {
			w.rememberSize(position.Width, position.Height)
		}
	}
	return true
}

func (w *Window) Close() {
	w.cancelDragLayer(w.ctx)
	releaseWindowFocus(w.ctx, w.content)
	w.setOpacity(1)
	w.open = false
	w.dragging = false
	w.dragPending = false
	w.content = nil
	w.placed = nil
	w.Publish(w.ctx)
	delete(layoutRebuildWindows, w)
}

func NewWindow(width, height int) Window {
	return Window{
		width:        width,
		height:       height,
		titleHeight:  ROWindowTitleHeight,
		titleButtons: 1,
		opacity:      1,
		CloseOnEsc:   true,
	}
}

func (w *Window) setTitleButtonCount(count int) {
	w.titleButtons = maxInt(0, count)
}

func (w *Window) Open(ctx client.Context, content widget.Widget) {
	w.ctx = ctx
	w.open = true
	w.ensurePosition(ctx)
	w.keepOnScreen(ctx)
	w.SetContent(content)
}

func (w *Window) OpenAt(x, y int, content widget.Widget) {
	w.open = true
	w.x = x
	w.y = y
	w.positioned = true
	w.SetContent(content)
}

func (w *Window) IsOpen() bool {
	return w.open
}

// HideOverlay keeps the window's tree published but undrawn, so a hover
// description can close without a full teardown and reopen without a
// first-time rebuild.
func (w *Window) HideOverlay(ctx client.Context) {
	if w == nil {
		return
	}
	overlay := w.positionedOverlay()
	if overlay == nil || overlay.hidden {
		return
	}
	overlay.hidden = true
	damage := overlay.markFrameDirty()
	invalidateWindowRect(ctx, damage)
}

func (w *Window) ShowOverlay(ctx client.Context) {
	if w == nil {
		return
	}
	overlay := w.positionedOverlay()
	if overlay == nil || !overlay.hidden {
		return
	}
	overlay.hidden = false
	damage := overlay.markFrameDirty()
	invalidateWindowRect(ctx, damage)
}

func (w *Window) isOverlayHidden() bool {
	if w == nil {
		return false
	}
	overlay := w.positionedOverlay()
	return overlay != nil && overlay.hidden
}

func (w *Window) SetContent(content widget.Widget) {
	w.cancelDragLayer(w.ctx)
	w.content = content
	w.applyUserFrame()
	w.adoptFrameHeight(content)
	if overlay := w.positionedOverlay(); overlay != nil {
		damage := overlay.setChild(content, windowWidgetContext(w.ctx))
		w.setOpacity(1)
		invalidateWindowLayout(w.ctx)
		invalidateWindowRect(w.ctx, damage)
		return
	}
	w.placed = nil
	w.setOpacity(1)
}

// adoptFrameHeight follows the title and footer height tokens: the window
// takes the frame's grown or shrunk height and its title bar drag height.
func (w *Window) adoptFrameHeight(content widget.Widget) {
	frame, ok := content.(*windowFrame)
	if !ok {
		return
	}
	if frame.titleBar && w.titleHeight > 0 {
		w.titleHeight = windowTitleHeight
	}
	if frame.heightDelta == w.heightDelta {
		return
	}
	w.height += frame.heightDelta - w.heightDelta
	w.heightDelta = frame.heightDelta
	if overlay := w.positionedOverlay(); overlay != nil {
		overlay.setFrame(w.x, w.y, w.width, w.height)
	}
}

func (w *Window) RebindContent(ctx client.Context, content widget.Widget) {
	if w == nil || !w.open {
		return
	}
	w.Unpublish(ctx)
	w.placed = nil
	w.ctx = ctx
	w.SetContent(content)
	w.Publish(ctx)
}

func (w *Window) Publish(ctx client.Context) {
	if w == nil || ctx.UIManager == nil {
		return
	}
	w.ctx = ctx
	if !w.open || w.content == nil {
		w.Unpublish(ctx)
		return
	}
	root := w.Widget()
	if root == nil {
		return
	}
	if root == w.published {
		return
	}
	if w.fullRedraw {
		markNeedsRedraw(root)
	}
	// A window that is already up and only rebuilt (resized, or restyled by
	// a layout reload) keeps its place in the stack; Raise brings it forward.
	if replacer, ok := ctx.UIManager.(interface{ ReplaceOverlay(old, root widget.Widget) }); ok && w.published != nil {
		old := w.published
		w.cancelDragLayer(ctx)
		clearPositionedOverlayDamage(old)
		w.published = root
		replacer.ReplaceOverlay(old, root)
		w.trackLayoutRebuild()
		return
	}
	w.Unpublish(ctx)
	w.published = root
	ctx.UIManager.AddOverlay(root)
	w.trackLayoutRebuild()
}

func (w *Window) Raise(ctx client.Context) {
	if w == nil || w.published == nil || ctx.UIManager == nil {
		return
	}
	if manager, ok := ctx.UIManager.(interface{ RaiseOverlay(widget.Widget) }); ok {
		manager.RaiseOverlay(w.published)
	}
}

func (w *Window) Unpublish(ctx client.Context) {
	if w == nil || ctx.UIManager == nil || w.published == nil {
		return
	}
	w.cancelDragLayer(ctx)
	clearPositionedOverlayDamage(w.published)
	ctx.UIManager.RemoveOverlay(w.published)
	w.published = nil
	delete(layoutRebuildWindows, w)
}

// baseHeight is the height the window asked for, before the title and
// footer token delta; build window trees from it so the delta is not doubled.
func (w *Window) baseHeight() int {
	return w.height - w.heightDelta
}

// SetSize takes the base size; the title and footer token delta is added.
func (w *Window) SetSize(width, height int) {
	height += w.heightDelta
	if w.resizing {
		return
	}
	if w.userSized && w.userWidth > 0 && w.userHeight > 0 {
		width, height = w.userWidth, w.userHeight
	}
	if w.width == width && w.height == height {
		return
	}
	w.cancelDragLayer(w.ctx)
	w.width = width
	w.height = height
	w.placed = nil
	if overlay := w.positionedOverlay(); overlay != nil {
		overlay.setFrame(w.x, w.y, w.width, w.height)
	}
}

func (w *Window) SetBackground(color widget.Color) {
	w.background = &color
	w.setOpacity(w.opacity)
}

func (w *Window) SetFullRedraw(enabled bool) {
	w.fullRedraw = enabled
}

func (w *Window) SetAutoPosition(x, y int) bool {
	if w.userMoved {
		return false
	}
	if w.x == x && w.y == y && w.positioned {
		return false
	}
	w.positioned = true
	w.setPosition(w.ctx, x, y)
	return true
}

func (w *Window) Update(ctx client.Context) bool {
	w.ctx = ctx
	if !w.open || ctx.Input == nil {
		return false
	}
	// The world updates windows in a stable order, not z-order. While another
	// window owns the renderer's drag capture, yielding here prevents an
	// overlapped window from consuming the frame before the owner is updated.
	if w.updateResize(ctx) {
		return true
	}
	if !w.dragging && !w.resizing && windowDragActive(ctx) {
		return false
	}
	w.ensurePosition(ctx)
	screenW, screenH := ctx.ScreenSize()
	if w.dragPending && !w.dragging {
		if !ctx.Input.MousePressed(input.MouseButtonLeft) {
			w.dragPending = false
			return true
		}
		if pointerWithinDragGrace(w.dragPressX, w.dragPressY, ctx.Input.MouseX, ctx.Input.MouseY) {
			return true
		}
		w.dragPending = false
		w.dragging = true
		w.userMoved = true
		w.beginDragLayer(ctx)
	}
	if w.dragging {
		if ctx.Input.MousePressed(input.MouseButtonLeft) {
			x := clampWindowInt(ctx.Input.MouseX-w.dragDX, windowScreenMargin, maxInt(windowScreenMargin, screenW-w.width-windowScreenMargin))
			dragHeight := w.height + maxInt(0, w.dragBottom)
			y := clampWindowInt(ctx.Input.MouseY-w.dragDY, windowScreenMargin, maxInt(windowScreenMargin, screenH-dragHeight-windowScreenMargin))
			w.setDragPosition(ctx, x, y)
			return true
		}
		w.dragging = false
		w.endDragLayer(ctx)
		return true
	}
	if ctx.Input.JustPressed(input.KeyEscape) {
		if !w.CloseOnEsc || !w.escapePressed(ctx) {
			return false
		}
		if frame, ok := w.content.(*windowFrame); ok && frame.onClose != nil {
			frame.onClose()
		} else {
			w.Close()
		}
		return true
	}
	inside := w.pointInside(ctx, ctx.Input.MouseX, ctx.Input.MouseY)
	if !ctx.Input.MouseJustPressed(input.MouseButtonLeft) {
		return inside
	}
	if !inside {
		return false
	}
	w.Raise(ctx)
	if w.resizeHit(ctx.Input.MouseX, ctx.Input.MouseY) {
		w.startResize(ctx)
		return true
	}
	dragBounds := w.dragBounds
	if dragBounds.IsEmpty() {
		dragBounds = geometry.NewRect(0, 0, float32(w.width), float32(w.titleHeight))
	}
	localX := ctx.Input.MouseX - w.x
	localY := ctx.Input.MouseY - w.y
	if pointInRect(localX, localY,
		int(dragBounds.Min.X), int(dragBounds.Min.Y), int(dragBounds.Width()), int(dragBounds.Height())) {
		if w.titleButtonHit(ctx.Input.MouseX, ctx.Input.MouseY) {
			return true
		}
		if w.dragAllowed != nil && !w.dragAllowed(localX, localY) {
			return true
		}
		w.dragPending = true
		w.dragPressX = ctx.Input.MouseX
		w.dragPressY = ctx.Input.MouseY
		w.dragDX = ctx.Input.MouseX - w.x
		w.dragDY = ctx.Input.MouseY - w.y
		return true
	}
	return true
}

func (w *Window) pointInside(ctx client.Context, x, y int) bool {
	if manager, ok := ctx.UIManager.(interface{ OverlayAt(int, int) widget.Widget }); ok && w.published != nil {
		return manager.OverlayAt(x, y) == w.published
	}
	return pointInRect(x, y, w.x, w.y, w.width, w.height)
}

func (w *Window) ensurePosition(ctx client.Context) {
	if w.positioned {
		return
	}
	screenW, screenH := ctx.ScreenSize()
	w.placeNew(ctx, (screenW-w.width)/2, (screenH-w.height)/2)
}

// placeNew keeps a new window on screen and offsets coincident title bars so
// opening another instance leaves the previous instance accessible.
func (w *Window) placeNew(ctx client.Context, x, y int) {
	screenW, screenH := ctx.ScreenSize()
	maxX := maxInt(windowScreenMargin, screenW-w.width-windowScreenMargin)
	maxY := maxInt(windowScreenMargin, screenH-w.height-windowScreenMargin)
	x = clampWindowInt(x, windowScreenMargin, maxX)
	y = clampWindowInt(y, windowScreenMargin, maxY)
	if manager, ok := ctx.UIManager.(*Manager); ok {
		for attempts := 0; attempts < len(manager.overlays); attempts++ {
			occupied := false
			for _, root := range manager.overlays {
				other, ok := root.(*positionedOverlay)
				if ok && root != w.placed && other.raiseOnPress && other.x == x && other.y == y {
					occupied = true
					break
				}
			}
			if !occupied {
				break
			}
			x += ROWindowTitleHeight
			y += ROWindowTitleHeight
			if x > maxX {
				x = windowScreenMargin
			}
			if y > maxY {
				y = windowScreenMargin
			}
		}
	}
	w.positioned = true
	w.setPosition(ctx, x, y)
}

func (w *Window) setOpacity(opacity float32) {
	changed := w.opacity != opacity
	w.opacity = opacity
	if w.titleHeight <= 0 && w.dragBounds.IsEmpty() {
		return
	}
	box, _ := w.content.(*primitives.BoxWidget)
	if frame, ok := w.content.(*windowFrame); ok {
		// As before tokens, the Window background (or the theme body color)
		// replaces a Win Background option once opacity is applied.
		frame.opacity = opacity
		frame.background = w.background
		frame.applyBackground()
		frame.SetNeedsRedraw(true)
	} else if box != nil {
		background := windowBodyColor(opacity)
		if w.background != nil {
			background = *w.background
			background.A *= opacity
		}
		box.Background(background)
		box.SetNeedsRedraw(true)
	}
	if changed {
		if overlay := w.positionedOverlay(); overlay != nil {
			damage := overlay.markFrameDirty()
			invalidateWindowRect(w.ctx, damage)
		} else if w.placed != nil {
			markNeedsRedraw(w.placed)
			invalidateWindowRect(w.ctx, windowFrameRect(w.x, w.y, w.width, w.height))
		}
	}
}

func (w *Window) Widget() widget.Widget {
	if w == nil || !w.open || w.content == nil {
		return nil
	}
	if w.placed == nil {
		w.placed = positionedWidget(w.content, w.x, w.y, w.width, w.height)
		if overlay := w.positionedOverlay(); overlay != nil {
			overlay.raiseOnPress = true
		}
	} else if overlay, ok := w.placed.(*positionedOverlay); ok {
		overlay.setFrame(w.x, w.y, w.width, w.height)
	}
	w.positionedOverlay().closeOnEsc = w.CloseOnEsc
	return w.placed
}

func topEscapeOverlay(ctx client.Context) widget.Widget {
	if manager, ok := ctx.UIManager.(interface{ TopEscapeOverlay() widget.Widget }); ok {
		return manager.TopEscapeOverlay()
	}
	return nil
}

func (w *Window) escapePressed(ctx client.Context) bool {
	if ctx.Input == nil || !ctx.Input.JustPressed(input.KeyEscape) {
		return false
	}
	top := topEscapeOverlay(ctx)
	return top == nil || top == w.published
}

func releaseWindowFocus(ctx client.Context, root widget.Widget) {
	if root == nil {
		return
	}
	if focus, ok := root.(interface{ SetFocused(bool) }); ok {
		if wc := windowWidgetContext(ctx); wc != nil {
			wc.ReleaseFocus(root)
		}
		focus.SetFocused(false)
	}
	for _, child := range root.Children() {
		releaseWindowFocus(ctx, child)
	}
}

func (w *Window) setPosition(ctx client.Context, x, y int) {
	if w.x == x && w.y == y {
		return
	}
	oldX, oldY := w.x, w.y
	w.x, w.y = x, y
	if overlay := w.positionedOverlay(); overlay != nil {
		damage := overlay.setFrame(x, y, w.width, w.height)
		invalidateWindowRect(ctx, damage)
		return
	}
	w.placed = nil
	damage := windowFrameRect(oldX, oldY, w.width, w.height).Union(windowFrameRect(x, y, w.width, w.height)).Expand(windowDirtyPadding)
	invalidateWindowRect(ctx, damage)
}

func (w *Window) keepOnScreen(ctx client.Context) {
	screenW, screenH := ctx.ScreenSize()
	x := clampWindowInt(w.x, windowScreenMargin, maxInt(windowScreenMargin, screenW-w.width-windowScreenMargin))
	y := clampWindowInt(w.y, windowScreenMargin, maxInt(windowScreenMargin, screenH-w.height-windowScreenMargin))
	w.setPosition(ctx, x, y)
}

func (w *Window) Dragging() bool { return w.dragging }

// pointerWithinDragGrace reports whether the pointer is still inside the
// distance that keeps a press a click. Past that distance the window drags.
func pointerWithinDragGrace(x0, y0, x1, y1 int) bool {
	dx := x1 - x0
	if dx < 0 {
		dx = -dx
	}
	dy := y1 - y0
	if dy < 0 {
		dy = -dy
	}
	return dx < windowDragSlop && dy < windowDragSlop
}

func (w *Window) SavedPosition() config.WindowPosition {
	if !w.userMoved && !w.userSized {
		return config.WindowPosition{}
	}
	pos := config.WindowPosition{X: w.x, Y: w.y, Set: true}
	if w.userSized {
		pos.Width, pos.Height = w.width, w.height
	}
	return pos
}

// RestorePosition also works before a closed window has been initialized.
// Open clamps the saved coordinates once the window's dimensions are known.
func (w *Window) RestorePosition(ctx client.Context, position config.WindowPosition) {
	if !position.Set {
		return
	}
	if position.Width > 0 && position.Height > 0 {
		if w.width == 0 {
			*w = NewWindow(position.Width, position.Height)
		}
		w.rememberSize(position.Width, position.Height)
	}
	w.userMoved, w.positioned = true, true
	w.setPosition(ctx, position.X, position.Y)
	if w.IsOpen() {
		w.keepOnScreen(ctx)
	}
	w.Publish(ctx)
}

func (w *Window) setDragPosition(ctx client.Context, x, y int) {
	if !w.dragLayer {
		w.setPosition(ctx, x, y)
		return
	}
	if w.x == x && w.y == y {
		return
	}
	overlay := w.positionedOverlay()
	if overlay == nil {
		w.dragLayer = false
		w.setPosition(ctx, x, y)
		return
	}
	w.x, w.y = x, y
	overlay.setFrameQuiet(x, y, w.width, w.height)
	if app, ok := ctx.UIApp.(windowDragLayerUIApp); ok {
		app.MoveWindowDragLayer(overlay, w.dragLayerRect())
	}
}

func (w *Window) dragLayerRect() geometry.Rect {
	return windowFrameRect(w.x, w.y, w.width, w.height+maxInt(0, w.dragBottom))
}

func (w *Window) positionedOverlay() *positionedOverlay {
	overlay, _ := w.placed.(*positionedOverlay)
	return overlay
}

func (w *Window) titleButtonHit(x, y int) bool {
	if w.titleHeight <= 0 || w.width <= 0 || w.titleButtons == 0 {
		return false
	}
	controlsWidth := w.titleButtons*windowTitleButtonSize + (w.titleButtons-1)*windowTitleButtonGap
	left := w.x + w.width - windowTitleButtonPadR - controlsWidth
	top := w.y + (w.titleHeight-windowTitleButtonSize)/2
	return pointInRect(x, y, left, top, controlsWidth, windowTitleButtonSize)
}

func (w *Window) beginDragLayer(ctx client.Context) {
	if w.dragLayer {
		return
	}
	overlay := w.positionedOverlay()
	if overlay == nil {
		if root := w.Widget(); root != nil {
			overlay, _ = root.(*positionedOverlay)
		}
	}
	if overlay == nil {
		return
	}
	app, ok := ctx.UIApp.(windowDragLayerUIApp)
	if !ok || !app.BeginWindowDragLayer(overlay, w.dragLayerRect()) {
		return
	}
	w.dragLayer = true
	overlay.hidden = true
	damage := overlay.markFrameDirty()
	invalidateWindowRect(ctx, damage)
}

func (w *Window) endDragLayer(ctx client.Context) {
	w.finishDragLayer(ctx, false)
}

func (w *Window) cancelDragLayer(ctx client.Context) {
	w.finishDragLayer(ctx, true)
}

func (w *Window) finishDragLayer(ctx client.Context, cancel bool) {
	if !w.dragLayer {
		return
	}
	overlay := w.positionedOverlay()
	if overlay == nil {
		w.dragLayer = false
		return
	}
	if app, ok := ctx.UIApp.(windowDragLayerUIApp); ok {
		if cancel {
			app.CancelWindowDragLayer(overlay)
		} else {
			app.EndWindowDragLayer(overlay)
		}
	}
	w.dragLayer = false
	overlay.hidden = false
	damage := overlay.markFrameDirty()
	invalidateWindowRect(ctx, damage)
}

type rectInvalidatingUIApp interface {
	InvalidateRect(geometry.Rect)
}

type layoutInvalidatingUIApp interface {
	InvalidateLayout()
}

type widgetContextUIApp interface {
	WidgetContext() widget.Context
}

type windowDragLayerUIApp interface {
	BeginWindowDragLayer(token any, rect geometry.Rect) bool
	MoveWindowDragLayer(token any, rect geometry.Rect)
	EndWindowDragLayer(token any)
	CancelWindowDragLayer(token any)
}

type windowDragStateUIApp interface {
	WindowDragActive() bool
}

func windowDragActive(ctx client.Context) bool {
	app, ok := ctx.UIApp.(windowDragStateUIApp)
	return ok && app.WindowDragActive()
}

func invalidateWindowRect(ctx client.Context, rect geometry.Rect) {
	if ctx.UIApp == nil || rect.IsEmpty() {
		return
	}
	if app, ok := ctx.UIApp.(rectInvalidatingUIApp); ok {
		app.InvalidateRect(rect)
		return
	}
	ctx.UIApp.Invalidate()
}

func invalidateWindowLayout(ctx client.Context) {
	if ctx.UIApp == nil {
		return
	}
	if app, ok := ctx.UIApp.(layoutInvalidatingUIApp); ok {
		app.InvalidateLayout()
		return
	}
	ctx.UIApp.Invalidate()
}

func windowWidgetContext(ctx client.Context) widget.Context {
	if app, ok := ctx.UIApp.(widgetContextUIApp); ok {
		return app.WidgetContext()
	}
	return nil
}

func windowFrameRect(x, y, width, height int) geometry.Rect {
	return geometry.NewRect(float32(x), float32(y), float32(width), float32(height))
}

func markNeedsRedraw(root widget.Widget) {
	type redrawSetter interface {
		SetNeedsRedraw(bool)
	}
	if redraw, ok := root.(redrawSetter); ok {
		redraw.SetNeedsRedraw(true)
	}
}

func positionedWidget(content widget.Widget, x, y, width, height int) widget.Widget {
	return newPositionedOverlay(content, x, y, width, height, false)
}

// positionedFixedWidget places a non-window overlay without a resize grip.
// Use it for icon-only elements that must not look or act resizable.
func positionedFixedWidget(content widget.Widget, x, y, width, height int) widget.Widget {
	return newPositionedOverlay(content, x, y, width, height, true)
}

func newPositionedOverlay(content widget.Widget, x, y, width, height int, hideResizeGrip bool) widget.Widget {
	w := &positionedOverlay{
		child:          content,
		x:              x,
		y:              y,
		width:          width,
		height:         height,
		hideResizeGrip: hideResizeGrip,
	}
	w.SetVisible(true)
	w.SetEnabled(true)
	w.SetBounds(windowFrameRect(x, y, width, height))
	if setter, ok := content.(interface{ SetParent(widget.Widget) }); ok {
		setter.SetParent(w)
	}
	return w
}

func overlayHidesResizeGrip(root widget.Widget) bool {
	overlay, ok := root.(*positionedOverlay)
	return ok && overlay.hideResizeGrip
}

func clearPositionedOverlayDamage(root widget.Widget) {
	overlay, ok := root.(*positionedOverlay)
	if !ok {
		return
	}
	overlay.clearDamage()
	overlay.hidden = false
}

type positionedOverlay struct {
	widget.WidgetBase
	child          widget.Widget
	x, y           int
	width, height  int
	damage         geometry.Rect
	hasDamage      bool
	hidden         bool
	raiseOnPress   bool
	closeOnEsc     bool
	contentScale   float32
	hideResizeGrip bool
}

func (w *positionedOverlay) setFrame(x, y, width, height int) geometry.Rect {
	if w.x == x && w.y == y && w.width == width && w.height == height {
		return geometry.Rect{}
	}
	oldFrame := w.frameRect()
	w.x, w.y = x, y
	w.width, w.height = width, height
	newFrame := w.frameRect()
	w.SetBounds(newFrame)
	w.SetScreenOrigin(newFrame.Min)
	return w.markDamage(oldFrame.Union(newFrame))
}

func (w *positionedOverlay) setFrameQuiet(x, y, width, height int) {
	w.x, w.y = x, y
	w.width, w.height = width, height
	frame := w.frameRect()
	w.SetBounds(frame)
	w.SetScreenOrigin(frame.Min)
}

func (w *positionedOverlay) setChild(child widget.Widget, ctx widget.Context) geometry.Rect {
	if w.child == child {
		return w.markFrameDirty()
	}
	if w.child != nil {
		widget.UnmountTree(w.child)
	}
	w.child = child
	if child != nil {
		if setter, ok := child.(interface{ SetParent(widget.Widget) }); ok {
			setter.SetParent(w)
		}
		if ctx != nil {
			widget.MountTree(child, ctx)
		}
	}
	return w.markFrameDirty()
}

func (w *positionedOverlay) markFrameDirty() geometry.Rect {
	return w.markDamage(w.frameRect())
}

func (w *positionedOverlay) markDamage(rect geometry.Rect) geometry.Rect {
	if rect.IsEmpty() {
		return geometry.Rect{}
	}
	rect = rect.Expand(windowDirtyPadding)
	if w.hasDamage && !w.damage.IsEmpty() {
		w.damage = w.damage.Union(rect)
	} else {
		w.damage = rect
	}
	w.hasDamage = true
	w.MarkRedrawLocal()
	return rect
}

func (w *positionedOverlay) frameRect() geometry.Rect {
	return windowFrameRect(w.x, w.y, w.width, w.height)
}

func (w *positionedOverlay) ScreenBounds() geometry.Rect {
	if w.hasDamage && !w.damage.IsEmpty() {
		return w.damage
	}
	return w.WidgetBase.ScreenBounds()
}

func (w *positionedOverlay) clearDamage() {
	w.damage = geometry.Rect{}
	w.hasDamage = false
}

func (w *positionedOverlay) Layout(ctx widget.Context, _ geometry.Constraints) geometry.Size {
	size := geometry.Sz(float32(w.width), float32(w.height))
	w.SetBounds(geometry.NewRect(float32(w.x), float32(w.y), size.Width, size.Height))
	if w.child != nil {
		withContentScale(w.contentScale, func() {
			w.child.Layout(ctx, geometry.Tight(size))
		})
		if setter, ok := w.child.(interface{ SetBounds(geometry.Rect) }); ok {
			setter.SetBounds(geometry.FromPointSize(geometry.Point{}, size))
		}
	}
	return size
}

// deliverTopmostPointer gives a pointer event to the front-most widget that
// covers the point and to no widget underneath it. A layout box that does not
// handle the event itself still forwards to its own top child; a sibling
// behind that child does not see the event even when the front child returns
// false.
func deliverTopmostPointer(ctx widget.Context, w widget.Widget, e event.Event) bool {
	if w == nil {
		return false
	}
	position, ok := pointerPosition(e)
	if !ok {
		return w.Event(ctx, e)
	}
	kids := w.Children()
	if len(kids) == 0 {
		return w.Event(ctx, e)
	}
	origin := geometry.Point{}
	if bounds, ok := w.(interface{ Bounds() geometry.Rect }); ok {
		origin = bounds.Bounds().Min
	}
	localPos := position.Sub(origin)
	local := e
	if localPos != position {
		local = retargetPointer(e, localPos)
	}
	for i := len(kids) - 1; i >= 0; i-- {
		child := kids[i]
		if bw, ok := child.(interface{ Bounds() geometry.Rect }); ok && !bw.Bounds().Contains(localPos) {
			continue
		}
		// A control handles its own click. Only a plain layout box is walked,
		// so a button with a label child still receives the event.
		if _, layout := child.(*primitives.BoxWidget); layout {
			deliverTopmostPointer(ctx, child, local)
			return true
		}
		child.Event(ctx, local)
		return true
	}
	return w.Event(ctx, local)
}

func pointerPosition(e event.Event) (geometry.Point, bool) {
	switch ev := e.(type) {
	case *event.MouseEvent:
		return ev.Position, true
	case *event.WheelEvent:
		return ev.Position, true
	default:
		return geometry.Point{}, false
	}
}

func retargetPointer(e event.Event, position geometry.Point) event.Event {
	switch ev := e.(type) {
	case *event.MouseEvent:
		local := *ev
		local.Position = position
		return &local
	case *event.WheelEvent:
		local := *ev
		local.Position = position
		return &local
	default:
		return e
	}
}

func (w *positionedOverlay) Draw(ctx widget.Context, canvas widget.Canvas) {
	defer w.clearDamage()
	if !w.IsVisible() || w.hidden || w.child == nil {
		return
	}
	canvas.PushTransform(w.Bounds().Min)
	widget.StampScreenOrigin(w.child, canvas)
	if w.hasDamage {
		widget.ClearRedrawInTree(w.child)
	}
	withContentScale(w.contentScale, func() {
		widget.DrawChild(w.child, ctx, canvas)
	})
	if !w.hideResizeGrip {
		drawWindowResizeGrip(canvas, w.width, w.height)
	}
	canvas.PopTransform()
}

func (w *positionedOverlay) Event(ctx widget.Context, e event.Event) bool {
	if !w.IsVisible() || !w.IsEnabled() || w.hidden || w.child == nil {
		return false
	}
	switch ev := e.(type) {
	case *event.MouseEvent:
		if !w.Bounds().Contains(ev.Position) {
			return false
		}
		local := *ev
		local.Position = ev.Position.Sub(w.Bounds().Min)
		deliverTopmostPointer(ctx, w.child, &local)
		return true
	case *event.WheelEvent:
		if !w.Bounds().Contains(ev.Position) {
			return false
		}
		local := *ev
		local.Position = ev.Position.Sub(w.Bounds().Min)
		deliverTopmostPointer(ctx, w.child, &local)
		return true
	default:
		return w.child.Event(ctx, e)
	}
}

func (w *positionedOverlay) Children() []widget.Widget {
	if w.hidden || w.hasDamage || w.child == nil {
		return nil
	}
	return []widget.Widget{w.child}
}

func centeredWindowRect(ctx client.Context, width, height int) (int, int, int, int) {
	screenW, screenH := ctx.ScreenSize()
	x := (screenW - width) / 2
	y := (screenH - height) / 2
	if x < windowScreenMargin {
		x = windowScreenMargin
	}
	if y < windowScreenMargin {
		y = windowScreenMargin
	}
	return x, y, width, height
}

func clampWindowInt(value, low, high int) int {
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}
