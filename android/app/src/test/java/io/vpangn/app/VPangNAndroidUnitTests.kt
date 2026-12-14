package io.vpangn.app

import io.vpangn.app.data.BidirectionalConfigStore
import io.vpangn.app.data.ConfigOrigin
import io.vpangn.app.data.CoreBridgeInterface
import io.vpangn.app.data.Formatters
import io.vpangn.app.data.PerAppMode
import io.vpangn.app.data.PerAppPolicy
import io.vpangn.app.data.models.ActiveConnectionInfoDto
import io.vpangn.app.data.models.ActiveDelayResult
import io.vpangn.app.data.models.BlockedEvent
import io.vpangn.app.data.models.ClearCacheResponse
import io.vpangn.app.data.models.ConvertQxResponse
import io.vpangn.app.data.models.DeleteSubscriptionResponse
import io.vpangn.app.data.models.EngineStatus
import io.vpangn.app.data.models.ExitIPCheckResult
import io.vpangn.app.data.models.ExportNodeUriResponse
import io.vpangn.app.data.models.HealthResponse
import io.vpangn.app.data.models.ImportSubscriptionResponse
import io.vpangn.app.data.models.ImportUriResponse
import io.vpangn.app.data.models.LogEntryDto
import io.vpangn.app.data.models.NetworkRecoveryEvent
import io.vpangn.app.data.models.NodeConfig
import io.vpangn.app.data.models.NodeCountActionResponse
import io.vpangn.app.data.models.NodePingResult
import io.vpangn.app.data.models.NodeRegion
import io.vpangn.app.data.models.NodeSpeedResult
import io.vpangn.app.data.models.ParsedQxSummary
import io.vpangn.app.data.models.PingNodesResponse
import io.vpangn.app.data.models.PolicyGroupConfig
import io.vpangn.app.data.models.RouteRuleConfig
import io.vpangn.app.data.models.RoutingConfig
import io.vpangn.app.data.models.RoutingModeResponse
import io.vpangn.app.data.models.RuleMatchResult
import io.vpangn.app.data.models.RuleSetConfig
import io.vpangn.app.data.models.SelectOutboundResponse
import io.vpangn.app.data.models.ShieldsStatsSnapshot
import io.vpangn.app.data.models.ShieldsUpdateSummary
import io.vpangn.app.data.models.SpeedTestNodesResponse
import io.vpangn.app.data.models.StatusEnvelope
import io.vpangn.app.data.models.SubscriptionConfig
import io.vpangn.app.data.models.TrafficStats
import io.vpangn.app.data.models.UpdateAllSubscriptionsResponse
import io.vpangn.app.data.models.UpdateInfo
import io.vpangn.app.data.models.UpdateSubscriptionResponse
import io.vpangn.app.data.models.VPangNConfig
import io.vpangn.app.data.models.VPangNConstants
import io.vpangn.app.data.models.ValidationResult
import io.vpangn.app.data.models.WarpRegisterResponse
import io.vpangn.app.data.models.WarpScanResponse
import io.vpangn.app.viewmodel.VPangNViewModel
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test

private class FakeCoreBridge : CoreBridgeInterface {
    var config: VPangNConfig = VPangNConfig(
        groups = listOf(
            PolicyGroupConfig(
                id = "g-proxy",
                tag = VPangNConstants.TAG_PROXY_SELECT,
                name = "主要出口",
                members = listOf(VPangNConstants.TAG_WARP_BUILTIN, "香港-01"),
                selected = VPangNConstants.TAG_WARP_BUILTIN
            ),
            PolicyGroupConfig(
                id = "g-ai",
                tag = VPangNConstants.TAG_AI_SERVICES,
                name = "AI 服務",
                members = listOf(VPangNConstants.TAG_WARP_BUILTIN, "香港-01"),
                selected = VPangNConstants.TAG_WARP_BUILTIN
            )
        ),
        routing = RoutingConfig(
            rules = listOf(
                RouteRuleConfig(id = "r1", name = "AI 分流", order = 10, target = VPangNConstants.TAG_AI_SERVICES),
                RouteRuleConfig(id = "r2", name = "串流媒體", order = 20, target = VPangNConstants.TAG_STREAMING),
                RouteRuleConfig(id = "r3", name = "區網直連", order = 30, target = VPangNConstants.TAG_DIRECT)
            )
        )
    )
    var status: EngineStatus = EngineStatus(running = false)
    var selectCalls: Int = 0

