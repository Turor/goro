package app

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/gogpu/gpucontext"
	gameaudio "github.com/kivutar/goro/audio"
	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/config"
	"github.com/kivutar/goro/game"
	"github.com/kivutar/goro/glog"
	"github.com/kivutar/goro/input"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/res"
	"github.com/kivutar/goro/session"
	"github.com/kivutar/goro/sim"
	gameui "github.com/kivutar/goro/ui"
	"github.com/kivutar/goro/ui/rotheme"
	"github.com/kivutar/goro/world"
)

type Game struct {
	cfg               config.Config
	input             *input.State
	resource          *res.Manager
	session           *session.Session
	world             *world.World
	network           *network.Client
	audio             *gameaudio.BGM
	modes             *game.Manager
	runtime           *runtimeSettings
	uiApp             client.UIApp
	ui                *gameui.Manager
	started           time.Time
	screenW           int
	screenH           int
	quit              func()
	quitting          bool
	pendingScreenshot string
	uiLayout          *uiLayoutWatcher
	skillData         *skillDataWatcher
	effectData        *effectDataWatcher
	uiTuner           *gameui.LayoutTuner
	uiGen             uint64
	capture           *sim.FileRecorder
}

func New(cfg config.Config) (*Game, error) {
	resource, err := res.NewManager(cfg.DataDir)
	if err != nil {
		return nil, fmt.Errorf("resource manager: %w", err)
	}
	if err := enableRemoteData(cfg.Data, resource); err != nil {
		glog.Warnf("remote data disabled: %v", err)
	}
	return NewWithResources(cfg, resource), nil
}

// enableRemoteData streams client data from the asset server, so a player
// needs no GRF set: "auto" does so when the data directory has no archives.
func enableRemoteData(data config.DataConfig, resource *res.Manager) error {
	if !data.Streaming() {
		if data.Remote != config.DataRemoteOff && len(resource.Archives) == 0 {
			glog.Infof("remote data: off, no asset server configured (set [data] remote_url in %s)", config.DataServerFile)
		}
		return nil
	}
	switch data.Remote {
	case config.DataRemoteOff:
		return nil
	case config.DataRemoteAuto:
		if len(resource.Archives) > 0 {
			return nil
		}
	}
	cacheDir, err := data.RemoteCacheDir()
	if err != nil {
		return err
	}
	return resource.EnableRemote(res.RemoteOptions{
		BaseURL:  data.RemoteURL,
		CacheDir: cacheDir,
		Aliases:  res.TuroranRemoteAliases,
	})
}

// NewWithResources allows platform launchers to supply a granted asset folder.
// The game owns resource and closes its archives on Close.
func NewWithResources(cfg config.Config, resource *res.Manager) *Game {
	if !cfg.Headless {
		loadClientUIFont(resource)
	}
	loadUILayout(cfg)

	clientDate := cfg.ResolvePacketClientDate(resource.ClientInfo.PacketVersionForSlot(cfg.Login.ServerSlot))
	g := &Game{
		cfg:      cfg,
		input:    input.NewState(),
		resource: resource,
		session:  session.New(),
		world:    world.New(),
		network:  network.NewClient(clientDate, cfg.Network.Trace),
		audio:    gameaudio.NewBGM(resource, cfg.Audio.BGM, cfg.Audio.BGMVolume, cfg.Audio.SFXVolume, cfg.Audio.Disabled),
		runtime:  newRuntimeSettings(cfg),
		ui:       gameui.NewManager(),
		started:  time.Now(),
		screenW:  cfg.Window.Width,
		screenH:  cfg.Window.Height,
	}
	resource.SetIconUpscaling(g.runtime.TextureUpscaling())
	g.uiLayout = newUILayoutWatcher(cfg, time.Now())
	g.skillData = newSkillDataWatcher(cfg.UILayout.Watch, resource, time.Now())
	g.effectData = newEffectDataWatcher(cfg.UILayout.Watch, resource, time.Now())
	resource.EnsureEffectData()
	if g.uiLayout != nil {
		g.uiTuner = gameui.NewLayoutTuner(g.uiLayout.path)
	}
	g.uiGen = rotheme.Generation()
	if path := strings.TrimSpace(cfg.Network.Capture); path != "" {
		g.capture = sim.NewFileRecorder(path, clientDate)
		g.network.SetObserver(g.capture)
		glog.Infof("packet capture %s", path)
	}
	network.SetLogUnhandledPackets(cfg.Log.UnhandledPackets || strings.EqualFold(cfg.Log.Level, "debug"), cfg.Log.UnhandledPackets)
	g.session.KeepLoginID = cfg.Login.KeepID
	g.session.SavedUsername = cfg.Login.SavedUsername
	g.session.RememberPassword = cfg.Login.KeepPassword
	g.session.NoShift = cfg.Gameplay.NoShift
	g.session.OpinionatedUI = cfg.Gameplay.OpinionatedUI
	g.session.NoCtrl = cfg.Gameplay.NoCtrl
	g.session.LessEffects = cfg.Gameplay.LessEffects
	g.session.NoEffects = cfg.Gameplay.NoEffects
	g.session.FogEnabled = cfg.Fog.Enabled
	g.session.LightDebug = os.Getenv("GORO_LIGHT_DEBUG") == "1"
	g.session.SimpleAura = cfg.Gameplay.SimpleAura
	g.session.SnapTargets = cfg.Gameplay.SnapTargets
	g.session.SnapItems = cfg.Gameplay.SnapItems
	if cfg.Gameplay.ForceUserAI {
		g.session.HomunculusCustomAI = true
		g.session.MercenaryCustomAI = true
	}

	ctx := g.modeContext()
	var first game.Mode = game.NewLoginMode()
	if preview := g.previewMode(); preview != nil {
		first = preview
		// previewMode writes session and world; rebuild the context after that.
		ctx = g.modeContext()
	}
	g.modes = game.NewManager(ctx, first)
	return g
}

