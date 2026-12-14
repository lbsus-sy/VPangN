package engine

import (
	"path/filepath"
	"testing"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/vpangn/vpangn/core/parser"
	"github.com/vpangn/vpangn/core/schema"
	"github.com/vpangn/vpangn/core/shields"
	"github.com/vpangn/vpangn/core/warp"
)

func TestCompileSingBoxWarpChainAndFailover(t *testing.T) {
	cfg := schema.NewDefaultConfig()
	cfg.Nodes = []schema.NodeConfig{
		{
			ID:      "n-hk",
			Tag:     "HK-REALITY",
			Type:    schema.NodeVLESS,
			Server:  "hk.example.com",
			Port:    443,
			Enabled: true,
			Auth:    schema.NodeAuthConfig{UUID: "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", Flow: "xtls-rprx-vision"},
			TLS: schema.NodeTLSConfig{
				Enabled:         true,
				ServerName:      "www.microsoft.com",
				UTLSFingerprint: "chrome",
				Reality:         schema.RealityConfig{Enabled: true, PublicKey: "PUBKEY", ShortID: "a1b2"},
			},
		},
	}
	cfg.Warp.ChainDetour.Enabled = true
	cfg.Warp.ChainDetour.UpstreamTag = "HK-REALITY"

	acc := &warp.Account{
		PrivateKey:    "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
		PeerPublicKey: warp.DefaultCloudflarePeerPublicKey,
		Reserved:      []uint8{1, 2, 3},
		IPv4:          "172.16.0.2/32",
		EndpointHost:  "162.159.192.1",
		EndpointPort:  2408,
	}

	shieldMgr := shields.NewManager(t.TempDir())
	sets, err := shieldMgr.EnsureCompiledRuleSets(&cfg.Shields)
	if err != nil {
		t.Fatalf("EnsureCompiledRuleSets failed: %v", err)
	}

	sbOpts, err := CompileSingBoxOptions(cfg, CompileOptions{
		WarpAccount: acc,
		ShieldSets:  sets,
	})
	if err != nil {
		t.Fatalf("CompileSingBoxOptions failed: %v", err)
	}

	// Verify both warp-builtin and warp-chain WireGuard endpoints exist, and warp-chain detours via HK-REALITY
	var foundBuiltin, foundChain bool
	for _, ep := range sbOpts.Endpoints {
		if ep.Type != C.TypeWireGuard {
			continue
		}
		wgOpts := ep.Options.(*option.WireGuardEndpointOptions)
		if ep.Tag == schema.TagWarpBuiltin {
			foundBuiltin = true
			if wgOpts.DialerOptions.Detour != "" {
				t.Errorf("warp-builtin should not have detour, got %q", wgOpts.DialerOptions.Detour)
			}
		}
		if ep.Tag == schema.TagWarpChain {
			foundChain = true
			if wgOpts.DialerOptions.Detour != "HK-REALITY" {
				t.Errorf("warp-chain expected detour HK-REALITY, got %q", wgOpts.DialerOptions.Detour)
			}
		}
	}
	if !foundBuiltin || !foundChain {
		t.Fatalf("expected both warp-builtin (%v) and warp-chain (%v) endpoints", foundBuiltin, foundChain)
	}

	// Verify auto-urltest includes HK-REALITY and warp-builtin failover
	foundURLTest := false
	for _, out := range sbOpts.Outbounds {
		if out.Tag == schema.TagAutoURLTest && out.Type == C.TypeURLTest {
			foundURLTest = true
			ut := out.Options.(*option.URLTestOutboundOptions)
			if !containsString(ut.Outbounds, "HK-REALITY") || !containsString(ut.Outbounds, schema.TagWarpBuiltin) {
				t.Fatalf("urltest failover members missing: %v", ut.Outbounds)
			}
		}
	}
	if !foundURLTest {
		t.Fatalf("expected auto-urltest outbound")
	}

	// Verify DNS has Shields reject rule and Route has QUIC + UDP/443 Shields rules
	if sbOpts.DNS == nil || len(sbOpts.DNS.Rules) == 0 {
		t.Fatalf("expected DNS Shields reject rules")
	}
	if sbOpts.Route == nil || len(sbOpts.Route.RuleSet) < 2 {
		t.Fatalf("expected compiled Shields .srs rule sets in Route")
	}
}

