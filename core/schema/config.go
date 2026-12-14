package schema

import (
	"encoding/json"
	"time"
)

const (
	CurrentSchemaVersion = "1.0.0"

	// Active connection modes
	ModeWarp      = "warp"
	ModeCustom    = "custom"
	ModeChainWarp = "chain_warp"
	ModeRule      = "rule"

	// High-level routing modes (v2rayN / Hiddify style)
	RoutingModeRule   = "rule"
	RoutingModeGlobal = "global"
	RoutingModeDirect = "direct"

	// Core engines
	CoreSingBox = "sing-box"
	CoreXray    = "xray"

	// Built-in reserved outbound / endpoint tags
	TagDirect      = "direct"
	TagReject      = "reject"
	TagWarpBuiltin = "warp-builtin"
	TagWarpChain   = "warp-chain"
	TagProxySelect = "proxy-select"
	TagAutoURLTest = "auto-urltest"
	TagAIServices  = "ai-services"
	TagStreaming   = "streaming"
	TagRegionFast  = "region-fast"
	TagAdBlock     = "ad-block"
	TagLANDirect   = "lan-direct"

	// Node protocol types
	NodeVLESS       = "vless"
	NodeVMess       = "vmess"
	NodeTrojan      = "trojan"
	NodeShadowsocks = "shadowsocks"
	NodeHysteria2   = "hysteria2"
	NodeTUIC        = "tuic"
	NodeWireGuard   = "wireguard"
	NodeSOCKS       = "socks"
	NodeHTTP        = "http"

	// Transport types
	TransportTCP         = "tcp"
	TransportWS          = "ws"
	TransportGRPC        = "grpc"
	TransportHTTPUpgrade = "httpupgrade"
	TransportH2          = "h2"
	TransportXHTTP       = "xhttp"

	// Policy group types
	GroupSelector = "selector"
	GroupURLTest  = "urltest"
	GroupFallback = "fallback"

	// Route actions
	ActionRoute     = "route"
	ActionWarp      = "warp"
	ActionDirect    = "direct"
	ActionReject    = "reject"
	ActionHijackDNS = "hijack_dns"

	// Shields protection levels
	ShieldsOff        = "off"
	ShieldsStandard   = "standard"
	ShieldsAggressive = "aggressive"

	// DNS reject modes
	DNSRejectNXDomain = "nxdomain"
	DNSRejectRefused  = "refused"
	DNSRejectZeroIP   = "zero_ip"

	// Semantic UI connection states
	SemanticDisconnected    = "disconnected"
	SemanticWarpProtected   = "warp_protected"
	SemanticNodeAccelerated = "node_accelerated"
)

// VPangNConfig is the single source of truth for VPangN across Go core,
// Windows WinUI 3 visual/code editors, and Android Jetpack Compose.
type VPangNConfig struct {
	SchemaVersion string               `json:"schema_version"`
	Meta          MetaConfig           `json:"meta"`
	Engine        EngineConfig         `json:"engine"`
	Warp          WarpConfig           `json:"warp"`
	Nodes         []NodeConfig         `json:"nodes"`
	Subscriptions []SubscriptionConfig `json:"subscriptions"`
	Groups        []PolicyGroupConfig  `json:"groups"`
	Routing       RoutingConfig        `json:"routing"`
	Shields       ShieldsConfig        `json:"shields"`
	DNS           DNSConfig            `json:"dns"`
	Labs          LabsConfig           `json:"labs"`
}

// MetaConfig tracks profile identity and current active routing mode.
type MetaConfig struct {
	ProfileID        string `json:"profile_id"`
	Name             string `json:"name"`
	ActiveMode       string `json:"active_mode"`
	RoutingMode      string `json:"routing_mode,omitempty"` // rule | global | direct
	SelectedGroup    string `json:"selected_group"`
	SelectedNodeID   string `json:"selected_node_id,omitempty"`
	DisconnectOnExit *bool  `json:"disconnect_on_exit,omitempty"`
	UpdatedAt        string `json:"updated_at"`
}

