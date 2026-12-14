//go:build windows

package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	winio "github.com/tailscale/go-winio"
	"github.com/vpangn/vpangn/core/schema"
)

func TestWindowsNamedPipeRESTAndWebSocketZeroTCP(t *testing.T) {
	pipeName := fmt.Sprintf(`\\.\pipe\vpangn-ipc-test-%d`, time.Now().UnixNano())
	dir := t.TempDir()

	cfg := schema.NewDefaultConfig()
	cfg.Engine.TUN.Enabled = false
	cfg.DNS.PreventLeak = true

	srv, err := NewServer(ServerOptions{
		DataDir:       dir,
		AuthToken:     "pipe-secret-tok",
		ServiceMode:   true,
		IPCPipeName:   pipeName,
		InitialConfig: cfg,
	})
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}()

	ln, err := ListenIPC(pipeName)
	if err != nil {
		t.Fatalf("ListenIPC(%s) failed: %v", pipeName, err)
	}
	serveDone := make(chan error, 1)
	go func() {
		serveDone <- srv.Serve(ln)
	}()

	pipeDialer := func(ctx context.Context, _, _ string) (net.Conn, error) {
		return winio.DialPipeContext(ctx, pipeName)
	}
	httpClient := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			DialContext: pipeDialer,
		},
	}
	defer httpClient.CloseIdleConnections()

	// 1. Health check over pure Named Pipe (no auth required)
	resp, err := httpClient.Get("http://vpangn.pipe/api/v1/health")
	if err != nil {
		t.Fatalf("GET /api/v1/health over Named Pipe failed: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "唯鵬鵬") {
		t.Fatalf("unexpected health response: %d %s", resp.StatusCode, string(body))
	}

	// 2. Unauthorized request to /api/v1/system/status must be rejected (401)
	unauthResp, err := httpClient.Get("http://vpangn.pipe/api/v1/system/status")
	if err != nil {
		t.Fatalf("GET /api/v1/system/status (unauth) failed: %v", err)
	}
	unauthResp.Body.Close()
	if unauthResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", unauthResp.StatusCode)
	}

	// 3. Authenticated GET /api/v1/system/status
	req, _ := http.NewRequest(http.MethodGet, "http://vpangn.pipe/api/v1/system/status", nil)
	req.Header.Set("Authorization", "Bearer pipe-secret-tok")
	sysResp, err := httpClient.Do(req)
	if err != nil {
		t.Fatalf("GET /api/v1/system/status failed: %v", err)
	}
	var sysPayload struct {
		ServiceMode    bool   `json:"service_mode"`
		Elevated       bool   `json:"elevated"`
		WintunEmbedded bool   `json:"wintun_embedded"`
		IPCPipe        string `json:"ipc_pipe"`
		DNSLeakAudit   struct {
			Protected bool `json:"protected"`
		} `json:"dns_leak_audit"`
		NetworkWatchdog struct {
			Active bool `json:"active"`
		} `json:"network_watchdog"`
	}
	if err := json.NewDecoder(sysResp.Body).Decode(&sysPayload); err != nil {
		t.Fatalf("decode system/status failed: %v", err)
	}
	sysResp.Body.Close()
	if !sysPayload.ServiceMode || !sysPayload.WintunEmbedded || sysPayload.IPCPipe != pipeName {
		t.Fatalf("unexpected system/status payload: %+v", sysPayload)
	}
	if !sysPayload.DNSLeakAudit.Protected {
		t.Fatalf("expected default config DNS leak audit to be protected, got %+v", sysPayload.DNSLeakAudit)
	}
	if !sysPayload.NetworkWatchdog.Active {
		t.Fatalf("expected network watchdog to be active")
	}

	// 4. PUT /api/v1/system/tun enabling TUN while unprivileged returns 403 with guidance
	if !IsProcessElevated() {
		tunBody := bytes.NewBufferString(`{"enabled":true,"strict_route":true,"prevent_dns_leak":true}`)
		tunReq, _ := http.NewRequest(http.MethodPut, "http://vpangn.pipe/api/v1/system/tun", tunBody)
		tunReq.Header.Set("Authorization", "Bearer pipe-secret-tok")
		tunReq.Header.Set("Content-Type", "application/json")
		tunResp, err := httpClient.Do(tunReq)
		if err != nil {
			t.Fatalf("PUT /api/v1/system/tun failed: %v", err)
		}
		errBytes, _ := io.ReadAll(tunResp.Body)
		tunResp.Body.Close()
		if tunResp.StatusCode != http.StatusForbidden || !strings.Contains(string(errBytes), "VPangNCoreService") {
			t.Fatalf("expected 403 mentioning VPangNCoreService when unprivileged, got %d %s", tunResp.StatusCode, string(errBytes))
		}
	}

	// 5. WebSocket over Named Pipe receives initial snapshot AND live network_recovery event
	wsDialer := websocket.Dialer{
		NetDialContext:   pipeDialer,
		HandshakeTimeout: 5 * time.Second,
	}
	wsHeaders := http.Header{}
	wsHeaders.Set("Authorization", "Bearer pipe-secret-tok")
	wsConn, _, err := wsDialer.Dial("ws://vpangn.pipe/api/v1/ws/events", wsHeaders)
	if err != nil {
		t.Fatalf("WebSocket dial over Named Pipe failed: %v", err)
	}
	defer wsConn.Close()

	_ = wsConn.SetReadDeadline(time.Now().Add(3 * time.Second))
	var firstEv WSEvent
	if err := wsConn.ReadJSON(&firstEv); err != nil {
		t.Fatalf("read initial WS snapshot over Named Pipe failed: %v", err)
	}
	if firstEv.Type != "snapshot" {
		t.Fatalf("expected initial WS event 'snapshot', got %q", firstEv.Type)
	}

	// Trigger POST /api/v1/system/reset-network and verify WS pushes network_recovery over Named Pipe
	resetReq, _ := http.NewRequest(http.MethodPost, "http://vpangn.pipe/api/v1/system/reset-network", nil)
	resetReq.Header.Set("Authorization", "Bearer pipe-secret-tok")
	resetResp, err := httpClient.Do(resetReq)
	if err != nil {
		t.Fatalf("POST /api/v1/system/reset-network failed: %v", err)
	}
	resetResp.Body.Close()
	if resetResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on reset-network, got %d", resetResp.StatusCode)
	}

	gotRecovery := false
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		_ = wsConn.SetReadDeadline(deadline)
		var ev WSEvent
		if err := wsConn.ReadJSON(&ev); err != nil {
			t.Fatalf("read WS event waiting for network_recovery failed: %v", err)
		}
		if ev.Type == "network_recovery" {
			gotRecovery = true
			break
		}
	}
	if !gotRecovery {
		t.Fatalf("did not receive network_recovery WebSocket event over Named Pipe")
	}
}
