using System.Collections.ObjectModel;
using CommunityToolkit.Mvvm.ComponentModel;
using CommunityToolkit.Mvvm.Input;
using VPangN.CoreClient.Models;
using VPangN.CoreClient.Services;

namespace VPangN.CoreClient.ViewModels;

public sealed record TrafficSample(double UploadBytesPerSec, double DownloadBytesPerSec);

/// <summary>
/// Root MVVM ViewModel coordinating Dashboard, Nodes, Policy Groups, Shields,
/// Three-Layer Bidirectional Editor, and Settings against live vpangn-core APIs.
/// </summary>
public sealed partial class MainViewModel : ObservableObject
{
    private readonly Action<Action> _dispatchUI;
    private CoreApiClient? _api;
    private CoreWebSocketClient? _ws;
    private CancellationTokenSource? _autoRefreshCts;

    public BidirectionalConfigStore ConfigStore { get; } = new();

    // --- Core Connectivity & Brand Splash ---
    [ObservableProperty] private bool _isCoreReady;
    [ObservableProperty] private bool _isBusy;
    [ObservableProperty] private string _coreVersion = "Phase 1 · sing-box";
    [ObservableProperty] private string _statusBannerMessage = "正在喚醒 VPangN 核心中樞…";
    [ObservableProperty] private string? _lastError;

    // --- Hero Connection & Semantic State ---
    [ObservableProperty] private bool _isConnected;
    [ObservableProperty] private string _semanticState = VPangNConstants.SemanticDisconnected;
    [ObservableProperty] private string _statusTitle = "未連線";
    [ObservableProperty] private string _statusSubtitle = "點擊按鈕即刻透過內建 WARP 秒連";
    [ObservableProperty] private string _activeMode = VPangNConstants.ModeWarp;
    [ObservableProperty] private string _routingMode = VPangNConstants.RoutingModeRule;
    [ObservableProperty] private string _selectedOutbound = VPangNConstants.TagWarpBuiltin;
    [ObservableProperty] private string _resolvedOutbound = string.Empty;
    [ObservableProperty] private string _activeOutboundDisplay = "內建 WARP";
    [ObservableProperty] private bool _warpChainEnabled;
    [ObservableProperty] private string _mixedListenDisplay = "127.0.0.1:20808";
    [ObservableProperty] private string _uptimeDisplay = "00:00";

    // --- Live Exit IP, Active Real Delay (60s auto-refresh) & Diagnostics ---
    [ObservableProperty] private string _exitIpSummary = "點擊右側按鈕驗證真實出口 IP 與 WARP 狀態";
    [ObservableProperty] private ExitIPCheckResult? _lastExitIpCheck;
    [ObservableProperty] private int _activeRealDelayMs;
    [ObservableProperty] private string _activeRealDelayDisplay = "-- ms";
    [ObservableProperty] private bool _isRefreshingActiveDelay;
    [ObservableProperty] private string _activeDelayLastUpdatedDisplay = "連線後每 60 秒自動刷新";
    [ObservableProperty] private bool _isUpdatingShields;
    [ObservableProperty] private bool _isTestingNodes;
    public ObservableCollection<SubscriptionConfig> Subscriptions { get; } = [];
    public ObservableCollection<LogEntryDto> Logs { get; } = [];
    public ObservableCollection<ActiveConnectionInfoDto> ActiveConnectionsList { get; } = [];
    public event Action? LogsUpdated;

    // --- Windows Desktop UX (Close-to-Tray, Disconnect-on-Exit, Auto-Start, Native WinINet Proxy) ---
    public bool ManageWindowsSystemProxy { get; set; }
    [ObservableProperty] private bool _closeToTrayEnabled = true;
    [ObservableProperty] private bool _disconnectOnExit = true;
    [ObservableProperty] private bool _autoStartEnabled = WindowsSystemProxy.IsAutoStartEnabled();

    // --- Dynamic Zero-Waste Auto-Updater ---
    [ObservableProperty] private bool _isCheckingUpdate;
    [ObservableProperty] private bool _isDownloadingUpdate;
    [ObservableProperty] private bool _hasAvailableUpdate;
    [ObservableProperty] private double _updateDownloadProgress;
    [ObservableProperty] private string _updateStatusSummary = "啟動時自動偵測最新版本（零暫存浪費）";
    [ObservableProperty] private UpdateInfoResponse? _availableUpdate;
    public Func<Task>? PrepareAppExitForUpdateRequested { get; set; }

    // --- Live Traffic & Smooth Curve Ring Buffer ---
    [ObservableProperty] private string _uploadSpeedDisplay = "0 B/s";
    [ObservableProperty] private string _downloadSpeedDisplay = "0 B/s";
    [ObservableProperty] private string _uploadTotalDisplay = "0 B";
    [ObservableProperty] private string _downloadTotalDisplay = "0 B";
    [ObservableProperty] private long _activeConnections;
    public ObservableCollection<TrafficSample> TrafficHistory { get; } = [];
    public event Action? TrafficHistoryUpdated;

    // --- VPangN Shields Telemetry & Pulse ---
    [ObservableProperty] private string _shieldsLevel = VPangNConstants.ShieldsStandard;
    [ObservableProperty] private bool _blockQuicForAds = true;
    [ObservableProperty] private long _todayBlockedCount;
    [ObservableProperty] private string _todaySavedTrafficDisplay = "0 B";
    [ObservableProperty] private long _totalBlockedCount;
    [ObservableProperty] private string _lastBlockedDomain = "尚無攔截紀錄";
    public ObservableCollection<DomainCount> TopBlockedDomains { get; } = [];
    public ObservableCollection<BlockedEvent> RecentBlockedEvents { get; } = [];
    public ObservableCollection<ShieldListConfig> ShieldLists { get; } = [];
    public event Action<BlockedEvent>? ShieldsPulseTriggered;

    // --- Nodes & WARP ---
    [ObservableProperty] private string _nodeSearchQuery = string.Empty;
    [ObservableProperty] private string _warpEndpointDisplay = "engage.cloudflareclient.com:2408";
    [ObservableProperty] private string _warpLatencyDisplay = "未測速";
    [ObservableProperty] private string _warpAccountStatus = "開箱自動註冊就緒";
    public ObservableCollection<NodeConfig> Nodes { get; } = [];
    public ObservableCollection<string> QuickSwitchTargets { get; } = [];

    // --- Visual Policy Groups ---
    public ObservableCollection<PolicyGroupConfig> Groups { get; } = [];
    public Dictionary<string, string> LiveGroupSelections { get; private set; } = new();
    public event Action? GroupsStateChanged;

    // --- Three-Layer Editor State ---
    [ObservableProperty] private NodeConfig? _editingNode;
    [ObservableProperty] private int _editingNodeIndex = -1;
    [ObservableProperty] private string _editorRawJson = "{}";
    [ObservableProperty] private string _editorJsonSchema = "{}";
    [ObservableProperty] private bool _isConfigDirty;
    [ObservableProperty] private bool _isConfigValid = true;
    [ObservableProperty] private string _validationSummary = "設定校驗通過";
    [ObservableProperty] private string _nodePingTestResult = string.Empty;
    [ObservableProperty] private string _ruleTestInput = "https://api.openai.com/v1/chat";
    [ObservableProperty] private RuleMatchResult? _lastRuleTestResult;
    public ObservableCollection<RouteRuleConfig> RoutingRules { get; } = [];
    public ObservableCollection<RuleSetConfig> RuleSets { get; } = [];
    public ObservableCollection<ValidationError> ValidationMessages { get; } = [];
    public event Action<string, IReadOnlyList<JsonDiagnostic>, ConfigChangeOrigin>? CodeEditorSyncRequested;

    // --- Settings / Theme ---
    [ObservableProperty] private string _selectedTheme = "Default"; // Default | Dark | Light
    [ObservableProperty] private bool _labsHttpsRewriteEnabled;
    public event Action<string>? ThemeChangeRequested;

    // --- Phase 3: Windows Elevated Service, WinTUN, DNS Leak Guard & Netwatch ---
    [ObservableProperty] private string _transportModeLabel = "本機使用者模式 (HTTP)";
    [ObservableProperty] private bool _isServiceMode;
    [ObservableProperty] private bool _isCoreElevated;
    [ObservableProperty] private bool _isWintunEmbedded = true;
    [ObservableProperty] private bool _isTunEnabled;
    [ObservableProperty] private bool _setSystemProxyEnabled = true;
    [ObservableProperty] private bool _strictRouteEnabled = true;
    [ObservableProperty] private bool _preventDnsLeakEnabled = true;
    [ObservableProperty] private bool _dnsLeakProtected = true;
    [ObservableProperty] private string _dnsLeakAuditSummary = "零洩漏保護就緒（DoH 加密解析）";
    [ObservableProperty] private string _ipcPipeDisplay = NamedPipeTransport.DefaultPipeName;
    [ObservableProperty] private bool _windowsServiceInstalled;
    [ObservableProperty] private bool _windowsServiceRunning;
    [ObservableProperty] private string _windowsServiceStateLabel = "尚未安裝（本機使用者模式）";
    [ObservableProperty] private long _networkRecoveryCount;
    [ObservableProperty] private string _lastNetworkRecoverySummary = "網路拓撲監控中（斷網自動重連待命）";
    public Func<CancellationToken, Task>? ReconnectCoreRequested { get; set; }
    public event Action<NetworkRecoveryEventDto>? NetworkRecoveryTriggered;

    public MainViewModel(Action<Action>? uiDispatcher = null)
    {
        _dispatchUI = uiDispatcher ?? (a => a());

        // Pre-fill 40 zero samples for an immediately smooth baseline curve
        for (int i = 0; i < 40; i++)
        {
            TrafficHistory.Add(new TrafficSample(0, 0));
        }

        ConfigStore.ConfigChanged += OnStoreConfigChanged;
        ConfigStore.ValidationUpdated += OnStoreValidationUpdated;
    }