// ShouldDisconnectOnExit reports whether exiting or crashing the UI should automatically disconnect VPN (defaults to true).
func (m *MetaConfig) ShouldDisconnectOnExit() bool {
	if m == nil || m.DisconnectOnExit == nil {
		return true
	}
	return *m.DisconnectOnExit
}

// EngineConfig configures the proxy core, local inbounds, TUN, and APIs.
type EngineConfig struct {
	PrimaryCore  string             `json:"primary_core"`
	XrayBridge   XrayBridgeConfig   `json:"xray_bridge"`
	LogLevel     string             `json:"log_level"`
	MixedInbound MixedInboundConfig `json:"mixed_inbound"`
	TUN          TUNConfig          `json:"tun"`
	ClashAPI     ClashAPIConfig     `json:"clash_api"`
	ControlAPI   ControlAPIConfig   `json:"control_api"`
}

// XrayBridgeConfig reserves optional Xray-core mounting for protocols like XHTTP.
type XrayBridgeConfig struct {
	Enabled          bool     `json:"enabled"`
	BinaryPath       string   `json:"binary_path,omitempty"`
	LocalSocksPort   int      `json:"local_socks_port"`
	RoutedTransports []string `json:"routed_transports,omitempty"`
}

// MixedInboundConfig configures the local HTTP/SOCKS5 mixed proxy listener.
type MixedInboundConfig struct {
	Enabled        bool   `json:"enabled"`
	Listen         string `json:"listen"`
	Port           int    `json:"port"`
	SetSystemProxy bool   `json:"set_system_proxy"`
}

// TUNConfig configures the system-level TUN virtual network adapter (Phase 3/4).
type TUNConfig struct {
	Enabled       bool   `json:"enabled"`
	InterfaceName string `json:"interface_name"`
	MTU           int    `json:"mtu"`
	Inet4Address  string `json:"inet4_address"`
	Inet6Address  string `json:"inet6_address,omitempty"`
	Stack         string `json:"stack"` // system | gvisor | mixed
	AutoRoute     bool   `json:"auto_route"`
	StrictRoute   bool   `json:"strict_route"`
	Sniff         bool   `json:"sniff"`
}

// ClashAPIConfig configures sing-box's internal Clash-compatible API for hot switching.
type ClashAPIConfig struct {
	ExternalController string `json:"external_controller"`
	Secret             string `json:"secret,omitempty"`
}

// ControlAPIConfig configures VPangN's local HTTP REST + WebSocket API.
type ControlAPIConfig struct {
	Listen    string `json:"listen"`
	AuthToken string `json:"auth_token,omitempty"`
	IPCPipe   string `json:"ipc_pipe,omitempty"`
}

// WarpConfig configures built-in zero-config Cloudflare WARP protection.
type WarpConfig struct {
	Enabled      bool               `json:"enabled"`
	AutoRegister bool               `json:"auto_register"`
	AccountRef   string             `json:"account_ref,omitempty"`
	Endpoint     WarpEndpointConfig `json:"endpoint"`
	MTU          int                `json:"mtu"`
	IPv6         bool               `json:"ipv6"`
	ChainDetour  WarpChainConfig    `json:"chain_detour"`
	Failover     WarpFailoverConfig `json:"failover"`
}

// WarpEndpointConfig stores Cloudflare WARP Anycast endpoint and scanner settings.
type WarpEndpointConfig struct {
	Address           string   `json:"address"`
	Port              int      `json:"port"`
	AutoScan          bool     `json:"auto_scan"`
	ScanIntervalHours int      `json:"scan_interval_hours"`
	PreferredCIDRs    []string `json:"preferred_cidrs,omitempty"`
	LastLatencyMs     int      `json:"last_latency_ms,omitempty"`
}

