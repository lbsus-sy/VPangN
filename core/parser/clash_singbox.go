package parser

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/vpangn/vpangn/core/schema"
	"gopkg.in/yaml.v3"
)

// ParseAutoContent parses proxy nodes from ANY popular subscription or clipboard format:
//   1. Clash / Mihomo YAML (`proxies:`)
//   2. sing-box JSON (`outbounds:` / `endpoints:`)
//   3. Base64-encoded URI list
//   4. Plain newline-separated share URIs
func ParseAutoContent(content string) ([]schema.NodeConfig, []string) {
	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		return nil, nil
	}

	// 1. Try sing-box JSON format
	if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		if nodes, warnings, ok := tryParseSingBoxJSON(trimmed); ok {
			return deduplicateLocalTags(nodes), warnings
		}
	}

	// 2. Try Clash / Mihomo YAML format
	if strings.Contains(trimmed, "proxies:") {
		if nodes, warnings, ok := tryParseClashYAML(trimmed); ok {
			return deduplicateLocalTags(nodes), warnings
		}
	}

	// 3. Fallback to standard URI / Base64 URI batch parser
	return ParseURIBatch(trimmed)
}

func deduplicateLocalTags(nodes []schema.NodeConfig) []schema.NodeConfig {
	counts := make(map[string]int, len(nodes))
	for i := range nodes {
		base := strings.TrimSpace(nodes[i].Tag)
		if base == "" {
			base = fmt.Sprintf("%s-%s:%d", nodes[i].Type, nodes[i].Server, nodes[i].Port)
		}
		counts[base]++
		if counts[base] > 1 {
			nodes[i].Tag = fmt.Sprintf("%s (%d)", base, counts[base])
		} else {
			nodes[i].Tag = base
		}
		if nodes[i].ID == "" {
			nodes[i].ID = uuid.NewString()
		}
		nodes[i].Enabled = true
		if nodes[i].Region.CountryCode == "" {
			nodes[i].Region = DetectRegion(nodes[i].Tag)
		}
		if nodes[i].EngineHint == "" {
			if nodes[i].Transport.Type == schema.TransportXHTTP {
				nodes[i].EngineHint = schema.CoreXray
			} else {
				nodes[i].EngineHint = "auto"
			}
		}
	}
	return nodes
}

type clashDoc struct {
	Proxies []map[string]any `yaml:"proxies"`
}

