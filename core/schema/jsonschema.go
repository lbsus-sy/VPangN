package schema

import (
	"encoding/json"
	"os"
)

// GenerateJSONSchema produces a Draft 2020-12 JSON Schema for VPangNConfig.
// Used by Phase 2's Source Code Editor for live autocomplete, hover docs, and validation.
func GenerateJSONSchema() ([]byte, error) {
	doc := map[string]any{
		"$schema":     "https://json-schema.org/draft/2020-12/schema",
		"$id":         "https://vpangn.local/schemas/vpangn-config-v1.schema.json",
		"title":       "VPangNConfig",
		"description": "VPangN（唯鵬鵬）統一代理、分流與隱私護盾設定檔規格",
		"type":        "object",
		"required":    []string{"schema_version", "meta", "engine", "warp", "nodes", "groups", "routing", "shields", "dns"},
		"properties": map[string]any{
			"schema_version": map[string]any{
				"type":        "string",
				"default":     CurrentSchemaVersion,
				"description": "Schema 語意版本號",
			},
			"meta": map[string]any{
				"type":     "object",
				"required": []string{"name", "active_mode"},
				"properties": map[string]any{
					"profile_id":       map[string]any{"type": "string"},
					"name":             map[string]any{"type": "string", "minLength": 1},
					"active_mode":      map[string]any{"type": "string", "enum": []string{ModeWarp, ModeCustom, ModeChainWarp, ModeRule}, "default": ModeWarp},
					"selected_group":   map[string]any{"type": "string", "default": TagProxySelect},
					"selected_node_id": map[string]any{"type": "string"},
					"updated_at":       map[string]any{"type": "string", "format": "date-time"},
				},
			},
			"engine": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"primary_core": map[string]any{"type": "string", "enum": []string{CoreSingBox, CoreXray}, "default": CoreSingBox},
					"log_level":    map[string]any{"type": "string", "enum": []string{"trace", "debug", "info", "warn", "error"}, "default": "info"},
					"xray_bridge": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"enabled":           map[string]any{"type": "boolean", "default": false},
							"binary_path":       map[string]any{"type": "string"},
							"local_socks_port":  map[string]any{"type": "integer", "minimum": 1, "maximum": 65535},
							"routed_transports": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
						},
					},
					"mixed_inbound": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"enabled":          map[string]any{"type": "boolean"},
							"listen":           map[string]any{"type": "string"},
							"port":             map[string]any{"type": "integer", "minimum": 1, "maximum": 65535},
							"set_system_proxy": map[string]any{"type": "boolean"},
						},
					},
					"tun": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"enabled":        map[string]any{"type": "boolean"},
							"interface_name": map[string]any{"type": "string"},
							"mtu":            map[string]any{"type": "integer", "minimum": 576, "maximum": 65535},
							"inet4_address":  map[string]any{"type": "string"},
							"inet6_address":  map[string]any{"type": "string"},
							"stack":          map[string]any{"type": "string", "enum": []string{"system", "gvisor", "mixed"}},
							"auto_route":     map[string]any{"type": "boolean"},
							"strict_route":   map[string]any{"type": "boolean"},
							"sniff":          map[string]any{"type": "boolean"},
						},
					},
					"clash_api": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"external_controller": map[string]any{"type": "string"},
							"secret":              map[string]any{"type": "string"},
						},
					},
					"control_api": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"listen":     map[string]any{"type": "string"},
							"auth_token": map[string]any{"type": "string"},
							"ipc_pipe":   map[string]any{"type": "string"},
						},
					},
				},
			},
			"warp": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"enabled":       map[string]any{"type": "boolean", "default": true},
					"auto_register": map[string]any{"type": "boolean", "default": true},
					"account_ref":   map[string]any{"type": "string"},
					"mtu":           map[string]any{"type": "integer", "minimum": 1200, "maximum": 1500, "default": 1280},
					"ipv6":          map[string]any{"type": "boolean", "default": false},
					"endpoint": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"address":             map[string]any{"type": "string"},
							"port":                map[string]any{"type": "integer", "minimum": 1, "maximum": 65535},
							"auto_scan":           map[string]any{"type": "boolean"},
							"scan_interval_hours": map[string]any{"type": "integer", "minimum": 1},
							"preferred_cidrs":     map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
							"last_latency_ms":     map[string]any{"type": "integer", "minimum": 0},
						},
					},
					"chain_detour": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"enabled":      map[string]any{"type": "boolean", "default": false},
							"upstream_tag": map[string]any{"type": "string"},
						},
					},
					"failover": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"enabled":          map[string]any{"type": "boolean", "default": true},
							"health_check_url": map[string]any{"type": "string"},
							"interval_sec":     map[string]any{"type": "integer", "minimum": 10},
							"tolerance_ms":     map[string]any{"type": "integer", "minimum": 10},
						},
					},
				},
			},
			"nodes": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type":     "object",
					"required": []string{"id", "tag", "type", "server", "port"},
					"properties": map[string]any{
						"id":              map[string]any{"type": "string"},
						"tag":             map[string]any{"type": "string"},
						"type":            map[string]any{"type": "string", "enum": []string{NodeVLESS, NodeVMess, NodeTrojan, NodeShadowsocks, NodeHysteria2, NodeTUIC, NodeWireGuard}},
						"server":          map[string]any{"type": "string"},
						"port":            map[string]any{"type": "integer", "minimum": 1, "maximum": 65535},
						"enabled":         map[string]any{"type": "boolean", "default": true},
						"subscription_id": map[string]any{"type": "string"},
						"detour":          map[string]any{"type": "string"},
						"engine_hint":     map[string]any{"type": "string", "enum": []string{"auto", CoreSingBox, CoreXray}},
						"transport": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"type":         map[string]any{"type": "string", "enum": []string{"", TransportTCP, TransportWS, TransportGRPC, TransportHTTPUpgrade, TransportH2, TransportXHTTP}},
								"path":         map[string]any{"type": "string"},
								"host":         map[string]any{"type": "string"},
								"service_name": map[string]any{"type": "string"},
								"mode":         map[string]any{"type": "string"},
							},
						},
						"tls": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"enabled":          map[string]any{"type": "boolean"},
								"server_name":      map[string]any{"type": "string"},
								"insecure":         map[string]any{"type": "boolean"},
								"alpn":             map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
								"utls_fingerprint": map[string]any{"type": "string", "enum": []string{"", "chrome", "firefox", "safari", "ios", "android", "edge", "random", "randomized"}},
								"reality": map[string]any{
									"type": "object",
									"properties": map[string]any{
										"enabled":    map[string]any{"type": "boolean"},
										"public_key": map[string]any{"type": "string"},
										"short_id":   map[string]any{"type": "string"},
										"spider_x":   map[string]any{"type": "string"},
									},
								},
							},
						},
					},
				},
			},
			"subscriptions": map[string]any{"type": "array"},
			"groups": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type":     "object",
					"required": []string{"tag", "name", "type", "members"},
					"properties": map[string]any{
						"id":             map[string]any{"type": "string"},
						"tag":            map[string]any{"type": "string"},
						"name":           map[string]any{"type": "string"},
						"icon":           map[string]any{"type": "string"},
						"type":           map[string]any{"type": "string", "enum": []string{GroupSelector, GroupURLTest, GroupFallback}},
						"members":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "minItems": 1},
						"selected":       map[string]any{"type": "string"},
						"urltest_url":    map[string]any{"type": "string"},
						"interval_sec":   map[string]any{"type": "integer"},
						"tolerance_ms":   map[string]any{"type": "integer"},
						"builtin_preset": map[string]any{"type": "string"},
					},
				},
			},
			"routing": map[string]any{
				"type":     "object",
				"required": []string{"final_outbound"},
				"properties": map[string]any{
					"final_outbound":          map[string]any{"type": "string"},
					"auto_detect_interface":   map[string]any{"type": "boolean"},
					"default_domain_resolver": map[string]any{"type": "string"},
					"rule_sets":               map[string]any{"type": "array"},
					"rules": map[string]any{
						"type": "array",
						"items": map[string]any{
							"type":     "object",
							"required": []string{"id", "action", "match"},
							"properties": map[string]any{
								"id":      map[string]any{"type": "string"},
								"order":   map[string]any{"type": "integer"},
								"enabled": map[string]any{"type": "boolean"},
								"name":    map[string]any{"type": "string"},
								"action":  map[string]any{"type": "string", "enum": []string{ActionRoute, ActionWarp, ActionDirect, ActionReject, ActionHijackDNS}},
								"target":  map[string]any{"type": "string"},
								"match":   map[string]any{"type": "object"},
							},
						},
					},
				},
			},
			"shields": map[string]any{
				"type":     "object",
				"required": []string{"level"},
				"properties": map[string]any{
					"level":              map[string]any{"type": "string", "enum": []string{ShieldsOff, ShieldsStandard, ShieldsAggressive}, "default": ShieldsStandard},
					"block_quic_for_ads": map[string]any{"type": "boolean", "default": true},
					"dns_reject_mode":    map[string]any{"type": "string", "enum": []string{DNSRejectNXDomain, DNSRejectRefused, DNSRejectZeroIP}, "default": DNSRejectNXDomain},
					"lists":              map[string]any{"type": "array"},
					"allowlist_domains":  map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"blocklist_domains":  map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"stats":              map[string]any{"type": "object"},
				},
			},
			"dns": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"servers":           map[string]any{"type": "array"},
					"fakeip":            map[string]any{"type": "object"},
					"independent_cache": map[string]any{"type": "boolean"},
					"final_server":      map[string]any{"type": "string"},
					"prevent_leak":      map[string]any{"type": "boolean"},
				},
			},
			"labs": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"https_rewrite": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"enabled":        map[string]any{"type": "boolean", "default": false},
							"target_domains": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
							"ca_cert_path":   map[string]any{"type": "string"},
							"rules":          map[string]any{"type": "array"},
						},
					},
				},
			},
		},
	}

	return json.MarshalIndent(doc, "", "  ")
}

// WriteJSONSchemaFile writes the generated JSON Schema to path.
func WriteJSONSchemaFile(path string) error {
	data, err := GenerateJSONSchema()
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}
