package schema

import (
	"encoding/json"
	"testing"
)

func TestDefaultConfigIsValid(t *testing.T) {
	cfg := NewDefaultConfig()
	res := Validate(cfg)
	if !res.Valid {
		t.Fatalf("expected default config to be valid, got errors: %+v", res.Errors)
	}
	if len(res.Warnings) != 0 {
		t.Fatalf("expected zero warnings on default config, got: %+v", res.Warnings)
	}
	if cfg.Labs.HTTPSRewrite.Enabled {
		t.Fatalf("expected labs.https_rewrite to be disabled by default")
	}
	if cfg.Shields.Level != ShieldsStandard || !cfg.Shields.BlockQUICForAds {
		t.Fatalf("expected default Shields to be standard with QUIC blocking enabled")
	}
}

func TestConfigCloneAndSemanticState(t *testing.T) {
	cfg := NewDefaultConfig()
	cloned, err := cfg.Clone()
	if err != nil {
		t.Fatalf("Clone failed: %v", err)
	}
	cloned.Meta.Name = "Mutated"
	if cfg.Meta.Name == "Mutated" {
		t.Fatalf("Clone did not deep copy")
	}

	if got := cfg.SemanticState(false, ""); got != SemanticDisconnected {
		t.Fatalf("expected %s, got %s", SemanticDisconnected, got)
	}
	if got := cfg.SemanticState(true, TagWarpBuiltin); got != SemanticWarpProtected {
		t.Fatalf("expected %s, got %s", SemanticWarpProtected, got)
	}
	if got := cfg.SemanticState(true, "node-hk-01"); got != SemanticNodeAccelerated {
		t.Fatalf("expected %s, got %s", SemanticNodeAccelerated, got)
	}
}

func TestValidateNodeErrorsAndWarnings(t *testing.T) {
	cfg := NewDefaultConfig()
	cfg.Nodes = []NodeConfig{
		{
			ID:      "n1",
			Tag:     "hk-reality",
			Type:    NodeVLESS,
			Server:  "example.com",
			Port:    70000, // invalid port
			Enabled: true,
			Transport: NodeTransportConfig{
				Type: TransportXHTTP, // triggers XRAY_REQUIRED warning
			},
			TLS: NodeTLSConfig{
				Enabled: false, // invalid when reality enabled
				Reality: RealityConfig{
					Enabled: true,
				},
			},
		},
	}

	res := Validate(cfg)
	if res.Valid {
		t.Fatalf("expected validation to fail")
	}

	wantPaths := map[string]bool{
		"nodes[0].port":                   false,
		"nodes[0].auth.uuid":              false,
		"nodes[0].tls.enabled":            false,
		"nodes[0].tls.reality.public_key": false,
		"nodes[0].tls.server_name":        false,
	}
	for _, e := range res.Errors {
		if _, ok := wantPaths[e.Path]; ok {
			wantPaths[e.Path] = true
		}
	}
	for path, found := range wantPaths {
		if !found {
			t.Errorf("expected validation error at path %q, got errors: %+v", path, res.Errors)
		}
	}

	foundXrayWarn := false
	for _, w := range res.Warnings {
		if w.Path == "nodes[0].transport.type" && w.Code == "XRAY_REQUIRED" {
			foundXrayWarn = true
		}
	}
	if !foundXrayWarn {
		t.Errorf("expected XRAY_REQUIRED warning for xhttp transport, got warnings: %+v", res.Warnings)
	}
}

func TestValidateRoutingRegexAndCIDR(t *testing.T) {
	cfg := NewDefaultConfig()
	cfg.Routing.Rules = append(cfg.Routing.Rules, RouteRuleConfig{
		ID:      "bad-rule",
		Order:   99,
		Enabled: true,
		Name:    "Broken",
		Match: RouteRuleMatch{
			IPCIDRs:     []string{"999.0.0.1/24"},
			DomainRegex: []string{"[unclosed"},
		},
		Action: ActionRoute,
		Target: TagProxySelect,
	})

	res := Validate(cfg)
	if res.Valid {
		t.Fatalf("expected invalid CIDR and regex to fail validation")
	}
}

func TestGenerateJSONSchema(t *testing.T) {
	raw, err := GenerateJSONSchema()
	if err != nil {
		t.Fatalf("GenerateJSONSchema failed: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("JSON schema is not valid JSON: %v", err)
	}
	if parsed["title"] != "VPangNConfig" {
		t.Fatalf("unexpected schema title: %v", parsed["title"])
	}
}
