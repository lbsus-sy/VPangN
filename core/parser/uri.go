package parser

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/vpangn/vpangn/core/schema"
)

// ParseURI parses a single proxy share URI into a unified VPangN NodeConfig.
// Supported schemes: vless://, vmess://, trojan://, ss://, hysteria2://, hy2://, tuic://, wireguard://, wg://
func ParseURI(raw string) (*schema.NodeConfig, error) {
	line := strings.TrimSpace(raw)
	if line == "" {
		return nil, errors.New("empty URI")
	}

	idx := strings.Index(line, "://")
	if idx <= 0 {
		return nil, fmt.Errorf("missing URI scheme in %q", line)
	}
	scheme := strings.ToLower(line[:idx])

	var (
		node *schema.NodeConfig
		err  error
	)
	switch scheme {
	case "vless":
		node, err = parseVLESS(line)
	case "vmess":
		node, err = parseVMess(line)
	case "trojan":
		node, err = parseTrojan(line)
	case "ss":
		node, err = parseShadowsocks(line)
	case "hysteria2", "hy2":
		node, err = parseHysteria2(line)
	case "tuic":
		node, err = parseTUIC(line)
	case "wireguard", "wg":
		node, err = parseWireGuard(line)
	default:
		return nil, fmt.Errorf("unsupported URI scheme %q", scheme)
	}
	if err != nil {
		return nil, err
	}

	if node.ID == "" {
		node.ID = uuid.NewString()
	}
	if strings.TrimSpace(node.Tag) == "" {
		node.Tag = fmt.Sprintf("%s-%s:%d", node.Type, node.Server, node.Port)
	}
	node.Enabled = true
	node.Region = DetectRegion(node.Tag)
	if node.EngineHint == "" {
		if node.Transport.Type == schema.TransportXHTTP {
			node.EngineHint = schema.CoreXray
		} else {
			node.EngineHint = "auto"
		}
	}
	return node, nil
}

// ParseURIBatch parses clipboard text, QR code content, or Base64 subscription payloads
// into deduplicated NodeConfig entries, returning any line-level warnings.
func ParseURIBatch(content string) ([]schema.NodeConfig, []string) {
	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		return nil, nil
	}

	// If content has no URI scheme prefix, try Base64 decoding (standard subscription format).
	if !strings.Contains(trimmed, "://") {
		if decoded, err := decodeBase64Flexible(trimmed); err == nil && strings.Contains(decoded, "://") {
			trimmed = decoded
		}
	}

	lines := strings.Split(strings.ReplaceAll(trimmed, "\r\n", "\n"), "\n")
	nodes := make([]schema.NodeConfig, 0, len(lines))
	var warnings []string
	tagCounts := make(map[string]int)

	for i, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		node, err := ParseURI(line)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("line %d: %v", i+1, err))
			continue
		}
		baseTag := node.Tag
		tagCounts[baseTag]++
		if tagCounts[baseTag] > 1 {
			node.Tag = fmt.Sprintf("%s (%d)", baseTag, tagCounts[baseTag])
		}
		nodes = append(nodes, *node)
	}
	return nodes, warnings
}

func parseVLESS(raw string) (*schema.NodeConfig, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("parse vless uri: %w", err)
	}
	port, err := parsePort(u.Port(), 443)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	tr := parseCommonTransport(q)
	tlsCfg := parseCommonTLS(q, false)
	syncTransportAndTLS(&tr, &tlsCfg)
	flow := q.Get("flow")
	if tr.Type != "" && tr.Type != schema.TransportTCP {
		flow = "" // XTLS Vision flow is only valid on TCP; breaks WS/gRPC/H2
	}
	node := &schema.NodeConfig{
		Tag:    unescapeFragment(u.Fragment),
		Type:   schema.NodeVLESS,
		Server: u.Hostname(),
		Port:   port,
		Auth: schema.NodeAuthConfig{
			UUID:           u.User.Username(),
			Flow:           flow,
			PacketEncoding: q.Get("packetEncoding"),
		},
		Transport: tr,
		TLS:       tlsCfg,
	}
	if node.Auth.UUID == "" {
		return nil, errors.New("vless URI missing UUID")
	}
	return node, nil
}

type vmessJSON struct {
	V    any    `json:"v"`
	PS   string `json:"ps"`
	Add  string `json:"add"`
	Port any    `json:"port"`
	ID   string `json:"id"`
	AID  any    `json:"aid"`
	Scy  string `json:"scy"`
	Net  string `json:"net"`
	Type string `json:"type"`
	Host string `json:"host"`
	Path string `json:"path"`
	TLS  string `json:"tls"`
	SNI  string `json:"sni"`
	ALPN string `json:"alpn"`
	FP   string `json:"fp"`
}

