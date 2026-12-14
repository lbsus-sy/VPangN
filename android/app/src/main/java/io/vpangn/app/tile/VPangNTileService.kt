package io.vpangn.app.tile

import android.app.PendingIntent
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.net.VpnService
import android.os.Build
import android.service.quicksettings.Tile
import android.service.quicksettings.TileService
import io.vpangn.app.MainActivity
import io.vpangn.app.VPangNApplication
import io.vpangn.app.data.Formatters
import io.vpangn.app.vpn.VPangNVpnService

/**
 * Android Quick Settings Tile allowing one-tap WARP / Proxy toggle directly from the system shade.
 */
class VPangNTileService : TileService() {

    companion object {
        fun requestSync(context: Context) {
            runCatching {
                requestListeningState(context, ComponentName(context, VPangNTileService::class.java))
            }
        }
    }

    override fun onStartListening() {
        super.onStartListening()
        refreshTile()
    }

    override fun onClick() {
        super.onClick()
        val app = VPangNApplication.instance
        val running = app.liveNotificationState.value.status.running

        if (running) {
            val stopIntent = Intent(this, VPangNVpnService::class.java).apply {
                action = VPangNVpnService.ACTION_DISCONNECT
            }
            startService(stopIntent)
            updateTileAppearance(active = false, subtitle = "正在中斷…")
            return
        }

        // Check whether user has already granted VpnService consent
        val prepareIntent = VpnService.prepare(this)
        if (prepareIntent != null) {
            // Launch MainActivity to present the Android system VPN consent dialog
            val launch = Intent(this, MainActivity::class.java).apply {
                addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
                putExtra(MainActivity.EXTRA_AUTO_CONNECT, true)
            }
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
                val pending = PendingIntent.getActivity(
                    this,
                    2,
                    launch,
                    PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
                )
                startActivityAndCollapse(pending)
            } else {
                @Suppress("DEPRECATION")
                startActivityAndCollapse(launch)
            }
            return
        }

        val startIntent = Intent(this, VPangNVpnService::class.java).apply {
            action = VPangNVpnService.ACTION_CONNECT
        }
        startForegroundService(startIntent)
        updateTileAppearance(active = true, subtitle = "連線中…")
    }

    private fun refreshTile() {
        val snap = VPangNApplication.instance.liveNotificationState.value
        val active = snap.status.running
        val sub = if (active) {
            Formatters.formatSemanticLabel(snap.status.semanticState, snap.status.selectedOutbound)
        } else {
            "唯鵬鵬 · 點擊秒連"
        }
        updateTileAppearance(active, sub)
    }

    private fun updateTileAppearance(active: Boolean, subtitle: String) {
        val tile = qsTile ?: return
        tile.state = if (active) Tile.STATE_ACTIVE else Tile.STATE_INACTIVE
        tile.label = "VPangN"
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            tile.subtitle = subtitle
        }
        tile.updateTile()
    }
}
