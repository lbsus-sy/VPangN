package io.vpangn.app.data.models

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json

object VPangNConstants {
    const val PRODUCT_NAME = "VPangN"
    const val PRODUCT_SLOGAN = "唯鵬鵬"

    const val MODE_WARP = "warp"
    const val MODE_CUSTOM = "custom"
    const val MODE_CHAIN_WARP = "chain_warp"
    const val MODE_RULE = "rule"

    const val ROUTING_MODE_RULE = "rule"
    const val ROUTING_MODE_GLOBAL = "global"
    const val ROUTING_MODE_DIRECT = "direct"

    const val SEMANTIC_DISCONNECTED = "disconnected"
    const val SEMANTIC_WARP_PROTECTED = "warp_protected"
    const val SEMANTIC_NODE_ACCELERATED = "node_accelerated"

    const val SHIELDS_OFF = "off"
    const val SHIELDS_STANDARD = "standard"
    const val SHIELDS_AGGRESSIVE = "aggressive"

    // Exact 1:1 reserved tags matching core/schema/config.go
    const val TAG_DIRECT = "direct"
    const val TAG_REJECT = "reject"
    const val TAG_WARP_BUILTIN = "warp-builtin"
    const val TAG_WARP_CHAIN = "warp-chain"
    const val TAG_PROXY_SELECT = "proxy-select"
    const val TAG_AUTO_URLTEST = "auto-urltest"
    const val TAG_AI_SERVICES = "ai-services"
    const val TAG_STREAMING = "streaming"
    const val TAG_REGION_FAST = "region-fast"
    const val TAG_AD_BLOCK = "ad-block"
    const val TAG_LAN_DIRECT = "lan-direct"

    val JsonFormat = Json {
        ignoreUnknownKeys = true
        coerceInputValues = true
        encodeDefaults = true
        prettyPrint = true
        isLenient = true
    }

    val CompactJson = Json {
        ignoreUnknownKeys = true
        coerceInputValues = true
        encodeDefaults = true
        isLenient = true
    }
}

@Serializable
data class VPangNConfig(
    @SerialName("schema_version") val schemaVersion: String = "1.0.0",
    val meta: MetaConfig = MetaConfig(),
    val engine: EngineConfig = EngineConfig(),
    val warp: WarpConfig = WarpConfig(),
    val nodes: List<NodeConfig> = emptyList(),
    val subscriptions: List<SubscriptionConfig> = emptyList(),
    val groups: List<PolicyGroupConfig> = emptyList(),
    val routing: RoutingConfig = RoutingConfig(),
    val shields: ShieldsConfig = ShieldsConfig(),
    val dns: DnsConfig = DnsConfig(),
    val labs: LabsConfig = LabsConfig()
)

@Serializable
data class MetaConfig(
    @SerialName("profile_id") val profileId: String = "",
    val name: String = "VPangN Default",
    @SerialName("active_mode") val activeMode: String = VPangNConstants.MODE_WARP,
    @SerialName("routing_mode") val routingMode: String = VPangNConstants.ROUTING_MODE_RULE,
    @SerialName("selected_group") val selectedGroup: String = VPangNConstants.TAG_PROXY_SELECT,
    @SerialName("selected_node_id") val selectedNodeId: String = "",
    @SerialName("disconnect_on_exit") val disconnectOnExit: Boolean = true,
    @SerialName("updated_at") val updatedAt: String = ""
)

@Serializable
data class EngineConfig(
    @SerialName("primary_core") val primaryCore: String = "sing-box",
    @SerialName("xray_bridge") val xrayBridge: XrayBridgeConfig = XrayBridgeConfig(),
    @SerialName("log_level") val logLevel: String = "info",
    @SerialName("mixed_inbound") val mixedInbound: MixedInboundConfig = MixedInboundConfig(),
    val tun: TunConfig = TunConfig(),
    @SerialName("clash_api") val clashApi: ClashApiConfig = ClashApiConfig(),
    @SerialName("control_api") val controlApi: ControlApiConfig = ControlApiConfig()
)

@Serializable
data class XrayBridgeConfig(
    val enabled: Boolean = false,
    @SerialName("binary_path") val binaryPath: String = "",
    @SerialName("local_socks_port") val localSocksPort: Int = 20810,
    @SerialName("routed_transports") val routedTransports: List<String> = emptyList()
)

