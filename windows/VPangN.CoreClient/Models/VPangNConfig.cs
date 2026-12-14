using System.Text.Json;
using System.Text.Json.Serialization;

namespace VPangN.CoreClient.Models;

public static class VPangNConstants
{
    public const string ModeWarp = "warp";
    public const string ModeCustom = "custom";
    public const string ModeChainWarp = "chain_warp";
    public const string ModeRule = "rule";

    public const string RoutingModeRule = "rule";
    public const string RoutingModeGlobal = "global";
    public const string RoutingModeDirect = "direct";

    public const string TagDirect = "direct";
    public const string TagReject = "reject";
    public const string TagWarpBuiltin = "warp-builtin";
    public const string TagWarpChain = "warp-chain";
    public const string TagProxySelect = "proxy-select";
    public const string TagAutoUrlTest = "auto-urltest";
    public const string TagAiServices = "ai-services";
    public const string TagStreaming = "streaming";
    public const string TagRegionFast = "region-fast";
    public const string TagAdBlock = "ad-block";
    public const string TagLanDirect = "lan-direct";

    public const string ShieldsOff = "off";
    public const string ShieldsStandard = "standard";
    public const string ShieldsAggressive = "aggressive";

    public const string SemanticDisconnected = "disconnected";
    public const string SemanticWarpProtected = "warp_protected";
    public const string SemanticNodeAccelerated = "node_accelerated";

    public static readonly JsonSerializerOptions JsonOptions = new()
    {
        WriteIndented = true,
        DefaultIgnoreCondition = JsonIgnoreCondition.WhenWritingNull,
        PropertyNameCaseInsensitive = true
    };
}

public sealed class VPangNConfig
{
    [JsonPropertyName("schema_version")] public string SchemaVersion { get; set; } = "1.0.0";
    [JsonPropertyName("meta")] public MetaConfig Meta { get; set; } = new();
    [JsonPropertyName("engine")] public EngineConfig Engine { get; set; } = new();
    [JsonPropertyName("warp")] public WarpConfig Warp { get; set; } = new();
    [JsonPropertyName("nodes")] public List<NodeConfig> Nodes { get; set; } = [];
    [JsonPropertyName("subscriptions")] public List<SubscriptionConfig> Subscriptions { get; set; } = [];
    [JsonPropertyName("groups")] public List<PolicyGroupConfig> Groups { get; set; } = [];
    [JsonPropertyName("routing")] public RoutingConfig Routing { get; set; } = new();
    [JsonPropertyName("shields")] public ShieldsConfig Shields { get; set; } = new();
    [JsonPropertyName("dns")] public DnsConfig Dns { get; set; } = new();
    [JsonPropertyName("labs")] public LabsConfig Labs { get; set; } = new();

    public VPangNConfig Clone()
    {
        var json = JsonSerializer.Serialize(this, VPangNConstants.JsonOptions);
        return JsonSerializer.Deserialize<VPangNConfig>(json, VPangNConstants.JsonOptions) ?? new VPangNConfig();
    }
}

public sealed class MetaConfig
{
    [JsonPropertyName("profile_id")] public string ProfileId { get; set; } = string.Empty;
    [JsonPropertyName("name")] public string Name { get; set; } = "VPangN Default";
    [JsonPropertyName("active_mode")] public string ActiveMode { get; set; } = VPangNConstants.ModeWarp;
    [JsonPropertyName("routing_mode")] public string RoutingMode { get; set; } = VPangNConstants.RoutingModeRule;
    [JsonPropertyName("selected_group")] public string SelectedGroup { get; set; } = VPangNConstants.TagProxySelect;
    [JsonPropertyName("selected_node_id")] public string? SelectedNodeId { get; set; }
    [JsonPropertyName("disconnect_on_exit")] public bool? DisconnectOnExit { get; set; } = true;
    [JsonPropertyName("updated_at")] public string UpdatedAt { get; set; } = string.Empty;
}

