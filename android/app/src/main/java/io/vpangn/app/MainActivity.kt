package io.vpangn.app

import android.Manifest
import android.content.Intent
import android.content.pm.PackageManager
import android.net.VpnService
import android.os.Build
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.ArrowBack
import androidx.compose.material.icons.rounded.Apps
import androidx.compose.material.icons.rounded.Code
import androidx.compose.material.icons.rounded.Dashboard
import androidx.compose.material.icons.rounded.Public
import androidx.compose.material.icons.rounded.Shield
import androidx.compose.material.icons.rounded.Terminal
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.content.ContextCompat
import androidx.lifecycle.lifecycleScope
import io.vpangn.app.data.AndroidApkUpdater
import io.vpangn.app.data.PerAppRepository
import io.vpangn.app.data.models.VPangNConstants
import io.vpangn.app.ui.screens.DashboardScreen
import io.vpangn.app.ui.screens.EditorScreen
import io.vpangn.app.ui.screens.GroupsAndShieldsScreen
import io.vpangn.app.ui.screens.LogsDiagnosticsScreen
import io.vpangn.app.ui.screens.NodesScreen
import io.vpangn.app.ui.screens.PerAppAndSettingsScreen
import io.vpangn.app.ui.theme.VPangNSemanticColors
import io.vpangn.app.ui.theme.VPangNTheme
import io.vpangn.app.viewmodel.VPangNViewModel
import io.vpangn.app.vpn.VPangNVpnService
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.launch

class MainActivity : ComponentActivity() {

    companion object {
        const val EXTRA_AUTO_CONNECT = "io.vpangn.app.extra.AUTO_CONNECT"
    }

    private lateinit var viewModel: VPangNViewModel
    private lateinit var perAppRepo: PerAppRepository

    private val vpnConsentLauncher = registerForActivityResult(
        ActivityResultContracts.StartActivityForResult()
    ) { result ->
        if (result.resultCode == RESULT_OK) {
            launchVpnServiceConnect()
        } else {
            viewModel.applyServiceError("需要授權 Android VPN 權限才能建立安全通道")
        }
    }

    private val notificationPermissionLauncher = registerForActivityResult(
        ActivityResultContracts.RequestPermission()
    ) { /* Proceed gracefully whether granted or denied */ }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()

        requestNotificationPermissionIfNeeded()

        val app = VPangNApplication.instance
        perAppRepo = PerAppRepository(this)
        val core = app.ensureCoreInitialized()

        viewModel = VPangNViewModel(
            core = core,
            onStartVpnRequested = ::requestVpnConnect,
            onStopVpnRequested = ::requestVpnDisconnect,
            onSavePerAppPolicy = { perAppRepo.savePolicy(it) },
            loadAppsProvider = { includeSys -> perAppRepo.loadInstalledApps(includeSys) },
            initialPerAppPolicy = perAppRepo.loadPolicy(),
            currentAppVersion = BuildConfig.VERSION_NAME,
            onDownloadAndInstallApk = { updateInfo, onProgress ->
                val apkFile = AndroidApkUpdater.downloadAndVerifyApk(this@MainActivity, updateInfo, onProgress)
                AndroidApkUpdater.launchPackageInstaller(this@MainActivity, apkFile)
            },
            onCleanupUpdateCache = { AndroidApkUpdater.cleanupUpdateCache(this@MainActivity) },
            scope = lifecycleScope
        )
        viewModel.initialize()
        viewModel.startAutoRefreshLoop()

        // Bind live Go core events (pushed from libbox.aar via VPangNApplication) into ViewModel
        lifecycleScope.launch {
            app.liveNotificationState.collectLatest { snap ->
                if (snap.hasLiveUpdate) {
                    viewModel.applyLiveEngineStatus(snap.status)
                    viewModel.applyLiveTraffic(snap.traffic)
                    if (snap.lastError != null) viewModel.applyServiceError(snap.lastError)
                }
            }
        }
        lifecycleScope.launch {
            app.shieldsPulses.collectLatest { ev ->
                viewModel.applyLiveShieldsPulse(ev, app.liveNotificationState.value.shieldsStats)
            }
        }
        lifecycleScope.launch {
            app.coreLogs.collectLatest { logEntry ->
                viewModel.applyLiveLog(logEntry)
            }
        }

        if (intent?.getBooleanExtra(EXTRA_AUTO_CONNECT, false) == true) {
            requestVpnConnect()
        }

