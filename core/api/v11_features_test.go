package api_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/vpangn/vpangn/core/api"
	"github.com/vpangn/vpangn/core/parser"
	"github.com/vpangn/vpangn/core/schema"
)

func TestV11ClashSubscriptionGroupingRealDelaySpeedTestAndUtilities(t *testing.T) {
	// 1. Start a local test HTTP endpoint for Real Delay & SpeedTest verification
	payload256KB := bytes.Repeat([]byte("VPangN1234567890"), 16*1024)
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/generate_204" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload256KB)
	}))
	defer targetSrv.Close()

	// 2. Start a local HTTP CONNECT proxy listener representing an imported custom HTTP proxy node
	proxyLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen mock proxy: %v", err)
	}
	defer proxyLn.Close()
	proxySrv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodConnect {
				destConn, err := net.Dial("tcp", r.Host)
				if err != nil {
					http.Error(w, err.Error(), http.StatusBadGateway)
					return
				}
				hj, ok := w.(http.Hijacker)
				if !ok {
					_ = destConn.Close()
					http.Error(w, "hijack unsupported", http.StatusInternalServerError)
					return
				}
				clientConn, _, err := hj.Hijack()
				if err != nil {
					_ = destConn.Close()
					return
				}
				_, _ = clientConn.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))
				go func() {
					defer destConn.Close()
					defer clientConn.Close()
					buf := make([]byte, 32*1024)
					for {
						n, rErr := clientConn.Read(buf)
						if n > 0 {
							_, _ = destConn.Write(buf[:n])
						}
						if rErr != nil {
							return
						}
					}
				}()
				go func() {
					defer destConn.Close()
					defer clientConn.Close()
					buf := make([]byte, 32*1024)
					for {
						n, rErr := destConn.Read(buf)
						if n > 0 {
							_, _ = clientConn.Write(buf[:n])
						}
						if rErr != nil {
							return
						}
					}
				}()
				return
			}
			http.Error(w, "CONNECT required", http.StatusMethodNotAllowed)
		}),
	}
	go func() { _ = proxySrv.Serve(proxyLn) }()
	defer proxySrv.Close()

	proxyHost, proxyPortStr, _ := net.SplitHostPort(proxyLn.Addr().String())
	proxyPort, _ := strconv.Atoi(proxyPortStr)

	// 3. Mock Clash YAML subscription server returning HTTP proxy nodes + dead node + userinfo + Profile-Title
	clashYAML := "proxies:\n" +
		"  - name: \"🇭🇰 香港高速 01\"\n" +
		"    type: http\n" +
		"    server: " + proxyHost + "\n" +
		"    port: " + strconv.Itoa(proxyPort) + "\n" +
		"  - name: \"🇯🇵 東京重複 01\"\n" +
		"    type: http\n" +
		"    server: " + proxyHost + "\n" +
		"    port: " + strconv.Itoa(proxyPort) + "\n" +
		"  - name: \"🇺🇸 離線測試節點\"\n" +
		"    type: http\n" +
		"    server: 127.0.0.1\n" +
		"    port: 1\n"

	subSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Subscription-Userinfo", "upload=1073741824; download=2147483648; total=107374182400; expire=1893456000")
		w.Header().Set("Profile-Title", "base64:"+base64.StdEncoding.EncodeToString([]byte("唯鵬鵬極速機場")))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(clashYAML))
	}))
	defer subSrv.Close()

	// 4. Create isolated VPangN API server
	cfg := schema.NewDefaultConfig()
	cfg.Warp.Enabled = false
	cfg.Engine.MixedInbound.Port = allocFreePort(t)
	cfg.Engine.MixedInbound.SetSystemProxy = false
	cfg.Shields.Level = schema.ShieldsOff

	srv, err := api.NewServer(api.ServerOptions{
		DataDir:       t.TempDir(),
		InitialConfig: cfg,
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	defer func() { _ = srv.Shutdown(t.Context()) }()
	h := srv.Handler()

	// 5. Import Clash YAML subscription -> verify SubscriptionConfig, AutoGroupTag, traffic info, title
	subResp := doJSON(t, h, http.MethodPost, "/api/v1/import/subscription", map[string]any{
		"url":           subSrv.URL,
		"add_to_config": true,
	})
	if subResp.Code != http.StatusOK {
		t.Fatalf("import subscription status=%d body=%s", subResp.Code, subResp.Body.String())
	}
	var subOut struct {
		Subscription *schema.SubscriptionConfig `json:"subscription"`
		Nodes        []schema.NodeConfig        `json:"nodes"`
	}
	if err := json.Unmarshal(subResp.Body.Bytes(), &subOut); err != nil {
		t.Fatalf("decode subOut: %v", err)
	}
	if subOut.Subscription == nil || subOut.Subscription.Name != "唯鵬鵬極速機場" {
		t.Fatalf("expected Profile-Title '唯鵬鵬極速機場', got %+v", subOut.Subscription)
	}
	if subOut.Subscription.NodeCount != 3 || !strings.HasPrefix(subOut.Subscription.AutoGroupTag, "sub-auto-") {
		t.Fatalf("unexpected subscription metadata: %+v", subOut.Subscription)
	}
	if subOut.Subscription.TrafficInfo == nil || subOut.Subscription.TrafficInfo.TotalBytes != 107374182400 {
		t.Fatalf("expected parsed Subscription-Userinfo traffic, got %+v", subOut.Subscription.TrafficInfo)
	}

	// 6. Connect -> verify sing-box starts with per-subscription urltest AutoGroupTag & hot-switches to individual node!
	connResp := doJSON(t, h, http.MethodPost, "/api/v1/connect", nil)
	if connResp.Code != http.StatusOK {
		t.Fatalf("connect failed (%d): %s", connResp.Code, connResp.Body.String())
	}
	var st map[string]any
	_ = json.Unmarshal(connResp.Body.Bytes(), &st)
	if st["selected_outbound"] != subOut.Subscription.AutoGroupTag {
		t.Fatalf("expected proxy-select auto-selected %q, got %v", subOut.Subscription.AutoGroupTag, st["selected_outbound"])
	}

	// Hot-switch to a specific individual node inside the subscription without restarting sing-box!
	selResp := doJSON(t, h, http.MethodPut, "/api/v1/groups/proxy-select/select", map[string]any{
		"outbound": "🇭🇰 香港高速 01",
	})
	if selResp.Code != http.StatusOK {
		t.Fatalf("select individual node failed (%d): %s", selResp.Code, selResp.Body.String())
	}

	// 7. Run BOTH TCPing + Real Delay against local test server through sing-box outbounds!
	pingResp := doJSON(t, h, http.MethodPost, "/api/v1/nodes/ping", map[string]any{
		"subscription_id": subOut.Subscription.ID,
		"mode":            "both",
		"test_url":        targetSrv.URL + "/generate_204",
		"timeout_ms":      3000,
	})
	if pingResp.Code != http.StatusOK {
		t.Fatalf("ping both failed (%d): %s", pingResp.Code, pingResp.Body.String())
	}
	var pingOut struct {
		Results []struct {
			Tag         string `json:"tag"`
			TCPingMs    int    `json:"tcping_ms"`
			RealDelayMs int    `json:"real_delay_ms"`
			Reachable   bool   `json:"reachable"`
		} `json:"results"`
	}
	_ = json.Unmarshal(pingResp.Body.Bytes(), &pingOut)
	if len(pingOut.Results) != 3 {
		t.Fatalf("expected 3 ping results, got %d", len(pingOut.Results))
	}
	for _, r := range pingOut.Results {
		if strings.Contains(r.Tag, "香港") && (!r.Reachable || r.TCPingMs <= 0 || r.RealDelayMs <= 0) {
			t.Fatalf("expected 香港 node TCPing & RealDelay > 0, got %+v", r)
		}
		if strings.Contains(r.Tag, "離線") && r.Reachable {
			t.Fatalf("expected 離線 node unreachable, got %+v", r)
		}
	}

	// 8. Run Real Download Speed Test through the working proxy node!
	speedResp := doJSON(t, h, http.MethodPost, "/api/v1/nodes/speedtest", map[string]any{
		"tags":       []string{"🇭🇰 香港高速 01"},
		"test_url":   targetSrv.URL + "/payload",
		"timeout_ms": 4000,
	})
	if speedResp.Code != http.StatusOK {
		t.Fatalf("speedtest failed (%d): %s", speedResp.Code, speedResp.Body.String())
	}
	var speedOut struct {
		Results []struct {
			Tag       string  `json:"tag"`
			SpeedMBps float64 `json:"speed_mbps"`
			BytesRead int64   `json:"bytes_read"`
			Reachable bool    `json:"reachable"`
		} `json:"results"`
	}
	_ = json.Unmarshal(speedResp.Body.Bytes(), &speedOut)
	if len(speedOut.Results) != 1 || !speedOut.Results[0].Reachable || speedOut.Results[0].BytesRead < int64(len(payload256KB)) || speedOut.Results[0].SpeedMBps <= 0 {
		t.Fatalf("unexpected speedtest result: %+v", speedOut.Results)
	}

	// 9. Sort, Deduplicate (removes duplicate 東京重複 01), PruneDead (removes 離線測試節點)
	if r := doJSON(t, h, http.MethodPost, "/api/v1/nodes/sort", map[string]any{"by": "real_delay"}); r.Code != http.StatusOK {
		t.Fatalf("sort failed: %d %s", r.Code, r.Body.String())
	}
	dedupResp := doJSON(t, h, http.MethodPost, "/api/v1/nodes/deduplicate", nil)
	if dedupResp.Code != http.StatusOK || !strings.Contains(dedupResp.Body.String(), `"removed":1`) {
		t.Fatalf("expected 1 duplicate removed, got %d %s", dedupResp.Code, dedupResp.Body.String())
	}
	pruneResp := doJSON(t, h, http.MethodPost, "/api/v1/nodes/prune-dead", nil)
	if pruneResp.Code != http.StatusOK || !strings.Contains(pruneResp.Body.String(), `"removed":1`) {
		t.Fatalf("expected 1 dead node pruned, got %d %s", pruneResp.Code, pruneResp.Body.String())
	}

	// 10. Routing mode switch (global -> direct -> rule), Logs, Connections
	for _, rm := range []string{"global", "direct", "rule"} {
		rmResp := doJSON(t, h, http.MethodPut, "/api/v1/routing/mode", map[string]any{"routing_mode": rm})
		if rmResp.Code != http.StatusOK {
			t.Fatalf("routing mode %s failed: %d %s", rm, rmResp.Code, rmResp.Body.String())
		}
	}
	logsResp := doJSON(t, h, http.MethodGet, "/api/v1/logs?limit=50", nil)
	if logsResp.Code != http.StatusOK || !strings.Contains(logsResp.Body.String(), "sing-box") {
		t.Fatalf("expected core logs, got %d %s", logsResp.Code, logsResp.Body.String())
	}
	connsResp := doJSON(t, h, http.MethodGet, "/api/v1/connections", nil)
	if connsResp.Code != http.StatusOK {
		t.Fatalf("connections failed: %d %s", connsResp.Code, connsResp.Body.String())
	}

	// 11. URI export + QR PNG generation round-trip
	sampleVLESS, err := parser.ParseURI("vless://11111111-2222-3333-4444-555555555555@example.com:443?security=reality&sni=www.microsoft.com&fp=chrome&pbk=abc123&sid=01ab&flow=xtls-rprx-vision#HK-Test")
	if err != nil {
		t.Fatalf("ParseURI: %v", err)
	}
	exported, err := parser.ExportNodeURI(sampleVLESS)
	if err != nil || !strings.HasPrefix(exported, "vless://") {
		t.Fatalf("ExportNodeURI failed: %q err=%v", exported, err)
	}
	reparsed, err := parser.ParseURI(exported)
	if err != nil || reparsed.Auth.UUID != sampleVLESS.Auth.UUID || !reparsed.TLS.Reality.Enabled {
		t.Fatalf("URI round-trip mismatch: %+v err=%v", reparsed, err)
	}
	qrB64, err := parser.GenerateQRCodeBase64(exported, 256)
	if err != nil || len(qrB64) < 100 {
		t.Fatalf("GenerateQRCodeBase64 failed: len=%d err=%v", len(qrB64), err)
	}

	// 12. Delete subscription cleanly removes its nodes
	delResp := doJSON(t, h, http.MethodDelete, "/api/v1/subscriptions/"+subOut.Subscription.ID, nil)
	if delResp.Code != http.StatusOK {
		t.Fatalf("delete subscription failed: %d %s", delResp.Code, delResp.Body.String())
	}
	_ = doJSON(t, h, http.MethodPost, "/api/v1/disconnect", nil)
}

func allocFreePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("alloc free port: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

func doJSON(t *testing.T, h http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}
