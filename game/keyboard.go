package game

import (
	"github.com/gogpu/gpucontext"
	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/game/actors"
	"github.com/kivutar/goro/game/scene"
	"github.com/kivutar/goro/input"
	worldstate "github.com/kivutar/goro/world"
)

// HandleKeyPress gives gameplay input handlers a chance to consume a press
// before default UI dispatch. Focused chat, forms and modals retain priority.
func (m *WorldMode) HandleKeyPress(ctx client.Context, code input.KeyCode) {
	if m.uiInputSuspended() || m.ui.KeyboardShortcutsBlocked(ctx) {
		return
	}
	m.botKeyPress(ctx, code)
}

// gameplayKeysAvailable is true when sit, stand, and keyboard attack may run.
// Focused chat, forms, and modifiers leave those keys to typing or shortcuts.
func (m *WorldMode) gameplayKeysAvailable(ctx client.Context) bool {
	if ctx.Input == nil || scene.PlayerIsDead(ctx) || m.ui.keyboardInputBlocked(ctx) {
		return false
	}
	return !gameplayModifierDown(ctx.Input)
}

func gameplayModifierDown(in *input.State) bool {
	return in != nil && (in.Pressed(input.KeyAlt) || in.Pressed(input.KeyCtrl) ||
		in.KeyCodeDown(gpucontext.KeyLeftSuper) || in.KeyCodeDown(gpucontext.KeyRightSuper))
}

// gameplayActionKey reports whether code is a core sit or attack binding that
// should not start a chat line. Battle Mode keeps Z and X as the first hotbar
// row, so those two only bind when Battle Mode is off. Insert always sits.
func (m *WorldMode) gameplayActionKey(ctx client.Context, code input.KeyCode) bool {
	switch code {
	case gpucontext.KeyInsert:
		return true
	case gpucontext.KeyX, gpucontext.KeyZ:
		return ctx.Session == nil || !ctx.Session.BattleMode
	default:
		return false
	}
}

// handleGameplayKeys binds Insert and X to sit/stand and Z to attack the
// current target. It runs after window shortcuts and the hotbar, and only
// when chat is not focused. Keys are consumed even when the action is a
// no-op so they cannot fall through to typing.
func (m *WorldMode) handleGameplayKeys(ctx client.Context) bool {
	if !m.gameplayKeysAvailable(ctx) {
		return false
	}
	if ctx.Input.ConsumeKeyCodePress(gpucontext.KeyInsert) || ctx.Input.ConsumeKeyCodePress(gpucontext.KeyX) {
		m.toggleSitStandFromInput(ctx)
		return true
	}
	if ctx.Input.ConsumeKeyCodePress(gpucontext.KeyZ) {
		m.requestKeyboardAttack(ctx)
		return true
	}
	return false
}

func (m *WorldMode) toggleSitStandFromInput(ctx client.Context) {
	sit := true
	if ctx.World != nil && ctx.World.Player.Sitting {
		sit = false
	}
	_ = client.SetSitting(ctx, sit)
}

// requestKeyboardAttack starts the same continuous attack the mouse uses with
// /nc or Ctrl held. "Targeted" means the last attack-focused actor: a left-
// clicked attack target (attackFocusID, or lastAttackTargetID after a walk
// cancelled the focus marker), or the WASD script highlight from Tab cycling.
// There is no fallback to the nearest monster; a missing, dead, stealthed, or
// otherwise unattackable actor is a no-op.
func (m *WorldMode) requestKeyboardAttack(ctx client.Context) {
	if ctx.World == nil || ctx.World.Player.Sitting {
		return
	}
	actor, ok := m.targetedAttackActor(ctx)
	if !ok {
		return
	}
	m.requestAttack(ctx, actor, "key")
}

func (m *WorldMode) targetedAttackActor(ctx client.Context) (worldstate.Actor, bool) {
	if ctx.World == nil {
		return worldstate.Actor{}, false
	}
	for _, id := range []uint32{m.attackFocusID, m.lastAttackTargetID, m.scriptHighlight.id} {
		if actor, ok := m.attackableTarget(ctx, id); ok {
			return actor, true
		}
	}
	return worldstate.Actor{}, false
}

func (m *WorldMode) attackableTarget(ctx client.Context, id uint32) (worldstate.Actor, bool) {
	if id == 0 || ctx.World == nil {
		return worldstate.Actor{}, false
	}
	actor, ok := ctx.World.Actors[id]
	if !ok {
		return worldstate.Actor{}, false
	}
	if _, dead := m.actorSystem.ActorDeaths[id]; dead || !actors.ActorCanBeAttackClicked(ctx, actor) {
		return worldstate.Actor{}, false
	}
	return actor, true
}

func (m *WorldMode) rememberAttackTarget(id uint32) {
	if id != 0 {
		m.lastAttackTargetID = id
	}
}

func (m *WorldMode) forgetAttackTarget(id uint32) {
	if id == 0 || m.lastAttackTargetID == id {
		m.lastAttackTargetID = 0
	}
	if id == 0 || m.attackFocusID == id {
		m.clearAttackFocus()
	}
}

func altHeld(in *input.State) bool {
	return in != nil && in.Pressed(input.KeyAlt)
}
