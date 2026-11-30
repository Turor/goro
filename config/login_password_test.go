package config

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestLoginServerKey(t *testing.T) {
	if got := LoginServerKey("", "", 0); got != "default" {
		t.Fatalf("empty server = %q", got)
	}
	if got := LoginServerKey("Alpha", "example.com", 6900); got != "Alpha@example.com:6900" {
		t.Fatalf("named server = %q", got)
	}
	if got := LoginServerKey("example.com", "example.com", 6900); got != "example.com:6900" {
		t.Fatalf("display matches address: %q", got)
	}
}

func TestSavedLoginPasswordMemoryRoundTripAndIsolation(t *testing.T) {
	UseMemoryLoginPasswordStore(t)
	cfg := Config{}
	if err := cfg.SaveLoginPassword("Alpha@host:6900", "hero", "first-secret"); err != nil {
		t.Fatal(err)
	}
	if err := cfg.SaveLoginPassword("Beta@host:6900", "hero", "other-secret"); err != nil {
		t.Fatal(err)
	}
	got, err := cfg.SavedLoginPassword("Alpha@host:6900", "hero")
	if err != nil || got != "first-secret" {
		t.Fatal("did not restore the password for the original server and account")
	}
	got, err = cfg.SavedLoginPassword("Beta@host:6900", "hero")
	if err != nil || got != "other-secret" {
		t.Fatal("server keys were not isolated")
	}
	got, err = cfg.SavedLoginPassword("Alpha@host:6900", "other")
	if err != nil || got != "" {
		t.Fatal("a different account should not see the stored password")
	}
	if err := cfg.DeleteLoginPassword("Alpha@host:6900", "hero"); err != nil {
		t.Fatal(err)
	}
	got, err = cfg.SavedLoginPassword("Alpha@host:6900", "hero")
	if err != nil || got != "" {
		t.Fatal("deleted password was still returned")
	}
}

func TestSaveLoginIdentityWritesPreferenceNotPassword(t *testing.T) {
	isolateUserConfig(t)
	cfg, err := LoadConfig([]string{"--data-dir", t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	path, err := cfg.SaveLoginIdentity("hero", true, true)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, "keep_password") || !strings.Contains(text, "keep_id") || !strings.Contains(text, "hero") {
		t.Fatalf("identity was not persisted: %s", text)
	}
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(strings.ToLower(line))
		if strings.HasPrefix(trimmed, "password") && !strings.HasPrefix(trimmed, "keep_password") {
			t.Fatal("settings ini contained a password value")
		}
	}
	if strings.Contains(text, "first-secret") {
		t.Fatal("settings ini contained a password value")
	}
	cfg, err = LoadConfig([]string{"--config", path})
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Login.KeepID || !cfg.Login.KeepPassword || cfg.Login.SavedUsername != "hero" || cfg.Login.Password != "" {
		t.Fatalf("loaded identity = %+v", cfg.Login)
	}
}

func TestSaveLoginIDUncheckClearsPasswordPreference(t *testing.T) {
	isolateUserConfig(t)
	cfg, err := LoadConfig([]string{"--data-dir", t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cfg.SaveLoginIdentity("hero", true, true); err != nil {
		t.Fatal(err)
	}
	if _, err := cfg.SaveLoginID("hero", false); err != nil {
		t.Fatal(err)
	}
	cfg, err = LoadConfig([]string{"--config", cfg.ConfigPath})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Login.KeepID || cfg.Login.KeepPassword || cfg.Login.SavedUsername != "" {
		t.Fatalf("unchecking Keep retained identity: %+v", cfg.Login)
	}
}

func TestFileLoginPasswordStoreObfuscatesAndIsMachineBound(t *testing.T) {
	isolateUserConfig(t)
	UseFileLoginPasswordStore(t)
	cfg := Config{}
	const password = "file-secret-value"
	if err := cfg.SaveLoginPassword("Alpha@host:6900", "hero", password); err != nil {
		t.Fatal(err)
	}
	path, err := loginSecretsPath()
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("secrets file mode = %o, want 0600", info.Mode().Perm())
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte(password)) || bytes.Contains(raw, []byte("hero")) {
		t.Fatal("secrets file contained plaintext credentials")
	}
	got, err := cfg.SavedLoginPassword("Alpha@host:6900", "hero")
	if err != nil || got != password {
		t.Fatal("file store did not round-trip the password")
	}

	other := "other-machine"
	machineIdentityOverride = &other
	t.Cleanup(func() { machineIdentityOverride = nil })
	if _, err := cfg.SavedLoginPassword("Alpha@host:6900", "hero"); err == nil {
		t.Fatal("a different machine key still decrypted the secrets file")
	}
}

func TestFileLoginPasswordStoreDeletesTheFileWhenEmpty(t *testing.T) {
	isolateUserConfig(t)
	UseFileLoginPasswordStore(t)
	cfg := Config{}
	if err := cfg.SaveLoginPassword("Alpha@host:6900", "hero", "file-secret-value"); err != nil {
		t.Fatal(err)
	}
	if err := cfg.DeleteLoginPassword("Alpha@host:6900", "hero"); err != nil {
		t.Fatal(err)
	}
	path, err := loginSecretsPath()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("empty secrets file was left behind")
	}
}

func TestAutoStoreFallsBackWhenKeyringIsUnavailable(t *testing.T) {
	isolateUserConfig(t)
	prevGet, prevSet, prevDel := keyringGetFn, keyringSetFn, keyringDeleteFn
	keyringGetFn = func(service, user string) (string, error) {
		return "", keyring.ErrUnsupportedPlatform
	}
	keyringSetFn = func(service, user, password string) error {
		return keyring.ErrUnsupportedPlatform
	}
	keyringDeleteFn = func(service, user string) error {
		return keyring.ErrUnsupportedPlatform
	}
	keyringProbeOnce = sync.Once{}
	keyringOK = false
	testBackend = nil
	t.Cleanup(func() {
		keyringGetFn, keyringSetFn, keyringDeleteFn = prevGet, prevSet, prevDel
		keyringProbeOnce = sync.Once{}
		keyringOK = false
		testBackend = nil
	})

	cfg := Config{}
	if err := cfg.SaveLoginPassword("Alpha@host:6900", "hero", "fallback-secret"); err != nil {
		t.Fatal(err)
	}
	path, err := loginSecretsPath()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("unavailable keyring did not fall back to the secrets file")
	}
	got, err := cfg.SavedLoginPassword("Alpha@host:6900", "hero")
	if err != nil || got != "fallback-secret" {
		t.Fatal("fallback store did not round-trip")
	}
}

func TestKeyringUnavailableDetection(t *testing.T) {
	if !keyringUnavailable(keyring.ErrUnsupportedPlatform) {
		t.Fatal("unsupported platform should be treated as unavailable")
	}
	if !keyringUnavailable(errors.New(`The name org.freedesktop.secrets was not provided by any .service files`)) {
		t.Fatal("missing Secret Service should be treated as unavailable")
	}
	if keyringUnavailable(keyring.ErrNotFound) {
		t.Fatal("a missing item is not an unavailable keyring")
	}
}

func TestLoginSecretsStayOutOfUserConfigDirListingPlaintext(t *testing.T) {
	// The path must stay under the user config dir, never next to a --data-dir ini.
	isolateUserConfig(t)
	dir, err := UserDataDir()
	if err != nil {
		t.Fatal(err)
	}
	path, err := loginSecretsPath()
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(path) != dir || filepath.Base(path) != loginSecretsFileName {
		t.Fatalf("secrets path = %q, want in %q", path, dir)
	}
}
