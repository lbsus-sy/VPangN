using System.ComponentModel;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Media;
using VPangN.CoreClient.Models;
using VPangN.CoreClient.ViewModels;
using Windows.UI;

namespace VPangN.App.Views;

public sealed partial class DashboardPage : Page
{
    private MainViewModel? _vm;
    private bool _suppressSwitchEvent;

    public DashboardPage()
    {
        InitializeComponent();
        Loaded += OnLoaded;
        Unloaded += OnUnloaded;
    }

    private void OnLoaded(object sender, RoutedEventArgs e)
    {
        _vm = App.ViewModel;
        _vm.PropertyChanged += OnViewModelPropertyChanged;
        _vm.TrafficHistoryUpdated += OnTrafficUpdated;
        _vm.ShieldsPulseTriggered += OnShieldsPulseTriggered;
        _vm.GroupsStateChanged += RefreshQuickSwitchStrip;
        RefreshAll();
    }

    private void OnUnloaded(object sender, RoutedEventArgs e)
    {
        if (_vm is null) return;
        _vm.PropertyChanged -= OnViewModelPropertyChanged;
        _vm.TrafficHistoryUpdated -= OnTrafficUpdated;
        _vm.ShieldsPulseTriggered -= OnShieldsPulseTriggered;
        _vm.GroupsStateChanged -= RefreshQuickSwitchStrip;
    }

    private void OnViewModelPropertyChanged(object? sender, PropertyChangedEventArgs e)
    {
        RefreshAll();
    }

    private void OnTrafficUpdated()
    {
        if (_vm is null) return;
        TrafficChart.UpdateSamples(_vm.TrafficHistory, _vm.UploadSpeedDisplay, _vm.DownloadSpeedDisplay);
        TotalDownLabel.Text = $"總下行 {_vm.DownloadTotalDisplay}";
        TotalUpLabel.Text = $"總上行 {_vm.UploadTotalDisplay}";
        ActiveConnsLabel.Text = $"{_vm.ActiveConnections} 連線";
    }

    private void OnShieldsPulseTriggered(BlockedEvent ev)
    {
        ShieldsCard.TriggerMicroPulse(ev.Domain);
    }

    private void RefreshAll()
    {
        if (_vm is null) return;

        ConnectButton.UpdateState(_vm.SemanticState, _vm.IsBusy);
        HeroTitle.Text = _vm.StatusTitle;
        HeroSubtitle.Text = _vm.StatusSubtitle;
        UptimeLabel.Text = _vm.UptimeDisplay;

        Color dotColor = _vm.SemanticState switch
        {
            VPangNConstants.SemanticWarpProtected => Color.FromArgb(255, 245, 158, 11),
            VPangNConstants.SemanticNodeAccelerated => Color.FromArgb(255, 16, 185, 129),
            _ => Color.FromArgb(255, 100, 116, 139)
        };
        SemanticDot.Fill = new SolidColorBrush(dotColor);
        SemanticPillText.Text = _vm.SemanticState switch
        {
            VPangNConstants.SemanticWarpProtected => "暖金保護 · Cloudflare WARP",
            VPangNConstants.SemanticNodeAccelerated => $"電光加速 · {_vm.ActiveOutboundDisplay}",
            _ => "靜謐待機 · 一鍵即連"
        };
        ExitIpSummaryText.Text = _vm.ExitIpSummary;

        // Highlight active mode button
        var activeBg = new SolidColorBrush(Color.FromArgb(52, 14, 165, 233));
        var clear = new SolidColorBrush(Color.FromArgb(0, 0, 0, 0));
        BtnModeWarp.Background = _vm.ActiveMode == VPangNConstants.ModeWarp ? new SolidColorBrush(Color.FromArgb(52, 245, 158, 11)) : clear;
        BtnModeCustom.Background = _vm.ActiveMode == VPangNConstants.ModeCustom ? activeBg : clear;
        BtnModeChain.Background = _vm.ActiveMode == VPangNConstants.ModeChainWarp || _vm.WarpChainEnabled ? activeBg : clear;

        // Highlight active routing mode button
        var routeActiveBg = new SolidColorBrush(Color.FromArgb(52, 16, 185, 129));
        BtnRouteRule.Background = _vm.RoutingMode == VPangNConstants.RoutingModeRule ? routeActiveBg : clear;
        BtnRouteGlobal.Background = _vm.RoutingMode == VPangNConstants.RoutingModeGlobal ? activeBg : clear;
        BtnRouteDirect.Background = _vm.RoutingMode == VPangNConstants.RoutingModeDirect ? new SolidColorBrush(Color.FromArgb(52, 148, 163, 184)) : clear;

        _suppressSwitchEvent = true;
        ChainDetourSwitch.IsOn = _vm.WarpChainEnabled;
        WinTunSwitch.IsOn = _vm.IsTunEnabled;
        _suppressSwitchEvent = false;

        TransportBadgeText.Text = _vm.TransportModeLabel;
        if (_vm.IsServiceMode || _vm.IsCoreElevated)
        {
            WinTunServicePill.Background = new SolidColorBrush(Color.FromArgb(40, 16, 185, 129));
            WinTunServicePillText.Foreground = new SolidColorBrush(Color.FromArgb(255, 16, 185, 129));
            WinTunServicePillText.Text = _vm.IsTunEnabled ? "全域接管中" : "服務就緒";
            WinTunSubtitleText.Text = _vm.DnsLeakAuditSummary;
        }
        else
        {
            WinTunServicePill.Background = new SolidColorBrush(Color.FromArgb(40, 245, 158, 11));
            WinTunServicePillText.Foreground = new SolidColorBrush(Color.FromArgb(255, 245, 158, 11));
            WinTunServicePillText.Text = _vm.SetSystemProxyEnabled ? "系統代理中" : "需背景服務";
            WinTunSubtitleText.Text = _vm.SetSystemProxyEnabled
                ? "已啟用自動系統代理；前往「設定」安裝服務可升級 WinTUN 全域"
                : "前往「設定」一鍵安裝背景服務後即可開啟 WinTUN 全域接管";
        }

        ShieldsCard.UpdateDisplay(_vm.ShieldsLevel, _vm.TodayBlockedCount, _vm.TodaySavedTrafficDisplay, _vm.LastBlockedDomain);
        OnTrafficUpdated();
        RefreshQuickSwitchStrip();
    }

