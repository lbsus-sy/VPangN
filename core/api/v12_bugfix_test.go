package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/sing-box/option"
	"github.com/vpangn/vpangn/core/api"
	"github.com/vpangn/vpangn/core/engine"
	"github.com/vpangn/vpangn/core/parser"
	"github.com/vpangn/vpangn/core/schema"
	"github.com/vpangn/vpangn/core/shields"
	"github.com/vpangn/vpangn/core/warp"
)

type staticWarpStore struct {
	acc *warp.Account
}

func (s *staticWarpStore) Load() (*warp.Account, error) {
	if s.acc == nil {
		return nil, os.ErrNotExist
	}
	return s.acc, nil
}
func (s *staticWarpStore) Save(acc *warp.Account) error { s.acc = acc; return nil }
func (s *staticWarpStore) Delete() error                { s.acc = nil; return nil }

// Bug 1 Regression: POST /api/v1/warp/register MUST serialize "reserved" as JSON int[] (e.g. [163,192,12]),
// NEVER as a Base64 string (which Go's []uint8 produces and breaks C# System.Text.Json List<int>).
func TestWarpRegisterReturnsIntArrayReserved(t *testing.T) {
	dir := t.TempDir()
	store := &staticWarpStore{
		acc: &warp.Account{
			AccountID:     "ee66d3ea-1234-4567-89ab-000000000001",
			PublicKey:     "pub-key-demo",
			PrivateKey:    "priv-key-secret",
			IPv4:          "172.16.0.2/32",
			IPv6:          "2606:4700:110::2/128",
			Reserved:      []uint8{163, 192, 12},
			EndpointHost:  "engage.cloudflareclient.com",
			EndpointPort:  2408,
			PeerPublicKey: warp.DefaultCloudflarePeerPublicKey,
		},
	}

	srv, err := api.NewServer(api.ServerOptions{
		DataDir:        dir,
		ShieldsManager: shields.NewManager(dir),
		WarpStore:      store,
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	defer func() { _ = srv.Shutdown(context.Background()) }()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/warp/register", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	raw := rec.Body.String()
	if !strings.Contains(raw, `"reserved":[163,192,12]`) {
		t.Fatalf("expected integer JSON array for reserved, got raw JSON: %s", raw)
	}

	var parsed struct {
		AccountID string `json:"account_id"`
		Reserved  []int  `json:"reserved"`
	}
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		t.Fatalf("failed to decode reserved as []int (C# List<int> parity): %v", err)
	}
	if len(parsed.Reserved) != 3 || parsed.Reserved[0] != 163 || parsed.Reserved[1] != 192 || parsed.Reserved[2] != 12 {
		t.Fatalf("unexpected reserved values: %+v", parsed.Reserved)
	}
}

// Bug 2 Regression: VLESS + WS + uTLS firefox nodes behind Cloudflare CDN / Railway (e.g. 104.25.10.12:443)
// must extract ?ed=2048 early data, sync Host <-> SNI, strip bracketed Host, and enforce http/1.1 ALPN.
func TestVLESSWSCloudflareRailwayNormalizationAndCompile(t *testing.T) {
	// Case A: Raw URI with double-encoded path=%2F%3Fed%3D2048, omitted host, alpn=h2,http/1.1, fp=firefox
	uriA := "vless://11111111-2222-3333-4444-555555555555@104.25.10.12:443?encryption=none&security=tls&sni=sg-demo.up.railway.app&fp=firefox&alpn=h2,http/1.1&type=ws&path=%252F%253Fed%253D2048#SG-Railway"
	nodeA, err := parser.ParseURI(uriA)
	if err != nil {
		t.Fatalf("ParseURI A: %v", err)
	}
	if nodeA.Transport.Path != "/" {
		t.Fatalf("expected clean path '/', got %q", nodeA.Transport.Path)
	}
	if nodeA.Transport.MaxEarlyData != 2048 || nodeA.Transport.EarlyDataHeader != "Sec-WebSocket-Protocol" {
		t.Fatalf("expected ed=2048 + Sec-WebSocket-Protocol, got ed=%d eh=%q", nodeA.Transport.MaxEarlyData, nodeA.Transport.EarlyDataHeader)
	}
	if nodeA.Transport.Host != "sg-demo.up.railway.app" {
		t.Fatalf("expected Host synced from SNI, got %q", nodeA.Transport.Host)
	}
	if len(nodeA.TLS.ALPN) != 1 || nodeA.TLS.ALPN[0] != "http/1.1" {
		t.Fatalf("expected ALPN=['http/1.1'], got %v", nodeA.TLS.ALPN)
	}

	// Case B: sing-box JSON subscription where headers.Host is an array ["sg-demo.up.railway.app"]
	sbJSON := `{
		"outbounds": [{
			"type": "vless",
			"tag": "SG-Railway-SB",
			"server": "104.17.0.1",
			"server_port": 443,
			"uuid": "11111111-2222-3333-4444-555555555555",
			"tls": {
				"enabled": true,
				"server_name": "sg-demo.up.railway.app",
				"utls": { "enabled": true, "fingerprint": "firefox" }
			},
			"transport": {
				"type": "ws",
				"path": "/vless?ed=2560",
				"headers": {
					"Host": ["sg-demo.up.railway.app"]
				}
			}
		}]
	}`
	sbNodes, _ := parser.ParseAutoContent(sbJSON)
	if len(sbNodes) != 1 {
		t.Fatalf("expected 1 sing-box node, got %d", len(sbNodes))
	}
	if sbNodes[0].Transport.Host != "sg-demo.up.railway.app" {
		t.Fatalf("expected clean Host without brackets, got %q", sbNodes[0].Transport.Host)
	}
	if sbNodes[0].Transport.Path != "/vless" || sbNodes[0].Transport.MaxEarlyData != 2560 {
		t.Fatalf("unexpected parsed sing-box WS transport: %+v", sbNodes[0].Transport)
	}

	// Case C: Legacy saved node with broken v1.1 fields auto-healed at compile time
	legacyNode := schema.NodeConfig{
		ID:      "legacy-ws-1",
		Tag:     "SG-Railway-Legacy",
		Type:    schema.NodeVLESS,
		Enabled: true,
		Server:  "172.64.145.13",
		Port:    443,
		Auth:    schema.NodeAuthConfig{UUID: "11111111-2222-3333-4444-555555555555", Flow: "xtls-rprx-vision"},
		Transport: schema.NodeTransportConfig{
			Type: schema.TransportWS,
			Path: "/?ed=2048",
			Host: "[sg-demo.up.railway.app]",
		},
		TLS: schema.NodeTLSConfig{
			Enabled:         true,
			ServerName:      "",
			ALPN:            []string{"h2", "http/1.1"},
			UTLSFingerprint: "firefox",
		},
	}

	cfg := schema.NewDefaultConfig()
	cfg.Warp.Enabled = false
	cfg.Nodes = []schema.NodeConfig{*nodeA, sbNodes[0], legacyNode}
	sbOpts, err := engine.CompileSingBoxOptions(cfg, engine.CompileOptions{})
	if err != nil {
		t.Fatalf("CompileSingBoxOptions: %v", err)
	}

	checked := 0
	for _, out := range sbOpts.Outbounds {
		if out.Tag != "SG-Railway" && out.Tag != "SG-Railway-SB" && out.Tag != "SG-Railway-Legacy" {
			continue
		}
		vlessOpts, ok := out.Options.(*option.VLESSOutboundOptions)
		if !ok {
			t.Fatalf("outbound %s not VLESSOutboundOptions", out.Tag)
		}
		if vlessOpts.Flow != "" {
			t.Fatalf("outbound %s kept invalid WS flow %q", out.Tag, vlessOpts.Flow)
		}
		if vlessOpts.TLS == nil || vlessOpts.TLS.ServerName != "sg-demo.up.railway.app" {
			t.Fatalf("outbound %s missing SNI: %+v", out.Tag, vlessOpts.TLS)
		}
		if len(vlessOpts.TLS.ALPN) != 1 || vlessOpts.TLS.ALPN[0] != "http/1.1" {
			t.Fatalf("outbound %s wrong ALPN: %v", out.Tag, vlessOpts.TLS.ALPN)
		}
		if vlessOpts.Transport == nil || vlessOpts.Transport.WebsocketOptions.MaxEarlyData == 0 {
			t.Fatalf("outbound %s missing WS MaxEarlyData", out.Tag)
		}
		hostHdr := vlessOpts.Transport.WebsocketOptions.Headers["Host"]
		if len(hostHdr) != 1 || hostHdr[0] != "sg-demo.up.railway.app" {
			t.Fatalf("outbound %s wrong WS Host header: %v", out.Tag, hostHdr)
		}
		if strings.Contains(vlessOpts.Transport.WebsocketOptions.Path, "ed=") {
			t.Fatalf("outbound %s still has ed= in WS path: %q", out.Tag, vlessOpts.Transport.WebsocketOptions.Path)
		}
		checked++
	}
	if checked != 3 {
		t.Fatalf("expected 3 compiled VLESS+WS outbounds, checked %d", checked)
	}
}

// Bug 3 Regression: VPangN Shields offline seed MUST block >= 95% of real-world ad/tracker test domains
// (fixing the 6% / 8-of-130 Ad Blocker Test bug) AND auto-upgrade stale v1 tiny seed .srs files.
func TestShieldsOfflineSeedBlocks95PercentRealAdTrackers(t *testing.T) {
	dir := t.TempDir()
	mgr := shields.NewManager(dir)
	cfg := schema.NewDefaultConfig()

	// Simulate an old v1 tiny .srs file on disk without seed_version.txt
	if err := os.MkdirAll(mgr.DataDir, 0o755); err != nil {
		t.Fatalf("mkdir shields: %v", err)
	}
	if err := os.WriteFile(filepath.Join(mgr.DataDir, "shields-adguard-dns.srs"), []byte("tiny-v1"), 0o644); err != nil {
		t.Fatalf("write legacy seed: %v", err)
	}

	sets, err := mgr.EnsureCompiledRuleSets(&cfg.Shields)
	if err != nil {
		t.Fatalf("EnsureCompiledRuleSets: %v", err)
	}
	if len(sets) < 2 {
		t.Fatalf("expected >=2 active standard shield sets, got %d", len(sets))
	}

	adTestDomains := []string{
		"pagead2.googlesyndication.com",
		"adservice.google.com",
		"ad.doubleclick.net",
		"google-analytics.com",
		"googletagmanager.com",
		"amazon-adsystem.com",
		"aax.amazon-adsystem.com",
		"ads.yahoo.com",
		"analytics.yahoo.com",
		"mc.yandex.ru",
		"an.yandex.ru",
		"analytics.tiktok.com",
		"ads-api.tiktok.com",
		"pixel.facebook.com",
		"ads-api.twitter.com",
		"ads.linkedin.com",
		"ads.pinterest.com",
		"events.reddit.com",
		"browser.sentry-cdn.com",
		"notify.bugsnag.com",
		"static.hotjar.com",
		"api.luckyorange.com",
		"cdn.mouseflow.com",
		"fwtracks.freshmarketer.com",
		"script.crazyegg.com",
		"api.mixpanel.com",
		"api.amplitude.com",
		"cdn.segment.com",
		"cdn.taboola.com",
		"widgets.outbrain.com",
		"gum.criteo.com",
		"ads.pubmatic.com",
		"unityads.unity3d.com",
		"events.data.microsoft.com",
		"metrics.icloud.com",
		"samsungads.com",
	}

	blocked := 0
	for _, dom := range adTestDomains {
		if hit, _ := shields.MatchDomain(dom, &cfg.Shields, sets); hit {
			blocked++
		} else {
			t.Logf("missed ad domain: %s", dom)
		}
	}
	pct := float64(blocked) * 100.0 / float64(len(adTestDomains))
	if pct < 95.0 {
		t.Fatalf("expected >= 95%% offline Shields block rate, got %.1f%% (%d/%d)", pct, blocked, len(adTestDomains))
	}

	// Ensure zero false positives on normal user websites
	safeDomains := []string{"google.com", "github.com", "youtube.com", "cloudflare.com", "openai.com", "wikipedia.org"}
	for _, dom := range safeDomains {
		if hit, tag := shields.MatchDomain(dom, &cfg.Shields, sets); hit {
			t.Fatalf("false positive: legitimate domain %q blocked by %s", dom, tag)
		}
	}
}

// Legacy v1.0 / v1.1 config migration must heal dns-local, stale fake-latency WARP IP, and WS nodes on load.
func TestLegacyConfigMigrationHealsDNSWarpAndWS(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")

	legacy := schema.NewDefaultConfig()
	legacy.DNS.Servers[1] = schema.DNSServerConfig{Tag: "dns-local", Type: "udp", Server: "1.1.1.1", ServerPort: 53}
	legacy.Warp.Endpoint.Address = "188.114.96.205"
	legacy.Warp.Endpoint.Port = 2408
	legacy.Warp.Endpoint.LastLatencyMs = 3
	legacy.Nodes = []schema.NodeConfig{
		{
			ID:        "n1",
			Tag:       "SG-Railway",
			Type:      schema.NodeVLESS,
			Enabled:   true,
			Server:    "104.25.10.12",
			Port:      443,
			Auth:      schema.NodeAuthConfig{UUID: "11111111-2222-3333-4444-555555555555"},
			Transport: schema.NodeTransportConfig{Type: schema.TransportWS, Path: "/?ed=2048", Host: "[sg.up.railway.app]"},
			TLS:       schema.NodeTLSConfig{Enabled: true, UTLSFingerprint: "firefox"},
		},
	}
	raw, _ := json.MarshalIndent(legacy, "", "  ")
	if err := os.WriteFile(cfgPath, raw, 0o600); err != nil {
		t.Fatalf("write legacy config: %v", err)
	}

	srv, err := api.NewServer(api.ServerOptions{
		DataDir:        dir,
		ConfigPath:     cfgPath,
		ShieldsManager: shields.NewManager(dir),
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	defer func() { _ = srv.Shutdown(context.Background()) }()

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/config", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /config failed: %d", rec.Code)
	}
	var got schema.VPangNConfig
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal migrated config: %v", err)
	}
	if got.DNS.Servers[1].Type != "local" {
		t.Fatalf("expected dns-local migrated to local, got %+v", got.DNS.Servers[1])
	}
	if got.Warp.Endpoint.Address != warp.DefaultWARPEndpointHost || got.Warp.Endpoint.LastLatencyMs != 0 {
		t.Fatalf("expected stale WARP IP reset to default, got %+v", got.Warp.Endpoint)
	}
	if got.Nodes[0].Transport.Host != "sg.up.railway.app" || got.Nodes[0].Transport.Path != "/" || got.Nodes[0].Transport.MaxEarlyData != 2048 {
		t.Fatalf("expected WS node auto-healed, got %+v", got.Nodes[0].Transport)
	}
}

