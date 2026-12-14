using System.ComponentModel;
using System.Runtime.InteropServices;
using CommunityToolkit.Mvvm.Input;
using H.NotifyIcon;
using Microsoft.UI.Windowing;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Media;
using Microsoft.UI.Xaml.Media.Animation;
using VPangN.CoreClient.Models;
using VPangN.CoreClient.ViewModels;
using Windows.Graphics;
using Windows.UI;
using WinRT.Interop;

namespace VPangN.App.Views;

public sealed partial class MainWindow : Window
{
    private const int SW_SHOW = 5;
    private const int SW_RESTORE = 9;

    [DllImport("user32.dll")]
    private static extern bool ShowWindow(IntPtr hWnd, int nCmdShow);

    [DllImport("user32.dll")]
    private static extern bool SetForegroundWindow(IntPtr hWnd);

    [DllImport("user32.dll")]
    private static extern bool BringWindowToTop(IntPtr hWnd);

    [DllImport("user32.dll")]
    private static extern bool IsIconic(IntPtr hWnd);

    private bool _exiting;
    private bool _exitSequenceRunning;
    private string _lastTraySemanticState = string.Empty;
    private AppWindow? _appWindow;
    private IntPtr _hwnd;
    private System.Drawing.Icon? _currentTrayDrawingIcon;

    // All System Tray menu commands (H.NotifyIcon PopupMenu mode invokes ICommand, NOT Click!)
    public IRelayCommand TrayShowWindowCommand { get; }
    public IRelayCommand TrayToggleConnectCommand { get; }
    public IRelayCommand TrayRoutingRuleCommand { get; }
    public IRelayCommand TrayRoutingGlobalCommand { get; }
    public IRelayCommand TrayRoutingDirectCommand { get; }
    public IRelayCommand TraySysProxyOnCommand { get; }
    public IRelayCommand TraySysProxyOffCommand { get; }
    public IRelayCommand TrayToggleTunCommand { get; }
    public IRelayCommand TrayShieldsOffCommand { get; }
    public IRelayCommand TrayShieldsStandardCommand { get; }
    public IRelayCommand TrayShieldsAggressiveCommand { get; }
    public IRelayCommand TrayExitCommand { get; }

    public MainWindow()
    {
        TrayShowWindowCommand = new RelayCommand(RestoreWindowFromAnyThread);
        TrayToggleConnectCommand = new RelayCommand(() => EnqueueAsync(() => App.ViewModel.ToggleConnectionAsync()));
        TrayRoutingRuleCommand = new RelayCommand(() => EnqueueAsync(() => App.ViewModel.SetRoutingModeAsync(VPangNConstants.RoutingModeRule)));
        TrayRoutingGlobalCommand = new RelayCommand(() => EnqueueAsync(() => App.ViewModel.SetRoutingModeAsync(VPangNConstants.RoutingModeGlobal)));
        TrayRoutingDirectCommand = new RelayCommand(() => EnqueueAsync(() => App.ViewModel.SetRoutingModeAsync(VPangNConstants.RoutingModeDirect)));
        TraySysProxyOnCommand = new RelayCommand(() => EnqueueAsync(() => App.ViewModel.SetSystemProxyAsync(true)));
        TraySysProxyOffCommand = new RelayCommand(() => EnqueueAsync(() => App.ViewModel.SetSystemProxyAsync(false)));
        TrayToggleTunCommand = new RelayCommand(() => EnqueueAsync(() => App.ViewModel.SetTunAsync(!App.ViewModel.IsTunEnabled)));
        TrayShieldsOffCommand = new RelayCommand(() => EnqueueAsync(() => App.ViewModel.SetShieldsLevelAsync(VPangNConstants.ShieldsOff)));
        TrayShieldsStandardCommand = new RelayCommand(() => EnqueueAsync(() => App.ViewModel.SetShieldsLevelAsync(VPangNConstants.ShieldsStandard)));
        TrayShieldsAggressiveCommand = new RelayCommand(() => EnqueueAsync(() => App.ViewModel.SetShieldsLevelAsync(VPangNConstants.ShieldsAggressive)));
        TrayExitCommand = new RelayCommand(() => EnqueueAsync(ExitApplicationGracefullyAsync));

        InitializeComponent();

        ExtendsContentIntoTitleBar = true;
        SetTitleBar(AppTitleBar);

        ConfigureWindowChrome();
        InitializeTrayIcon();

        var vm = App.ViewModel;
        vm.PropertyChanged += OnViewModelChanged;
        vm.GroupsStateChanged += RefreshTrayNodesMenu;
        vm.ThemeChangeRequested += ApplyTheme;

        Closed += OnWindowClosed;

        NavView.SelectedItem = NavView.MenuItems[0];
        ContentFrame.Navigate(typeof(DashboardPage));
    }