    override suspend fun version(): String = "VPangN（唯鵬鵬）· 0.4.0-phase4"
    override suspend fun getHealth(): HealthResponse = HealthResponse("ok", "VPangN", "唯鵬鵬", "0.4.0-phase4")
    override suspend fun getStatus(): StatusEnvelope = StatusEnvelope(engine = status)
    override suspend fun getConfig(): VPangNConfig = config
    override suspend fun saveConfig(config: VPangNConfig, reload: Boolean): VPangNConfig {
        this.config = config
        return config
    }
    override suspend fun validateConfig(rawJson: String): ValidationResult = ValidationResult(valid = true)
    override suspend fun connect(): EngineStatus {
        status = status.copy(running = true, semanticState = VPangNConstants.SEMANTIC_WARP_PROTECTED)
        return status
    }
    override suspend fun disconnect(): EngineStatus {
        status = status.copy(running = false, semanticState = VPangNConstants.SEMANTIC_DISCONNECTED)
        return status
    }
    override suspend fun selectOutbound(groupTag: String, outboundTag: String): SelectOutboundResponse {
        selectCalls++
        status = status.copy(
            running = true,
            selectedOutbound = outboundTag,
            semanticState = VPangNConstants.SEMANTIC_NODE_ACCELERATED,
            groupSelections = status.groupSelections + (groupTag to outboundTag)
        )
        return SelectOutboundResponse(true, groupTag, outboundTag, 1120L, status)
    }
    override suspend fun importUri(text: String, addToConfig: Boolean): ImportUriResponse {
        val node = NodeConfig(
            id = "n1",
            tag = "香港-01",
            type = "vless",
            server = "hk.example.com",
            port = 443,
            region = NodeRegion(countryCode = "HK", flagEmoji = "🇭🇰", autoDetected = true)
        )
        if (addToConfig) config = config.copy(nodes = config.nodes + node)
        return ImportUriResponse(count = 1, nodes = listOf(node))
    }
    override suspend fun importSubscription(url: String, name: String, addToConfig: Boolean): ImportSubscriptionResponse {
        val sub = SubscriptionConfig(id = "sub-1", name = name.ifBlank { "極速機場" }, url = url, autoGroupTag = "sub-auto-sub-1", nodeCount = 1)
        val node = NodeConfig(id = "n-sub-1", tag = "🇯🇵 東京 01", type = "vless", server = "jp.example.com", port = 443, subscriptionId = "sub-1")
        if (addToConfig) {
            config = config.copy(subscriptions = listOf(sub), nodes = config.nodes + node)
        }
        return ImportSubscriptionResponse(subscription = sub, title = sub.name, nodes = listOf(node))
    }
    override suspend fun updateSubscription(subscriptionId: String): UpdateSubscriptionResponse =
        UpdateSubscriptionResponse(subscription = config.subscriptions.firstOrNull { it.id == subscriptionId }, nodesCount = 1)
    override suspend fun updateAllSubscriptions(): UpdateAllSubscriptionsResponse = UpdateAllSubscriptionsResponse(updated = config.subscriptions.size)
    override suspend fun deleteSubscription(subscriptionId: String): DeleteSubscriptionResponse {
        config = config.copy(
            subscriptions = config.subscriptions.filterNot { it.id == subscriptionId },
            nodes = config.nodes.filterNot { it.subscriptionId == subscriptionId }
        )
        return DeleteSubscriptionResponse(deleted = true, removedNodes = 1)
    }
    override suspend fun convertQuantumultX(tag: String, name: String, content: String): ConvertQxResponse {
        val rs = RuleSetConfig(tag = tag, name = name, localSrsPath = "$tag.srs", ruleCount = 2)
        config = config.copy(routing = config.routing.copy(ruleSets = config.routing.ruleSets + rs))
        return ConvertQxResponse(ruleSet = rs, parsed = ParsedQxSummary(totalCount = 2))
    }
    override suspend fun pingNodes(tags: List<String>, timeoutMs: Int): PingNodesResponse = PingNodesResponse()
    override suspend fun testNodes(
        tags: List<String>,
        subscriptionId: String,
        mode: String,
        testUrl: String,
        timeoutMs: Int
    ): PingNodesResponse {
        config = config.copy(nodes = config.nodes.map { it.copy(lastLatencyMs = 42, lastRealDelayMs = 95) })
        return PingNodesResponse(mode = mode, results = config.nodes.map { NodePingResult(tag = it.tag, mode = mode, latencyMs = 95, tcpingMs = 42, realDelayMs = 95, reachable = true) })
    }
    override suspend fun speedTestNodes(
        tags: List<String>,
        subscriptionId: String,
        testUrl: String,
        timeoutMs: Int
    ): SpeedTestNodesResponse {
        config = config.copy(nodes = config.nodes.map { it.copy(lastSpeedMBps = 18.5) })
        return SpeedTestNodesResponse(results = config.nodes.map { NodeSpeedResult(nodeId = it.id, tag = it.tag, speedMBps = 18.5, bytesRead = 8388608, durationMs = 450, latencyMs = 80, reachable = true) })
    }
    override suspend fun sortNodes(by: String, subscriptionId: String): NodeCountActionResponse = NodeCountActionResponse(count = config.nodes.size, sorted = true)
    override suspend fun deduplicateNodes(): NodeCountActionResponse = NodeCountActionResponse(removed = 0, remaining = config.nodes.size)
    override suspend fun pruneDeadNodes(subscriptionId: String): NodeCountActionResponse = NodeCountActionResponse(removed = 0, remaining = config.nodes.size)
    override suspend fun exportNodeUri(idOrTag: String): ExportNodeUriResponse =
        ExportNodeUriResponse(nodeId = idOrTag, tag = "香港-01", uri = "vless://uuid@hk.example.com:443#HK", qrPngBase64 = "iVBORw0KGgo=")
    override suspend fun registerWarp(): WarpRegisterResponse =
        WarpRegisterResponse(true, "warp-1", "172.16.0.2", listOf(163, 192, 12), "162.159.192.1", 2408)
    override suspend fun scanWarpEndpoints(maxCandidates: Int, applyBest: Boolean): WarpScanResponse = WarpScanResponse()
    override suspend fun setShieldsLevel(level: String, blockQuic: Boolean): EngineStatus {
        config = config.copy(shields = config.shields.copy(level = level, blockQuicForAds = blockQuic))
        status = status.copy(shieldsLevel = level)
        return status
    }
    override suspend fun updateShieldsLists(): ShieldsUpdateSummary =
        ShieldsUpdateSummary(updatedCount = 2, totalRules = 104200)
    override suspend fun setRoutingMode(routingMode: String): RoutingModeResponse {
        config = config.copy(meta = config.meta.copy(routingMode = routingMode))
        status = status.copy(routingMode = routingMode)
        return RoutingModeResponse(routingMode = routingMode, status = status)
    }
    override suspend fun checkExitIP(): ExitIPCheckResult =
        ExitIPCheckResult(viaProxy = true, exitIP = "104.28.1.1", countryCode = "HK", colo = "HKG", warpStatus = "on", latencyMs = 68)
    override suspend fun checkActiveDelay(): ActiveDelayResult =
        ActiveDelayResult(running = true, activeOutbound = status.selectedOutbound, resolvedOutbound = "🇸🇬 SG-Railway", realDelayMs = 112, reachable = true, testedAt = "2026-12-14T10:00:00Z")
    override suspend fun getLogs(limit: Int): List<LogEntryDto> =
        listOf(LogEntryDto(id = 1, timestamp = "18:00:00", level = "info", source = "core", message = "sing-box ready"))
    override suspend fun clearLogs() {}
    override suspend fun getConnections(): List<ActiveConnectionInfoDto> =
        listOf(ActiveConnectionInfoDto(id = "c-1", network = "tcp", protocol = "tls", destination = "1.1.1.1:443", outbound = "warp-builtin"))
    override suspend fun testRuleMatch(input: String): RuleMatchResult =
        RuleMatchResult(true, "routing", "AI 分流", "route", VPangNConstants.TAG_AI_SERVICES, "香港-01", "Matched openai.com")
    override suspend fun setTun(enabled: Boolean, strictRoute: Boolean, preventDnsLeak: Boolean): EngineStatus = status
    override suspend fun resetNetwork(): NetworkRecoveryEvent = NetworkRecoveryEvent(reason = "manual", resetSucceeded = true)
    override suspend fun clearCache(): ClearCacheResponse {
        val wasRunning = status.running
        status = status.copy(running = false, semanticState = VPangNConstants.SEMANTIC_DISCONNECTED)
        return ClearCacheResponse(cleared = true, wasRunning = wasRunning, freedBytes = 8192, removedFiles = 3, status = status)
    }
    override suspend fun checkUpdate(currentVersion: String): UpdateInfo =
        UpdateInfo(
            currentVersion = currentVersion,
            latestVersion = "1.5.0",
            hasUpdate = true,
            platform = "android",
            releaseName = "VPangN（唯鵬鵬）v1.5.0",
            assetName = "VPangN-v1.5.0-android.apk",
            assetUrl = "https://example.invalid/VPangN-v1.5.0-android.apk",
            assetSizeBytes = 54_000_000L
        )
    override fun updateDefaultInterface(interfaceName: String, interfaceIndex: Int) {}
    override fun shutdown() {}
}