func tryParseClashYAML(raw string) ([]schema.NodeConfig, []string, bool) {
	var doc clashDoc
	if err := yaml.Unmarshal([]byte(raw), &doc); err != nil || len(doc.Proxies) == 0 {
		return nil, nil, false
	}

	nodes := make([]schema.NodeConfig, 0, len(doc.Proxies))
	var warnings []string

	for idx, p := range doc.Proxies {
		pType := strings.ToLower(mapString(p, "type"))
		name := mapString(p, "name")
		server := mapString(p, "server")
		port := mapInt(p, "port")
		if server == "" || port < 1 || port > 65535 {
			warnings = append(warnings, fmt.Sprintf("clash proxy #%d (%s): missing server or invalid port", idx+1, name))
			continue
		}

		var node *schema.NodeConfig
		switch pType {
		case "vless":
			node = &schema.NodeConfig{
				Tag:    name,
				Type:   schema.NodeVLESS,
				Server: server,
				Port:   port,
				Auth: schema.NodeAuthConfig{
					UUID:           mapString(p, "uuid"),
					Flow:           mapString(p, "flow"),
					PacketEncoding: mapString(p, "packet-encoding"),
				},
				Transport: parseClashTransport(p),
				TLS:       parseClashTLS(p, mapBool(p, "tls")),
			}
		case "vmess":
			node = &schema.NodeConfig{
				Tag:    name,
				Type:   schema.NodeVMess,
				Server: server,
				Port:   port,
				Auth: schema.NodeAuthConfig{
					UUID:     mapString(p, "uuid"),
					AlterID:  mapInt(p, "alterId"),
					Security: defaultStr(mapString(p, "cipher"), "auto"),
				},
				Transport: parseClashTransport(p),
				TLS:       parseClashTLS(p, mapBool(p, "tls")),
			}
		case "trojan":
			node = &schema.NodeConfig{
				Tag:       name,
				Type:      schema.NodeTrojan,
				Server:    server,
				Port:      port,
				Auth:      schema.NodeAuthConfig{Password: mapString(p, "password")},
				Transport: parseClashTransport(p),
				TLS:       parseClashTLS(p, true),
			}
		case "ss", "shadowsocks":
			node = &schema.NodeConfig{
				Tag:    name,
				Type:   schema.NodeShadowsocks,
				Server: server,
				Port:   port,
				Auth: schema.NodeAuthConfig{
					Method:   mapString(p, "cipher"),
					Password: mapString(p, "password"),
				},
				Transport: schema.NodeTransportConfig{Type: schema.TransportTCP},
			}
		case "hysteria2", "hy2":
			node = &schema.NodeConfig{
				Tag:    name,
				Type:   schema.NodeHysteria2,
				Server: server,
				Port:   port,
				Auth: schema.NodeAuthConfig{
					Password:     mapString(p, "password"),
					ObfsType:     mapString(p, "obfs"),
					ObfsPassword: mapString(p, "obfs-password"),
					UpMbps:       parseMbps(mapString(p, "up")),
					DownMbps:     parseMbps(mapString(p, "down")),
				},
				TLS: parseClashTLS(p, true),
			}
		case "tuic":
			node = &schema.NodeConfig{
				Tag:    name,
				Type:   schema.NodeTUIC,
				Server: server,
				Port:   port,
				Auth: schema.NodeAuthConfig{
					UUID:              mapString(p, "uuid"),
					Password:          mapString(p, "password"),
					CongestionControl: defaultStr(mapString(p, "congestion-controller"), "bbr"),
				},
				TLS: parseClashTLS(p, true),
			}
		case "wireguard":
			var addrs []string
			if ip4 := mapString(p, "ip"); ip4 != "" {
				if !strings.Contains(ip4, "/") {
					ip4 += "/32"
				}
				addrs = append(addrs, ip4)
			}
			if ip6 := mapString(p, "ipv6"); ip6 != "" {
				if !strings.Contains(ip6, "/") {
					ip6 += "/128"
				}
				addrs = append(addrs, ip6)
			}
			node = &schema.NodeConfig{
				Tag:    name,
				Type:   schema.NodeWireGuard,
				Server: server,
				Port:   port,
				Auth: schema.NodeAuthConfig{
					WGPrivateKey:     mapString(p, "private-key"),
					WGPublicKey:      mapString(p, "public-key"),
					WGPresharedKey:   mapString(p, "pre-shared-key"),
					WGLocalAddresses: addrs,
					WGReserved:       mapIntSlice(p, "reserved"),
					WGMTU:            mapInt(p, "mtu"),
				},
			}
		case "socks5":
			node = &schema.NodeConfig{
				Tag:    name,
				Type:   schema.NodeSOCKS,
				Server: server,
				Port:   port,
				Auth: schema.NodeAuthConfig{
					Username: mapString(p, "username"),
					Password: mapString(p, "password"),
				},
			}
		case "http":
			node = &schema.NodeConfig{
				Tag:    name,
				Type:   schema.NodeHTTP,
				Server: server,
				Port:   port,
				Auth: schema.NodeAuthConfig{
					Username: mapString(p, "username"),
					Password: mapString(p, "password"),
				},
				TLS: parseClashTLS(p, mapBool(p, "tls")),
			}
		default:
			warnings = append(warnings, fmt.Sprintf("clash proxy #%d (%s): unsupported type %q", idx+1, name, pType))
			continue
		}

		if node != nil {
			SyncTransportAndTLS(&node.Transport, &node.TLS)
			if node.Type == schema.NodeVLESS && node.Transport.Type != "" && node.Transport.Type != schema.TransportTCP {
				node.Auth.Flow = ""
			}
			nodes = append(nodes, *node)
		}
	}

	return nodes, warnings, len(nodes) > 0
}

