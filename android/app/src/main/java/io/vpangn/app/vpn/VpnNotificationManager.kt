package io.vpangn.app.vpn

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import androidx.core.app.NotificationCompat
import io.vpangn.app.MainActivity
import io.vpangn.app.R
import io.vpangn.app.data.Formatters
import io.vpangn.app.data.models.EngineStatus
import io.vpangn.app.data.models.TrafficStats
import io.vpangn.app.data.models.VPangNConstants

/**
 * Manages VPangN's persistent Foreground Service notification showing real-time
 * download/upload rates, today's Shields ad-block count, and a one-tap disconnect action.
 */
class VpnNotificationManager(private val context: Context) {

    companion object {
        const val CHANNEL_ID = "vpangn_vpn_status"
        const val NOTIFICATION_ID = 29091
    }

    private val nm = context.getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager

    fun ensureChannel() {
        val channel = NotificationChannel(
            CHANNEL_ID,
            context.getString(R.string.vpn_channel_name),
            NotificationManager.IMPORTANCE_LOW
        ).apply {
            description = context.getString(R.string.vpn_channel_desc)
            setShowBadge(false)
            enableLights(false)
            enableVibration(false)
        }
        nm.createNotificationChannel(channel)
    }

    fun buildNotification(
        status: EngineStatus,
        traffic: TrafficStats,
        todayBlockedAds: Long
    ): Notification {
        ensureChannel()

        val openAppIntent = Intent(context, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP
        }
        val contentPending = PendingIntent.getActivity(
            context,
            0,
            openAppIntent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )

        val disconnectIntent = Intent(context, VPangNVpnService::class.java).apply {
            action = VPangNVpnService.ACTION_DISCONNECT
        }
        val disconnectPending = PendingIntent.getService(
            context,
            1,
            disconnectIntent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )

        val title = if (status.running) {
            "${VPangNConstants.PRODUCT_NAME}（${VPangNConstants.PRODUCT_SLOGAN}）· ${
                Formatters.formatSemanticLabel(status.semanticState, status.selectedOutbound)
            }"
        } else {
            "${VPangNConstants.PRODUCT_NAME}（${VPangNConstants.PRODUCT_SLOGAN}）· 正在連線…"
        }

        val speedLine = "↓ ${Formatters.formatSpeed(traffic.downloadBytesPerSec)}  ·  ↑ ${
            Formatters.formatSpeed(traffic.uploadBytesPerSec)
        }  ·  🛡️ 攔截 $todayBlockedAds"

        return NotificationCompat.Builder(context, CHANNEL_ID)
            .setSmallIcon(R.drawable.ic_vpangn_tile)
            .setContentTitle(title)
            .setContentText(speedLine)
            .setSubText("VPangN Shields · ${Formatters.formatShieldsTier(status.shieldsLevel)}")
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setSilent(true)
            .setCategory(NotificationCompat.CATEGORY_SERVICE)
            .setPriority(NotificationCompat.PRIORITY_LOW)
            .setContentIntent(contentPending)
            .addAction(0, "中斷連線", disconnectPending)
            .build()
    }

    fun update(status: EngineStatus, traffic: TrafficStats, todayBlockedAds: Long) {
        nm.notify(NOTIFICATION_ID, buildNotification(status, traffic, todayBlockedAds))
    }

    fun cancel() {
        nm.cancel(NOTIFICATION_ID)
    }
}