class VPangNAndroidUnitTests {

    @Test
    fun bidirectionalConfigStore_SyncsVisualFormAndRawJsonBothWays() {
        val store = BidirectionalConfigStore()
        store.loadFromCore(VPangNConfig())

        // Visual change -> immediate raw JSON update
        store.commitVisualChange(ConfigOrigin.NODE_FORM) { cfg ->
            cfg.copy(
                nodes = listOf(
                    NodeConfig(id = "n1", tag = "東京-REALITY", type = "vless", server = "jp.example.com", port = 443)
                )
            )
        }
        assertTrue(store.state.value.isDirty)
        assertTrue(store.rawJson.contains("東京-REALITY"))

        // Raw JSON edit -> immediate visual model update
        val edited = store.rawJson.replace("東京-REALITY", "新加坡-HY2")
        assertTrue(store.applyRawJson(edited))
        assertEquals("新加坡-HY2", store.currentConfig.nodes.first().tag)

        // Malformed JSON -> surfaces syntax error cleanly without crashing
        assertFalse(store.applyRawJson("{ invalid json"))
        assertNotNull(store.state.value.jsonSyntaxError)
        assertFalse(store.state.value.validation.valid)
    }

    @Test
    fun bidirectionalConfigStore_MoveRoutingRuleNormalizesOrder() {
        val store = BidirectionalConfigStore()
        store.loadFromCore(
            VPangNConfig(
                routing = RoutingConfig(
                    rules = listOf(
                        RouteRuleConfig(id = "a", name = "First", order = 10),
                        RouteRuleConfig(id = "b", name = "Second", order = 20),
                        RouteRuleConfig(id = "c", name = "Third", order = 30)
                    )
                )
            )
        )

        store.moveRoutingRule(fromIndex = 2, toIndex = 0)
        val rules = store.currentConfig.routing.rules
        assertEquals(listOf("c", "a", "b"), rules.map { it.id })
        assertEquals(listOf(10, 20, 30), rules.map { it.order })
    }