func parseVMess(raw string) (*schema.NodeConfig, error) {
	encoded := strings.TrimPrefix(raw, "vmess://")
	encoded = strings.TrimPrefix(encoded, "VMESS://")
	decoded, err := decodeBase64Flexible(strings.TrimSpace(encoded))
	if err != nil {
		return nil, fmt.Errorf("decode vmess base64: %w", err)
	}
	var payload vmessJSON
	if err := json.Unmarshal([]byte(decoded), &payload); err != nil {
		return nil, fmt.Errorf("unmarshal vmess json: %w", err)
	}
	port, err := anyToInt(payload.Port)
	if err != nil || port < 1 || port > 65535 {
		return nil, fmt.Errorf("invalid vmess port: %v", payload.Port)
	}
	aid, _ := anyToInt(payload.AID)
	security := payload.Scy
	if security == "" {
		security = "auto"
	}

	transportType := normalizeTransportType(payload.Net)
	tlsEnabled := strings.EqualFold(payload.TLS, "tls")
	sni := payload.SNI
	if sni == "" {
		sni = payload.Host
	}

	var alpn []string
	if payload.ALPN != "" {
		alpn = splitCSV(payload.ALPN)
	}

	tr := schema.NodeTransportConfig{
		Type:        transportType,
		Host:        payload.Host,
		Path:        payload.Path,
		ServiceName: payload.Path,
	}
	tlsCfg := schema.NodeTLSConfig{
		Enabled:         tlsEnabled,
		ServerName:      sni,
		ALPN:            alpn,
		UTLSFingerprint: payload.FP,
	}
	if tr.Type == schema.TransportWS {
		NormalizeWSPathEarlyData(&tr)
	}
	syncTransportAndTLS(&tr, &tlsCfg)

	return &schema.NodeConfig{
		Tag:    payload.PS,
		Type:   schema.NodeVMess,
		Server: payload.Add,
		Port:   port,
		Auth: schema.NodeAuthConfig{
			UUID:     payload.ID,
			AlterID:  aid,
			Security: security,
		},
		Transport: tr,
		TLS:       tlsCfg,
	}, nil
}

func parseTrojan(raw string) (*schema.NodeConfig, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("parse trojan uri: %w", err)
	}
	port, err := parsePort(u.Port(), 443)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	password := u.User.Username()
	if password == "" {
		return nil, errors.New("trojan URI missing password")
	}
	tr := parseCommonTransport(q)
	tlsCfg := parseCommonTLS(q, true)
	syncTransportAndTLS(&tr, &tlsCfg)
	return &schema.NodeConfig{
		Tag:       unescapeFragment(u.Fragment),
		Type:      schema.NodeTrojan,
		Server:    u.Hostname(),
		Port:      port,
		Auth:      schema.NodeAuthConfig{Password: password},
		Transport: tr,
		TLS:       tlsCfg,
	}, nil
}

func parseShadowsocks(raw string) (*schema.NodeConfig, error) {
	// Handles both SIP002: ss://base64(method:password)@host:port#tag
	// and Legacy: ss://base64(method:password@host:port)#tag
	rest := raw[len("ss://"):]
	tag := ""
	if hashIdx := strings.IndexByte(rest, '#'); hashIdx >= 0 {
		tag = unescapeFragment(rest[hashIdx+1:])
		rest = rest[:hashIdx]
	}

	var method, password, server string
	var port int

	if strings.Contains(rest, "@") {
		u, err := url.Parse("ss://" + rest)
		if err != nil {
			return nil, fmt.Errorf("parse ss SIP002 uri: %w", err)
		}
		server = u.Hostname()
		p, err := parsePort(u.Port(), 0)
		if err != nil {
			return nil, err
		}
		port = p

		if pwd, hasPwd := u.User.Password(); hasPwd {
			method = u.User.Username()
			password = pwd
		} else {
			userInfo, err := decodeBase64Flexible(u.User.Username())
			if err != nil {
				return nil, fmt.Errorf("decode ss userinfo: %w", err)
			}
			parts := strings.SplitN(userInfo, ":", 2)
			if len(parts) != 2 {
				return nil, errors.New("invalid ss userinfo format")
			}
			method, password = parts[0], parts[1]
		}
	} else {
		decoded, err := decodeBase64Flexible(rest)
		if err != nil {
			return nil, fmt.Errorf("decode legacy ss uri: %w", err)
		}
		atIdx := strings.LastIndexByte(decoded, '@')
		if atIdx < 0 {
			return nil, errors.New("invalid legacy ss payload missing '@'")
		}
		creds := strings.SplitN(decoded[:atIdx], ":", 2)
		if len(creds) != 2 {
			return nil, errors.New("invalid legacy ss credentials")
		}
		method, password = creds[0], creds[1]

		hostPort := decoded[atIdx+1:]
		u, err := url.Parse("ss://" + hostPort)
		if err != nil {
			return nil, fmt.Errorf("parse legacy ss host:port: %w", err)
		}
		server = u.Hostname()
		p, err := parsePort(u.Port(), 0)
		if err != nil {
			return nil, err
		}
		port = p
	}

	return &schema.NodeConfig{
		Tag:    tag,
		Type:   schema.NodeShadowsocks,
		Server: server,
		Port:   port,
		Auth: schema.NodeAuthConfig{
			Method:   method,
			Password: password,
		},
		Transport: schema.NodeTransportConfig{Type: schema.TransportTCP},
	}, nil
}