func parseClashTransport(p map[string]any) schema.NodeTransportConfig {
	netType := normalizeTransportType(mapString(p, "network"))
	tr := schema.NodeTransportConfig{Type: netType}
	switch netType {
	case schema.TransportWS:
		if ws := mapSubMap(p, "ws-opts"); ws != nil {
			tr.Path = mapString(ws, "path")
			if hdrs := mapSubMap(ws, "headers"); hdrs != nil {
				for k, v := range hdrs {
					val := firstStringValue(v)
					if val == "" {
						continue
					}
					if strings.EqualFold(k, "Host") {
						tr.Host = val
					} else {
						if tr.Headers == nil {
							tr.Headers = make(map[string]string)
						}
						tr.Headers[k] = val
					}
				}
			}
			tr.MaxEarlyData = mapInt(ws, "max-early-data")
			tr.EarlyDataHeader = mapString(ws, "early-data-header-name")
		}
		NormalizeWSPathEarlyData(&tr)
	case schema.TransportGRPC:
		if g := mapSubMap(p, "grpc-opts"); g != nil {
			tr.ServiceName = mapString(g, "grpc-service-name")
		}
	case schema.TransportH2:
		if h := mapSubMap(p, "h2-opts"); h != nil {
			tr.Path = mapString(h, "path")
			hosts := mapStringSlice(h, "host")
			if len(hosts) > 0 {
				tr.Host = hosts[0]
			}
		}
	}
	return tr
}

func parseClashTLS(p map[string]any, enabled bool) schema.NodeTLSConfig {
	sni := mapString(p, "servername")
	if sni == "" {
		sni = mapString(p, "sni")
	}
	tlsCfg := schema.NodeTLSConfig{
		Enabled:         enabled,
		ServerName:      sni,
		Insecure:        mapBool(p, "skip-cert-verify"),
		ALPN:            mapStringSlice(p, "alpn"),
		UTLSFingerprint: mapString(p, "client-fingerprint"),
	}
	if reality := mapSubMap(p, "reality-opts"); reality != nil {
		pbk := mapString(reality, "public-key")
		if pbk != "" {
			tlsCfg.Enabled = true
			tlsCfg.Reality = schema.RealityConfig{
				Enabled:   true,
				PublicKey: pbk,
				ShortID:   mapString(reality, "short-id"),
			}
		}
	}
	return tlsCfg
}

type singBoxSubDoc struct {
	Outbounds []map[string]any `json:"outbounds"`
	Endpoints []map[string]any `json:"endpoints"`
}

