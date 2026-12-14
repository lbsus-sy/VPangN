package io.vpangn.app.ui.screens

import android.graphics.BitmapFactory
import android.util.Base64
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Bolt
import androidx.compose.material.icons.rounded.ContentPaste
import androidx.compose.material.icons.rounded.Delete
import androidx.compose.material.icons.rounded.Link
import androidx.compose.material.icons.rounded.MoreVert
import androidx.compose.material.icons.rounded.NetworkCheck
import androidx.compose.material.icons.rounded.QrCodeScanner
import androidx.compose.material.icons.rounded.Radar
import androidx.compose.material.icons.rounded.Refresh
import androidx.compose.material.icons.rounded.Speed
import androidx.compose.material.icons.rounded.Tune
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.AssistChip
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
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
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import io.vpangn.app.data.BidirectionalConfigState
import io.vpangn.app.data.Formatters
import io.vpangn.app.data.models.NodeConfig
import io.vpangn.app.data.models.VPangNConstants
import io.vpangn.app.ui.theme.VPangNSemanticColors
import io.vpangn.app.viewmodel.VPangNUiState
import io.vpangn.app.viewmodel.VPangNViewModel

private const val SUB_FILTER_ALL = "__ALL__"
private const val SUB_FILTER_MANUAL = "__MANUAL__"

