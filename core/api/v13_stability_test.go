package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/vpangn/vpangn/core/api"
	"github.com/vpangn/vpangn/core/engine"
	"github.com/vpangn/vpangn/core/schema"
	"github.com/vpangn/vpangn/core/shields"
	"github.com/vpangn/vpangn/core/warp"
)

func TestV13WarpCompileSetsMtu1280AndIPv4DNSAndCacheFilePath(t *testing.T) {
	cfg := schema.NewDefaultConfig()
	cfg.Engine.TUN.Enabled = true
	cfg.Engine.TUN.MTU = 1500 // oversized legacy value must be clamped to <=1280 when WARP is enabled
	cfg.Warp.Enabled = true
	cfg.Warp.IPv6 = false

	cachePath := filepath.Join(t.TempDir(), "cache.db")
	acc := &warp.Account{
		AccountID:     "v13-test-acc",
		PrivateKey:    "YAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
		PublicKey:     "YAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
		PeerPublicKey: warp.DefaultCloudflarePeerPublicKey,
		IPv4:          "172.16.0.2/32",
		IPv6:          "2606:4700:110::2/128",
		Reserved:      []uint8{1, 2, 3},
		EndpointHost:  "engage.cloudflareclient.com",
		EndpointPort:  2408,
	}

	sbOpts, err := engine.CompileSingBoxOptions(cfg, engine.CompileOptions{
		WarpAccount:   acc,
		CacheFilePath: cachePath,
	})
	if err != nil {
		t.Fatalf("CompileSingBoxOptions: %v", err)
	}

	// 1. Experimental.CacheFile.Path must be explicitly set inside DataDir (fixes cache-file: timeout!)
	if sbOpts.Experimental == nil || sbOpts.Experimental.CacheFile == nil || !sbOpts.Experimental.CacheFile.Enabled {
		t.Fatalf("expected Experimental.CacheFile enabled")
	}
	if sbOpts.Experimental.CacheFile.Path != cachePath {
		t.Fatalf("expected cache-file path %q, got %q", cachePath, sbOpts.Experimental.CacheFile.Path)
	}

	// 2. TUN MTU must be clamped to <= 1280 when WARP is enabled (fixes PMTU blackhole!)
	foundTun := false
	for _, inb := range sbOpts.Inbounds {
		if inb.Type == C.TypeTun {
			foundTun = true
			tunOpts, ok := inb.Options.(*option.TunInboundOptions)
			if !ok {
				t.Fatalf("expected TunInboundOptions")
			}
			if tunOpts.MTU > 1280 {
				t.Fatalf("expected TUN MTU <= 1280 with WARP enabled, got %d", tunOpts.MTU)
			}
		}
	}
	if !foundTun {
		t.Fatalf("expected TUN inbound compiled")
	}

	// 3. DNS Strategy must be IPv4Only when WARP IPv6 is disabled (fixes IPv6 blackhole / slow websites!)
	if sbOpts.DNS == nil || sbOpts.DNS.Strategy != option.DomainStrategy(C.DomainStrategyIPv4Only) {
		t.Fatalf("expected DNS Strategy IPv4Only, got %+v", sbOpts.DNS)
	}

	// 4. WARP WireGuard endpoint must have MTU 1280 and Workers >= 2
	foundWarp := false
	for _, ep := range sbOpts.Endpoints {
		if ep.Tag == schema.TagWarpBuiltin {
			foundWarp = true
			wgOpts, ok := ep.Options.(*option.WireGuardEndpointOptions)
			if !ok {
				t.Fatalf("expected WireGuardEndpointOptions")
			}
			if wgOpts.MTU != 1280 {
				t.Fatalf("expected WARP WireGuard MTU 1280, got %d", wgOpts.MTU)
			}
			if wgOpts.Workers < 2 {
				t.Fatalf("expected WARP WireGuard Workers >= 2, got %d", wgOpts.Workers)
			}
		}
	}
	if !foundWarp {
		t.Fatalf("expected warp-builtin endpoint")
	}
}