// Verify GET /api/v1/system/active-delay and POST /api/v1/shields/update end-to-end.
func TestActiveDelayEndpointAndShieldsUpdateEndpoint(t *testing.T) {
	// Local HTTP 204 server & mock AdGuard filter server
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/generate_204" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("ETag", `"v12-test-etag"`)
		_, _ = w.Write([]byte("||ads.example-remote.test^\n||tracker.example-remote.test^\n||banner.example-remote.test^\n"))
	}))
	defer mockServer.Close()

	dir := t.TempDir()
	cfg := schema.NewDefaultConfig()
	cfg.Warp.Enabled = false
	cfg.Engine.MixedInbound.Port = 0
	cfg.Engine.MixedInbound.Enabled = false
	cfg.Engine.MixedInbound.SetSystemProxy = false
	cfg.Groups[0].Selected = schema.TagDirect
	cfg.Shields.Lists = []schema.ShieldListConfig{
		{
			ID:      "test-adguard",
			Tag:     "shields-custom-test",
			Name:    "Test AdGuard",
			Tier:    schema.ShieldsStandard,
			URL:     mockServer.URL + "/filter.txt",
			Format:  "adguard",
			Enabled: true,
		},
	}

	mgr := shields.NewManager(dir)
	mgr.HTTPClient = mockServer.Client()
	srv, err := api.NewServer(api.ServerOptions{
		DataDir:        dir,
		InitialConfig:  cfg,
		ShieldsManager: mgr,
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	defer func() { _ = srv.Shutdown(context.Background()) }()

	// 1. Update shields list from remote mock server
	recUpd := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recUpd, httptest.NewRequest(http.MethodPost, "/api/v1/shields/update", bytes.NewReader([]byte("{}"))))
	if recUpd.Code != http.StatusOK {
		t.Fatalf("POST /shields/update returned %d: %s", recUpd.Code, recUpd.Body.String())
	}
	var upd shields.ShieldsUpdateSummary
	if err := json.Unmarshal(recUpd.Body.Bytes(), &upd); err != nil {
		t.Fatalf("decode update summary: %v", err)
	}
	if upd.UpdatedCount != 1 || upd.TotalRules != 3 {
		t.Fatalf("expected 1 updated list with 3 rules, got %+v", upd)
	}

	// 2. Connect engine & check live active delay against local 204 endpoint
	recConn := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recConn, httptest.NewRequest(http.MethodPost, "/api/v1/connect", nil))
	if recConn.Code != http.StatusOK {
		t.Fatalf("POST /connect failed: %d %s", recConn.Code, recConn.Body.String())
	}

	recDelay := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recDelay, httptest.NewRequest(http.MethodGet, "/api/v1/system/active-delay?url="+mockServer.URL+"/generate_204", nil))
	if recDelay.Code != http.StatusOK {
		t.Fatalf("GET /active-delay failed: %d %s", recDelay.Code, recDelay.Body.String())
	}
	var delayRes engine.ActiveDelayResult
	if err := json.Unmarshal(recDelay.Body.Bytes(), &delayRes); err != nil {
		t.Fatalf("decode active delay: %v", err)
	}
	if !delayRes.Running || !delayRes.Reachable || delayRes.RealDelayMs <= 0 {
		t.Fatalf("expected live reachable active delay > 0ms, got %+v", delayRes)
	}
	if _, err := time.Parse(time.RFC3339, delayRes.TestedAt); err != nil {
		t.Fatalf("invalid tested_at timestamp: %q", delayRes.TestedAt)
	}
}