@Composable
fun NodesScreen(
    uiState: VPangNUiState,
    configState: BidirectionalConfigState,
    viewModel: VPangNViewModel,
    modifier: Modifier = Modifier
) {
    val cfg = configState.config
    val clipboard = LocalClipboardManager.current

    var selectedSubFilter by remember { mutableStateOf(SUB_FILTER_ALL) }
    var searchQuery by remember { mutableStateOf("") }
    var showUriDialog by remember { mutableStateOf(false) }
    var showSubDialog by remember { mutableStateOf(false) }
    var showToolsMenu by remember { mutableStateOf(false) }
    var uriInput by remember { mutableStateOf("") }
    var subUrl by remember { mutableStateOf("") }
    var subName by remember { mutableStateOf("") }

    val activeSub = remember(selectedSubFilter, cfg.subscriptions) {
        cfg.subscriptions.firstOrNull { it.id == selectedSubFilter }
    }
    if (selectedSubFilter != SUB_FILTER_ALL && selectedSubFilter != SUB_FILTER_MANUAL && activeSub == null) {
        selectedSubFilter = SUB_FILTER_ALL
    }
    val subScopeId = if (activeSub != null) activeSub.id else ""

    val filteredNodes = remember(cfg.nodes, selectedSubFilter, searchQuery) {
        val q = searchQuery.trim()
        cfg.nodes.filter { n ->
            val inSub = when (selectedSubFilter) {
                SUB_FILTER_ALL -> true
                SUB_FILTER_MANUAL -> n.subscriptionId.isBlank()
                else -> n.subscriptionId == selectedSubFilter
            }
            if (!inSub) return@filter false
            if (q.isEmpty()) true
            else n.tag.contains(q, ignoreCase = true) ||
                n.type.contains(q, ignoreCase = true) ||
                n.server.contains(q, ignoreCase = true) ||
                n.region.countryCode.contains(q, ignoreCase = true)
        }
    }

    LazyColumn(
        modifier = modifier.fillMaxSize(),
        contentPadding = PaddingValues(16.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp)
    ) {
        item {
            Text("訂閱與節點庫（內建 WARP）", style = MaterialTheme.typography.headlineSmall, fontWeight = FontWeight.Bold)
        }

        // Built-in Cloudflare WARP Card
        item {
            Card(
                modifier = Modifier.fillMaxWidth(),
                colors = CardDefaults.cardColors(containerColor = VPangNSemanticColors.WarpAmber.copy(alpha = 0.12f))
            ) {
                Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Column(modifier = Modifier.weight(1f)) {
                            Text("⚡ Cloudflare WARP 內建保護", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)
                            Text(uiState.warpStatus, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                        Surface(color = VPangNSemanticColors.WarpAmber.copy(alpha = 0.22f), shape = MaterialTheme.shapes.small) {
                            Text(
                                uiState.warpLatency,
                                modifier = Modifier.padding(horizontal = 8.dp, vertical = 4.dp),
                                color = VPangNSemanticColors.WarpAmberWarm,
                                style = MaterialTheme.typography.labelMedium,
                                fontWeight = FontWeight.Bold
                            )
                        }
                    }
                    Text("入口：${uiState.warpEndpoint}", style = MaterialTheme.typography.labelMedium)
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        FilledTonalButton(onClick = { viewModel.registerWarp() }, modifier = Modifier.weight(1f)) {
                            Text("檢查金鑰")
                        }
                        Button(onClick = { viewModel.scanWarpEndpoints() }, modifier = Modifier.weight(1f)) {
                            Icon(Icons.Rounded.Radar, contentDescription = null, modifier = Modifier.size(16.dp))
                            Text(" 實連測速", modifier = Modifier.padding(start = 4.dp))
                        }
                    }
                }
            }
        }

        // Import Actions Row
        item {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                AssistChip(
                    onClick = {
                        val text = clipboard.getText()?.text?.trim().orEmpty()
                        if (text.isNotBlank()) {
                            if ((text.startsWith("https://", true) || text.startsWith("http://", true)) && !text.contains('\n')) {
                                viewModel.importSubscription(text, "")
                            } else {
                                viewModel.importNodesFromText(text)
                            }
                        } else {
                            showUriDialog = true
                        }
                    },
                    label = { Text("剪貼簿匯入") },
                    leadingIcon = { Icon(Icons.Rounded.ContentPaste, contentDescription = null, modifier = Modifier.size(16.dp)) }
                )
                AssistChip(
                    onClick = { showSubDialog = true },
                    label = { Text("匯入訂閱") },
                    leadingIcon = { Icon(Icons.Rounded.Link, contentDescription = null, modifier = Modifier.size(16.dp)) }
                )
                AssistChip(
                    onClick = { showUriDialog = true },
                    label = { Text("貼上 URI") },
                    leadingIcon = { Icon(Icons.Rounded.QrCodeScanner, contentDescription = null, modifier = Modifier.size(16.dp)) }
                )
            }
        }

        // Subscription Profile Filter Tabs (Hiddify / v2rayN Grouping)
        item {
            LazyRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                item {
                    FilterChip(
                        selected = selectedSubFilter == SUB_FILTER_ALL,
                        onClick = { selectedSubFilter = SUB_FILTER_ALL },
                        label = { Text("全部 (${cfg.nodes.size})") }
                    )
                }
                val manualCnt = cfg.nodes.count { it.subscriptionId.isBlank() }
                if (manualCnt > 0 || cfg.subscriptions.isNotEmpty()) {
                    item {
                        FilterChip(
                            selected = selectedSubFilter == SUB_FILTER_MANUAL,
                            onClick = { selectedSubFilter = SUB_FILTER_MANUAL },
                            label = { Text("手動 ($manualCnt)") }
                        )
                    }
                }
                items(cfg.subscriptions, key = { it.id }) { sub ->
                    val cnt = cfg.nodes.count { it.subscriptionId == sub.id }
                    FilterChip(
                        selected = selectedSubFilter == sub.id,
                        onClick = { selectedSubFilter = sub.id },
                        label = { Text("📦 ${sub.name} ($cnt)") }
                    )
                }
            }
        }

        // Active Subscription Summary + Auto-Fastest Card
        if (activeSub != null) {
            item {
                val autoTag = activeSub.resolvedAutoGroupTag
                val isAutoActive = uiState.engine.selectedOutbound.equals(autoTag, ignoreCase = true)
                val resolvedLeaf = uiState.engine.groupSelections[autoTag]
                Card(
                    modifier = Modifier.fillMaxWidth(),
                    colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.45f))
                ) {
                    Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Column(modifier = Modifier.weight(1f)) {
                                Text("📦 ${activeSub.name}", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)
                                Text(
                                    text = if (!resolvedLeaf.isNullOrBlank()) "目前最快節點：$resolvedLeaf"
                                    else "一鍵自動挑選此訂閱延遲最低的可用節點",
                                    style = MaterialTheme.typography.bodySmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant
                                )
                            }
                            Row {
                                IconButton(onClick = { viewModel.updateSubscription(activeSub.id) }) {
                                    Icon(Icons.Rounded.Refresh, contentDescription = "更新訂閱")
                                }
                                IconButton(onClick = {
                                    viewModel.deleteSubscription(activeSub.id)
                                    selectedSubFilter = SUB_FILTER_ALL
                                }) {
                                    Icon(Icons.Rounded.Delete, contentDescription = "刪除訂閱")
                                }
                            }
                        }

                        activeSub.trafficInfo?.takeIf { it.totalBytes > 0 }?.let { ti ->
                            val used = ti.uploadBytes + ti.downloadBytes
                            val progress = (used.toFloat() / ti.totalBytes.toFloat()).coerceIn(0f, 1f)
                            LinearProgressIndicator(progress = { progress }, modifier = Modifier.fillMaxWidth())
                            Text(
                                "流量 ${Formatters.formatBytes(used)} / ${Formatters.formatBytes(ti.totalBytes)} · 到期 ${Formatters.formatExpireUnix(ti.expireUnix)}",
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                        }

                        Button(
                            onClick = { viewModel.selectSubscriptionAuto(activeSub) },
                            modifier = Modifier.fillMaxWidth()
                        ) {
                            Icon(Icons.Rounded.Bolt, contentDescription = null, modifier = Modifier.size(18.dp))
                            Text(
                                if (isAutoActive) " 已連線此訂閱最快節點" else " 連線此訂閱最快節點",
                                modifier = Modifier.padding(start = 4.dp)
                            )
                        }
                    }
                }
            }
        }

        // Search + v2rayN Testing Toolbar (TCPing / Real Delay / SpeedTest / Tools)
        item {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedTextField(
                    value = searchQuery,
                    onValueChange = { searchQuery = it },
                    placeholder = { Text("搜尋節點名稱、地區或協議…") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth()
                )
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    OutlinedButton(
                        onClick = { viewModel.testNodes("tcping", subscriptionId = subScopeId) },
                        enabled = !uiState.isTestingNodes,
                        modifier = Modifier.weight(1f),
                        contentPadding = PaddingValues(horizontal = 6.dp, vertical = 8.dp)
                    ) {
                        Text("TCPing", maxLines = 1)
                    }
                    OutlinedButton(
                        onClick = { viewModel.testNodes("real", subscriptionId = subScopeId) },
                        enabled = !uiState.isTestingNodes,
                        modifier = Modifier.weight(1f),
                        contentPadding = PaddingValues(horizontal = 6.dp, vertical = 8.dp)
                    ) {
                        Text("真延遲", maxLines = 1)
                    }
                    FilledTonalButton(
                        onClick = { viewModel.speedTestNodes(subscriptionId = subScopeId) },
                        enabled = !uiState.isTestingNodes,
                        modifier = Modifier.weight(1f),
                        contentPadding = PaddingValues(horizontal = 6.dp, vertical = 8.dp)
                    ) {
                        Icon(Icons.Rounded.Speed, contentDescription = null, modifier = Modifier.size(15.dp))
                        Text(" 測速", maxLines = 1)
                    }
                    Box {
                        IconButton(onClick = { showToolsMenu = true }) {
                            Icon(Icons.Rounded.Tune, contentDescription = "更多工具")
                        }
                        DropdownMenu(expanded = showToolsMenu, onDismissRequest = { showToolsMenu = false }) {
                            DropdownMenuItem(
                                text = { Text("一次測 TCPing + 真延遲") },
                                onClick = { showToolsMenu = false; viewModel.testNodes("both", subscriptionId = subScopeId) }
                            )
                            HorizontalDivider()
                            DropdownMenuItem(
                                text = { Text("按真連接延遲排序") },
                                onClick = { showToolsMenu = false; viewModel.sortNodes("real_delay", subScopeId) }
                            )
                            DropdownMenuItem(
                                text = { Text("按下載速度排序") },
                                onClick = { showToolsMenu = false; viewModel.sortNodes("speed", subScopeId) }
                            )
                            DropdownMenuItem(
                                text = { Text("按 TCPing 排序") },
                                onClick = { showToolsMenu = false; viewModel.sortNodes("tcping", subScopeId) }
                            )
                            HorizontalDivider()
                            DropdownMenuItem(
                                text = { Text("去除重複節點") },
                                onClick = { showToolsMenu = false; viewModel.deduplicateNodes() }
                            )
                            DropdownMenuItem(
                                text = { Text("移除無效 / 逾時節點") },
                                onClick = { showToolsMenu = false; viewModel.pruneDeadNodes(subScopeId) }
                            )
                            DropdownMenuItem(
                                text = { Text("更新全部訂閱") },
                                onClick = { showToolsMenu = false; viewModel.updateAllSubscriptions() }
                            )
                        }
                    }
                }
                if (uiState.isTestingNodes) {
                    LinearProgressIndicator(modifier = Modifier.fillMaxWidth())
                }
            }
        }

        if (filteredNodes.isEmpty()) {
            item {
                Card(modifier = Modifier.fillMaxWidth()) {
                    Column(
                        modifier = Modifier.fillMaxWidth().padding(24.dp),
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        Text("尚未匯入自訂節點或訂閱", style = MaterialTheme.typography.titleMedium)
                        Text(
                            "支援 Base64 / URI / Clash YAML / sing-box JSON 訂閱，匯入後自動建立訂閱分組與自動最快節點",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    }
                }
            }
        } else {
            // Hiddify-style clean 2-column compact proxy card grid
            items(filteredNodes.chunked(2)) { pair ->
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    pair.forEach { node ->
                        val active = uiState.engine.selectedOutbound == node.tag
                        val resolved = uiState.engine.resolvedOutbound == node.tag
                        Box(modifier = Modifier.weight(1f)) {
                            NodeCardItem(
                                node = node,
                                active = active,
                                resolved = resolved,
                                onSelect = { viewModel.selectOutbound(VPangNConstants.TAG_PROXY_SELECT, node.tag) },
                                onTcping = { viewModel.testNodes("tcping", listOf(node.tag)) },
                                onRealDelay = { viewModel.testNodes("real", listOf(node.tag)) },
                                onSpeedTest = { viewModel.speedTestNodes(listOf(node.tag)) },
                                onShare = { viewModel.requestShareNode(node.id.ifBlank { node.tag }) },
                                onDelete = { viewModel.deleteNodeById(node.id) }
                            )
                        }
                    }
                    if (pair.size == 1) {
                        Spacer(modifier = Modifier.weight(1f))
                    }
                }
            }
        }
    }

    if (showUriDialog) {
        AlertDialog(
            onDismissRequest = { showUriDialog = false },
            title = { Text("貼上節點連結 / YAML / JSON") },
            text = {
                OutlinedTextField(
                    value = uriInput,
                    onValueChange = { uriInput = it },
                    label = { Text("支援 URI、Base64、Clash YAML、sing-box JSON") },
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
                        label = { Text("訂閱名稱（留空自動讀取伺服器標題）") },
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
                    subName = ""
                    showSubDialog = false
                }) { Text("同步並選最快") }
            },
            dismissButton = {
                TextButton(onClick = { showSubDialog = false }) { Text("取消") }
            }
        )
    }

    // QR Code & Share URI Modal
    uiState.shareNodePreview?.let { share ->
        val qrBitmap = remember(share.qrPngBase64) {
            runCatching {
                val bytes = Base64.decode(share.qrPngBase64, Base64.DEFAULT)
                BitmapFactory.decodeByteArray(bytes, 0, bytes.size)?.asImageBitmap()
            }.getOrNull()
        }
        AlertDialog(
            onDismissRequest = { viewModel.dismissShareNode() },
            title = { Text("分享節點：${share.tag}", maxLines = 1, overflow = TextOverflow.Ellipsis) },
            text = {
                Column(
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    if (qrBitmap != null) {
                        Box(
                            modifier = Modifier
                                .background(Color.White, RoundedCornerShape(12.dp))
                                .padding(10.dp)
                        ) {
                            Image(bitmap = qrBitmap, contentDescription = "QR Code", modifier = Modifier.size(210.dp))
                        }
                    }
                    OutlinedTextField(
                        value = share.uri,
                        onValueChange = {},
                        readOnly = true,
                        maxLines = 4,
                        modifier = Modifier.fillMaxWidth()
                    )
                }
            },
            confirmButton = {
                Button(onClick = {
                    clipboard.setText(AnnotatedString(share.uri))
                    viewModel.dismissShareNode()
                }) { Text("複製連結") }
            },
            dismissButton = {
                TextButton(onClick = { viewModel.dismissShareNode() }) { Text("關閉") }
            }
        )
    }
}

