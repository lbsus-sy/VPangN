package io.vpangn.app.data

import io.vpangn.app.data.models.BlockedEvent
import io.vpangn.app.data.models.ConvertQxResponse
import io.vpangn.app.data.models.EngineStatus
import io.vpangn.app.data.models.HealthResponse
import io.vpangn.app.data.models.ImportUriResponse
import io.vpangn.app.data.models.NetworkRecoveryEvent
import io.vpangn.app.data.models.PingNodesResponse
import io.vpangn.app.data.models.RuleMatchResult
import io.vpangn.app.data.models.SelectOutboundResponse
import io.vpangn.app.data.models.ShieldsPulseEvent
import io.vpangn.app.data.models.ShieldsStatsSnapshot
import io.vpangn.app.data.models.StatusEnvelope
import io.vpangn.app.data.models.TrafficStats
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

/**
 * Typed event callback pushed in-process from Go core/libbox (zero polling).
 */
interface CoreEventListener {
    fun onStatus(status: EngineStatus)
    fun onTraffic(traffic: TrafficStats)
    fun onShieldsPulse(event: BlockedEvent, stats: ShieldsStatsSnapshot)
    fun onNetworkRecovery(event: NetworkRecoveryEvent)
}

/**
 * Clean abstraction over libbox.aar so ViewModels and Android services stay 100% decoupled and testable.
 */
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
    suspend fun importSubscription(url: String, name: String, addToConfig: Boolean = true): String
    suspend fun convertQuantumultX(tag: String, name: String, content: String): ConvertQxResponse
    suspend fun pingNodes(tags: List<String> = emptyList(), timeoutMs: Int = 3000): PingNodesResponse
    suspend fun registerWarp(): WarpRegisterResponse
    suspend fun scanWarpEndpoints(maxCandidates: Int = 16, applyBest: Boolean = true): WarpScanResponse
    suspend fun setShieldsLevel(level: String, blockQuic: Boolean): EngineStatus
    suspend fun testRuleMatch(input: String): RuleMatchResult
    suspend fun setTun(enabled: Boolean, strictRoute: Boolean, preventDnsLeak: Boolean): EngineStatus
    suspend fun resetNetwork(): NetworkRecoveryEvent
    fun updateDefaultInterface(interfaceName: String, interfaceIndex: Int)
    fun shutdown()
}

/**
 * Production bridge calling Go shared core compiled into android/app/libs/libbox.aar via gomobile.
 */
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
        val resp = core.validateConfigJSON(rawJson)
        json.decodeFromString(ValidationResult.serializer(), resp)
    }

    override suspend fun connect(): EngineStatus = withContext(Dispatchers.IO) {
        json.decodeFromString(EngineStatus.serializer(), core.connect())
    }

    override suspend fun disconnect(): EngineStatus = withContext(Dispatchers.IO) {
        json.decodeFromString(EngineStatus.serializer(), core.disconnect())
    }

    override suspend fun selectOutbound(groupTag: String, outboundTag: String): SelectOutboundResponse =
        withContext(Dispatchers.IO) {
            val raw = core.selectOutbound(groupTag, outboundTag)
            json.decodeFromString(SelectOutboundResponse.serializer(), raw)
        }

    override suspend fun importUri(text: String, addToConfig: Boolean): ImportUriResponse =
        withContext(Dispatchers.IO) {
            val raw = core.importURIJSON(text, addToConfig)
            json.decodeFromString(ImportUriResponse.serializer(), raw)
        }

    override suspend fun importSubscription(url: String, name: String, addToConfig: Boolean): String =
        withContext(Dispatchers.IO) {
            core.importSubscriptionJSON(url, name, addToConfig)
        }

    override suspend fun convertQuantumultX(tag: String, name: String, content: String): ConvertQxResponse =
        withContext(Dispatchers.IO) {
            val raw = core.convertQuantumultXJSON(tag, name, content, true)
            json.decodeFromString(ConvertQxResponse.serializer(), raw)
        }

    override suspend fun pingNodes(tags: List<String>, timeoutMs: Int): PingNodesResponse =
        withContext(Dispatchers.IO) {
            val raw = core.pingNodesJSON(tags.joinToString(","), timeoutMs)
            json.decodeFromString(PingNodesResponse.serializer(), raw)
        }

    override suspend fun registerWarp(): WarpRegisterResponse = withContext(Dispatchers.IO) {
        json.decodeFromString(WarpRegisterResponse.serializer(), core.registerWarpJSON())
    }

    override suspend fun scanWarpEndpoints(maxCandidates: Int, applyBest: Boolean): WarpScanResponse =
        withContext(Dispatchers.IO) {
            val raw = core.scanWarpJSON(maxCandidates, applyBest)
            json.decodeFromString(WarpScanResponse.serializer(), raw)
        }

    override suspend fun setShieldsLevel(level: String, blockQuic: Boolean): EngineStatus =
        withContext(Dispatchers.IO) {
            core.setShieldsLevelJSON(level, blockQuic)
            json.decodeFromString(StatusEnvelope.serializer(), core.statusJSON()).engine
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

    override fun updateDefaultInterface(interfaceName: String, interfaceIndex: Int) {
        runCatching { core.updateDefaultInterface(interfaceName, interfaceIndex) }
    }

    override fun shutdown() {
        runCatching { core.shutdown() }
    }
}