    private void EnqueueAsync(Func<Task> action)
    {
        DispatcherQueue.TryEnqueue(async () =>
        {
            try
            {
                await action();
            }
            catch (Exception ex)
            {
                App.ViewModel.LastError = ex.Message;
            }
        });
    }

    private void ConfigureWindowChrome()
    {
        _hwnd = WindowNative.GetWindowHandle(this);
        var windowId = Microsoft.UI.Win32Interop.GetWindowIdFromWindow(_hwnd);
        _appWindow = AppWindow.GetFromWindowId(windowId);
        _appWindow.Resize(new SizeInt32(1240, 820));

        // Minimize to system tray on window close (X) instead of terminating the proxy session!
        // Only clicking "退出 VPangN" in the tray menu sets _exiting = true and exits cleanly.
        _appWindow.Closing += (sender, args) =>
        {
            if (!_exiting && App.ViewModel.CloseToTrayEnabled)
            {
                args.Cancel = true;
                HideToTray();
            }
        };

        var icoPath = Path.Combine(AppContext.BaseDirectory, "Assets", "vpangn.ico");
        if (File.Exists(icoPath))
        {
            _appWindow.SetIcon(icoPath);
        }
    }

    private void InitializeTrayIcon()
    {
        try
        {
            // Force-create the native Shell_NotifyIcon immediately so tray works even if launched minimized or hidden early
            TrayIcon.ForceCreate(enablesEfficiencyMode: false);
        }
        catch { }
        ConfigureTrayIcon(VPangNConstants.SemanticDisconnected);
    }

    public void HideToTray()
    {
        try
        {
            this.Hide(enableEfficiencyMode: false);
        }
        catch
        {
            _appWindow?.Hide();
        }
    }

    public void RestoreWindowFromAnyThread()
    {
        if (DispatcherQueue.HasThreadAccess)
        {
            RestoreWindow();
        }
        else
        {
            DispatcherQueue.TryEnqueue(RestoreWindow);
        }
    }

    public void DismissSplash()
    {
        if (SplashOverlay.Visibility != Visibility.Visible) return;
        var fade = new DoubleAnimation
        {
            From = 1,
            To = 0,
            Duration = new Duration(TimeSpan.FromMilliseconds(320)),
            EasingFunction = new QuadraticEase { EasingMode = EasingMode.EaseOut }
        };
        Storyboard.SetTarget(fade, SplashOverlay);
        Storyboard.SetTargetProperty(fade, "Opacity");
        var sb = new Storyboard();
        sb.Children.Add(fade);
        sb.Completed += (_, _) => SplashOverlay.Visibility = Visibility.Collapsed;
        sb.Begin();
    }

    public void NavigateToPage(string tag)
    {
        foreach (var item in NavView.MenuItems.Concat(NavView.FooterMenuItems).OfType<NavigationViewItem>())
        {
            if (string.Equals(item.Tag?.ToString(), tag, StringComparison.OrdinalIgnoreCase))
            {
                NavView.SelectedItem = item;
                break;
            }
        }
    }