public sealed class EngineConfig
{
    [JsonPropertyName("primary_core")] public string PrimaryCore { get; set; } = "sing-box";
    [JsonPropertyName("xray_bridge")] public XrayBridgeConfig XrayBridge { get; set; } = new();
    [JsonPropertyName("log_level")] public string LogLevel { get; set; } = "info";
    [JsonPropertyName("mixed_inbound")] public MixedInboundConfig MixedInbound { get; set; } = new();
    [JsonPropertyName("tun")] public TunConfig Tun { get; set; } = new();
    [JsonPropertyName("clash_api")] public ClashApiConfig ClashApi { get; set; } = new();
    [JsonPropertyName("control_api")] public ControlApiConfig ControlApi { get; set; } = new();
}

public sealed class XrayBridgeConfig
{
    [JsonPropertyName("enabled")] public bool Enabled { get; set; }
    [JsonPropertyName("binary_path")] public string? BinaryPath { get; set; }
    [JsonPropertyName("local_socks_port")] public int LocalSocksPort { get; set; } = 20810;
    [JsonPropertyName("routed_transports")] public List<string>? RoutedTransports { get; set; }
}

public sealed class MixedInboundConfig
{
    [JsonPropertyName("enabled")] public bool Enabled { get; set; } = true;
    [JsonPropertyName("listen")] public string Listen { get; set; } = "127.0.0.1";
    [JsonPropertyName("port")] public int Port { get; set; } = 20808;
    [JsonPropertyName("set_system_proxy")] public bool SetSystemProxy { get; set; }
}

public sealed class TunConfig
{
    [JsonPropertyName("enabled")] public bool Enabled { get; set; }
    [JsonPropertyName("interface_name")] public string InterfaceName { get; set; } = "vpangn-tun";
    [JsonPropertyName("mtu")] public int Mtu { get; set; } = 1400;
    [JsonPropertyName("inet4_address")] public string Inet4Address { get; set; } = "172.19.0.1/30";
    [JsonPropertyName("inet6_address")] public string? Inet6Address { get; set; }
    [JsonPropertyName("stack")] public string Stack { get; set; } = "mixed";
    [JsonPropertyName("auto_route")] public bool AutoRoute { get; set; } = true;
    [JsonPropertyName("strict_route")] public bool StrictRoute { get; set; } = true;
    [JsonPropertyName("sniff")] public bool Sniff { get; set; } = true;
}

public sealed class ClashApiConfig
{
    [JsonPropertyName("external_controller")] public string ExternalController { get; set; } = "127.0.0.1:29090";
    [JsonPropertyName("secret")] public string? Secret { get; set; }
}

public sealed class ControlApiConfig
{
    [JsonPropertyName("listen")] public string Listen { get; set; } = "127.0.0.1:29091";
    [JsonPropertyName("auth_token")] public string? AuthToken { get; set; }
    [JsonPropertyName("ipc_pipe")] public string? IpcPipe { get; set; }
}

public sealed class WarpConfig
{
    [JsonPropertyName("enabled")] public bool Enabled { get; set; } = true;
    [JsonPropertyName("auto_register")] public bool AutoRegister { get; set; } = true;
    [JsonPropertyName("account_ref")] public string? AccountRef { get; set; }
    [JsonPropertyName("endpoint")] public WarpEndpointConfig Endpoint { get; set; } = new();
    [JsonPropertyName("mtu")] public int Mtu { get; set; } = 1280;
    [JsonPropertyName("ipv6")] public bool IPv6 { get; set; }
    [JsonPropertyName("chain_detour")] public WarpChainConfig ChainDetour { get; set; } = new();
    [JsonPropertyName("failover")] public WarpFailoverConfig Failover { get; set; } = new();
}

public sealed class WarpEndpointConfig
{
    [JsonPropertyName("address")] public string Address { get; set; } = "engage.cloudflareclient.com";
    [JsonPropertyName("port")] public int Port { get; set; } = 2408;
    [JsonPropertyName("auto_scan")] public bool AutoScan { get; set; } = true;
    [JsonPropertyName("scan_interval_hours")] public int ScanIntervalHours { get; set; } = 24;
    [JsonPropertyName("preferred_cidrs")] public List<string>? PreferredCidrs { get; set; }
    [JsonPropertyName("last_latency_ms")] public int LastLatencyMs { get; set; }
}

