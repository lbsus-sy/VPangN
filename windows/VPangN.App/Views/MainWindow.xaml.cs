using System.ComponentModel;
using CommunityToolkit.Mvvm.Input;
using Microsoft.UI.Windowing;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Media;
using Microsoft.UI.Xaml.Media.Animation;
using VPangN.CoreClient.Models;
using Windows.Graphics;
using Windows.UI;
using WinRT.Interop;

namespace VPangN.App.Views;

public sealed partial class MainWindow : Window
{
    private bool _exiting;
    private bool _exitSequenceRunning;
    private string _lastTraySemanticState = string.Empty;
    private AppWindow? _appWindow;

    public IRelayCommand ShowWindowCommand { get; }

    public MainWindow()
    {
        ShowWindowCommand = new RelayCommand(RestoreWindow);
        InitializeComponent();

        ExtendsContentIntoTitleBar = true;
        SetTitleBar(AppTitleBar);

        ConfigureWindowChrome();
        ConfigureTrayIcon(VPangNConstants.SemanticDisconnected);

        var vm = App.ViewModel;
        vm.PropertyChanged += OnViewModelChanged;
        vm.GroupsStateChanged += RefreshTrayNodesMenu;
        vm.ThemeChangeRequested += ApplyTheme;

        Closed += OnWindowClosed;

        NavView.SelectedItem = NavView.MenuItems[0];
        ContentFrame.Navigate(typeof(DashboardPage));
    }

    private void ConfigureWindowChrome()
    {
        var hwnd = WindowNative.GetWindowHandle(this);
        var windowId = Microsoft.UI.Win32Interop.GetWindowIdFromWindow(hwnd);
        _appWindow = AppWindow.GetFromWindowId(windowId);
        _appWindow.Resize(new SizeInt32(1240, 820));

        // Minimize to system tray on window close (X) instead of terminating the proxy session!
        // Only clicking "退出 VPangN" in the tray menu sets _exiting = true and exits cleanly.
        _appWindow.Closing += (sender, args) =>
        {
            if (!_exiting && App.ViewModel.CloseToTrayEnabled)
            {
                args.Cancel = true;
                sender.Hide();
            }
        };

        var icoPath = Path.Combine(AppContext.BaseDirectory, "Assets", "vpangn.ico");
        if (File.Exists(icoPath))
        {
            _appWindow.SetIcon(icoPath);
        }
    }

    public void HideToTray()
    {
        _appWindow?.Hide();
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

    private void OnViewModelChanged(object? sender, PropertyChangedEventArgs e)
    {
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

        if (vm.IsCoreReady)
        {
            DismissSplash();
        }
    }

    private void ConfigureTrayIcon(string semanticState)
    {
        if (!string.Equals(_lastTraySemanticState, semanticState, StringComparison.Ordinal))
        {
            _lastTraySemanticState = semanticState;
        }
        else
        {
            return;
        }

        try
        {
            var iconName = semanticState switch
            {
                VPangNConstants.SemanticWarpProtected => "tray-warp.ico",
                VPangNConstants.SemanticNodeAccelerated => "tray-connected.ico",
                _ => "tray-disconnected.ico"
            };
            var iconPath = Path.Combine(AppContext.BaseDirectory, "Assets", iconName);
            if (File.Exists(iconPath))
            {
                TrayIcon.IconSource = new Microsoft.UI.Xaml.Media.Imaging.BitmapImage(new Uri(iconPath));
            }
        }
        catch
        {
            // Ignore tray icon refresh failure in headless sessions
        }
    }

    private void RefreshTrayNodesMenu()
    {
        TrayNodesSubMenu.Items.Clear();
        foreach (var target in App.ViewModel.QuickSwitchTargets.Take(12))
        {
            var mi = new MenuFlyoutItem
            {
                Text = VPangN.CoreClient.Services.Formatters.FormatOutboundLabel(target, App.ViewModel.Subscriptions)
            };
            mi.Click += async (_, _) => await App.ViewModel.SelectGroupOutboundAsync(VPangNConstants.TagProxySelect, target);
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
        _appWindow?.Show();
        Activate();
    }

    private void OnTrayShowClick(object sender, RoutedEventArgs e) => RestoreWindow();

    private async void OnTrayToggleConnectClick(object sender, RoutedEventArgs e)
    {
        await App.ViewModel.ToggleConnectionAsync();
    }

    private async void OnTrayRoutingRuleClick(object sender, RoutedEventArgs e)
        => await App.ViewModel.SetRoutingModeAsync(VPangNConstants.RoutingModeRule);

    private async void OnTrayRoutingGlobalClick(object sender, RoutedEventArgs e)
        => await App.ViewModel.SetRoutingModeAsync(VPangNConstants.RoutingModeGlobal);

    private async void OnTrayRoutingDirectClick(object sender, RoutedEventArgs e)
        => await App.ViewModel.SetRoutingModeAsync(VPangNConstants.RoutingModeDirect);

    private async void OnTraySysProxyOnClick(object sender, RoutedEventArgs e)
        => await App.ViewModel.SetSystemProxyAsync(true);

    private async void OnTraySysProxyOffClick(object sender, RoutedEventArgs e)
        => await App.ViewModel.SetSystemProxyAsync(false);

    private async void OnTrayToggleTunClick(object sender, RoutedEventArgs e)
        => await App.ViewModel.SetTunAsync(!App.ViewModel.IsTunEnabled);

    private async void OnTrayShieldsOffClick(object sender, RoutedEventArgs e)
        => await App.ViewModel.SetShieldsLevelAsync(VPangNConstants.ShieldsOff);

    private async void OnTrayShieldsStandardClick(object sender, RoutedEventArgs e)
        => await App.ViewModel.SetShieldsLevelAsync(VPangNConstants.ShieldsStandard);

    private async void OnTrayShieldsAggressiveClick(object sender, RoutedEventArgs e)
        => await App.ViewModel.SetShieldsLevelAsync(VPangNConstants.ShieldsAggressive);

    private async void OnTrayExitClick(object sender, RoutedEventArgs e)
    {
        await ExitApplicationGracefullyAsync();
    }

    public async Task ExitApplicationGracefullyAsync()
    {
        if (_exitSequenceRunning) return;
        _exitSequenceRunning = true;
        _exiting = true;

        bool disconnectOnExit = App.ViewModel.DisconnectOnExit;
        App.ViewModel.StopBackgroundLoops();
        try { TrayIcon.Dispose(); } catch { }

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
        App.ShutdownCore(App.ViewModel.DisconnectOnExit);
        try { Application.Current.Exit(); } catch { }
    }
}
