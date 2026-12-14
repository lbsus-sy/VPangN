package io.vpangn.app.viewmodel

import io.vpangn.app.data.BidirectionalConfigState
import io.vpangn.app.data.BidirectionalConfigStore
import io.vpangn.app.data.ConfigOrigin
import io.vpangn.app.data.CoreBridgeInterface
import io.vpangn.app.data.Formatters
import io.vpangn.app.data.InstalledAppItem
import io.vpangn.app.data.PerAppMode
import io.vpangn.app.data.PerAppPolicy
import io.vpangn.app.data.models.ActiveConnectionInfoDto
import io.vpangn.app.data.models.BlockedEvent
import io.vpangn.app.data.models.EngineStatus
import io.vpangn.app.data.models.ExitIPCheckResult
import io.vpangn.app.data.models.ExportNodeUriResponse
import io.vpangn.app.data.models.LogEntryDto
import io.vpangn.app.data.models.NodeAuthConfig
import io.vpangn.app.data.models.NodeConfig
import io.vpangn.app.data.models.NodeTlsConfig
import io.vpangn.app.data.models.NodeTransportConfig
import io.vpangn.app.data.models.RuleMatchResult
import io.vpangn.app.data.models.ShieldsStatsSnapshot
import io.vpangn.app.data.models.SubscriptionConfig
import io.vpangn.app.data.models.TrafficStats
import io.vpangn.app.data.models.UpdateInfo
import io.vpangn.app.data.models.VPangNConfig
import io.vpangn.app.data.models.VPangNConstants
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import java.util.UUID

data class TrafficSample(val uploadBps: Double, val downloadBps: Double)

enum class AppThemeMode { SYSTEM, DARK, LIGHT }

