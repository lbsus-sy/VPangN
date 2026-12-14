package io.vpangn.app.data

import io.vpangn.app.data.models.SubscriptionConfig
import io.vpangn.app.data.models.VPangNConstants
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

object Formatters {
    fun formatBytes(bytes: Long): String {
        val v = bytes.coerceAtLeast(0).toDouble()
        return when {
            v < 1024 -> "${bytes.coerceAtLeast(0)} B"
            v < 1024 * 1024 -> String.format(Locale.US, "%.1f KB", v / 1024.0)
            v < 1024 * 1024 * 1024 -> String.format(Locale.US, "%.2f MB", v / (1024.0 * 1024.0))
            else -> String.format(Locale.US, "%.2f GB", v / (1024.0 * 1024.0 * 1024.0))
        }
    }

    fun formatSpeed(bytesPerSec: Long): String = "${formatBytes(bytesPerSec)}/s"

    fun formatSpeedMBps(mbps: Double): String = when {
        mbps < 0 -> "失敗"
        mbps <= 0.0 -> ""
        mbps >= 10.0 -> String.format(Locale.US, "%.1f MB/s", mbps)
        else -> String.format(Locale.US, "%.2f MB/s", mbps)
    }

    fun formatExpireUnix(unixSec: Long): String {
        if (unixSec <= 0L) return "長期有效"
        return runCatching {
            SimpleDateFormat("yyyy-MM-dd", Locale.US).format(Date(unixSec * 1000L))
        }.getOrDefault("未知")
    }

    fun formatUptime(seconds: Long): String {
        val safe = seconds.coerceAtLeast(0)
        val h = safe / 3600
        val m = (safe % 3600) / 60
        val s = safe % 60
        return if (h > 0) String.format(Locale.US, "%02d:%02d:%02d", h, m, s)
        else String.format(Locale.US, "%02d:%02d", m, s)
    }

    fun formatSemanticLabel(semanticState: String, outbound: String, subscriptions: List<SubscriptionConfig> = emptyList()): String = when (semanticState) {
        VPangNConstants.SEMANTIC_WARP_PROTECTED -> "WARP 保護中"
        VPangNConstants.SEMANTIC_NODE_ACCELERATED -> "加速中 · ${formatOutboundLabel(outbound, subscriptions)}"
        else -> "未連線"
    }

    fun formatOutboundLabel(tag: String, subscriptions: List<SubscriptionConfig> = emptyList()): String {
        if (tag.startsWith("sub-auto-", ignoreCase = true)) {
            val matched = subscriptions.firstOrNull { it.resolvedAutoGroupTag.equals(tag, ignoreCase = true) }
            if (matched != null) return "⚡ ${matched.name} (最快)"
        }
        return when (tag) {
            VPangNConstants.TAG_WARP_BUILTIN -> "內建 WARP"
            VPangNConstants.TAG_WARP_CHAIN -> "節點 + WARP 落地"
            VPangNConstants.TAG_DIRECT -> "本地直連"
            VPangNConstants.TAG_REJECT -> "廣告攔截"
            VPangNConstants.TAG_AUTO_URLTEST -> "自動測速容災"
            VPangNConstants.TAG_PROXY_SELECT -> "主節點切換"
            VPangNConstants.TAG_AI_SERVICES -> "AI 服務"
            VPangNConstants.TAG_STREAMING -> "串流媒體"
            VPangNConstants.TAG_REGION_FAST -> "港台日韓加速"
            VPangNConstants.TAG_AD_BLOCK -> "廣告攔截"
            VPangNConstants.TAG_LAN_DIRECT -> "區網直連"
            else -> tag.ifBlank { "內建 WARP" }
        }
    }

    fun formatRoutingMode(mode: String): String = when (mode) {
        VPangNConstants.ROUTING_MODE_GLOBAL -> "全域代理"
        VPangNConstants.ROUTING_MODE_DIRECT -> "直連模式"
        else -> "規則分流"
    }

    fun formatShieldsTier(level: String): String = when (level) {
        VPangNConstants.SHIELDS_OFF -> "關閉"
        VPangNConstants.SHIELDS_AGGRESSIVE -> "強力護盾"
        else -> "標準護盾"
    }
}
