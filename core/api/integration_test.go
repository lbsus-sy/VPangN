package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/vpangn/vpangn/core/engine"
	"github.com/vpangn/vpangn/core/schema"
)

// startMockHTTPProxy starts a real lightweight HTTP forward & CONNECT proxy server on loopback
// that counts every routed connection atomically so tests can prove which node handled traffic.
func startMockHTTPProxy(t *testing.T, nodeName string, hitCounter *atomic.Int64) (host string, port int, cleanup func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen mock proxy %s: %v", nodeName, err)
	}

	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hitCounter.Add(1)
			if r.Method == http.MethodConnect {
				destConn, dialErr := net.DialTimeout("tcp", r.Host, 3*time.Second)
				if dialErr != nil {
					http.Error(w, dialErr.Error(), http.StatusBadGateway)
					return
				}
				hj, ok := w.(http.Hijacker)
				if !ok {
					_ = destConn.Close()
					http.Error(w, "hijack unsupported", http.StatusInternalServerError)
					return
				}
				clientConn, bufRW, hjErr := hj.Hijack()
				if hjErr != nil {
					_ = destConn.Close()
					return
				}
				_, _ = bufRW.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
				_ = bufRW.Flush()

				go func() {
					defer destConn.Close()
					defer clientConn.Close()
					_, _ = io.Copy(destConn, bufRW)
				}()
				go func() {
					defer destConn.Close()
					defer clientConn.Close()
					_, _ = io.Copy(clientConn, destConn)
				}()
				return
			}

			// Plain HTTP forward request
			outReq := r.Clone(r.Context())
			outReq.RequestURI = ""
			resp, err := http.DefaultTransport.RoundTrip(outReq)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
			defer resp.Body.Close()
			for k, vals := range resp.Header {
				for _, v := range vals {
					w.Header().Add(k, v)
				}
			}
			w.Header().Set("X-VPangN-Upstream", nodeName)
			w.WriteHeader(resp.StatusCode)
			_, _ = io.Copy(w, resp.Body)
		}),
	}
	go func() { _ = srv.Serve(ln) }()

	tcpAddr := ln.Addr().(*net.TCPAddr)
	return tcpAddr.IP.String(), tcpAddr.Port, func() {
		_ = srv.Close()
		_ = ln.Close()
	}
}

// TestControlAPIUnitEndpoints verifies REST validation, QX conversion, URI import, and rule testing
// using pure in-memory httptest.ResponseRecorder (zero network sockets required).
func TestControlAPIUnitEndpoints(t *testing.T) {
	srv, err := NewServer(ServerOptions{
		DataDir:   t.TempDir(),
		AuthToken: "unit-token-123",
	})
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}
	defer func() {
		_ = srv.Shutdown(context.Background())
	}()

	handler := srv.Handler()

	// 1. Health endpoint does not require auth
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/health", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), ProductSlogan) {
		t.Fatalf("unexpected health response: code=%d body=%s", rec.Code, rec.Body.String())
	}

	// 2. Auth enforcement check
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/status", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rec.Code)
	}

	// 3. JSON Schema export endpoint
	req := httptest.NewRequest(http.MethodGet, "/api/v1/config/schema", nil)
	req.Header.Set("Authorization", "Bearer unit-token-123")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "VPangNConfig") {
		t.Fatalf("unexpected schema response: code=%d", rec.Code)
	}

	// 4. Quantumult X rule conversion endpoint
	qxBody, _ := json.Marshal(map[string]any{
		"tag":            "qx-ai-extra",
		"name":           "QX AI Extra",
		"content":        "HOST-SUFFIX, perplexity.ai, AI\nHOST, api.deepseek.com, AI\n",
		"save_to_config": true,
	})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/rules/convert-qx", bytes.NewReader(qxBody))
	req.Header.Set("Authorization", "Bearer unit-token-123")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "qx-ai-extra.srs") {
		t.Fatalf("convert-qx failed: code=%d body=%s", rec.Code, rec.Body.String())
	}

	// 5. URI batch import endpoint
	uriBody, _ := json.Marshal(map[string]any{
		"text":          "trojan://secret@hk.example.com:443#HK-Fast\n",
		"add_to_config": true,
	})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/import/uri", bytes.NewReader(uriBody))
	req.Header.Set("Authorization", "Bearer unit-token-123")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"count":1`) {
		t.Fatalf("import/uri failed: code=%d body=%s", rec.Code, rec.Body.String())
	}

	// 6. Instant rule hit tester endpoint
	testRuleBody, _ := json.Marshal(engine.RuleMatchQuery{
		Input: "https://ads.doubleclick.net/pixel.gif",
	})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/routing/test", bytes.NewReader(testRuleBody))
	req.Header.Set("Authorization", "Bearer unit-token-123")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"layer":"shields"`) {
		t.Fatalf("routing/test failed: code=%d body=%s", rec.Code, rec.Body.String())
	}
}

