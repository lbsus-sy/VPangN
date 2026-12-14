//go:build !windows

package api

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
)

const DefaultIPCPipeName = "/tmp/vpangn-core.sock"

func IsProcessElevated() bool {
	return os.Geteuid() == 0
}

func ListenIPC(socketPath string) (net.Listener, error) {
	path := strings.TrimSpace(socketPath)
	if path == "" {
		path = DefaultIPCPipeName
	}
	_ = os.Remove(path)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		return nil, fmt.Errorf("listen unix socket %s: %w", path, err)
	}
	return ln, nil
}