@Serializable
data class MixedInboundConfig(
    val enabled: Boolean = true,
    val listen: String = "127.0.0.1",
    val port: Int = 20808,
    @SerialName("set_system_proxy") val setSystemProxy: Boolean = false
)

@Serializable
data class TunConfig(
    val enabled: Boolean = false,
    @SerialName("interface_name") val interfaceName: String = "vpangn-tun",
    val mtu: Int = 1280,
    @SerialName("inet4_address") val inet4Address: String = "172.19.0.1/30",
    @SerialName("inet6_address") val inet6Address: String = "fdfe:dcba:9876::1/126",
    val stack: String = "gvisor",
    @SerialName("auto_route") val autoRoute: Boolean = true,
    @SerialName("strict_route") val strictRoute: Boolean = true,
    val sniff: Boolean = true
)

@Serializable
data class ClashApiConfig(
    @SerialName("external_controller") val externalController: String = "",
    val secret: String = ""
)

@Serializable
data class ControlApiConfig(
    val listen: String = "127.0.0.1:29091",
    @SerialName("auth_token") val authToken: String = "",
    @SerialName("ipc_pipe") val ipcPipe: String = ""
)

@Serializable
data class WarpConfig(
    val enabled: Boolean = true,
    @SerialName("auto_register") val autoRegister: Boolean = true,
    @SerialName("account_ref") val accountRef: String = "",
    val endpoint: WarpEndpointConfig = WarpEndpointConfig(),
    val mtu: Int = 1280,
    val ipv6: Boolean = false,
    @SerialName("chain_detour") val chainDetour: WarpChainConfig = WarpChainConfig(),
    val failover: WarpFailoverConfig = WarpFailoverConfig()
)

@Serializable
data class WarpEndpointConfig(
    val address: String = "engage.cloudflareclient.com",
    val port: Int = 2408,
    @SerialName("auto_scan") val autoScan: Boolean = true,
    @SerialName("scan_interval_hours") val scanIntervalHours: Int = 24,
    @SerialName("preferred_cidrs") val preferredCidrs: List<String> = emptyList(),
    @SerialName("last_latency_ms") val lastLatencyMs: Int = 0
)

@Serializable
data class WarpChainConfig(
    val enabled: Boolean = false,
    @SerialName("upstream_tag") val upstreamTag: String = VPangNConstants.TAG_AUTO_URLTEST
)

@Serializable
data class WarpFailoverConfig(
    val enabled: Boolean = true,
    @SerialName("health_check_url") val healthCheckUrl: String = "https://www.gstatic.com/generate_204",
    @SerialName("interval_sec") val intervalSec: Int = 180,
    @SerialName("tolerance_ms") val toleranceMs: Int = 80
)

@Serializable
data class NodeRegion(
    @SerialName("country_code") val countryCode: String = "",
    @SerialName("flag_emoji") val flagEmoji: String = "🌐",
    @SerialName("auto_detected") val autoDetected: Boolean = false
)

@Serializable
data class NodeConfig(
    val id: String = "",
    val tag: String = "",
    val type: String = "vless",
    val server: String = "",
    val port: Int = 443,
    val enabled: Boolean = true,
    @SerialName("subscription_id") val subscriptionId: String = "",
    val detour: String = "",
    @SerialName("engine_hint") val engineHint: String = "auto",
    val region: NodeRegion = NodeRegion(),
    @SerialName("last_latency_ms") val lastLatencyMs: Int = 0,
    @SerialName("last_real_delay_ms") val lastRealDelayMs: Int = 0,
    @SerialName("last_speed_mbps") val lastSpeedMBps: Double = 0.0,
    val auth: NodeAuthConfig = NodeAuthConfig(),
    val transport: NodeTransportConfig = NodeTransportConfig(),
    val tls: NodeTlsConfig = NodeTlsConfig(),
    val multiplex: NodeMultiplexConfig = NodeMultiplexConfig()
) {
    val displayFlag: String
        get() = region.flagEmoji.ifBlank { "🌐" }
}

