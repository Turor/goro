//go:build windows

package config

import (
	"os/user"

	"golang.org/x/sys/windows/registry"
)

func machineIdentityValue() string {
	if machineIdentityOverride != nil {
		return *machineIdentityOverride
	}
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Cryptography`, registry.QUERY_VALUE)
	if err == nil {
		defer key.Close()
		if guid, _, err := key.GetStringValue("MachineGuid"); err == nil && guid != "" {
			return guid
		}
	}
	if current, err := user.Current(); err == nil {
		return current.Username + ":" + current.Uid
	}
	return ""
}

var machineIdentityOverride *string