    public async Task InitializeAsync(CoreApiClient api, CoreWebSocketClient? ws = null, CancellationToken ct = default)
    {
        _api = api;
        _ws = ws;

        try
        {
            var health = await api.GetHealthAsync(ct).ConfigureAwait(false);
            var statusEnv = await api.GetStatusAsync(ct).ConfigureAwait(false);
            var cfg = await api.GetConfigAsync(ct).ConfigureAwait(false);
            var jsonSchema = await api.GetJsonSchemaRawAsync(ct).ConfigureAwait(false);
            SystemStatusResponse? sysStatus = null;
            try
            {
                sysStatus = await api.GetSystemStatusAsync(ct).ConfigureAwait(false);
            }
            catch
            {
                // Backward-compatible with pre-Phase 3 core binaries
            }

            _dispatchUI(() =>
            {
                CoreVersion = $"{health.Product} ({health.Slogan}) · Core {health.Version}";
                EditorJsonSchema = jsonSchema;
                TransportModeLabel = api.IsNamedPipe ? "背景系統服務 (Named Pipe)" : "本機使用者模式 (HTTP)";
                ConfigStore.LoadFromServer(cfg);
                ApplyStatusEnvelope(statusEnv);
                if (sysStatus is not null) ApplySystemStatus(sysStatus);
                RefreshWindowsServiceState();
                IsCoreReady = true;
                StatusBannerMessage = api.IsNamedPipe ? "已連線至背景系統服務（WinTUN 就緒）" : "核心已就緒";
                LastError = null;
            });

            if (_ws is not null)
            {
                _ws.SnapshotReceived += snap => _dispatchUI(() => ApplyStatusEnvelope(snap));
                _ws.StatusReceived += st => _dispatchUI(() => ApplyEngineStatus(st));
                _ws.TrafficReceived += tr => _dispatchUI(() => ApplyTrafficStats(tr));
                _ws.ShieldsPulseReceived += (ev, stats) => _dispatchUI(() =>
                {
                    ApplyShieldsStats(stats);
                    LastBlockedDomain = $"{ev.Domain} ({ev.Network.ToUpperInvariant()})";
                    ShieldsPulseTriggered?.Invoke(ev);
                });
                _ws.NetworkRecoveryReceived += ev => _dispatchUI(() =>
                {
                    NetworkRecoveryCount++;
                    LastNetworkRecoverySummary = ev.ResetSucceeded
                        ? $"已自動重連（{FormatRecoveryReason(ev.Reason)} · {DateTime.Now:HH:mm:ss}）"
                        : $"重連異常：{ev.Error}";
                    StatusBannerMessage = LastNetworkRecoverySummary;
                    NetworkRecoveryTriggered?.Invoke(ev);
                });
                _ws.LogReceived += log => _dispatchUI(() =>
                {
                    Logs.Add(log);
                    while (Logs.Count > 250) Logs.RemoveAt(0);
                    LogsUpdated?.Invoke();
                });
                _ws.ShieldsUpdatedReceived += summary =>
                {
                    _ = ReloadConfigAfterShieldsSyncAsync(summary);
                };
                _ws.Start();
            }

            StartActiveDelayAutoRefreshLoop();
            if (statusEnv.Engine.Running)
            {
                _ = RefreshActiveDelayAsync();
            }

            // Load initial logs snapshot in background
            _ = RefreshLogsAsync(ct);

            // Clean any stale temp update leftovers & silently check GitHub Releases for updates after 4s
            WindowsAutoUpdater.CleanupTempUpdates();
            _ = Task.Run(async () =>
            {
                try
                {
                    await Task.Delay(4000, CancellationToken.None).ConfigureAwait(false);
                    await CheckForUpdatesAsync(silent: true).ConfigureAwait(false);
                }
                catch { }
            });
        }
        catch (Exception ex)
        {
            _dispatchUI(() =>
            {
                LastError = $"無法連線至 vpangn-core：{ex.Message}";
                StatusBannerMessage = "核心未連線";
            });
        }
    }

    [RelayCommand]
    public async Task ToggleConnectionAsync()
    {
        if (_api is null || IsBusy) return;
        IsBusy = true;
        LastError = null;
        try
        {
            EngineStatus st;
            if (IsConnected)
            {
                StatusBannerMessage = "正在中斷連線…";
                st = await _api.DisconnectAsync().ConfigureAwait(false);
            }
            else
            {
                StatusBannerMessage = "正在連線（啟動 WARP / 代理核心）…";
                st = await _api.ConnectAsync().ConfigureAwait(false);
            }
            _dispatchUI(() =>
            {
                ApplyEngineStatus(st);
                StatusBannerMessage = st.Running ? "已連線" : "已中斷連線";
            });
            if (st.Running)
            {
                _ = RefreshActiveDelayAsync();
                _ = CheckExitIPAsync();
            }
            else
            {
                _dispatchUI(() =>
                {
                    LastExitIpCheck = null;
                    ExitIpSummary = "未連線 · 點擊大按鈕一鍵秒連";
                    ActiveRealDelayMs = 0;
                    ActiveRealDelayDisplay = "-- ms";
                    ActiveDelayLastUpdatedDisplay = "連線後每 60 秒自動刷新";
                });
            }
        }
        catch (Exception ex)
        {
            _dispatchUI(() =>
            {
                LastError = ex.Message;
                StatusBannerMessage = "連線操作失敗";
            });
        }
        finally
        {
            _dispatchUI(() => IsBusy = false);
        }
    }

    [RelayCommand]
    public async Task SwitchOutboundAsync((string GroupTag, string OutboundTag) args)
    {
        await SelectGroupOutboundAsync(args.GroupTag, args.OutboundTag).ConfigureAwait(false);
    }

    public async Task SelectGroupOutboundAsync(string groupTag, string outboundTag, CancellationToken ct = default)
    {
        if (_api is null || string.IsNullOrWhiteSpace(groupTag) || string.IsNullOrWhiteSpace(outboundTag)) return;
        try
        {
            if (IsConnected)
            {
                var resp = await _api.SelectOutboundAsync(groupTag, outboundTag, ct).ConfigureAwait(false);
                if (groupTag == VPangNConstants.TagProxySelect)
                {
                    var inferredMode = InferActiveModeForOutbound(outboundTag);
                    ConfigStore.CommitVisualChange(cfg =>
                    {
                        cfg.Meta.ActiveMode = inferredMode;
                        var grp = cfg.Groups.FirstOrDefault(g => g.Tag == groupTag);
                        if (grp is not null) grp.Selected = outboundTag;
                        cfg.Meta.SelectedNodeId = outboundTag;
                    }, ConfigChangeOrigin.QuickAction);
                    await ConfigStore.SaveToCoreAsync(_api, reload: false, ct).ConfigureAwait(false);
                }
                _dispatchUI(() =>
                {
                    ApplyEngineStatus(resp.Status);
                    if (groupTag == VPangNConstants.TagProxySelect)
                    {
                        ActiveMode = InferActiveModeForOutbound(outboundTag);
                    }
                    StatusBannerMessage = $"已熱切換 {groupTag} → {Formatters.FormatOutboundLabel(outboundTag, Subscriptions)}（{resp.SwitchMicrosec / 1000.0:0.00} ms · 不斷流）";
                    LastError = null;
                });
                if (groupTag == VPangNConstants.TagProxySelect)
                {
                    _ = RefreshActiveDelayAsync();
                }
            }
            else
            {
                ConfigStore.CommitVisualChange(cfg =>
                {
                    var grp = cfg.Groups.FirstOrDefault(g => g.Tag == groupTag);
                    if (grp is not null) grp.Selected = outboundTag;
                    if (groupTag == cfg.Meta.SelectedGroup)
                    {
                        cfg.Meta.SelectedNodeId = outboundTag;
                        cfg.Meta.ActiveMode = InferActiveModeForOutbound(outboundTag);
                    }
                }, ConfigChangeOrigin.QuickAction);
                await ConfigStore.SaveToCoreAsync(_api, reload: false, ct).ConfigureAwait(false);
                _dispatchUI(() =>
                {
                    SelectedOutbound = outboundTag;
                    if (groupTag == VPangNConstants.TagProxySelect)
                    {
                        ActiveMode = InferActiveModeForOutbound(outboundTag);
                    }
                    StatusBannerMessage = $"已預選 {groupTag} → {Formatters.FormatOutboundLabel(outboundTag, Subscriptions)}";
                });
            }
        }
        catch (Exception ex)
        {
            _dispatchUI(() => LastError = $"熱切換失敗：{ex.Message}");
        }
    }

    private static string InferActiveModeForOutbound(string outboundTag) => outboundTag switch
    {
        VPangNConstants.TagWarpBuiltin => VPangNConstants.ModeWarp,
        VPangNConstants.TagWarpChain => VPangNConstants.ModeChainWarp,
        _ => VPangNConstants.ModeCustom
    };

    private static string ResolveBestCustomOutbound(VPangNConfig cfg, string currentSelected)
    {
        bool IsCustomTag(string? tag)
        {
            if (string.IsNullOrWhiteSpace(tag)) return false;
            if (tag is VPangNConstants.TagWarpBuiltin or VPangNConstants.TagWarpChain or VPangNConstants.TagDirect or VPangNConstants.TagReject)
                return false;
            if (tag == VPangNConstants.TagAutoUrlTest) return cfg.Nodes.Count > 1;
            if (tag.StartsWith("sub-auto-", StringComparison.OrdinalIgnoreCase))
            {
                return cfg.Subscriptions.Any(s =>
                    s.NodeCount > 0 && string.Equals(
                        string.IsNullOrWhiteSpace(s.AutoGroupTag) ? $"sub-auto-{(s.Id.Length > 12 ? s.Id[..12] : s.Id)}" : s.AutoGroupTag,
                        tag, StringComparison.OrdinalIgnoreCase));
            }
            return cfg.Nodes.Any(n => n.Enabled && string.Equals(n.Tag, tag, StringComparison.OrdinalIgnoreCase));
        }

        if (IsCustomTag(currentSelected)) return currentSelected;

        var firstSub = cfg.Subscriptions.FirstOrDefault(s => s.NodeCount > 0);
        if (firstSub is not null)
        {
            return string.IsNullOrWhiteSpace(firstSub.AutoGroupTag)
                ? $"sub-auto-{(firstSub.Id.Length > 12 ? firstSub.Id[..12] : firstSub.Id)}"
                : firstSub.AutoGroupTag;
        }
        if (cfg.Nodes.Count(n => n.Enabled) > 1) return VPangNConstants.TagAutoUrlTest;
        return cfg.Nodes.FirstOrDefault(n => n.Enabled)?.Tag ?? VPangNConstants.TagWarpBuiltin;
    }