// TestE2EProxyStartHotSwitchAndShieldsAdBlock runs a real end-to-end verification:
//  1. Starts real sing-box v1.14.9 proxy via core/api
//  2. Routes live HTTP traffic through Node-A
//  3. Performs millisecond zero-restart hot-switch from Node-A -> Node-B (verifying StartCount stays 1!)
//  4. Blocks test ad domain `ad.test.vpangn.local` via compiled binary .srs Shields rule,
//     increments today's ad-block stats, and pushes a real-time WebSocket pulse event!
func TestE2EProxyStartHotSwitchAndShieldsAdBlock(t *testing.T) {
	// Skip gracefully only if running inside a socket-restricted environment
	probeLn, probeErr := net.Listen("tcp", "127.0.0.1:0")
	if probeErr != nil {
		t.Skipf("loopback TCP sockets unavailable in this sandbox: %v", probeErr)
	}
	probeAddr := probeLn.Addr().String()
	probeConn, dialErr := net.DialTimeout("tcp", probeAddr, 500*time.Millisecond)
	_ = probeLn.Close()
	if dialErr != nil {
		t.Skipf("loopback TCP connect blocked in this sandbox (%v); run with network/socket permission for E2E verification", dialErr)
	}
	_ = probeConn.Close()

	// 1. Local target echo HTTP server
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("VPANGN-TARGET-OK"))
	}))
	defer targetSrv.Close()

	// 2. Two mock upstream proxy nodes (Node-A and Node-B)
	var hitsA, hitsB atomic.Int64
	hostA, portA, stopA := startMockHTTPProxy(t, "Node-A", &hitsA)
	defer stopA()
	hostB, portB, stopB := startMockHTTPProxy(t, "Node-B", &hitsB)
	defer stopB()

	// Pick a free ephemeral port for sing-box mixed inbound
	mixedLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("allocate mixed port: %v", err)
	}
	mixedPort := mixedLn.Addr().(*net.TCPAddr).Port
	_ = mixedLn.Close()

	// 3. Prepare VPangNConfig with Node-A, Node-B, Shields + test ad domain
	cfg := schema.NewDefaultConfig()
	cfg.Meta.ActiveMode = schema.ModeCustom
	cfg.Warp.Enabled = false // Disable external Cloudflare API calls in deterministic local E2E test
	cfg.Engine.LogLevel = "warn"
	cfg.Engine.MixedInbound.Enabled = true
	cfg.Engine.MixedInbound.Listen = "127.0.0.1"
	cfg.Engine.MixedInbound.Port = mixedPort
	cfg.Engine.MixedInbound.SetSystemProxy = false
	cfg.Engine.ClashAPI.ExternalController = "" // In-process selector switching needs no extra port
	cfg.Routing.AutoDetectInterface = false
	// Keep local DNS simple (avoid remote DoH dial in offline local test)
	cfg.DNS.Servers = []schema.DNSServerConfig{
		{Tag: "dns-local", Type: "local"},
	}
	cfg.DNS.FinalServer = "dns-local"
	// Route everything cleanly through proxy-select (disable LAN-direct rule so 127.0.0.1 target traverses proxy-select!)
	cfg.Routing.Rules = []schema.RouteRuleConfig{}
	cfg.Routing.FinalOutbound = schema.TagProxySelect

	cfg.Nodes = []schema.NodeConfig{
		{
			ID:      "node-a",
			Tag:     "Node-A",
			Type:    schema.NodeHTTP,
			Server:  hostA,
			Port:    portA,
			Enabled: true,
		},
		{
			ID:      "node-b",
			Tag:     "Node-B",
			Type:    schema.NodeHTTP,
			Server:  hostB,
			Port:    portB,
			Enabled: true,
		},
	}
	cfg.Groups = []schema.PolicyGroupConfig{
		{
			ID:       "grp-proxy-select",
			Tag:      schema.TagProxySelect,
			Name:     "主節點選擇",
			Type:     schema.GroupSelector,
			Members:  []string{"Node-A", "Node-B", schema.TagDirect},
			Selected: "Node-A",
		},
	}
	cfg.Shields.Level = schema.ShieldsStandard
	cfg.Shields.BlockQUICForAds = true
	cfg.Shields.BlocklistDomains = []string{"ad.test.vpangn.local"}

	// 4. Start VPangN Control API server
	token := "e2e-secret-token"
	apiSrv, err := NewServer(ServerOptions{
		DataDir:       t.TempDir(),
		AuthToken:     token,
		InitialConfig: cfg,
	})
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}
	apiLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen api: %v", err)
	}
	apiAddr := apiLn.Addr().String()
	go func() { _ = apiSrv.Serve(apiLn) }()
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = apiSrv.Shutdown(ctx)
	}()

	apiDo := func(method, path string, body any) *http.Response {
		var r io.Reader
		if body != nil {
			raw, _ := json.Marshal(body)
			r = bytes.NewReader(raw)
		}
		req, reqErr := http.NewRequest(method, "http://"+apiAddr+path, r)
		if reqErr != nil {
			t.Fatalf("new request: %v", reqErr)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, doErr := http.DefaultClient.Do(req)
		if doErr != nil {
			t.Fatalf("api %s %s failed: %v", method, path, doErr)
		}
		return resp
	}

	// 5. Connect WebSocket client to observe live Shields pulse & status events
	wsURL := fmt.Sprintf("ws://%s/api/v1/ws/events?token=%s", apiAddr, token)
	wsConn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("websocket dial failed: %v", err)
	}
	defer wsConn.Close()

	wsEvents := make(chan WSEvent, 64)
	go func() {
		for {
			_, msg, readErr := wsConn.ReadMessage()
			if readErr != nil {
				return
			}
			var ev WSEvent
			if json.Unmarshal(msg, &ev) == nil {
				wsEvents <- ev
			}
		}
	}()

	// 6. Start the proxy engine via POST /api/v1/connect
	resp := apiDo(http.MethodPost, "/api/v1/connect", nil)
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("connect failed (%d): %s", resp.StatusCode, string(b))
	}
	var startStatus engine.EngineStatus
	_ = json.NewDecoder(resp.Body).Decode(&startStatus)
	resp.Body.Close()

	if !startStatus.Running || startStatus.StartCount != 1 || startStatus.SelectedOutbound != "Node-A" {
		t.Fatalf("unexpected initial engine status: %+v", startStatus)
	}
	if startStatus.SemanticState != schema.SemanticNodeAccelerated {
		t.Fatalf("expected semantic state %s, got %s", schema.SemanticNodeAccelerated, startStatus.SemanticState)
	}

	// Build an HTTP client routing through sing-box's mixed-in proxy
	proxyURL, _ := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", mixedPort))
	proxyClient := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			Proxy:             http.ProxyURL(proxyURL),
			DisableKeepAlives: true,
		},
	}

	// 7. Traffic test #1 -> MUST traverse Node-A
	r1, err := proxyClient.Get(targetSrv.URL + "/step1")
	if err != nil {
		t.Fatalf("proxied request via Node-A failed: %v", err)
	}
	body1, _ := io.ReadAll(r1.Body)
	r1.Body.Close()
	if r1.StatusCode != http.StatusOK || string(body1) != "VPANGN-TARGET-OK" {
		t.Fatalf("unexpected proxied response #1: %d %q", r1.StatusCode, string(body1))
	}
	if hitsA.Load() < 1 || hitsB.Load() != 0 {
		t.Fatalf("expected traffic routed through Node-A only, got hitsA=%d hitsB=%d", hitsA.Load(), hitsB.Load())
	}

	// 8. Millisecond Hot-Switch Node-A -> Node-B WITHOUT restarting sing-box!
	switchStart := time.Now()
	swResp := apiDo(http.MethodPut, "/api/v1/groups/"+schema.TagProxySelect+"/select", map[string]string{
		"outbound": "Node-B",
	})
	switchElapsed := time.Since(switchStart)
	if swResp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(swResp.Body)
		t.Fatalf("hot-switch failed (%d): %s", swResp.StatusCode, string(b))
	}
	var swBody struct {
		Switched bool                `json:"switched"`
		Status   engine.EngineStatus `json:"status"`
	}
	_ = json.NewDecoder(swResp.Body).Decode(&swBody)
	swResp.Body.Close()

	if !swBody.Switched || swBody.Status.SelectedOutbound != "Node-B" {
		t.Fatalf("hot-switch did not activate Node-B: %+v", swBody)
	}
	if swBody.Status.StartCount != 1 {
		t.Fatalf("hot-switch MUST NOT restart engine! Expected StartCount=1, got %d", swBody.Status.StartCount)
	}
	t.Logf("Hot-switch Node-A -> Node-B completed in %v with StartCount=%d (zero restart)", switchElapsed, swBody.Status.StartCount)

	// 9. Traffic test #2 -> MUST immediately traverse Node-B!
	prevA := hitsA.Load()
	r2, err := proxyClient.Get(targetSrv.URL + "/step2")
	if err != nil {
		t.Fatalf("proxied request via Node-B failed: %v", err)
	}
	body2, _ := io.ReadAll(r2.Body)
	r2.Body.Close()
	if r2.StatusCode != http.StatusOK || string(body2) != "VPANGN-TARGET-OK" {
		t.Fatalf("unexpected proxied response #2: %d %q", r2.StatusCode, string(body2))
	}
	if hitsA.Load() != prevA || hitsB.Load() < 1 {
		t.Fatalf("expected traffic switched to Node-B, got hitsA=%d (was %d) hitsB=%d", hitsA.Load(), prevA, hitsB.Load())
	}

	// 10. Shields Ad-Block test -> send real HTTP request AND CONNECT tunnel to `ad.test.vpangn.local`
	//     Must be blocked by compiled binary .srs Shields rule, counted in stats, and pulsed on WebSocket!
	adHTTPResp, adHTTPErr := proxyClient.Get("http://ad.test.vpangn.local/ads.js")
	if adHTTPErr == nil {
		adHTTPResp.Body.Close()
		if adHTTPResp.StatusCode == http.StatusOK {
			t.Fatalf("expected HTTP request to ad.test.vpangn.local to be BLOCKED, got 200 OK")
		}
	}

	// Also verify HTTPS CONNECT tunnel to ad.test.vpangn.local:443 closes immediately upon TLS ClientHello
	rawConn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", mixedPort), 3*time.Second)
	if err != nil {
		t.Fatalf("dial mixed proxy for ad block check: %v", err)
	}
	_, _ = fmt.Fprintf(rawConn, "CONNECT ad.test.vpangn.local:443 HTTP/1.1\r\nHost: ad.test.vpangn.local:443\r\n\r\n")
	_ = rawConn.SetDeadline(time.Now().Add(3 * time.Second))
	br := bufio.NewReader(rawConn)
	adResp, adReadErr := http.ReadResponse(br, &http.Request{Method: http.MethodConnect})
	if adReadErr == nil && adResp != nil && adResp.StatusCode == http.StatusOK {
		// sing-box mixed inbound accepts CONNECT to sniff ClientHello, then rejects via shields-block!
		_, _ = rawConn.Write([]byte("GET / HTTP/1.1\r\nHost: ad.test.vpangn.local\r\n\r\n"))
		buf := make([]byte, 64)
		n, tunnelErr := br.Read(buf)
		if tunnelErr == nil && n > 0 {
			_ = rawConn.Close()
			t.Fatalf("expected CONNECT tunnel to ad.test.vpangn.local:443 to be rejected, but received %d bytes", n)
		}
	}
	_ = rawConn.Close()

	// Verify Shields stats incremented
	var statsSnap struct {
		TodayBlockedCount int64 `json:"today_blocked_count"`
		TodaySavedBytes   int64 `json:"today_saved_bytes"`
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		stResp := apiDo(http.MethodGet, "/api/v1/shields/stats", nil)
		_ = json.NewDecoder(stResp.Body).Decode(&statsSnap)
		stResp.Body.Close()
		if statsSnap.TodayBlockedCount >= 1 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if statsSnap.TodayBlockedCount < 1 || statsSnap.TodaySavedBytes <= 0 {
		t.Fatalf("expected Shields today_blocked_count >= 1 & saved bytes > 0, got %+v", statsSnap)
	}

	// Verify real-time WebSocket received shields_pulse event
	gotPulse := false
	pulseTimeout := time.After(3 * time.Second)
	for !gotPulse {
		select {
		case ev := <-wsEvents:
			if ev.Type == "shields_pulse" {
				raw, _ := json.Marshal(ev.Data)
				if strings.Contains(string(raw), "ad.test.vpangn.local") {
					gotPulse = true
				}
			}
		case <-pulseTimeout:
			t.Fatalf("timed out waiting for WebSocket shields_pulse event for ad.test.vpangn.local")
		}
	}

	// 11. Disconnect cleanly
	discResp := apiDo(http.MethodPost, "/api/v1/disconnect", nil)
	if discResp.StatusCode != http.StatusOK {
		t.Fatalf("disconnect failed: %d", discResp.StatusCode)
	}
	discResp.Body.Close()
}