    private void RefreshQuickSwitchStrip()
    {
        if (_vm is null) return;
        QuickSwitchStrip.Children.Clear();
        foreach (var target in _vm.QuickSwitchTargets.Take(12))
        {
            bool isSelected = string.Equals(_vm.SelectedOutbound, target, StringComparison.OrdinalIgnoreCase);
            var label = VPangN.CoreClient.Services.Formatters.FormatOutboundLabel(target, _vm.Subscriptions);
            var btn = new Button
            {
                Content = target == VPangNConstants.TagWarpBuiltin ? "⚡ 內建 WARP"
                        : target == VPangNConstants.TagWarpChain ? "🔗 節點+WARP 落地"
                        : target == VPangNConstants.TagDirect ? "🏠 本地直連"
                        : label,
                CornerRadius = new CornerRadius(10),
                Padding = new Thickness(14, 8, 14, 8),
                Background = isSelected
                    ? new SolidColorBrush(Color.FromArgb(56, 14, 165, 233))
                    : (Brush)Application.Current.Resources["VpSubtleSurface"],
                BorderBrush = isSelected
                    ? new SolidColorBrush(Color.FromArgb(255, 14, 165, 233))
                    : new SolidColorBrush(Color.FromArgb(0, 0, 0, 0)),
                Tag = target
            };
            btn.Click += async (s, _) =>
            {
                if (s is Button b && b.Tag is string tag && _vm is not null)
                {
                    await _vm.SelectGroupOutboundAsync(VPangNConstants.TagProxySelect, tag);
                }
            };
            QuickSwitchStrip.Children.Add(btn);
        }
    }

    private async void OnConnectButtonClicked(object? sender, EventArgs e)
    {
        if (_vm is not null) await _vm.ToggleConnectionAsync();
    }

    private async void OnModeWarpClick(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.SetModeAsync(VPangNConstants.ModeWarp, chainWarp: false);
    }

    private async void OnModeCustomClick(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.SetModeAsync(VPangNConstants.ModeCustom, chainWarp: false);
    }

    private async void OnModeChainClick(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.SetModeAsync(VPangNConstants.ModeChainWarp, chainWarp: true);
    }

    private async void OnChainDetourToggled(object sender, RoutedEventArgs e)
    {
        if (_suppressSwitchEvent || _vm is null) return;
        bool on = ChainDetourSwitch.IsOn;
        await _vm.SetModeAsync(on ? VPangNConstants.ModeChainWarp : _vm.ActiveMode, chainWarp: on);
    }

    private async void OnWinTunToggled(object sender, RoutedEventArgs e)
    {
        if (_suppressSwitchEvent || _vm is null) return;
        bool on = WinTunSwitch.IsOn;
        await _vm.SetTunAsync(on, strictRoute: _vm.StrictRouteEnabled, preventDnsLeak: _vm.PreventDnsLeakEnabled);
    }

    private async void OnShieldsTierSelected(string level)
    {
        if (_vm is not null) await _vm.SetShieldsLevelAsync(level);
    }

    private async void OnRouteRuleClick(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.SetRoutingModeAsync(VPangNConstants.RoutingModeRule);
    }

    private async void OnRouteGlobalClick(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.SetRoutingModeAsync(VPangNConstants.RoutingModeGlobal);
    }

    private async void OnRouteDirectClick(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.SetRoutingModeAsync(VPangNConstants.RoutingModeDirect);
    }

    private async void OnCheckExitIpClick(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.CheckExitIPAsync();
    }
}