    @Test
    fun perAppPolicy_AlwaysPreventsSelfVpnRoutingLoop() {
        val selfPkg = "io.vpangn.app"

        val allApps = PerAppPolicy(mode = PerAppMode.ALL_APPS)
        val (allowAll, disallowAll) = allApps.resolveVpnBuilderPackages(selfPkg)
        assertTrue(allowAll.isEmpty())
        assertEquals(setOf(selfPkg), disallowAll)

        val blacklist = PerAppPolicy(
            mode = PerAppMode.BYPASS_SELECTED,
            selectedPackages = setOf("com.bank.app", "com.local.lan")
        )
        val (allowBlk, disallowBlk) = blacklist.resolveVpnBuilderPackages(selfPkg)
        assertTrue(allowBlk.isEmpty())
        assertEquals(setOf("com.bank.app", "com.local.lan", selfPkg), disallowBlk)

        val whitelistWithSelf = PerAppPolicy(
            mode = PerAppMode.PROXY_SELECTED,
            selectedPackages = setOf("com.openai.chatgpt", selfPkg)
        )
        val (allowWht, disallowWht) = whitelistWithSelf.resolveVpnBuilderPackages(selfPkg)
        assertEquals(setOf("com.openai.chatgpt"), allowWht)
        assertTrue(disallowWht.isEmpty())

        // Empty whitelist safely falls back to excluding self
        val emptyWhitelist = PerAppPolicy(mode = PerAppMode.PROXY_SELECTED, selectedPackages = emptySet())
        val (allowEmpty, disallowEmpty) = emptyWhitelist.resolveVpnBuilderPackages(selfPkg)
        assertTrue(allowEmpty.isEmpty())
        assertEquals(setOf(selfPkg), disallowEmpty)
    }