// WarpChainConfig enables one-click "Custom Node + WARP Landing (Detour)" chaining.
type WarpChainConfig struct {
	Enabled     bool   `json:"enabled"`
	UpstreamTag string `json:"upstream_tag,omitempty"`
}

// WarpFailoverConfig controls automatic failover to built-in WARP on custom node outage.
type WarpFailoverConfig struct {
	Enabled        bool   `json:"enabled"`
	HealthCheckURL string `json:"health_check_url"`
	IntervalSec    int    `json:"interval_sec"`
	ToleranceMs    int    `json:"tolerance_ms"`
}

// NodeConfig represents a single proxy node across all supported protocols.
type NodeConfig struct {
	ID             string              `json:"id"`
	Tag            string              `json:"tag"`
	Type           string              `json:"type"`
	Server         string              `json:"server"`
	Port           int                 `json:"port"`
	Enabled        bool                `json:"enabled"`
	SubscriptionID string              `json:"subscription_id,omitempty"`
	Detour         string              `json:"detour,omitempty"`
	EngineHint     string              `json:"engine_hint,omitempty"` // auto | sing-box | xray
	Region          NodeRegion          `json:"region"`
	LastLatencyMs   int                 `json:"last_latency_ms,omitempty"`
	LastRealDelayMs int                 `json:"last_real_delay_ms,omitempty"`
	LastSpeedMBps   float64             `json:"last_speed_mbps,omitempty"`
	Auth            NodeAuthConfig      `json:"auth"`
	Transport      NodeTransportConfig `json:"transport"`
	TLS            NodeTLSConfig       `json:"tls"`
	Multiplex      NodeMultiplexConfig `json:"multiplex"`
}

// NodeRegion stores detected geography and flag badge info for UI display.
type NodeRegion struct {
	CountryCode  string `json:"country_code,omitempty"`
	FlagEmoji    string `json:"flag_emoji,omitempty"`
	AutoDetected bool   `json:"auto_detected"`
}

// NodeAuthConfig holds protocol-specific credentials and parameters.
type NodeAuthConfig struct {
	UUID              string   `json:"uuid,omitempty"`
	Username          string   `json:"username,omitempty"`
	Password          string   `json:"password,omitempty"`
	Method            string   `json:"method,omitempty"`
	Flow              string   `json:"flow,omitempty"`
	AlterID           int      `json:"alter_id,omitempty"`
	Security          string   `json:"security,omitempty"`
	PacketEncoding    string   `json:"packet_encoding,omitempty"`
	ObfsType          string   `json:"obfs_type,omitempty"`
	ObfsPassword      string   `json:"obfs_password,omitempty"`
	CongestionControl string   `json:"congestion_control,omitempty"`
	UpMbps            int      `json:"up_mbps,omitempty"`
	DownMbps          int      `json:"down_mbps,omitempty"`
	WGPrivateKey      string   `json:"wg_private_key,omitempty"`
	WGPublicKey       string   `json:"wg_public_key,omitempty"`
	WGPresharedKey    string   `json:"wg_preshared_key,omitempty"`
	WGReserved        []int    `json:"wg_reserved,omitempty"`
	WGLocalAddresses  []string `json:"wg_local_addresses,omitempty"`
	WGMTU             int      `json:"wg_mtu,omitempty"`
}

// NodeTransportConfig configures transport framing (TCP/WS/gRPC/HTTPUpgrade/H2/XHTTP).
type NodeTransportConfig struct {
	Type            string            `json:"type"`
	Path            string            `json:"path,omitempty"`
	Host            string            `json:"host,omitempty"`
	Headers         map[string]string `json:"headers,omitempty"`
	ServiceName     string            `json:"service_name,omitempty"`
	Mode            string            `json:"mode,omitempty"`
	MaxEarlyData    int               `json:"max_early_data,omitempty"`
	EarlyDataHeader string            `json:"early_data_header,omitempty"`
}