@Serializable
data class NodeAuthConfig(
    val uuid: String = "",
    val username: String = "",
    val password: String = "",
    val method: String = "",
    val flow: String = "",
    @SerialName("alter_id") val alterId: Int = 0,
    val security: String = "",
    @SerialName("packet_encoding") val packetEncoding: String = "",
    @SerialName("obfs_type") val obfsType: String = "",
    @SerialName("obfs_password") val obfsPassword: String = "",
    @SerialName("congestion_control") val congestionControl: String = "",
    @SerialName("up_mbps") val upMbps: Int = 0,
    @SerialName("down_mbps") val downMbps: Int = 0,
    @SerialName("wg_private_key") val wgPrivateKey: String = "",
    @SerialName("wg_public_key") val wgPublicKey: String = "",
    @SerialName("wg_preshared_key") val wgPresharedKey: String = "",
    @SerialName("wg_reserved") val wgReserved: List<Int> = emptyList(),
    @SerialName("wg_local_addresses") val wgLocalAddresses: List<String> = emptyList(),
    @SerialName("wg_mtu") val wgMtu: Int = 0
)

@Serializable
data class NodeTransportConfig(
    val type: String = "tcp",
    val path: String = "",
    val host: String = "",
    val headers: Map<String, String> = emptyMap(),
    @SerialName("service_name") val serviceName: String = "",
    val mode: String = "",
    @SerialName("max_early_data") val maxEarlyData: Int = 0,
    @SerialName("early_data_header") val earlyDataHeader: String = ""
)

@Serializable
data class NodeTlsConfig(
    val enabled: Boolean = false,
    @SerialName("server_name") val serverName: String = "",
    val insecure: Boolean = false,
    val alpn: List<String> = emptyList(),
    @SerialName("utls_fingerprint") val utlsFingerprint: String = "",
    val reality: RealityConfig = RealityConfig()
)

@Serializable
data class RealityConfig(
    val enabled: Boolean = false,
    @SerialName("public_key") val publicKey: String = "",
    @SerialName("short_id") val shortId: String = "",
    @SerialName("spider_x") val spiderX: String = ""
)

@Serializable
data class NodeMultiplexConfig(
    val enabled: Boolean = false,
    val protocol: String = "",
    @SerialName("max_connections") val maxConnections: Int = 0,
    val padding: Boolean = false
)

@Serializable
data class SubscriptionTrafficInfo(
    @SerialName("upload_bytes") val uploadBytes: Long = 0,
    @SerialName("download_bytes") val downloadBytes: Long = 0,
    @SerialName("total_bytes") val totalBytes: Long = 0,
    @SerialName("expire_unix") val expireUnix: Long = 0
)

@Serializable
data class SubscriptionConfig(
    val id: String = "",
    val name: String = "",
    val url: String = "",
    @SerialName("user_agent") val userAgent: String = "",
    @SerialName("auto_group_tag") val autoGroupTag: String = "",
    @SerialName("auto_update") val autoUpdate: Boolean = false,
    @SerialName("update_interval_hours") val updateIntervalHours: Int = 24,
    @SerialName("last_updated") val lastUpdated: String = "",
    @SerialName("node_count") val nodeCount: Int = 0,
    @SerialName("traffic_info") val trafficInfo: SubscriptionTrafficInfo? = null
) {
    val resolvedAutoGroupTag: String
        get() = autoGroupTag.ifBlank { "sub-auto-${id.take(12)}" }
}

@Serializable
data class PolicyGroupConfig(
    val id: String = "",
    val tag: String = "",
    val name: String = "",
    val icon: String = "",
    val type: String = "selector",
    val members: List<String> = emptyList(),
    val selected: String = "",
    @SerialName("urltest_url") val urlTestUrl: String = "",
    @SerialName("interval_sec") val intervalSec: Int = 0,
    @SerialName("tolerance_ms") val toleranceMs: Int = 0,
    @SerialName("builtin_preset") val builtinPreset: String = ""
)

@Serializable
data class RoutingConfig(
    @SerialName("final_outbound") val finalOutbound: String = VPangNConstants.TAG_PROXY_SELECT,
    @SerialName("auto_detect_interface") val autoDetectInterface: Boolean = true,
    @SerialName("default_domain_resolver") val defaultDomainResolver: String = "dns-local",
    @SerialName("rule_sets") val ruleSets: List<RuleSetConfig> = emptyList(),
    val rules: List<RouteRuleConfig> = emptyList()
)