public sealed class WarpChainConfig
{
    [JsonPropertyName("enabled")] public bool Enabled { get; set; }
    [JsonPropertyName("upstream_tag")] public string? UpstreamTag { get; set; }
}

public sealed class WarpFailoverConfig
{
    [JsonPropertyName("enabled")] public bool Enabled { get; set; } = true;
    [JsonPropertyName("health_check_url")] public string HealthCheckUrl { get; set; } = "https://www.gstatic.com/generate_204";
    [JsonPropertyName("interval_sec")] public int IntervalSec { get; set; } = 180;
    [JsonPropertyName("tolerance_ms")] public int ToleranceMs { get; set; } = 80;
}

public sealed class NodeConfig
{
    [JsonPropertyName("id")] public string Id { get; set; } = Guid.NewGuid().ToString();
    [JsonPropertyName("tag")] public string Tag { get; set; } = string.Empty;
    [JsonPropertyName("type")] public string Type { get; set; } = "vless";
    [JsonPropertyName("server")] public string Server { get; set; } = string.Empty;
    [JsonPropertyName("port")] public int Port { get; set; } = 443;
    [JsonPropertyName("enabled")] public bool Enabled { get; set; } = true;
    [JsonPropertyName("subscription_id")] public string? SubscriptionId { get; set; }
    [JsonPropertyName("detour")] public string? Detour { get; set; }
    [JsonPropertyName("engine_hint")] public string? EngineHint { get; set; } = "auto";
    [JsonPropertyName("region")] public NodeRegion Region { get; set; } = new();
    [JsonPropertyName("last_latency_ms")] public int LastLatencyMs { get; set; }
    [JsonPropertyName("last_real_delay_ms")] public int LastRealDelayMs { get; set; }
    [JsonPropertyName("last_speed_mbps")] public double LastSpeedMBps { get; set; }
    [JsonPropertyName("auth")] public NodeAuthConfig Auth { get; set; } = new();
    [JsonPropertyName("transport")] public NodeTransportConfig Transport { get; set; } = new();
    [JsonPropertyName("tls")] public NodeTlsConfig Tls { get; set; } = new();
    [JsonPropertyName("multiplex")] public NodeMultiplexConfig Multiplex { get; set; } = new();
}

public sealed class NodeRegion
{
    [JsonPropertyName("country_code")] public string? CountryCode { get; set; }
    [JsonPropertyName("flag_emoji")] public string? FlagEmoji { get; set; }
    [JsonPropertyName("auto_detected")] public bool AutoDetected { get; set; }
}

public sealed class NodeAuthConfig
{
    [JsonPropertyName("uuid")] public string? Uuid { get; set; }
    [JsonPropertyName("username")] public string? Username { get; set; }
    [JsonPropertyName("password")] public string? Password { get; set; }
    [JsonPropertyName("method")] public string? Method { get; set; }
    [JsonPropertyName("flow")] public string? Flow { get; set; }
    [JsonPropertyName("alter_id")] public int AlterId { get; set; }
    [JsonPropertyName("security")] public string? Security { get; set; }
    [JsonPropertyName("packet_encoding")] public string? PacketEncoding { get; set; }
    [JsonPropertyName("obfs_type")] public string? ObfsType { get; set; }
    [JsonPropertyName("obfs_password")] public string? ObfsPassword { get; set; }
    [JsonPropertyName("congestion_control")] public string? CongestionControl { get; set; }
    [JsonPropertyName("up_mbps")] public int UpMbps { get; set; }
    [JsonPropertyName("down_mbps")] public int DownMbps { get; set; }
    [JsonPropertyName("wg_private_key")] public string? WgPrivateKey { get; set; }
    [JsonPropertyName("wg_public_key")] public string? WgPublicKey { get; set; }
    [JsonPropertyName("wg_preshared_key")] public string? WgPresharedKey { get; set; }
    [JsonPropertyName("wg_reserved")] public List<int>? WgReserved { get; set; }
    [JsonPropertyName("wg_local_addresses")] public List<string>? WgLocalAddresses { get; set; }
    [JsonPropertyName("wg_mtu")] public int WgMtu { get; set; }
}