func (g *Game) Update() error {
	defer g.input.EndFrame()
	g.network.Pump()
	g.uiLayout.Update(g.input, time.Now())
	g.skillData.Update(g.input, time.Now())
	g.effectData.Update(g.input, time.Now())
	// Retry streamed effects.json while the asset server is still coming up.
	g.resource.EnsureEffectData()
	// Changed data files queued by the streaming layer reload here, on the
	// game thread; open skill windows rebuild from the new tree generation.
	g.resource.ApplyDataInvalidations()
	g.updateUITuner()
	// The file watcher and the tuner both change layout values.
	if gen := rotheme.Generation(); gen != g.uiGen {
		g.uiGen = gen
		g.ui.RefreshLayout()
	}
	g.modes.UpdateContext(g.modeContext())
	err := g.modes.Update()
	// Windows that copied layout values when built (login and character
	// select screens, shops, trades, prompts) rebuild once after a reload.
	g.ui.RebuildStaleWindows()
	return err
}

// InLogin reports whether platform controls for login may be shown.
func (g *Game) InLogin() bool {
	return g.modes.InLogin()
}

func (g *Game) Draw(screen *render.Frame) {
	if g.cfg.Headless {
		return
	}
	g.modes.Draw(screen)
}

func (g *Game) DrawOverlay(screen *render.Frame) {
	if g.cfg.Headless {
		return
	}
	g.modes.DrawOverlay(screen)
}

func (g *Game) DrawUIOverlay(screen *render.Frame) {
	if g.cfg.Headless {
		return
	}
	g.modes.DrawUIOverlay(screen)
	g.uiLayout.Draw(screen, time.Now())
}

func (g *Game) FrameSubmitted() {
	g.modes.FrameSubmitted()
}

func (g *Game) Resize(width, height int) {
	if width <= 0 || height <= 0 {
		g.screenW = g.cfg.Window.Width
		g.screenH = g.cfg.Window.Height
		return
	}
	g.screenW = width
	g.screenH = height
}

func (g *Game) InputState() *input.State {
	return g.input
}

func (g *Game) HandleGamepadInput(dt float64) input.GamepadCapture {
	return g.modes.HandleGamepadInput(g.modeContext(), dt)
}

func (g *Game) HandleKeyPress(code input.KeyCode) {
	if code == gpucontext.KeyEnter && g.input.Pressed(input.KeyAlt) {
		g.runtime.SetFullscreen(!g.runtime.Fullscreen())
		g.input.ConsumeKeyCodePress(code)
		return
	}
	if g.modes != nil {
		g.modes.HandleKeyPress(g.modeContext(), code)
	}
}

func (g *Game) PrepareTextInput(code input.KeyCode) bool {
	return g.modes != nil && g.modes.PrepareTextInput(g.modeContext(), code)
}