    public async Task SetModeAsync(string mode, bool? chainWarp = null, CancellationToken ct = default)
    {
        if (_api is null) return;
        // Respect explicit chainWarp == false when turning OFF the Chain Detour switch!
        bool wantsChain = chainWarp.HasValue ? chainWarp.Value : (mode == VPangNConstants.ModeChainWarp);
        string effectiveMode = wantsChain
            ? VPangNConstants.ModeChainWarp
            : (mode == VPangNConstants.ModeChainWarp
                ? (ConfigStore.CurrentConfig.Nodes.Any(n => n.Enabled) ? VPangNConstants.ModeCustom : VPangNConstants.ModeWarp)
                : mode);
        bool wantsCustom = effectiveMode == VPangNConstants.ModeCustom || wantsChain;
        if (wantsCustom && ConfigStore.CurrentConfig.Nodes.Count(n => n.Enabled) == 0)
        {
            _dispatchUI(() =>
            {
                WarpChainEnabled = false;
                OnPropertyChanged(nameof(WarpChainEnabled));
                LastError = "尚未匯入任何自訂節點：請先至「節點庫 & WARP」貼上節點連結或訂閱後，再切換自訂節點／鏈式落地模式。";
            });
            return;
        }

        bool prevChainEnabled = ConfigStore.CurrentConfig.Warp.ChainDetour.Enabled;
        string prevUpstream = ConfigStore.CurrentConfig.Warp.ChainDetour.UpstreamTag ?? string.Empty;
        string targetOutbound = VPangNConstants.TagWarpBuiltin;
        bool needsEngineReload = false;

        try
        {
            ConfigStore.CommitVisualChange(cfg =>
            {
                cfg.Meta.ActiveMode = effectiveMode;
                if (effectiveMode == VPangNConstants.ModeWarp)
                {
                    cfg.Warp.Enabled = true;
                    cfg.Warp.ChainDetour.Enabled = false;
                    targetOutbound = VPangNConstants.TagWarpBuiltin;
                }
                else if (effectiveMode == VPangNConstants.ModeChainWarp)
                {
                    cfg.Warp.Enabled = true;
                    cfg.Warp.ChainDetour.Enabled = true;
                    var upstream = ResolveBestCustomOutbound(cfg, SelectedOutbound);
                    // WireGuard detour prefers a concrete node or auto-group; pick concrete node if upstream is virtual
                    var concreteUpstream = cfg.Nodes.FirstOrDefault(n => n.Enabled && string.Equals(n.Tag, upstream, StringComparison.OrdinalIgnoreCase))?.Tag
                        ?? cfg.Nodes.FirstOrDefault(n => n.Enabled)?.Tag
                        ?? upstream;
                    cfg.Warp.ChainDetour.UpstreamTag = concreteUpstream;
                    targetOutbound = VPangNConstants.TagWarpChain;
                }
                else // ModeCustom
                {
                    cfg.Warp.ChainDetour.Enabled = false;
                    targetOutbound = ResolveBestCustomOutbound(cfg, SelectedOutbound);
                }

                var proxyGroup = cfg.Groups.FirstOrDefault(g => g.Tag == VPangNConstants.TagProxySelect);
                if (proxyGroup is not null)
                {
                    proxyGroup.Selected = targetOutbound;
                }
                cfg.Meta.SelectedNodeId = targetOutbound;

                needsEngineReload = cfg.Warp.ChainDetour.Enabled != prevChainEnabled
                    || (cfg.Warp.ChainDetour.Enabled && !string.Equals(cfg.Warp.ChainDetour.UpstreamTag, prevUpstream, StringComparison.Ordinal));
            }, ConfigChangeOrigin.QuickAction);

            if (IsConnected && !needsEngineReload)
            {
                // Zero-restart millisecond hot-switch!
                await ConfigStore.SaveToCoreAsync(_api, reload: false, ct).ConfigureAwait(false);
                var switchResp = await _api.SelectOutboundAsync(VPangNConstants.TagProxySelect, targetOutbound, ct).ConfigureAwait(false);
                var modeLabel = effectiveMode switch
                {
                    VPangNConstants.ModeWarp => "內建 WARP",
                    VPangNConstants.ModeChainWarp => "自訂節點 + WARP 鏈式落地",
                    _ => $"自訂節點（{Formatters.FormatOutboundLabel(targetOutbound, Subscriptions)}）"
                };
                _dispatchUI(() =>
                {
                    ApplyEngineStatus(switchResp.Status);
                    ActiveMode = effectiveMode;
                    LastError = null;
                    StatusBannerMessage = $"已切換至 {modeLabel}（{switchResp.SwitchMicrosec / 1000.0:0.00} ms · 不斷流）";
                });
            }
            else
            {
                await ConfigStore.SaveToCoreAsync(_api, reload: IsConnected, ct).ConfigureAwait(false);
                var env = await _api.GetStatusAsync(ct).ConfigureAwait(false);
                var modeLabel = effectiveMode switch
                {
                    VPangNConstants.ModeWarp => "內建 WARP",
                    VPangNConstants.ModeChainWarp => "自訂節點 + WARP 鏈式落地",
                    _ => $"自訂節點（{Formatters.FormatOutboundLabel(targetOutbound, Subscriptions)}）"
                };
                _dispatchUI(() =>
                {
                    ApplyStatusEnvelope(env);
                    ActiveMode = effectiveMode;
                    SelectedOutbound = targetOutbound;
                    LastError = null;
                    StatusBannerMessage = $"已切換至 {modeLabel}";
                });
            }

            if (IsConnected)
            {
                _ = RefreshActiveDelayAsync();
                _ = CheckExitIPAsync();
            }
        }
        catch (Exception ex)
        {
            _dispatchUI(() =>
            {
                WarpChainEnabled = ConfigStore.CurrentConfig.Warp.ChainDetour.Enabled;
                OnPropertyChanged(nameof(WarpChainEnabled));
                LastError = $"切換模式失敗：{ex.Message}";
            });
        }
    }

    public async Task CheckForUpdatesAsync(bool silent = false, CancellationToken ct = default)
    {
        if (_api is null || IsCheckingUpdate) return;
        _dispatchUI(() =>
        {
            IsCheckingUpdate = true;
            if (!silent) UpdateStatusSummary = "正在向 GitHub Releases 偵測最新版本…";
        });
        try
        {
            var info = await _api.CheckUpdateAsync("windows", CoreProcessManager.ExpectedCoreVersion, ct).ConfigureAwait(false);
            _dispatchUI(() =>
            {
                AvailableUpdate = info;
                HasAvailableUpdate = info.HasUpdate;
                if (info.HasUpdate)
                {
                    var sizeText = info.AssetSizeBytes > 0 ? $"（{Formatters.FormatBytes(info.AssetSizeBytes)}）" : string.Empty;
                    UpdateStatusSummary = $"發現新版本 v{info.LatestVersion}{sizeText}！點擊立即覆蓋更新（自動清除安裝檔，零空間浪費）";
                    if (!silent) StatusBannerMessage = $"發現新版 VPangN v{info.LatestVersion}";
                }
                else
                {
                    UpdateStatusSummary = $"目前已是最新版本 v{info.CurrentVersion}（已於 {DateTime.Now:HH:mm} 檢查）";
                    if (!silent) StatusBannerMessage = $"VPangN v{info.CurrentVersion} 已是最新版本";
                }
                if (!silent) LastError = null;
            });
        }
        catch (Exception ex)
        {
            if (!silent)
            {
                _dispatchUI(() =>
                {
                    UpdateStatusSummary = $"檢查更新失敗：{ex.Message}";
                    LastError = $"檢查更新失敗：{ex.Message}";
                });
            }
        }
        finally
        {
            _dispatchUI(() => IsCheckingUpdate = false);
        }
    }

