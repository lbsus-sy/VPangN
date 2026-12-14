package io.vpangn.app.ui.screens

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.AssistChip
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.FilterChip
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import io.vpangn.app.data.Formatters
import io.vpangn.app.ui.theme.VPangNSemanticColors
import io.vpangn.app.viewmodel.VPangNUiState
import io.vpangn.app.viewmodel.VPangNViewModel

@Composable
fun LogsDiagnosticsScreen(
    uiState: VPangNUiState,
    viewModel: VPangNViewModel,
    modifier: Modifier = Modifier
) {
    val clipboard = LocalClipboardManager.current
    var showConnections by remember { mutableStateOf(false) }
    var filterQuery by remember { mutableStateOf("") }

    LaunchedEffect(Unit) {
        viewModel.refreshDiagnostics()
    }

    val q = filterQuery.trim()
    val filteredLogs = remember(uiState.logs, q) {
        uiState.logs.filter {
            q.isEmpty() ||
                it.message.contains(q, ignoreCase = true) ||
                it.level.contains(q, ignoreCase = true) ||
                it.source.contains(q, ignoreCase = true)
        }.reversed()
    }
    val filteredConns = remember(uiState.activeConnections, q) {
        uiState.activeConnections.filter {
            q.isEmpty() ||
                it.destination.contains(q, ignoreCase = true) ||
                it.outbound.contains(q, ignoreCase = true) ||
                it.rule.contains(q, ignoreCase = true)
        }
    }

    LazyColumn(
        modifier = modifier.fillMaxSize(),
        contentPadding = PaddingValues(16.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp)
    ) {
        item {
            Text("連線診斷與即時日誌", style = MaterialTheme.typography.headlineSmall, fontWeight = FontWeight.Bold)
        }

        // Live Exit IP / WARP Check Card
        item {
            Card(
                modifier = Modifier.fillMaxWidth(),
                colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.55f))
            ) {
                Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text("真實出口 IP / Cloudflare WARP 驗證", style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.SemiBold)
                    Text(uiState.exitIpSummary, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        Button(onClick = { viewModel.checkExitIP() }, modifier = Modifier.weight(1f)) {
                            Text("立即檢測出口")
                        }
                        OutlinedButton(onClick = { viewModel.refreshDiagnostics() }, modifier = Modifier.weight(1f)) {
                            Text("重新整理")
                        }
                    }
                }
            }
        }

        // Tabs + Filter
        item {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    FilterChip(
                        selected = !showConnections,
                        onClick = { showConnections = false },
                        label = { Text("核心日誌 (${uiState.logs.size})") }
                    )
                    FilterChip(
                        selected = showConnections,
                        onClick = { showConnections = true; viewModel.refreshDiagnostics() },
                        label = { Text("活動連線 (${uiState.activeConnections.size})") }
                    )
                    if (!showConnections) {
                        AssistChip(
                            onClick = {
                                val text = uiState.logs.joinToString("\n") { "[${it.timestamp}] [${it.level.uppercase()}/${it.source}] ${it.message}" }
                                clipboard.setText(AnnotatedString(text))
                            },
                            label = { Text("複製") }
                        )
                        AssistChip(
                            onClick = { viewModel.clearLogs() },
                            label = { Text("清空") }
                        )
                    }
                }

                OutlinedTextField(
                    value = filterQuery,
                    onValueChange = { filterQuery = it },
                    placeholder = { Text("篩選關鍵字（如 warp / dns / error）…") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth()
                )
            }
        }

        if (!showConnections) {
            if (filteredLogs.isEmpty()) {
                item {
                    Text(
                        "尚無符合條件的核心日誌",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                }
            } else {
                items(filteredLogs, key = { "${it.id}-${it.timestamp}-${it.source}" }) { entry ->
                    val lvlColor = when (entry.level.lowercase()) {
                        "error" -> VPangNSemanticColors.DangerRed
                        "warn" -> VPangNSemanticColors.WarpAmber
                        "debug" -> MaterialTheme.colorScheme.onSurfaceVariant
                        else -> VPangNSemanticColors.ElectricBlue
                    }
                    Card(
                        modifier = Modifier.fillMaxWidth(),
                        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.4f))
                    ) {
                        Column(modifier = Modifier.padding(10.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                            Row(
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Surface(color = lvlColor.copy(alpha = 0.16f), shape = RoundedCornerShape(6.dp)) {
                                    Text(
                                        "${entry.level.uppercase()}·${entry.source}",
                                        modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                                        color = lvlColor,
                                        style = MaterialTheme.typography.labelSmall,
                                        fontWeight = FontWeight.Bold
                                    )
                                }
                                Text(
                                    entry.timestamp,
                                    style = MaterialTheme.typography.labelSmall,
                                    fontFamily = FontFamily.Monospace,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant
                                )
                            }
                            Text(
                                entry.message,
                                style = MaterialTheme.typography.bodySmall,
                                fontFamily = FontFamily.Monospace
                            )
                        }
                    }
                }
            }
        } else {
            if (filteredConns.isEmpty()) {
                item {
                    Text(
                        "目前無活躍代理連線（啟動 VPN 並瀏覽網路即可即時檢視）",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                }
            } else {
                items(filteredConns, key = { it.id }) { conn ->
                    Card(
                        modifier = Modifier.fillMaxWidth(),
                        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.45f))
                    ) {
                        Row(
                            modifier = Modifier.fillMaxWidth().padding(12.dp),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                                Text(conn.destination, style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.SemiBold)
                                Text(
                                    "${conn.network.uppercase()} ${conn.protocol} · 出口 ${conn.outbound} · ${conn.startedAt}",
                                    style = MaterialTheme.typography.labelSmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant
                                )
                            }
                            Column(horizontalAlignment = Alignment.End) {
                                Text(
                                    "↑ ${Formatters.formatBytes(conn.uploadBytes)}",
                                    style = MaterialTheme.typography.labelSmall,
                                    color = VPangNSemanticColors.ElectricBlue
                                )
                                Text(
                                    "↓ ${Formatters.formatBytes(conn.downloadBytes)}",
                                    style = MaterialTheme.typography.labelSmall,
                                    color = VPangNSemanticColors.EmeraldGreen
                                )
                            }
                        }
                    }
                }
            }
        }
    }
}