    private void OnNavSelectionChanged(NavigationView sender, NavigationViewSelectionChangedEventArgs args)
    {
        if (args.SelectedItem is not NavigationViewItem item) return;
        var pageType = item.Tag?.ToString() switch
        {
            "dashboard" => typeof(DashboardPage),
            "nodes" => typeof(NodesPage),
            "groups" => typeof(GroupsPage),
            "shields" => typeof(ShieldsPage),
            "editor" => typeof(EditorPage),
            "logs" => typeof(LogsPage),
            "settings" => typeof(SettingsPage),
            _ => typeof(DashboardPage)
        };
        if (ContentFrame.CurrentSourcePageType != pageType)
        {
            ContentFrame.Navigate(pageType);
        }
    }

    private bool _updateBannerDismissed;

    private void OnViewModelChanged(object? sender, PropertyChangedEventArgs e)
    {
        if (e.PropertyName is nameof(MainViewModel.UploadSpeedDisplay)
            or nameof(MainViewModel.DownloadSpeedDisplay)
            or nameof(MainViewModel.UploadTotalDisplay)
            or nameof(MainViewModel.DownloadTotalDisplay)
            or nameof(MainViewModel.UptimeDisplay)
            or nameof(MainViewModel.ActiveConnections)
            or nameof(MainViewModel.ActiveDelayLastUpdatedDisplay))
        {
            return;
        }

        var vm = App.ViewModel;
        SplashStatusLabel.Text = vm.StatusBannerMessage;
        TitleStatusText.Text = vm.StatusBannerMessage;

        Color dot = vm.SemanticState switch
        {
            VPangNConstants.SemanticWarpProtected => Color.FromArgb(255, 245, 158, 11),
            VPangNConstants.SemanticNodeAccelerated => Color.FromArgb(255, 16, 185, 129),
            _ => Color.FromArgb(255, 100, 116, 139)
        };
        TitleStatusDot.Fill = new SolidColorBrush(dot);

        TrayConnectItem.Text = vm.IsConnected ? "中斷連線" : "一鍵連線（WARP）";
        TrayIcon.ToolTipText = $"VPangN（唯鵬鵬）· {vm.StatusTitle}";
        ConfigureTrayIcon(vm.SemanticState);

        GlobalErrorBar.IsOpen = !string.IsNullOrEmpty(vm.LastError);
        GlobalErrorBar.Message = vm.LastError ?? string.Empty;

        if (vm.HasAvailableUpdate && !_updateBannerDismissed)
        {
            UpdateAvailableBar.IsOpen = true;
            UpdateAvailableBar.Message = vm.UpdateStatusSummary;
            BtnBannerApplyUpdate.IsEnabled = !vm.IsDownloadingUpdate;
            BtnBannerApplyUpdate.Content = vm.IsDownloadingUpdate ? $"下載中 {vm.UpdateDownloadProgress:0}%" : "立即無感更新";
        }
        else if (!vm.HasAvailableUpdate)
        {
            UpdateAvailableBar.IsOpen = false;
        }

        if (vm.IsCoreReady)
        {
            DismissSplash();
        }
    }

    private async void OnBannerApplyUpdateClick(object sender, RoutedEventArgs e)
    {
        await App.ViewModel.DownloadAndApplyUpdateAsync();
    }

    private void OnUpdateBannerClosed(InfoBar sender, object args)
    {
        _updateBannerDismissed = true;
    }

