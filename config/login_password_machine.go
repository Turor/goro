//go:build !windows

package config

import (
	"bytes"
	"os"
	"os/user"
)

func machineIdentityValue() string {
	if machineIdentityOverride != nil {
		return *machineIdentityOverride
	}
	for _, path := range []string{"/etc/machine-id", "/var/lib/dbus/machine-id"} {
		data, err := os.ReadFile(path)
		if err == nil {
			if id := string(bytes.TrimSpace(data)); id != "" {
				return id
			}
		}
	}
	if current, err := user.Current(); err == nil {
		return current.Username + ":" + current.Uid
	}
	return ""
}

// machineIdentityOverride is used by tests to prove the file key is machine-bound.
var machineIdentityOverride *string