func tryParseSingBoxJSON(raw string) ([]schema.NodeConfig, []string, bool) {
	var doc singBoxSubDoc
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		return nil, nil, false
	}
	if len(doc.Outbounds) == 0 && len(doc.Endpoints) == 0 {
		return nil, nil, false
	}

	var nodes []schema.NodeConfig
	var warnings []string

	for _, o := range doc.Outbounds {
		t := strings.ToLower(mapString(o, "type"))
		tag := mapString(o, "tag")
		server := mapString(o, "server")
		port := mapInt(o, "server_port")
		if server == "" || port < 1 || port > 65535 {
			continue // skip selector, urltest, direct, block, dns
		}
		var node *schema.NodeConfig
		switch t {
		case "vless":
			node = &schema.NodeConfig{
				Tag:    tag,
				Type:   schema.NodeVLESS,
				Server: server,
				Port:   port,
				Auth: schema.NodeAuthConfig{
					UUID:           mapString(o, "uuid"),
					Flow:           mapString(o, "flow"),
					PacketEncoding: mapString(o, "packet_encoding"),
				},
				Transport: parseSingBoxTransport(mapSubMap(o, "transport")),
				TLS:       parseSingBoxTLS(mapSubMap(o, "tls")),
			}
		case "vmess":
			node = &schema.NodeConfig{
				Tag:    tag,
				Type:   schema.NodeVMess,
				Server: server,
				Port:   port,
				Auth: schema.NodeAuthConfig{
					UUID:     mapString(o, "uuid"),
					Security: defaultStr(mapString(o, "security"), "auto"),
					AlterID:  mapInt(o, "alter_id"),
				},
				Transport: parseSingBoxTransport(mapSubMap(o, "transport")),
				TLS:       parseSingBoxTLS(mapSubMap(o, "tls")),
			}
		case "trojan":
			node = &schema.NodeConfig{
				Tag:       tag,
				Type:      schema.NodeTrojan,
				Server:    server,
				Port:      port,
				Auth:      schema.NodeAuthConfig{Password: mapString(o, "password")},
				Transport: parseSingBoxTransport(mapSubMap(o, "transport")),
				TLS:       parseSingBoxTLS(mapSubMap(o, "tls")),
			}
		case "shadowsocks":
			node = &schema.NodeConfig{
				Tag:    tag,
				Type:   schema.NodeShadowsocks,
				Server: server,
				Port:   port,
				Auth: schema.NodeAuthConfig{
					Method:   mapString(o, "method"),
					Password: mapString(o, "password"),
				},
				Transport: schema.NodeTransportConfig{Type: schema.TransportTCP},
			}
		case "hysteria2":
			obfs := mapSubMap(o, "obfs")
			node = &schema.NodeConfig{
				Tag:    tag,
				Type:   schema.NodeHysteria2,
				Server: server,
				Port:   port,
				Auth: schema.NodeAuthConfig{
					Password:     mapString(o, "password"),
					UpMbps:       mapInt(o, "up_mbps"),
					DownMbps:     mapInt(o, "down_mbps"),
					ObfsType:     mapString(obfs, "type"),
					ObfsPassword: mapString(obfs, "password"),
				},
				TLS: parseSingBoxTLS(mapSubMap(o, "tls")),
			}
		case "tuic":
			node = &schema.NodeConfig{
				Tag:    tag,
				Type:   schema.NodeTUIC,
				Server: server,
				Port:   port,
				Auth: schema.NodeAuthConfig{
					UUID:              mapString(o, "uuid"),
					Password:          mapString(o, "password"),
					CongestionControl: defaultStr(mapString(o, "congestion_control"), "bbr"),
				},
				TLS: parseSingBoxTLS(mapSubMap(o, "tls")),
			}
		default:
			continue
		}
		if node != nil {
			SyncTransportAndTLS(&node.Transport, &node.TLS)
			if node.Type == schema.NodeVLESS && node.Transport.Type != "" && node.Transport.Type != schema.TransportTCP {
				node.Auth.Flow = ""
			}
			nodes = append(nodes, *node)
		}
	}

	return nodes, warnings, len(nodes) > 0
}

func parseSingBoxTransport(m map[string]any) schema.NodeTransportConfig {
	if m == nil {
		return schema.NodeTransportConfig{Type: schema.TransportTCP}
	}
	tr := schema.NodeTransportConfig{
		Type:            normalizeTransportType(mapString(m, "type")),
		Path:            mapString(m, "path"),
		ServiceName:     mapString(m, "service_name"),
		MaxEarlyData:    mapInt(m, "max_early_data"),
		EarlyDataHeader: mapString(m, "early_data_header_name"),
	}
	if hosts := mapStringSlice(m, "host"); len(hosts) > 0 {
		tr.Host = hosts[0]
	} else if h := mapString(m, "host"); h != "" {
		tr.Host = h
	}
	if hdrs := mapSubMap(m, "headers"); hdrs != nil {
		for k, v := range hdrs {
			val := firstStringValue(v)
			if val == "" {
				continue
			}
			if strings.EqualFold(k, "Host") {
				if tr.Host == "" {
					tr.Host = val
				}
			} else {
				if tr.Headers == nil {
					tr.Headers = make(map[string]string)
				}
				tr.Headers[k] = val
			}
		}
	}
	NormalizeWSPathEarlyData(&tr)
	return tr
}

