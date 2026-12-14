package parser

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/sagernet/sing-box/common/srs"
	"github.com/vpangn/vpangn/core/schema"
)

func TestParseAllSupportedURISchemes(t *testing.T) {
	vmessPayload, _ := json.Marshal(map[string]any{
		"v": "2", "ps": "日本 東京 VMess", "add": "jp.example.com", "port": "443",
		"id": "11111111-2222-3333-4444-555555555555", "aid": 0, "scy": "auto",
		"net": "ws", "host": "cdn.example.com", "path": "/ws", "tls": "tls", "sni": "jp.example.com",
	})
	vmessURI := "vmess://" + base64.StdEncoding.EncodeToString(vmessPayload)

	ssCred := base64.RawURLEncoding.EncodeToString([]byte("2022-blake3-aes-128-gcm:mySecretKey123=="))
	ssURI := "ss://" + ssCred + "@sg.example.com:8388#%E6%96%B0%E5%8A%A0%E5%9D%A1-SS"

	cases := []struct {
		name      string
		uri       string
		wantType  string
		wantCode  string
		extraTest func(t *testing.T, n *schema.NodeConfig)
	}{
		{
			name:     "VLESS REALITY",
			uri:      "vless://aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee@hk.example.com:443?encryption=none&flow=xtls-rprx-vision&security=reality&sni=www.microsoft.com&fp=chrome&pbk=PUBLIC_KEY_XYZ&sid=a1b2c3&type=tcp#%E9%A6%99%E6%B8%AF-REALITY",
			wantType: schema.NodeVLESS,
			wantCode: "HK",
			extraTest: func(t *testing.T, n *schema.NodeConfig) {
				if !n.TLS.Enabled || !n.TLS.Reality.Enabled || n.TLS.Reality.PublicKey != "PUBLIC_KEY_XYZ" {
					t.Fatalf("REALITY fields not parsed: %+v", n.TLS)
				}
				if n.Auth.Flow != "xtls-rprx-vision" {
					t.Fatalf("expected vision flow, got %q", n.Auth.Flow)
				}
			},
		},
		{
			name:     "VLESS XHTTP hints Xray",
			uri:      "vless://aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee@us.example.com:443?security=tls&sni=us.example.com&type=xhttp&path=/xhttp#US-XHTTP",
			wantType: schema.NodeVLESS,
			wantCode: "US",
			extraTest: func(t *testing.T, n *schema.NodeConfig) {
				if n.Transport.Type != schema.TransportXHTTP || n.EngineHint != schema.CoreXray {
					t.Fatalf("expected xhttp + xray hint, got transport=%s hint=%s", n.Transport.Type, n.EngineHint)
				}
			},
		},
		{
			name:     "VMess WS TLS",
			uri:      vmessURI,
			wantType: schema.NodeVMess,
			wantCode: "JP",
			extraTest: func(t *testing.T, n *schema.NodeConfig) {
				if n.Transport.Type != schema.TransportWS || n.Transport.Path != "/ws" {
					t.Fatalf("unexpected vmess transport: %+v", n.Transport)
				}
			},
		},
		{
			name:     "Trojan gRPC",
			uri:      "trojan://superpass@tw.example.com:443?sni=tw.example.com&type=grpc&serviceName=tun#%E5%8F%B0%E7%81%A3-Trojan",
			wantType: schema.NodeTrojan,
			wantCode: "TW",
			extraTest: func(t *testing.T, n *schema.NodeConfig) {
				if n.Transport.Type != schema.TransportGRPC || n.Transport.ServiceName != "tun" {
					t.Fatalf("unexpected trojan grpc: %+v", n.Transport)
				}
			},
		},
		{
			name:     "Shadowsocks SIP002",
			uri:      ssURI,
			wantType: schema.NodeShadowsocks,
			wantCode: "SG",
			extraTest: func(t *testing.T, n *schema.NodeConfig) {
				if n.Auth.Method != "2022-blake3-aes-128-gcm" || n.Port != 8388 {
					t.Fatalf("unexpected ss node: %+v", n)
				}
			},
		},
		{
			name:     "Hysteria2 Salamander",
			uri:      "hy2://hy2pass@kr.example.com:8443?sni=kr.example.com&obfs=salamander&obfs-password=obfssecret&upmbps=50&downmbps=200#KR-Seoul-HY2",
			wantType: schema.NodeHysteria2,
			wantCode: "KR",
			extraTest: func(t *testing.T, n *schema.NodeConfig) {
				if n.Auth.ObfsType != "salamander" || n.Auth.DownMbps != 200 {
					t.Fatalf("unexpected hy2 auth: %+v", n.Auth)
				}
			},
		},
		{
			name:     "TUIC BBR",
			uri:      "tuic://11111111-2222-3333-4444-555555555555:tuicpass@de.example.com:443?congestion_control=bbr&alpn=h3&sni=de.example.com#Frankfurt-TUIC",
			wantType: schema.NodeTUIC,
			wantCode: "DE",
		},
		{
			name:     "WireGuard Reserved",
			uri:      "wireguard://PRIVATEKEY==@162.159.192.1:2408?publickey=PUBLICKEY==&address=172.16.0.2/32&reserved=12,34,56&mtu=1280#WARP-Custom",
			wantType: schema.NodeWireGuard,
			wantCode: "",
			extraTest: func(t *testing.T, n *schema.NodeConfig) {
				if len(n.Auth.WGReserved) != 3 || n.Auth.WGReserved[1] != 34 {
					t.Fatalf("unexpected wg reserved: %v", n.Auth.WGReserved)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			node, err := ParseURI(tc.uri)
			if err != nil {
				t.Fatalf("ParseURI failed: %v", err)
			}
			if node.Type != tc.wantType {
				t.Fatalf("want type %s, got %s", tc.wantType, node.Type)
			}
			if tc.wantCode != "" && node.Region.CountryCode != tc.wantCode {
				t.Fatalf("want region %s, got %+v", tc.wantCode, node.Region)
			}
			if tc.extraTest != nil {
				tc.extraTest(t, node)
			}
		})
	}
}

func TestParseURIBatchBase64AndUserInfo(t *testing.T) {
	rawList := "trojan://p1@hk1.example.com:443#HK-Node\ntrojan://p2@hk2.example.com:443#HK-Node\n"
	encoded := base64.StdEncoding.EncodeToString([]byte(rawList))

	nodes, warnings := ParseURIBatch(encoded)
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	if len(nodes) != 2 {
		t.Fatalf("expected 2 nodes, got %d", len(nodes))
	}
	if nodes[0].Tag != "HK-Node" || nodes[1].Tag != "HK-Node (2)" {
		t.Fatalf("expected deduplicated tags, got %q and %q", nodes[0].Tag, nodes[1].Tag)
	}

	info := ParseUserInfoHeader("upload=100; download=500; total=10000; expire=1800000000")
	if info == nil || info.DownloadBytes != 500 || info.TotalBytes != 10000 {
		t.Fatalf("unexpected Subscription-Userinfo parse: %+v", info)
	}
}

func TestQuantumultXCompileToSRSAndReadBack(t *testing.T) {
	qx := `
# Quantumult X AI & Ad test list
HOST, api.openai.com, AI
HOST-SUFFIX, claude.ai, AI
HOST-SUFFIX, .ad.test.vpangn.local, REJECT
HOST-KEYWORD, doubleclick, REJECT
HOST-WILDCARD, *.ads.*.example.net, REJECT
IP-CIDR, 198.51.100.0/24, PROXY, no-resolve
IP6-CIDR, 2001:db8::/32, PROXY
GEOIP, CN, DIRECT
`
	parsed := ParseQuantumultXRules(qx)
	if parsed.TotalCount != 7 {
		t.Fatalf("expected 7 compiled rule items (excluding geoip), got %d (%+v)", parsed.TotalCount, parsed)
	}
	if len(parsed.GeoIPs) != 1 || parsed.GeoIPs[0] != "CN" {
		t.Fatalf("expected GEOIP CN captured, got %v", parsed.GeoIPs)
	}

	outPath := filepath.Join(t.TempDir(), "qx-rules.srs")
	if err := CompileToSRSFile(parsed, outPath); err != nil {
		t.Fatalf("CompileToSRSFile failed: %v", err)
	}

	compat, err := ReadSRSFile(outPath)
	if err != nil {
		t.Fatalf("ReadSRSFile failed: %v", err)
	}
	if len(compat.Options.Rules) != 1 {
		t.Fatalf("expected 1 headless rule in .srs, got %d", len(compat.Options.Rules))
	}
	rule := compat.Options.Rules[0].DefaultOptions
	if len(rule.Domain) != 1 || rule.Domain[0] != "api.openai.com" {
		t.Fatalf("unexpected domains after .srs round-trip: %v", rule.Domain)
	}
	if len(rule.DomainSuffix) != 2 || len(rule.IPCIDR) != 2 {
		t.Fatalf("unexpected suffixes=%v ipcidrs=%v", rule.DomainSuffix, rule.IPCIDR)
	}
}

func TestAdBlockCompileToSRSBytes(t *testing.T) {
	filter := `
! Title: AdGuard Test
||ad.test.vpangn.local^
||tracker.example.org^$important
@@||safe.example.org^
||safe.example.org^
*.telemetry.example.net
0.0.0.0 pixel.ads.test
example.com##.banner-ad
`
	parsed := ParseAdBlockRules(filter)
	if parsed.TotalCount != 4 {
		t.Fatalf("expected 4 adblock items (with safe.example.org exempted), got %d (%+v)", parsed.TotalCount, parsed)
	}
	rawSRS, err := CompileToSRSBytes(parsed)
	if err != nil {
		t.Fatalf("CompileToSRSBytes failed: %v", err)
	}
	if !bytes.HasPrefix(rawSRS, srs.MagicBytes[:]) {
		t.Fatalf("missing SRS magic header")
	}
	compat, err := srs.Read(bytes.NewReader(rawSRS), true)
	if err != nil {
		t.Fatalf("srs.Read failed: %v", err)
	}
	if len(compat.Options.Rules) != 1 {
		t.Fatalf("expected 1 headless rule, got %d", len(compat.Options.Rules))
	}
}