@Serializable
data class RuleSetConfig(
    val tag: String = "",
    val name: String = "",
    @SerialName("source_type") val sourceType: String = "qx_inline",
    val url: String = "",
    val format: String = "quantumult_x",
    @SerialName("local_srs_path") val localSrsPath: String = "",
    @SerialName("auto_update_hours") val autoUpdateHours: Int = 0,
    @SerialName("rule_count") val ruleCount: Int = 0,
    @SerialName("last_compiled_at") val lastCompiledAt: String = ""
)

@Serializable
data class RouteRuleConfig(
    val id: String = "",
    val order: Int = 0,
    val enabled: Boolean = true,
    val name: String = "",
    val comment: String = "",
    val match: RouteRuleMatch = RouteRuleMatch(),
    val action: String = "route",
    val target: String = VPangNConstants.TAG_PROXY_SELECT
)

@Serializable
data class RouteRuleMatch(
    val domains: List<String> = emptyList(),
    @SerialName("domain_suffixes") val domainSuffixes: List<String> = emptyList(),
    @SerialName("domain_keywords") val domainKeywords: List<String> = emptyList(),
    @SerialName("domain_regex") val domainRegex: List<String> = emptyList(),
    @SerialName("ip_cidrs") val ipCidrs: List<String> = emptyList(),
    val geoip: List<String> = emptyList(),
    @SerialName("rule_sets") val ruleSets: List<String> = emptyList(),
    val ports: List<Int> = emptyList(),
    val network: String = "",
    val protocol: List<String> = emptyList(),
    @SerialName("process_names") val processNames: List<String> = emptyList(),
    @SerialName("package_names") val packageNames: List<String> = emptyList(),
    @SerialName("ip_private") val ipPrivate: Boolean = false
)

@Serializable
data class ShieldsConfig(
    val level: String = VPangNConstants.SHIELDS_STANDARD,
    @SerialName("block_quic_for_ads") val blockQuicForAds: Boolean = true,
    @SerialName("dns_reject_mode") val dnsRejectMode: String = "nxdomain",
    val lists: List<ShieldListConfig> = emptyList(),
    @SerialName("allowlist_domains") val allowlistDomains: List<String> = emptyList(),
    @SerialName("blocklist_domains") val blocklistDomains: List<String> = emptyList(),
    val stats: ShieldsStatsConfig = ShieldsStatsConfig()
)

@Serializable
data class ShieldListConfig(
    val id: String = "",
    val tag: String = "",
    val name: String = "",
    val tier: String = VPangNConstants.SHIELDS_STANDARD,
    val url: String = "",
    val format: String = "adguard",
    @SerialName("local_srs_path") val localSrsPath: String = "",
    val enabled: Boolean = true,
    @SerialName("update_interval_hours") val updateIntervalHours: Int = 24,
    @SerialName("rule_count") val ruleCount: Int = 0,
    @SerialName("last_updated") val lastUpdated: String = "",
    val etag: String = ""
)

@Serializable
data class ShieldsStatsConfig(
    val enabled: Boolean = true,
    @SerialName("avg_saved_bytes_per_block") val avgSavedBytesPerBlock: Long = 49152,
    @SerialName("retention_days") val retentionDays: Int = 30
)

@Serializable
data class DnsConfig(
    val servers: List<DnsServerConfig> = emptyList(),
    val fakeip: FakeIpConfig = FakeIpConfig(),
    @SerialName("independent_cache") val independentCache: Boolean = true,
    @SerialName("final_server") val finalServer: String = "dns-remote",
    @SerialName("prevent_leak") val preventLeak: Boolean = true
)

@Serializable
data class DnsServerConfig(
    val tag: String = "",
    val type: String = "https",
    val server: String = "",
    @SerialName("server_port") val serverPort: Int = 0,
    val path: String = "",
    val detour: String = ""
)

@Serializable
data class FakeIpConfig(
    val enabled: Boolean = false,
    @SerialName("inet4_range") val inet4Range: String = "198.18.0.0/15",
    @SerialName("inet6_range") val inet6Range: String = "fc00::/18"
)