func TestV13ClearCacheEndpointClearsFilesAndResetsStats(t *testing.T) {
	dir := t.TempDir()
	// Seed fake cache.db and stale .srs files
	if err := os.WriteFile(filepath.Join(dir, "cache.db"), make([]byte, 4096), 0o644); err != nil {
		t.Fatalf("write cache.db: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "cache-9999.db"), make([]byte, 2048), 0o644); err != nil {
		t.Fatalf("write cache-9999.db: %v", err)
	}
	shieldsDir := filepath.Join(dir, "shields")
	if err := os.MkdirAll(shieldsDir, 0o755); err != nil {
		t.Fatalf("mkdir shields: %v", err)
	}
	if err := os.WriteFile(filepath.Join(shieldsDir, "shields-adguard-dns.srs"), make([]byte, 1024), 0o644); err != nil {
		t.Fatalf("write .srs: %v", err)
	}

	srv, err := api.NewServer(api.ServerOptions{
		DataDir:        dir,
		ShieldsManager: shields.NewManager(dir),
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	defer func() { _ = srv.Shutdown(context.Background()) }()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/system/clear-cache", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp struct {
		Cleared      bool  `json:"cleared"`
		FreedBytes   int64 `json:"freed_bytes"`
		RemovedFiles int   `json:"removed_files"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal clear-cache response: %v", err)
	}
	if !resp.Cleared || resp.FreedBytes < 4096 || resp.RemovedFiles < 2 {
		t.Fatalf("unexpected clear-cache response: %+v", resp)
	}
	if _, err := os.Stat(filepath.Join(dir, "cache.db")); !os.IsNotExist(err) {
		t.Fatalf("expected cache.db removed")
	}
}

func TestV13MigrateConfigAddsHaGeZiProAndDisconnectOnExitDefault(t *testing.T) {
	dir := t.TempDir()
	// Simulate a legacy v1.2 config on disk without HaGeZi PRO, with old easylist.to URL and MTU 1400
	legacyCfg := schema.NewDefaultConfig()
	legacyCfg.Engine.TUN.MTU = 1400
	legacyCfg.Meta.DisconnectOnExit = nil
	legacyCfg.Shields.Lists = []schema.ShieldListConfig{
		{
			Tag:       "shields-adguard-dns",
			Name:      "AdGuard DNS Filter",
			URL:       "https://adguardteam.github.io/AdGuardSDNSFilter/Filters/filter.txt",
			Format:    "adguard",
			Tier:      schema.ShieldsStandard,
			Enabled:   true,
			RuleCount: 100,
		},
		{
			Tag:       "shields-easylist",
			Name:      "EasyList + EasyPrivacy",
			URL:       "https://easylist.to/easylist/easylist.txt",
			Format:    "adguard",
			Tier:      schema.ShieldsAggressive,
			Enabled:   true,
			RuleCount: 50,
		},
	}
	raw, err := json.MarshalIndent(legacyCfg, "", "  ")
	if err != nil {
		t.Fatalf("marshal legacyCfg: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), raw, 0o600); err != nil {
		t.Fatalf("write legacy config.json: %v", err)
	}

	srv, err := api.NewServer(api.ServerOptions{
		DataDir:        dir,
		ShieldsManager: shields.NewManager(dir),
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	defer func() { _ = srv.Shutdown(context.Background()) }()

	if !srv.ShouldDisconnectOnExit() {
		t.Fatalf("expected default DisconnectOnExit == true")
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/config", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/config failed: %d", rec.Code)
	}

	var migrated schema.VPangNConfig
	if err := json.Unmarshal(rec.Body.Bytes(), &migrated); err != nil {
		t.Fatalf("unmarshal migrated config: %v", err)
	}
	if migrated.Engine.TUN.MTU > 1280 {
		t.Fatalf("expected legacy MTU 1400 clamped to <=1280, got %d", migrated.Engine.TUN.MTU)
	}
	foundHageziPro := false
	foundUpgradedEasy := false
	for _, l := range migrated.Shields.Lists {
		if l.Tag == "shields-hagezi-pro" && l.Tier == schema.ShieldsStandard && strings.Contains(l.URL, "hagezi") {
			foundHageziPro = true
		}
		if l.Tag == "shields-easylist" && strings.Contains(l.URL, "pro.plus.txt") {
			foundUpgradedEasy = true
		}
	}
	if !foundHageziPro {
		t.Fatalf("expected shields-hagezi-pro migrated into Standard tier: %+v", migrated.Shields.Lists)
	}
	if !foundUpgradedEasy {
		t.Fatalf("expected shields-easylist upgraded to HaGeZi PRO++: %+v", migrated.Shields.Lists)
	}
}
