//go:build darwin

package daemon

import (
	"os"
	"path/filepath"
)

func enableAutostart(exe string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(home, "Library", "LaunchAgents")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	plist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>local.net-copy.ncp</string>
  <key>ProgramArguments</key>
  <array><string>` + exe + `</string><string>daemon</string><string>run</string></array>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><true/>
</dict>
</plist>
`
	return os.WriteFile(filepath.Join(dir, "local.net-copy.ncp.plist"), []byte(plist), 0o644)
}

func disableAutostart() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	return os.Remove(filepath.Join(home, "Library", "LaunchAgents", "local.net-copy.ncp.plist"))
}

func autostartStatus() (bool, string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return false, "", err
	}
	path := filepath.Join(home, "Library", "LaunchAgents", "local.net-copy.ncp.plist")
	_, err = os.Stat(path)
	if err == nil {
		return true, path, nil
	}
	if os.IsNotExist(err) {
		return false, path, nil
	}
	return false, "", err
}