data class VPangNUiState(
    val isReady: Boolean = false,
    val isBusy: Boolean = false,
    val isTestingNodes: Boolean = false,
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
    val exitIpSummary: String = "點擊檢測真實出口 IP 與 WARP 狀態",
    val lastExitIpCheck: ExitIPCheckResult? = null,
    val activeRealDelayMs: Int = 0,
    val activeRealDelayDisplay: String = "-- ms",
    val isRefreshingActiveDelay: Boolean = false,
    val activeDelayUpdatedAt: String = "連線後每 60 秒自動刷新",
    val isUpdatingShields: Boolean = false,
    val logs: List<LogEntryDto> = emptyList(),
    val activeConnections: List<ActiveConnectionInfoDto> = emptyList(),
    val shareNodePreview: ExportNodeUriResponse? = null,
    val ruleTestInput: String = "https://api.openai.com/v1/chat",
    val ruleTestResult: RuleMatchResult? = null,
    val editingNodeIndex: Int = -1,
    val nodeTestResult: String = "",
    val perAppPolicy: PerAppPolicy = PerAppPolicy(),
    val installedApps: List<InstalledAppItem> = emptyList(),
    val dynamicColorEnabled: Boolean = true,
    val themeMode: AppThemeMode = AppThemeMode.SYSTEM,
    val isCheckingUpdate: Boolean = false,
    val isDownloadingUpdate: Boolean = false,
    val updateDownloadProgress: Float = 0f,
    val updateStatusSummary: String = "啟動時自動偵測新版 APK（安裝後自動刪除，零空間浪費）",
    val availableUpdate: UpdateInfo? = null,
    val updateBannerDismissed: Boolean = false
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
    private val currentAppVersion: String = "1.4.0",
    private val onDownloadAndInstallApk: (suspend (UpdateInfo, (Long, Long) -> Unit) -> Unit)? = null,
    private val onCleanupUpdateCache: () -> Pair<Int, Long> = { 0 to 0L },
    private val scope: CoroutineScope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
) {
    val configStore = BidirectionalConfigStore()
    val configState: StateFlow<BidirectionalConfigState> = configStore.state

    private val _uiState = MutableStateFlow(VPangNUiState(perAppPolicy = initialPerAppPolicy))
    val uiState: StateFlow<VPangNUiState> = _uiState.asStateFlow()
    private var autoRefreshJob: Job? = null

    fun startAutoRefreshLoop() {
        autoRefreshJob?.cancel()
        autoRefreshJob = scope.launch {
            while (isActive) {
                delay(60_000L)
                if (_uiState.value.engine.running) {
                    refreshActiveDelay()
                }
            }
        }
    }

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
                // Silently check GitHub Releases for newer Android APK after startup settles
                scope.launch {
                    delay(4_000L)
                    checkForUpdates(silent = true)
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
        val wasRunning = _uiState.value.engine.running
        _uiState.update { st ->
            if (!status.running) {
                st.copy(
                    engine = status,
                    isBusy = false,
                    activeRealDelayMs = 0,
                    activeRealDelayDisplay = "-- ms",
                    activeDelayUpdatedAt = "連線後每 60 秒自動刷新"
                )
            } else {
                st.copy(engine = status, isBusy = false)
            }
        }
        if (!wasRunning && status.running) {
            refreshActiveDelay()
        }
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

    fun applyLiveLog(entry: LogEntryDto) {
        _uiState.update { st ->
            st.copy(logs = (st.logs + entry).takeLast(200))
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

    private fun inferActiveModeForOutbound(outboundTag: String): String = when (outboundTag) {
        VPangNConstants.TAG_WARP_BUILTIN -> VPangNConstants.MODE_WARP
        VPangNConstants.TAG_WARP_CHAIN -> VPangNConstants.MODE_CHAIN_WARP
        else -> VPangNConstants.MODE_CUSTOM
    }

    private fun resolveBestCustomOutbound(cfg: VPangNConfig, currentSelected: String): String {
        fun isCustomTag(tag: String): Boolean {
            if (tag.isBlank()) return false
            if (tag == VPangNConstants.TAG_WARP_BUILTIN ||
                tag == VPangNConstants.TAG_WARP_CHAIN ||
                tag == VPangNConstants.TAG_DIRECT ||
                tag == VPangNConstants.TAG_REJECT
            ) return false
            if (tag == VPangNConstants.TAG_AUTO_URLTEST) return cfg.nodes.count { it.enabled } > 1
            if (tag.startsWith("sub-auto-", ignoreCase = true)) {
                return cfg.subscriptions.any { it.nodeCount > 0 && it.resolvedAutoGroupTag.equals(tag, ignoreCase = true) }
            }
            return cfg.nodes.any { it.enabled && it.tag.equals(tag, ignoreCase = true) }
        }

        if (isCustomTag(currentSelected)) return currentSelected
        cfg.subscriptions.firstOrNull { it.nodeCount > 0 }?.let { return it.resolvedAutoGroupTag }
        if (cfg.nodes.count { it.enabled } > 1) return VPangNConstants.TAG_AUTO_URLTEST
        return cfg.nodes.firstOrNull { it.enabled }?.tag ?: VPangNConstants.TAG_WARP_BUILTIN
    }

    fun selectOutbound(groupTag: String, outboundTag: String) {
        scope.launch {
            try {
                if (_uiState.value.engine.running) {
                    val res = core.selectOutbound(groupTag, outboundTag)
                    if (groupTag == VPangNConstants.TAG_PROXY_SELECT) {
                        val inferred = inferActiveModeForOutbound(outboundTag)
                        configStore.commitVisualChange(ConfigOrigin.QUICK_ACTION) { cfg ->
                            val groups = cfg.groups.map { g -> if (g.tag == groupTag) g.copy(selected = outboundTag) else g }
                            cfg.copy(
                                meta = cfg.meta.copy(activeMode = inferred, selectedNodeId = outboundTag),
                                groups = groups
                            )
                        }
                        val saved = core.saveConfig(configStore.currentConfig, reload = false)
                        configStore.markSaved(saved)
                    }
                    _uiState.update {
                        it.copy(
                            engine = res.status.copy(
                                activeMode = if (groupTag == VPangNConstants.TAG_PROXY_SELECT) inferActiveModeForOutbound(outboundTag) else res.status.activeMode
                            ),
                            statusBanner = "已毫秒熱切換 → ${Formatters.formatOutboundLabel(outboundTag)}（${
                                String.format("%.2f", res.switchMicrosec / 1000.0)
                            } ms · 不斷流）",
                            errorMessage = null
                        )
                    }
                    if (groupTag == VPangNConstants.TAG_PROXY_SELECT) {
                        refreshActiveDelay()
                    }
                } else {
                    val inferred = inferActiveModeForOutbound(outboundTag)
                    configStore.commitVisualChange(ConfigOrigin.QUICK_ACTION) { cfg ->
                        val groups = cfg.groups.map { g ->
                            if (g.tag == groupTag) g.copy(selected = outboundTag) else g
                        }
                        val meta = if (groupTag == cfg.meta.selectedGroup) {
                            cfg.meta.copy(activeMode = inferred, selectedNodeId = outboundTag)
                        } else cfg.meta
                        cfg.copy(meta = meta, groups = groups)
                    }
                    val saved = core.saveConfig(configStore.currentConfig, reload = false)
                    configStore.markSaved(saved)
                    _uiState.update {
                        it.copy(
                            engine = it.engine.copy(
                                selectedOutbound = outboundTag,
                                activeMode = if (groupTag == VPangNConstants.TAG_PROXY_SELECT) inferred else it.engine.activeMode
                            ),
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
        // Respect explicit chainWarp == false when turning OFF the Chain Detour switch!
        val wantsChain = chainWarp ?: (mode == VPangNConstants.MODE_CHAIN_WARP)
        val effectiveMode = if (wantsChain) {
            VPangNConstants.MODE_CHAIN_WARP
        } else if (mode == VPangNConstants.MODE_CHAIN_WARP) {
            if (configStore.currentConfig.nodes.any { it.enabled }) VPangNConstants.MODE_CUSTOM else VPangNConstants.MODE_WARP
        } else {
            mode
        }
        val wantsCustom = effectiveMode == VPangNConstants.MODE_CUSTOM || wantsChain
        if (wantsCustom && configStore.currentConfig.nodes.none { it.enabled }) {
            _uiState.update {
                it.copy(errorMessage = "尚未匯入任何自訂節點：請先至「節點庫」匯入節點連結或訂閱後再切換。")
            }
            return
        }
        val prevChainEnabled = configStore.currentConfig.warp.chainDetour.enabled
        val prevUpstream = configStore.currentConfig.warp.chainDetour.upstreamTag
        val currentSelected = _uiState.value.engine.selectedOutbound.ifBlank {
            configStore.currentConfig.groups.firstOrNull { it.tag == VPangNConstants.TAG_PROXY_SELECT }?.selected ?: ""
        }

        scope.launch {
            try {
                var targetOutbound = VPangNConstants.TAG_WARP_BUILTIN
                var needsReload = false
                configStore.commitVisualChange(ConfigOrigin.QUICK_ACTION) { cfg ->
                    val nextWarp = when (effectiveMode) {
                        VPangNConstants.MODE_WARP -> {
                            targetOutbound = VPangNConstants.TAG_WARP_BUILTIN
                            cfg.warp.copy(enabled = true, chainDetour = cfg.warp.chainDetour.copy(enabled = false))
                        }
                        VPangNConstants.MODE_CHAIN_WARP -> {
                            targetOutbound = VPangNConstants.TAG_WARP_CHAIN
                            val upstream = resolveBestCustomOutbound(cfg, currentSelected)
                            val concreteUpstream = cfg.nodes.firstOrNull { it.enabled && it.tag.equals(upstream, ignoreCase = true) }?.tag
                                ?: cfg.nodes.firstOrNull { it.enabled }?.tag
                                ?: upstream
                            cfg.warp.copy(
                                enabled = true,
                                chainDetour = cfg.warp.chainDetour.copy(enabled = true, upstreamTag = concreteUpstream)
                            )
                        }
                        else -> {
                            targetOutbound = resolveBestCustomOutbound(cfg, currentSelected)
                            cfg.warp.copy(chainDetour = cfg.warp.chainDetour.copy(enabled = false))
                        }
                    }
                    needsReload = nextWarp.chainDetour.enabled != prevChainEnabled ||
                        (nextWarp.chainDetour.enabled && nextWarp.chainDetour.upstreamTag != prevUpstream)
                    val updatedGroups = cfg.groups.map { g ->
                        if (g.tag == VPangNConstants.TAG_PROXY_SELECT) g.copy(selected = targetOutbound) else g
                    }
                    cfg.copy(
                        meta = cfg.meta.copy(activeMode = effectiveMode, selectedNodeId = targetOutbound),
                        warp = nextWarp,
                        groups = updatedGroups
                    )
                }

                val isRunning = _uiState.value.engine.running
                val modeLabel = when (effectiveMode) {
                    VPangNConstants.MODE_WARP -> "內建 WARP"
                    VPangNConstants.MODE_CHAIN_WARP -> "自訂節點 + WARP 鏈式落地"
                    else -> "自訂節點（${Formatters.formatOutboundLabel(targetOutbound)}）"
                }

                if (isRunning && !needsReload) {
                    val saved = core.saveConfig(configStore.currentConfig, reload = false)
                    configStore.markSaved(saved)
                    val res = core.selectOutbound(VPangNConstants.TAG_PROXY_SELECT, targetOutbound)
                    _uiState.update {
                        it.copy(
                            engine = res.status.copy(activeMode = effectiveMode, selectedOutbound = targetOutbound),
                            statusBanner = "已切換至 $modeLabel（${String.format("%.2f", res.switchMicrosec / 1000.0)} ms · 不斷流）",
                            errorMessage = null
                        )
                    }
                    refreshActiveDelay()
                } else {
                    val saved = core.saveConfig(configStore.currentConfig, reload = isRunning)
                    configStore.markSaved(saved)
                    val env = core.getStatus()
                    _uiState.update {
                        it.copy(
                            engine = env.engine.copy(activeMode = effectiveMode, selectedOutbound = targetOutbound),
                            statusBanner = "已切換至 $modeLabel",
                            errorMessage = null
                        )
                    }
                    if (isRunning) refreshActiveDelay()
                }
            } catch (ex: Exception) {
                _uiState.update { it.copy(errorMessage = "切換模式失敗：${ex.message}") }
            }
        }
    }

    fun setDisconnectOnExit(enabled: Boolean) {
        scope.launch {
            try {
                configStore.commitVisualChange(ConfigOrigin.QUICK_ACTION) { cfg ->
                    cfg.copy(meta = cfg.meta.copy(disconnectOnExit = enabled))
                }
                val saved = core.saveConfig(configStore.currentConfig, reload = false)
                configStore.markSaved(saved)
                _uiState.update {
                    it.copy(
                        statusBanner = if (enabled) "已開啟：退出應用程式時自動斷開 VPN" else "已關閉：退出介面後背景 VPN 將維持運行",
                        errorMessage = null
                    )
                }
            } catch (ex: Exception) {
                _uiState.update { it.copy(errorMessage = "儲存設定失敗：${ex.message}") }
            }
        }
    }

    fun clearCache() {
        scope.launch {
            _uiState.update { it.copy(isBusy = true, errorMessage = null, statusBanner = "正在清除快取、規則集與重設狀態…") }
            try {
                val (apkRemoved, apkFreed) = onCleanupUpdateCache()
                val res = core.clearCache()
                if (res.wasRunning) {
                    onStopVpnRequested()
                }
                val cfg = core.getConfig()
                configStore.loadFromCore(cfg)
                val totalRemoved = res.removedFiles + apkRemoved
                val totalFreed = res.freedBytes + apkFreed
                _uiState.update {
                    it.copy(
                        engine = res.status,
                        logs = emptyList(),
                        activeRealDelayMs = 0,
                        activeRealDelayDisplay = "-- ms",
                        isBusy = false,
                        statusBanner = "快取已清除（移除 $totalRemoved 個快取檔，釋放 ${Formatters.formatBytes(totalFreed)}）",
                        errorMessage = null
                    )
                }
            } catch (ex: Exception) {
                _uiState.update { it.copy(isBusy = false, errorMessage = "清除快取失敗：${ex.message}") }
            }
        }
    }

    fun dismissUpdateBanner() {
        _uiState.update { it.copy(updateBannerDismissed = true) }
    }

    fun checkForUpdates(silent: Boolean = false) {
        if (_uiState.value.isCheckingUpdate) return
        scope.launch {
            _uiState.update {
                it.copy(
                    isCheckingUpdate = true,
                    updateStatusSummary = if (silent) it.updateStatusSummary else "正在向 GitHub Releases 檢查新版 APK…"
                )
            }
            try {
                val info = core.checkUpdate(currentAppVersion)
                val sizeLabel = if (info.assetSizeBytes > 0) "（${Formatters.formatBytes(info.assetSizeBytes)}）" else ""
                _uiState.update {
                    it.copy(
                        isCheckingUpdate = false,
                        availableUpdate = info,
                        updateBannerDismissed = if (silent) it.updateBannerDismissed else false,
                        updateStatusSummary = if (info.hasUpdate) {
                            "發現新版本 v${info.latestVersion}$sizeLabel！下載安裝後將於下次啟動自動刪除安裝檔"
                        } else {
                            "目前已是最新版本 v${info.currentVersion.ifBlank { currentAppVersion }}"
                        },
                        statusBanner = if (!silent && info.hasUpdate) "發現新版 VPangN v${info.latestVersion}" else if (!silent) "目前已是最新版本" else it.statusBanner,
                        errorMessage = if (silent) it.errorMessage else null
                    )
                }
            } catch (ex: Exception) {
                _uiState.update {
                    it.copy(
                        isCheckingUpdate = false,
                        updateStatusSummary = if (silent) it.updateStatusSummary else "檢查更新失敗：${ex.message}",
                        errorMessage = if (silent) it.errorMessage else "檢查更新失敗：${ex.message}"
                    )
                }
            }
        }
    }

    fun downloadAndInstallUpdate() {
        val info = _uiState.value.availableUpdate ?: return
        if (!info.hasUpdate || _uiState.value.isDownloadingUpdate) return
        val installer = onDownloadAndInstallApk ?: return

        scope.launch {
            _uiState.update {
                it.copy(
                    isDownloadingUpdate = true,
                    updateDownloadProgress = 0f,
                    updateStatusSummary = "正在下載 v${info.latestVersion} APK（驗證 SHA-256）…",
                    errorMessage = null
                )
            }
            try {
                installer(info) { downloaded, total ->
                    val pct = if (total > 0) (downloaded.toFloat() / total.toFloat()).coerceIn(0f, 1f) else 0f
                    _uiState.update {
                        it.copy(
                            updateDownloadProgress = pct,
                            updateStatusSummary = if (total > 0) {
                                "下載 v${info.latestVersion}：${(pct * 100).toInt()}%（${Formatters.formatBytes(downloaded)} / ${Formatters.formatBytes(total)}）"
                            } else {
                                "下載 v${info.latestVersion}：${Formatters.formatBytes(downloaded)}"
                            }
                        )
                    }
                }
                _uiState.update {
                    it.copy(
                        isDownloadingUpdate = false,
                        updateDownloadProgress = 1f,
                        updateStatusSummary = "SHA-256 校驗通過，已開啟系統安裝程式（下次啟動自動清除暫存 APK）",
                        statusBanner = "請確認安裝新版 VPangN v${info.latestVersion}"
                    )
                }
            } catch (ex: Exception) {
                onCleanupUpdateCache()
                _uiState.update {
                    it.copy(
                        isDownloadingUpdate = false,
                        updateDownloadProgress = 0f,
                        updateStatusSummary = "下載更新失敗（已自動清理暫存檔）：${ex.message}",
                        errorMessage = "下載更新失敗：${ex.message}"
                    )
                }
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
                _uiState.update { it.copy(statusBanner = "正在同步訂閱（支援 Base64 / Clash YAML / sing-box）…") }
                val res = core.importSubscription(url.trim(), name.trim(), addToConfig = true)
                val cfg = core.getConfig()
                val env = core.getStatus()
                configStore.loadFromCore(cfg)
                val title = res.subscription?.name?.ifBlank { name } ?: name.ifBlank { "訂閱來源" }
                _uiState.update {
                    it.copy(
                        engine = env.engine,
                        statusBanner = "訂閱「$title」已匯入 ${res.nodes.size} 個節點並建立自動最快群組",
                        errorMessage = null
                    )
                }
                if (res.subscription != null && res.nodes.isNotEmpty()) {
                    testNodes(mode = "tcping", subscriptionId = res.subscription.id)
                }
            } catch (ex: Exception) {
                _uiState.update { it.copy(errorMessage = "拉取訂閱失敗：${ex.message}") }
            }
        }
    }

    fun updateSubscription(subscriptionId: String) {
        scope.launch {
            try {
                _uiState.update { it.copy(statusBanner = "正在更新訂閱與流量資訊…") }
                val res = core.updateSubscription(subscriptionId)
                val cfg = core.getConfig()
                configStore.loadFromCore(cfg)
                _uiState.update {
                    it.copy(
                        statusBanner = "訂閱「${res.subscription?.name ?: ""}」已更新（${res.nodesCount} 個節點）",
                        errorMessage = null
                    )
                }
                testNodes(mode = "tcping", subscriptionId = subscriptionId)
            } catch (ex: Exception) {
                _uiState.update { it.copy(errorMessage = "更新訂閱失敗：${ex.message}") }
            }
        }
    }

    fun updateAllSubscriptions() {
        scope.launch {
            try {
                _uiState.update { it.copy(statusBanner = "正在更新全部訂閱…") }
                val res = core.updateAllSubscriptions()
                val cfg = core.getConfig()
                configStore.loadFromCore(cfg)
                _uiState.update { it.copy(statusBanner = "已同步 ${res.updated} 個訂閱來源", errorMessage = null) }
            } catch (ex: Exception) {
                _uiState.update { it.copy(errorMessage = "更新全部訂閱失敗：${ex.message}") }
            }
        }
    }

    fun deleteSubscription(subscriptionId: String) {
        scope.launch {
            try {
                val res = core.deleteSubscription(subscriptionId)
                val cfg = core.getConfig()
                val env = core.getStatus()
                configStore.loadFromCore(cfg)
                _uiState.update {
                    it.copy(
                        engine = env.engine,
                        statusBanner = "已刪除訂閱與 ${res.removedNodes} 個關聯節點",
                        errorMessage = null
                    )
                }
            } catch (ex: Exception) {
                _uiState.update { it.copy(errorMessage = "刪除訂閱失敗：${ex.message}") }
            }
        }
    }

    fun selectSubscriptionAuto(sub: SubscriptionConfig) {
        selectOutbound(VPangNConstants.TAG_PROXY_SELECT, sub.resolvedAutoGroupTag)
    }

    fun pingAllNodes() = testNodes(mode = "tcping")

    fun testNodes(
        mode: String = "tcping",
        tags: List<String> = emptyList(),
        subscriptionId: String = ""
    ) {
        scope.launch {
            _uiState.update { it.copy(isTestingNodes = true) }
            try {
                val label = when (mode) {
                    "real" -> "真連接延遲 (URLTest)"
                    "both" -> "TCPing + 真連接延遲"
                    else -> "TCPing"
                }
                _uiState.update { it.copy(statusBanner = "正在執行 $label 測速…") }
                val timeoutMs = if (mode == "tcping") 3000 else 5000
                val res = core.testNodes(tags, subscriptionId, mode, "", timeoutMs)
                val cfg = core.getConfig()
                configStore.loadFromCore(cfg)
                val ok = res.results.count { it.reachable }
                _uiState.update {
                    it.copy(
                        statusBanner = "完成 $label：$ok/${res.results.size} 個節點可用",
                        errorMessage = null
                    )
                }
            } catch (ex: Exception) {
                _uiState.update { it.copy(errorMessage = "測速失敗：${ex.message}") }
            } finally {
                _uiState.update { it.copy(isTestingNodes = false) }
            }
        }
    }

    fun speedTestNodes(
        tags: List<String> = emptyList(),
        subscriptionId: String = ""
    ) {
        scope.launch {
            _uiState.update { it.copy(isTestingNodes = true, statusBanner = "正在透過代理節點執行真實下載測速 (MB/s)…") }
            try {
                val res = core.speedTestNodes(tags, subscriptionId, "", 8000)
                val cfg = core.getConfig()
                configStore.loadFromCore(cfg)
                val best = res.results.filter { it.reachable }.maxByOrNull { it.speedMBps }
                val bestText = if (best != null) "最快 ${best.tag}: ${Formatters.formatSpeedMBps(best.speedMBps)}" else "無可用節點"
                _uiState.update {
                    it.copy(
                        statusBanner = "下載測速完成（${res.results.count { r -> r.reachable }}/${res.results.size} 可用 · $bestText）",
                        errorMessage = null
                    )
                }
            } catch (ex: Exception) {
                _uiState.update { it.copy(errorMessage = "真實下載測速失敗：${ex.message}") }
            } finally {
                _uiState.update { it.copy(isTestingNodes = false) }
            }
        }
    }

    fun sortNodes(by: String = "real_delay", subscriptionId: String = "") {
        scope.launch {
            try {
                core.sortNodes(by, subscriptionId)
                val cfg = core.getConfig()
                configStore.loadFromCore(cfg)
                _uiState.update { it.copy(statusBanner = "已依 $by 排序節點", errorMessage = null) }
            } catch (ex: Exception) {
                _uiState.update { it.copy(errorMessage = "排序失敗：${ex.message}") }
            }
        }
    }

    fun deduplicateNodes() {
        scope.launch {
            try {
                val res = core.deduplicateNodes()
                val cfg = core.getConfig()
                configStore.loadFromCore(cfg)
                _uiState.update { it.copy(statusBanner = "去重完成：移除 ${res.removed} 個重複節點，剩餘 ${res.remaining} 個", errorMessage = null) }
            } catch (ex: Exception) {
                _uiState.update { it.copy(errorMessage = "去重失敗：${ex.message}") }
            }
        }
    }

    fun pruneDeadNodes(subscriptionId: String = "") {
        scope.launch {
            try {
                val res = core.pruneDeadNodes(subscriptionId)
                val cfg = core.getConfig()
                configStore.loadFromCore(cfg)
                _uiState.update { it.copy(statusBanner = "清理完成：移除 ${res.removed} 個無效／逾時節點", errorMessage = null) }
            } catch (ex: Exception) {
                _uiState.update { it.copy(errorMessage = "清理失敗：${ex.message}") }
            }
        }
    }

    fun requestShareNode(idOrTag: String) {
        scope.launch {
            try {
                val res = core.exportNodeUri(idOrTag)
                _uiState.update { it.copy(shareNodePreview = res, errorMessage = null) }
            } catch (ex: Exception) {
                _uiState.update { it.copy(errorMessage = "匯出節點連結失敗：${ex.message}") }
            }
        }
    }

    fun dismissShareNode() {
        _uiState.update { it.copy(shareNodePreview = null) }
    }

    fun deleteNodeById(nodeId: String) {
        scope.launch {
            try {
                configStore.commitVisualChange(ConfigOrigin.QUICK_ACTION) { cfg ->
                    cfg.copy(nodes = cfg.nodes.filterNot { it.id == nodeId })
                }
                val saved = core.saveConfig(configStore.currentConfig, reload = _uiState.value.engine.running)
                configStore.markSaved(saved)
                _uiState.update { it.copy(statusBanner = "已刪除節點並同步核心", errorMessage = null) }
            } catch (ex: Exception) {
                _uiState.update { it.copy(errorMessage = "刪除節點失敗：${ex.message}") }
            }
        }
    }

    fun setRoutingMode(mode: String) {
        scope.launch {
            try {
                val res = core.setRoutingMode(mode)
                val cfg = core.getConfig()
                configStore.loadFromCore(cfg)
                _uiState.update {
                    it.copy(
                        engine = res.status,
                        statusBanner = "路由模式已切換：${Formatters.formatRoutingMode(res.routingMode)}",
                        errorMessage = null
                    )
                }
            } catch (ex: Exception) {
                _uiState.update { it.copy(errorMessage = "切換路由模式失敗：${ex.message}") }
            }
        }
    }

    fun checkExitIP() {
        scope.launch {
            _uiState.update { it.copy(exitIpSummary = "正在透過目前通道驗證出口 IP 與 WARP 狀態…") }
            try {
                val res = core.checkExitIP()
                val text = if (res.error.isNotBlank()) {
                    "出口檢測失敗：${res.error}"
                } else {
                    val warpBadge = if (res.warpStatus == "on" || res.warpStatus == "plus") "WARP ${res.warpStatus.uppercase()} ✅" else "代理 / 直連"
                    val via = if (res.viaProxy) "代理出口" else "本機直連"
                    "$via · ${res.exitIP} (${res.countryCode}/${res.colo}) · $warpBadge · ${res.latencyMs} ms"
                }
                _uiState.update { it.copy(lastExitIpCheck = res, exitIpSummary = text) }
            } catch (ex: Exception) {
                _uiState.update { it.copy(exitIpSummary = "出口檢測失敗：${ex.message}") }
            }
        }
    }

    fun refreshActiveDelay() {
        if (!_uiState.value.engine.running || _uiState.value.isRefreshingActiveDelay) return
        scope.launch {
            _uiState.update { it.copy(isRefreshingActiveDelay = true, activeRealDelayDisplay = "測速中…") }
            try {
                val res = core.checkActiveDelay()
                val timeStr = SimpleDateFormat("HH:mm:ss", Locale.getDefault()).format(Date())
                _uiState.update { st ->
                    if (!res.running) {
                        st.copy(
                            activeRealDelayMs = 0,
                            activeRealDelayDisplay = "-- ms",
                            activeDelayUpdatedAt = "尚未連線"
                        )
                    } else {
                        val ms = if (res.reachable && res.realDelayMs > 0) res.realDelayMs else -1
                        val disp = if (ms > 0) "$ms ms" else "逾時"
                        val nextEngine = if (res.resolvedOutbound.isNotBlank()) {
                            st.engine.copy(resolvedOutbound = res.resolvedOutbound)
                        } else st.engine
                        st.copy(
                            engine = nextEngine,
                            activeRealDelayMs = ms,
                            activeRealDelayDisplay = disp,
                            activeDelayUpdatedAt = "更新於 $timeStr · 每 60 秒自動刷新"
                        )
                    }
                }
            } catch (_: Exception) {
                val timeStr = SimpleDateFormat("HH:mm:ss", Locale.getDefault()).format(Date())
                _uiState.update {
                    it.copy(
                        activeRealDelayMs = -1,
                        activeRealDelayDisplay = "逾時",
                        activeDelayUpdatedAt = "刷新失敗 $timeStr"
                    )
                }
            } finally {
                _uiState.update { it.copy(isRefreshingActiveDelay = false) }
            }
        }
    }

    fun updateShieldsLists() {
        if (_uiState.value.isUpdatingShields) return
        scope.launch {
            _uiState.update {
                it.copy(
                    isUpdatingShields = true,
                    statusBanner = "正在下載最新 AdGuard DNS / OISD 去廣告規則庫…"
                )
            }
            try {
                val summary = core.updateShieldsLists()
                val cfg = core.getConfig()
                configStore.loadFromCore(cfg)
                _uiState.update {
                    it.copy(
                        statusBanner = "去廣告規則庫更新完成：共 ${summary.totalRules} 條規則已生效",
                        errorMessage = null
                    )
                }
            } catch (ex: Exception) {
                _uiState.update { it.copy(errorMessage = "更新去廣告規則庫失敗：${ex.message}") }
            } finally {
                _uiState.update { it.copy(isUpdatingShields = false) }
            }
        }
    }

    fun refreshDiagnostics() {
        scope.launch {
            runCatching {
                val logs = core.getLogs(200)
                val conns = core.getConnections()
                _uiState.update { it.copy(logs = logs, activeConnections = conns) }
            }
        }
    }

    fun clearLogs() {
        scope.launch {
            runCatching { core.clearLogs() }
            _uiState.update { it.copy(logs = emptyList()) }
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