public sealed class NodeTransportConfig
{
    [JsonPropertyName("type")] public string Type { get; set; } = "tcp";
    [JsonPropertyName("path")] public string? Path { get; set; }
    [JsonPropertyName("host")] public string? Host { get; set; }
    [JsonPropertyName("headers")] public Dictionary<string, string>? Headers { get; set; }
    [JsonPropertyName("service_name")] public string? ServiceName { get; set; }
    [JsonPropertyName("mode")] public string? Mode { get; set; }
    [JsonPropertyName("max_early_data")] public int MaxEarlyData { get; set; }
    [JsonPropertyName("early_data_header")] public string? EarlyDataHeader { get; set; }
}

public sealed class NodeTlsConfig
{
    [JsonPropertyName("enabled")] public bool Enabled { get; set; }
    [JsonPropertyName("server_name")] public string? ServerName { get; set; }
    [JsonPropertyName("insecure")] public bool Insecure { get; set; }
    [JsonPropertyName("alpn")] public List<string>? Alpn { get; set; }
    [JsonPropertyName("utls_fingerprint")] public string? UtlsFingerprint { get; set; }
    [JsonPropertyName("reality")] public RealityConfig Reality { get; set; } = new();
}

public sealed class RealityConfig
{
    [JsonPropertyName("enabled")] public bool Enabled { get; set; }
    [JsonPropertyName("public_key")] public string? PublicKey { get; set; }
    [JsonPropertyName("short_id")] public string? ShortId { get; set; }
    [JsonPropertyName("spider_x")] public string? SpiderX { get; set; }
}

public sealed class NodeMultiplexConfig
{
    [JsonPropertyName("enabled")] public bool Enabled { get; set; }
    [JsonPropertyName("protocol")] public string? Protocol { get; set; }
    [JsonPropertyName("max_connections")] public int MaxConnections { get; set; }
    [JsonPropertyName("padding")] public bool Padding { get; set; }
}

public sealed class SubscriptionConfig
{
    [JsonPropertyName("id")] public string Id { get; set; } = Guid.NewGuid().ToString();
    [JsonPropertyName("name")] public string Name { get; set; } = string.Empty;
    [JsonPropertyName("url")] public string Url { get; set; } = string.Empty;
    [JsonPropertyName("user_agent")] public string? UserAgent { get; set; }
    [JsonPropertyName("auto_group_tag")] public string? AutoGroupTag { get; set; }
    [JsonPropertyName("auto_update")] public bool AutoUpdate { get; set; }
    [JsonPropertyName("update_interval_hours")] public int UpdateIntervalHours { get; set; } = 24;
    [JsonPropertyName("last_updated")] public string? LastUpdated { get; set; }
    [JsonPropertyName("node_count")] public int NodeCount { get; set; }
    [JsonPropertyName("traffic_info")] public SubscriptionTrafficInfo? TrafficInfo { get; set; }
}

public sealed class SubscriptionTrafficInfo
{
    [JsonPropertyName("upload_bytes")] public long UploadBytes { get; set; }
    [JsonPropertyName("download_bytes")] public long DownloadBytes { get; set; }
    [JsonPropertyName("total_bytes")] public long TotalBytes { get; set; }
    [JsonPropertyName("expire_unix")] public long ExpireUnix { get; set; }
}

public sealed class PolicyGroupConfig
{
    [JsonPropertyName("id")] public string Id { get; set; } = Guid.NewGuid().ToString();
    [JsonPropertyName("tag")] public string Tag { get; set; } = string.Empty;
    [JsonPropertyName("name")] public string Name { get; set; } = string.Empty;
    [JsonPropertyName("icon")] public string? Icon { get; set; }
    [JsonPropertyName("type")] public string Type { get; set; } = "selector";
    [JsonPropertyName("members")] public List<string> Members { get; set; } = [];
    [JsonPropertyName("selected")] public string? Selected { get; set; }
    [JsonPropertyName("urltest_url")] public string? UrlTestUrl { get; set; }
    [JsonPropertyName("interval_sec")] public int IntervalSec { get; set; }
    [JsonPropertyName("tolerance_ms")] public int ToleranceMs { get; set; }
    [JsonPropertyName("builtin_preset")] public string? BuiltinPreset { get; set; }
}

