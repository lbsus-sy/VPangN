package io.vpangn.app.data

import io.vpangn.app.data.models.ActiveConnectionInfoDto
import io.vpangn.app.data.models.ActiveDelayResult
import io.vpangn.app.data.models.BlockedEvent
import io.vpangn.app.data.models.ClearCacheResponse
import io.vpangn.app.data.models.ConnectionsResponse
import io.vpangn.app.data.models.ConvertQxResponse
import io.vpangn.app.data.models.DeleteSubscriptionResponse
import io.vpangn.app.data.models.EngineStatus
import io.vpangn.app.data.models.ExitIPCheckResult
import io.vpangn.app.data.models.ExportNodeUriResponse
import io.vpangn.app.data.models.HealthResponse
import io.vpangn.app.data.models.ImportSubscriptionResponse
import io.vpangn.app.data.models.ImportUriResponse
import io.vpangn.app.data.models.LogEntryDto
import io.vpangn.app.data.models.LogsResponse
import io.vpangn.app.data.models.NetworkRecoveryEvent
import io.vpangn.app.data.models.NodeCountActionResponse
import io.vpangn.app.data.models.PingNodesResponse
import io.vpangn.app.data.models.RoutingModeResponse
import io.vpangn.app.data.models.RuleMatchResult
import io.vpangn.app.data.models.SelectOutboundResponse
import io.vpangn.app.data.models.ShieldsPulseEvent
import io.vpangn.app.data.models.ShieldsStatsSnapshot
import io.vpangn.app.data.models.ShieldsUpdateSummary
import io.vpangn.app.data.models.SpeedTestNodesResponse
import io.vpangn.app.data.models.StatusEnvelope
import io.vpangn.app.data.models.TrafficStats
import io.vpangn.app.data.models.UpdateAllSubscriptionsResponse
import io.vpangn.app.data.models.UpdateInfo
import io.vpangn.app.data.models.UpdateSubscriptionResponse
import io.vpangn.app.data.models.VPangNConfig
import io.vpangn.app.data.models.VPangNConstants
import io.vpangn.app.data.models.ValidationResult
import io.vpangn.app.data.models.WarpRegisterResponse
import io.vpangn.app.data.models.WarpScanResponse
import io.vpangn.libbox.AndroidPlatformBridge
import io.vpangn.libbox.Libbox
import io.vpangn.libbox.VPangNCore
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

interface CoreEventListener {
    fun onStatus(status: EngineStatus)
    fun onTraffic(traffic: TrafficStats)
    fun onShieldsPulse(event: BlockedEvent, stats: ShieldsStatsSnapshot)
    fun onNetworkRecovery(event: NetworkRecoveryEvent)
    fun onLog(entry: LogEntryDto) {}
    fun onShieldsUpdated(summary: ShieldsUpdateSummary) {}
}

