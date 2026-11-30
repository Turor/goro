package ui

import (
	"github.com/gogpu/ui/core/checkbox"
	"github.com/gogpu/ui/core/textfield"
	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/ui/rotheme"
)

type loginWindowLayout struct {
	X, Y, W, H int
}

type LoginWindowCallbacks struct {
	OnSubmit           func()
	OnRememberPassword func(remember bool)
}

type LoginWindow struct {
	Username         string
	Password         string
	KeepID           bool
	RememberPassword bool

	Window
	layout    loginWindowLayout
	callbacks LoginWindowCallbacks
	user      *textfield.Widget
	password  *textfield.Widget
	keep      *checkbox.Widget
	remember  *checkbox.Widget
}

func NewLoginWindow(ctx client.Context, username, password string, keepID, rememberPassword bool, callbacks LoginWindowCallbacks) *LoginWindow {
	if rememberPassword {
		keepID = true
	}
	layout := loginWindowLayoutForContext(ctx)
	w := &LoginWindow{
		Username:         username,
		Password:         password,
		KeepID:           keepID,
		RememberPassword: rememberPassword,
		layout:           layout,
		callbacks:        callbacks,
	}
	w.Window = NewWindow(layout.W, layout.H)
	w.OpenAt(layout.X, layout.Y, w.widgetTree())
	w.OnLayoutReload(w.reloadForLayout)
	w.restoreFocus(ctx)
	return w
}

func (w *LoginWindow) reloadForLayout() {
	w.layout.W, w.layout.H = loginWindowSize()
	w.SetSize(w.layout.W, w.layout.H)
	w.SetContent(w.widgetTree())
	w.restoreFocus(w.ctx)
}

func (w *LoginWindow) SetContext(ctx client.Context) {
	if w == nil {
		return
	}
	layout := loginWindowLayoutForContext(ctx)
	sameLayout := loginWindowLayoutEqual(w.layout, layout)
	w.layout = layout
	w.SetAutoPosition(layout.X, layout.Y)
	w.SetSize(layout.W, layout.H)
	if sameLayout {
		return
	}
	w.SetContent(w.widgetTree())
	w.restoreFocus(ctx)
}

func (w *LoginWindow) Update(ctx client.Context) bool {
	if w == nil {
		return false
	}
	return w.Window.Update(ctx)
}

// Credential entry still uses the platform keyboard. Directional navigation
// selects the field, and confirmation uses the same submission as Enter.
func (w *LoginWindow) Control(ctx client.Context, action string) bool {
	if w == nil || !w.IsOpen() {
		return false
	}
	switch action {
	case "up", "down":
		field := w.user
		if action == "down" {
			field = w.password
		}
		if wc := windowWidgetContext(ctx); wc != nil {
			wc.RequestFocus(field)
		} else {
			w.user.SetFocused(false)
			w.password.SetFocused(false)
			w.keep.SetFocused(false)
			if w.remember != nil {
				w.remember.SetFocused(false)
			}
			field.SetFocused(true)
		}
	case "confirm":
		if w.callbacks.OnSubmit != nil {
			w.callbacks.OnSubmit()
		}
	}
	return true
}

func (w *LoginWindow) restoreFocus(ctx client.Context) {
	if wc := windowWidgetContext(ctx); wc != nil {
		// Register the initial/rebuilt field with the focus manager too, so
		// Tab advances from it instead of selecting it a second time.
		if w.user.IsFocused() {
			wc.RequestFocus(w.user)
		} else if w.password.IsFocused() {
			wc.RequestFocus(w.password)
		} else if w.keep != nil && w.keep.IsFocused() {
			wc.RequestFocus(w.keep)
		} else if w.remember != nil && w.remember.IsFocused() {
			wc.RequestFocus(w.remember)
		}
	}
}

func (w *LoginWindow) SetRememberPassword(remember bool) {
	w.RememberPassword = remember
	if remember {
		w.KeepID = true
		return
	}
	if w.callbacks.OnRememberPassword != nil {
		w.callbacks.OnRememberPassword(false)
	}
}

func (w *LoginWindow) SetKeepID(keep bool) {
	w.KeepID = keep
	if !keep && w.RememberPassword {
		w.SetRememberPassword(false)
	}
}

