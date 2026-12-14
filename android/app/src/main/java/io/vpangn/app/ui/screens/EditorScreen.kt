package io.vpangn.app.ui.screens

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Add
import androidx.compose.material.icons.rounded.ArrowDownward
import androidx.compose.material.icons.rounded.ArrowUpward
import androidx.compose.material.icons.rounded.CheckCircle
import androidx.compose.material.icons.rounded.Delete
import androidx.compose.material.icons.rounded.Save
import androidx.compose.material.icons.rounded.Search
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Switch
import androidx.compose.material3.Tab
import androidx.compose.material3.TabRow
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.vpangn.app.data.BidirectionalConfigState
import io.vpangn.app.data.Formatters
import io.vpangn.app.ui.theme.VPangNSemanticColors
import io.vpangn.app.viewmodel.VPangNUiState
import io.vpangn.app.viewmodel.VPangNViewModel

/**
 * Three-Layer Bidirectional Visual Editor on Android:
 * Tab 0: Modern Node Form Cards (Basic / Transport / TLS+REALITY + Connectivity Test)
 * Tab 1: Routing Canvas (Reorder rules + Quantumult X -> .srs + Instant Rule Hit Tester)
 * Tab 2: Professional JSON Source Mode (Bidirectional sync + live schema validation markers)
 */
@Composable
fun EditorScreen(
    uiState: VPangNUiState,
    configState: BidirectionalConfigState,
    viewModel: VPangNViewModel,
    modifier: Modifier = Modifier
) {
    var selectedTab by remember { mutableIntStateOf(0) }
    var showQxDialog by remember { mutableStateOf(false) }
    var qxTag by remember { mutableStateOf("qx-custom") }
    var qxContent by remember { mutableStateOf("HOST-SUFFIX, openai.com, AI\nHOST-SUFFIX, claude.ai, AI") }

    Column(modifier = modifier.fillMaxSize()) {
        // Editor Header & Save Bar
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 16.dp, vertical = 10.dp),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically
        ) {
            Column {
                Text("三層雙向視覺編輯器", style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.Bold)
                val validLabel = if (configState.validation.valid && configState.jsonSyntaxError == null) {
                    "✅ 設定校驗通過"
                } else {
                    "❌ 發現 ${configState.validation.errors.size} 項校驗錯誤"
                }
                Text(
                    validLabel,
                    style = MaterialTheme.typography.labelSmall,
                    color = if (configState.validation.valid) VPangNSemanticColors.EmeraldGreen else VPangNSemanticColors.DangerRed
                )
            }
            Button(
                onClick = { viewModel.saveAndApplyConfig() },
                enabled = configState.validation.valid && configState.jsonSyntaxError == null
            ) {
                Icon(Icons.Rounded.Save, contentDescription = null)
                Text(" 儲存套用", modifier = Modifier.padding(start = 4.dp))
            }
        }

        TabRow(selectedTabIndex = selectedTab) {
            Tab(selected = selectedTab == 0, onClick = { selectedTab = 0 }, text = { Text("節點表單") })
            Tab(selected = selectedTab == 1, onClick = { selectedTab = 1 }, text = { Text("分流畫布") })
            Tab(selected = selectedTab == 2, onClick = { selectedTab = 2 }, text = { Text("JSON 原始碼") })
        }

        when (selectedTab) {
            0 -> NodeFormTab(uiState, configState, viewModel)
            1 -> RoutingCanvasTab(uiState, configState, viewModel, onOpenQxDialog = { showQxDialog = true })
            else -> JsonSourceTab(configState, viewModel)
        }
    }

    if (showQxDialog) {
        AlertDialog(
            onDismissRequest = { showQxDialog = false },
            title = { Text("Quantumult X 規則轉二進位 .srs") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedTextField(
                        value = qxTag,
                        onValueChange = { qxTag = it },
                        label = { Text("規則集標籤 (tag)") },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth()
                    )
                    OutlinedTextField(
                        value = qxContent,
                        onValueChange = { qxContent = it },
                        label = { Text("貼上 QX 規則（HOST / HOST-SUFFIX / IP-CIDR / GEOIP）") },
                        minLines = 5,
                        modifier = Modifier.fillMaxWidth()
                    )
                }
            },
            confirmButton = {
                Button(onClick = {
                    viewModel.convertQuantumultXRule(qxTag, qxTag, qxContent)
                    showQxDialog = false
                }) { Text("編譯為 .srs") }
            },
            dismissButton = {
                TextButton(onClick = { showQxDialog = false }) { Text("取消") }
            }
        )
    }
}

