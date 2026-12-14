using System.ComponentModel;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Media;
using VPangN.CoreClient.Services;
using VPangN.CoreClient.ViewModels;
using Windows.UI;

namespace VPangN.App.Views;

public sealed partial class SettingsPage : Page
{
    private MainViewModel? _vm;
    private bool _initializing = true;

    public SettingsPage()
    {
        InitializeComponent();
        Loaded += OnLoaded;
        Unloaded += OnUnloaded;
    }

    private void OnLoaded(object sender, RoutedEventArgs e)
    {
        _vm = App.ViewModel;
        _vm.PropertyChanged += OnViewModelPropertyChanged;
        _vm.RefreshWindowsServiceState();
        RefreshUI();
    }

    private void OnUnloaded(object sender, RoutedEventArgs e)
    {
        if (_vm is not null)
        {
            _vm.PropertyChanged -= OnViewModelPropertyChanged;
        }
    }

    private void OnViewModelPropertyChanged(object? sender, PropertyChangedEventArgs e)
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
        RefreshUI();
    }

    private void RefreshUI()
    {
        if (_vm is null) return;
        _initializing = true;

        CoreVersionText.Text = _vm.CoreVersion;
        TransportLabel.Text = _vm.TransportModeLabel;
        PipePathLabel.Text = _vm.IpcPipeDisplay;
        WintunDriverLabel.Text = _vm.IsWintunEmbedded ? "sing-tun 內嵌驅動就緒" : "未偵測內嵌驅動";
        NetWatchSummaryLabel.Text = _vm.LastNetworkRecoverySummary;

        ServiceStatusBadgeText.Text = _vm.WindowsServiceStateLabel;
        if (_vm.WindowsServiceRunning)
        {
            ServiceStatusBadge.Background = new SolidColorBrush(Color.FromArgb(40, 16, 185, 129));
            ServiceStatusBadgeText.Foreground = new SolidColorBrush(Color.FromArgb(255, 16, 185, 129));
        }
        else if (_vm.WindowsServiceInstalled)
        {
            ServiceStatusBadge.Background = new SolidColorBrush(Color.FromArgb(40, 14, 165, 233));
            ServiceStatusBadgeText.Foreground = new SolidColorBrush(Color.FromArgb(255, 14, 165, 233));
        }
        else
        {
            ServiceStatusBadge.Background = new SolidColorBrush(Color.FromArgb(40, 245, 158, 11));
            ServiceStatusBadgeText.Foreground = new SolidColorBrush(Color.FromArgb(255, 245, 158, 11));
        }

        DnsAuditBadgeLabel.Text = _vm.DnsLeakProtected ? "零洩漏保護就緒" : "建議啟用防洩漏";
        DnsAuditBadgeLabel.Foreground = _vm.DnsLeakProtected
            ? new SolidColorBrush(Color.FromArgb(255, 16, 185, 129))
            : new SolidColorBrush(Color.FromArgb(255, 245, 158, 11));
        DnsAuditDetailLabel.Text = _vm.DnsLeakAuditSummary;

        SystemProxySwitch.IsOn = _vm.SetSystemProxyEnabled;
        SettingsWinTunSwitch.IsOn = _vm.IsTunEnabled;
        StrictDnsSwitch.IsOn = _vm.StrictRouteEnabled && _vm.PreventDnsLeakEnabled;
        LabsRewriteSwitch.IsOn = _vm.LabsHttpsRewriteEnabled;
        CloseToTraySwitch.IsOn = _vm.CloseToTrayEnabled;
        DisconnectOnExitSwitch.IsOn = _vm.DisconnectOnExit;
        AutoStartSwitch.IsOn = _vm.AutoStartEnabled;
        BtnClearCache.IsEnabled = !_vm.IsBusy;

        UpdateStatusLabel.Text = _vm.UpdateStatusSummary;
        BtnCheckUpdate.IsEnabled = !_vm.IsCheckingUpdate && !_vm.IsDownloadingUpdate;
        BtnCheckUpdate.Content = _vm.IsCheckingUpdate ? "檢查中…" : "檢查更新";
        BtnApplyUpdate.Visibility = _vm.HasAvailableUpdate ? Visibility.Visible : Visibility.Collapsed;
        BtnApplyUpdate.IsEnabled = !_vm.IsDownloadingUpdate;
        BtnApplyUpdate.Content = _vm.IsDownloadingUpdate ? $"下載中 {_vm.UpdateDownloadProgress:0}%" : "⬇ 立即覆蓋更新";
        UpdateProgressBar.Visibility = _vm.IsDownloadingUpdate ? Visibility.Visible : Visibility.Collapsed;
        UpdateProgressBar.Value = _vm.UpdateDownloadProgress;

        BtnStartService.IsEnabled = _vm.WindowsServiceInstalled && !_vm.WindowsServiceRunning && !_vm.IsBusy;
        BtnStopService.IsEnabled = _vm.WindowsServiceRunning && !_vm.IsBusy;
        BtnUninstallService.IsEnabled = _vm.WindowsServiceInstalled && !_vm.IsBusy;
        BtnInstallService.IsEnabled = !_vm.IsBusy;

        ThemeCombo.SelectedIndex = _vm.SelectedTheme switch
        {
            "Dark" => 1,
            "Light" => 2,
            _ => 0
        };

        _initializing = false;
    }

    private void OnThemeSelectionChanged(object sender, SelectionChangedEventArgs e)
    {
        if (_initializing || _vm is null) return;
        if (ThemeCombo.SelectedItem is ComboBoxItem item && item.Tag is string theme)
        {
            _vm.NotifyThemeChanged(theme);
        }
    }

    private async void OnLabsRewriteToggled(object sender, RoutedEventArgs e)
    {
        if (_initializing || _vm is null) return;
        bool on = LabsRewriteSwitch.IsOn;
        _vm.ConfigStore.CommitVisualChange(cfg =>
        {
            cfg.Labs.HttpsRewrite.Enabled = on;
        }, ConfigChangeOrigin.QuickAction);
        await _vm.SaveAndApplyConfigAsync();
    }

    private async void OnSystemProxyToggled(object sender, RoutedEventArgs e)
    {
        if (_initializing || _vm is null) return;
        await _vm.SetSystemProxyAsync(SystemProxySwitch.IsOn);
    }

    private async void OnWinTunToggled(object sender, RoutedEventArgs e)
    {
        if (_initializing || _vm is null) return;
        await _vm.SetTunAsync(SettingsWinTunSwitch.IsOn, strictRoute: StrictDnsSwitch.IsOn, preventDnsLeak: StrictDnsSwitch.IsOn);
    }

    private async void OnStrictDnsToggled(object sender, RoutedEventArgs e)
    {
        if (_initializing || _vm is null) return;
        bool protect = StrictDnsSwitch.IsOn;
        _vm.ConfigStore.CommitVisualChange(cfg =>
        {
            cfg.Engine.Tun.StrictRoute = protect;
            cfg.Dns.PreventLeak = protect;
        }, ConfigChangeOrigin.QuickAction);
        await _vm.SaveAndApplyConfigAsync();
        await _vm.RefreshSystemStatusAsync();
    }

    private async void OnResetNetworkClick(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.ResetNetworkAsync();
    }

    private async void OnInstallServiceClick(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.InvokeWindowsServiceActionAsync("install");
    }

    private async void OnStartServiceClick(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.InvokeWindowsServiceActionAsync("start");
    }

    private async void OnStopServiceClick(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.InvokeWindowsServiceActionAsync("stop");
    }

    private async void OnUninstallServiceClick(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.InvokeWindowsServiceActionAsync("uninstall");
    }

    private void OnCloseToTrayToggled(object sender, RoutedEventArgs e)
    {
        if (_initializing || _vm is null) return;
        _vm.CloseToTrayEnabled = CloseToTraySwitch.IsOn;
    }

    private async void OnDisconnectOnExitToggled(object sender, RoutedEventArgs e)
    {
        if (_initializing || _vm is null) return;
        await _vm.SetDisconnectOnExitAsync(DisconnectOnExitSwitch.IsOn);
    }

    private async void OnClearCacheClick(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.ClearCacheAsync();
    }

    private void OnAutoStartToggled(object sender, RoutedEventArgs e)
    {
        if (_initializing || _vm is null) return;
        _vm.SetAutoStart(AutoStartSwitch.IsOn);
    }

    private async void OnRefreshSystemClick(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.RefreshSystemStatusAsync();
    }

    private async void OnCheckUpdateClick(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.CheckForUpdatesAsync(silent: false);
    }

    private async void OnApplyUpdateClick(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.DownloadAndApplyUpdateAsync();
    }
}
