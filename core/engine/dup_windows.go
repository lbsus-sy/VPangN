//go:build windows

package engine

import "errors"

func dupTunFD(_ int) (int, error) {
	return -1, errors.New("tunFd duplication is only supported on Unix/Android platforms")
}
