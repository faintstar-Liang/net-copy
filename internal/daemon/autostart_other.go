//go:build !linux && !darwin && !windows

package daemon

func enableAutostart(exe string) error {
	return unsupportedAutostart()
}

func disableAutostart() error {
	return unsupportedAutostart()
}

func autostartStatus() (bool, string, error) {
	return false, "", unsupportedAutostart()
}