@Composable
private fun NodeFormTab(
    uiState: VPangNUiState,
    configState: BidirectionalConfigState,
    viewModel: VPangNViewModel
) {
    val nodes = configState.config.nodes
    val editing = nodes.getOrNull(uiState.editingNodeIndex)

    LazyColumn(
        contentPadding = PaddingValues(16.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp)
    ) {
        item {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                Button(onClick = { viewModel.addDraftNode() }) {
                    Icon(Icons.Rounded.Add, contentDescription = null)
                    Text(" 新增節點")
                }
                if (editing != null) {
                    OutlinedButton(onClick = { viewModel.testEditingNodeConnectivity() }) {
                        Icon(Icons.Rounded.CheckCircle, contentDescription = null)
                        Text(" 測試連通性")
                    }
                    IconButton(onClick = { viewModel.deleteEditingNode() }) {
                        Icon(Icons.Rounded.Delete, contentDescription = "刪除節點", tint = VPangNSemanticColors.DangerRed)
                    }
                }
            }
            if (uiState.nodeTestResult.isNotBlank()) {
                Text(uiState.nodeTestResult, style = MaterialTheme.typography.bodySmall, modifier = Modifier.padding(top = 6.dp))
            }
        }

        if (nodes.isNotEmpty()) {
            item {
                LazyRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    itemsIndexed(nodes) { index, n ->
                        FilterChip(
                            selected = index == uiState.editingNodeIndex,
                            onClick = { viewModel.selectEditingNode(index) },
                            label = { Text("${n.displayFlag} ${n.tag}") }
                        )
                    }
                }
            }
        }

        if (editing == null) {
            item {
                Card(modifier = Modifier.fillMaxWidth()) {
                    Text(
                        "點選「新增節點」或於節點庫匯入 URI 後，即可透過卡片式表單即時編輯並同步至 JSON 原始碼。",
                        modifier = Modifier.padding(18.dp),
                        style = MaterialTheme.typography.bodyMedium
                    )
                }
            }
        } else {
            // Card 1: Basic Address
            item {
                Card(modifier = Modifier.fillMaxWidth()) {
                    Column(modifier = Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        Text("基本位址與協議", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.SemiBold)
                        OutlinedTextField(
                            value = editing.tag,
                            onValueChange = { v -> viewModel.updateEditingNode { it.copy(tag = v) } },
                            label = { Text("節點名稱 (tag)") },
                            singleLine = true,
                            modifier = Modifier.fillMaxWidth()
                        )
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            OutlinedTextField(
                                value = editing.server,
                                onValueChange = { v -> viewModel.updateEditingNode { it.copy(server = v) } },
                                label = { Text("伺服器位址") },
                                singleLine = true,
                                modifier = Modifier.weight(2f)
                            )
                            OutlinedTextField(
                                value = editing.port.toString(),
                                onValueChange = { v ->
                                    val port = v.toIntOrNull() ?: editing.port
                                    viewModel.updateEditingNode { it.copy(port = port) }
                                },
                                label = { Text("連接埠") },
                                singleLine = true,
                                modifier = Modifier.weight(1f)
                            )
                        }
                        LazyRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                            val protocols = listOf("vless", "vmess", "trojan", "shadowsocks", "hysteria2", "tuic", "wireguard")
                            itemsIndexed(protocols) { _, proto ->
                                FilterChip(
                                    selected = editing.type == proto,
                                    onClick = { viewModel.updateEditingNode { it.copy(type = proto) } },
                                    label = { Text(proto.uppercase()) }
                                )
                            }
                        }
                    }
                }
            }

            // Card 2: Transport (TCP / WS / gRPC / XHTTP)
            item {
                Card(modifier = Modifier.fillMaxWidth()) {
                    Column(modifier = Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        Text("傳輸層（TCP / WS / gRPC / XHTTP）", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.SemiBold)
                        Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                            listOf("tcp", "ws", "grpc", "xhttp").forEach { tr ->
                                FilterChip(
                                    selected = editing.transport.type == tr,
                                    onClick = {
                                        viewModel.updateEditingNode {
                                            it.copy(
                                                transport = it.transport.copy(type = tr),
                                                engineHint = if (tr == "xhttp") "xray" else "sing-box"
                                            )
                                        }
                                    },
                                    label = { Text(tr.uppercase()) }
                                )
                            }
                        }
                        OutlinedTextField(
                            value = editing.transport.path,
                            onValueChange = { v -> viewModel.updateEditingNode { it.copy(transport = it.transport.copy(path = v)) } },
                            label = { Text("路徑 / ServiceName") },
                            singleLine = true,
                            modifier = Modifier.fillMaxWidth()
                        )
                    }
                }
            }

            // Card 3: TLS / REALITY Fingerprint
            item {
                Card(modifier = Modifier.fillMaxWidth()) {
                    Column(modifier = Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Text("TLS 與 REALITY 指紋", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.SemiBold)
                            Switch(
                                checked = editing.tls.enabled,
                                onCheckedChange = { on -> viewModel.updateEditingNode { it.copy(tls = it.tls.copy(enabled = on)) } }
                            )
                        }
                        OutlinedTextField(
                            value = editing.tls.serverName,
                            onValueChange = { v -> viewModel.updateEditingNode { it.copy(tls = it.tls.copy(serverName = v)) } },
                            label = { Text("SNI (Server Name)") },
                            singleLine = true,
                            modifier = Modifier.fillMaxWidth()
                        )
                        OutlinedTextField(
                            value = editing.tls.utlsFingerprint,
                            onValueChange = { v -> viewModel.updateEditingNode { it.copy(tls = it.tls.copy(utlsFingerprint = v)) } },
                            label = { Text("uTLS 指紋（chrome / firefox / safari）") },
                            singleLine = true,
                            modifier = Modifier.fillMaxWidth()
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun RoutingCanvasTab(
    uiState: VPangNUiState,
    configState: BidirectionalConfigState,
    viewModel: VPangNViewModel,
    onOpenQxDialog: () -> Unit
) {
    val rules = configState.config.routing.rules

    LazyColumn(
        contentPadding = PaddingValues(16.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp)
    ) {
        // Instant Rule Hit Tester Bar
        item {
            Card(
                modifier = Modifier.fillMaxWidth(),
                colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.4f))
            ) {
                Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text("即時規則命中測試欄", style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.Bold)
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        OutlinedTextField(
                            value = uiState.ruleTestInput,
                            onValueChange = { viewModel.updateRuleTestInput(it) },
                            label = { Text("輸入網址或域名") },
                            singleLine = true,
                            modifier = Modifier.weight(1f)
                        )
                        Button(onClick = { viewModel.runRuleMatchTest() }) {
                            Icon(Icons.Rounded.Search, contentDescription = "測試")
                        }
                    }
                    uiState.ruleTestResult?.let { res ->
                        Text(
                            text = "命中 [${res.layer}] ${res.ruleName} → 出口：${Formatters.formatOutboundLabel(res.resolvedOutbound.ifBlank { res.targetOutbound })}",
                            style = MaterialTheme.typography.bodySmall,
                            fontWeight = FontWeight.SemiBold,
                            color = VPangNSemanticColors.EmeraldGreen
                        )
                        if (res.explanation.isNotBlank()) {
                            Text(res.explanation, style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                    }
                }
            }
        }

        item {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically
            ) {
                Text("分流順序（由上而下匹配）", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.SemiBold)
                OutlinedButton(onClick = onOpenQxDialog) {
                    Text("QX 規則轉 .srs")
                }
            }
        }

        itemsIndexed(rules, key = { idx, r -> "${r.id}-$idx" }) { index, rule ->
            Card(modifier = Modifier.fillMaxWidth()) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(12.dp),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Column(modifier = Modifier.weight(1f)) {
                        Text("${index + 1}. ${rule.name.ifBlank { rule.id }}", fontWeight = FontWeight.SemiBold)
                        Text(
                            "動作：${rule.action} → ${Formatters.formatOutboundLabel(rule.target)}",
                            style = MaterialTheme.typography.labelSmall,
                            color = VPangNSemanticColors.ElectricBlue
                        )
                    }
                    Row {
                        IconButton(
                            onClick = { viewModel.configStore.moveRoutingRule(index, index - 1) },
                            enabled = index > 0
                        ) {
                            Icon(Icons.Rounded.ArrowUpward, contentDescription = "上移")
                        }
                        IconButton(
                            onClick = { viewModel.configStore.moveRoutingRule(index, index + 1) },
                            enabled = index < rules.lastIndex
                        ) {
                            Icon(Icons.Rounded.ArrowDownward, contentDescription = "下移")
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun JsonSourceTab(
    configState: BidirectionalConfigState,
    viewModel: VPangNViewModel
) {
    Column(
        modifier = Modifier
            .fillMaxSize()
            .padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp)
    ) {
        if (configState.validation.errors.isNotEmpty()) {
            Card(colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.errorContainer)) {
                Column(modifier = Modifier.padding(10.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    configState.validation.errors.take(4).forEach { err ->
                        Text(
                            "${err.path}: ${err.message}",
                            color = MaterialTheme.colorScheme.onErrorContainer,
                            style = MaterialTheme.typography.labelSmall
                        )
                    }
                }
            }
        }

        OutlinedTextField(
            value = configState.rawJson,
            onValueChange = { viewModel.applyRawJsonEdit(it) },
            textStyle = TextStyle(fontFamily = FontFamily.Monospace, fontSize = 12.sp),
            label = { Text("VPangNConfig JSON（與圖形表單即時雙向同步）") },
            modifier = Modifier
                .fillMaxWidth()
                .weight(1f)
        )
    }
}