public sealed class RoutingConfig
{
    [JsonPropertyName("final_outbound")] public string FinalOutbound { get; set; } = VPangNConstants.TagProxySelect;
    [JsonPropertyName("auto_detect_interface")] public bool AutoDetectInterface { get; set; } = true;
    [JsonPropertyName("default_domain_resolver")] public string? DefaultDomainResolver { get; set; }
    [JsonPropertyName("rule_sets")] public List<RuleSetConfig> RuleSets { get; set; } = [];
    [JsonPropertyName("rules")] public List<RouteRuleConfig> Rules { get; set; } = [];
}

public sealed class RuleSetConfig
{
    [JsonPropertyName("tag")] public string Tag { get; set; } = string.Empty;
    [JsonPropertyName("name")] public string Name { get; set; } = string.Empty;
    [JsonPropertyName("source_type")] public string SourceType { get; set; } = "qx_inline";
    [JsonPropertyName("url")] public string? Url { get; set; }
    [JsonPropertyName("format")] public string Format { get; set; } = "quantumult_x";
    [JsonPropertyName("local_srs_path")] public string? LocalSrsPath { get; set; }
    [JsonPropertyName("auto_update_hours")] public int AutoUpdateHours { get; set; }
    [JsonPropertyName("rule_count")] public int RuleCount { get; set; }
    [JsonPropertyName("last_compiled_at")] public string? LastCompiledAt { get; set; }
}

public sealed class RouteRuleConfig
{
    [JsonPropertyName("id")] public string Id { get; set; } = Guid.NewGuid().ToString();
    [JsonPropertyName("order")] public int Order { get; set; }
    [JsonPropertyName("enabled")] public bool Enabled { get; set; } = true;
    [JsonPropertyName("name")] public string Name { get; set; } = string.Empty;
    [JsonPropertyName("comment")] public string? Comment { get; set; }
    [JsonPropertyName("match")] public RouteRuleMatch Match { get; set; } = new();
    [JsonPropertyName("action")] public string Action { get; set; } = "route";
    [JsonPropertyName("target")] public string? Target { get; set; }
}

public sealed class RouteRuleMatch
{
    [JsonPropertyName("domains")] public List<string>? Domains { get; set; }
    [JsonPropertyName("domain_suffixes")] public List<string>? DomainSuffixes { get; set; }
    [JsonPropertyName("domain_keywords")] public List<string>? DomainKeywords { get; set; }
    [JsonPropertyName("domain_regex")] public List<string>? DomainRegex { get; set; }
    [JsonPropertyName("ip_cidrs")] public List<string>? IpCidrs { get; set; }
    [JsonPropertyName("geoip")] public List<string>? GeoIp { get; set; }
    [JsonPropertyName("rule_sets")] public List<string>? RuleSets { get; set; }
    [JsonPropertyName("ports")] public List<ushort>? Ports { get; set; }
    [JsonPropertyName("network")] public string? Network { get; set; }
    [JsonPropertyName("protocol")] public List<string>? Protocol { get; set; }
    [JsonPropertyName("process_names")] public List<string>? ProcessNames { get; set; }
    [JsonPropertyName("package_names")] public List<string>? PackageNames { get; set; }
    [JsonPropertyName("ip_private")] public bool IpPrivate { get; set; }
}

public sealed class ShieldsConfig
{
    [JsonPropertyName("level")] public string Level { get; set; } = VPangNConstants.ShieldsStandard;
    [JsonPropertyName("block_quic_for_ads")] public bool BlockQuicForAds { get; set; } = true;
    [JsonPropertyName("dns_reject_mode")] public string DnsRejectMode { get; set; } = "nxdomain";
    [JsonPropertyName("lists")] public List<ShieldListConfig> Lists { get; set; } = [];
    [JsonPropertyName("allowlist_domains")] public List<string> AllowlistDomains { get; set; } = [];
    [JsonPropertyName("blocklist_domains")] public List<string> BlocklistDomains { get; set; } = [];
    [JsonPropertyName("stats")] public ShieldsStatsConfig Stats { get; set; } = new();
}

