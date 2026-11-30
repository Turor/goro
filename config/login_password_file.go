package config

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// fileLoginPasswordStore keeps secrets in the user config directory when no
// OS credential store is available. The file is encrypted with a key derived
// from machine- and user-bound identifiers. This is obfuscation, not strong
// security: it stops casual inspection of the config directory, but not an
// attacker who can run code as the same user on the same machine.
type fileLoginPasswordStore struct{}

const (
	loginSecretsFileName = "login-secrets"
	loginSecretsMagic    = "GOROLS1"
	loginSecretsSaltLen  = 16
	loginSecretsNonceLen = 12
)

func loginSecretsPath() (string, error) {
	dir, err := UserDataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, loginSecretsFileName), nil
}

func (fileLoginPasswordStore) Get(account string) (string, error) {
	secrets, err := loadLoginSecretsFile()
	if err != nil {
		return "", err
	}
	password, ok := secrets[account]
	if !ok {
		return "", errLoginPasswordNotFound
	}
	return password, nil
}

func (fileLoginPasswordStore) Set(account, password string) error {
	secrets, err := loadLoginSecretsFile()
	if err != nil {
		return err
	}
	secrets[account] = password
	return writeLoginSecretsFile(secrets)
}

func (fileLoginPasswordStore) Delete(account string) error {
	secrets, err := loadLoginSecretsFile()
	if err != nil {
		return err
	}
	if _, ok := secrets[account]; !ok {
		return errLoginPasswordNotFound
	}
	delete(secrets, account)
	if len(secrets) == 0 {
		path, err := loginSecretsPath()
		if err != nil {
			return err
		}
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	return writeLoginSecretsFile(secrets)
}

func loadLoginSecretsFile() (map[string]string, error) {
	path, err := loginSecretsPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]string{}, nil
		}
		return nil, err
	}
	secrets, err := decryptLoginSecrets(data)
	if err != nil {
		return nil, err
	}
	return secrets, nil
}

func writeLoginSecretsFile(secrets map[string]string) error {
	path, err := loginSecretsPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := encryptLoginSecrets(secrets)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "login-secrets-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func encryptLoginSecrets(secrets map[string]string) ([]byte, error) {
	plain, err := json.Marshal(secrets)
	if err != nil {
		return nil, err
	}
	salt := make([]byte, loginSecretsSaltLen)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(fileObfuscationKey(salt))
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, loginSecretsNonceLen)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	if len(nonce) != gcm.NonceSize() {
		return nil, fmt.Errorf("unexpected AES-GCM nonce size")
	}
	sealed := gcm.Seal(nil, nonce, plain, []byte(loginSecretsMagic))
	out := make([]byte, 0, len(loginSecretsMagic)+len(salt)+len(nonce)+len(sealed))
	out = append(out, loginSecretsMagic...)
	out = append(out, salt...)
	out = append(out, nonce...)
	out = append(out, sealed...)
	return out, nil
}

func decryptLoginSecrets(data []byte) (map[string]string, error) {
	minLen := len(loginSecretsMagic) + loginSecretsSaltLen + loginSecretsNonceLen + 16
	if len(data) < minLen || string(data[:len(loginSecretsMagic)]) != loginSecretsMagic {
		return nil, fmt.Errorf("login secrets file is not a goro secrets file")
	}
	off := len(loginSecretsMagic)
	salt := data[off : off+loginSecretsSaltLen]
	off += loginSecretsSaltLen
	nonce := data[off : off+loginSecretsNonceLen]
	off += loginSecretsNonceLen
	block, err := aes.NewCipher(fileObfuscationKey(salt))
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	plain, err := gcm.Open(nil, nonce, data[off:], []byte(loginSecretsMagic))
	if err != nil {
		return nil, fmt.Errorf("login secrets file could not be decrypted")
	}
	secrets := map[string]string{}
	if err := json.Unmarshal(plain, &secrets); err != nil {
		return nil, err
	}
	return secrets, nil
}

func fileObfuscationKey(salt []byte) []byte {
	sum := sha256.New()
	sum.Write([]byte("goro-login-secrets-v1"))
	sum.Write([]byte(machineIdentityValue()))
	if home, err := os.UserHomeDir(); err == nil {
		sum.Write([]byte(home))
	}
	if name, err := os.Hostname(); err == nil {
		sum.Write([]byte(name))
	}
	sum.Write(salt)
	return sum.Sum(nil)
}
