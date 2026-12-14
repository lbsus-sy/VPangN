using System.Text.Json;
using System.Text.Json.Serialization;

namespace VPangN.CoreClient.Models;

public sealed class HealthResponse
{
    [JsonPropertyName("status")] public string Status { get; set; } = string.Empty;
    [JsonPropertyName("product")] public string Product { get; set; } = string.Empty;
    [JsonPropertyName("slogan")] public string Slogan { get; set; } = string.Empty;
    [JsonPropertyName("version")] public string Version { get; set; } = string.Empty;
}

public sealed class StatusEnvelope
{
    [JsonPropertyName("engine")] public EngineStatus Engine { get; set; } = new();
    [JsonPropertyName("traffic")] public TrafficStats Traffic { get; set; } = new();
    [JsonPropertyName("shields")] public ShieldsStatsSnapshot Shields { get; set; } = new();
}

public sealed class EngineStatus
{
    [JsonPropertyName("running")] public bool Running { get; set; }
    [JsonPropertyName("core_name")] public string CoreName { get; set; } = "sing-box";
    [JsonPropertyName("core_version")] public string CoreVersion { get; set; } = string.Empty;
    [JsonPropertyName("started_at")] public string? StartedAt { get; set; }
    [JsonPropertyName("uptime_sec")] public long UptimeSec { get; set; }
    [JsonPropertyName("start_count")] public long StartCount { get; set; }
    [JsonPropertyName("active_mode")] public string ActiveMode { get; set; } = VPangNConstants.ModeWarp;
    [JsonPropertyName("semantic_state")] public string SemanticState { get; set; } = VPangNConstants.SemanticDisconnected;
    [JsonPropertyName("active_group")] public string ActiveGroup { get; set; } = VPangNConstants.TagProxySelect;
    [JsonPropertyName("selected_outbound")] public string SelectedOutbound { get; set; } = string.Empty;
    [JsonPropertyName("group_selections")] public Dictionary<string, string> GroupSelections { get; set; } = new();
    [JsonPropertyName("mixed_listen")] public string? MixedListen { get; set; }
    [JsonPropertyName("tun_enabled")] public bool TunEnabled { get; set; }
    [JsonPropertyName("shields_level")] public string ShieldsLevel { get; set; } = VPangNConstants.ShieldsStandard;
    [JsonPropertyName("xray_bridge_active")] public bool XrayBridgeActive { get; set; }
}

public sealed class TrafficStats
{
    [JsonPropertyName("upload_bytes_total")] public long UploadBytesTotal { get; set; }
    [JsonPropertyName("download_bytes_total")] public long DownloadBytesTotal { get; set; }
    [JsonPropertyName("upload_bytes_per_sec")] public long UploadBytesPerSec { get; set; }
    [JsonPropertyName("download_bytes_per_sec")] public long DownloadBytesPerSec { get; set; }
    [JsonPropertyName("active_connections")] public long ActiveConnections { get; set; }
    [JsonPropertyName("uptime_sec")] public long UptimeSec { get; set; }
    [JsonPropertyName("timestamp")] public string Timestamp { get; set; } = string.Empty;
}

public sealed class BlockedEvent
{
    [JsonPropertyName("timestamp")] public string Timestamp { get; set; } = string.Empty;
    [JsonPropertyName("domain")] public string Domain { get; set; } = string.Empty;
    [JsonPropertyName("network")] public string Network { get; set; } = string.Empty;
    [JsonPropertyName("protocol")] public string? Protocol { get; set; }
    [JsonPropertyName("rule_set_tag")] public string? RuleSetTag { get; set; }
    [JsonPropertyName("estimated_saved_bytes")] public long EstimatedSavedBytes { get; set; }
}

public sealed class DomainCount
{
    [JsonPropertyName("domain")] public string Domain { get; set; } = string.Empty;
    [JsonPropertyName("count")] public long Count { get; set; }
}

public sealed class ShieldsStatsSnapshot
{
    [JsonPropertyName("date")] public string Date { get; set; } = string.Empty;
    [JsonPropertyName("today_blocked_count")] public long TodayBlockedCount { get; set; }
    [JsonPropertyName("today_saved_bytes")] public long TodaySavedBytes { get; set; }
    [JsonPropertyName("total_blocked_count")] public long TotalBlockedCount { get; set; }
    [JsonPropertyName("total_saved_bytes")] public long TotalSavedBytes { get; set; }
    [JsonPropertyName("top_domains")] public List<DomainCount> TopDomains { get; set; } = [];
    [JsonPropertyName("recent_events")] public List<BlockedEvent> RecentEvents { get; set; } = [];
}

public sealed class ValidationError
{
    [JsonPropertyName("path")] public string Path { get; set; } = string.Empty;
    [JsonPropertyName("code")] public string Code { get; set; } = string.Empty;
    [JsonPropertyName("message")] public string Message { get; set; } = string.Empty;
    [JsonPropertyName("severity")] public string Severity { get; set; } = "error";
}