    @OptIn(ExperimentalCoroutinesApi::class)
    @Test
    fun viewModel_FullMobileLifecycleHotSwitchShieldsAndPerApp() = runTest {
        val dispatcher = StandardTestDispatcher(testScheduler)
        val fakeCore = FakeCoreBridge()
        var startTriggered = 0
        var stopTriggered = 0
        var savedPolicy: PerAppPolicy? = null

        val vm = VPangNViewModel(
            core = fakeCore,
            onStartVpnRequested = { startTriggered++ },
            onStopVpnRequested = { stopTriggered++ },
            onSavePerAppPolicy = { savedPolicy = it },
            scope = TestScope(dispatcher)
        )

        vm.initialize()
        advanceUntilIdle()
        assertTrue(vm.uiState.value.isReady)
        assertTrue(vm.uiState.value.coreVersion.contains("唯鵬鵬"))

        // 1. Toggle VPN start -> triggers Android VpnService start callback
        vm.toggleVpnConnection()
        assertEquals(1, startTriggered)
        vm.applyLiveEngineStatus(EngineStatus(running = true, semanticState = VPangNConstants.SEMANTIC_WARP_PROTECTED))

        // 2. Millisecond zero-restart hot-switch while connected
        vm.selectOutbound(VPangNConstants.TAG_PROXY_SELECT, "香港-01")
        advanceUntilIdle()
        assertEquals(1, fakeCore.selectCalls)
        assertEquals("香港-01", vm.uiState.value.engine.selectedOutbound)
        assertEquals(VPangNConstants.SEMANTIC_NODE_ACCELERATED, vm.uiState.value.engine.semanticState)

        // 3. Shields 3-tier switch + micro-glow pulse tick
        vm.setShieldsLevel(VPangNConstants.SHIELDS_AGGRESSIVE, blockQuic = true)
        advanceUntilIdle()
        assertEquals(VPangNConstants.SHIELDS_AGGRESSIVE, vm.configState.value.config.shields.level)

        vm.applyLiveShieldsPulse(
            BlockedEvent(domain = "ads.doubleclick.net", network = "udp"),
            ShieldsStatsSnapshot(todayBlockedCount = 42, todaySavedBytes = 2048000)
        )
        assertEquals(1L, vm.uiState.value.shieldsPulseTick)
        assertEquals(42L, vm.uiState.value.shieldsStats.todayBlockedCount)

        // 4. Traffic history ring buffer stays bounded at 36
        repeat(50) { i ->
            vm.applyLiveTraffic(TrafficStats(downloadBytesPerSec = i * 1024L, uploadBytesPerSec = i * 512L))
        }
        assertEquals(36, vm.uiState.value.trafficHistory.size)

        // 5. Rule hit test & Per-App toggle
        vm.updateRuleTestInput("https://api.openai.com/v1/chat")
        vm.runRuleMatchTest()
        advanceUntilIdle()
        assertEquals(VPangNConstants.TAG_AI_SERVICES, vm.uiState.value.ruleTestResult?.targetOutbound)

        vm.setPerAppMode(PerAppMode.BYPASS_SELECTED)
        vm.togglePerAppPackage("com.bank.tw")
        assertEquals(PerAppMode.BYPASS_SELECTED, savedPolicy?.mode)
        assertTrue("com.bank.tw" in (savedPolicy?.selectedPackages ?: emptySet()))

        // 6. Toggle VPN disconnect
        vm.toggleVpnConnection()
        assertEquals(1, stopTriggered)
    }

