//go:build windows

package daemon

import "os/exec"

func enableAutostart(exe string) error {
	cmd := exec.Command("reg", "add", `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`, "/v", "net-copy", "/t", "REG_SZ", "/d", exe+" daemon run", "/f")
	return cmd.Run()
}

func disableAutostart() error {
	cmd := exec.Command("reg", "delete", `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`, "/v", "net-copy", "/f")
	return cmd.Run()
}

func autostartStatus() (bool, string, error) {
	cmd := exec.Command("reg", "query", `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`, "/v", "net-copy")
	if err := cmd.Run(); err != nil {
		return false, "", nil
	}
	return true, "HKCU Run net-copy", nil
}