func (g *Game) PrepareKeyInput(code input.KeyCode, mods gpucontext.Modifiers) {
	if g.modes != nil {
		g.modes.PrepareKeyInput(g.modeContext(), code, mods)
	}
}

func (g *Game) SetQuitFunc(quit func()) {
	g.quit = quit
}

func (g *Game) SetUIApp(uiApp client.UIApp) {
	g.uiApp = uiApp
	if g.ui != nil {
		g.ui.SetUIApp(uiApp)
	}
}

func (g *Game) RequestQuit() {
	if g.quitting {
		return
	}
	g.quitting = true
	if g.network != nil {
		g.network.Close()
	}
	if g.audio != nil {
		g.audio.Stop()
	}
	if g.quit != nil {
		g.quit()
	}
}

// Close releases resources after the render loop has stopped. Android can
// start another game in the same process after a surface is recreated.
func (g *Game) Close() {
	g.RequestQuit()
	if g.modes != nil {
		g.modes.Close()
	}
	if g.resource != nil {
		for _, archive := range g.resource.Archives {
			_ = archive.Close()
		}
		g.resource.Archives = nil
	}
	if g.capture != nil {
		if err := g.capture.Close(); err != nil {
			glog.Warnf("packet capture: %v", err)
		}
		g.capture = nil
	}
}

func (g *Game) RequestScreenshot() (string, error) {
	path, err := config.NextScreenshotPath(time.Now())
	if err != nil {
		return "", err
	}
	g.pendingScreenshot = path
	return path, nil
}

func (g *Game) ConsumeScreenshotRequest() (string, bool) {
	if g.pendingScreenshot == "" {
		return "", false
	}
	path := g.pendingScreenshot
	g.pendingScreenshot = ""
	return path, true
}

func (g *Game) CompleteScreenshot(path string, err error) {
	if err != nil {
		glog.Errorf("screenshot failed path=%s error=%v", path, err)
		return
	}
	glog.Infof("screenshot saved path=%s", path)
}

func (g *Game) RuntimeFullscreen() bool {
	return g.runtime.Fullscreen()
}

func (g *Game) RuntimeVSync() bool {
	return g.runtime.VSync()
}

func (g *Game) RuntimeFPS() bool {
	return g.runtime.FPS()
}

func (g *Game) RuntimeAnisotropy() int {
	return g.runtime.Anisotropy()
}

func (g *Game) RuntimeSSAO() bool {
	return g.runtime.SSAO()
}

func (g *Game) RuntimeFXAA() bool {
	return g.runtime.FXAA()
}

func (g *Game) RuntimeEnhancedLighting() bool {
	return g.runtime.EnhancedLighting()
}

func (g *Game) RuntimeBloom() bool {
	return g.runtime.Bloom()
}

func (g *Game) RuntimeShadowQuality() string {
	if g != nil && g.runtime != nil {
		return g.runtime.ShadowQuality()
	}
	if g != nil {
		return g.cfg.Render.ShadowQuality
	}
	return "high"
}

func (g *Game) RuntimeSmoothSprites() bool {
	return g.runtime.SmoothSprites()
}

func loadClientUIFont(resource *res.Manager) {
	regular, err := resource.ReadFileExact("System/Font/SCDream4.otf")
	if err != nil {
		return
	}
	bold, err := resource.ReadFileExact("System/Font/SCDream6.otf")
	if err != nil {
		glog.Warnf("ui font regular loaded but bold missing: %v", err)
	}
	if err := render.SetUIFont(regular, bold); err != nil {
		glog.Errorf("ui font load failed: %v", err)
		return
	}
	if len(bold) > 0 {
		glog.Infof("ui font loaded path=System/Font/SCDream4.otf bold=System/Font/SCDream6.otf")
	} else {
		glog.Infof("ui font loaded path=System/Font/SCDream4.otf")
	}
}

func (g *Game) modeContext() client.Context {
	return client.Context{
		Config:            g.cfg,
		Input:             g.input,
		Resources:         g.resource,
		Session:           g.session,
		World:             g.world,
		Network:           g.network,
		Audio:             g.audio,
		Started:           g.started,
		ScreenW:           g.screenW,
		ScreenH:           g.screenH,
		Runtime:           g.runtime,
		RequestQuit:       g.RequestQuit,
		RequestScreenshot: g.RequestScreenshot,
		UIApp:             g.uiApp,
		UIManager:         g.ui,
	}
}