func parseHysteria2(raw string) (*schema.NodeConfig, error) {
	normalized := raw
	if strings.HasPrefix(strings.ToLower(raw), "hy2://") {
		normalized = "hysteria2://" + raw[len("hy2://"):]
	}
	u, err := url.Parse(normalized)
	if err != nil {
		return nil, fmt.Errorf("parse hysteria2 uri: %w", err)
	}
	port, err := parsePort(u.Port(), 443)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	password := u.User.Username()
	if pwd, ok := u.User.Password(); ok && pwd != "" {
		password = password + ":" + pwd
	}
	if password == "" {
		return nil, errors.New("hysteria2 URI missing password")
	}

	upMbps, _ := strconv.Atoi(q.Get("upmbps"))
	downMbps, _ := strconv.Atoi(q.Get("downmbps"))
	tlsCfg := parseCommonTLS(q, true)
	if q.Get("insecure") == "1" || strings.EqualFold(q.Get("insecure"), "true") {
		tlsCfg.Insecure = true
	}

	return &schema.NodeConfig{
		Tag:    unescapeFragment(u.Fragment),
		Type:   schema.NodeHysteria2,
		Server: u.Hostname(),
		Port:   port,
		Auth: schema.NodeAuthConfig{
			Password:     password,
			ObfsType:     q.Get("obfs"),
			ObfsPassword: q.Get("obfs-password"),
			UpMbps:       upMbps,
			DownMbps:     downMbps,
		},
		TLS: tlsCfg,
	}, nil
}

func parseTUIC(raw string) (*schema.NodeConfig, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("parse tuic uri: %w", err)
	}
	port, err := parsePort(u.Port(), 443)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	id := u.User.Username()
	password, _ := u.User.Password()
	if id == "" || password == "" {
		return nil, errors.New("tuic URI requires uuid:password")
	}
	cc := q.Get("congestion_control")
	if cc == "" {
		cc = "bbr"
	}
	return &schema.NodeConfig{
		Tag:    unescapeFragment(u.Fragment),
		Type:   schema.NodeTUIC,
		Server: u.Hostname(),
		Port:   port,
		Auth: schema.NodeAuthConfig{
			UUID:              id,
			Password:          password,
			CongestionControl: cc,
		},
		TLS: parseCommonTLS(q, true),
	}, nil
}

func parseWireGuard(raw string) (*schema.NodeConfig, error) {
	normalized := raw
	if strings.HasPrefix(strings.ToLower(raw), "wg://") {
		normalized = "wireguard://" + raw[len("wg://"):]
	}
	u, err := url.Parse(normalized)
	if err != nil {
		return nil, fmt.Errorf("parse wireguard uri: %w", err)
	}
	port, err := parsePort(u.Port(), 51820)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	privKey, _ := url.QueryUnescape(u.User.Username())
	pubKey := q.Get("publickey")
	if pubKey == "" {
		pubKey = q.Get("public_key")
	}
	addresses := splitCSV(q.Get("address"))
	mtu, _ := strconv.Atoi(q.Get("mtu"))
	var reserved []int
	if resRaw := q.Get("reserved"); resRaw != "" {
		for _, tok := range splitCSV(resRaw) {
			if n, convErr := strconv.Atoi(tok); convErr == nil && n >= 0 && n <= 255 {
				reserved = append(reserved, n)
			}
		}
	}

	return &schema.NodeConfig{
		Tag:    unescapeFragment(u.Fragment),
		Type:   schema.NodeWireGuard,
		Server: u.Hostname(),
		Port:   port,
		Auth: schema.NodeAuthConfig{
			WGPrivateKey:     privKey,
			WGPublicKey:      pubKey,
			WGPresharedKey:   q.Get("presharedkey"),
			WGLocalAddresses: addresses,
			WGReserved:       reserved,
			WGMTU:            mtu,
		},
	}, nil
}

