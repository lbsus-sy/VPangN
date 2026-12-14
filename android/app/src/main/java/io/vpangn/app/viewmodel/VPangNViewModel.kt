package io.vpangn.app.viewmodel

import io.vpangn.app.data.BidirectionalConfigState
import io.vpangn.app.data.BidirectionalConfigStore
import io.vpangn.app.data.ConfigOrigin
import io.vpangn.app.data.CoreBridgeInterface
import io.vpangn.app.data.Formatters
import io.vpangn.app.data.InstalledAppItem
import io.vpangn.app.data.PerAppMode
import io.vpangn.app.data.PerAppPolicy
import io.vpangn.app.data.models.BlockedEvent
import io.vpangn.app.data.models.EngineStatus
import io.vpangn.app.data.models.NodeAuthConfig
import io.vpangn.app.data.models.NodeConfig
import io.vpangn.app.data.models.NodeTlsConfig
import io.vpangn.app.data.models.NodeTransportConfig
import io.vpangn.app.data.models.RuleMatchResult
import io.vpangn.app.data.models.ShieldsStatsSnapshot
import io.vpangn.app.data.models.TrafficStats
import io.vpangn.app.data.models.VPangNConstants
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import java.util.UUID

data class TrafficSample(val uploadBps: Double, val downloadBps: Double)

enum class AppThemeMode { SYSTEM, DARK, LIGHT }

data class VPangNUiState(
    val isReady: Boolean = false,
    val isBusy: Boolean = false,
    val coreVersion: String = "VPangN（唯鵬鵬）· sing-box",
    val statusBanner: String = "正在初始化 Go 共享核心…",
    val errorMessage: String? = null,
    val engine: EngineStatus = EngineStatus(),
    val traffic: TrafficStats = TrafficStats(),
    val trafficHistory: List<TrafficSample> = List(36) { TrafficSample(0.0, 0.0) },
    val shieldsStats: ShieldsStatsSnapshot = ShieldsStatsSnapshot(),
    val shieldsPulseTick: Long = 0L,
    val lastBlockedDomain: String = "尚無攔截紀錄",
    val warpStatus: String = "開箱即用 · 自動註冊就緒",
    val warpEndpoint: String = "engage.cloudflareclient.com:2408",
    val warpLatency: String = "未測速",
    val ruleTestInput: String = "https://api.openai.com/v1/chat",
    val ruleTestResult: RuleMatchResult? = null,
    val editingNodeIndex: Int = -1,
    val nodeTestResult: String = "",
    val perAppPolicy: PerAppPolicy = PerAppPolicy(),
    val installedApps: List<InstalledAppItem> = emptyList(),
    val dynamicColorEnabled: Boolean = true,
    val themeMode: AppThemeMode = AppThemeMode.SYSTEM
)

/**
 * Pure Kotlin Coroutines ViewModel coordinating all VPangN Android screens against libbox.aar.
 */