    public async Task DownloadAndApplyUpdateAsync(CancellationToken ct = default)
    {
        if (IsDownloadingUpdate || AvailableUpdate is null || !AvailableUpdate.HasUpdate) return;
        if (!OperatingSystem.IsWindows()) return;

        _dispatchUI(() =>
        {
            IsDownloadingUpdate = true;
            UpdateDownloadProgress = 0;
            UpdateStatusSummary = $"正在下載 VPangN v{AvailableUpdate.LatestVersion}（驗證 SHA-256）…";
            LastError = null;
        });

        try
        {
            var progress = new Progress<(long Downloaded, long Total)>(p =>
            {
                double pct = p.Total > 0 ? Math.Clamp((double)p.Downloaded / p.Total * 100.0, 0, 100) : 0;
                _dispatchUI(() =>
                {
                    UpdateDownloadProgress = pct;
                    UpdateStatusSummary = p.Total > 0
                        ? $"正在下載 v{AvailableUpdate.LatestVersion}：{pct:0.0}%（{Formatters.FormatBytes(p.Downloaded)} / {Formatters.FormatBytes(p.Total)}）"
                        : $"正在下載 v{AvailableUpdate.LatestVersion}：{Formatters.FormatBytes(p.Downloaded)}";
                });
            });

            var proxyHint = IsConnected ? MixedListenDisplay : null;
            var zipPath = await WindowsAutoUpdater.DownloadVerifiedPackageAsync(
                AvailableUpdate,
                fallbackProxyListen: proxyHint,
                progress: progress,
                ct: ct).ConfigureAwait(false);

            _dispatchUI(() =>
            {
                UpdateDownloadProgress = 100;
                UpdateStatusSummary = "下載與 SHA-256 驗證通過！正在原位覆蓋更新並自動清理暫存檔…";
                StatusBannerMessage = "正在套用更新並重新啟動 VPangN…";
            });

            var installDir = AppContext.BaseDirectory.TrimEnd(Path.DirectorySeparatorChar, Path.AltDirectorySeparatorChar);
            WindowsAutoUpdater.LaunchInPlaceSelfDeletingUpdater(zipPath, installDir, Environment.ProcessId);

            if (PrepareAppExitForUpdateRequested is not null)
            {
                await PrepareAppExitForUpdateRequested().ConfigureAwait(false);
            }
        }
        catch (Exception ex)
        {
            WindowsAutoUpdater.CleanupTempUpdates();
            _dispatchUI(() =>
            {
                UpdateStatusSummary = $"下載更新失敗（已自動清理暫存檔）：{ex.Message}";
                LastError = $"下載更新失敗：{ex.Message}";
            });
        }
        finally
        {
            _dispatchUI(() => IsDownloadingUpdate = false);
        }
    }

    public async Task SetDisconnectOnExitAsync(bool enabled, CancellationToken ct = default)
    {
        DisconnectOnExit = enabled;
        if (_api is null) return;
        try
        {
            ConfigStore.CommitVisualChange(cfg =>
            {
                cfg.Meta.DisconnectOnExit = enabled;
            }, ConfigChangeOrigin.QuickAction);
            await ConfigStore.SaveToCoreAsync(_api, reload: false, ct).ConfigureAwait(false);
            _dispatchUI(() =>
            {
                StatusBannerMessage = enabled
                    ? "已開啟：程式退出或異常時自動斷開 VPN 並還原系統代理"
                    : "已關閉：程式退出後背景 VPN 將維持運行（下次開啟自動接管狀態）";
                LastError = null;
            });
        }
        catch (Exception ex)
        {
            _dispatchUI(() => LastError = $"儲存退出行為失敗：{ex.Message}");
        }
    }

    [RelayCommand]
    public async Task ClearCacheAsync()
    {
        if (IsBusy) return;
        IsBusy = true;
        LastError = null;
        try
        {
            _dispatchUI(() => StatusBannerMessage = "正在清除快取、規則集與修復異常狀態…");
            var (updRemoved, updFreed) = WindowsAutoUpdater.CleanupTempUpdates();
            if (_api is not null)
            {
                try
                {
                    var resp = await _api.ClearCacheAsync().ConfigureAwait(false);
                    if (ManageWindowsSystemProxy)
                    {
                        WindowsSystemProxy.Clear();
                    }
                    var cfg = await _api.GetConfigAsync().ConfigureAwait(false);
                    var totalRemoved = resp.RemovedFiles + updRemoved;
                    var totalFreed = resp.FreedBytes + updFreed;
                    _dispatchUI(() =>
                    {
                        ConfigStore.LoadFromServer(cfg);
                        ApplyEngineStatus(resp.Status);
                        Logs.Clear();
                        LogsUpdated?.Invoke();
                        ActiveRealDelayMs = 0;
                        ActiveRealDelayDisplay = "-- ms";
                        StatusBannerMessage = $"快取已清除（移除 {totalRemoved} 個快取檔，釋放 {Formatters.FormatBytes(totalFreed)}）";
                        LastError = null;
                    });
                    return;
                }
                catch
                {
                    // Fall through to emergency local state reset if core is unresponsive
                }
            }

            var (removed, freed) = CoreProcessManager.EmergencyResetLocalState();
            _dispatchUI(() =>
            {
                IsConnected = false;
                SemanticState = VPangNConstants.SemanticDisconnected;
                StatusTitle = "未連線";
                StatusBannerMessage = $"已完成緊急修復與快取清除（移除 {removed + updRemoved} 個檔案，釋放 {Formatters.FormatBytes(freed + updFreed)}），正在重新連線核心…";
            });

            if (ReconnectCoreRequested is not null)
            {
                await ReconnectCoreRequested(CancellationToken.None).ConfigureAwait(false);
            }
        }
        catch (Exception ex)
        {
            _dispatchUI(() => LastError = $"清除快取失敗：{ex.Message}");
        }
        finally
        {
            _dispatchUI(() => IsBusy = false);
        }
    }

    public async Task SetShieldsLevelAsync(string level, bool? blockQuic = null, CancellationToken ct = default)
    {
        if (_api is null) return;
        try
        {
            var resp = await _api.SetShieldsLevelAsync(level, blockQuic, ct).ConfigureAwait(false);
            var cfg = await _api.GetConfigAsync(ct).ConfigureAwait(false);
            _dispatchUI(() =>
            {
                ConfigStore.LoadFromServer(cfg);
                ApplyEngineStatus(resp.Status);
                ShieldsLevel = resp.Level;
                BlockQuicForAds = resp.BlockQuicForAds;
                StatusBannerMessage = $"VPangN Shields 已切換為 {level}";
            });
        }
        catch (Exception ex)
        {
            _dispatchUI(() => LastError = $"切換護盾失敗：{ex.Message}");
        }
    }

    public async Task<ImportUriResponse?> ImportNodesFromTextAsync(string text, CancellationToken ct = default)
    {
        if (_api is null || string.IsNullOrWhiteSpace(text)) return null;
        try
        {
            var res = await _api.ImportUriAsync(text, addToConfig: true, ct).ConfigureAwait(false);
            var cfg = await _api.GetConfigAsync(ct).ConfigureAwait(false);
            _dispatchUI(() =>
            {
                ConfigStore.LoadFromServer(cfg);
                StatusBannerMessage = $"已成功匯入 {res.Count} 個節點";
                LastError = null;
            });
            return res;
        }
        catch (Exception ex)
        {
            _dispatchUI(() => LastError = $"匯入節點失敗：{ex.Message}");
            return null;
        }
    }

    public async Task<ImportSubscriptionResponse?> ImportSubscriptionAsync(string url, string name, CancellationToken ct = default)
    {
        if (_api is null || string.IsNullOrWhiteSpace(url)) return null;
        try
        {
            StatusBannerMessage = "正在拉取並解析訂閱（支援 Base64 / URI / Clash YAML / sing-box）…";
            var res = await _api.ImportSubscriptionAsync(url, name, addToConfig: true, ct).ConfigureAwait(false);
            var cfg = await _api.GetConfigAsync(ct).ConfigureAwait(false);
            var env = await _api.GetStatusAsync(ct).ConfigureAwait(false);
            _dispatchUI(() =>
            {
                ConfigStore.LoadFromServer(cfg);
                ApplyStatusEnvelope(env);
                var subTitle = res.Subscription?.Name ?? name;
                StatusBannerMessage = $"訂閱「{subTitle}」同步完成（{res.Nodes.Count} 個節點），已建立自動選最快群組，正在自動測速…";
                LastError = null;
            });
            if (res.Subscription is not null && res.Nodes.Count > 0)
            {
                _ = TestNodesAsync("tcping", subscriptionId: res.Subscription.Id, ct: ct);
            }
            return res;
        }
        catch (Exception ex)
        {
            _dispatchUI(() => LastError = $"拉取訂閱失敗：{ex.Message}");
            return null;
        }
    }

    public async Task UpdateSubscriptionAsync(string subscriptionId, CancellationToken ct = default)
    {
        if (_api is null || string.IsNullOrWhiteSpace(subscriptionId)) return;
        try
        {
            StatusBannerMessage = "正在更新訂閱節點與剩餘流量…";
            var res = await _api.UpdateSubscriptionAsync(subscriptionId, ct).ConfigureAwait(false);
            var cfg = await _api.GetConfigAsync(ct).ConfigureAwait(false);
            _dispatchUI(() =>
            {
                ConfigStore.LoadFromServer(cfg);
                StatusBannerMessage = $"已更新訂閱「{res.Subscription?.Name}」（共 {res.NodesCount} 個節點）";
                LastError = null;
            });
            _ = TestNodesAsync("tcping", subscriptionId: subscriptionId, ct: ct);
        }
        catch (Exception ex)
        {
            _dispatchUI(() => LastError = $"更新訂閱失敗：{ex.Message}");
        }
    }

    public async Task UpdateAllSubscriptionsAsync(CancellationToken ct = default)
    {
        if (_api is null) return;
        try
        {
            StatusBannerMessage = "正在同步全部訂閱…";
            var res = await _api.UpdateAllSubscriptionsAsync(ct).ConfigureAwait(false);
            var cfg = await _api.GetConfigAsync(ct).ConfigureAwait(false);
            _dispatchUI(() =>
            {
                ConfigStore.LoadFromServer(cfg);
                StatusBannerMessage = $"已同步 {res.Updated} 個訂閱來源";
                LastError = null;
            });
        }
        catch (Exception ex)
        {
            _dispatchUI(() => LastError = $"批次更新訂閱失敗：{ex.Message}");
        }
    }

    public async Task DeleteSubscriptionAsync(string subscriptionId, CancellationToken ct = default)
    {
        if (_api is null || string.IsNullOrWhiteSpace(subscriptionId)) return;
        try
        {
            var res = await _api.DeleteSubscriptionAsync(subscriptionId, ct).ConfigureAwait(false);
            var cfg = await _api.GetConfigAsync(ct).ConfigureAwait(false);
            var env = await _api.GetStatusAsync(ct).ConfigureAwait(false);
            _dispatchUI(() =>
            {
                ConfigStore.LoadFromServer(cfg);
                ApplyStatusEnvelope(env);
                StatusBannerMessage = $"已刪除訂閱與 {res.RemovedNodes} 個關聯節點";
                LastError = null;
            });
        }
        catch (Exception ex)
        {
            _dispatchUI(() => LastError = $"刪除訂閱失敗：{ex.Message}");
        }
    }

