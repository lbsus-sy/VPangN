package engine

import (
	"context"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/vpangn/vpangn/core/schema"
	"github.com/vpangn/vpangn/core/warp"
)

// StartOptions provides runtime dependencies injected when starting or reloading the proxy engine.
type StartOptions struct {
	WarpAccount       *warp.Account
	PlatformInterface adapter.PlatformInterface
}

// EngineStatus captures the live runtime status of the proxy engine for UI rendering.
type EngineStatus struct {
	Running          bool              `json:"running"`
	CoreName         string            `json:"core_name"`
	CoreVersion      string            `json:"core_version"`
	StartedAt        string            `json:"started_at,omitempty"`
	UptimeSec        int64             `json:"uptime_sec"`
	StartCount       int64             `json:"start_count"`
	ActiveMode       string            `json:"active_mode"`
	RoutingMode      string            `json:"routing_mode"`
	SemanticState    string            `json:"semantic_state"`
	ActiveGroup      string            `json:"active_group"`
	SelectedOutbound string            `json:"selected_outbound"`
	ResolvedOutbound string            `json:"resolved_outbound,omitempty"`
	GroupSelections  map[string]string `json:"group_selections"`
	MixedListen      string            `json:"mixed_listen,omitempty"`
	SetSystemProxy   bool              `json:"set_system_proxy"`
	TUNEnabled       bool              `json:"tun_enabled"`
	ShieldsLevel     string            `json:"shields_level"`
	XrayBridgeActive bool              `json:"xray_bridge_active"`
}

// TrafficStats holds real-time upload/download throughput and active connection counts.
type TrafficStats struct {
	UploadBytesTotal    int64  `json:"upload_bytes_total"`
	DownloadBytesTotal  int64  `json:"download_bytes_total"`
	UploadBytesPerSec   int64  `json:"upload_bytes_per_sec"`
	DownloadBytesPerSec int64  `json:"download_bytes_per_sec"`
	ActiveConnections   int64  `json:"active_connections"`
	UptimeSec           int64  `json:"uptime_sec"`
	Timestamp           string `json:"timestamp"`
}

// NodePingResult reports a node's TCPing and/or Real Delay (URLTest) latency result.
type NodePingResult struct {
	NodeID      string `json:"node_id,omitempty"`
	Tag         string `json:"tag"`
	Mode        string `json:"mode,omitempty"` // tcping | real | both
	LatencyMs   int    `json:"latency_ms"`
	TCPingMs    int    `json:"tcping_ms,omitempty"`
	RealDelayMs int    `json:"real_delay_ms,omitempty"`
	Reachable   bool   `json:"reachable"`
	Error       string `json:"error,omitempty"`
}

// NodeSpeedResult reports a node's real HTTP download throughput measurement.
type NodeSpeedResult struct {
	NodeID     string  `json:"node_id,omitempty"`
	Tag        string  `json:"tag"`
	SpeedMBps  float64 `json:"speed_mbps"`
	BytesRead  int64   `json:"bytes_read"`
	DurationMs int64   `json:"duration_ms"`
	LatencyMs  int     `json:"latency_ms"`
	Reachable  bool    `json:"reachable"`
	Error      string  `json:"error,omitempty"`
}

// ExitIPCheckResult reports live external exit IP, country, Cloudflare POP, and WARP status.
type ExitIPCheckResult struct {
	ViaProxy         bool   `json:"via_proxy"`
	ExitIP           string `json:"exit_ip,omitempty"`
	CountryCode      string `json:"country_code,omitempty"`
	Colo             string `json:"colo,omitempty"`
	WarpStatus       string `json:"warp_status,omitempty"` // on | plus | off
	LatencyMs        int    `json:"latency_ms"`
	ActiveOutbound   string `json:"active_outbound,omitempty"`
	ResolvedOutbound string `json:"resolved_outbound,omitempty"`
	Error            string `json:"error,omitempty"`
}

// ActiveDelayResult reports the live end-to-end real delay of the currently active proxy outbound.
type ActiveDelayResult struct {
	Running          bool   `json:"running"`
	ActiveOutbound   string `json:"active_outbound,omitempty"`
	ResolvedOutbound string `json:"resolved_outbound,omitempty"`
	RealDelayMs      int    `json:"real_delay_ms"`
	Reachable        bool   `json:"reachable"`
	TestedAt         string `json:"tested_at"`
	Error            string `json:"error,omitempty"`
}

// ActiveConnectionInfo represents a live proxied TCP/UDP flow in the diagnostics inspector.
type ActiveConnectionInfo struct {
	ID            string `json:"id"`
	Network       string `json:"network"`
	Protocol      string `json:"protocol,omitempty"`
	Destination   string `json:"destination"`
	Outbound      string `json:"outbound"`
	Rule          string `json:"rule,omitempty"`
	UploadBytes   int64  `json:"upload_bytes"`
	DownloadBytes int64  `json:"download_bytes"`
	StartedAt     string `json:"started_at"`
}

// RuleMatchQuery is the input to the instant rule hit tester in the visual routing canvas.
type RuleMatchQuery struct {
	Input    string `json:"input,omitempty"` // URL, host:port, domain, or IP
	Domain   string `json:"domain,omitempty"`
	IP       string `json:"ip,omitempty"`
	Port     uint16 `json:"port,omitempty"`
	Network  string `json:"network,omitempty"`  // tcp | udp
	Protocol string `json:"protocol,omitempty"` // http | tls | quic | dns
}

// RuleMatchResult explains which layer/rule matched a test query and which outbound it resolves to.
type RuleMatchResult struct {
	Matched          bool   `json:"matched"`
	Layer            string `json:"layer"` // shields | routing | final
	RuleID           string `json:"rule_id,omitempty"`
	RuleName         string `json:"rule_name"`
	RuleSetTag       string `json:"rule_set_tag,omitempty"`
	Action           string `json:"action"`
	TargetOutbound   string `json:"target_outbound"`
	ResolvedOutbound string `json:"resolved_outbound"`
	Explanation      string `json:"explanation"`
}

// ProxyEngine defines the unified proxy core abstraction.
// Primary implementation: SingBoxEngine; optional sidecar/bridge: XrayAdapter.
type ProxyEngine interface {
	Name() string
	Start(ctx context.Context, cfg *schema.VPangNConfig, opts StartOptions) error
	Stop() error
	Reload(ctx context.Context, cfg *schema.VPangNConfig, opts StartOptions) error
	ResetNetwork(reason string) error
	Status() EngineStatus
	SwitchGroupOutbound(groupTag, outboundTag string) error
	GroupSelections() map[string]string
	TrafficSnapshot() TrafficStats
	PingNodes(ctx context.Context, cfg *schema.VPangNConfig, nodeTags []string, timeout time.Duration) []NodePingResult
	TestNodes(ctx context.Context, cfg *schema.VPangNConfig, nodeTags []string, mode string, testURL string, timeout time.Duration) []NodePingResult
	SpeedTestNodes(ctx context.Context, cfg *schema.VPangNConfig, nodeTags []string, testURL string, timeout time.Duration) []NodeSpeedResult
	CheckExitIP(ctx context.Context, cfg *schema.VPangNConfig, timeout time.Duration) ExitIPCheckResult
	CheckActiveDelay(ctx context.Context, testURL string, timeout time.Duration) ActiveDelayResult
	ActiveConnections() []ActiveConnectionInfo
	LogBuffer() *LogBuffer
	TestRuleMatch(cfg *schema.VPangNConfig, query RuleMatchQuery) RuleMatchResult
}
