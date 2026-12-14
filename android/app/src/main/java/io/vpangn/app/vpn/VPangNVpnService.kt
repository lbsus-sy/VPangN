package io.vpangn.app.vpn

import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import android.net.NetworkRequest
import android.net.VpnService
import android.os.Build
import android.os.ParcelFileDescriptor
import io.vpangn.app.VPangNApplication
import io.vpangn.app.data.PerAppRepository
import io.vpangn.app.data.models.EngineStatus
import io.vpangn.app.data.models.TrafficStats
import io.vpangn.app.tile.VPangNTileService
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.launch

/**
 * Android VpnService bridging tunFd + protect(fd) + Per-App VPN directly into VPangN's Go core (libbox.aar).
 * Includes ConnectivityManager.NetworkCallback for zero-restart network switching (Wi-Fi <-> 5G)
 * and real-time Foreground Notification speed display.
 */
class VPangNVpnService : VpnService() {

    companion object {
        const val ACTION_CONNECT = "io.vpangn.app.action.CONNECT"
        const val ACTION_DISCONNECT = "io.vpangn.app.action.DISCONNECT"
    }

    private val serviceScope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private lateinit var notificationManager: VpnNotificationManager
    private lateinit var perAppRepository: PerAppRepository
    private var tunPfd: ParcelFileDescriptor? = null
    private var networkCallback: ConnectivityManager.NetworkCallback? = null

    override fun onCreate() {
        super.onCreate()
        notificationManager = VpnNotificationManager(this)
        perAppRepository = PerAppRepository(this)

        VPangNApplication.instance.attachVpnService(
            openTun = ::establishTunInterface,
            protectSocket = ::protect
        )

        // Stream live speed & Shields stats directly to the persistent notification bar
        serviceScope.launch {
            VPangNApplication.instance.liveNotificationState.collectLatest { snap ->
                if (snap.status.running) {
                    notificationManager.update(snap.status, snap.traffic, snap.todayBlockedAds)
                }
            }
        }
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when (intent?.action) {
            ACTION_DISCONNECT -> {
                serviceScope.launch {
                    stopTunnelAndService()
                }
                return START_NOT_STICKY
            }
            else -> {
                startAsForeground(EngineStatus(running = false), TrafficStats(), 0L)
                registerNetworkMonitor()
                serviceScope.launch {
                    try {
                        val core = VPangNApplication.instance.ensureCoreInitialized()
                        // Ensure TUN + StrictRoute + DNS leak prevention are enabled on Android VpnService
                        core.setTun(enabled = true, strictRoute = true, preventDnsLeak = true)
                        val status = core.connect()
                        VPangNApplication.instance.notifyEngineStatus(status)
                        VPangNTileService.requestSync(applicationContext)
                    } catch (ex: Exception) {
                        VPangNApplication.instance.notifyServiceError("Android VPN 啟動失敗：${ex.message}")
                        stopTunnelAndService()
                    }
                }
                return START_STICKY
            }
        }
    }

    /**
     * Called directly from Go sing-box's AndroidPlatformAdapter.OpenInterface() via libbox.aar.
     * Applies Per-App VPN whitelist/blacklist (always excluding self) and returns raw tunFd.
     */
    private fun establishTunInterface(
        mtu: Int,
        ipv4Cidr: String,
        ipv6Cidr: String,
        dnsServer: String,
        strictRoute: Boolean
    ): Int {
        closeTunDescriptor()

        val builder = Builder()
            .setSession("VPangN（唯鵬鵬）")
            .setMtu(mtu.coerceIn(1280, 9000))

        // Parse IPv4 CIDR (default 172.19.0.1/30)
        val (v4Addr, v4Prefix) = parseCidr(ipv4Cidr, "172.19.0.1", 30)
        builder.addAddress(v4Addr, v4Prefix)
        builder.addRoute("0.0.0.0", 0)

        if (ipv6Cidr.isNotBlank() && ipv6Cidr.contains(":")) {
            val (v6Addr, v6Prefix) = parseCidr(ipv6Cidr, "fdfe:dcba:9876::1", 126)
            runCatching {
                builder.addAddress(v6Addr, v6Prefix)
                builder.addRoute("::", 0)
            }
        }

        val cleanDns = dnsServer.ifBlank { "172.19.0.2" }
        runCatching { builder.addDnsServer(cleanDns) }

        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            builder.setMetered(false)
        }

