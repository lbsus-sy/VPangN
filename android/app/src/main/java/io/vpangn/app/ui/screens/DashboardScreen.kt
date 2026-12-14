package io.vpangn.app.ui.screens

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Bolt
import androidx.compose.material.icons.rounded.ChevronRight
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.Refresh
import androidx.compose.material3.AssistChip
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.vpangn.app.data.BidirectionalConfigState
import io.vpangn.app.data.Formatters
import io.vpangn.app.data.models.VPangNConstants
import io.vpangn.app.ui.components.HeroConnectOrb
import io.vpangn.app.ui.components.ShieldsPulseBanner
import io.vpangn.app.ui.components.SmoothTrafficGraph
import io.vpangn.app.ui.theme.VPangNSemanticColors
import io.vpangn.app.viewmodel.VPangNUiState
import io.vpangn.app.viewmodel.VPangNViewModel

private data class HomeProfileOption(
    val targetTag: String,
    val icon: String,
    val title: String,
    val subtitle: String,
    val accent: Color
)

@Composable
fun DashboardScreen(
    uiState: VPangNUiState,
    configState: BidirectionalConfigState,
    viewModel: VPangNViewModel,
    onOpenNodes: () -> Unit = {},
    modifier: Modifier = Modifier
) {
    val cfg = configState.config
    val accent = VPangNSemanticColors.accentForSemanticState(uiState.engine.semanticState)

    val selectedFriendly = Formatters.formatOutboundLabel(uiState.engine.selectedOutbound, cfg.subscriptions)
    val activeOutboundDisplay = if (
        uiState.engine.resolvedOutbound.isNotBlank() &&
        uiState.engine.resolvedOutbound != uiState.engine.selectedOutbound
    ) {
        "$selectedFriendly → ${Formatters.formatOutboundLabel(uiState.engine.resolvedOutbound, cfg.subscriptions)}"
    } else selectedFriendly

    // Hiddify-style top-level Profile Selector (never dumps dozens of individual nodes onto Home!)
    val profiles = buildList {
        add(
            HomeProfileOption(
                targetTag = VPangNConstants.TAG_WARP_BUILTIN,
                icon = "⚡",
                title = "內建 Cloudflare WARP",
                subtitle = "開箱即用 · ${uiState.warpEndpoint}",
                accent = VPangNSemanticColors.WarpAmber
            )
        )
        cfg.subscriptions.forEach { sub ->
            val cnt = cfg.nodes.count { it.subscriptionId == sub.id }
            if (cnt > 0) {
                val autoTag = sub.resolvedAutoGroupTag
                val leaf = uiState.engine.groupSelections[autoTag]
                add(
                    HomeProfileOption(
                        targetTag = autoTag,
                        icon = "📦",
                        title = "${sub.name}（自動最快）",
                        subtitle = if (!leaf.isNullOrBlank()) "目前：$leaf" else "自動測速擇優（$cnt 節點）",
                        accent = VPangNSemanticColors.ElectricBlue
                    )
                )
            }
        }
        val manualNodes = cfg.nodes.filter { it.subscriptionId.isBlank() && it.enabled }
        if (manualNodes.size == 1) {
            val only = manualNodes.first()
            add(
                HomeProfileOption(
                    targetTag = only.tag,
                    icon = only.displayFlag,
                    title = only.tag,
                    subtitle = "手動節點 · ${only.type.uppercase()}",
                    accent = VPangNSemanticColors.EmeraldGreen
                )
            )
        } else if (manualNodes.size > 1) {
            add(
                HomeProfileOption(
                    targetTag = VPangNConstants.TAG_AUTO_URLTEST,
                    icon = "✨",
                    title = "自訂節點（自動容災）",
                    subtitle = "自動擇優（${manualNodes.size} 個手動節點）",
                    accent = VPangNSemanticColors.EmeraldGreen
                )
            )
        }
        if (cfg.warp.chainDetour.enabled) {
            add(
                HomeProfileOption(
                    targetTag = VPangNConstants.TAG_WARP_CHAIN,
                    icon = "🔗",
                    title = "節點 + WARP 落地",
                    subtitle = "自訂中轉後經 WARP 乾淨出口",
                    accent = Color(0xFF8B5CF6)
                )
            )
        }
        val curSel = uiState.engine.selectedOutbound
        if (curSel.isNotBlank() && curSel != VPangNConstants.TAG_DIRECT && none { it.targetTag == curSel }) {
            val node = cfg.nodes.firstOrNull { it.tag == curSel }
            add(
                1,
                HomeProfileOption(
                    targetTag = curSel,
                    icon = node?.displayFlag ?: "🎯",
                    title = "$curSel（單選）",
                    subtitle = "目前手動指定的代理節點",
                    accent = VPangNSemanticColors.EmeraldGreen
                )
            )
        }
        add(
            HomeProfileOption(
                targetTag = VPangNConstants.TAG_DIRECT,
                icon = "🏠",
                title = "本地直連",
                subtitle = "不經代理直接連網",
                accent = VPangNSemanticColors.DisconnectedSlate
            )
        )
    }

    val delayColor = when {
        !uiState.engine.running || uiState.activeRealDelayMs == 0 -> VPangNSemanticColors.DisconnectedSlate
        uiState.activeRealDelayMs in 1..199 -> VPangNSemanticColors.EmeraldGreen
        uiState.activeRealDelayMs >= 200 -> VPangNSemanticColors.WarpAmber
        else -> VPangNSemanticColors.DangerRed
    }

    LazyColumn(
        modifier = modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 12.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp)
    ) {
        if (!uiState.errorMessage.isNullOrBlank()) {
            item {
                Card(
                    colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.errorContainer),
                    modifier = Modifier.fillMaxWidth()
                ) {
                    Row(
                        modifier = Modifier.padding(12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Text(
                            text = uiState.errorMessage,
                            color = MaterialTheme.colorScheme.onErrorContainer,
                            style = MaterialTheme.typography.bodySmall,
                            modifier = Modifier.weight(1f)
                        )
                        IconButton(onClick = { viewModel.dismissError() }) {
                            Icon(Icons.Rounded.Close, contentDescription = "關閉提示")
                        }
                    }
                }
            }
        }

        val availUpdate = uiState.availableUpdate
        if (availUpdate?.hasUpdate == true && !uiState.updateBannerDismissed) {
            item {
                Card(
                    colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.primaryContainer),
                    modifier = Modifier.fillMaxWidth()
                ) {
                    Row(
                        modifier = Modifier.padding(horizontal = 14.dp, vertical = 10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        Column(modifier = Modifier.weight(1f)) {
                            Text(
                                text = "發現新版本 v${availUpdate.latestVersion}",
                                fontWeight = FontWeight.Bold,
                                color = MaterialTheme.colorScheme.onPrimaryContainer,
                                style = MaterialTheme.typography.titleSmall
                            )
                            Text(
                                text = uiState.updateStatusSummary,
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.onPrimaryContainer.copy(alpha = 0.85f)
                            )
                        }
                        FilledTonalButton(
                            onClick = { viewModel.downloadAndInstallUpdate() },
                            enabled = !uiState.isDownloadingUpdate
                        ) {
                            Text(if (uiState.isDownloadingUpdate) "${(uiState.updateDownloadProgress * 100).toInt()}%" else "更新")
                        }
                        IconButton(onClick = { viewModel.dismissUpdateBanner() }) {
                            Icon(Icons.Rounded.Close, contentDescription = "暫時略過")
                        }
                    }
                }
            }
        }

        // Hero Connect Card with Live Speed + Real Delay Bar (Manual + 60s Auto-Refresh)
        item {
            Card(
                modifier = Modifier.fillMaxWidth(),
                shape = RoundedCornerShape(24.dp),
                colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.55f))
            ) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(18.dp),
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.spacedBy(12.dp)
                ) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Surface(
                            shape = RoundedCornerShape(999.dp),
                            color = accent.copy(alpha = 0.16f),
                            modifier = Modifier.weight(1f, fill = false)
                        ) {
                            Row(
                                modifier = Modifier.padding(horizontal = 12.dp, vertical = 5.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(6.dp)
                            ) {
                                Box(
                                    modifier = Modifier
                                        .size(8.dp)
                                        .clip(CircleShape)
                                        .background(accent)
                                )
                                Text(
                                    text = when (uiState.engine.semanticState) {
                                        VPangNConstants.SEMANTIC_WARP_PROTECTED -> "暖金保護 · WARP"
                                        VPangNConstants.SEMANTIC_NODE_ACCELERATED -> "電光加速 · $activeOutboundDisplay"
                                        else -> "靜謐待機 · 一鍵即連"
                                    },
                                    style = MaterialTheme.typography.labelMedium,
                                    color = accent,
                                    fontWeight = FontWeight.SemiBold,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                            }
                        }

                        Text(
                            text = Formatters.formatUptime(uiState.engine.uptimeSec),
                            style = MaterialTheme.typography.labelMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            modifier = Modifier.padding(start = 8.dp)
                        )
                    }

                    HeroConnectOrb(
                        semanticState = uiState.engine.semanticState,
                        isBusy = uiState.isBusy,
                        onClick = { viewModel.toggleVpnConnection() }
                    )

                    Text(
                        text = if (uiState.engine.running) {
                            Formatters.formatSemanticLabel(uiState.engine.semanticState, activeOutboundDisplay, cfg.subscriptions)
                        } else "未連線",
                        style = MaterialTheme.typography.headlineSmall,
                        fontWeight = FontWeight.Bold,
                        textAlign = TextAlign.Center,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )

                    // Hiddify-style Live Speed + Real Delay Bar right on Home Screen
                    Surface(
                        modifier = Modifier.fillMaxWidth(),
                        shape = RoundedCornerShape(16.dp),
                        color = MaterialTheme.colorScheme.surface.copy(alpha = 0.85f),
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.6f))
                    ) {
                        Column(
                            modifier = Modifier.padding(horizontal = 14.dp, vertical = 10.dp),
                            verticalArrangement = Arrangement.spacedBy(6.dp)
                        ) {
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.SpaceBetween,
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                                    Text("即時速率", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                    Text(
                                        "↓ ${Formatters.formatSpeed(uiState.traffic.downloadBytesPerSec)}",
                                        style = MaterialTheme.typography.titleSmall,
                                        fontWeight = FontWeight.Bold,
                                        color = VPangNSemanticColors.EmeraldGreen
                                    )
                                    Text(
                                        "↑ ${Formatters.formatSpeed(uiState.traffic.uploadBytesPerSec)}",
                                        style = MaterialTheme.typography.labelSmall,
                                        color = VPangNSemanticColors.ElectricBlue
                                    )
                                }

                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                                ) {
                                    Column(horizontalAlignment = Alignment.End, verticalArrangement = Arrangement.spacedBy(2.dp)) {
                                        Text("真連接延遲", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(5.dp)) {
                                            Box(
                                                modifier = Modifier
                                                    .size(8.dp)
                                                    .clip(CircleShape)
                                                    .background(delayColor)
                                            )
                                            Text(
                                                text = if (uiState.engine.running) uiState.activeRealDelayDisplay else "-- ms",
                                                style = MaterialTheme.typography.titleMedium,
                                                fontWeight = FontWeight.Bold,
                                                color = delayColor
                                            )
                                        }
                                    }
                                    IconButton(
                                        onClick = { viewModel.refreshActiveDelay() },
                                        enabled = uiState.engine.running && !uiState.isRefreshingActiveDelay
                                    ) {
                                        Icon(Icons.Rounded.Refresh, contentDescription = "手動刷新真延遲")
                                    }
                                }
                            }

                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.SpaceBetween,
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Text(
                                    text = uiState.activeDelayUpdatedAt,
                                    style = MaterialTheme.typography.labelSmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f)
                                )
                                TextButton(
                                    onClick = onOpenNodes,
                                    contentPadding = PaddingValues(horizontal = 6.dp, vertical = 0.dp)
                                ) {
                                    Text("切換節點", style = MaterialTheme.typography.labelSmall)
                                    Icon(Icons.Rounded.ChevronRight, contentDescription = null, modifier = Modifier.size(16.dp))
                                }
                            }
                        }
                    }

                    HorizontalDivider(modifier = Modifier.padding(vertical = 2.dp))

                    // Connection Mode Segmented Chips
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        listOf(
                            VPangNConstants.MODE_WARP to "WARP",
                            VPangNConstants.MODE_CUSTOM to "自訂節點",
                            VPangNConstants.MODE_CHAIN_WARP to "鏈式落地"
                        ).forEach { (mode, label) ->
                            FilterChip(
                                selected = cfg.meta.activeMode == mode,
                                onClick = { viewModel.setConnectionMode(mode) },
                                label = { Text(label, maxLines = 1) },
                                modifier = Modifier.weight(1f)
                            )
                        }
                    }

                    // Routing Mode Segmented Chips
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        val activeRouteMode = cfg.meta.routingMode.ifBlank { VPangNConstants.ROUTING_MODE_RULE }
                        listOf(
                            VPangNConstants.ROUTING_MODE_RULE to "規則分流",
                            VPangNConstants.ROUTING_MODE_GLOBAL to "全域代理",
                            VPangNConstants.ROUTING_MODE_DIRECT to "直連模式"
                        ).forEach { (rm, label) ->
                            FilterChip(
                                selected = activeRouteMode == rm,
                                onClick = { viewModel.setRoutingMode(rm) },
                                label = { Text(label, maxLines = 1) },
                                modifier = Modifier.weight(1f)
                            )
                        }
                    }

                    // One-Tap Custom Node + WARP Landing (Chain/Detour)
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Column(modifier = Modifier.weight(1f)) {
                            Text(
                                "自訂節點 + WARP 落地（Chain）",
                                style = MaterialTheme.typography.bodyMedium,
                                fontWeight = FontWeight.SemiBold
                            )
                            Text(
                                "自訂節點中轉後經由內建 WARP 乾淨落地出口",
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                        }
                        Switch(
                            checked = cfg.warp.chainDetour.enabled,
                            onCheckedChange = { enabled ->
                                viewModel.setConnectionMode(
                                    if (enabled) VPangNConstants.MODE_CHAIN_WARP else VPangNConstants.MODE_CUSTOM,
                                    chainWarp = enabled
                                )
                            }
                        )
                    }
                }
            }
        }

        // Clean Profile Selector (2-Column Cards — Zero Clutter!)
        item {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        Icon(
                            Icons.Rounded.Bolt,
                            contentDescription = null,
                            tint = VPangNSemanticColors.ElectricBlue,
                            modifier = Modifier.size(18.dp)
                        )
                        Text(
                            "設定檔熱切換（零 TUN 重啟）",
                            style = MaterialTheme.typography.titleSmall,
                            fontWeight = FontWeight.SemiBold
                        )
                    }
                    TextButton(onClick = onOpenNodes) {
                        Text("選單一節點")
                        Icon(Icons.Rounded.ChevronRight, contentDescription = null, modifier = Modifier.size(16.dp))
                    }
                }

                profiles.chunked(2).forEach { pair ->
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        pair.forEach { opt ->
                            val selected = uiState.engine.selectedOutbound.equals(opt.targetTag, ignoreCase = true)
                            Card(
                                onClick = { viewModel.selectOutbound(VPangNConstants.TAG_PROXY_SELECT, opt.targetTag) },
                                modifier = Modifier.weight(1f),
                                shape = RoundedCornerShape(14.dp),
                                border = BorderStroke(
                                    width = if (selected) 1.5.dp else 1.dp,
                                    color = if (selected) opt.accent else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.5f)
                                ),
                                colors = CardDefaults.cardColors(
                                    containerColor = if (selected) opt.accent.copy(alpha = 0.14f)
                                    else MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.45f)
                                )
                            ) {
                                Column(
                                    modifier = Modifier.padding(12.dp),
                                    verticalArrangement = Arrangement.spacedBy(4.dp)
                                ) {
                                    Row(
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                                    ) {
                                        Text(opt.icon, fontSize = 16.sp)
                                        Text(
                                            opt.title,
                                            style = MaterialTheme.typography.labelLarge,
                                            fontWeight = FontWeight.SemiBold,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                            modifier = Modifier.weight(1f)
                                        )
                                    }
                                    Text(
                                        opt.subtitle,
                                        style = MaterialTheme.typography.labelSmall,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                }
                            }
                        }
                        if (pair.size == 1) {
                            Spacer(modifier = Modifier.weight(1f))
                        }
                    }
                }
            }
        }

        // Live Exit IP & WARP Verification Card
        item {
            Card(
                modifier = Modifier.fillMaxWidth(),
                colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.5f))
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 14.dp, vertical = 12.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                        Text("真實出口 IP 與 WARP 連通驗證", style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.SemiBold)
                        Text(
                            uiState.exitIpSummary,
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    }
                    AssistChip(
                        onClick = { viewModel.checkExitIP() },
                        label = { Text("檢測") }
                    )
                }
            }
        }

        // Live Smooth Traffic Curve
        item {
            SmoothTrafficGraph(
                samples = uiState.trafficHistory,
                traffic = uiState.traffic
            )
        }

        // Brave-Style VPangN Shields Card with Micro-Glow Pulse
        item {
            ShieldsPulseBanner(
                level = cfg.shields.level,
                stats = uiState.shieldsStats,
                pulseTick = uiState.shieldsPulseTick,
                lastBlockedDomain = uiState.lastBlockedDomain,
                onSelectTier = { tier -> viewModel.setShieldsLevel(tier) }
            )
        }

        // Subtle Brand Footer: VPangN · 唯鵬鵬
        item {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(vertical = 8.dp),
                horizontalAlignment = Alignment.CenterHorizontally
            ) {
                Text(
                    text = "${VPangNConstants.PRODUCT_NAME}  ·  ${VPangNConstants.PRODUCT_SLOGAN}",
                    style = MaterialTheme.typography.labelMedium,
                    letterSpacing = 2.sp,
                    color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.72f)
                )
            }
            Spacer(modifier = Modifier.height(8.dp))
        }
    }
}