public sealed class ShieldListConfig
{
    [JsonPropertyName("id")] public string Id { get; set; } = string.Empty;
    [JsonPropertyName("tag")] public string Tag { get; set; } = string.Empty;
    [JsonPropertyName("name")] public string Name { get; set; } = string.Empty;
    [JsonPropertyName("tier")] public string Tier { get; set; } = "standard";
    [JsonPropertyName("url")] public string? Url { get; set; }
    [JsonPropertyName("format")] public string Format { get; set; } = "adguard";
    [JsonPropertyName("local_srs_path")] public string? LocalSrsPath { get; set; }
    [JsonPropertyName("enabled")] public bool Enabled { get; set; } = true;
    [JsonPropertyName("update_interval_hours")] public int UpdateIntervalHours { get; set; } = 24;
    [JsonPropertyName("rule_count")] public int RuleCount { get; set; }
    [JsonPropertyName("last_updated")] public string? LastUpdated { get; set; }
    [JsonPropertyName("etag")] public string? ETag { get; set; }
}

public sealed class ShieldsStatsConfig
{
    [JsonPropertyName("enabled")] public bool Enabled { get; set; } = true;
    [JsonPropertyName("avg_saved_bytes_per_block")] public long AvgSavedBytesPerBlock { get; set; } = 49152;
    [JsonPropertyName("retention_days")] public int RetentionDays { get; set; } = 30;
}

public sealed class DnsConfig
{
    [JsonPropertyName("servers")] public List<DnsServerConfig> Servers { get; set; } = [];
    [JsonPropertyName("fakeip")] public FakeIpConfig FakeIp { get; set; } = new();
    [JsonPropertyName("independent_cache")] public bool IndependentCache { get; set; } = true;
    [JsonPropertyName("final_server")] public string FinalServer { get; set; } = "dns-remote";
    [JsonPropertyName("prevent_leak")] public bool PreventLeak { get; set; } = true;
}

public sealed class DnsServerConfig
{
    [JsonPropertyName("tag")] public string Tag { get; set; } = string.Empty;
    [JsonPropertyName("type")] public string Type { get; set; } = "https";
    [JsonPropertyName("server")] public string? Server { get; set; }
    [JsonPropertyName("server_port")] public ushort ServerPort { get; set; }
    [JsonPropertyName("path")] public string? Path { get; set; }
    [JsonPropertyName("detour")] public string? Detour { get; set; }
}

public sealed class FakeIpConfig
{
    [JsonPropertyName("enabled")] public bool Enabled { get; set; }
    [JsonPropertyName("inet4_range")] public string? Inet4Range { get; set; }
    [JsonPropertyName("inet6_range")] public string? Inet6Range { get; set; }
}

public sealed class LabsConfig
{
    [JsonPropertyName("https_rewrite")] public HttpsRewriteConfig HttpsRewrite { get; set; } = new();
}

public sealed class HttpsRewriteConfig
{
    [JsonPropertyName("enabled")] public bool Enabled { get; set; }
    [JsonPropertyName("target_domains")] public List<string> TargetDomains { get; set; } = [];
    [JsonPropertyName("ca_cert_path")] public string? CaCertPath { get; set; }
    [JsonPropertyName("rules")] public List<RewriteRule> Rules { get; set; } = [];
}

public sealed class RewriteRule
{
    [JsonPropertyName("id")] public string Id { get; set; } = Guid.NewGuid().ToString();
    [JsonPropertyName("name")] public string Name { get; set; } = string.Empty;
    [JsonPropertyName("match_regex")] public string MatchRegex { get; set; } = string.Empty;
    [JsonPropertyName("action")] public string Action { get; set; } = "reject";
    [JsonPropertyName("replacement")] public string? Replacement { get; set; }
    [JsonPropertyName("enabled")] public bool Enabled { get; set; } = true;
}