    @Test
    fun formatters_RenderReadableChineseAndUnits() {
        assertEquals("0 B", Formatters.formatBytes(0))
        assertEquals("1.5 KB", Formatters.formatBytes(1536))
        assertEquals("2.00 MB/s", Formatters.formatSpeed(2 * 1024 * 1024))
        assertEquals("02:05", Formatters.formatUptime(125))
        assertEquals("強力護盾", Formatters.formatShieldsTier(VPangNConstants.SHIELDS_AGGRESSIVE))
    }

    @Test
    fun goSchemaParity_DeserializesRealGoDefaultConfigAndNodeJson() {
        val goPayload = """
            {
              "schema_version": "1.0.0",
              "meta": { "profile_id": "p1", "name": "VPangN Default", "active_mode": "warp", "selected_group": "proxy-select", "updated_at": "2026-12-14T00:00:00Z" },
              "engine": {
                "primary_core": "sing-box",
                "log_level": "info",
                "mixed_inbound": { "enabled": true, "listen": "127.0.0.1", "port": 20808, "set_system_proxy": false },
                "tun": { "enabled": true, "interface_name": "vpangn-tun", "mtu": 1400, "inet4_address": "172.19.0.1/30", "stack": "gvisor", "auto_route": true, "strict_route": true, "sniff": true }
              },
              "warp": { "enabled": true, "auto_register": true, "chain_detour": { "enabled": false, "upstream_tag": "auto-urltest" } },
              "nodes": [
                {
                  "id": "node-hk-1",
                  "tag": "香港-REALITY",
                  "type": "vless",
                  "server": "hk.example.com",
                  "port": 443,
                  "enabled": true,
                  "region": { "country_code": "HK", "flag_emoji": "🇭🇰", "auto_detected": true },
                  "auth": { "uuid": "11111111-1111-1111-1111-111111111111", "flow": "xtls-rprx-vision" },
                  "transport": { "type": "tcp" },
                  "tls": { "enabled": true, "server_name": "www.microsoft.com", "utls_fingerprint": "chrome", "reality": { "enabled": true, "public_key": "PUB", "short_id": "a1b2" } }
                }
              ],
              "groups": [
                { "id": "grp-ai", "tag": "ai-services", "name": "AI 服務", "type": "selector", "members": ["proxy-select", "warp-builtin", "direct"], "selected": "proxy-select" }
              ],
              "routing": {
                "final_outbound": "proxy-select",
                "auto_detect_interface": true,
                "rules": [
                  { "id": "r-ai", "order": 20, "enabled": true, "name": "AI 服務", "match": { "domain_suffixes": ["openai.com"], "ip_private": false }, "action": "route", "target": "ai-services" }
                ]
              },
              "shields": {
                "level": "standard",
                "block_quic_for_ads": true,
                "dns_reject_mode": "nxdomain",
                "lists": [{ "id": "s1", "tag": "shields-adguard-dns", "name": "AdGuard DNS", "tier": "standard", "enabled": true }],
                "allowlist_domains": [],
                "blocklist_domains": []
              }
            }
        """.trimIndent()

        val parsed = VPangNConstants.CompactJson.decodeFromString(VPangNConfig.serializer(), goPayload)
        assertEquals("sing-box", parsed.engine.primaryCore)
        assertEquals("gvisor", parsed.engine.tun.stack)
        assertEquals("🇭🇰", parsed.nodes.first().displayFlag)
        assertTrue(parsed.nodes.first().tls.reality.enabled)
        assertEquals(listOf("proxy-select", "warp-builtin", "direct"), parsed.groups.first().members)
        assertEquals(VPangNConstants.TAG_AI_SERVICES, parsed.routing.rules.first().target)
        assertEquals(listOf("openai.com"), parsed.routing.rules.first().match.domainSuffixes)
    }