@Composable
private fun NodeCardItem(
    node: NodeConfig,
    active: Boolean,
    resolved: Boolean,
    onSelect: () -> Unit,
    onTcping: () -> Unit,
    onRealDelay: () -> Unit,
    onSpeedTest: () -> Unit,
    onShare: () -> Unit,
    onDelete: () -> Unit
) {
    var menuExpanded by remember { mutableStateOf(false) }
    val highlight = active || resolved
    val borderColor = if (active) VPangNSemanticColors.EmeraldGreen
        else if (resolved) VPangNSemanticColors.ElectricBlue
        else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.5f)

    Card(
        onClick = onSelect,
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(14.dp),
        border = BorderStroke(if (highlight) 1.5.dp else 1.dp, borderColor),
        colors = CardDefaults.cardColors(
            containerColor = if (highlight) MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.52f)
            else MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.48f)
        )
    ) {
        Column(modifier = Modifier.fillMaxWidth().padding(10.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically
            ) {
                Text(
                    "${node.displayFlag} ${node.tag}",
                    style = MaterialTheme.typography.titleSmall,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f)
                )
                Box {
                    IconButton(onClick = { menuExpanded = true }, modifier = Modifier.size(26.dp)) {
                        Icon(Icons.Rounded.MoreVert, contentDescription = "節點操作", modifier = Modifier.size(18.dp))
                    }
                    DropdownMenu(expanded = menuExpanded, onDismissRequest = { menuExpanded = false }) {
                        DropdownMenuItem(text = { Text("⚡ 測真連接延遲 (Real Ping)") }, onClick = { menuExpanded = false; onRealDelay() })
                        DropdownMenuItem(text = { Text("測 TCPing") }, onClick = { menuExpanded = false; onTcping() })
                        DropdownMenuItem(text = { Text("測真實下載速度 (MB/s)") }, onClick = { menuExpanded = false; onSpeedTest() })
                        HorizontalDivider()
                        DropdownMenuItem(text = { Text("複製連結 / 顯示 QR 碼") }, onClick = { menuExpanded = false; onShare() })
                        DropdownMenuItem(text = { Text("刪除節點") }, onClick = { menuExpanded = false; onDelete() })
                    }
                }
            }

            // Compact Protocol & Active Status Line
            Text(
                buildString {
                    append(node.type.uppercase())
                    append(" · ")
                    append(if (node.tls.reality.enabled) "REALITY" else node.transport.type.uppercase())
                    if (active) append(" · 使用中")
                    else if (resolved) append(" · ⚡最快")
                },
                style = MaterialTheme.typography.labelSmall,
                color = if (highlight) VPangNSemanticColors.EmeraldGreen else MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis
            )

            // Crisp Hiddify-style Metrics Row: Real Delay (or TCPing) + Speed MB/s
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically
            ) {
                if (node.lastRealDelayMs != 0) {
                    MetricBadge(
                        text = if (node.lastRealDelayMs > 0) "${node.lastRealDelayMs} ms" else "逾時",
                        color = latencyColor(node.lastRealDelayMs)
                    )
                } else if (node.lastLatencyMs != 0) {
                    MetricBadge(
                        text = if (node.lastLatencyMs > 0) "TCP ${node.lastLatencyMs}ms" else "TCP 逾時",
                        color = latencyColor(node.lastLatencyMs)
                    )
                } else {
                    Text(
                        "未測速",
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                }

                if (node.lastSpeedMBps > 0.0) {
                    MetricBadge(
                        text = Formatters.formatSpeedMBps(node.lastSpeedMBps),
                        color = VPangNSemanticColors.EmeraldGreen
                    )
                }
            }
        }
    }
}

@Composable
private fun MetricBadge(text: String, color: Color) {
    Surface(
        color = color.copy(alpha = 0.16f),
        shape = RoundedCornerShape(999.dp)
    ) {
        Text(
            text = text,
            modifier = Modifier.padding(horizontal = 8.dp, vertical = 2.dp),
            color = color,
            style = MaterialTheme.typography.labelSmall,
            fontWeight = FontWeight.Bold
        )
    }
}

private fun latencyColor(ms: Int): Color = when {
    ms in 1..180 -> VPangNSemanticColors.EmeraldGreen
    ms > 180 -> VPangNSemanticColors.WarpAmber
    else -> VPangNSemanticColors.DangerRed
}
