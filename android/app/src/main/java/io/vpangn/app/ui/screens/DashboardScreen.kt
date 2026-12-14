package io.vpangn.app.ui.screens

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
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Bolt
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material3.AssistChip
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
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

@Composable
fun DashboardScreen(
    uiState: VPangNUiState,
    configState: BidirectionalConfigState,
    viewModel: VPangNViewModel,
    modifier: Modifier = Modifier
) {
    val cfg = configState.config
    val accent = VPangNSemanticColors.accentForSemanticState(uiState.engine.semanticState)

    val quickTargets = buildList {
        add(VPangNConstants.TAG_WARP_BUILTIN)
        cfg.subscriptions.filter { it.nodeCount > 0 }.forEach { add(it.resolvedAutoGroupTag) }
        if (cfg.nodes.size > 1) add(VPangNConstants.TAG_AUTO_URLTEST)
        if (cfg.warp.chainDetour.enabled) add(VPangNConstants.TAG_WARP_CHAIN)
        cfg.nodes.filter { it.enabled }.forEach { add(it.tag) }
        add(VPangNConstants.TAG_DIRECT)
    }.distinct()

    val selectedFriendly = Formatters.formatOutboundLabel(uiState.engine.selectedOutbound, cfg.subscriptions)
    val activeOutboundDisplay = if (
        uiState.engine.resolvedOutbound.isNotBlank() &&
        uiState.engine.resolvedOutbound != uiState.engine.selectedOutbound
    ) {
        "$selectedFriendly → ${Formatters.formatOutboundLabel(uiState.engine.resolvedOutbound, cfg.subscriptions)}"
    } else selectedFriendly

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

        // Hero Connect Card
        item {
            Card(
                modifier = Modifier.fillMaxWidth(),
                shape = RoundedCornerShape(24.dp),
                colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.55f))
            ) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(20.dp),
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
                            color = accent.copy(alpha = 0.16f)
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
                                        VPangNConstants.SEMANTIC_WARP_PROTECTED -> "暖金保護 · Cloudflare WARP"
                                        VPangNConstants.SEMANTIC_NODE_ACCELERATED -> "電光加速 · $activeOutboundDisplay"
                                        else -> "靜謐待機 · 一鍵即連"
                                    },
                                    style = MaterialTheme.typography.labelMedium,
                                    color = accent,
                                    fontWeight = FontWeight.SemiBold
                                )
                            }
                        }

                        Text(
                            text = Formatters.formatUptime(uiState.engine.uptimeSec),
                            style = MaterialTheme.typography.labelMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant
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
                        textAlign = TextAlign.Center
                    )

                    Text(
                        text = if (uiState.engine.running) {
                            "sing-box VpnService 通道保護中 · ${uiState.statusBanner}"
                        } else {
                            "點擊按鈕即刻透過內建 WARP 秒連，並開啟系統級去廣告護盾"
                        },
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        textAlign = TextAlign.Center
                    )

                    HorizontalDivider(modifier = Modifier.padding(vertical = 4.dp))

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
                                label = { Text(label) },
                                modifier = Modifier.weight(1f)
                            )
                        }
                    }

                    // Routing Mode Segmented Chips (v2rayN / Hiddify Style)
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
                                label = { Text(label) },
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
                                    if (enabled) VPangNConstants.MODE_CHAIN_WARP else cfg.meta.activeMode,
                                    chainWarp = enabled
                                )
                            }
                        )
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

        // Millisecond Zero-Restart Hot-Switch Strip
        item {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Icon(
                        Icons.Rounded.Bolt,
                        contentDescription = null,
                        tint = VPangNSemanticColors.ElectricBlue,
                        modifier = Modifier.size(18.dp)
                    )
                    Text(
                        "毫秒級不斷流熱切換（零 TUN 重啟）",
                        style = MaterialTheme.typography.titleSmall,
                        fontWeight = FontWeight.SemiBold
                    )
                }
                LazyRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    items(quickTargets) { target ->
                        val selected = uiState.engine.selectedOutbound == target
                        FilterChip(
                            selected = selected,
                            onClick = { viewModel.selectOutbound(VPangNConstants.TAG_PROXY_SELECT, target) },
                            label = { Text(Formatters.formatOutboundLabel(target, cfg.subscriptions)) }
                        )
                    }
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