// NodeTLSConfig configures TLS, uTLS fingerprint, and REALITY parameters.
type NodeTLSConfig struct {
	Enabled         bool          `json:"enabled"`
	ServerName      string        `json:"server_name,omitempty"`
	Insecure        bool          `json:"insecure,omitempty"`
	ALPN            []string      `json:"alpn,omitempty"`
	UTLSFingerprint string        `json:"utls_fingerprint,omitempty"`
	Reality         RealityConfig `json:"reality"`
}

// RealityConfig holds XTLS REALITY handshake fields.
type RealityConfig struct {
	Enabled   bool   `json:"enabled"`
	PublicKey string `json:"public_key,omitempty"`
	ShortID   string `json:"short_id,omitempty"`
	SpiderX   string `json:"spider_x,omitempty"`
}

// NodeMultiplexConfig configures optional sing-mux multiplexing.
type NodeMultiplexConfig struct {
	Enabled        bool   `json:"enabled"`
	Protocol       string `json:"protocol,omitempty"`
	MaxConnections int    `json:"max_connections,omitempty"`
	Padding        bool   `json:"padding,omitempty"`
}

// SubscriptionConfig describes a remote subscription source.
type SubscriptionConfig struct {
	ID                  string                   `json:"id"`
	Name                string                   `json:"name"`
	URL                 string                   `json:"url"`
	UserAgent           string                   `json:"user_agent,omitempty"`
	AutoGroupTag        string                   `json:"auto_group_tag,omitempty"`
	AutoUpdate          bool                     `json:"auto_update"`
	UpdateIntervalHours int                      `json:"update_interval_hours"`
	LastUpdated         string                   `json:"last_updated,omitempty"`
	NodeCount           int                      `json:"node_count"`
	TrafficInfo         *SubscriptionTrafficInfo `json:"traffic_info,omitempty"`
}

// SubAutoGroupTag returns the deterministic sing-box urltest group tag for a subscription ID.
func SubAutoGroupTag(subID string) string {
	if len(subID) > 12 {
		return "sub-auto-" + subID[:12]
	}
	return "sub-auto-" + subID
}

// SubscriptionTrafficInfo stores parsed Subscription-Userinfo quota stats.
type SubscriptionTrafficInfo struct {
	UploadBytes   int64 `json:"upload_bytes"`
	DownloadBytes int64 `json:"download_bytes"`
	TotalBytes    int64 `json:"total_bytes"`
	ExpireUnix    int64 `json:"expire_unix"`
}

// PolicyGroupConfig models a visual strategy group card (selector / urltest / fallback).
type PolicyGroupConfig struct {
	ID            string   `json:"id"`
	Tag           string   `json:"tag"`
	Name          string   `json:"name"`
	Icon          string   `json:"icon,omitempty"`
	Type          string   `json:"type"`
	Members       []string `json:"members"`
	Selected      string   `json:"selected,omitempty"`
	URLTestURL    string   `json:"urltest_url,omitempty"`
	IntervalSec   int      `json:"interval_sec,omitempty"`
	ToleranceMs   int      `json:"tolerance_ms,omitempty"`
	BuiltinPreset string   `json:"builtin_preset,omitempty"`
}

// RoutingConfig models the drag-and-drop routing canvas and compiled .srs rule sets.
type RoutingConfig struct {
	FinalOutbound         string            `json:"final_outbound"`
	AutoDetectInterface   bool              `json:"auto_detect_interface"`
	DefaultDomainResolver string            `json:"default_domain_resolver,omitempty"`
	RuleSets              []RuleSetConfig   `json:"rule_sets"`
	Rules                 []RouteRuleConfig `json:"rules"`
}