    public async Task SelectSubscriptionAutoAsync(SubscriptionConfig sub, CancellationToken ct = default)
    {
        if (sub is null) return;
        var tag = string.IsNullOrWhiteSpace(sub.AutoGroupTag)
            ? $"sub-auto-{(sub.Id.Length > 12 ? sub.Id[..12] : sub.Id)}"
            : sub.AutoGroupTag;
        await SelectGroupOutboundAsync(VPangNConstants.TagProxySelect, tag, ct).ConfigureAwait(false);
    }

    [RelayCommand]
    public Task PingAllNodesAsync() => TestNodesAsync("tcping");

    public async Task TestNodesAsync(
        string mode = "tcping",
        IEnumerable<string>? tags = null,
        string? subscriptionId = null,
        CancellationToken ct = default)
    {
        if (_api is null) return;
        _dispatchUI(() => IsTestingNodes = true);
        try
        {
            var label = mode switch
            {
                "real" => "真連接延遲 (URLTest)",
                "both" => "TCPing + 真連接延遲",
                _ => "TCPing 延遲"
            };
            _dispatchUI(() => StatusBannerMessage = $"正在執行 {label} 測速…");
            var timeoutMs = mode == "tcping" ? 3000 : 5000;
            var resp = await _api.PingNodesAsync(tags, timeoutMs, ct, mode, subscriptionId).ConfigureAwait(false);
            var cfg = await _api.GetConfigAsync(ct).ConfigureAwait(false);
            var okCount = resp.Results.Count(r => r.Reachable);
            _dispatchUI(() =>
            {
                ConfigStore.LoadFromServer(cfg);
                StatusBannerMessage = $"完成 {label}：{okCount}/{resp.Results.Count} 個節點可用";
                LastError = null;
            });
        }
        catch (Exception ex)
        {
            _dispatchUI(() => LastError = $"節點測速失敗：{ex.Message}");
        }
        finally
        {
            _dispatchUI(() => IsTestingNodes = false);
        }
    }

    public async Task SpeedTestNodesAsync(
        IEnumerable<string>? tags = null,
        string? subscriptionId = null,
        CancellationToken ct = default)
    {
        if (_api is null) return;
        _dispatchUI(() => IsTestingNodes = true);
        try
        {
            _dispatchUI(() => StatusBannerMessage = "正在透過代理節點執行真實下載測速 (MB/s)…");
            var resp = await _api.SpeedTestNodesAsync(tags, subscriptionId, timeoutMs: 8000, ct: ct).ConfigureAwait(false);
            var cfg = await _api.GetConfigAsync(ct).ConfigureAwait(false);
            var ok = resp.Results.Where(r => r.Reachable).OrderByDescending(r => r.SpeedMBps).ToList();
            var topHint = ok.Count > 0 ? $"最快 {ok[0].Tag}: {Formatters.FormatSpeedMBps(ok[0].SpeedMBps)}" : "無可用節點";
            _dispatchUI(() =>
            {
                ConfigStore.LoadFromServer(cfg);
                StatusBannerMessage = $"下載測速完成（{ok.Count}/{resp.Results.Count} 可用 · {topHint}）";
                LastError = null;
            });
        }
        catch (Exception ex)
        {
            _dispatchUI(() => LastError = $"真實測速失敗：{ex.Message}");
        }
        finally
        {
            _dispatchUI(() => IsTestingNodes = false);
        }
    }

    public async Task SortNodesAsync(string by = "real_delay", string? subscriptionId = null, CancellationToken ct = default)
    {
        if (_api is null) return;
        try
        {
            await _api.SortNodesAsync(by, subscriptionId, ct).ConfigureAwait(false);
            var cfg = await _api.GetConfigAsync(ct).ConfigureAwait(false);
            _dispatchUI(() =>
            {
                ConfigStore.LoadFromServer(cfg);
                StatusBannerMessage = $"已依 {by} 重新排序節點";
            });
        }
        catch (Exception ex)
        {
            _dispatchUI(() => LastError = $"排序失敗：{ex.Message}");
        }
    }

    public async Task DeduplicateNodesAsync(CancellationToken ct = default)
    {
        if (_api is null) return;
        try
        {
            var res = await _api.DeduplicateNodesAsync(ct).ConfigureAwait(false);
            var cfg = await _api.GetConfigAsync(ct).ConfigureAwait(false);
            _dispatchUI(() =>
            {
                ConfigStore.LoadFromServer(cfg);
                StatusBannerMessage = $"去重完成：移除 {res.Removed} 個重複節點，剩餘 {res.Remaining} 個";
            });
        }
        catch (Exception ex)
        {
            _dispatchUI(() => LastError = $"去重失敗：{ex.Message}");
        }
    }

    public async Task PruneDeadNodesAsync(string? subscriptionId = null, CancellationToken ct = default)
    {
        if (_api is null) return;
        try
        {
            var res = await _api.PruneDeadNodesAsync(subscriptionId, ct).ConfigureAwait(false);
            var cfg = await _api.GetConfigAsync(ct).ConfigureAwait(false);
            _dispatchUI(() =>
            {
                ConfigStore.LoadFromServer(cfg);
                StatusBannerMessage = $"清理完成：移除 {res.Removed} 個無效／逾時節點，剩餘 {res.Remaining} 個";
            });
        }
        catch (Exception ex)
        {
            _dispatchUI(() => LastError = $"清理無效節點失敗：{ex.Message}");
        }
    }

    public async Task<ExportNodeUriResponse?> ExportNodeUriAsync(string idOrTag, CancellationToken ct = default)
    {
        if (_api is null) return null;
        try
        {
            return await _api.ExportNodeUriAsync(idOrTag, ct).ConfigureAwait(false);
        }
        catch (Exception ex)
        {
            _dispatchUI(() => LastError = $"匯出分享連結失敗：{ex.Message}");
            return null;
        }
    }

    public async Task SetRoutingModeAsync(string routingMode, CancellationToken ct = default)
    {
        if (_api is null) return;
        try
        {
            var res = await _api.SetRoutingModeAsync(routingMode, ct).ConfigureAwait(false);
            var cfg = await _api.GetConfigAsync(ct).ConfigureAwait(false);
            _dispatchUI(() =>
            {
                ConfigStore.LoadFromServer(cfg);
                ApplyEngineStatus(res.Status);
                RoutingMode = res.RoutingMode;
                StatusBannerMessage = $"路由模式已切換為：{Formatters.FormatRoutingModeLabel(res.RoutingMode)}";
                LastError = null;
            });
        }
        catch (Exception ex)
        {
            _dispatchUI(() => LastError = $"切換路由模式失敗：{ex.Message}");
        }
    }

    [RelayCommand]
    public async Task CheckExitIPAsync()
    {
        if (_api is null) return;
        try
        {
            _dispatchUI(() => ExitIpSummary = "正在透過目前通道驗證出口 IP 與 WARP 狀態…");
            var res = await _api.CheckExitIPAsync().ConfigureAwait(false);
            _dispatchUI(() =>
            {
                LastExitIpCheck = res;
                if (!string.IsNullOrEmpty(res.Error))
                {
                    ExitIpSummary = $"出口驗證失敗：{res.Error}";
                }
                else
                {
                    var warpBadge = res.WarpStatus is "on" or "plus" ? $"WARP {res.WarpStatus.ToUpperInvariant()} ✅" : "自訂代理 / 直連";
                    var viaText = res.ViaProxy ? "代理出口" : "本機直連";
                    ExitIpSummary = $"{viaText} · {res.ExitIP} ({res.CountryCode}/{res.Colo}) · {warpBadge} · {res.LatencyMs} ms";
                }
            });
        }
        catch (Exception ex)
        {
            _dispatchUI(() => ExitIpSummary = $"出口檢測失敗：{ex.Message}");
        }
    }

    [RelayCommand]
    public async Task RefreshActiveDelayAsync()
    {
        if (_api is null || !IsConnected || IsRefreshingActiveDelay) return;
        _dispatchUI(() =>
        {
            IsRefreshingActiveDelay = true;
            ActiveRealDelayDisplay = "測速中…";
        });
        try
        {
            var res = await _api.GetActiveDelayAsync().ConfigureAwait(false);
            _dispatchUI(() =>
            {
                if (!res.Running)
                {
                    ActiveRealDelayMs = 0;
                    ActiveRealDelayDisplay = "-- ms";
                    ActiveDelayLastUpdatedDisplay = "尚未連線";
                    return;
                }
                if (res.Reachable && res.RealDelayMs > 0)
                {
                    ActiveRealDelayMs = res.RealDelayMs;
                    ActiveRealDelayDisplay = $"{res.RealDelayMs} ms";
                }
                else
                {
                    ActiveRealDelayMs = -1;
                    ActiveRealDelayDisplay = "逾時";
                }
                if (!string.IsNullOrWhiteSpace(res.ResolvedOutbound))
                {
                    ResolvedOutbound = res.ResolvedOutbound;
                    var selLabel = Formatters.FormatOutboundLabel(SelectedOutbound, Subscriptions);
                    ActiveOutboundDisplay = !string.Equals(ResolvedOutbound, SelectedOutbound, StringComparison.Ordinal)
                        ? $"{selLabel} → {Formatters.FormatOutboundLabel(ResolvedOutbound, Subscriptions)}"
                        : selLabel;
                }
                ActiveDelayLastUpdatedDisplay = $"更新於 {DateTime.Now:HH:mm:ss} · 每 60 秒自動刷新";
            });
        }
        catch
        {
            _dispatchUI(() =>
            {
                ActiveRealDelayMs = -1;
                ActiveRealDelayDisplay = "逾時";
                ActiveDelayLastUpdatedDisplay = $"刷新失敗 {DateTime.Now:HH:mm:ss}";
            });
        }
        finally
        {
            _dispatchUI(() => IsRefreshingActiveDelay = false);
        }
    }