class VPangNViewModel(
    private val core: CoreBridgeInterface,
    private val onStartVpnRequested: () -> Unit = {},
    private val onStopVpnRequested: () -> Unit = {},
    private val onSavePerAppPolicy: (PerAppPolicy) -> Unit = {},
    private val loadAppsProvider: (Boolean) -> List<InstalledAppItem> = { emptyList() },
    initialPerAppPolicy: PerAppPolicy = PerAppPolicy(),
    private val scope: CoroutineScope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
) {
    val configStore = BidirectionalConfigStore()
    val configState: StateFlow<BidirectionalConfigState> = configStore.state

    private val _uiState = MutableStateFlow(VPangNUiState(perAppPolicy = initialPerAppPolicy))
    val uiState: StateFlow<VPangNUiState> = _uiState.asStateFlow()

    fun initialize() {
        scope.launch {
            try {
                val health = core.getHealth()
                val statusEnv = core.getStatus()
                val cfg = core.getConfig()
                configStore.loadFromCore(cfg)
                _uiState.update { st ->
                    st.copy(
                        isReady = true,
                        coreVersion = "${health.product}（${health.slogan}）· Core ${health.version}",
                        statusBanner = "Go 核心中樞就緒",
                        errorMessage = null,
                        engine = statusEnv.engine,
                        traffic = statusEnv.traffic,
                        shieldsStats = statusEnv.shields,
                        warpEndpoint = "${cfg.warp.endpoint.address}:${cfg.warp.endpoint.port}",
                        editingNodeIndex = if (cfg.nodes.isNotEmpty()) 0 else -1
                    )
                }
            } catch (ex: Exception) {
                _uiState.update {
                    it.copy(
                        isReady = true,
                        errorMessage = "核心初始化失敗：${ex.message}",
                        statusBanner = "離線模式"
                    )
                }
            }
        }
    }

    fun applyLiveEngineStatus(status: EngineStatus) {
        _uiState.update { it.copy(engine = status, isBusy = false) }
    }

    fun applyLiveTraffic(traffic: TrafficStats) {
        _uiState.update { st ->
            val updated = (st.trafficHistory + TrafficSample(
                uploadBps = traffic.uploadBytesPerSec.toDouble(),
                downloadBps = traffic.downloadBytesPerSec.toDouble()
            )).takeLast(36)
            val nextEngine = if (st.engine.running && traffic.uptimeSec > 0) {
                st.engine.copy(uptimeSec = traffic.uptimeSec)
            } else st.engine
            st.copy(engine = nextEngine, traffic = traffic, trafficHistory = updated)
        }
    }

    fun applyLiveShieldsPulse(event: BlockedEvent, stats: ShieldsStatsSnapshot) {
        _uiState.update { st ->
            st.copy(
                shieldsStats = stats,
                shieldsPulseTick = st.shieldsPulseTick + 1,
                lastBlockedDomain = "${event.domain} (${event.network.uppercase()})"
            )
        }
    }

    fun applyServiceError(message: String?) {
        if (!message.isNullOrBlank()) {
            _uiState.update { it.copy(errorMessage = message, isBusy = false) }
        }
    }

    fun dismissError() {
        _uiState.update { it.copy(errorMessage = null) }
    }

    fun toggleVpnConnection() {
        if (_uiState.value.isBusy) return
        val currentlyRunning = _uiState.value.engine.running
        _uiState.update {
            it.copy(
                isBusy = true,
                errorMessage = null,
                statusBanner = if (currentlyRunning) "正在中斷連線…" else "正在啟動 VpnService 與 WARP 核心…"
            )
        }
        if (currentlyRunning) {
            onStopVpnRequested()
        } else {
            onStartVpnRequested()
        }
    }

    fun selectOutbound(groupTag: String, outboundTag: String) {
        scope.launch {
            try {
                if (_uiState.value.engine.running) {
                    val res = core.selectOutbound(groupTag, outboundTag)
                    _uiState.update {
                        it.copy(
                            engine = res.status,
                            statusBanner = "已毫秒熱切換 → ${Formatters.formatOutboundLabel(outboundTag)}（${
                                String.format("%.2f", res.switchMicrosec / 1000.0)
                            } ms · 不斷流）",
                            errorMessage = null
                        )
                    }
                } else {
                    configStore.commitVisualChange(ConfigOrigin.QUICK_ACTION) { cfg ->
                        val groups = cfg.groups.map { g ->
                            if (g.tag == groupTag) g.copy(selected = outboundTag) else g
                        }
                        val meta = if (groupTag == cfg.meta.selectedGroup) {
                            cfg.meta.copy(selectedNodeId = outboundTag)
                        } else cfg.meta
                        cfg.copy(meta = meta, groups = groups)
                    }
                    val saved = core.saveConfig(configStore.currentConfig, reload = false)
                    configStore.markSaved(saved)
                    _uiState.update {
                        it.copy(
                            engine = it.engine.copy(selectedOutbound = outboundTag),
                            statusBanner = "已預選出口：${Formatters.formatOutboundLabel(outboundTag)}"
                        )
                    }
                }
            } catch (ex: Exception) {
                _uiState.update { it.copy(errorMessage = "熱切換失敗：${ex.message}") }
            }
        }
    }

    fun setConnectionMode(mode: String, chainWarp: Boolean? = null) {
        val wantsCustom = mode == VPangNConstants.MODE_CUSTOM || mode == VPangNConstants.MODE_CHAIN_WARP || chainWarp == true
        if (wantsCustom && configStore.currentConfig.nodes.isEmpty()) {
            _uiState.update {
                it.copy(errorMessage = "尚未匯入任何自訂節點：請先至「節點庫」匯入節點連結或訂閱後再切換。")
            }
            return
        }
        scope.launch {
            try {
                configStore.commitVisualChange(ConfigOrigin.QUICK_ACTION) { cfg ->
                    val chainOn = chainWarp ?: (mode == VPangNConstants.MODE_CHAIN_WARP)
                    val warpEnabled = if (mode == VPangNConstants.MODE_WARP) true else cfg.warp.enabled
                    cfg.copy(
                        meta = cfg.meta.copy(activeMode = mode),
                        warp = cfg.warp.copy(
                            enabled = warpEnabled,
                            chainDetour = cfg.warp.chainDetour.copy(enabled = chainOn)
                        )
                    )
                }
                val saved = core.saveConfig(configStore.currentConfig, reload = _uiState.value.engine.running)
                configStore.markSaved(saved)
                val env = core.getStatus()
                _uiState.update {
                    it.copy(
                        engine = env.engine,
                        statusBanner = "已切換模式：$mode",
                        errorMessage = null
                    )
                }
            } catch (ex: Exception) {
                _uiState.update { it.copy(errorMessage = "切換模式失敗：${ex.message}") }
            }
        }
    }

    fun setShieldsLevel(level: String, blockQuic: Boolean? = null) {
        scope.launch {
            try {
                val quic = blockQuic ?: configStore.currentConfig.shields.blockQuicForAds
                val status = core.setShieldsLevel(level, quic)
                val refreshedCfg = core.getConfig()
                configStore.loadFromCore(refreshedCfg)
                _uiState.update {
                    it.copy(
                        engine = status,
                        statusBanner = "VPangN Shields 已切換為 ${Formatters.formatShieldsTier(level)}",
                        errorMessage = null
                    )
                }
            } catch (ex: Exception) {
                _uiState.update { it.copy(errorMessage = "護盾設定失敗：${ex.message}") }
            }
        }
    }

    fun importNodesFromText(text: String) {
        if (text.isBlank()) return
        scope.launch {
            try {
                val res = core.importUri(text.trim(), addToConfig = true)
                val cfg = core.getConfig()
                configStore.loadFromCore(cfg)
                _uiState.update {
                    it.copy(
                        statusBanner = "已匯入 ${res.count} 個節點",
                        editingNodeIndex = if (cfg.nodes.isNotEmpty() && it.editingNodeIndex < 0) 0 else it.editingNodeIndex,
                        errorMessage = null
                    )
                }
            } catch (ex: Exception) {
                _uiState.update { it.copy(errorMessage = "匯入節點失敗：${ex.message}") }
            }
        }
    }

    fun importSubscription(url: String, name: String) {
        if (url.isBlank()) return
        scope.launch {
            try {
                core.importSubscription(url.trim(), name.ifBlank { "訂閱來源" }, addToConfig = true)
                val cfg = core.getConfig()
                configStore.loadFromCore(cfg)
                _uiState.update {
                    it.copy(statusBanner = "訂閱同步完成，目前共 ${cfg.nodes.size} 個節點", errorMessage = null)
                }
            } catch (ex: Exception) {
                _uiState.update { it.copy(errorMessage = "拉取訂閱失敗：${ex.message}") }
            }
        }
    }

    fun pingAllNodes() {
        scope.launch {
            try {
                _uiState.update { it.copy(statusBanner = "正在批次測速所有節點…") }
                val res = core.pingNodes(emptyList(), 3000)
                val byTag = res.results.associateBy { it.tag }
                configStore.commitVisualChange(ConfigOrigin.QUICK_ACTION) { cfg ->
                    cfg.copy(
                        nodes = cfg.nodes.map { n ->
                            val r = byTag[n.tag]
                            if (r != null) n.copy(lastLatencyMs = if (r.reachable) r.latencyMs else -1) else n
                        }
                    )
                }
                _uiState.update { it.copy(statusBanner = "完成 ${res.results.size} 個節點測速") }
            } catch (ex: Exception) {
                _uiState.update { it.copy(errorMessage = "批次測速失敗：${ex.message}") }
            }
        }
    }

    fun registerWarp() {
        scope.launch {
            try {
                _uiState.update { it.copy(statusBanner = "正在註冊／載入 Cloudflare WARP 金鑰…") }
                val res = core.registerWarp()
                _uiState.update {
                    it.copy(
                        warpStatus = if (res.newlyRegistered) "已自動註冊 (${res.ipv4})" else "已載入本機加密金鑰 (${res.ipv4})",
                        warpEndpoint = "${res.endpointHost}:${res.endpointPort}",
                        statusBanner = "WARP 金鑰就緒",
                        errorMessage = null
                    )
                }
            } catch (ex: Exception) {
                _uiState.update { it.copy(errorMessage = "WARP 註冊失敗：${ex.message}") }
            }
        }
    }

    fun scanWarpEndpoints() {
        scope.launch {
            try {
                _uiState.update { it.copy(statusBanner = "正在掃描最快 WARP Anycast 端點…") }
                val res = core.scanWarpEndpoints(16, applyBest = true)
                val refreshedCfg = core.getConfig()
                configStore.loadFromCore(refreshedCfg)
                val best = res.best
                _uiState.update {
                    if (best != null) {
                        it.copy(
                            warpEndpoint = "${best.ip}:${best.port}",
                            warpLatency = "${best.latencyMs} ms",
                            statusBanner = "已挑選最快 WARP 端點：${best.ip}:${best.port} (${best.latencyMs} ms)"
                        )
                    } else {
                        it.copy(warpLatency = "無可達端點", statusBanner = "未掃描到可達端點")
                    }
                }
            } catch (ex: Exception) {
                _uiState.update { it.copy(errorMessage = "WARP 掃描失敗：${ex.message}") }
            }
        }
    }

    fun convertQuantumultXRule(tag: String, name: String, content: String) {
        if (tag.isBlank() || content.isBlank()) return
        scope.launch {
            try {
                val res = core.convertQuantumultX(tag.trim(), name.ifBlank { tag.trim() }, content)
                val cfg = core.getConfig()
                configStore.loadFromCore(cfg)
                _uiState.update {
                    it.copy(
                        statusBanner = "已編譯 Quantumult X 規則「$tag」為 .srs（${res.parsed.totalCount} 條）",
                        errorMessage = null
                    )
                }
            } catch (ex: Exception) {
                _uiState.update { it.copy(errorMessage = "規則編譯失敗：${ex.message}") }
            }
        }
    }

    fun updateRuleTestInput(input: String) {
        _uiState.update { it.copy(ruleTestInput = input) }
    }

    fun runRuleMatchTest() {
        val query = _uiState.value.ruleTestInput.trim()
        if (query.isBlank()) return
        scope.launch {
            try {
                val result = core.testRuleMatch(query)
                _uiState.update { it.copy(ruleTestResult = result, errorMessage = null) }
            } catch (ex: Exception) {
                _uiState.update { it.copy(errorMessage = "規則測試失敗：${ex.message}") }
            }
        }
    }

    // --- Three-Layer Editor Operations ---

    fun selectEditingNode(index: Int) {
        _uiState.update { it.copy(editingNodeIndex = index, nodeTestResult = "") }
    }

    fun addDraftNode() {
        val nextNum = configStore.currentConfig.nodes.size + 1
        val draft = NodeConfig(
            id = UUID.randomUUID().toString(),
            tag = "新節點-$nextNum",
            type = "vless",
            server = "example.com",
            port = 443,
            enabled = true,
            auth = NodeAuthConfig(uuid = UUID.randomUUID().toString(), flow = "xtls-rprx-vision"),
            transport = NodeTransportConfig(type = "tcp"),
            tls = NodeTlsConfig(enabled = true, serverName = "www.microsoft.com", utlsFingerprint = "chrome")
        )
        configStore.commitVisualChange(ConfigOrigin.NODE_FORM) { cfg ->
            cfg.copy(nodes = cfg.nodes + draft)
        }
        _uiState.update { it.copy(editingNodeIndex = configStore.currentConfig.nodes.lastIndex) }
        validateRawJsonWithCore()
    }

    fun updateEditingNode(transform: (NodeConfig) -> NodeConfig) {
        val idx = _uiState.value.editingNodeIndex
        val list = configStore.currentConfig.nodes
        if (idx !in list.indices) return
        configStore.commitVisualChange(ConfigOrigin.NODE_FORM) { cfg ->
            cfg.copy(nodes = cfg.nodes.mapIndexed { i, n -> if (i == idx) transform(n) else n })
        }
    }

    fun deleteEditingNode() {
        val idx = _uiState.value.editingNodeIndex
        val list = configStore.currentConfig.nodes
        if (idx !in list.indices) return
        configStore.commitVisualChange(ConfigOrigin.NODE_FORM) { cfg ->
            cfg.copy(nodes = cfg.nodes.filterIndexed { i, _ -> i != idx })
        }
        _uiState.update {
            it.copy(editingNodeIndex = if (configStore.currentConfig.nodes.isNotEmpty()) 0 else -1)
        }
    }

    fun testEditingNodeConnectivity() {
        val idx = _uiState.value.editingNodeIndex
        val node = configStore.currentConfig.nodes.getOrNull(idx) ?: return
        scope.launch {
            _uiState.update { it.copy(nodeTestResult = "測試中…") }
            try {
                if (configState.value.isDirty) {
                    val saved = core.saveConfig(configStore.currentConfig, reload = false)
                    configStore.markSaved(saved)
                }
                val res = core.pingNodes(listOf(node.tag), 3000).results.firstOrNull()
                _uiState.update {
                    it.copy(
                        nodeTestResult = if (res?.reachable == true) "✅ 連通正常：${res.latencyMs} ms"
                        else "❌ 無法連線：${res?.error?.ifBlank { "逾時" } ?: "逾時"}"
                    )
                }
            } catch (ex: Exception) {
                _uiState.update { it.copy(nodeTestResult = "❌ 測試失敗：${ex.message}") }
            }
        }
    }

    fun applyRawJsonEdit(raw: String) {
        val ok = configStore.applyRawJson(raw)
        if (ok) {
            validateRawJsonWithCore()
        }
    }

    fun validateRawJsonWithCore() {
        scope.launch {
            try {
                val res = core.validateConfig(configStore.rawJson)
                configStore.updateValidation(res)
            } catch (_: Exception) {
                // Local parse errors already surfaced
            }
        }
    }

    fun saveAndApplyConfig() {
        scope.launch {
            try {
                val saved = core.saveConfig(configStore.currentConfig, reload = _uiState.value.engine.running)
                configStore.markSaved(saved)
                _uiState.update {
                    it.copy(
                        statusBanner = if (it.engine.running) "設定已儲存並熱重載生效" else "設定已儲存",
                        errorMessage = null
                    )
                }
            } catch (ex: Exception) {
                _uiState.update { it.copy(errorMessage = "儲存失敗：${ex.message}") }
            }
        }
    }

    // --- Per-App VPN & Theme Settings ---

    fun refreshInstalledApps() {
        val showSys = _uiState.value.perAppPolicy.showSystemApps
        val apps = loadAppsProvider(showSys)
        _uiState.update { it.copy(installedApps = apps) }
    }

    fun setPerAppMode(mode: PerAppMode) {
        val next = _uiState.value.perAppPolicy.copy(mode = mode)
        onSavePerAppPolicy(next)
        _uiState.update { it.copy(perAppPolicy = next, statusBanner = "分應用策略已更新（重連後套用）") }
    }

    fun togglePerAppPackage(packageName: String) {
        val cur = _uiState.value.perAppPolicy
        val nextSet = if (packageName in cur.selectedPackages) {
            cur.selectedPackages - packageName
        } else {
            cur.selectedPackages + packageName
        }
        val next = cur.copy(selectedPackages = nextSet)
        onSavePerAppPolicy(next)
        _uiState.update { it.copy(perAppPolicy = next) }
    }

    fun setShowSystemApps(show: Boolean) {
        val next = _uiState.value.perAppPolicy.copy(showSystemApps = show)
        onSavePerAppPolicy(next)
        _uiState.update { it.copy(perAppPolicy = next, installedApps = loadAppsProvider(show)) }
    }

    fun setDynamicColor(enabled: Boolean) {
        _uiState.update { it.copy(dynamicColorEnabled = enabled) }
    }

    fun setThemeMode(mode: AppThemeMode) {
        _uiState.update { it.copy(themeMode = mode) }
    }

    fun toggleLabsHttpsRewrite(enabled: Boolean) {
        scope.launch {
            try {
                configStore.commitVisualChange(ConfigOrigin.QUICK_ACTION) { cfg ->
                    cfg.copy(labs = cfg.labs.copy(httpsRewrite = cfg.labs.httpsRewrite.copy(enabled = enabled)))
                }
                val saved = core.saveConfig(configStore.currentConfig, reload = false)
                configStore.markSaved(saved)
                _uiState.update {
                    it.copy(
                        statusBanner = if (enabled) "實驗室 HTTPS 重寫已啟用" else "實驗室 HTTPS 重寫已關閉",
                        errorMessage = null
                    )
                }
            } catch (ex: Exception) {
                _uiState.update { it.copy(errorMessage = "儲存實驗室設定失敗：${ex.message}") }
            }
        }
    }
}
