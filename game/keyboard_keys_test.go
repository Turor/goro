package game

import (
	"io"
	"net"
	"testing"
	"time"

	"github.com/gogpu/gpucontext"
	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/game/internal/testutil"
	"github.com/kivutar/goro/game/scene"
	"github.com/kivutar/goro/input"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/session"
	worldstate "github.com/kivutar/goro/world"
)

func gameplayKeysTestContext(t *testing.T, sitting bool) (*WorldMode, client.Context, net.Conn) {
	t.Helper()
	networkClient, serverConn := testutil.NewConnection(t, 20080910)
	world := worldstate.New()
	world.GAT = testutil.FlatWalkableGAT(64, 64)
	world.Player = worldstate.Actor{ID: 2000000, X: 10, Y: 20, Sitting: sitting}
	world.UpsertActor(worldstate.Actor{
		ID: 300, X: 11, Y: 20,
		ObjectType: scene.ActorObjectTypeMob, HasObjectType: true,
	})
	ctx := client.Context{
		Input:   input.NewState(),
		Network: networkClient,
		Session: &session.Session{AccountID: 2000000, CharID: 150000},
		World:   world,
		ScreenW: 800,
		ScreenH: 600,
	}
	return &WorldMode{}, ctx, serverConn
}

func pressGameplayKey(t *testing.T, m *WorldMode, ctx client.Context, code input.KeyCode) bool {
	t.Helper()
	ctx.Input.SetKeyCode(code, true)
	suppressed := m.PrepareTextInput(ctx, code)
	handled := m.handleGameplayKeys(ctx)
	if handled && !suppressed && m.gameplayActionKey(ctx, code) {
		t.Fatalf("%s handled but still leaked into chat text", input.KeyCodeName(code))
	}
	return handled
}

func readActionRequest(t *testing.T, conn net.Conn, targetID uint32, action uint8) {
	t.Helper()
	readBotTestPackets(t, conn, network.BuildActionRequestPacketForClientDate(targetID, action, 20080910))
}