        setContent {
            val uiState by viewModel.uiState.collectAsState()
            val configState by viewModel.configState.collectAsState()

            VPangNTheme(
                themeMode = uiState.themeMode,
                dynamicColor = uiState.dynamicColorEnabled
            ) {
                if (!uiState.isReady) {
                    VPangNSplashScreen()
                } else {
                    VPangNMainScaffold(
                        uiState = uiState,
                        configState = configState,
                        viewModel = viewModel
                    )
                }
            }
        }
    }

    private fun requestVpnConnect() {
        val prepareIntent = VpnService.prepare(this)
        if (prepareIntent != null) {
            vpnConsentLauncher.launch(prepareIntent)
        } else {
            launchVpnServiceConnect()
        }
    }

    private fun launchVpnServiceConnect() {
        val intent = Intent(this, VPangNVpnService::class.java).apply {
            action = VPangNVpnService.ACTION_CONNECT
        }
        ContextCompat.startForegroundService(this, intent)
    }

    private fun requestVpnDisconnect() {
        val intent = Intent(this, VPangNVpnService::class.java).apply {
            action = VPangNVpnService.ACTION_DISCONNECT
        }
        startService(intent)
    }

    private fun requestNotificationPermissionIfNeeded() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            if (ContextCompat.checkSelfPermission(this, Manifest.permission.POST_NOTIFICATIONS)
                != PackageManager.PERMISSION_GRANTED
            ) {
                notificationPermissionLauncher.launch(Manifest.permission.POST_NOTIFICATIONS)
            }
        }
    }
}

private data class NavDest(val label: String, val icon: ImageVector)

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun VPangNMainScaffold(
    uiState: io.vpangn.app.viewmodel.VPangNUiState,
    configState: io.vpangn.app.data.BidirectionalConfigState,
    viewModel: VPangNViewModel
) {
    var selectedNav by remember { mutableIntStateOf(0) }
    var showDiagnostics by remember { mutableStateOf(false) }
    val destinations = remember {
        listOf(
            NavDest("儀表板", Icons.Rounded.Dashboard),
            NavDest("節點庫", Icons.Rounded.Public),
            NavDest("策略護盾", Icons.Rounded.Shield),
            NavDest("編輯器", Icons.Rounded.Code),
            NavDest("分應用", Icons.Rounded.Apps)
        )
    }

    Scaffold(
        topBar = {
            TopAppBar(
                navigationIcon = {
                    if (showDiagnostics) {
                        IconButton(onClick = { showDiagnostics = false }) {
                            Icon(Icons.AutoMirrored.Rounded.ArrowBack, contentDescription = "返回")
                        }
                    }
                },
                title = {
                    Column {
                        Text(
                            text = "${VPangNConstants.PRODUCT_NAME} · ${VPangNConstants.PRODUCT_SLOGAN}",
                            style = MaterialTheme.typography.titleMedium,
                            fontWeight = FontWeight.Bold
                        )
                        Text(
                            text = uiState.statusBanner,
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    }
                },
                actions = {
                    IconButton(onClick = { showDiagnostics = !showDiagnostics }) {
                        Icon(
                            Icons.Rounded.Terminal,
                            contentDescription = "診斷與日誌",
                            tint = if (showDiagnostics) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    }
                }
            )
        },
        bottomBar = {
            NavigationBar {
                destinations.forEachIndexed { index, dest ->
                    NavigationBarItem(
                        selected = !showDiagnostics && selectedNav == index,
                        onClick = {
                            showDiagnostics = false
                            selectedNav = index
                        },
                        icon = { Icon(dest.icon, contentDescription = dest.label) },
                        label = { Text(dest.label) }
                    )
                }
            }
        }
    ) { innerPadding ->
        if (showDiagnostics) {
            LogsDiagnosticsScreen(
                uiState = uiState,
                viewModel = viewModel,
                modifier = Modifier.padding(innerPadding)
            )
        } else {
            AnimatedContent(
                targetState = selectedNav,
                transitionSpec = { fadeIn() togetherWith fadeOut() },
                label = "mainTabTransition",
                modifier = Modifier.padding(innerPadding)
            ) { tab ->
                when (tab) {
                    0 -> DashboardScreen(uiState, configState, viewModel, onOpenNodes = { selectedNav = 1 })
                    1 -> NodesScreen(uiState, configState, viewModel)
                    2 -> GroupsAndShieldsScreen(uiState, configState, viewModel)
                    3 -> EditorScreen(uiState, configState, viewModel)
                    else -> PerAppAndSettingsScreen(uiState, configState, viewModel)
                }
            }
        }
    }
}

@Composable
private fun VPangNSplashScreen() {
    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(MaterialTheme.colorScheme.background),
        contentAlignment = Alignment.Center
    ) {
        Column(
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.spacedBy(14.dp)
        ) {
            Image(
                painter = painterResource(id = R.drawable.ic_vpangn_logo),
                contentDescription = "VPangN 唯鵬鵬",
                contentScale = ContentScale.Crop,
                modifier = Modifier
                    .size(96.dp)
                    .clip(RoundedCornerShape(24.dp))
            )
            Text(VPangNConstants.PRODUCT_NAME, style = MaterialTheme.typography.headlineMedium, fontWeight = FontWeight.Bold)
            Text(
                VPangNConstants.PRODUCT_SLOGAN,
                style = MaterialTheme.typography.titleMedium,
                letterSpacing = 6.sp,
                color = VPangNSemanticColors.ElectricBlue
            )
            CircularProgressIndicator(modifier = Modifier.padding(top = 12.dp))
        }
    }
}
