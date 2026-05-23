package transfer

import (
	"errors"
	"strings"
)

func SplitRemote(raw string) (device string, path string, err error) {
	idx := strings.IndexByte(raw, ':')
	if idx <= 0 {
		return "", "", errors.New("remote must use <device>:<path>")
	}
	device = raw[:idx]
	path = raw[idx+1:]
	if path == "" {
		return "", "", errors.New("remote path cannot be empty")
	}
	return device, path, nil
}