func parseCommonTransport(q url.Values) schema.NodeTransportConfig {
	t := normalizeTransportType(q.Get("type"))
	rawPath := q.Get("path")
	// Handle double-URL-encoded paths commonly generated by panels (e.g. %2F%3Fed%3D2048)
	if strings.Contains(rawPath, "%2F") || strings.Contains(rawPath, "%2f") || strings.Contains(rawPath, "%3F") || strings.Contains(rawPath, "%3f") {
		if dec, err := url.QueryUnescape(rawPath); err == nil {
			rawPath = dec
		}
	}
	cfg := schema.NodeTransportConfig{
		Type:            t,
		Path:            rawPath,
		Host:            q.Get("host"),
		ServiceName:     q.Get("serviceName"),
		Mode:            q.Get("mode"),
		EarlyDataHeader: q.Get("eh"),
	}
	if cfg.ServiceName == "" {
		cfg.ServiceName = q.Get("service_name")
	}
	if edStr := q.Get("ed"); edStr != "" {
		if edVal, err := strconv.Atoi(edStr); err == nil && edVal > 0 {
			cfg.MaxEarlyData = edVal
			if cfg.EarlyDataHeader == "" {
				cfg.EarlyDataHeader = "Sec-WebSocket-Protocol"
			}
		}
	}
	if t == schema.TransportWS {
		NormalizeWSPathEarlyData(&cfg)
	}
	return cfg
}

// NormalizeWSPathEarlyData extracts Xray/Hiddify-style "?ed=2048" from WebSocket paths into
// sing-box MaxEarlyData + EarlyDataHeaderName, strips accidental bracketed Host values, and
// normalizes the path so Cloudflare/Railway/Xray servers never return HTTP 404.
func NormalizeWSPathEarlyData(tr *schema.NodeTransportConfig) {
	if tr == nil {
		return
	}
	// Auto-heal accidental "[host.example.com]" formatting from array-typed JSON headers
	h := strings.TrimSpace(tr.Host)
	if strings.HasPrefix(h, "[") && strings.HasSuffix(h, "]") && !strings.Contains(h, ":") {
		h = strings.TrimSpace(h[1 : len(h)-1])
	}
	tr.Host = h

	if tr.Type != schema.TransportWS && tr.Type != schema.TransportHTTPUpgrade {
		return
	}
	p := strings.TrimSpace(tr.Path)
	for i := 0; i < 2; i++ {
		if strings.Contains(p, "%2F") || strings.Contains(p, "%2f") ||
			strings.Contains(p, "%3F") || strings.Contains(p, "%3f") ||
			strings.Contains(p, "%3D") || strings.Contains(p, "%3d") {
			if dec, err := url.QueryUnescape(p); err == nil && dec != p {
				p = dec
				continue
			}
		}
		break
	}
	if tr.Type == schema.TransportWS {
		if idx := strings.IndexByte(p, '?'); idx >= 0 {
			basePath := p[:idx]
			queryStr := p[idx+1:]
			if vals, err := url.ParseQuery(queryStr); err == nil {
				changed := false
				if edRaw := vals.Get("ed"); edRaw != "" {
					if edVal, convErr := strconv.Atoi(edRaw); convErr == nil && edVal > 0 {
						tr.MaxEarlyData = edVal
						if tr.EarlyDataHeader == "" {
							tr.EarlyDataHeader = "Sec-WebSocket-Protocol"
						}
					}
					vals.Del("ed")
					changed = true
				}
				if ehRaw := vals.Get("eh"); ehRaw != "" {
					tr.EarlyDataHeader = ehRaw
					vals.Del("eh")
					changed = true
				}
				if changed {
					if encoded := vals.Encode(); encoded != "" {
						p = basePath + "?" + encoded
					} else {
						p = basePath
					}
				}
			}
		}
		if tr.MaxEarlyData > 0 && tr.EarlyDataHeader == "" {
			tr.EarlyDataHeader = "Sec-WebSocket-Protocol"
		}
	}
	if p == "" {
		p = "/"
	} else if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	tr.Path = p
}

