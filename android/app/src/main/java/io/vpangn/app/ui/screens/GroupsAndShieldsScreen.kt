package io.vpangn.app.ui.screens

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.FilterChip
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Switch
import androidx.compose.material3.Tab
import androidx.compose.material3.TabRow
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import io.vpangn.app.data.BidirectionalConfigState
import io.vpangn.app.data.Formatters
import io.vpangn.app.ui.components.ShieldsPulseBanner
import io.vpangn.app.ui.theme.VPangNSemanticColors
import io.vpangn.app.viewmodel.VPangNUiState
import io.vpangn.app.viewmodel.VPangNViewModel

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun GroupsAndShieldsScreen(
    uiState: VPangNUiState,
    configState: BidirectionalConfigState,
    viewModel: VPangNViewModel,
    modifier: Modifier = Modifier
) {
    var selectedTab by remember { mutableIntStateOf(0) }
    val cfg = configState.config

    Column(modifier = modifier.fillMaxSize()) {
        TabRow(selectedTabIndex = selectedTab) {
            Tab(selected = selectedTab == 0, onClick = { selectedTab = 0 }, text = { Text("策略組卡片") })
            Tab(selected = selectedTab == 1, onClick = { selectedTab = 1 }, text = { Text("VPangN Shields") })
        }

        if (selectedTab == 0) {
            LazyColumn(
                contentPadding = PaddingValues(16.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp)
            ) {
                item {
                    Text("Quantumult X 風格視覺化策略組", style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.Bold)
                    Text(
                        "點選卡片即可毫秒熱切換 AI 服務、串流媒體、港台日韓加速等專屬出口",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                }

                items(cfg.groups, key = { it.tag }) { group ->
                    var expanded by remember(group.tag) { mutableStateOf(true) }
                    val currentSelection = uiState.engine.groupSelections[group.tag] ?: group.selected

                    Card(
                        onClick = { expanded = !expanded },
                        modifier = Modifier.fillMaxWidth(),
                        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.55f))
                    ) {
                        Column(modifier = Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.SpaceBetween,
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Column {
                                    Text(group.name.ifBlank { group.tag }, style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)
                                    Text(group.tag, style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                }
                                Text(
                                    Formatters.formatOutboundLabel(currentSelection),
                                    color = VPangNSemanticColors.ElectricBlue,
                                    fontWeight = FontWeight.SemiBold
                                )
                            }

                            AnimatedVisibility(visible = expanded) {
                                FlowRow(
                                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                                    verticalArrangement = Arrangement.spacedBy(4.dp)
                                ) {
                                    val candidates = (group.members + cfg.nodes.filter { it.enabled }.map { it.tag }).distinct()
                                    candidates.forEach { outbound ->
                                        FilterChip(
                                            selected = currentSelection == outbound,
                                            onClick = { viewModel.selectOutbound(group.tag, outbound) },
                                            label = { Text(Formatters.formatOutboundLabel(outbound)) }
                                        )
                                    }
                                }
                            }
                        }
                    }
                }
            }
        } else {
            LazyColumn(
                contentPadding = PaddingValues(16.dp),
                verticalArrangement = Arrangement.spacedBy(14.dp)
            ) {
                item {
                    ShieldsPulseBanner(
                        level = cfg.shields.level,
                        stats = uiState.shieldsStats,
                        pulseTick = uiState.shieldsPulseTick,
                        lastBlockedDomain = uiState.lastBlockedDomain,
                        onSelectTier = { tier -> viewModel.setShieldsLevel(tier) }
                    )
                }

                item {
                    Card(modifier = Modifier.fillMaxWidth()) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(16.dp),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Column(modifier = Modifier.weight(1f)) {
                                Text("同步阻斷廣告域名 UDP/443（QUIC）", style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.SemiBold)
                                Text(
                                    "防止行動 App 透過 HTTP/3 QUIC 繞過廣告域名攔截",
                                    style = MaterialTheme.typography.bodySmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant
                                )
                            }
                            Switch(
                                checked = cfg.shields.blockQuicForAds,
                                onCheckedChange = { on -> viewModel.setShieldsLevel(cfg.shields.level, blockQuic = on) }
                            )
                        }
                    }
                }

                item {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Column(modifier = Modifier.weight(1f)) {
                            Text("內建二進位 .srs 去廣告規則集", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.SemiBold)
                            val totalRules = cfg.shields.lists.sumOf { it.ruleCount }
                            Text(
                                if (totalRules > 0) "已編譯 $totalRules 條規則" else "內建 300+ 核心規則並自動同步完整庫",
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                        }
                        FilledTonalButton(
                            onClick = { viewModel.updateShieldsLists() },
                            enabled = !uiState.isUpdatingShields
                        ) {
                            Text(if (uiState.isUpdatingShields) "更新中…" else "更新規則庫")
                        }
                    }
                    if (uiState.isUpdatingShields) {
                        LinearProgressIndicator(modifier = Modifier.fillMaxWidth().padding(top = 8.dp))
                    }
                }

                items(cfg.shields.lists, key = { it.tag }) { list ->
                    Card(modifier = Modifier.fillMaxWidth()) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(14.dp),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Column(modifier = Modifier.weight(1f)) {
                                Text(list.name.ifBlank { list.tag }, fontWeight = FontWeight.SemiBold)
                                val countNote = if (list.ruleCount > 0) "${list.ruleCount} 條規則" else "內建種子規則"
                                Text("$countNote · 等級 ${Formatters.formatShieldsTier(list.tier)}", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                            }
                            Text(
                                if (list.ruleCount >= 1000) "完整庫" else if (list.enabled) "啟用中" else "停用",
                                color = if (list.enabled) VPangNSemanticColors.EmeraldGreen else VPangNSemanticColors.DisconnectedSlate
                            )
                        }
                    }
                }

                if (uiState.shieldsStats.recentEvents.isNotEmpty()) {
                    item {
                        Text("即時攔截串流", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.SemiBold)
                    }
                    items(uiState.shieldsStats.recentEvents.reversed().take(12)) { ev ->
                        Card(modifier = Modifier.fillMaxWidth()) {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(12.dp),
                                horizontalArrangement = Arrangement.SpaceBetween
                            ) {
                                Text(ev.domain, style = MaterialTheme.typography.bodySmall, fontWeight = FontWeight.Medium)
                                Text(ev.network.uppercase(), style = MaterialTheme.typography.labelSmall, color = VPangNSemanticColors.EmeraldGreen)
                            }
                        }
                    }
                }
            }
        }
    }
}
