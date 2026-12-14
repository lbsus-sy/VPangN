package engine

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"sync"

	"github.com/vpangn/vpangn/core/schema"
)

// ErrXrayNotConfigured indicates Xray-core bridge is disabled or no binary path is configured.
var ErrXrayNotConfigured = errors.New("xray-core adapter is not enabled or configured")

// ExternalCoreAdapter abstracts optional secondary proxy cores (e.g., Xray-core for XHTTP).
type ExternalCoreAdapter interface {
	Name() string
	SupportsNode(n *schema.NodeConfig) bool
	Start(ctx context.Context, cfg schema.XrayBridgeConfig, nodes []schema.NodeConfig) error
	Stop() error
	LocalSocksAddr() string
	Running() bool
}

// XrayAdapter reserves clean mount points for Xray-core without adding a hard dependency in Phase 1.
// When enabled, SingBoxCompiler routes Xray-only nodes (e.g. XHTTP transport) to Xray's local SOCKS5 bridge.
type XrayAdapter struct {
	mu      sync.RWMutex
	running bool
	addr    string
	cmd     *exec.Cmd
	cancel  context.CancelFunc
}

// NewXrayAdapter creates an idle Xray-core adapter.
func NewXrayAdapter() *XrayAdapter {
	return &XrayAdapter{}
}

func (x *XrayAdapter) Name() string {
	return schema.CoreXray
}

// SupportsNode reports whether a node should be routed through Xray-core (e.g. xhttp transport or explicit hint).
func (x *XrayAdapter) SupportsNode(n *schema.NodeConfig) bool {
	if n == nil {
		return false
	}
	if n.EngineHint == schema.CoreXray {
		return true
	}
	return n.Transport.Type == schema.TransportXHTTP
}

// Start launches the optional Xray-core bridge process if enabled and configured with a binary path.
func (x *XrayAdapter) Start(ctx context.Context, cfg schema.XrayBridgeConfig, nodes []schema.NodeConfig) error {
	if !cfg.Enabled {
		return ErrXrayNotConfigured
	}
	if cfg.BinaryPath == "" {
		return fmt.Errorf("%w: missing engine.xray_bridge.binary_path", ErrXrayNotConfigured)
	}
	port := cfg.LocalSocksPort
	if port <= 0 {
		port = 20810
	}

	x.mu.Lock()
	defer x.mu.Unlock()
	if x.running {
		return nil
	}

	runCtx, cancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(runCtx, cfg.BinaryPath, "run")
	if err := cmd.Start(); err != nil {
		cancel()
		return fmt.Errorf("start xray-core bridge: %w", err)
	}
	x.cmd = cmd
	x.cancel = cancel
	x.addr = fmt.Sprintf("127.0.0.1:%d", port)
	x.running = true

	go func() {
		_ = cmd.Wait()
		x.mu.Lock()
		x.running = false
		x.mu.Unlock()
	}()
	return nil
}

// Stop terminates the optional Xray-core sidecar if running.
func (x *XrayAdapter) Stop() error {
	x.mu.Lock()
	defer x.mu.Unlock()
	if !x.running {
		return nil
	}
	if x.cancel != nil {
		x.cancel()
	}
	x.running = false
	x.addr = ""
	x.cmd = nil
	return nil
}

func (x *XrayAdapter) LocalSocksAddr() string {
	x.mu.RLock()
	defer x.mu.RUnlock()
	if !x.running {
		return ""
	}
	return x.addr
}

func (x *XrayAdapter) Running() bool {
	x.mu.RLock()
	defer x.mu.RUnlock()
	return x.running
}