// RuleSetConfig references either a Quantumult X remote/inline list or a binary .srs file.
type RuleSetConfig struct {
	Tag             string `json:"tag"`
	Name            string `json:"name"`
	SourceType      string `json:"source_type"` // qx_remote | qx_inline | srs_remote | srs_local
	URL             string `json:"url,omitempty"`
	Format          string `json:"format"` // quantumult_x | binary_srs | source_json
	LocalSRSPath    string `json:"local_srs_path,omitempty"`
	AutoUpdateHours int    `json:"auto_update_hours,omitempty"`
	RuleCount       int    `json:"rule_count,omitempty"`
	LastCompiledAt  string `json:"last_compiled_at,omitempty"`
}

// RouteRuleConfig represents an ordered rule card in the drag-and-drop canvas.
type RouteRuleConfig struct {
	ID      string         `json:"id"`
	Order   int            `json:"order"`
	Enabled bool           `json:"enabled"`
	Name    string         `json:"name"`
	Comment string         `json:"comment,omitempty"`
	Match   RouteRuleMatch `json:"match"`
	Action  string         `json:"action"` // route | warp | direct | reject | hijack_dns
	Target  string         `json:"target,omitempty"`
}

// RouteRuleMatch specifies matching criteria for a route rule.
type RouteRuleMatch struct {
	Domains        []string `json:"domains,omitempty"`
	DomainSuffixes []string `json:"domain_suffixes,omitempty"`
	DomainKeywords []string `json:"domain_keywords,omitempty"`
	DomainRegex    []string `json:"domain_regex,omitempty"`
	IPCIDRs        []string `json:"ip_cidrs,omitempty"`
	GeoIP          []string `json:"geoip,omitempty"`
	RuleSets       []string `json:"rule_sets,omitempty"`
	Ports          []uint16 `json:"ports,omitempty"`
	Network        string   `json:"network,omitempty"` // tcp | udp
	Protocol       []string `json:"protocol,omitempty"`
	ProcessNames   []string `json:"process_names,omitempty"`
	PackageNames   []string `json:"package_names,omitempty"`
	IPPrivate      bool     `json:"ip_private,omitempty"`
}

// ShieldsConfig controls Brave-style system-level ad & tracker blocking (VPangN Shields).
type ShieldsConfig struct {
	Level            string             `json:"level"` // off | standard | aggressive
	BlockQUICForAds  bool               `json:"block_quic_for_ads"`
	DNSRejectMode    string             `json:"dns_reject_mode"` // nxdomain | refused | zero_ip
	Lists            []ShieldListConfig `json:"lists"`
	AllowlistDomains []string           `json:"allowlist_domains,omitempty"`
	BlocklistDomains []string           `json:"blocklist_domains,omitempty"`
	Stats            ShieldsStatsConfig `json:"stats"`
}

// ShieldListConfig describes an adblock/tracker rule list compiled to .srs.
type ShieldListConfig struct {
	ID                  string `json:"id"`
	Tag                 string `json:"tag"`
	Name                string `json:"name"`
	Tier                string `json:"tier"` // standard | aggressive | custom
	URL                 string `json:"url,omitempty"`
	Format              string `json:"format"` // adguard | oisd | easylist | qx | binary_srs
	LocalSRSPath        string `json:"local_srs_path,omitempty"`
	Enabled             bool   `json:"enabled"`
	UpdateIntervalHours int    `json:"update_interval_hours"`
	RuleCount           int    `json:"rule_count,omitempty"`
	LastUpdated         string `json:"last_updated,omitempty"`
	ETag                string `json:"etag,omitempty"`
}

// ShieldsStatsConfig configures ad-block telemetry and saved traffic estimation.
type ShieldsStatsConfig struct {
	Enabled               bool  `json:"enabled"`
	AvgSavedBytesPerBlock int64 `json:"avg_saved_bytes_per_block"`
	RetentionDays         int   `json:"retention_days"`
}