    @OptIn(ExperimentalCoroutinesApi::class)
    @Test
    fun v11Parity_SubscriptionGroupingRealDelaySpeedTestRoutingModeAndDiagnostics() = runTest {
        val dispatcher = StandardTestDispatcher(testScheduler)
        val fakeCore = FakeCoreBridge()
        val vm = VPangNViewModel(core = fakeCore, scope = TestScope(dispatcher))

        vm.initialize()
        advanceUntilIdle()

        // Import subscription -> auto-creates SubscriptionConfig + AutoGroupTag + runs TCPing
        vm.importSubscription("https://example.com/sub", "極速機場")
        advanceUntilIdle()
        assertEquals(1, vm.configState.value.config.subscriptions.size)
        val sub = vm.configState.value.config.subscriptions.first()
        assertEquals("sub-auto-sub-1", sub.resolvedAutoGroupTag)

        // Real delay & download speed test
        vm.testNodes(mode = "real", subscriptionId = sub.id)
        advanceUntilIdle()
        assertEquals(95, vm.configState.value.config.nodes.first().lastRealDelayMs)

        vm.speedTestNodes(subscriptionId = sub.id)
        advanceUntilIdle()
        assertEquals(18.5, vm.configState.value.config.nodes.first().lastSpeedMBps, 0.01)

        // Routing mode switch + Exit IP + Logs + Connections + QR Share
        vm.setRoutingMode(VPangNConstants.ROUTING_MODE_GLOBAL)
        advanceUntilIdle()
        assertEquals(VPangNConstants.ROUTING_MODE_GLOBAL, vm.configState.value.config.meta.routingMode)

        vm.checkExitIP()
        advanceUntilIdle()
        assertTrue(vm.uiState.value.exitIpSummary.contains("WARP ON"))

        vm.refreshDiagnostics()
        advanceUntilIdle()
        assertEquals(1, vm.uiState.value.logs.size)
        assertEquals(1, vm.uiState.value.activeConnections.size)

        vm.requestShareNode("n-sub-1")
        advanceUntilIdle()
        assertTrue(vm.uiState.value.shareNodePreview?.uri?.startsWith("vless://") == true)
    }

    @OptIn(ExperimentalCoroutinesApi::class)
    @Test
    fun v12Parity_ActiveDelayRefreshShieldsUpdateAndWarpReservedIntList() = runTest {
        val dispatcher = StandardTestDispatcher(testScheduler)
        val fakeCore = FakeCoreBridge()
        val vm = VPangNViewModel(core = fakeCore, scope = TestScope(dispatcher))

        vm.initialize()
        advanceUntilIdle()

        // Connect -> auto-triggers active real delay refresh
        vm.applyLiveEngineStatus(EngineStatus(running = true, selectedOutbound = "sub-auto-sub-1", semanticState = VPangNConstants.SEMANTIC_NODE_ACCELERATED))
        advanceUntilIdle()
        assertEquals(112, vm.uiState.value.activeRealDelayMs)
        assertEquals("112 ms", vm.uiState.value.activeRealDelayDisplay)
        assertEquals("🇸🇬 SG-Railway", vm.uiState.value.engine.resolvedOutbound)

        // Manual Shields update refreshes rule counts cleanly
        vm.updateShieldsLists()
        advanceUntilIdle()
        assertTrue(vm.uiState.value.statusBanner.contains("104200"))

        // WarpRegisterResponse cleanly decodes Go []int reserved array (v1.2.0 Bug 1 parity)
        val warpJson = """{"newly_registered":false,"account_id":"acc-1","ipv4":"172.16.0.2/32","reserved":[163,192,12],"endpoint_host":"engage.cloudflareclient.com","endpoint_port":2408}"""
        val decoded = VPangNConstants.CompactJson.decodeFromString(WarpRegisterResponse.serializer(), warpJson)
        assertEquals(listOf(163, 192, 12), decoded.reserved)
    }