    private void ConfigureTrayIcon(string semanticState)
    {
        if (string.Equals(_lastTraySemanticState, semanticState, StringComparison.Ordinal))
        {
            return;
        }
        _lastTraySemanticState = semanticState;

        try
        {
            var iconName = semanticState switch
            {
                VPangNConstants.SemanticWarpProtected => "tray-warp.ico",
                VPangNConstants.SemanticNodeAccelerated => "tray-connected.ico",
                _ => "tray-disconnected.ico"
            };
            var iconPath = Path.Combine(AppContext.BaseDirectory, "Assets", iconName);
            if (!File.Exists(iconPath))
            {
                iconPath = Path.Combine(AppContext.BaseDirectory, "Assets", "vpangn.ico");
            }
            if (File.Exists(iconPath))
            {
                // Native System.Drawing.Icon -> Win32 HICON guarantees crisp tray rendering on Windows 10/11!
                var nextIcon = new System.Drawing.Icon(iconPath);
                TrayIcon.UpdateIcon(nextIcon);
                _currentTrayDrawingIcon?.Dispose();
                _currentTrayDrawingIcon = nextIcon;
            }
        }
        catch
        {
            // Fallback to ms-appx IconSource if native icon load fails
            try
            {
                TrayIcon.IconSource = new Microsoft.UI.Xaml.Media.Imaging.BitmapImage(
                    new Uri("ms-appx:///Assets/vpangn.ico"));
            }
            catch { }
        }
    }

    private void RefreshTrayNodesMenu()
    {
        TrayNodesSubMenu.Items.Clear();
        foreach (var target in App.ViewModel.QuickSwitchTargets.Take(12))
        {
            var capturedTarget = target;
            var mi = new MenuFlyoutItem
            {
                Text = VPangN.CoreClient.Services.Formatters.FormatOutboundLabel(capturedTarget, App.ViewModel.Subscriptions),
                // MUST bind Command (not Click!) so H.NotifyIcon PopupMenu mode invokes it reliably!
                Command = new RelayCommand(() =>
                    EnqueueAsync(() => App.ViewModel.SelectGroupOutboundAsync(VPangNConstants.TagProxySelect, capturedTarget)))
            };
            TrayNodesSubMenu.Items.Add(mi);
        }
    }

    private void ApplyTheme(string theme)
    {
        RootGrid.RequestedTheme = theme switch
        {
            "Dark" => ElementTheme.Dark,
            "Light" => ElementTheme.Light,
            _ => ElementTheme.Default
        };
    }

    private void RestoreWindow()
    {
        try
        {
            this.Show(disableEfficiencyMode: true);
        }
        catch
        {
            _appWindow?.Show();
        }

        if (_hwnd != IntPtr.Zero)
        {
            if (IsIconic(_hwnd))
            {
                ShowWindow(_hwnd, SW_RESTORE);
            }
            else
            {
                ShowWindow(_hwnd, SW_SHOW);
            }
            BringWindowToTop(_hwnd);
            SetForegroundWindow(_hwnd);
        }
        Activate();
    }

    public async Task ExitApplicationGracefullyAsync()
    {
        if (_exitSequenceRunning) return;
        _exitSequenceRunning = true;
        _exiting = true;

        bool disconnectOnExit = App.ViewModel.DisconnectOnExit;
        App.ViewModel.StopBackgroundLoops();
        try { TrayIcon.Dispose(); } catch { }
        try { _currentTrayDrawingIcon?.Dispose(); _currentTrayDrawingIcon = null; } catch { }

        await Task.Run(() => App.ShutdownCore(disconnectOnExit));

        try { Close(); } catch { }
        try { Application.Current.Exit(); } catch { }
        Environment.Exit(0);
    }

    private void OnGlobalErrorClosed(InfoBar sender, object args)
    {
        App.ViewModel.DismissError();
    }

    private void OnWindowClosed(object sender, WindowEventArgs args)
    {
        if (_exitSequenceRunning) return;
        _exitSequenceRunning = true;
        App.ViewModel.StopBackgroundLoops();
        try { TrayIcon.Dispose(); } catch { }
        try { _currentTrayDrawingIcon?.Dispose(); _currentTrayDrawingIcon = null; } catch { }
        App.ShutdownCore(App.ViewModel.DisconnectOnExit);
        try { Application.Current.Exit(); } catch { }
    }
}