    private void StartActiveDelayAutoRefreshLoop()
    {
        _autoRefreshCts?.Cancel();
        _autoRefreshCts?.Dispose();
        _autoRefreshCts = new CancellationTokenSource();
        var token = _autoRefreshCts.Token;

        _ = Task.Run(async () =>
        {
            using var timer = new PeriodicTimer(TimeSpan.FromSeconds(60));
            try
            {
                while (await timer.WaitForNextTickAsync(token).ConfigureAwait(false))
                {
                    if (IsConnected && _api is not null)
                    {
                        await RefreshActiveDelayAsync().ConfigureAwait(false);
                    }
                }
            }
            catch (OperationCanceledException) { }
        }, token);
    }

    public void StopBackgroundLoops()
    {
        try
        {
            _autoRefreshCts?.Cancel();
            _autoRefreshCts?.Dispose();
            _autoRefreshCts = null;
        }
        catch { }
    }

    [RelayCommand]
    public async Task UpdateShieldsListsAsync()
    {
        if (_api is null || IsUpdatingShields) return;
        _dispatchUI(() =>
        {
            IsUpdatingShields = true;
            StatusBannerMessage = "正在下載最新 AdGuard DNS / OISD 去廣告規則庫並編譯 .srs…";
        });
        try
        {
            var summary = await _api.UpdateShieldsListsAsync().ConfigureAwait(false);
            var cfg = await _api.GetConfigAsync().ConfigureAwait(false);
            _dispatchUI(() =>
            {
                ConfigStore.LoadFromServer(cfg);
                StatusBannerMessage = $"去廣告規則庫更新完成：{summary.TotalRules:N0} 條規則已生效";
                LastError = null;
            });
        }
        catch (Exception ex)
        {
            _dispatchUI(() => LastError = $"更新去廣告規則庫失敗：{ex.Message}");
        }
        finally
        {
            _dispatchUI(() => IsUpdatingShields = false);
        }
    }

    private async Task ReloadConfigAfterShieldsSyncAsync(ShieldsUpdateSummary summary)
    {
        if (_api is null) return;
        try
        {
            var cfg = await _api.GetConfigAsync().ConfigureAwait(false);
            _dispatchUI(() =>
            {
                ConfigStore.LoadFromServer(cfg);
                StatusBannerMessage = $"背景已同步最新去廣告規則庫（{summary.TotalRules:N0} 條規則）";
            });
        }
        catch { }
    }

    public async Task RefreshLogsAsync(CancellationToken ct = default)
    {
        if (_api is null) return;
        try
        {
            var res = await _api.GetLogsAsync(200, ct).ConfigureAwait(false);
            _dispatchUI(() =>
            {
                SyncCollection(Logs, res.Entries);
                LogsUpdated?.Invoke();
            });
        }
        catch { }
    }

    public async Task ClearLogsAsync(CancellationToken ct = default)
    {
        if (_api is null) return;
        try
        {
            await _api.ClearLogsAsync(ct).ConfigureAwait(false);
            _dispatchUI(() =>
            {
                Logs.Clear();
                LogsUpdated?.Invoke();
            });
        }
        catch { }
    }

    public async Task RefreshConnectionsAsync(CancellationToken ct = default)
    {
        if (_api is null) return;
        try
        {
            var res = await _api.GetConnectionsAsync(ct).ConfigureAwait(false);
            _dispatchUI(() => SyncCollection(ActiveConnectionsList, res.Connections));
        }
        catch { }
    }

    public void SetAutoStart(bool enabled)
    {
        if (WindowsSystemProxy.SetAutoStartEnabled(enabled))
        {
            AutoStartEnabled = enabled;
            StatusBannerMessage = enabled ? "已開啟 Windows 開機自動啟動" : "已關閉 Windows 開機自動啟動";
        }
    }

    public void SyncWindowsSystemProxy()
    {
        if (!ManageWindowsSystemProxy || !OperatingSystem.IsWindows()) return;
        if (IsConnected && SetSystemProxyEnabled && !IsTunEnabled)
        {
            var hostPort = string.IsNullOrWhiteSpace(MixedListenDisplay) ? "127.0.0.1:20808" : MixedListenDisplay;
            WindowsSystemProxy.Apply(hostPort);
        }
        else if (WindowsSystemProxy.IsAppliedByApp || !SetSystemProxyEnabled || IsTunEnabled || !IsConnected)
        {
            if (WindowsSystemProxy.IsAppliedByApp)
            {
                WindowsSystemProxy.Clear();
            }
        }
    }

    public async Task TestEditingNodeConnectivityAsync(CancellationToken ct = default)
    {
        if (_api is null || EditingNode is null) return;
        try
        {
            NodePingTestResult = "測試中…";
            if (IsConfigDirty)
            {
                await ConfigStore.SaveToCoreAsync(_api, reload: false, ct).ConfigureAwait(false);
            }
            var resp = await _api.PingNodesAsync([EditingNode.Tag], 3000, ct).ConfigureAwait(false);
            var r = resp.Results.FirstOrDefault();
            _dispatchUI(() =>
            {
                NodePingTestResult = r is { Reachable: true }
                    ? $"✅ 連通正常：{r.LatencyMs} ms"
                    : $"❌ 無法連線：{r?.Error ?? "逾時"}";
            });
        }
        catch (Exception ex)
        {
            _dispatchUI(() => NodePingTestResult = $"❌ 測試失敗：{ex.Message}");
        }
    }

    [RelayCommand]
    public async Task RegisterWarpAsync()
    {
        if (_api is null) return;
        try
        {
            StatusBannerMessage = "正在檢查／註冊 Cloudflare WARP 金鑰…";
            var res = await _api.RegisterWarpAsync().ConfigureAwait(false);
            _dispatchUI(() =>
            {
                WarpAccountStatus = res.NewlyRegistered
                    ? $"已自動註冊新金鑰 ({res.IPv4})"
                    : $"已載入加密金鑰 ({res.IPv4})";
                WarpEndpointDisplay = $"{res.EndpointHost}:{res.EndpointPort}";
                StatusBannerMessage = "WARP 憑證就緒";
            });
        }
        catch (Exception ex)
        {
            _dispatchUI(() => LastError = $"WARP 註冊失敗：{ex.Message}");
        }
    }

    [RelayCommand]
    public async Task ScanWarpEndpointsAsync()
    {
        if (_api is null) return;
        try
        {
            StatusBannerMessage = "正在掃描最快 WARP Anycast 端點…";
            var res = await _api.ScanWarpEndpointsAsync(16, applyBest: true).ConfigureAwait(false);
            _dispatchUI(() =>
            {
                if (res.Best is not null)
                {
                    WarpEndpointDisplay = $"{res.Best.Ip}:{res.Best.Port}";
                    WarpLatencyDisplay = $"{res.Best.LatencyMs} ms";
                    StatusBannerMessage = $"已挑選最快 WARP 端點：{WarpEndpointDisplay} ({res.Best.LatencyMs} ms)";
                }
                else
                {
                    WarpLatencyDisplay = "無可用端點";
                    StatusBannerMessage = "WARP 端點掃描未找到可達節點";
                }
            });
        }
        catch (Exception ex)
        {
            _dispatchUI(() => LastError = $"WARP 掃描失敗：{ex.Message}");
        }
    }

    public async Task<ConvertQxResponse?> ConvertQuantumultXRuleAsync(string tag, string name, string content, CancellationToken ct = default)
    {
        if (_api is null) return null;
        try
        {
            var resp = await _api.ConvertQuantumultXAsync(tag, name, content, saveToConfig: true, ct).ConfigureAwait(false);
            var cfg = await _api.GetConfigAsync(ct).ConfigureAwait(false);
            _dispatchUI(() =>
            {
                ConfigStore.LoadFromServer(cfg);
                StatusBannerMessage = $"已編譯 Quantumult X 規則集「{tag}」為 .srs（共 {resp.Parsed.TotalCount} 條）";
            });
            return resp;
        }
        catch (Exception ex)
        {
            _dispatchUI(() => LastError = $"規則編譯失敗：{ex.Message}");
            return null;
        }
    }

    [RelayCommand]
    public async Task RunRuleMatchTestAsync()
    {
        if (_api is null || string.IsNullOrWhiteSpace(RuleTestInput)) return;
        try
        {
            var res = await _api.TestRuleMatchAsync(new RuleMatchQuery { Input = RuleTestInput.Trim() }).ConfigureAwait(false);
            _dispatchUI(() => LastRuleTestResult = res);
        }
        catch (Exception ex)
        {
            _dispatchUI(() => LastError = $"規則命中測試失敗：{ex.Message}");
        }
    }

    public void ReorderRoutingRules(IList<RouteRuleConfig> reordered)
    {
        ConfigStore.CommitVisualChange(cfg =>
        {
            cfg.Routing.Rules = reordered.ToList();
        }, ConfigChangeOrigin.RoutingCanvas);
    }

    public async Task ApplyRawJsonFromEditorAsync(string rawJson)
    {
        bool parsed = ConfigStore.TryApplyRawJson(rawJson);
        if (_api is not null)
        {
            await ConfigStore.ValidateWithCoreAsync(_api).ConfigureAwait(false);
        }
        else if (!parsed)
        {
            _dispatchUI(() =>
            {
                IsConfigValid = false;
                ValidationSummary = $"JSON 語法錯誤（第 {ConfigStore.JsonParseErrorLine} 行）";
            });
        }
    }

    public async Task ValidateCurrentConfigAsync()
    {
        if (_api is null) return;
        await ConfigStore.ValidateWithCoreAsync(_api).ConfigureAwait(false);
    }

