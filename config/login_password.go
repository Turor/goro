package config

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/zalando/go-keyring"
)

// loginPasswordService is the OS credential-store service name.
const loginPasswordService = "goro-login"

// errLoginPasswordNotFound is used internally when no secret is stored.
var errLoginPasswordNotFound = errors.New("saved login password not found")

// loginSecretBackend stores a password keyed by a server/account pair.
type loginSecretBackend interface {
	Get(account string) (string, error)
	Set(account, password string) error
	Delete(account string) error
}

var (
	secretMu        sync.Mutex
	testBackend     loginSecretBackend
	resolvedBackend loginSecretBackend
	backendOnce     sync.Once
	keyringGetFn    = keyring.Get
	keyringSetFn    = keyring.Set
	keyringDeleteFn = keyring.Delete
)

// UseMemoryLoginPasswordStore installs an in-memory password store for tests
// so they never touch the system keyring or the real user config directory.
func UseMemoryLoginPasswordStore(t interface {
	Helper()
	Cleanup(func())
}) {
	t.Helper()
	prev := testBackend
	testBackend = newMemoryLoginPasswordStore()
	t.Cleanup(func() { testBackend = prev })
}

// UseFileLoginPasswordStore forces the encrypted file fallback for tests.
func UseFileLoginPasswordStore(t interface {
	Helper()
	Cleanup(func())
}) {
	t.Helper()
	prev := testBackend
	testBackend = fileLoginPasswordStore{}
	t.Cleanup(func() { testBackend = prev })
}

func activeLoginPasswordStore() loginSecretBackend {
	if testBackend != nil {
		return testBackend
	}
	backendOnce.Do(func() {
		resolvedBackend = autoLoginPasswordStore{}
	})
	return resolvedBackend
}

// LoginServerKey identifies a data/login server for saved passwords.
func LoginServerKey(display, address string, port int) string {
	display = strings.TrimSpace(display)
	address = strings.TrimSpace(address)
	if address == "" && display == "" {
		return "default"
	}
	if address == "" {
		return display
	}
	host := address
	if port > 0 {
		host = fmt.Sprintf("%s:%d", address, port)
	}
	if display == "" || display == address {
		return host
	}
	return display + "@" + host
}

func loginPasswordAccount(server, username string) string {
	return strings.TrimSpace(server) + "\x1f" + strings.TrimSpace(username)
}

// SavedLoginPassword returns the stored password for a server/account pair.
// A missing secret returns an empty string and no error.
func (cfg Config) SavedLoginPassword(server, username string) (string, error) {
	username = strings.TrimSpace(username)
	if username == "" {
		return "", nil
	}
	secretMu.Lock()
	defer secretMu.Unlock()
	password, err := activeLoginPasswordStore().Get(loginPasswordAccount(server, username))
	if err != nil {
		if errors.Is(err, errLoginPasswordNotFound) {
			return "", nil
		}
		return "", err
	}
	return password, nil
}

// SaveLoginPassword stores a password for a server/account pair. The password
// is never written to the settings ini.
func (cfg Config) SaveLoginPassword(server, username, password string) error {
	username = strings.TrimSpace(username)
	if username == "" {
		return fmt.Errorf("login ID is required to save a password")
	}
	if strings.ContainsAny(username, "\x00") || strings.ContainsAny(password, "\x00") {
		return fmt.Errorf("login credentials must not contain NUL characters")
	}
	secretMu.Lock()
	defer secretMu.Unlock()
	return activeLoginPasswordStore().Set(loginPasswordAccount(server, username), password)
}

// DeleteLoginPassword removes any stored password for a server/account pair.
func (cfg Config) DeleteLoginPassword(server, username string) error {
	username = strings.TrimSpace(username)
	if username == "" {
		return nil
	}
	secretMu.Lock()
	defer secretMu.Unlock()
	err := activeLoginPasswordStore().Delete(loginPasswordAccount(server, username))
	if errors.Is(err, errLoginPasswordNotFound) {
		return nil
	}
	return err
}

// SaveLoginIdentity remembers the ID and the keep-password preference, but
// never writes the password itself into the settings ini.
func (cfg Config) SaveLoginIdentity(username string, keepID, keepPassword bool) (string, error) {
	if keepPassword {
		keepID = true
	}
	if !keepID {
		username = ""
		keepPassword = false
	}
	if strings.ContainsAny(username, "\r\n\x00") {
		return "", fmt.Errorf("login ID must be a single line without NUL characters")
	}
	return cfg.saveConfigValues(map[string]map[string]string{
		"login": {
			"keep_id":        formatINIValueBool(keepID),
			"saved_username": `"` + username + `"`,
			"keep_password":  formatINIValueBool(keepPassword),
		},
	})
}

