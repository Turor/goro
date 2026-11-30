package login

import (
	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/config"
	"github.com/kivutar/goro/glog"
	"github.com/kivutar/goro/res"
	gameui "github.com/kivutar/goro/ui"
)

func (m *Screen) updateAccountInput(ctx client.Context) {
	m.updateAccountWindow(ctx)
	if m.serviceWindow != nil {
		window := m.serviceWindow
		window.Update(ctx)
		if m.serviceWindow == window {
			window.Publish(ctx)
		}
		return
	}
	if m.loginWindow != nil {
		m.loginWindow.Update(ctx)
		m.loginWindow.Publish(ctx)
	}
}

func (m *Screen) updateAccountWindow(ctx client.Context) {
	switch m.accountStep {
	case loginAccountConnection:
		if len(loginConnections(ctx)) > 1 && !ctx.Config.Login.AutoLogin {
			m.updateLoginServerWindow(ctx)
			return
		}
	case loginAccountCharacterService:
		m.updateCharacterServiceWindow(ctx)
		return
	case loginAccountCharacterConnecting:
		return
	}
	if m.accountStep == loginAccountConnection {
		if len(loginConnections(ctx)) == 0 {
			m.status = "no login servers discovered"
		} else {
			m.status = "enter account credentials"
		}
	}
	m.accountStep = loginAccountCredentials
	m.updateLoginWindow(ctx)
}

func (m *Screen) updateLoginWindow(ctx client.Context) {
	if ctx.Config.Headless {
		return
	}
	if m.loginWindow == nil {
		m.loginWindow = gameui.NewLoginWindow(ctx, m.username, m.password, m.keepID, m.rememberPassword, gameui.LoginWindowCallbacks{
			OnSubmit: func() {
				m.username = m.loginWindow.Username
				m.password = m.loginWindow.Password
				m.keepID = m.loginWindow.KeepID
				m.rememberPassword = m.loginWindow.RememberPassword
				m.saveLoginIdentity(ctx)
				if conn, ok := m.selectedLoginConnection(ctx); ok {
					m.connectAndMaybeLogin(ctx, conn, true)
				}
			},
			OnRememberPassword: func(remember bool) {
				m.rememberPassword = remember
				if remember {
					m.keepID = true
					return
				}
				m.deleteSavedPassword(ctx, m.loginWindow.Username)
			},
		})
		m.loginWindow.Publish(ctx)
		return
	}
	m.loginWindow.SetContext(ctx)
	m.username = m.loginWindow.Username
	m.password = m.loginWindow.Password
	m.keepID = m.loginWindow.KeepID
	m.rememberPassword = m.loginWindow.RememberPassword
	m.loginWindow.Publish(ctx)
}

func (m *Screen) saveLoginIdentity(ctx client.Context) {
	if m.rememberPassword {
		m.keepID = true
	}
	previous := ""
	if ctx.Session != nil {
		previous = ctx.Session.SavedUsername
	}
	if ctx.Session != nil {
		ctx.Session.KeepLoginID = m.keepID
		ctx.Session.RememberPassword = m.keepID && m.rememberPassword
		ctx.Session.SavedUsername = ""
		if m.keepID {
			ctx.Session.SavedUsername = m.username
		}
	}
	if _, err := ctx.Config.SaveLoginIdentity(m.username, m.keepID, m.rememberPassword); err != nil {
		glog.Warnf("login ID save failed: %v", err)
	}
	server := m.loginServerKey(ctx)
	if previous != "" && previous != m.username {
		if err := ctx.Config.DeleteLoginPassword(server, previous); err != nil {
			glog.Warnf("login password delete failed: %v", err)
		}
	}
	if m.rememberPassword && m.username != "" {
		if err := ctx.Config.SaveLoginPassword(server, m.username, m.password); err != nil {
			glog.Warnf("login password save failed: %v", err)
		} else {
			m.usedSavedPassword = true
		}
		return
	}
	m.deleteSavedPassword(ctx, m.username)
	m.usedSavedPassword = false
}

func (m *Screen) deleteSavedPassword(ctx client.Context, username string) {
	if username == "" {
		username = m.username
	}
	if err := ctx.Config.DeleteLoginPassword(m.loginServerKey(ctx), username); err != nil {
		glog.Warnf("login password delete failed: %v", err)
	}
	if _, err := ctx.Config.SaveLoginPasswordPref(false); err != nil {
		glog.Warnf("login password preference save failed: %v", err)
	}
	if ctx.Session != nil {
		ctx.Session.RememberPassword = false
	}
	m.rememberPassword = false
	m.usedSavedPassword = false
	if m.loginWindow != nil {
		m.loginWindow.RememberPassword = false
	}
}

func (m *Screen) loginServerKey(ctx client.Context) string {
	if conn, ok := m.selectedLoginConnection(ctx); ok {
		return config.LoginServerKey(conn.Display, conn.Address, conn.Port)
	}
	return config.LoginServerKey("", "", 0)
}

func (m *Screen) loadSavedPassword(ctx client.Context) {
	if m.password != "" || !m.rememberPassword || m.username == "" {
		return
	}
	saved, err := ctx.Config.SavedLoginPassword(m.loginServerKey(ctx), m.username)
	if err != nil {
		glog.Warnf("login password load failed: %v", err)
		return
	}
	if saved == "" {
		return
	}
	m.password = saved
	m.usedSavedPassword = true
}

func (m *Screen) clearSavedPasswordAfterFailedLogin(ctx client.Context) {
	if !m.usedSavedPassword && !m.rememberPassword {
		return
	}
	m.deleteSavedPassword(ctx, m.username)
}

func (m *Screen) selectedLoginConnection(ctx client.Context) (res.Connection, bool) {
	connections := loginConnections(ctx)
	if len(connections) == 0 {
		return res.Connection{}, false
	}
	if m.selectedLoginServer < 0 || m.selectedLoginServer >= len(connections) {
		m.selectedLoginServer = 0
	}
	return connections[m.selectedLoginServer], true
}

func loginConnections(ctx client.Context) []res.Connection {
	if ctx.Resources == nil {
		return nil
	}
	return ctx.Resources.ClientInfo.Connections
}