func TestEvaluateRuleMatchCoversShieldsQXAndFinal(t *testing.T) {
	dir := t.TempDir()
	cfg := schema.NewDefaultConfig()

	// Compile a custom QX rule set into binary .srs
	qxSRS := filepath.Join(dir, "custom-qx.srs")
	parsed := parser.ParseQuantumultXRules("HOST-SUFFIX, qx-special.example, PROXY\nIP-CIDR, 198.51.100.0/24, PROXY\n")
	if err := parser.CompileToSRSFile(parsed, qxSRS); err != nil {
		t.Fatalf("CompileToSRSFile failed: %v", err)
	}
	cfg.Routing.RuleSets = append(cfg.Routing.RuleSets, schema.RuleSetConfig{
		Tag:          "qx-special",
		Name:         "QX Special",
		SourceType:   "qx_inline",
		Format:       "quantumult_x",
		LocalSRSPath: qxSRS,
	})
	cfg.Routing.Rules = append(cfg.Routing.Rules, schema.RouteRuleConfig{
		ID:      "rule-qx-special",
		Order:   15,
		Enabled: true,
		Name:    "QX 規則集分流",
		Match:   schema.RouteRuleMatch{RuleSets: []string{"qx-special"}},
		Action:  schema.ActionRoute,
		Target:  schema.TagRegionFast,
	})

	shieldMgr := shields.NewManager(dir)
	sets, err := shieldMgr.EnsureCompiledRuleSets(&cfg.Shields)
	if err != nil {
		t.Fatalf("EnsureCompiledRuleSets failed: %v", err)
	}

	// 1. Ad domain -> Shields
	rAd := EvaluateRuleMatch(cfg, sets, nil, RuleMatchQuery{Input: "https://ads.doubleclick.net/banner.js"})
	if rAd.Layer != "shields" || rAd.TargetOutbound != shields.BlockOutboundTag {
		t.Fatalf("expected Shields block, got %+v", rAd)
	}

	// 2. AI domain -> ai-services -> proxy-select -> warp-builtin
	rAI := EvaluateRuleMatch(cfg, sets, nil, RuleMatchQuery{Input: "https://api.openai.com/v1/chat"})
	if rAI.Layer != "routing" || rAI.TargetOutbound != schema.TagAIServices || rAI.ResolvedOutbound != schema.TagWarpBuiltin {
		t.Fatalf("expected AI rule routing to warp-builtin, got %+v", rAI)
	}

	// 3. Private LAN IP -> lan-direct -> direct
	rLAN := EvaluateRuleMatch(cfg, sets, nil, RuleMatchQuery{Input: "192.168.1.1:80"})
	if rLAN.TargetOutbound != schema.TagLANDirect || rLAN.ResolvedOutbound != schema.TagDirect {
		t.Fatalf("expected LAN IP direct, got %+v", rLAN)
	}

	// 4. QX compiled .srs rule match
	rQX := EvaluateRuleMatch(cfg, sets, nil, RuleMatchQuery{Input: "https://sub.qx-special.example/test"})
	if rQX.RuleSetTag != "qx-special" || rQX.TargetOutbound != schema.TagRegionFast {
		t.Fatalf("expected QX .srs match, got %+v", rQX)
	}
}

func TestXrayAdapterSupportsXHTTP(t *testing.T) {
	adapter := NewXrayAdapter()
	xhttpNode := &schema.NodeConfig{
		Type:      schema.NodeVLESS,
		Transport: schema.NodeTransportConfig{Type: schema.TransportXHTTP},
	}
	tcpNode := &schema.NodeConfig{
		Type:      schema.NodeVLESS,
		Transport: schema.NodeTransportConfig{Type: schema.TransportTCP},
	}
	if !adapter.SupportsNode(xhttpNode) {
		t.Fatalf("expected XrayAdapter to support xhttp transport")
	}
	if adapter.SupportsNode(tcpNode) {
		t.Fatalf("expected XrayAdapter not to claim plain TCP node")
	}
}
