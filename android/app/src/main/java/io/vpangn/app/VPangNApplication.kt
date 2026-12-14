package io.vpangn.app

import android.app.Application
import io.vpangn.app.data.AndroidApkUpdater
import io.vpangn.app.data.CoreBridgeInterface
import io.vpangn.app.data.CoreEventListener
import io.vpangn.app.data.LibboxCoreBridge
import io.vpangn.app.data.models.BlockedEvent
import io.vpangn.app.data.models.EngineStatus
import io.vpangn.app.data.models.LogEntryDto
import io.vpangn.app.data.models.NetworkRecoveryEvent
import io.vpangn.app.data.models.ShieldsStatsSnapshot
import io.vpangn.app.data.models.TrafficStats
import io.vpangn.app.tile.VPangNTileService
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import java.io.File

data class LiveRuntimeSnapshot(
    val hasLiveUpdate: Boolean = false,
    val status: EngineStatus = EngineStatus(),
    val traffic: TrafficStats = TrafficStats(),
    val shieldsStats: ShieldsStatsSnapshot = ShieldsStatsSnapshot(),
    val todayBlockedAds: Long = 0L,
    val lastError: String? = null
)

/**
 * Application-scoped runtime hub coordinating the single in-process Go libbox.aar core
 * across MainActivity (Compose UI), VPangNVpnService, and VPangNTileService.
 */
class VPangNApplication : Application() {

    companion object {
        @Volatile
        lateinit var instance: VPangNApplication
            private set
    }

    @Volatile
    private var openTunDelegate: ((Int, String, String, String, Boolean) -> Int)? = null

    @Volatile
    private var protectDelegate: ((Int) -> Boolean)? = null

    @Volatile
    private var coreBridge: CoreBridgeInterface? = null
    private val coreLock = Any()

    private val _liveNotificationState = MutableStateFlow(LiveRuntimeSnapshot())
    val liveNotificationState: StateFlow<LiveRuntimeSnapshot> = _liveNotificationState.asStateFlow()

    private val _shieldsPulses = MutableSharedFlow<BlockedEvent>(extraBufferCapacity = 16)
    val shieldsPulses: SharedFlow<BlockedEvent> = _shieldsPulses.asSharedFlow()

    private val _networkRecoveries = MutableSharedFlow<NetworkRecoveryEvent>(extraBufferCapacity = 8)
    val networkRecoveries: SharedFlow<NetworkRecoveryEvent> = _networkRecoveries.asSharedFlow()

    private val _coreLogs = MutableSharedFlow<LogEntryDto>(extraBufferCapacity = 64)
    val coreLogs: SharedFlow<LogEntryDto> = _coreLogs.asSharedFlow()

    override fun onCreate() {
        super.onCreate()
        instance = this
        // Zero-waste storage hygiene: automatically remove any previously downloaded update APK on startup
        AndroidApkUpdater.cleanupUpdateCache(this)
    }

    fun attachVpnService(
        openTun: (Int, String, String, String, Boolean) -> Int,
        protectSocket: (Int) -> Boolean
    ) {
        openTunDelegate = openTun
        protectDelegate = protectSocket
    }

    fun detachVpnService() {
        openTunDelegate = null
        protectDelegate = null
    }

    fun coreOrNull(): CoreBridgeInterface? = coreBridge

    fun ensureCoreInitialized(): CoreBridgeInterface {
        coreBridge?.let { return it }
        synchronized(coreLock) {
            coreBridge?.let { return it }
            val dataDir = File(filesDir, "vpangn-core").apply { mkdirs() }.absolutePath
            val created = LibboxCoreBridge(
                dataDir = dataDir,
                openTunHandler = { mtu, ipv4, ipv6, dns, strict ->
                    val fn = openTunDelegate
                        ?: throw IllegalStateException("VPangNVpnService is not attached to open TUN")
                    fn(mtu, ipv4, ipv6, dns, strict)
                },
                protectHandler = { fd ->
                    protectDelegate?.invoke(fd) ?: true
                },
                listener = object : CoreEventListener {
                    override fun onStatus(status: EngineStatus) {
                        notifyEngineStatus(status)
                        VPangNTileService.requestSync(applicationContext)
                    }

                    override fun onTraffic(traffic: TrafficStats) {
                        _liveNotificationState.update { it.copy(hasLiveUpdate = true, traffic = traffic) }
                    }

                    override fun onShieldsPulse(event: BlockedEvent, stats: ShieldsStatsSnapshot) {
                        _liveNotificationState.update {
                            it.copy(
                                hasLiveUpdate = true,
                                shieldsStats = stats,
                                todayBlockedAds = stats.todayBlockedCount
                            )
                        }
                        _shieldsPulses.tryEmit(event)
                    }

                    override fun onNetworkRecovery(event: NetworkRecoveryEvent) {
                        _networkRecoveries.tryEmit(event)
                    }

                    override fun onLog(entry: LogEntryDto) {
                        _coreLogs.tryEmit(entry)
                    }
                }
            )
            coreBridge = created
            return created
        }
    }

    fun notifyEngineStatus(status: EngineStatus) {
        _liveNotificationState.update { it.copy(hasLiveUpdate = true, status = status, lastError = null) }
    }

    fun notifyShieldsStats(stats: ShieldsStatsSnapshot) {
        _liveNotificationState.update {
            it.copy(hasLiveUpdate = true, shieldsStats = stats, todayBlockedAds = stats.todayBlockedCount)
        }
    }

    fun notifyServiceError(message: String) {
        _liveNotificationState.update { it.copy(hasLiveUpdate = true, lastError = message) }
    }
}