@Serializable
data class LabsConfig(
    @SerialName("https_rewrite") val httpsRewrite: HttpsRewriteConfig = HttpsRewriteConfig()
)

@Serializable
data class HttpsRewriteConfig(
    val enabled: Boolean = false,
    @SerialName("target_domains") val targetDomains: List<String> = emptyList(),
    @SerialName("ca_cert_path") val caCertPath: String = "",
    val rules: List<RewriteRule> = emptyList()
)

@Serializable
data class RewriteRule(
    val id: String = "",
    val name: String = "",
    @SerialName("match_regex") val matchRegex: String = "",
    val action: String = "reject",
    val replacement: String = "",
    val enabled: Boolean = true
)

// --- Live API & Telemetry DTOs ---

@Serializable
data class HealthResponse(
    val status: String = "",
    val product: String = VPangNConstants.PRODUCT_NAME,
    val slogan: String = VPangNConstants.PRODUCT_SLOGAN,
    val version: String = ""
)

@Serializable
data class StatusEnvelope(
    val engine: EngineStatus = EngineStatus(),
    val traffic: TrafficStats = TrafficStats(),
    val shields: ShieldsStatsSnapshot = ShieldsStatsSnapshot()
)

@Serializable
data class EngineStatus(
    val running: Boolean = false,
    @SerialName("core_name") val coreName: String = "sing-box",
    @SerialName("core_version") val coreVersion: String = "",
    @SerialName("uptime_sec") val uptimeSec: Long = 0,
    @SerialName("start_count") val startCount: Long = 0,
    @SerialName("active_mode") val activeMode: String = VPangNConstants.MODE_WARP,
    @SerialName("routing_mode") val routingMode: String = VPangNConstants.ROUTING_MODE_RULE,
    @SerialName("semantic_state") val semanticState: String = VPangNConstants.SEMANTIC_DISCONNECTED,
    @SerialName("active_group") val activeGroup: String = VPangNConstants.TAG_PROXY_SELECT,
    @SerialName("selected_outbound") val selectedOutbound: String = VPangNConstants.TAG_WARP_BUILTIN,
    @SerialName("resolved_outbound") val resolvedOutbound: String = "",
    @SerialName("group_selections") val groupSelections: Map<String, String> = emptyMap(),
    @SerialName("tun_enabled") val tunEnabled: Boolean = false,
    @SerialName("shields_level") val shieldsLevel: String = VPangNConstants.SHIELDS_STANDARD
)

@Serializable
data class TrafficStats(
    @SerialName("upload_bytes_total") val uploadBytesTotal: Long = 0,
    @SerialName("download_bytes_total") val downloadBytesTotal: Long = 0,
    @SerialName("upload_bytes_per_sec") val uploadBytesPerSec: Long = 0,
    @SerialName("download_bytes_per_sec") val downloadBytesPerSec: Long = 0,
    @SerialName("active_connections") val activeConnections: Long = 0,
    @SerialName("uptime_sec") val uptimeSec: Long = 0,
    val timestamp: String = ""
)

@Serializable
data class BlockedEvent(
    val timestamp: String = "",
    val domain: String = "",
    val network: String = "tcp",
    val protocol: String = "",
    @SerialName("rule_set_tag") val ruleSetTag: String = "",
    @SerialName("estimated_saved_bytes") val estimatedSavedBytes: Long = 0
)

@Serializable
data class DomainCount(
    val domain: String = "",
    val count: Long = 0
)

@Serializable
data class ShieldsStatsSnapshot(
    val date: String = "",
    @SerialName("today_blocked_count") val todayBlockedCount: Long = 0,
    @SerialName("today_saved_bytes") val todaySavedBytes: Long = 0,
    @SerialName("total_blocked_count") val totalBlockedCount: Long = 0,
    @SerialName("total_saved_bytes") val totalSavedBytes: Long = 0,
    @SerialName("top_domains") val topDomains: List<DomainCount> = emptyList(),
    @SerialName("recent_events") val recentEvents: List<BlockedEvent> = emptyList()
)

@Serializable
data class ShieldsPulseEvent(
    val event: BlockedEvent = BlockedEvent(),
    val stats: ShieldsStatsSnapshot = ShieldsStatsSnapshot()
)

