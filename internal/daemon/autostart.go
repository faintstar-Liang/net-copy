package daemon

import (
	"errors"
	"fmt"
	"os"
	"runtime"
)

func EnableAutostart() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return enableAutostart(exe)
}

func DisableAutostart() error {
	return disableAutostart()
}

func AutostartStatus() (string, error) {
	enabled, detail, err := autostartStatus()
	if err != nil {
		return "", err
	}
	if enabled {
		return "enabled " + detail, nil
	}
	if detail != "" {
		return "disabled " + detail, nil
	}
	return "disabled", nil
}

func unsupportedAutostart() error {
	return fmt.Errorf("autostart is not implemented for %s; use ncp daemon start --background or a device init script", runtime.GOOS)
}

var errAutostartUnavailable = errors.New("autostart unavailable")
