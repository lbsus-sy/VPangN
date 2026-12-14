package io.vpangn.app.ui.screens

import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.Checkbox
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.FilterChip
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.Tab
import androidx.compose.material3.TabRow
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.vpangn.app.R
import io.vpangn.app.data.BidirectionalConfigState
import io.vpangn.app.data.PerAppMode
import io.vpangn.app.data.models.VPangNConstants
import io.vpangn.app.ui.theme.VPangNSemanticColors
import io.vpangn.app.viewmodel.AppThemeMode
import io.vpangn.app.viewmodel.VPangNUiState
import io.vpangn.app.viewmodel.VPangNViewModel

@Composable
fun PerAppAndSettingsScreen(
    uiState: VPangNUiState,
    configState: BidirectionalConfigState,
    viewModel: VPangNViewModel,
    modifier: Modifier = Modifier
) {
    var selectedTab by remember { mutableIntStateOf(0) }
    var searchQuery by remember { mutableStateOf("") }

    LaunchedEffect(Unit) {
        if (uiState.installedApps.isEmpty()) {
            viewModel.refreshInstalledApps()
        }
    }

    Column(modifier = modifier.fillMaxSize()) {
        TabRow(selectedTabIndex = selectedTab) {
            Tab(selected = selectedTab == 0, onClick = { selectedTab = 0 }, text = { Text("分應用代理") })
            Tab(selected = selectedTab == 1, onClick = { selectedTab = 1 }, text = { Text("設定與關於") })
        }

        if (selectedTab == 0) {
            val filteredApps = remember(uiState.installedApps, searchQuery) {
                if (searchQuery.isBlank()) uiState.installedApps
                else uiState.installedApps.filter {
                    it.label.contains(searchQuery, ignoreCase = true) ||
                        it.packageName.contains(searchQuery, ignoreCase = true)
                }
            }

            LazyColumn(
                contentPadding = PaddingValues(16.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                item {
                    Text("分應用代理（Per-App VPN）", style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.Bold)
                    Text(
                        "於 Android VpnService 層精準控制哪些 App 走代理通道；VPangN 本身自動排除以防路由迴圈",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                }

                item {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        listOf(
                            PerAppMode.ALL_APPS to "全部應用",
                            PerAppMode.BYPASS_SELECTED to "黑名單繞過",
                            PerAppMode.PROXY_SELECTED to "白名單代理"
                        ).forEach { (mode, label) ->
                            FilterChip(
                                selected = uiState.perAppPolicy.mode == mode,
                                onClick = { viewModel.setPerAppMode(mode) },
                                label = { Text(label) },
                                modifier = Modifier.weight(1f)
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
                        Text("顯示系統應用程式（已選 ${uiState.perAppPolicy.selectedPackages.size} 個）", style = MaterialTheme.typography.bodyMedium)
                        Switch(
                            checked = uiState.perAppPolicy.showSystemApps,
                            onCheckedChange = { viewModel.setShowSystemApps(it) }
                        )
                    }
                }

                item {
                    OutlinedTextField(
                        value = searchQuery,
                        onValueChange = { searchQuery = it },
                        label = { Text("搜尋 App 名稱或套件名稱") },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth()
                    )
                }

                items(filteredApps, key = { it.packageName }) { app ->
                    val checked = app.packageName in uiState.perAppPolicy.selectedPackages
                    Card(
                        onClick = { viewModel.togglePerAppPackage(app.packageName) },
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(horizontal = 12.dp, vertical = 8.dp),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Column(modifier = Modifier.weight(1f)) {
                                Text(app.label, fontWeight = FontWeight.Medium)
                                Text(app.packageName, style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                            }
                            Checkbox(
                                checked = checked,
                                onCheckedChange = { viewModel.togglePerAppPackage(app.packageName) },
                                enabled = uiState.perAppPolicy.mode != PerAppMode.ALL_APPS
                            )
                        }
                    }
                }
            }
        } else {
            LazyColumn(
                contentPadding = PaddingValues(16.dp),
                verticalArrangement = Arrangement.spacedBy(14.dp)
            ) {
                // Material 3 Dynamic Color & Theme
                item {
                    Card(modifier = Modifier.fillMaxWidth()) {
                        Column(modifier = Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
                            Text("外觀與 Material 3 動態取色", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.SemiBold)
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.SpaceBetween,
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Column(modifier = Modifier.weight(1f)) {
                                    Text("Material You 動態取色（Android 12+）", fontWeight = FontWeight.Medium)
                                    Text("自動融合系統桌布色系並維持語意狀態色彩", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                }
                                Switch(
                                    checked = uiState.dynamicColorEnabled,
                                    onCheckedChange = { viewModel.setDynamicColor(it) }
                                )
                            }
                            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                listOf(
                                    AppThemeMode.SYSTEM to "跟隨系統",
                                    AppThemeMode.DARK to "深色",
                                    AppThemeMode.LIGHT to "淺色"
                                ).forEach { (mode, label) ->
                                    FilterChip(
                                        selected = uiState.themeMode == mode,
                                        onClick = { viewModel.setThemeMode(mode) },
                                        label = { Text(label) },
                                        modifier = Modifier.weight(1f)
                                    )
                                }
                            }
                        }
                    }
                }

                // Exit Behavior & Cache Cleanup Card (v1.3.0 Parity with Windows)
                item {
                    Card(modifier = Modifier.fillMaxWidth()) {
                        Column(modifier = Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
                            Text("連線穩定性與快取管理", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.SemiBold)
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.SpaceBetween,
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Column(modifier = Modifier.weight(1f)) {
                                    Text("退出應用程式時自動斷開 VPN", fontWeight = FontWeight.Medium)
                                    Text(
                                        "從多工列劃掉 App 時自動中斷 VPN，避免背景殘留或狀態不同步",
                                        style = MaterialTheme.typography.labelSmall,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant
                                    )
                                }
                                Switch(
                                    checked = configState.config.meta.disconnectOnExit,
                                    onCheckedChange = { viewModel.setDisconnectOnExit(it) }
                                )
                            }
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.SpaceBetween,
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Column(modifier = Modifier.weight(1f)) {
                                    Text("清除快取與修復連線異常", fontWeight = FontWeight.Medium)
                                    Text(
                                        "清除核心 cache.db 與 .srs 規則快取（不刪除節點與訂閱）",
                                        style = MaterialTheme.typography.labelSmall,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant
                                    )
                                }
                                FilledTonalButton(
                                    onClick = { viewModel.clearCache() },
                                    enabled = !uiState.isBusy
                                ) {
                                    Text("清除快取")
                                }
                            }
                        }
                    }
                }

                // Quick Settings Tile & Persistent Speed Notification Info
                item {
                    Card(modifier = Modifier.fillMaxWidth()) {
                        Column(modifier = Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                            Text("系統整合能力", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.SemiBold)
                            Text("• Quick Settings 快速磁貼：可於系統下拉控制中心加入「VPangN · 唯鵬鵬」磁貼一鍵秒連。", style = MaterialTheme.typography.bodySmall)
                            Text("• 常駐通知欄速率顯示：連線期間自動顯示即時下行／上行速率與今日已攔截廣告數。", style = MaterialTheme.typography.bodySmall)
                            Text("• 網路切換無縫重連：Wi-Fi 與行動網路切換時自動呼叫核心 ResetNetwork() 不重啟 TUN。", style = MaterialTheme.typography.bodySmall)
                        }
                    }
                }

                // Labs: Optional HTTPS Rewrite (Disabled by default)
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
                                Text("實驗室：輕量級 HTTPS 重寫（預設關閉）", fontWeight = FontWeight.SemiBold)
                                Text(
                                    "僅預留給進階用戶之指定域名重寫介面，絕不強制一般用戶安裝憑證",
                                    style = MaterialTheme.typography.labelSmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant
                                )
                            }
                            Switch(
                                checked = configState.config.labs.httpsRewrite.enabled,
                                onCheckedChange = { viewModel.toggleLabsHttpsRewrite(it) }
                            )
                        }
                    }
                }

                // Dynamic Zero-Waste APK Auto-Updater Card
                item {
                    Card(modifier = Modifier.fillMaxWidth()) {
                        Column(modifier = Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                            Text("線上版本更新（零空間浪費）", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.SemiBold)
                            Text(
                                text = uiState.updateStatusSummary,
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                            if (uiState.isDownloadingUpdate) {
                                LinearProgressIndicator(
                                    progress = { uiState.updateDownloadProgress },
                                    modifier = Modifier.fillMaxWidth()
                                )
                            }
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.spacedBy(10.dp)
                            ) {
                                FilledTonalButton(
                                    onClick = { viewModel.checkForUpdates(silent = false) },
                                    enabled = !uiState.isCheckingUpdate && !uiState.isDownloadingUpdate,
                                    modifier = Modifier.weight(1f)
                                ) {
                                    Text(if (uiState.isCheckingUpdate) "檢查中…" else "檢查更新")
                                }
                                if (uiState.availableUpdate?.hasUpdate == true) {
                                    Button(
                                        onClick = { viewModel.downloadAndInstallUpdate() },
                                        enabled = !uiState.isDownloadingUpdate,
                                        modifier = Modifier.weight(1f)
                                    ) {
                                        Text(
                                            if (uiState.isDownloadingUpdate) "下載中 ${(uiState.updateDownloadProgress * 100).toInt()}%"
                                            else "下載並安裝"
                                        )
                                    }
                                }
                            }
                        }
                    }
                }

                // Brand About Card: VPangN · 唯鵬鵬
                item {
                    Card(
                        modifier = Modifier.fillMaxWidth(),
                        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.45f))
                    ) {
                        Column(modifier = Modifier.padding(20.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(12.dp)
                            ) {
                                Image(
                                    painter = painterResource(id = R.drawable.ic_vpangn_logo),
                                    contentDescription = "VPangN 唯鵬鵬",
                                    contentScale = ContentScale.Crop,
                                    modifier = Modifier
                                        .size(52.dp)
                                        .clip(RoundedCornerShape(14.dp))
                                )
                                Text(VPangNConstants.PRODUCT_NAME, style = MaterialTheme.typography.headlineSmall, fontWeight = FontWeight.Bold)
                                Surface(
                                    color = VPangNSemanticColors.ElectricBlue.copy(alpha = 0.18f),
                                    shape = MaterialTheme.shapes.small
                                ) {
                                    Text(
                                        VPangNConstants.PRODUCT_SLOGAN,
                                        modifier = Modifier.padding(horizontal = 10.dp, vertical = 3.dp),
                                        color = VPangNSemanticColors.ElectricBlue,
                                        fontWeight = FontWeight.Bold,
                                        letterSpacing = 2.sp
                                    )
                                }
                            }
                            Text(uiState.coreVersion, style = MaterialTheme.typography.bodySmall)
                            Text(
                                "Go 共享核心（sing-box + libbox.aar）+ Android 原生 Jetpack Compose / Material 3",
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                        }
                    }
                }
            }
        }
    }
}
