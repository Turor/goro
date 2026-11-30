package game

import (
	"testing"

	"github.com/gogpu/gpucontext"
)

// A shown hotbar row owns its keys until chat is focused: the press must not
// start a chat line. Hidden rows and focused chat leave typing alone.
func TestShownHotbarRowKeysDoNotStartChat(t *testing.T) {
	ctx := chatShortcutTestContext(t)
	m := NewWorldMode()
	if m.PrepareTextInput(ctx, gpucontext.KeyQ) || !m.ui.console.Active() {
		t.Fatal("with one row, Q should start typing in chat")
	}
	m = NewWorldMode()
	m.ui.shortcutBar.SetVisibleRows(ctx, 3)
	if !m.PrepareTextInput(ctx, gpucontext.KeyQ) || m.ui.console.Active() {
		t.Fatal("a shown Q row still started typing in chat")
	}
	if !m.PrepareTextInput(ctx, gpucontext.Key5) || m.ui.console.Active() {
		t.Fatal("a shown number row still started typing in chat")
	}
	if m.PrepareTextInput(ctx, gpucontext.KeyA) || !m.ui.console.Active() {
		t.Fatal("the hidden A row should still type into chat")
	}
	// Once chat has focus every key types, including bound row keys.
	if m.PrepareTextInput(ctx, gpucontext.KeyQ) {
		t.Fatal("focused chat lost a bound row key")
	}
}