// SaveLoginPasswordPref writes only the keep_password flag. Unchecking the
// option must persist immediately, even before the next login submission.
func (cfg Config) SaveLoginPasswordPref(keepPassword bool) (string, error) {
	values := map[string]string{
		"keep_password": formatINIValueBool(keepPassword),
	}
	if keepPassword {
		values["keep_id"] = formatINIValueBool(true)
	}
	return cfg.saveConfigValues(map[string]map[string]string{"login": values})
}

type memoryLoginPasswordStore struct {
	secrets map[string]string
}

func newMemoryLoginPasswordStore() *memoryLoginPasswordStore {
	return &memoryLoginPasswordStore{secrets: map[string]string{}}
}

func (s *memoryLoginPasswordStore) Get(account string) (string, error) {
	password, ok := s.secrets[account]
	if !ok {
		return "", errLoginPasswordNotFound
	}
	return password, nil
}

func (s *memoryLoginPasswordStore) Set(account, password string) error {
	s.secrets[account] = password
	return nil
}

func (s *memoryLoginPasswordStore) Delete(account string) error {
	if _, ok := s.secrets[account]; !ok {
		return errLoginPasswordNotFound
	}
	delete(s.secrets, account)
	return nil
}

// autoLoginPasswordStore uses the OS credential store when it is available,
// and otherwise the encrypted file fallback.
type autoLoginPasswordStore struct{}

func (autoLoginPasswordStore) Get(account string) (string, error) {
	if store := preferredLoginPasswordStore(); store != nil {
		return store.Get(account)
	}
	return fileLoginPasswordStore{}.Get(account)
}

func (autoLoginPasswordStore) Set(account, password string) error {
	if store := preferredLoginPasswordStore(); store != nil {
		return store.Set(account, password)
	}
	return fileLoginPasswordStore{}.Set(account, password)
}

func (autoLoginPasswordStore) Delete(account string) error {
	if store := preferredLoginPasswordStore(); store != nil {
		return store.Delete(account)
	}
	return fileLoginPasswordStore{}.Delete(account)
}

var (
	keyringProbeOnce sync.Once
	keyringOK        bool
	keyringStore     loginSecretBackend = keyringLoginPasswordStore{}
)

func preferredLoginPasswordStore() loginSecretBackend {
	keyringProbeOnce.Do(func() {
		keyringOK = probeKeyring()
	})
	if keyringOK {
		return keyringStore
	}
	return nil
}

func probeKeyring() bool {
	_, err := keyringGetFn(loginPasswordService, "goro-login-probe")
	if err == nil || errors.Is(err, keyring.ErrNotFound) {
		return true
	}
	return !keyringUnavailable(err)
}

func keyringUnavailable(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, keyring.ErrUnsupportedPlatform) {
		return true
	}
	msg := strings.ToLower(err.Error())
	for _, needle := range []string{
		"org.freedesktop.secrets",
		"cannot autolaunch",
		"secret service",
		"unsupported platform",
		"the name org.freedesktop",
		"no such interface",
		"dbus",
	} {
		if strings.Contains(msg, needle) {
			return true
		}
	}
	return false
}

type keyringLoginPasswordStore struct{}

func (keyringLoginPasswordStore) Get(account string) (string, error) {
	password, err := keyringGetFn(loginPasswordService, account)
	if err != nil {
		if errors.Is(err, keyring.ErrNotFound) {
			return "", errLoginPasswordNotFound
		}
		if keyringUnavailable(err) {
			return fileLoginPasswordStore{}.Get(account)
		}
		return "", err
	}
	return password, nil
}

func (keyringLoginPasswordStore) Set(account, password string) error {
	err := keyringSetFn(loginPasswordService, account, password)
	if err != nil && keyringUnavailable(err) {
		return fileLoginPasswordStore{}.Set(account, password)
	}
	return err
}

func (keyringLoginPasswordStore) Delete(account string) error {
	err := keyringDeleteFn(loginPasswordService, account)
	if err != nil {
		if errors.Is(err, keyring.ErrNotFound) {
			return errLoginPasswordNotFound
		}
		if keyringUnavailable(err) {
			return fileLoginPasswordStore{}.Delete(account)
		}
	}
	return err
}
