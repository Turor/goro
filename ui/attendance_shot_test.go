//go:build shots

package ui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gogpu/ui/offscreen"
	"github.com/kivutar/goro/input"
	"github.com/kivutar/goro/res"
	"github.com/kivutar/goro/session"
	"github.com/kivutar/goro/ui/rotheme"
)

func TestRenderAttendanceFitShots(t *testing.T) {
	out := os.Getenv("GORO_SHOT_OUT")
	if out == "" {
		t.Fatal("GORO_SHOT_OUT is required")
	}
	largeOut := os.Getenv("GORO_SHOT_OUT_LARGE")
	if largeOut == "" {
		t.Fatal("GORO_SHOT_OUT_LARGE is required")
	}
	dataDir := os.Getenv("GORO_DATA_DIR")
	if dataDir == "" {
		t.Fatal("GORO_DATA_DIR is required")
	}
	_ = rotheme.Default
	manager, err := res.NewManager(attendanceShotDataDir(t, dataDir))
	if err != nil {
		t.Fatal(err)
	}
	rewards := manager.AttendanceRewards()
	if len(rewards) == 0 {
		t.Fatal("no attendance rewards loaded from data dir")
	}

	restore := rotheme.Default.Typography.TextSize
	t.Cleanup(func() { rotheme.Default.Typography.TextSize = restore })

	rotheme.Default.Typography.TextSize = restore
	renderAttendanceShot(t, manager, rewards, out)
	rotheme.Default.Typography.TextSize = 18
	renderAttendanceShot(t, manager, rewards, largeOut)
}

func renderAttendanceShot(t *testing.T, manager *res.Manager, rewards []res.AttendanceReward, out string) {
	t.Helper()
	ctx := Context{
		Resources: manager,
		Input:     input.NewState(),
		UIManager: NewManager(),
		ScreenW:   1600,
		ScreenH:   1200,
		Session:   &session.Session{},
	}
	window := &AttendanceWindow{}
	window.Open(ctx, 30)
	window.Update(ctx, nil)
	window.Update(ctx, nil)
	if window.iconFor(rewards[0].ItemID) == nil {
		t.Fatalf("expected GRF icon for item %d", rewards[0].ItemID)
	}
	root := window.widgetTree(ctx)
	width, height := attendanceWindowSize()
	pad := 48
	r := offscreen.NewRenderer(width+pad, height+pad, offscreen.WithBackground(rotheme.Default.Colors.PanelBody), offscreen.WithScale(1))
	r.Render(root)
	img := r.Image()
	if img == nil {
		t.Fatal("nil attendance shot")
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	if nearlyBlankAttendance(img) {
		t.Fatalf("attendance shot looks blank: %s", out)
	}
	t.Logf("wrote %s %dx%d window=%dx%d text=%v rewards=%d", out, img.Bounds().Dx(), img.Bounds().Dy(), width, height, rotheme.Default.Typography.TextSize, len(rewards))
}

func attendanceShotDataDir(t *testing.T, src string) string {
	t.Helper()
	dir := t.TempDir()
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if name == "System" {
			continue
		}
		if err := os.Symlink(filepath.Join(src, name), filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "System"), 0o755); err != nil {
		t.Fatal(err)
	}
	systemSrc := filepath.Join(src, "System")
	if sysEntries, err := os.ReadDir(systemSrc); err == nil {
		for _, entry := range sysEntries {
			if err := os.Symlink(filepath.Join(systemSrc, entry.Name()), filepath.Join(dir, "System", entry.Name())); err != nil {
				t.Fatal(err)
			}
		}
	}
	lub := strings.TrimSpace(os.Getenv("GORO_ATTENDANCE_LUB"))
	if lub == "" {
		t.Fatal("GORO_ATTENDANCE_LUB is required")
	}
	if err := os.Symlink(lub, filepath.Join(dir, "System", "CheckAttendance.turoran1.lub")); err != nil {
		t.Fatal(err)
	}
	return dir
}

func nearlyBlankAttendance(img *image.RGBA) bool {
	b := img.Bounds()
	if b.Dx() < 40 || b.Dy() < 40 {
		return true
	}
	var colored int
	for y := b.Min.Y; y < b.Max.Y; y += 4 {
		for x := b.Min.X; x < b.Max.X; x += 4 {
			c := img.RGBAAt(x, y)
			if c.A > 8 && (c.R < 40 || c.G < 40 || c.B < 40 || c.R > 80 || c.G > 80 || c.B > 80) {
				colored++
			}
		}
	}
	return colored < 20
}