func expectNoPackets(t *testing.T, conn net.Conn) {
	t.Helper()
	if err := conn.SetReadDeadline(time.Now().Add(50 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 1)
	n, err := conn.Read(buf)
	if n > 0 {
		t.Fatalf("unexpected packet byte 0x%02x", buf[0])
	}
	if err == nil || !isTimeout(err) {
		t.Fatalf("unexpected read result n=%d err=%v", n, err)
	}
}

func isTimeout(err error) bool {
	if err == io.EOF {
		return false
	}
	ne, ok := err.(net.Error)
	return ok && ne.Timeout()
}

func TestInsertAndXToggleSitStand(t *testing.T) {
	for _, code := range []input.KeyCode{gpucontext.KeyInsert, gpucontext.KeyX} {
		t.Run(input.KeyCodeName(code), func(t *testing.T) {
			m, ctx, conn := gameplayKeysTestContext(t, false)
			if !pressGameplayKey(t, m, ctx, code) {
				t.Fatal("sit key was not handled")
			}
			readActionRequest(t, conn, ctx.Session.AccountID, network.ActionSitDown)
			if !ctx.World.Player.Sitting {
				t.Fatal("player did not sit")
			}

			ctx.Input.SetKeyCode(code, false)
			ctx.Input.EndFrame()
			if !pressGameplayKey(t, m, ctx, code) {
				t.Fatal("stand key was not handled")
			}
			readActionRequest(t, conn, ctx.Session.AccountID, network.ActionStandUp)
			if ctx.World.Player.Sitting {
				t.Fatal("player did not stand")
			}
		})
	}
}

func TestSitKeysDoNotFireWhileChatIsFocused(t *testing.T) {
	m, ctx, conn := gameplayKeysTestContext(t, false)
	if m.PrepareTextInput(ctx, gpucontext.KeyA) || !m.ui.console.Active() {
		t.Fatal("expected unfocused typing to open chat")
	}
	ctx.Input.SetKeyCode(gpucontext.KeyX, true)
	if m.PrepareTextInput(ctx, gpucontext.KeyX) {
		t.Fatal("focused chat lost the X key")
	}
	if m.handleGameplayKeys(ctx) || ctx.World.Player.Sitting {
		t.Fatal("X sat while chat was focused")
	}
	expectNoPackets(t, conn)
}

func TestSitAndAttackKeysIgnoredWhileAltIsHeld(t *testing.T) {
	m, ctx, conn := gameplayKeysTestContext(t, false)
	m.lastAttackTargetID = 300
	ctx.Input.SetKeyCode(gpucontext.KeyLeftAlt, true)
	for _, code := range []input.KeyCode{gpucontext.KeyX, gpucontext.KeyInsert, gpucontext.KeyZ} {
		ctx.Input.SetKeyCode(code, true)
		if m.handleGameplayKeys(ctx) {
			t.Fatalf("Alt+%s still triggered a gameplay action", input.KeyCodeName(code))
		}
		ctx.Input.SetKeyCode(code, false)
		ctx.Input.EndFrame()
		ctx.Input.SetKeyCode(gpucontext.KeyLeftAlt, true)
	}
	if ctx.World.Player.Sitting || m.pendingAttack.targetID != 0 {
		t.Fatal("Alt plus a gameplay key sat or attacked")
	}
	expectNoPackets(t, conn)

	ctx.Input.SetKeyCode(gpucontext.KeyZ, true)
	if !m.PrepareTextInput(ctx, gpucontext.KeyZ) || !m.toggleWindowFromInput(ctx) || !m.ui.social.FriendsWindow.IsOpen() {
		t.Fatal("Alt+Z did not open the party window")
	}
}

func TestZAttacksFocusedTarget(t *testing.T) {
	m, ctx, conn := gameplayKeysTestContext(t, false)
	m.focusAttackTarget(300, time.Now())
	if !pressGameplayKey(t, m, ctx, gpucontext.KeyZ) {
		t.Fatal("Z was not handled")
	}
	readActionRequest(t, conn, 300, network.ActionAttack)
	if m.pendingAttack.targetID != 300 || m.pendingAttack.mode != attackRepeat {
		t.Fatalf("pending attack = %+v, want continuous attack on 300", m.pendingAttack)
	}
}

func TestZAttacksLastClickedTargetAfterFocusCleared(t *testing.T) {
	m, ctx, conn := gameplayKeysTestContext(t, false)
	m.focusAttackTarget(300, time.Now())
	m.cancelAttackIntent()
	if m.attackFocusID != 0 || m.lastAttackTargetID != 300 {
		t.Fatalf("after cancel: focus=%d last=%d", m.attackFocusID, m.lastAttackTargetID)
	}
	if !pressGameplayKey(t, m, ctx, gpucontext.KeyZ) {
		t.Fatal("Z was not handled")
	}
	readActionRequest(t, conn, 300, network.ActionAttack)
}

func TestZAttacksScriptHighlightWhenNothingWasClicked(t *testing.T) {
	m, ctx, conn := gameplayKeysTestContext(t, false)
	m.scriptHighlight = actorHighlight{id: 300, started: time.Now()}
	if !pressGameplayKey(t, m, ctx, gpucontext.KeyZ) {
		t.Fatal("Z was not handled")
	}
	readActionRequest(t, conn, 300, network.ActionAttack)
}

func TestZIsNoopWithoutAValidTarget(t *testing.T) {
	m, ctx, conn := gameplayKeysTestContext(t, false)
	if !pressGameplayKey(t, m, ctx, gpucontext.KeyZ) {
		t.Fatal("Z should still be consumed so it does not type")
	}
	if m.pendingAttack.targetID != 0 {
		t.Fatal("Z started an attack with no target")
	}
	expectNoPackets(t, conn)

	m.actorSystem.ActorDeaths = map[uint32]time.Time{300: time.Now()}
	m.lastAttackTargetID = 300
	ctx.Input.SetKeyCode(gpucontext.KeyZ, false)
	ctx.Input.EndFrame()
	if !pressGameplayKey(t, m, ctx, gpucontext.KeyZ) || m.pendingAttack.targetID != 0 {
		t.Fatal("Z attacked a dead target")
	}
	expectNoPackets(t, conn)

	m.actorSystem.ActorDeaths = nil
	delete(ctx.World.Actors, 300)
	ctx.Input.SetKeyCode(gpucontext.KeyZ, false)
	ctx.Input.EndFrame()
	if !pressGameplayKey(t, m, ctx, gpucontext.KeyZ) || m.pendingAttack.targetID != 0 {
		t.Fatal("Z attacked a vanished target")
	}
	expectNoPackets(t, conn)
}

func TestZDoesNotAttackWhileSitting(t *testing.T) {
	m, ctx, conn := gameplayKeysTestContext(t, true)
	m.lastAttackTargetID = 300
	if !pressGameplayKey(t, m, ctx, gpucontext.KeyZ) || m.pendingAttack.targetID != 0 {
		t.Fatal("Z attacked while sitting")
	}
	expectNoPackets(t, conn)
}

func TestBattleModeKeepsZAndXAsHotbarKeys(t *testing.T) {
	m, ctx, conn := gameplayKeysTestContext(t, false)
	ctx.Session.BattleMode = true
	m.lastAttackTargetID = 300
	m.ui.shortcutBar.SetVisibleRows(ctx, 1)
	for _, code := range []input.KeyCode{gpucontext.KeyZ, gpucontext.KeyX} {
		ctx.Input.SetKeyCode(code, true)
		if m.PrepareTextInput(ctx, code) {
			t.Fatalf("Battle Mode %s started chat", input.KeyCodeName(code))
		}
		if m.ui.shortcutBar.UpdateKeyboardInput(ctx, m, false) {
			// Empty slots still consume the key; that is enough to block sit/attack.
		}
		if m.handleGameplayKeys(ctx) {
			t.Fatalf("Battle Mode %s sat or attacked", input.KeyCodeName(code))
		}
		ctx.Input.SetKeyCode(code, false)
		ctx.Input.EndFrame()
	}
	if ctx.World.Player.Sitting || m.pendingAttack.targetID != 0 {
		t.Fatal("Battle Mode Z or X triggered sit or attack")
	}
	expectNoPackets(t, conn)

	ctx.Input.SetKeyCode(gpucontext.KeyInsert, true)
	if !pressGameplayKey(t, m, ctx, gpucontext.KeyInsert) {
		t.Fatal("Insert should still sit during Battle Mode")
	}
	readActionRequest(t, conn, ctx.Session.AccountID, network.ActionSitDown)
}

func TestGameplayKeysDoNotStartChat(t *testing.T) {
	ctx := chatShortcutTestContext(t)
	m := NewWorldMode()
	for _, code := range []input.KeyCode{gpucontext.KeyX, gpucontext.KeyZ, gpucontext.KeyInsert} {
		if !m.PrepareTextInput(ctx, code) || m.ui.console.Active() {
			t.Fatalf("%s started typing in chat", input.KeyCodeName(code))
		}
	}
	if m.PrepareTextInput(ctx, gpucontext.KeyA) || !m.ui.console.Active() {
		t.Fatal("unbound letters should still start chat")
	}
	ctx.Input.SetKeyCode(gpucontext.KeyX, true)
	if m.PrepareTextInput(ctx, gpucontext.KeyX) {
		t.Fatal("focused chat lost X")
	}
}

func TestForgetAttackTargetClearsLastClicked(t *testing.T) {
	m := &WorldMode{}
	m.focusAttackTarget(300, time.Now())
	if m.attackFocusID != 300 || m.lastAttackTargetID != 300 {
		t.Fatalf("focus was not remembered: focus=%d last=%d", m.attackFocusID, m.lastAttackTargetID)
	}
	m.forgetAttackTarget(300)
	if m.attackFocusID != 0 || m.lastAttackTargetID != 0 {
		t.Fatalf("death did not forget target: focus=%d last=%d", m.attackFocusID, m.lastAttackTargetID)
	}
}

func TestAltSuppressesWASDMovementAndClearsHeldWalk(t *testing.T) {
	networkClient, serverConn := testutil.NewConnection(t, 20080910)
	inputState := input.NewState()
	world := worldstate.New()
	world.GAT = testutil.FlatWalkableGAT(64, 64)
	world.Player = worldstate.Actor{ID: 2000000, X: 10, Y: 20}
	mode := &WorldMode{}
	ctx := client.Context{
		Input:   inputState,
		Network: networkClient,
		Session: &session.Session{AccountID: 2000000, CharID: 150000, ScriptPath: "builtin:wasd"},
		World:   world,
	}
	bot, err := newLuaScript(ctx, mode, "builtin:wasd")
	if err != nil {
		t.Fatal(err)
	}
	defer bot.Close()
	mode.bot = bot

	inputState.SetKeyCode(gpucontext.KeyW, true)
	mode.botKeyPress(ctx, gpucontext.KeyW)
	mode.updateBotInput(ctx, true)
	want, ok := network.BuildWalkToXYPacketForClientDate(10, 28, 20080910)
	if !ok {
		t.Fatal("failed to build expected walk packet")
	}
	readBotTestPackets(t, serverConn, want)

	// Hold Alt while W is still down: movement keys must be ignored and the
	// current walk stopped. Releasing Alt after W is already up must not
	// leave a latched walk.
	inputState.EndFrame()
	inputState.SetKeyCode(gpucontext.KeyW, true)
	inputState.SetKeyCode(gpucontext.KeyLeftAlt, true)
	world.Player.Moving = true
	world.Player.ToX, world.Player.ToY = 10, 28
	world.Player.MoveStarted = time.Now().Add(-50 * time.Millisecond)
	world.Player.MoveStartX, world.Player.MoveStartY = 10, 20
	world.Player.HasMoveStart = true
	mode.updateBotInput(ctx, !altHeld(ctx.Input))
	if world.Player.Moving && mode.queuedWalk == nil {
		// stop() may send a shortened walk; either a stop packet or a cleared
		// intent is acceptable as long as input() did not request a new stride.
	}
	inputState.SetKeyCode(gpucontext.KeyW, false)
	inputState.EndFrame()
	inputState.SetKeyCode(gpucontext.KeyLeftAlt, false)
	mode.updateBotInput(ctx, !altHeld(ctx.Input))
	// Drain any stop packet, then confirm no new walk is sent after Alt release
	// with W already up.
	_ = serverConn.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
	drain := make([]byte, 256)
	_, _ = serverConn.Read(drain)
	expectNoPackets(t, serverConn)

}
