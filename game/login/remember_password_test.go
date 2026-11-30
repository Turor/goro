package login

import (
	"testing"

	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/widget"
	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/config"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/res"
	"github.com/kivutar/goro/session"
)

func rememberTestContext(t *testing.T) client.Context {
	t.Helper()
	config.UseMemoryLoginPasswordStore(t)
	args := []string{"--data-dir", t.TempDir()}
	cfg, err := config.LoadConfig(args)
	if err != nil {
		t.Fatal(err)
	}
	return client.Context{Config: cfg, Session: session.New(), Resources: &res.Manager{}, ScreenW: 800, ScreenH: 600}
}

func submitLogin(t *testing.T, mode *Screen) {
	t.Helper()
	if mode.loginWindow == nil || !mode.loginWindow.Widget().Event(widget.NewContext(), event.NewKeyEvent(event.KeyPress, event.KeyEnter, 0, event.ModNone)) {
		t.Fatal("login field did not handle Enter")
	}
}

func TestLoginSubmissionRemembersPasswordOutsideINI(t *testing.T) {
	ctx := rememberTestContext(t)
	args := []string{"--config", ctx.Config.ConfigPath}
	mode := New(Bindings{})
	mode.username, mode.password = "hero", "secret-pass"
	mode.keepID, mode.rememberPassword = true, true
	mode.updateLoginWindow(ctx)
	submitLogin(t, mode)

	cfg, err := config.LoadConfig(args)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Login.KeepID || !cfg.Login.KeepPassword || cfg.Login.SavedUsername != "hero" || cfg.Login.Password != "" {
		t.Fatalf("persisted identity leaked a password or dropped flags: %+v", cfg.Login)
	}
	data, err := ctx.Config.SavedLoginPassword(mode.loginServerKey(ctx), "hero")
	if err != nil || data != "secret-pass" {
		t.Fatal("password was not stored in the credential store")
	}

	returned := New(Bindings{})
	returned.Enter(client.Context{Config: cfg, Resources: ctx.Resources, ScreenW: 800, ScreenH: 600})
	if returned.username != "hero" || returned.password != "secret-pass" || !returned.rememberPassword || !returned.keepID {
		t.Fatal("restarting did not prefill the saved account and password")
	}
	if !returned.usedSavedPassword {
		t.Fatal("prefilled password was not marked as a saved credential")
	}
}

func TestUncheckingRememberPasswordDeletesImmediately(t *testing.T) {
	ctx := rememberTestContext(t)
	mode := New(Bindings{})
	mode.username, mode.password = "hero", "secret-pass"
	mode.keepID, mode.rememberPassword = true, true
	mode.updateLoginWindow(ctx)
	submitLogin(t, mode)
	if saved, _ := ctx.Config.SavedLoginPassword(mode.loginServerKey(ctx), "hero"); saved == "" {
		t.Fatal("setup did not store a password")
	}

	mode.loginWindow.SetRememberPassword(false)
	if mode.rememberPassword || mode.loginWindow.RememberPassword {
		t.Fatal("unchecking Remember password did not clear the option")
	}
	if saved, err := ctx.Config.SavedLoginPassword(mode.loginServerKey(ctx), "hero"); err != nil || saved != "" {
		t.Fatal("unchecking Remember password did not delete the stored password")
	}
	if !mode.keepID || !mode.loginWindow.KeepID {
		t.Fatal("unchecking Remember password also forgot the account")
	}
}

func TestUncheckingKeepDeletesStoredPassword(t *testing.T) {
	ctx := rememberTestContext(t)
	mode := New(Bindings{})
	mode.username, mode.password = "hero", "secret-pass"
	mode.keepID, mode.rememberPassword = true, true
	mode.updateLoginWindow(ctx)
	submitLogin(t, mode)

	mode.loginWindow.SetKeepID(false)
	if mode.loginWindow.KeepID || mode.loginWindow.RememberPassword || mode.rememberPassword {
		t.Fatal("unchecking Keep did not also turn off Remember password")
	}
	if saved, err := ctx.Config.SavedLoginPassword(mode.loginServerKey(ctx), "hero"); err != nil || saved != "" {
		t.Fatal("unchecking Keep did not delete the stored password")
	}
}

func TestFailedLoginClearsSavedPassword(t *testing.T) {
	ctx := rememberTestContext(t)
	mode := New(Bindings{})
	mode.username, mode.password = "hero", "secret-pass"
	mode.keepID, mode.rememberPassword = true, true
	mode.usedSavedPassword = true
	mode.updateLoginWindow(ctx)
	if err := ctx.Config.SaveLoginPassword(mode.loginServerKey(ctx), "hero", "secret-pass"); err != nil {
		t.Fatal(err)
	}

	mode.applyAccountRefuseLogin(ctx, network.AccountRefuseLogin{ErrorCode: 1})
	if saved, err := ctx.Config.SavedLoginPassword(mode.loginServerKey(ctx), "hero"); err != nil || saved != "" {
		t.Fatal("a failed login left the saved password in the store")
	}
	if mode.rememberPassword || (mode.loginWindow != nil && mode.loginWindow.RememberPassword) {
		t.Fatal("a failed login left Remember password checked")
	}
	if mode.password != "secret-pass" {
		t.Fatal("a failed login cleared the password field")
	}
	if mode.username != "hero" || !mode.keepID {
		t.Fatal("a failed login forgot the account")
	}
}

func TestRememberPasswordDoesNotOverrideExplicitPassword(t *testing.T) {
	ctx := rememberTestContext(t)
	if err := ctx.Config.SaveLoginPassword("default", "hero", "stored-pass"); err != nil {
		t.Fatal(err)
	}
	ctx.Config.Login.KeepID = true
	ctx.Config.Login.KeepPassword = true
	ctx.Config.Login.SavedUsername = "hero"
	ctx.Config.Login.Password = "cli-pass"
	ctx.Session = nil
	mode := New(Bindings{})
	mode.Enter(ctx)
	if mode.password != "cli-pass" || mode.usedSavedPassword {
		t.Fatal("an explicit password was replaced by the stored secret")
	}
}