    @OptIn(ExperimentalCoroutinesApi::class)
    @Test
    fun v13Parity_ConnectionModeActuallySwitchesOutboundAndClearCacheWorks() = runTest {
        val dispatcher = StandardTestDispatcher(testScheduler)
        val fakeCore = FakeCoreBridge()
        val vm = VPangNViewModel(core = fakeCore, scope = TestScope(dispatcher))

        vm.initialize()
        advanceUntilIdle()

        vm.importSubscription("https://example.com/sub", "極速機場")
        advanceUntilIdle()

        // Switching to Custom mode MUST actually switch proxy-select to subscription auto group
        vm.setConnectionMode(VPangNConstants.MODE_CUSTOM)
        advanceUntilIdle()
        assertEquals(VPangNConstants.MODE_CUSTOM, vm.configState.value.config.meta.activeMode)
        assertEquals("sub-auto-sub-1", vm.uiState.value.engine.selectedOutbound)

        // Switching to Chain WARP mode MUST enable chainDetour & select warp-chain
        vm.setConnectionMode(VPangNConstants.MODE_CHAIN_WARP)
        advanceUntilIdle()
        assertEquals(VPangNConstants.MODE_CHAIN_WARP, vm.configState.value.config.meta.activeMode)
        assertTrue(vm.configState.value.config.warp.chainDetour.enabled)
        assertEquals(VPangNConstants.TAG_WARP_CHAIN, vm.uiState.value.engine.selectedOutbound)

        // Switching back to WARP MUST disable chainDetour & select warp-builtin
        vm.setConnectionMode(VPangNConstants.MODE_WARP)
        advanceUntilIdle()
        assertEquals(VPangNConstants.MODE_WARP, vm.configState.value.config.meta.activeMode)
        assertFalse(vm.configState.value.config.warp.chainDetour.enabled)
        assertEquals(VPangNConstants.TAG_WARP_BUILTIN, vm.uiState.value.engine.selectedOutbound)

        // DisconnectOnExit & ClearCache
        vm.setDisconnectOnExit(false)
        advanceUntilIdle()
        assertFalse(vm.configState.value.config.meta.disconnectOnExit)
        vm.setDisconnectOnExit(true)
        advanceUntilIdle()
        assertTrue(vm.configState.value.config.meta.disconnectOnExit)

        vm.clearCache()
        advanceUntilIdle()
        assertTrue(vm.uiState.value.statusBanner.contains("3 個快取檔"))
    }

    @OptIn(ExperimentalCoroutinesApi::class)
    @Test
    fun v14Parity_DynamicUpdaterAndChainDetourOffFix() = runTest {
        val dispatcher = StandardTestDispatcher(testScheduler)
        val fakeCore = FakeCoreBridge()
        var cleanedUp = false
        val vm = VPangNViewModel(
            core = fakeCore,
            currentAppVersion = "1.4.0",
            onCleanupUpdateCache = { cleanedUp = true; 1 to 4096L },
            scope = TestScope(dispatcher)
        )

        vm.initialize()
        advanceUntilIdle()

        // Dynamic update check detects newer Android APK
        vm.checkForUpdates(silent = false)
        advanceUntilIdle()
        assertEquals(true, vm.uiState.value.availableUpdate?.hasUpdate)
        assertEquals("1.5.0", vm.uiState.value.availableUpdate?.latestVersion)
        assertEquals("VPangN-v1.5.0-android.apk", vm.uiState.value.availableUpdate?.assetName)

        // Turning OFF ChainDetourSwitch while in MODE_CHAIN_WARP MUST disable chain!
        vm.importSubscription("https://example.com/sub", "極速機場")
        advanceUntilIdle()
        vm.setConnectionMode(VPangNConstants.MODE_CHAIN_WARP)
        advanceUntilIdle()
        assertTrue(vm.configState.value.config.warp.chainDetour.enabled)

        vm.setConnectionMode(VPangNConstants.MODE_CHAIN_WARP, chainWarp = false)
        advanceUntilIdle()
        assertFalse(vm.configState.value.config.warp.chainDetour.enabled)
        assertEquals(VPangNConstants.MODE_CUSTOM, vm.configState.value.config.meta.activeMode)

        // ClearCache also sweeps Android APK update cache
        vm.clearCache()
        advanceUntilIdle()
        assertTrue(cleanedUp)
    }
}
