package daemon

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

func StartBackground(listen string) error {
	status, _ := Status()
	if strings.HasPrefix(status, "running") {
		return errors.New(status)
	}
	pidPath, err := PidPath()
	if err != nil {
		return err
	}
	logPath, err := LogPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(pidPath), 0o700); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(logPath), 0o700); err != nil {
		return err
	}

	args := []string{"daemon", "run"}
	if listen != "" {
		args = append(args, "--listen", listen)
	}
	cmd := exec.Command(os.Args[0], args...)
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer logFile.Close()
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.Stdin = nil
	cmd.SysProcAttr = backgroundSysProcAttr()
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Process.Release()
	fmt.Printf("ncp daemon started with pid %d\n", cmd.Process.Pid)
	return nil
}

func Stop() error {
	pid, err := readPID()
	if err != nil {
		return err
	}
	if err := signalStop(pid); err != nil {
		return err
	}
	pidPath, _ := PidPath()
	_ = os.Remove(pidPath)
	return nil
}

func Status() (string, error) {
	pid, err := readPID()
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "stopped", nil
		}
		return "", err
	}
	if processAlive(pid) {
		return fmt.Sprintf("running pid=%d", pid), nil
	}
	return fmt.Sprintf("stale pid=%d", pid), nil
}

func readPID() (int, error) {
	pidPath, err := PidPath()
	if err != nil {
		return 0, err
	}
	data, err := os.ReadFile(pidPath)
	if err != nil {
		return 0, err
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		return 0, err
	}
	return pid, nil
}

func writeCurrentPID() (func(), error) {
	pidPath, err := PidPath()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(pidPath), 0o700); err != nil {
		return nil, err
	}
	pid := strconv.Itoa(os.Getpid())
	if err := os.WriteFile(pidPath, []byte(pid), 0o600); err != nil {
		return nil, err
	}
	return func() {
		_ = os.Remove(pidPath)
	}, nil
}