@Serializable
data class ValidationErrorItem(
    val path: String = "",
    val code: String = "",
    val message: String = "",
    val severity: String = "error"
)

@Serializable
data class ValidationResult(
    val valid: Boolean = true,
    val errors: List<ValidationErrorItem> = emptyList(),
    val warnings: List<ValidationErrorItem> = emptyList()
)

@Serializable
data class SelectOutboundResponse(
    val switched: Boolean = false,
    val group: String = "",
    val outbound: String = "",
    @SerialName("switch_microsec") val switchMicrosec: Long = 0,
    val status: EngineStatus = EngineStatus()
)

@Serializable
data class ImportUriResponse(
    val count: Int = 0,
    val nodes: List<NodeConfig> = emptyList(),
    val warnings: List<String> = emptyList()
)

@Serializable
data class ConvertQxResponse(
    @SerialName("rule_set") val ruleSet: RuleSetConfig = RuleSetConfig(),
    val parsed: ParsedQxSummary = ParsedQxSummary()
)

@Serializable
data class ParsedQxSummary(
    @SerialName("total_count") val totalCount: Int = 0,
    @SerialName("skipped_lines") val skippedLines: Int = 0
)

@Serializable
data class PingNodesResponse(
    val mode: String = "tcping",
    val results: List<NodePingResult> = emptyList()
)

@Serializable
data class NodePingResult(
    val tag: String = "",
    val mode: String = "",
    @SerialName("latency_ms") val latencyMs: Int = 0,
    @SerialName("tcping_ms") val tcpingMs: Int = 0,
    @SerialName("real_delay_ms") val realDelayMs: Int = 0,
    val reachable: Boolean = false,
    val error: String = ""
)

@Serializable
data class NodeSpeedResult(
    @SerialName("node_id") val nodeId: String = "",
    val tag: String = "",
    @SerialName("speed_mbps") val speedMBps: Double = 0.0,
    @SerialName("bytes_read") val bytesRead: Long = 0,
    @SerialName("duration_ms") val durationMs: Long = 0,
    @SerialName("latency_ms") val latencyMs: Int = 0,
    val reachable: Boolean = false,
    val error: String = ""
)

@Serializable
data class SpeedTestNodesResponse(
    val results: List<NodeSpeedResult> = emptyList()
)

@Serializable
data class ImportSubscriptionResponse(
    val subscription: SubscriptionConfig? = null,
    val title: String = "",
    val nodes: List<NodeConfig> = emptyList(),
    @SerialName("traffic_info") val trafficInfo: SubscriptionTrafficInfo? = null,
    val warnings: List<String> = emptyList()
)

@Serializable
data class UpdateSubscriptionResponse(
    val subscription: SubscriptionConfig? = null,
    @SerialName("nodes_count") val nodesCount: Int = 0,
    val warnings: List<String> = emptyList()
)

@Serializable
data class DeleteSubscriptionResponse(
    val deleted: Boolean = false,
    @SerialName("removed_nodes") val removedNodes: Int = 0
)

@Serializable
data class UpdateAllSubscriptionsResponse(
    val updated: Int = 0
)

@Serializable
data class NodeCountActionResponse(
    val removed: Int = 0,
    val remaining: Int = 0,
    val count: Int = 0,
    val sorted: Boolean = false
)

@Serializable
data class ExportNodeUriResponse(
    @SerialName("node_id") val nodeId: String = "",
    val tag: String = "",
    val uri: String = "",
    @SerialName("qr_png_b64") val qrPngBase64: String = ""
)

@Serializable
data class RoutingModeResponse(
    @SerialName("routing_mode") val routingMode: String = VPangNConstants.ROUTING_MODE_RULE,
    val status: EngineStatus = EngineStatus()
)

@Serializable
data class ExitIPCheckResult(
    @SerialName("via_proxy") val viaProxy: Boolean = false,
    @SerialName("exit_ip") val exitIP: String = "",
    @SerialName("country_code") val countryCode: String = "",
    val colo: String = "",
    @SerialName("warp_status") val warpStatus: String = "",
    @SerialName("latency_ms") val latencyMs: Int = 0,
    @SerialName("active_outbound") val activeOutbound: String = "",
    @SerialName("resolved_outbound") val resolvedOutbound: String = "",
    val error: String = ""
)