public sealed class ValidationResult
{
    [JsonPropertyName("valid")] public bool Valid { get; set; }
    [JsonPropertyName("errors")] public List<ValidationError> Errors { get; set; } = [];
    [JsonPropertyName("warnings")] public List<ValidationError> Warnings { get; set; } = [];
}

public sealed class PutConfigResponse
{
    [JsonPropertyName("saved")] public bool Saved { get; set; }
    [JsonPropertyName("validation")] public ValidationResult Validation { get; set; } = new();
    [JsonPropertyName("config")] public VPangNConfig Config { get; set; } = new();
}

public sealed class SelectOutboundResponse
{
    [JsonPropertyName("switched")] public bool Switched { get; set; }
    [JsonPropertyName("group")] public string Group { get; set; } = string.Empty;
    [JsonPropertyName("outbound")] public string Outbound { get; set; } = string.Empty;
    [JsonPropertyName("switch_microsec")] public long SwitchMicrosec { get; set; }
    [JsonPropertyName("status")] public EngineStatus Status { get; set; } = new();
}

public sealed class ImportUriResponse
{
    [JsonPropertyName("count")] public int Count { get; set; }
    [JsonPropertyName("nodes")] public List<NodeConfig> Nodes { get; set; } = [];
    [JsonPropertyName("warnings")] public List<string>? Warnings { get; set; }
}

public sealed class ImportSubscriptionResponse
{
    [JsonPropertyName("nodes")] public List<NodeConfig> Nodes { get; set; } = [];
    [JsonPropertyName("traffic_info")] public SubscriptionTrafficInfo? TrafficInfo { get; set; }
    [JsonPropertyName("warnings")] public List<string>? Warnings { get; set; }
}

public sealed class ConvertQxResponse
{
    [JsonPropertyName("rule_set")] public RuleSetConfig RuleSet { get; set; } = new();
    [JsonPropertyName("parsed")] public ParsedRuleSetSummary Parsed { get; set; } = new();
}

public sealed class ParsedRuleSetSummary
{
    [JsonPropertyName("total_count")] public int TotalCount { get; set; }
    [JsonPropertyName("skipped_lines")] public int SkippedLines { get; set; }
    [JsonPropertyName("geoips")] public List<string>? GeoIps { get; set; }
    [JsonPropertyName("warnings")] public List<string>? Warnings { get; set; }
}

public sealed class PingNodesResponse
{
    [JsonPropertyName("results")] public List<NodePingResult> Results { get; set; } = [];
}

public sealed class NodePingResult
{
    [JsonPropertyName("node_id")] public string? NodeId { get; set; }
    [JsonPropertyName("tag")] public string Tag { get; set; } = string.Empty;
    [JsonPropertyName("latency_ms")] public int LatencyMs { get; set; }
    [JsonPropertyName("reachable")] public bool Reachable { get; set; }
    [JsonPropertyName("error")] public string? Error { get; set; }
}

public sealed class WarpRegisterResponse
{
    [JsonPropertyName("newly_registered")] public bool NewlyRegistered { get; set; }
    [JsonPropertyName("account_id")] public string AccountId { get; set; } = string.Empty;
    [JsonPropertyName("public_key")] public string PublicKey { get; set; } = string.Empty;
    [JsonPropertyName("ipv4")] public string IPv4 { get; set; } = string.Empty;
    [JsonPropertyName("ipv6")] public string? IPv6 { get; set; }
    [JsonPropertyName("reserved")] public List<int> Reserved { get; set; } = [];
    [JsonPropertyName("endpoint_host")] public string EndpointHost { get; set; } = string.Empty;
    [JsonPropertyName("endpoint_port")] public int EndpointPort { get; set; }
}

public sealed class WarpScanResponse
{
    [JsonPropertyName("best")] public WarpScanResult? Best { get; set; }
    [JsonPropertyName("results")] public List<WarpScanResult> Results { get; set; } = [];
}

public sealed class WarpScanResult
{
    [JsonPropertyName("ip")] public string Ip { get; set; } = string.Empty;
    [JsonPropertyName("port")] public int Port { get; set; }
    [JsonPropertyName("latency_ms")] public int LatencyMs { get; set; }
    [JsonPropertyName("reachable")] public bool Reachable { get; set; }
    [JsonPropertyName("error")] public string? Error { get; set; }
}

public sealed class SetShieldsLevelResponse
{
    [JsonPropertyName("level")] public string Level { get; set; } = string.Empty;
    [JsonPropertyName("block_quic_for_ads")] public bool BlockQuicForAds { get; set; }
    [JsonPropertyName("status")] public EngineStatus Status { get; set; } = new();
}