    [RelayCommand]
    public async Task SaveAndApplyConfigAsync()
    {
        if (_api is null) return;
        try
        {
            var resp = await ConfigStore.SaveToCoreAsync(_api, reload: IsConnected).ConfigureAwait(false);
            _dispatchUI(() =>
            {
                StatusBannerMessage = IsConnected ? "設定已儲存並熱重載生效" : "設定已儲存";
                LastError = null;
            });
        }
        catch (Exception ex)
        {
            _dispatchUI(() => LastError = $"儲存設定失敗：{ex.Message}");
        }
    }

    public void AddNewNodeDraft()
    {
        var newNode = new NodeConfig
        {
            Id = Guid.NewGuid().ToString(),
            Tag = $"新節點-{Nodes.Count + 1}",
            Type = "vless",
            Server = "example.com",
            Port = 443,
            Enabled = true,
            Auth = new NodeAuthConfig { Uuid = Guid.NewGuid().ToString(), Flow = "xtls-rprx-vision" },
            Transport = new NodeTransportConfig { Type = "tcp" },
            Tls = new NodeTlsConfig { Enabled = true, ServerName = "www.microsoft.com", UtlsFingerprint = "chrome" }
        };

        ConfigStore.CommitVisualChange(cfg => cfg.Nodes.Add(newNode), ConfigChangeOrigin.NodeForm);
        EditingNodeIndex = ConfigStore.CurrentConfig.Nodes.Count - 1;
        EditingNode = ConfigStore.CurrentConfig.Nodes[EditingNodeIndex];
        _ = ValidateCurrentConfigAsync();
    }

    public void DeleteNodeAt(int index)
    {
        if (index < 0 || index >= ConfigStore.CurrentConfig.Nodes.Count) return;
        ConfigStore.CommitVisualChange(cfg => cfg.Nodes.RemoveAt(index), ConfigChangeOrigin.NodeForm);
        EditingNodeIndex = ConfigStore.CurrentConfig.Nodes.Count > 0 ? 0 : -1;
        EditingNode = EditingNodeIndex >= 0 ? ConfigStore.CurrentConfig.Nodes[EditingNodeIndex] : null;
        _ = ValidateCurrentConfigAsync();
    }

    public async Task DeleteNodeAtAsync(int index, CancellationToken ct = default)
    {
        DeleteNodeAt(index);
        if (_api is not null)
        {
            try
            {
                await ConfigStore.SaveToCoreAsync(_api, reload: IsConnected, ct).ConfigureAwait(false);
                _dispatchUI(() => StatusBannerMessage = "已刪除節點並同步設定");
            }
            catch (Exception ex)
            {
                _dispatchUI(() => LastError = $"刪除節點同步失敗：{ex.Message}");
            }
        }
    }

    public void DismissError()
    {
        LastError = null;
    }

    public void NotifyThemeChanged(string theme)
    {
        SelectedTheme = theme;
        ThemeChangeRequested?.Invoke(theme);
    }

    public void RefreshWindowsServiceState()
    {
        var info = WindowsServiceHelper.QueryServiceStatus();
        WindowsServiceInstalled = info.Installed;
        WindowsServiceRunning = info.IsRunning;
        WindowsServiceStateLabel = info.DisplayLabel;
    }

    public async Task RefreshSystemStatusAsync(CancellationToken ct = default)
    {
        if (_api is null) return;
        try
        {
            var sys = await _api.GetSystemStatusAsync(ct).ConfigureAwait(false);
            _dispatchUI(() =>
            {
                ApplySystemStatus(sys);
                RefreshWindowsServiceState();
            });
        }
        catch (Exception ex)
        {
            _dispatchUI(() => LastError = $"讀取系統狀態失敗：{ex.Message}");
        }
    }

    public async Task SetTunAsync(bool enabled, bool? strictRoute = null, bool? preventDnsLeak = null, CancellationToken ct = default)
    {
        if (_api is null) return;
        try
        {
            var resp = await _api.SetTunAsync(enabled, strictRoute, preventDnsLeak, ct).ConfigureAwait(false);
            var cfg = await _api.GetConfigAsync(ct).ConfigureAwait(false);
            _dispatchUI(() =>
            {
                ConfigStore.LoadFromServer(cfg);
                ApplyEngineStatus(resp.Status);
                IsTunEnabled = resp.TunEnabled;
                StrictRouteEnabled = resp.StrictRoute;
                PreventDnsLeakEnabled = resp.PreventDnsLeak;
                ApplyDnsAudit(resp.DnsLeakAudit);
                StatusBannerMessage = resp.TunEnabled
                    ? "已啟用 WinTUN 全域通道（StrictRoute + 零洩漏 DNS 劫持）"
                    : "已切換回本地代理模式（WinTUN 已關閉）";
                LastError = null;
            });
        }
        catch (Exception ex)
        {
            _dispatchUI(() =>
            {
                IsTunEnabled = ConfigStore.CurrentConfig.Engine.Tun.Enabled;
                OnPropertyChanged(nameof(IsTunEnabled));
                LastError = ex.Message;
                StatusBannerMessage = "WinTUN 切換失敗（需背景系統服務權限）";
            });
        }
    }

    public async Task SetSystemProxyAsync(bool enabled, CancellationToken ct = default)
    {
        if (_api is null) return;
        try
        {
            var resp = await _api.SetSystemProxyAsync(enabled, ct).ConfigureAwait(false);
            var cfg = await _api.GetConfigAsync(ct).ConfigureAwait(false);
            _dispatchUI(() =>
            {
                ConfigStore.LoadFromServer(cfg);
                ApplyEngineStatus(resp.Status);
                SetSystemProxyEnabled = resp.SetSystemProxy;
                SyncWindowsSystemProxy();
                if (!resp.SetSystemProxy && ManageWindowsSystemProxy)
                {
                    WindowsSystemProxy.Clear();
                }
                StatusBannerMessage = resp.SetSystemProxy
                    ? $"已開啟 Windows 系統代理（{MixedListenDisplay} · WinINet 標準格式）"
                    : "已清除 Windows 系統代理（僅提供本地端口 127.0.0.1:20808）";
                LastError = null;
            });
        }
        catch (Exception ex)
        {
            _dispatchUI(() =>
            {
                SetSystemProxyEnabled = ConfigStore.CurrentConfig.Engine.MixedInbound.SetSystemProxy;
                OnPropertyChanged(nameof(SetSystemProxyEnabled));
                LastError = $"切換系統代理失敗：{ex.Message}";
            });
        }
    }

    [RelayCommand]
    public async Task ResetNetworkAsync()
    {
        if (_api is null) return;
        try
        {
            var ev = await _api.ResetNetworkAsync().ConfigureAwait(false);
            _dispatchUI(() =>
            {
                NetworkRecoveryCount++;
                LastNetworkRecoverySummary = ev.ResetSucceeded
                    ? $"已手動重設網路堆疊（{DateTime.Now:HH:mm:ss}）"
                    : $"重設失敗：{ev.Error}";
                StatusBannerMessage = LastNetworkRecoverySummary;
                LastError = ev.ResetSucceeded ? null : ev.Error;
            });
        }
        catch (Exception ex)
        {
            _dispatchUI(() => LastError = $"重設網路堆疊失敗：{ex.Message}");
        }
    }

    public async Task InvokeWindowsServiceActionAsync(string action, CancellationToken ct = default)
    {
        IsBusy = true;
        LastError = null;
        try
        {
            StatusBannerMessage = $"正在執行系統服務操作：{action}（請於 UAC 視窗確認）…";
            var (ok, msg) = await WindowsServiceHelper.RunElevatedActionAsync(action, ct: ct).ConfigureAwait(false);
            _dispatchUI(() =>
            {
                RefreshWindowsServiceState();
                StatusBannerMessage = msg;
                if (!ok) LastError = msg;
            });

            if (ok && ReconnectCoreRequested is not null)
            {
                await Task.Delay(500, ct).ConfigureAwait(false);
                await ReconnectCoreRequested(ct).ConfigureAwait(false);
            }
        }
        catch (Exception ex)
        {
            _dispatchUI(() => LastError = $"系統服務操作失敗：{ex.Message}");
        }
        finally
        {
            _dispatchUI(() => IsBusy = false);
        }
    }

    private void ApplySystemStatus(SystemStatusResponse sys)
    {
        IsServiceMode = sys.ServiceMode;
        IsCoreElevated = sys.Elevated;
        IsWintunEmbedded = sys.WintunEmbedded;
        IsTunEnabled = sys.TunEnabled;
        SetSystemProxyEnabled = sys.SetSystemProxy;
        StrictRouteEnabled = sys.StrictRoute;
        PreventDnsLeakEnabled = sys.PreventDnsLeak;
        if (!string.IsNullOrWhiteSpace(sys.IpcPipe)) IpcPipeDisplay = sys.IpcPipe;
        ApplyDnsAudit(sys.DnsLeakAudit);

        NetworkRecoveryCount = sys.NetworkWatchdog.RecoveryCount;
        if (sys.NetworkWatchdog.LastRecovery is not null)
        {
            LastNetworkRecoverySummary =
                $"最近恢復：{FormatRecoveryReason(sys.NetworkWatchdog.LastRecovery.Reason)}（累計 {NetworkRecoveryCount} 次）";
        }
        else if (sys.NetworkWatchdog.Active)
        {
            LastNetworkRecoverySummary = "網路拓撲即時監控中（斷網／喚醒自動不斷流重連）";
        }
    }

    private void ApplyDnsAudit(DnsLeakAuditDto audit)
    {
        DnsLeakProtected = audit.Protected;
        if (audit.Protected)
        {
            DnsLeakAuditSummary = audit.DnsHijackActive
                ? "零洩漏保護中（WinTUN DNS 劫持 + StrictRoute + DoH）"
                : "零洩漏保護就緒（DoH 加密解析 · 開啟 WinTUN 即全面劫持系統 DNS）";
        }
        else
        {
            DnsLeakAuditSummary = audit.Issues is { Count: > 0 }
                ? $"偵測風險：{string.Join("；", audit.Issues)}"
                : "DNS 防洩漏未完全啟用";
        }
    }

