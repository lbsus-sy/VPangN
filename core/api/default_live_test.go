package api

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vpangn/vpangn/core/engine"
	"github.com/vpangn/vpangn/core/schema"
	"github.com/vpangn/vpangn/core/shields"
	"github.com/vpangn/vpangn/core/warp"
)

func canDialLoopback() bool {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return false
	}
	defer ln.Close()
	c, err := net.DialTimeout("tcp", ln.Addr().String(), 500*time.Millisecond)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

func pickFreePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("pickFreePort failed: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

// TestDefaultConfigVerbatimStartsSingBoxAcrossAllModes ensures an unmodified
// schema.NewDefaultConfig() (including default DNS servers, Shields .srs, WARP endpoint,
// legacy "detour":"direct" auto-heal, all 3 Shields tiers, and Chain/Detour) starts
// sing-box v1.14.9 cleanly without any runtime errors!
func TestDefaultConfigVerbatimStartsSingBoxAcrossAllModes(t *testing.T) {
	if !canDialLoopback() {
		t.Skip("loopback sockets blocked in sandbox; run with socket permission")
	}

	dir := t.TempDir()
	shieldMgr := shields.NewManager(dir)
	shieldStats := shields.NewStatsTracker(49152, filepath.Join(dir, "stats.json"))
	eng := engine.NewSingBoxEngine(shieldMgr, shieldStats)
	defer func() { _ = eng.Stop() }()

	privKey, pubKey, err := warp.GenerateKeyPair()
	if err != nil {
		t.Fatalf("GenerateKeyPair failed: %v", err)
	}
	dummyWarp := &warp.Account{
		AccountID:     "test-warp-acc",
		PrivateKey:    privKey,
		PublicKey:     pubKey,
		PeerPublicKey: warp.DefaultCloudflarePeerPublicKey,
		Reserved:      []uint8{1, 2, 3},
		IPv4:          "172.16.0.2/32",
		IPv6:          "2606:4700:110::2/128",
		EndpointHost:  "162.159.192.1",
		EndpointPort:  2408,
	}

	// 1. Default config verbatim (keeping default dns-remote DoH + dns-local UDP + Standard Shields + WARP!)
	cfg := schema.NewDefaultConfig()
	cfg.Engine.MixedInbound.Port = pickFreePort(t)
	cfg.Engine.MixedInbound.SetSystemProxy = false // Do not alter host registry during tests
	if err := eng.Start(context.Background(), cfg, engine.StartOptions{WarpAccount: dummyWarp}); err != nil {
		t.Fatalf("Start with verbatim NewDefaultConfig() failed: %v", err)
	}
	st := eng.Status()
	if !st.Running || st.SemanticState != schema.SemanticWarpProtected {
		t.Fatalf("expected running warp_protected, got %+v", st)
	}

	// 2. Legacy saved config that STILL had "detour": "direct" on dns-local MUST auto-heal!
	cfgLegacy, _ := cfg.Clone()
	for i := range cfgLegacy.DNS.Servers {
		if cfgLegacy.DNS.Servers[i].Tag == "dns-local" {
			cfgLegacy.DNS.Servers[i].Detour = schema.TagDirect
		}
	}
	if err := eng.Reload(context.Background(), cfgLegacy, engine.StartOptions{WarpAccount: dummyWarp}); err != nil {
		t.Fatalf("Reload with legacy dns-local detour='direct' must auto-heal, got: %v", err)
	}

	// 3. Aggressive Shields + Allowlist + Custom Blocklist
	cfgAgg, _ := cfg.Clone()
	cfgAgg.Shields.Level = schema.ShieldsAggressive
	cfgAgg.Shields.AllowlistDomains = []string{"example.com"}
	cfgAgg.Shields.BlocklistDomains = []string{"tracker.test.local"}
	if err := eng.Reload(context.Background(), cfgAgg, engine.StartOptions{WarpAccount: dummyWarp}); err != nil {
		t.Fatalf("Reload with Aggressive Shields + allowlist/blocklist failed: %v", err)
	}

	// 4. Shields Off + Custom VLESS REALITY node + Chain/Detour WARP landing
	rawPbk := make([]byte, 32)
	_, _ = rand.Read(rawPbk)
	cfgChain, _ := cfg.Clone()
	cfgChain.Shields.Level = schema.ShieldsOff
	cfgChain.Meta.ActiveMode = schema.ModeChainWarp
	cfgChain.Warp.ChainDetour.Enabled = true
	cfgChain.Nodes = []schema.NodeConfig{
		{
			ID:      "n-hk",
			Tag:     "HK-Test",
			Type:    schema.NodeVLESS,
			Server:  "127.0.0.1",
			Port:    443,
			Enabled: true,
			Auth:    schema.NodeAuthConfig{UUID: "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", Flow: "xtls-rprx-vision"},
			Transport: schema.NodeTransportConfig{Type: schema.TransportTCP},
			TLS: schema.NodeTLSConfig{
				Enabled:         true,
				ServerName:      "www.microsoft.com",
				UTLSFingerprint: "chrome",
				Reality: schema.RealityConfig{
					Enabled:   true,
					PublicKey: base64.RawURLEncoding.EncodeToString(rawPbk),
					ShortID:   "a1b2",
				},
			},
		},
	}
	if err := eng.Reload(context.Background(), cfgChain, engine.StartOptions{WarpAccount: dummyWarp}); err != nil {
		t.Fatalf("Reload with Custom Node + WARP Chain/Detour failed: %v", err)
	}
	if err := eng.SwitchGroupOutbound(schema.TagProxySelect, schema.TagWarpChain); err != nil {
		t.Fatalf("Hot-switch to warp-chain failed: %v", err)
	}
}

// TestLiveCloudflareWARPRegistrationAndProxyTrace verifies real end-to-end Cloudflare WARP
// registration and real proxied traffic when external network access is available.
func TestLiveCloudflareWARPRegistrationAndProxyTrace(t *testing.T) {
	if os.Getenv("VPANGN_LIVE_WARP_TEST") != "1" {
		t.Skip("set VPANGN_LIVE_WARP_TEST=1 to run live Cloudflare production WARP registration + trace test")
	}
	if !canDialLoopback() {
		t.Skip("loopback sockets blocked in sandbox")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	reg := warp.NewRegistrar()
	acc, err := reg.Register(ctx)
	if err != nil {
		t.Logf("LIVE WARP REGISTER ERROR: %v", err)
		t.Fatalf("Live Cloudflare WARP registration failed: %v", err)
	}
	t.Logf("LIVE WARP REGISTERED: id=%s ipv4=%s endpoint=%s:%d reserved=%v", acc.AccountID, acc.IPv4, acc.EndpointHost, acc.EndpointPort, acc.Reserved)

	dir := t.TempDir()
	shieldMgr := shields.NewManager(dir)
	shieldStats := shields.NewStatsTracker(49152, filepath.Join(dir, "stats.json"))
	eng := engine.NewSingBoxEngine(shieldMgr, shieldStats)
	defer func() { _ = eng.Stop() }()

	cfg := schema.NewDefaultConfig()
	port := pickFreePort(t)
	cfg.Engine.MixedInbound.Port = port
	cfg.Engine.MixedInbound.SetSystemProxy = false
	if err := eng.Start(ctx, cfg, engine.StartOptions{WarpAccount: acc}); err != nil {
		t.Fatalf("Start with live WARP account failed: %v", err)
	}

	proxyURL, _ := url.Parse("http://127.0.0.1:" + net.JoinHostPort("", "")[1:])
	_ = proxyURL
	client := &http.Client{
		Timeout: 12 * time.Second,
		Transport: &http.Transport{
			Proxy: func(_ *http.Request) (*url.URL, error) {
				return url.Parse("http://127.0.0.1:" + itoa(port))
			},
		},
	}

	resp, err := client.Get("https://1.1.1.1/cdn-cgi/trace")
	if err != nil {
		t.Fatalf("Live HTTP request through VPangN WARP proxy failed: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	text := string(body)
	t.Logf("LIVE WARP TRACE:\n%s", text)
	if !strings.Contains(text, "warp=on") && !strings.Contains(text, "warp=plus") {
		t.Fatalf("expected Cloudflare trace warp=on, got:\n%s", text)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits [20]byte
	i := len(digits)
	for n > 0 {
		i--
		digits[i] = byte('0' + n%10)
		n /= 10
	}
	return string(digits[i:])
}