func firstStringValue(v any) string {
	switch s := v.(type) {
	case string:
		return strings.TrimSpace(s)
	case []string:
		if len(s) > 0 {
			return strings.TrimSpace(s[0])
		}
	case []any:
		if len(s) > 0 {
			return strings.TrimSpace(fmt.Sprintf("%v", s[0]))
		}
	}
	return ""
}

func parseSingBoxTLS(m map[string]any) schema.NodeTLSConfig {
	if m == nil {
		return schema.NodeTLSConfig{}
	}
	cfg := schema.NodeTLSConfig{
		Enabled:    mapBool(m, "enabled"),
		ServerName: mapString(m, "server_name"),
		Insecure:   mapBool(m, "insecure"),
		ALPN:       mapStringSlice(m, "alpn"),
	}
	if utls := mapSubMap(m, "utls"); utls != nil && mapBool(utls, "enabled") {
		cfg.UTLSFingerprint = mapString(utls, "fingerprint")
	}
	if reality := mapSubMap(m, "reality"); reality != nil && mapBool(reality, "enabled") {
		cfg.Enabled = true
		cfg.Reality = schema.RealityConfig{
			Enabled:   true,
			PublicKey: mapString(reality, "public_key"),
			ShortID:   mapString(reality, "short_id"),
		}
	}
	return cfg
}

func mapString(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	switch s := v.(type) {
	case string:
		return strings.TrimSpace(s)
	case fmt.Stringer:
		return strings.TrimSpace(s.String())
	default:
		return strings.TrimSpace(fmt.Sprintf("%v", v))
	}
}

func mapInt(m map[string]any, key string) int {
	if m == nil {
		return 0
	}
	v, ok := m[key]
	if !ok || v == nil {
		return 0
	}
	n, _ := anyToInt(v)
	return n
}

func mapBool(m map[string]any, key string) bool {
	if m == nil {
		return false
	}
	v, ok := m[key]
	if !ok || v == nil {
		return false
	}
	switch b := v.(type) {
	case bool:
		return b
	case string:
		return strings.EqualFold(b, "true") || b == "1"
	case int:
		return b != 0
	case float64:
		return b != 0
	default:
		return false
	}
}

func mapSubMap(m map[string]any, key string) map[string]any {
	if m == nil {
		return nil
	}
	v, ok := m[key]
	if !ok || v == nil {
		return nil
	}
	if sub, ok := v.(map[string]any); ok {
		return sub
	}
	return nil
}

func mapStringSlice(m map[string]any, key string) []string {
	if m == nil {
		return nil
	}
	v, ok := m[key]
	if !ok || v == nil {
		return nil
	}
	switch arr := v.(type) {
	case []string:
		return arr
	case []any:
		out := make([]string, 0, len(arr))
		for _, item := range arr {
			if s := strings.TrimSpace(fmt.Sprintf("%v", item)); s != "" {
				out = append(out, s)
			}
		}
		return out
	case string:
		return splitCSV(arr)
	default:
		return nil
	}
}

func mapIntSlice(m map[string]any, key string) []int {
	if m == nil {
		return nil
	}
	v, ok := m[key]
	if !ok || v == nil {
		return nil
	}
	if arr, ok := v.([]any); ok {
		out := make([]int, 0, len(arr))
		for _, item := range arr {
			if n, err := anyToInt(item); err == nil && n >= 0 && n <= 255 {
				out = append(out, n)
			}
		}
		return out
	}
	return nil
}

func parseMbps(raw string) int {
	raw = strings.ToLower(strings.TrimSpace(raw))
	raw = strings.TrimSuffix(raw, "mbps")
	raw = strings.TrimSpace(raw)
	n, _ := anyToInt(raw)
	return n
}

func defaultStr(v, fb string) string {
	if strings.TrimSpace(v) == "" {
		return fb
	}
	return v
}