    private static string FormatRecoveryReason(string reason) => reason switch
    {
        "power_resume" => "系統休眠喚醒",
        "network_interface_changed" => "網路介面切換",
        "network_restored" => "斷網恢復",
        "network_disconnected" => "網路暫斷",
        "manual_api" => "手動重設",
        _ => reason
    };

    private void OnStoreConfigChanged(ConfigChangeOrigin origin)
    {
        _dispatchUI(() =>
        {
            var cfg = ConfigStore.CurrentConfig;
            IsConfigDirty = ConfigStore.IsDirty;
            ActiveMode = cfg.Meta.ActiveMode;
            RoutingMode = string.IsNullOrWhiteSpace(cfg.Meta.RoutingMode) ? VPangNConstants.RoutingModeRule : cfg.Meta.RoutingMode;
            DisconnectOnExit = cfg.Meta.DisconnectOnExit ?? true;
            WarpChainEnabled = cfg.Warp.ChainDetour.Enabled;
            SetSystemProxyEnabled = cfg.Engine.MixedInbound.SetSystemProxy;
            ShieldsLevel = cfg.Shields.Level;
            BlockQuicForAds = cfg.Shields.BlockQuicForAds;
            LabsHttpsRewriteEnabled = cfg.Labs.HTTPSRewriteEnabledOrDefault();
            WarpEndpointDisplay = $"{cfg.Warp.Endpoint.Address}:{cfg.Warp.Endpoint.Port}";
            if (cfg.Warp.Endpoint.LastLatencyMs > 0)
            {
                WarpLatencyDisplay = $"{cfg.Warp.Endpoint.LastLatencyMs} ms";
            }
            if (!string.IsNullOrEmpty(cfg.Warp.AccountRef))
            {
                WarpAccountStatus = $"已綁定加密金鑰 ({cfg.Warp.AccountRef[..Math.Min(8, cfg.Warp.AccountRef.Length)]}…)";
            }

            SyncCollection(Nodes, cfg.Nodes);
            SyncCollection(Subscriptions, cfg.Subscriptions);
            SyncCollection(Groups, cfg.Groups);
            SyncCollection(ShieldLists, cfg.Shields.Lists);
            SyncCollection(RuleSets, cfg.Routing.RuleSets);
            if (origin != ConfigChangeOrigin.RoutingCanvas)
            {
                SyncCollection(RoutingRules, cfg.Routing.Rules.OrderBy(r => r.Order).ToList());
            }

            // Rebuild quick-switch targets: Subscription Auto-Fastest groups + Built-in WARP + Chain + individual nodes
            var targets = new List<string> { VPangNConstants.TagWarpBuiltin };
            foreach (var sub in cfg.Subscriptions)
            {
                if (sub.NodeCount > 0)
                {
                    var autoTag = string.IsNullOrWhiteSpace(sub.AutoGroupTag)
                        ? $"sub-auto-{(sub.Id.Length > 12 ? sub.Id[..12] : sub.Id)}"
                        : sub.AutoGroupTag;
                    targets.Add(autoTag);
                }
            }
            if (cfg.Nodes.Count > 1) targets.Add(VPangNConstants.TagAutoUrlTest);
            if (cfg.Warp.ChainDetour.Enabled) targets.Add(VPangNConstants.TagWarpChain);
            foreach (var n in cfg.Nodes.Where(x => x.Enabled)) targets.Add(n.Tag);
            targets.Add(VPangNConstants.TagDirect);
            SyncCollection(QuickSwitchTargets, targets.Distinct().ToList());

            if (EditingNode is null && cfg.Nodes.Count > 0)
            {
                EditingNodeIndex = 0;
                EditingNode = cfg.Nodes[0];
            }
            else if (EditingNodeIndex >= 0 && EditingNodeIndex < cfg.Nodes.Count)
            {
                EditingNode = cfg.Nodes[EditingNodeIndex];
            }

            EditorRawJson = ConfigStore.RawJson;
            if (origin != ConfigChangeOrigin.CodeEditor)
            {
                CodeEditorSyncRequested?.Invoke(ConfigStore.RawJson, ConfigStore.BuildCodeDiagnostics(), origin);
            }
            GroupsStateChanged?.Invoke();
        });
    }

    private void OnStoreValidationUpdated(ValidationResult res)
    {
        _dispatchUI(() =>
        {
            IsConfigValid = res.Valid;
            SyncCollection(ValidationMessages, res.Errors.Concat(res.Warnings).ToList());
            ValidationSummary = res.Valid
                ? (res.Warnings.Count > 0 ? $"校驗通過（{res.Warnings.Count} 項建議）" : "設定校驗通過")
                : $"發現 {res.Errors.Count} 項錯誤";
            CodeEditorSyncRequested?.Invoke(ConfigStore.RawJson, ConfigStore.BuildCodeDiagnostics(), ConfigChangeOrigin.NodeForm);
        });
    }

    private void ApplyStatusEnvelope(StatusEnvelope env)
    {
        ApplyEngineStatus(env.Engine);
        ApplyTrafficStats(env.Traffic);
        ApplyShieldsStats(env.Shields);
    }

    private void ApplyEngineStatus(EngineStatus st)
    {
        IsConnected = st.Running;
        IsTunEnabled = st.TunEnabled;
        if (st.SetSystemProxy.HasValue)
        {
            SetSystemProxyEnabled = st.SetSystemProxy.Value;
        }
        SemanticState = st.SemanticState;
        ActiveMode = string.IsNullOrEmpty(st.ActiveMode) ? ActiveMode : st.ActiveMode;
        RoutingMode = string.IsNullOrEmpty(st.RoutingMode) ? RoutingMode : st.RoutingMode;
        SelectedOutbound = string.IsNullOrEmpty(st.SelectedOutbound) ? SelectedOutbound : st.SelectedOutbound;
        ResolvedOutbound = st.ResolvedOutbound ?? string.Empty;
        if (!string.IsNullOrEmpty(SelectedOutbound))
        {
            ActiveMode = InferActiveModeForOutbound(SelectedOutbound);
        }
        ShieldsLevel = string.IsNullOrEmpty(st.ShieldsLevel) ? ShieldsLevel : st.ShieldsLevel;
        UptimeDisplay = Formatters.FormatUptime(st.UptimeSec);
        if (!string.IsNullOrEmpty(st.MixedListen)) MixedListenDisplay = st.MixedListen;
        LiveGroupSelections = st.GroupSelections ?? new();

        SyncWindowsSystemProxy();

        var selLabel = Formatters.FormatOutboundLabel(SelectedOutbound, Subscriptions);
        ActiveOutboundDisplay = !string.IsNullOrEmpty(ResolvedOutbound) && !string.Equals(ResolvedOutbound, SelectedOutbound, StringComparison.Ordinal)
            ? $"{selLabel} → {Formatters.FormatOutboundLabel(ResolvedOutbound, Subscriptions)}"
            : selLabel;

        StatusTitle = st.Running ? Formatters.FormatSemanticLabel(st.SemanticState, ActiveOutboundDisplay) : "未連線";
        var proxyNote = st.TunEnabled
            ? "WinTUN 全域通道"
            : (SetSystemProxyEnabled
                ? (ManageWindowsSystemProxy && OperatingSystem.IsWindows() && WindowsSystemProxy.IsSystemProxyCurrentlyEnabled()
                    ? $"系統代理已生效 {MixedListenDisplay}"
                    : $"系統代理 {MixedListenDisplay}")
                : $"僅本地端口 {MixedListenDisplay}（未開系統代理）");
        StatusSubtitle = st.Running
            ? $"{Formatters.FormatRoutingModeLabel(RoutingMode)} · {proxyNote} · 運行 {UptimeDisplay}"
            : "點擊一鍵秒連，立即啟用內建 Cloudflare WARP 與系統級去廣告護盾";

        GroupsStateChanged?.Invoke();
    }

    private void ApplyTrafficStats(TrafficStats tr)
    {
        UploadSpeedDisplay = Formatters.FormatSpeed(tr.UploadBytesPerSec);
        DownloadSpeedDisplay = Formatters.FormatSpeed(tr.DownloadBytesPerSec);
        UploadTotalDisplay = Formatters.FormatBytes(tr.UploadBytesTotal);
        DownloadTotalDisplay = Formatters.FormatBytes(tr.DownloadBytesTotal);
        ActiveConnections = tr.ActiveConnections;
        if (IsConnected && tr.UptimeSec >= 0)
        {
            UptimeDisplay = Formatters.FormatUptime(tr.UptimeSec);
        }

        TrafficHistory.Add(new TrafficSample(tr.UploadBytesPerSec, tr.DownloadBytesPerSec));
        while (TrafficHistory.Count > 40)
        {
            TrafficHistory.RemoveAt(0);
        }
        TrafficHistoryUpdated?.Invoke();
    }

    private void ApplyShieldsStats(ShieldsStatsSnapshot stats)
    {
        TodayBlockedCount = stats.TodayBlockedCount;
        TodaySavedTrafficDisplay = Formatters.FormatBytes(stats.TodaySavedBytes);
        TotalBlockedCount = stats.TotalBlockedCount;
        SyncCollection(TopBlockedDomains, stats.TopDomains);
        SyncCollection(RecentBlockedEvents, stats.RecentEvents.AsEnumerable().Reverse().ToList());
        if (stats.RecentEvents.Count > 0)
        {
            var latest = stats.RecentEvents[^1];
            LastBlockedDomain = $"{latest.Domain} ({latest.Network.ToUpperInvariant()})";
        }
    }

    private static void SyncCollection<T>(ObservableCollection<T> target, IList<T> items)
    {
        target.Clear();
        foreach (var item in items) target.Add(item);
    }
}

internal static class LabsExtensions
{
    public static bool HTTPSRewriteEnabledOrDefault(this LabsConfig? labs)
        => labs?.HttpsRewrite?.Enabled ?? false;
}
