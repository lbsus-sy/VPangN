//go:build windows

package api

import (
	"fmt"
	"net"
	"strings"

	winio "github.com/tailscale/go-winio"
	"golang.org/x/sys/windows"
)

const (
	// DefaultIPCPipeName is the Windows Named Pipe path served by VPangNCoreService.
	DefaultIPCPipeName = `\\.\pipe\vpangn-core`

	// ServicePipeSDDL grants:
	// - LocalSystem (SY): Generic All
	// - Built-in Administrators (BA): Generic All
	// - Authenticated local users (AU): Generic Read + Write (for standard-user UI one-click control)
	// No anonymous or remote network access is permitted.
	ServicePipeSDDL = "D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;GRGW;;;AU)"
)

// IsProcessElevated reports whether the current process has administrative / SYSTEM privileges
// required to manage WinTUN adapters and system routes directly.
func IsProcessElevated() bool {
	var token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_QUERY, &token); err != nil {
		return false
	}
	defer token.Close()
	return token.IsElevated()
}

// ListenIPC binds a secure Windows Named Pipe listener for local UI-to-Service IPC.
func ListenIPC(pipeName string) (net.Listener, error) {
	name := strings.TrimSpace(pipeName)
	if name == "" {
		name = DefaultIPCPipeName
	}
	if !strings.HasPrefix(name, `\\.\pipe\`) {
		name = `\\.\pipe\` + strings.TrimLeft(name, `\`)
	}

	cfg := &winio.PipeConfig{
		InputBufferSize:  65536,
		OutputBufferSize: 65536,
	}
	// Apply full multi-user Service SDDL when running elevated/SYSTEM; use default current-user DACL in unprivileged dev/test mode.
	if IsProcessElevated() {
		cfg.SecurityDescriptor = ServicePipeSDDL
	}

	ln, err := winio.ListenPipe(name, cfg)
	if err != nil {
		return nil, fmt.Errorf("listen named pipe %s: %w", name, err)
	}
	return ln, nil
}