public sealed class RuleMatchQuery
{
    [JsonPropertyName("input")] public string? Input { get; set; }
    [JsonPropertyName("domain")] public string? Domain { get; set; }
    [JsonPropertyName("ip")] public string? Ip { get; set; }
    [JsonPropertyName("port")] public ushort Port { get; set; }
    [JsonPropertyName("network")] public string? Network { get; set; }
    [JsonPropertyName("protocol")] public string? Protocol { get; set; }
}

public sealed class RuleMatchResult
{
    [JsonPropertyName("matched")] public bool Matched { get; set; }
    [JsonPropertyName("layer")] public string Layer { get; set; } = string.Empty;
    [JsonPropertyName("rule_id")] public string? RuleId { get; set; }
    [JsonPropertyName("rule_name")] public string RuleName { get; set; } = string.Empty;
    [JsonPropertyName("rule_set_tag")] public string? RuleSetTag { get; set; }
    [JsonPropertyName("action")] public string Action { get; set; } = string.Empty;
    [JsonPropertyName("target_outbound")] public string TargetOutbound { get; set; } = string.Empty;
    [JsonPropertyName("resolved_outbound")] public string ResolvedOutbound { get; set; } = string.Empty;
    [JsonPropertyName("explanation")] public string Explanation { get; set; } = string.Empty;
}

public sealed class WsEventEnvelope
{
    [JsonPropertyName("type")] public string Type { get; set; } = string.Empty;
    [JsonPropertyName("data")] public JsonElement Data { get; set; }
}

public sealed class ShieldsPulsePayload
{
    [JsonPropertyName("event")] public BlockedEvent Event { get; set; } = new();
    [JsonPropertyName("stats")] public ShieldsStatsSnapshot Stats { get; set; } = new();
}

public sealed class DnsLeakAuditDto
{
    [JsonPropertyName("protected")] public bool Protected { get; set; }
    [JsonPropertyName("tun_enabled")] public bool TunEnabled { get; set; }
    [JsonPropertyName("strict_route")] public bool StrictRoute { get; set; }
    [JsonPropertyName("dns_hijack_active")] public bool DnsHijackActive { get; set; }
    [JsonPropertyName("prevent_leak")] public bool PreventLeak { get; set; }
    [JsonPropertyName("issues")] public List<string>? Issues { get; set; }
}

public sealed class NetworkRecoveryEventDto
{
    [JsonPropertyName("timestamp")] public string Timestamp { get; set; } = string.Empty;
    [JsonPropertyName("reason")] public string Reason { get; set; } = string.Empty;
    [JsonPropertyName("previous_fingerprint")] public string? PreviousFingerprint { get; set; }
    [JsonPropertyName("current_fingerprint")] public string? CurrentFingerprint { get; set; }
    [JsonPropertyName("reset_succeeded")] public bool ResetSucceeded { get; set; }
    [JsonPropertyName("error")] public string? Error { get; set; }
}

public sealed class NetworkWatchdogStatusDto
{
    [JsonPropertyName("active")] public bool Active { get; set; }
    [JsonPropertyName("current_fingerprint")] public string? CurrentFingerprint { get; set; }
    [JsonPropertyName("recovery_count")] public long RecoveryCount { get; set; }
    [JsonPropertyName("last_recovery")] public NetworkRecoveryEventDto? LastRecovery { get; set; }
}

public sealed class SystemStatusResponse
{
    [JsonPropertyName("service_mode")] public bool ServiceMode { get; set; }
    [JsonPropertyName("elevated")] public bool Elevated { get; set; }
    [JsonPropertyName("wintun_embedded")] public bool WintunEmbedded { get; set; }
    [JsonPropertyName("tun_enabled")] public bool TunEnabled { get; set; }
    [JsonPropertyName("set_system_proxy")] public bool SetSystemProxy { get; set; }
    [JsonPropertyName("strict_route")] public bool StrictRoute { get; set; }
    [JsonPropertyName("prevent_dns_leak")] public bool PreventDnsLeak { get; set; }
    [JsonPropertyName("ipc_pipe")] public string IpcPipe { get; set; } = string.Empty;
    [JsonPropertyName("dns_leak_audit")] public DnsLeakAuditDto DnsLeakAudit { get; set; } = new();
    [JsonPropertyName("network_watchdog")] public NetworkWatchdogStatusDto NetworkWatchdog { get; set; } = new();
}

public sealed class SetSystemProxyResponse
{
    [JsonPropertyName("set_system_proxy")] public bool SetSystemProxy { get; set; }
    [JsonPropertyName("status")] public EngineStatus Status { get; set; } = new();
}

public sealed class SetTunResponse
{
    [JsonPropertyName("tun_enabled")] public bool TunEnabled { get; set; }
    [JsonPropertyName("strict_route")] public bool StrictRoute { get; set; }
    [JsonPropertyName("prevent_dns_leak")] public bool PreventDnsLeak { get; set; }
    [JsonPropertyName("dns_leak_audit")] public DnsLeakAuditDto DnsLeakAudit { get; set; } = new();
    [JsonPropertyName("status")] public EngineStatus Status { get; set; } = new();
}
