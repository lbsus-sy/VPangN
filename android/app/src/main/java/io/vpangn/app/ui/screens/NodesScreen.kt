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
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.ContentPaste
import androidx.compose.material.icons.rounded.Link
import androidx.compose.material.icons.rounded.QrCodeScanner
import androidx.compose.material.icons.rounded.Radar
import androidx.compose.material.icons.rounded.Speed
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.AssistChip
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import io.vpangn.app.data.BidirectionalConfigState
import io.vpangn.app.data.models.VPangNConstants
import io.vpangn.app.ui.theme.VPangNSemanticColors
import io.vpangn.app.viewmodel.VPangNUiState
import io.vpangn.app.viewmodel.VPangNViewModel

@Composable
fun NodesScreen(
    uiState: VPangNUiState,
    configState: BidirectionalConfigState,
    viewModel: VPangNViewModel,
    modifier: Modifier = Modifier
) {
    val clipboard = LocalClipboardManager.current
    var showUriDialog by remember { mutableStateOf(false) }
    var showSubDialog by remember { mutableStateOf(false) }
    var uriInput by remember { mutableStateOf("") }
    var subUrl by remember { mutableStateOf("") }
    var subName by remember { mutableStateOf("自訂訂閱") }

    LazyColumn(
        modifier = modifier.fillMaxSize(),
        contentPadding = PaddingValues(16.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp)
    ) {
        item {
            Text("節點庫與內建 WARP", style = MaterialTheme.typography.headlineSmall, fontWeight = FontWeight.Bold)
        }

        // Built-in Cloudflare WARP Card
        item {
            Card(
                modifier = Modifier.fillMaxWidth(),
                colors = CardDefaults.cardColors(containerColor = VPangNSemanticColors.WarpAmber.copy(alpha = 0.12f))
            ) {
                Column(modifier = Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Column {
                            Text("⚡ Cloudflare WARP 內建保護", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)
                            Text(uiState.warpStatus, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                        Surface(
                            color = VPangNSemanticColors.WarpAmber.copy(alpha = 0.22f),
                            shape = MaterialTheme.shapes.small
                        ) {
                            Text(
                                uiState.warpLatency,
                                modifier = Modifier.padding(horizontal = 10.dp, vertical = 4.dp),
                                color = VPangNSemanticColors.WarpAmberWarm,
                                style = MaterialTheme.typography.labelMedium,
                                fontWeight = FontWeight.Bold
                            )
                        }
                    }

                    Text("最佳入口：${uiState.warpEndpoint}", style = MaterialTheme.typography.labelMedium)

                    Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                        FilledTonalButton(onClick = { viewModel.registerWarp() }, modifier = Modifier.weight(1f)) {
                            Text("自動註冊／檢查金鑰")
                        }
                        Button(onClick = { viewModel.scanWarpEndpoints() }, modifier = Modifier.weight(1f)) {
                            Icon(Icons.Rounded.Radar, contentDescription = null)
                            Text(" 端點測速", modifier = Modifier.padding(start = 4.dp))
                        }
                    }
                }
            }
        }

        // Import & Batch Ping Actions
        item {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                AssistChip(
                    onClick = {
                        val text = clipboard.getText()?.text.orEmpty()
                        if (text.isNotBlank()) viewModel.importNodesFromText(text)
                        else showUriDialog = true
                    },
                    label = { Text("剪貼簿匯入") },
                    leadingIcon = { Icon(Icons.Rounded.ContentPaste, contentDescription = null) }
                )
                AssistChip(
                    onClick = { showSubDialog = true },
                    label = { Text("訂閱連結") },
                    leadingIcon = { Icon(Icons.Rounded.Link, contentDescription = null) }
                )
                AssistChip(
                    onClick = { showUriDialog = true },
                    label = { Text("URI / QR") },
                    leadingIcon = { Icon(Icons.Rounded.QrCodeScanner, contentDescription = null) }
                )
            }
            OutlinedButton(
                onClick = { viewModel.pingAllNodes() },
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = 6.dp)
            ) {
                Icon(Icons.Rounded.Speed, contentDescription = null)
                Text(" 批次延遲測速（共 ${configState.config.nodes.size} 個節點）", modifier = Modifier.padding(start = 6.dp))
            }
        }

        if (configState.config.nodes.isEmpty()) {
            item {
                Card(modifier = Modifier.fillMaxWidth()) {
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(24.dp),
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        Text("尚未匯入自訂節點", style = MaterialTheme.typography.titleMedium)
                        Text(
                            "支援 VLESS / REALITY / Hysteria2 / TUIC / Trojan / VMess / Shadowsocks / WireGuard 連結或訂閱",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    }
                }
            }
        } else {
            items(configState.config.nodes, key = { it.id.ifBlank { it.tag } }) { node ->
                val active = uiState.engine.selectedOutbound == node.tag
                Card(
                    onClick = { viewModel.selectOutbound(VPangNConstants.TAG_PROXY_SELECT, node.tag) },
                    modifier = Modifier.fillMaxWidth(),
                    colors = CardDefaults.cardColors(
                        containerColor = if (active) MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.65f)
                        else MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.5f)
                    )
                ) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(14.dp),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                            Text(
                                "${node.displayFlag} ${node.tag}",
                                style = MaterialTheme.typography.titleMedium,
                                fontWeight = FontWeight.SemiBold
                            )
                            Text(
                                "${node.type.uppercase()} · ${node.server}:${node.port} · ${node.transport.type.uppercase()}",
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                        }
                        val latencyText = when {
                            node.lastLatencyMs > 0 -> "${node.lastLatencyMs} ms"
                            node.lastLatencyMs < 0 -> "逾時"
                            else -> if (active) "使用中" else "切換"
                        }
                        val latencyColor = when {
                            node.lastLatencyMs in 1..150 -> VPangNSemanticColors.EmeraldGreen
                            node.lastLatencyMs > 150 -> VPangNSemanticColors.WarpAmber
                            node.lastLatencyMs < 0 -> VPangNSemanticColors.DangerRed
                            else -> MaterialTheme.colorScheme.primary
                        }
                        Text(latencyText, color = latencyColor, fontWeight = FontWeight.Bold)
                    }
                }
            }
        }
    }

    if (showUriDialog) {
        AlertDialog(
            onDismissRequest = { showUriDialog = false },
            title = { Text("貼上節點 URI 或掃碼結果") },
            text = {
                OutlinedTextField(
                    value = uriInput,
                    onValueChange = { uriInput = it },
                    label = { Text("支援多行 URI 或 Base64") },
                    minLines = 4,
                    modifier = Modifier.fillMaxWidth()
                )
            },
            confirmButton = {
                Button(onClick = {
                    viewModel.importNodesFromText(uriInput)
                    uriInput = ""
                    showUriDialog = false
                }) { Text("匯入") }
            },
            dismissButton = {
                TextButton(onClick = { showUriDialog = false }) { Text("取消") }
            }
        )
    }

    if (showSubDialog) {
        AlertDialog(
            onDismissRequest = { showSubDialog = false },
            title = { Text("匯入遠端訂閱連結") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedTextField(
                        value = subName,
                        onValueChange = { subName = it },
                        label = { Text("訂閱名稱") },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth()
                    )
                    OutlinedTextField(
                        value = subUrl,
                        onValueChange = { subUrl = it },
                        label = { Text("訂閱 URL (https://...)") },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth()
                    )
                }
            },
            confirmButton = {
                Button(onClick = {
                    viewModel.importSubscription(subUrl, subName)
                    subUrl = ""
                    showSubDialog = false
                }) { Text("立即同步") }
            },
            dismissButton = {
                TextButton(onClick = { showSubDialog = false }) { Text("取消") }
            }
        )
    }
}
