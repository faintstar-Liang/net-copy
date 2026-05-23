//go:build linux

package daemon

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

func enableAutostart(exe string) error {
	dir := filepath.Join(os.Getenv("HOME"), ".config", "systemd", "user")
	if os.Getenv("HOME") == "" {
		return unsupportedAutostart()
	}
	runtimeDir := os.Getenv("XDG_RUNTIME_DIR")
	if runtimeDir == "" {
		return fmt.Errorf("%w: XDG_RUNTIME_DIR is not set; use ncp daemon start --background", errAutostartUnavailable)
	}
	if _, err := os.Stat(filepath.Join(runtimeDir, "systemd")); err != nil {
		return fmt.Errorf("%w: systemd user is not available; use ncp daemon start --background", errAutostartUnavailable)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	unit := `[Unit]
Description=net-copy user daemon

[Service]
ExecStart=` + exe + ` daemon run
Restart=on-failure

[Install]
WantedBy=default.target
`
	path := filepath.Join(dir, "ncp.service")
	if err := os.WriteFile(path, []byte(unit), 0o644); err != nil {
		return err
	}
	_ = exec.Command("systemctl", "--user", "daemon-reload").Run()
	if err := exec.Command("systemctl", "--user", "enable", "ncp.service").Run(); err != nil {
		return fmt.Errorf("wrote %s but failed to enable unit: %w", path, err)
	}
	return nil
}

func disableAutostart() error {
	if os.Getenv("HOME") == "" {
		return unsupportedAutostart()
	}
	_ = exec.Command("systemctl", "--user", "disable", "ncp.service").Run()
	return os.Remove(filepath.Join(os.Getenv("HOME"), ".config", "systemd", "user", "ncp.service"))
}

func autostartStatus() (bool, string, error) {
	if os.Getenv("HOME") == "" {
		return false, "", unsupportedAutostart()
	}
	path := filepath.Join(os.Getenv("HOME"), ".config", "systemd", "user", "ncp.service")
	_, err := os.Stat(path)
	if err == nil {
		return true, path, nil
	}
	if os.IsNotExist(err) {
		return false, path, nil
	}
	return false, "", err
}