interface CoreBridgeInterface {
    suspend fun version(): String
    suspend fun getHealth(): HealthResponse
    suspend fun getStatus(): StatusEnvelope
    suspend fun getConfig(): VPangNConfig
    suspend fun saveConfig(config: VPangNConfig, reload: Boolean = false): VPangNConfig
    suspend fun validateConfig(rawJson: String): ValidationResult
    suspend fun connect(): EngineStatus
    suspend fun disconnect(): EngineStatus
    suspend fun selectOutbound(groupTag: String, outboundTag: String): SelectOutboundResponse
    suspend fun importUri(text: String, addToConfig: Boolean = true): ImportUriResponse
    suspend fun importSubscription(url: String, name: String, addToConfig: Boolean = true): ImportSubscriptionResponse
    suspend fun updateSubscription(subscriptionId: String): UpdateSubscriptionResponse
    suspend fun updateAllSubscriptions(): UpdateAllSubscriptionsResponse
    suspend fun deleteSubscription(subscriptionId: String): DeleteSubscriptionResponse
    suspend fun convertQuantumultX(tag: String, name: String, content: String): ConvertQxResponse
    suspend fun pingNodes(tags: List<String> = emptyList(), timeoutMs: Int = 3000): PingNodesResponse
    suspend fun testNodes(
        tags: List<String> = emptyList(),
        subscriptionId: String = "",
        mode: String = "tcping",
        testUrl: String = "",
        timeoutMs: Int = 4000
    ): PingNodesResponse
    suspend fun speedTestNodes(
        tags: List<String> = emptyList(),
        subscriptionId: String = "",
        testUrl: String = "",
        timeoutMs: Int = 8000
    ): SpeedTestNodesResponse
    suspend fun sortNodes(by: String = "real_delay", subscriptionId: String = ""): NodeCountActionResponse
    suspend fun deduplicateNodes(): NodeCountActionResponse
    suspend fun pruneDeadNodes(subscriptionId: String = ""): NodeCountActionResponse
    suspend fun exportNodeUri(idOrTag: String): ExportNodeUriResponse
    suspend fun registerWarp(): WarpRegisterResponse
    suspend fun scanWarpEndpoints(maxCandidates: Int = 8, applyBest: Boolean = true): WarpScanResponse
    suspend fun setShieldsLevel(level: String, blockQuic: Boolean): EngineStatus
    suspend fun updateShieldsLists(): ShieldsUpdateSummary
    suspend fun setRoutingMode(routingMode: String): RoutingModeResponse
    suspend fun checkExitIP(): ExitIPCheckResult
    suspend fun checkActiveDelay(): ActiveDelayResult
    suspend fun getLogs(limit: Int = 150): List<LogEntryDto>
    suspend fun clearLogs()
    suspend fun getConnections(): List<ActiveConnectionInfoDto>
    suspend fun testRuleMatch(input: String): RuleMatchResult
    suspend fun setTun(enabled: Boolean, strictRoute: Boolean, preventDnsLeak: Boolean): EngineStatus
    suspend fun resetNetwork(): NetworkRecoveryEvent
    suspend fun clearCache(): ClearCacheResponse
    suspend fun checkUpdate(currentVersion: String): UpdateInfo
    fun updateDefaultInterface(interfaceName: String, interfaceIndex: Int)
    fun shutdown()
}