// DNSConfig configures modern sing-box v1.12+ typed DNS servers and leak prevention.
type DNSConfig struct {
	Servers          []DNSServerConfig `json:"servers"`
	FakeIP           FakeIPConfig      `json:"fakeip"`
	IndependentCache bool              `json:"independent_cache"`
	FinalServer      string            `json:"final_server"`
	PreventLeak      bool              `json:"prevent_leak"`
}

// DNSServerConfig represents a typed DNS upstream server.
type DNSServerConfig struct {
	Tag        string `json:"tag"`
	Type       string `json:"type"` // https | tls | udp | quic | local | fakeip
	Server     string `json:"server,omitempty"`
	ServerPort uint16 `json:"server_port,omitempty"`
	Path       string `json:"path,omitempty"`
	Detour     string `json:"detour,omitempty"`
}

// FakeIPConfig configures optional FakeIP pools for TUN mode.
type FakeIPConfig struct {
	Enabled    bool   `json:"enabled"`
	Inet4Range string `json:"inet4_range,omitempty"`
	Inet6Range string `json:"inet6_range,omitempty"`
}

// LabsConfig holds optional power-user features disabled by default.
type LabsConfig struct {
	HTTPSRewrite HTTPSRewriteConfig `json:"https_rewrite"`
}

// HTTPSRewriteConfig reserves lightweight domain-scoped HTTPS rewrite extension support.
// Disabled by default so normal users are never forced to install a root certificate.
type HTTPSRewriteConfig struct {
	Enabled       bool          `json:"enabled"`
	TargetDomains []string      `json:"target_domains,omitempty"`
	CACertPath    string        `json:"ca_cert_path,omitempty"`
	Rules         []RewriteRule `json:"rules,omitempty"`
}

// RewriteRule defines a single Quantumult X-like lightweight HTTPS rewrite rule.
type RewriteRule struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	MatchRegex  string `json:"match_regex"`
	Action      string `json:"action"` // reject | 302 | 307 | header_replace | body_replace
	Replacement string `json:"replacement,omitempty"`
	Enabled     bool   `json:"enabled"`
}

// Clone returns a deep copy of VPangNConfig via JSON round-trip.
func (c *VPangNConfig) Clone() (*VPangNConfig, error) {
	raw, err := json.Marshal(c)
	if err != nil {
		return nil, err
	}
	var out VPangNConfig
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Touch updates Meta.UpdatedAt to the current UTC RFC3339 timestamp.
func (c *VPangNConfig) Touch() {
	c.Meta.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
}

// FindNodeByID looks up a node by its unique ID.
func (c *VPangNConfig) FindNodeByID(id string) *NodeConfig {
	for i := range c.Nodes {
		if c.Nodes[i].ID == id {
			return &c.Nodes[i]
		}
	}
	return nil
}

// FindNodeByTag looks up a node by its tag.
func (c *VPangNConfig) FindNodeByTag(tag string) *NodeConfig {
	for i := range c.Nodes {
		if c.Nodes[i].Tag == tag {
			return &c.Nodes[i]
		}
	}
	return nil
}

// FindGroupByTag looks up a policy group by its tag.
func (c *VPangNConfig) FindGroupByTag(tag string) *PolicyGroupConfig {
	for i := range c.Groups {
		if c.Groups[i].Tag == tag {
			return &c.Groups[i]
		}
	}
	return nil
}

// SemanticState maps runtime connection state + active mode/selection to UI semantic theme color:
// - disconnected -> quiet deep slate blue
// - warp_protected -> warm golden amber
// - node_accelerated -> electric blue / emerald green
func (c *VPangNConfig) SemanticState(connected bool, activeSelection string) string {
	if !connected {
		return SemanticDisconnected
	}
	if activeSelection == TagWarpBuiltin || (activeSelection == "" && c.Meta.ActiveMode == ModeWarp) {
		return SemanticWarpProtected
	}
	if c.Meta.ActiveMode == ModeWarp && activeSelection == "" {
		return SemanticWarpProtected
	}
	return SemanticNodeAccelerated
}