func (w *LoginWindow) widgetTree() widget.Widget {
	submit := func() {
		if w.callbacks.OnSubmit != nil {
			w.callbacks.OnSubmit()
		}
	}
	userFocused, passwordFocused, keepFocused, rememberFocused := w.fieldFocus()
	username, passwordValue := w.fieldValues()
	user := rotheme.TextField(
		username,
		textfield.TypeText,
		func(v string) {
			w.Username = v
		},
		func(string) { submit() },
	)
	user.SetFocused(userFocused)
	password := rotheme.TextField(
		passwordValue,
		textfield.TypePassword,
		func(v string) {
			w.Password = v
		},
		func(string) { submit() },
	)
	password.SetFocused(passwordFocused)
	w.user = user
	w.password = password
	w.keep = rotheme.Checkbox(
		checkbox.LabelOpt("Keep"),
		checkbox.CheckedFn(func() bool { return w.KeepID }),
		checkbox.OnToggle(w.SetKeepID),
	)
	w.keep.SetFocused(keepFocused)
	w.remember = rotheme.Checkbox(
		checkbox.LabelOpt("Remember password"),
		checkbox.CheckedFn(func() bool { return w.RememberPassword }),
		checkbox.OnToggle(w.SetRememberPassword),
	)
	w.remember.SetFocused(rememberFocused)
	labelW := float32(loginWindowLabelW)
	fieldW := float32(w.layout.W - loginWindowFormLeftPad - loginWindowFormRightPad - loginWindowLabelW - loginWindowLabelGap)
	fieldH := float32(loginWindowFieldH)
	return Win(
		Title("Login"),
		CloseButton(false),
		Size(float32(w.layout.W), float32(w.layout.H)),
		Content(
			primitives.Box(
				primitives.HBox(
					primitives.Box(
						rotheme.Label("Account").
							Align(widget.TextAlignRight).
							LineHeight(fieldH/rotheme.Default.Typography.TextSize),
					).
						CrossAlign(primitives.CrossAxisStretch).
						Width(labelW).
						Height(fieldH),
					primitives.Box(user).
						Width(fieldW).
						Height(fieldH),
				).
					CrossAlign(primitives.CrossAxisCenter).
					Gap(float32(loginWindowLabelGap)),
				primitives.HBox(
					primitives.Box(
						rotheme.Label("Password").
							Align(widget.TextAlignRight).
							LineHeight(fieldH/rotheme.Default.Typography.TextSize),
					).
						CrossAlign(primitives.CrossAxisStretch).
						Width(labelW).
						Height(fieldH),
					primitives.Box(password).
						Width(fieldW).
						Height(fieldH),
				).
					CrossAlign(primitives.CrossAxisCenter).
					Gap(float32(loginWindowLabelGap)),
				primitives.HBox(
					primitives.Box().Width(labelW),
					primitives.Box(w.keep).Width(float32(loginWindowKeepW)).Height(fieldH),
					primitives.Box(w.remember).Width(float32(loginWindowRememberW)).Height(fieldH),
				).
					CrossAlign(primitives.CrossAxisCenter).
					Gap(float32(loginWindowKeepGap)),
			).
				PaddingTop(float32(loginWindowFormTopPad)).
				PaddingLeft(float32(loginWindowFormLeftPad)).
				PaddingRight(float32(loginWindowFormRightPad)).
				Gap(float32(loginWindowFieldGap)),
		),
		Footer(
			primitives.Expanded(primitives.Box()),
			rotheme.Button("Login", submit),
		),
	)
}

func (w *LoginWindow) fieldFocus() (bool, bool, bool, bool) {
	if w.user == nil && w.password == nil {
		return w.Username == "", w.Username != "", false, false
	}
	userFocused := w.user != nil && w.user.IsFocused()
	passwordFocused := w.password != nil && w.password.IsFocused()
	keepFocused := w.keep != nil && w.keep.IsFocused()
	rememberFocused := w.remember != nil && w.remember.IsFocused()
	if !userFocused && !passwordFocused && !keepFocused && !rememberFocused {
		return w.Username == "", w.Username != "", false, false
	}
	return userFocused, passwordFocused, keepFocused, rememberFocused
}

func (w *LoginWindow) fieldValues() (string, string) {
	username, password := w.Username, w.Password
	if w.user != nil {
		username = w.user.Text()
	}
	if w.password != nil {
		password = w.password.Text()
	}
	return username, password
}

func loginWindowLayoutEqual(a, b loginWindowLayout) bool {
	return a.W == b.W &&
		a.H == b.H &&
		a.X == b.X &&
		a.Y == b.Y
}

func loginWindowLayoutForContext(ctx client.Context) loginWindowLayout {
	width, height := ctx.ScreenSize()
	w, h := loginWindowSize()
	x := (width - w) / 2
	y := (height*2)/3 - h/2
	if y < loginWindowBiasMinY {
		y = (height - h) / 2
	}
	if x < loginWindowScreenMargin {
		x = loginWindowScreenMargin
	}
	if y < loginWindowScreenMargin {
		y = loginWindowScreenMargin
	}
	return loginWindowLayout{X: x, Y: y, W: w, H: h}
}

func loginWindowSize() (int, int) {
	return loginWindowW, ROWindowTitleHeight + loginWindowFormTopPad + loginWindowFieldH*3 + loginWindowFieldGap*2 + loginWindowBottomPad + ROWindowFooterHeight
}