// SyncTransportAndTLS aligns SNI <-> Host and WebSocket/HTTPUpgrade TLS ALPN identically to Hiddify/Xray.
func SyncTransportAndTLS(tr *schema.NodeTransportConfig, tlsCfg *schema.NodeTLSConfig) {
	if tr == nil || tlsCfg == nil {
		return
	}
	NormalizeWSPathEarlyData(tr)
	if tlsCfg.Enabled && tlsCfg.ServerName == "" && tr.Host != "" {
		tlsCfg.ServerName = tr.Host
	}
	if (tr.Type == schema.TransportWS || tr.Type == schema.TransportHTTPUpgrade) && tr.Host == "" && tlsCfg.ServerName != "" {
		tr.Host = tlsCfg.ServerName
	}
	if (tr.Type == schema.TransportWS || tr.Type == schema.TransportHTTPUpgrade) && tlsCfg.Enabled && !tlsCfg.Reality.Enabled {
		// WebSocket / HTTPUpgrade over TLS (especially Cloudflare CDN / Railway with uTLS firefox/chrome)
		// MUST negotiate http/1.1 ALPN so TLS does not upgrade to HTTP/2 and break HTTP/1.1 Upgrade.
		tlsCfg.ALPN = []string{"http/1.1"}
	}
}

func syncTransportAndTLS(tr *schema.NodeTransportConfig, tlsCfg *schema.NodeTLSConfig) {
	SyncTransportAndTLS(tr, tlsCfg)
}

func parseCommonTLS(q url.Values, defaultTLS bool) schema.NodeTLSConfig {
	sec := strings.ToLower(q.Get("security"))
	tlsEnabled := defaultTLS
	realityEnabled := false
	switch sec {
	case "tls", "xtls":
		tlsEnabled = true
	case "reality":
		tlsEnabled = true
		realityEnabled = true
	case "none":
		tlsEnabled = false
	}
	if q.Get("tls") == "1" || strings.EqualFold(q.Get("tls"), "true") {
		tlsEnabled = true
	}
	sni := q.Get("sni")
	if sni == "" {
		sni = q.Get("peer")
	}
	if sni == "" {
		sni = q.Get("host")
	}
	insecure := q.Get("allowInsecure") == "1" ||
		strings.EqualFold(q.Get("allowInsecure"), "true") ||
		q.Get("allow_insecure") == "1" ||
		strings.EqualFold(q.Get("insecure"), "1") ||
		strings.EqualFold(q.Get("insecure"), "true")

	return schema.NodeTLSConfig{
		Enabled:         tlsEnabled,
		ServerName:      sni,
		Insecure:        insecure,
		ALPN:            splitCSV(q.Get("alpn")),
		UTLSFingerprint: q.Get("fp"),
		Reality: schema.RealityConfig{
			Enabled:   realityEnabled,
			PublicKey: q.Get("pbk"),
			ShortID:   q.Get("sid"),
			SpiderX:   q.Get("spx"),
		},
	}
}

func normalizeTransportType(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "tcp", "raw":
		return schema.TransportTCP
	case "ws", "websocket":
		return schema.TransportWS
	case "grpc":
		return schema.TransportGRPC
	case "httpupgrade":
		return schema.TransportHTTPUpgrade
	case "h2", "http":
		return schema.TransportH2
	case "xhttp", "splithttp":
		return schema.TransportXHTTP
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

func parsePort(raw string, fallback int) (int, error) {
	if raw == "" {
		if fallback > 0 {
			return fallback, nil
		}
		return 0, errors.New("missing port")
	}
	p, err := strconv.Atoi(raw)
	if err != nil || p < 1 || p > 65535 {
		return 0, fmt.Errorf("invalid port %q", raw)
	}
	return p, nil
}

func unescapeFragment(frag string) string {
	if frag == "" {
		return ""
	}
	if decoded, err := url.QueryUnescape(frag); err == nil {
		return strings.TrimSpace(decoded)
	}
	return strings.TrimSpace(frag)
}

func splitCSV(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func decodeBase64Flexible(s string) (string, error) {
	clean := strings.TrimSpace(s)
	clean = strings.NewReplacer("\r", "", "\n", "", " ", "").Replace(clean)
	encodings := []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	}
	for _, enc := range encodings {
		if raw, err := enc.DecodeString(clean); err == nil {
			return string(raw), nil
		}
	}
	return "", errors.New("invalid base64 encoding")
}

func anyToInt(v any) (int, error) {
	switch val := v.(type) {
	case float64:
		return int(val), nil
	case int:
		return val, nil
	case string:
		if strings.TrimSpace(val) == "" {
			return 0, nil
		}
		return strconv.Atoi(strings.TrimSpace(val))
	case nil:
		return 0, nil
	default:
		return 0, fmt.Errorf("unsupported integer type %T", v)
	}
}