@Serializable
data class ActiveDelayResult(
    val running: Boolean = false,
    @SerialName("active_outbound") val activeOutbound: String = "",
    @SerialName("resolved_outbound") val resolvedOutbound: String = "",
    @SerialName("real_delay_ms") val realDelayMs: Int = -1,
    val reachable: Boolean = false,
    @SerialName("tested_at") val testedAt: String = "",
    val error: String = ""
)

@Serializable
data class ShieldsListUpdateResult(
    val tag: String = "",
    val name: String = "",
    val updated: Boolean = false,
    @SerialName("rule_count") val ruleCount: Int = 0,
    val error: String = ""
)

@Serializable
data class ShieldsUpdateSummary(
    @SerialName("updated_count") val updatedCount: Int = 0,
    @SerialName("total_rules") val totalRules: Int = 0,
    val lists: List<ShieldsListUpdateResult> = emptyList()
)

@Serializable
data class LogEntryDto(
    val id: Long = 0,
    val timestamp: String = "",
    val level: String = "info",
    val source: String = "core",
    val message: String = ""
)

@Serializable
data class LogsResponse(
    val entries: List<LogEntryDto> = emptyList()
)

@Serializable
data class ActiveConnectionInfoDto(
    val id: String = "",
    val network: String = "",
    val protocol: String = "",
    val destination: String = "",
    val outbound: String = "",
    val rule: String = "",
    @SerialName("upload_bytes") val uploadBytes: Long = 0,
    @SerialName("download_bytes") val downloadBytes: Long = 0,
    @SerialName("started_at") val startedAt: String = ""
)

@Serializable
data class ConnectionsResponse(
    val connections: List<ActiveConnectionInfoDto> = emptyList()
)

@Serializable
data class WarpRegisterResponse(
    @SerialName("newly_registered") val newlyRegistered: Boolean = false,
    @SerialName("account_id") val accountId: String = "",
    val ipv4: String = "",
    val reserved: List<Int> = emptyList(),
    @SerialName("endpoint_host") val endpointHost: String = "",
    @SerialName("endpoint_port") val endpointPort: Int = 2408
)

@Serializable
data class WarpScanResponse(
    val best: WarpScanResult? = null,
    val results: List<WarpScanResult> = emptyList()
)

@Serializable
data class WarpScanResult(
    val ip: String = "",
    val port: Int = 2408,
    @SerialName("latency_ms") val latencyMs: Int = 0,
    val reachable: Boolean = false
)

@Serializable
data class RuleMatchResult(
    val matched: Boolean = false,
    val layer: String = "",
    @SerialName("rule_name") val ruleName: String = "",
    val action: String = "",
    @SerialName("target_outbound") val targetOutbound: String = "",
    @SerialName("resolved_outbound") val resolvedOutbound: String = "",
    val explanation: String = ""
)

@Serializable
data class NetworkRecoveryEvent(
    val timestamp: String = "",
    val reason: String = "",
    @SerialName("reset_succeeded") val resetSucceeded: Boolean = false,
    val error: String = ""
)

@Serializable
data class ClearCacheResponse(
    val cleared: Boolean = false,
    @SerialName("was_running") val wasRunning: Boolean = false,
    @SerialName("freed_bytes") val freedBytes: Long = 0,
    @SerialName("removed_files") val removedFiles: Int = 0,
    val status: EngineStatus = EngineStatus()
)

@Serializable
data class UpdateInfo(
    @SerialName("current_version") val currentVersion: String = "",
    @SerialName("latest_version") val latestVersion: String = "",
    @SerialName("has_update") val hasUpdate: Boolean = false,
    val platform: String = "android",
    @SerialName("release_name") val releaseName: String = "",
    @SerialName("release_url") val releaseUrl: String = "",
    @SerialName("release_notes") val releaseNotes: String = "",
    @SerialName("published_at") val publishedAt: String = "",
    @SerialName("asset_name") val assetName: String = "",
    @SerialName("asset_url") val assetUrl: String = "",
    @SerialName("asset_size_bytes") val assetSizeBytes: Long = 0,
    @SerialName("asset_sha256") val assetSha256: String = "",
    @SerialName("checked_at") val checkedAt: String = ""
)