class LibboxCoreBridge(
    dataDir: String,
    private val openTunHandler: (mtu: Int, ipv4Cidr: String, ipv6Cidr: String, dnsServer: String, strictRoute: Boolean) -> Int,
    private val protectHandler: (fd: Int) -> Boolean,
    private val listener: CoreEventListener
) : CoreBridgeInterface {

    private val json = VPangNConstants.CompactJson

    private val nativeBridge = object : AndroidPlatformBridge {
        override fun openTun(
            mtu: Int,
            ipv4Cidr: String,
            ipv6Cidr: String,
            dnsServer: String,
            strictRoute: Boolean
        ): Int = openTunHandler(mtu, ipv4Cidr, ipv6Cidr, dnsServer, strictRoute)

        override fun protect(fd: Int): Boolean = protectHandler(fd)

        override fun onEvent(eventType: String, jsonPayload: String) {
            runCatching {
                when (eventType) {
                    "status" -> listener.onStatus(json.decodeFromString(EngineStatus.serializer(), jsonPayload))
                    "traffic" -> listener.onTraffic(json.decodeFromString(TrafficStats.serializer(), jsonPayload))
                    "shields_pulse" -> {
                        val pulse = json.decodeFromString(ShieldsPulseEvent.serializer(), jsonPayload)
                        listener.onShieldsPulse(pulse.event, pulse.stats)
                    }
                    "network_recovery" -> {
                        listener.onNetworkRecovery(json.decodeFromString(NetworkRecoveryEvent.serializer(), jsonPayload))
                    }
                    "log" -> {
                        listener.onLog(json.decodeFromString(LogEntryDto.serializer(), jsonPayload))
                    }
                    "shields_updated" -> {
                        listener.onShieldsUpdated(json.decodeFromString(ShieldsUpdateSummary.serializer(), jsonPayload))
                    }
                }
            }
        }
    }

    private val core: VPangNCore = Libbox.newVPangNCore(dataDir, nativeBridge)

    override suspend fun version(): String = withContext(Dispatchers.IO) { Libbox.version() }

    override suspend fun getHealth(): HealthResponse = withContext(Dispatchers.IO) {
        json.decodeFromString(HealthResponse.serializer(), core.healthJSON())
    }

    override suspend fun getStatus(): StatusEnvelope = withContext(Dispatchers.IO) {
        json.decodeFromString(StatusEnvelope.serializer(), core.statusJSON())
    }

    override suspend fun getConfig(): VPangNConfig = withContext(Dispatchers.IO) {
        json.decodeFromString(VPangNConfig.serializer(), core.getConfigJSON())
    }

    override suspend fun saveConfig(config: VPangNConfig, reload: Boolean): VPangNConfig = withContext(Dispatchers.IO) {
        val raw = json.encodeToString(VPangNConfig.serializer(), config)
        core.saveConfigJSON(raw, reload)
        json.decodeFromString(VPangNConfig.serializer(), core.getConfigJSON())
    }

    override suspend fun validateConfig(rawJson: String): ValidationResult = withContext(Dispatchers.IO) {
        json.decodeFromString(ValidationResult.serializer(), core.validateConfigJSON(rawJson))
    }

    override suspend fun connect(): EngineStatus = withContext(Dispatchers.IO) {
        json.decodeFromString(EngineStatus.serializer(), core.connect())
    }

    override suspend fun disconnect(): EngineStatus = withContext(Dispatchers.IO) {
        json.decodeFromString(EngineStatus.serializer(), core.disconnect())
    }

    override suspend fun selectOutbound(groupTag: String, outboundTag: String): SelectOutboundResponse =
        withContext(Dispatchers.IO) {
            json.decodeFromString(SelectOutboundResponse.serializer(), core.selectOutbound(groupTag, outboundTag))
        }

    override suspend fun importUri(text: String, addToConfig: Boolean): ImportUriResponse =
        withContext(Dispatchers.IO) {
            json.decodeFromString(ImportUriResponse.serializer(), core.importURIJSON(text, addToConfig))
        }

    override suspend fun importSubscription(url: String, name: String, addToConfig: Boolean): ImportSubscriptionResponse =
        withContext(Dispatchers.IO) {
            json.decodeFromString(
                ImportSubscriptionResponse.serializer(),
                core.importSubscriptionJSON(url, name, addToConfig)
            )
        }

    override suspend fun updateSubscription(subscriptionId: String): UpdateSubscriptionResponse =
        withContext(Dispatchers.IO) {
            json.decodeFromString(UpdateSubscriptionResponse.serializer(), core.updateSubscriptionJSON(subscriptionId))
        }

    override suspend fun updateAllSubscriptions(): UpdateAllSubscriptionsResponse =
        withContext(Dispatchers.IO) {
            json.decodeFromString(UpdateAllSubscriptionsResponse.serializer(), core.updateAllSubscriptionsJSON())
        }

    override suspend fun deleteSubscription(subscriptionId: String): DeleteSubscriptionResponse =
        withContext(Dispatchers.IO) {
            json.decodeFromString(DeleteSubscriptionResponse.serializer(), core.deleteSubscriptionJSON(subscriptionId))
        }

    override suspend fun convertQuantumultX(tag: String, name: String, content: String): ConvertQxResponse =
        withContext(Dispatchers.IO) {
            json.decodeFromString(ConvertQxResponse.serializer(), core.convertQuantumultXJSON(tag, name, content, true))
        }

    override suspend fun pingNodes(tags: List<String>, timeoutMs: Int): PingNodesResponse =
        testNodes(tags = tags, mode = "tcping", timeoutMs = timeoutMs)

    override suspend fun testNodes(
        tags: List<String>,
        subscriptionId: String,
        mode: String,
        testUrl: String,
        timeoutMs: Int
    ): PingNodesResponse = withContext(Dispatchers.IO) {
        val raw = core.testNodesJSON(tags.joinToString(","), subscriptionId, mode, testUrl, timeoutMs)
        json.decodeFromString(PingNodesResponse.serializer(), raw)
    }

    override suspend fun speedTestNodes(
        tags: List<String>,
        subscriptionId: String,
        testUrl: String,
        timeoutMs: Int
    ): SpeedTestNodesResponse = withContext(Dispatchers.IO) {
        val raw = core.speedTestNodesJSON(tags.joinToString(","), subscriptionId, testUrl, timeoutMs)
        json.decodeFromString(SpeedTestNodesResponse.serializer(), raw)
    }

    override suspend fun sortNodes(by: String, subscriptionId: String): NodeCountActionResponse =
        withContext(Dispatchers.IO) {
            json.decodeFromString(NodeCountActionResponse.serializer(), core.sortNodesJSON(by, subscriptionId))
        }

    override suspend fun deduplicateNodes(): NodeCountActionResponse = withContext(Dispatchers.IO) {
        json.decodeFromString(NodeCountActionResponse.serializer(), core.deduplicateNodesJSON())
    }

    override suspend fun pruneDeadNodes(subscriptionId: String): NodeCountActionResponse =
        withContext(Dispatchers.IO) {
            json.decodeFromString(NodeCountActionResponse.serializer(), core.pruneDeadNodesJSON(subscriptionId))
        }

    override suspend fun exportNodeUri(idOrTag: String): ExportNodeUriResponse = withContext(Dispatchers.IO) {
        json.decodeFromString(ExportNodeUriResponse.serializer(), core.exportNodeURIJSON(idOrTag))
    }

    override suspend fun registerWarp(): WarpRegisterResponse = withContext(Dispatchers.IO) {
        json.decodeFromString(WarpRegisterResponse.serializer(), core.registerWarpJSON())
    }

    override suspend fun scanWarpEndpoints(maxCandidates: Int, applyBest: Boolean): WarpScanResponse =
        withContext(Dispatchers.IO) {
            json.decodeFromString(WarpScanResponse.serializer(), core.scanWarpJSON(maxCandidates, applyBest))
        }

    override suspend fun setShieldsLevel(level: String, blockQuic: Boolean): EngineStatus =
        withContext(Dispatchers.IO) {
            core.setShieldsLevelJSON(level, blockQuic)
            json.decodeFromString(StatusEnvelope.serializer(), core.statusJSON()).engine
        }

    override suspend fun updateShieldsLists(): ShieldsUpdateSummary = withContext(Dispatchers.IO) {
        json.decodeFromString(ShieldsUpdateSummary.serializer(), core.updateShieldsJSON())
    }

    override suspend fun setRoutingMode(routingMode: String): RoutingModeResponse = withContext(Dispatchers.IO) {
        json.decodeFromString(RoutingModeResponse.serializer(), core.setRoutingModeJSON(routingMode))
    }

    override suspend fun checkExitIP(): ExitIPCheckResult = withContext(Dispatchers.IO) {
        json.decodeFromString(ExitIPCheckResult.serializer(), core.checkExitIPJSON())
    }

    override suspend fun checkActiveDelay(): ActiveDelayResult = withContext(Dispatchers.IO) {
        json.decodeFromString(ActiveDelayResult.serializer(), core.activeDelayJSON())
    }

    override suspend fun getLogs(limit: Int): List<LogEntryDto> = withContext(Dispatchers.IO) {
        json.decodeFromString(LogsResponse.serializer(), core.logsJSON(limit)).entries
    }

    override suspend fun clearLogs() {
        withContext(Dispatchers.IO) { core.clearLogsJSON() }
    }

    override suspend fun getConnections(): List<ActiveConnectionInfoDto> = withContext(Dispatchers.IO) {
        json.decodeFromString(ConnectionsResponse.serializer(), core.connectionsJSON()).connections
    }

    override suspend fun testRuleMatch(input: String): RuleMatchResult = withContext(Dispatchers.IO) {
        json.decodeFromString(RuleMatchResult.serializer(), core.testRuleMatchJSON(input))
    }

    override suspend fun setTun(enabled: Boolean, strictRoute: Boolean, preventDnsLeak: Boolean): EngineStatus =
        withContext(Dispatchers.IO) {
            core.setTunJSON(enabled, strictRoute, preventDnsLeak)
            json.decodeFromString(StatusEnvelope.serializer(), core.statusJSON()).engine
        }

    override suspend fun resetNetwork(): NetworkRecoveryEvent = withContext(Dispatchers.IO) {
        json.decodeFromString(NetworkRecoveryEvent.serializer(), core.resetNetworkJSON())
    }

    override suspend fun clearCache(): ClearCacheResponse = withContext(Dispatchers.IO) {
        json.decodeFromString(ClearCacheResponse.serializer(), core.clearCacheJSON())
    }

    override suspend fun checkUpdate(currentVersion: String): UpdateInfo = withContext(Dispatchers.IO) {
        json.decodeFromString(UpdateInfo.serializer(), core.checkUpdateJSON(currentVersion))
    }

    override fun updateDefaultInterface(interfaceName: String, interfaceIndex: Int) {
        runCatching { core.updateDefaultInterface(interfaceName, interfaceIndex) }
    }

    override fun shutdown() {
        runCatching { core.shutdown() }
    }
}