        // Apply Per-App VPN rules (whitelist or blacklist, guaranteed self-exclusion)
        val policy = perAppRepository.loadPolicy()
        val (allowed, disallowed) = policy.resolveVpnBuilderPackages(packageName)
        for (pkg in allowed) {
            runCatching { builder.addAllowedApplication(pkg) }
        }
        for (pkg in disallowed) {
            runCatching { builder.addDisallowedApplication(pkg) }
        }

        val pfd = builder.establish()
            ?: throw IllegalStateException("Android VpnService.Builder.establish() returned null (VPN permission revoked)")
        tunPfd = pfd
        return pfd.fd
    }

    private fun registerNetworkMonitor() {
        unregisterNetworkMonitor()
        val cm = getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager
        val req = NetworkRequest.Builder()
            .addCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
            .addCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN)
            .build()

        val cb = object : ConnectivityManager.NetworkCallback() {
            private var lastInterfaceName: String? = null

            override fun onAvailable(network: Network) {
                val lp = cm.getLinkProperties(network)
                val ifaceName = lp?.interfaceName ?: ""
                if (ifaceName.isNotBlank()) {
                    VPangNApplication.instance.coreOrNull()?.updateDefaultInterface(ifaceName, 0)
                }
                val previous = lastInterfaceName
                lastInterfaceName = ifaceName
                // Only reset active sockets when switching between real physical networks (e.g. Wi-Fi <-> 5G),
                // avoiding an unnecessary reset during initial VPN startup.
                if (previous != null && previous != ifaceName) {
                    serviceScope.launch {
                        runCatching { VPangNApplication.instance.coreOrNull()?.resetNetwork() }
                    }
                }
            }
        }
        networkCallback = cb
        runCatching { cm.registerNetworkCallback(req, cb) }
    }

    private fun unregisterNetworkMonitor() {
        val cb = networkCallback ?: return
        networkCallback = null
        val cm = getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager
        runCatching { cm.unregisterNetworkCallback(cb) }
    }

    private fun startAsForeground(status: EngineStatus, traffic: TrafficStats, blocked: Long) {
        val notification = notificationManager.buildNotification(status, traffic, blocked)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            startForeground(
                VpnNotificationManager.NOTIFICATION_ID,
                notification,
                ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE
            )
        } else {
            startForeground(VpnNotificationManager.NOTIFICATION_ID, notification)
        }
    }

    private suspend fun stopTunnelAndService() {
        unregisterNetworkMonitor()
        runCatching {
            val st = VPangNApplication.instance.coreOrNull()?.disconnect()
            if (st != null) VPangNApplication.instance.notifyEngineStatus(st)
        }
        closeTunDescriptor()
        notificationManager.cancel()
        VPangNTileService.requestSync(applicationContext)
        stopForeground(STOP_FOREGROUND_REMOVE)
        stopSelf()
    }

    private fun closeTunDescriptor() {
        runCatching { tunPfd?.close() }
        tunPfd = null
    }

    override fun onTaskRemoved(rootIntent: Intent?) {
        serviceScope.launch {
            val shouldDisconnect = runCatching {
                VPangNApplication.instance.coreOrNull()?.getConfig()?.meta?.disconnectOnExit ?: true
            }.getOrDefault(true)
            if (shouldDisconnect) {
                stopTunnelAndService()
            }
        }
        super.onTaskRemoved(rootIntent)
    }

    override fun onRevoke() {
        serviceScope.launch { stopTunnelAndService() }
        super.onRevoke()
    }

    override fun onDestroy() {
        unregisterNetworkMonitor()
        closeTunDescriptor()
        VPangNApplication.instance.detachVpnService()
        serviceScope.cancel()
        super.onDestroy()
    }

    private fun parseCidr(raw: String, fallbackAddr: String, fallbackPrefix: Int): Pair<String, Int> {
        val parts = raw.trim().split("/")
        if (parts.size == 2) {
            val prefix = parts[1].toIntOrNull()
            if (parts[0].isNotBlank() && prefix != null) {
                return parts[0] to prefix
            }
        }
        return fallbackAddr to fallbackPrefix
    }
}
