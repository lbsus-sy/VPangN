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
        _vm.GroupsStateChanged += RefreshProfileCards;
        RefreshAll();
    }

    private void OnUnloaded(object sender, RoutedEventArgs e)
    {
        if (_vm is null) return;
        _vm.PropertyChanged -= OnViewModelPropertyChanged;
        _vm.TrafficHistoryUpdated -= OnTrafficUpdated;
        _vm.ShieldsPulseTriggered -= OnShieldsPulseTriggered;
        _vm.GroupsStateChanged -= RefreshProfileCards;
    }

    private void OnViewModelPropertyChanged(object? sender, PropertyChangedEventArgs e)
    {
        if (e.PropertyName is nameof(MainViewModel.UploadSpeedDisplay) or nameof(MainViewModel.DownloadSpeedDisplay))
        {
            UpdateLiveSpeedTexts();
            return;
        }
        RefreshAll();
    }

    private void UpdateLiveSpeedTexts()
    {
        if (_vm is null) return;
        HeroDownSpeedText.Text = $"↓ {_vm.DownloadSpeedDisplay}";
        HeroUpSpeedText.Text = $"↑ {_vm.UploadSpeedDisplay}";
    }

    private void OnTrafficUpdated()
    {
        if (_vm is null) return;
        UpdateLiveSpeedTexts();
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

        // Live Hiddify-style Real Delay display + 60s auto-refresh status
        HeroDelayText.Text = _vm.IsConnected ? _vm.ActiveRealDelayDisplay : "-- ms";
        HeroDelayTimestampText.Text = _vm.ActiveDelayLastUpdatedDisplay;
        BtnRefreshDelay.IsEnabled = _vm.IsConnected && !_vm.IsRefreshingActiveDelay;

        Color delayColor = !_vm.IsConnected || _vm.ActiveRealDelayMs == 0
            ? Color.FromArgb(255, 100, 116, 139)
            : _vm.ActiveRealDelayMs > 0 && _vm.ActiveRealDelayMs < 200
                ? Color.FromArgb(255, 16, 185, 129)
                : _vm.ActiveRealDelayMs >= 200
                    ? Color.FromArgb(255, 245, 158, 11)
                    : Color.FromArgb(255, 239, 68, 68);
        HeroDelayDot.Fill = new SolidColorBrush(delayColor);
        HeroDelayText.Foreground = new SolidColorBrush(delayColor);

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
        RefreshProfileCards();
    }

    private sealed record ProfileOption(string TargetTag, string Icon, string Title, string Subtitle, Color AccentColor);

    /// <summary>
    /// Hiddify-style clean Profile Selector: displays ONLY top-level Profiles (WARP, each Subscription's Auto-Fastest group,
    /// Auto-Failover for manual nodes, Chain Detour, Direct) instead of dumping dozens of individual nodes onto the Dashboard.
    /// </summary>
    private void RefreshProfileCards()
    {
        if (_vm is null) return;
        ProfileCardsPanel.Children.Clear();

        var profiles = new List<ProfileOption>
        {
            new(
                VPangNConstants.TagWarpBuiltin,
                "⚡",
                "內建 Cloudflare WARP",
                $"開箱即用加密通道 · {_vm.WarpEndpointDisplay}",
                Color.FromArgb(255, 245, 158, 11))
        };

        foreach (var sub in _vm.Subscriptions)
        {
            int cnt = _vm.Nodes.Count(n => n.SubscriptionId == sub.Id);
            if (cnt == 0) continue;
            var autoTag = string.IsNullOrWhiteSpace(sub.AutoGroupTag)
                ? $"sub-auto-{(sub.Id.Length > 12 ? sub.Id[..12] : sub.Id)}"
                : sub.AutoGroupTag;
            string leaf = _vm.LiveGroupSelections.TryGetValue(autoTag, out var resolved) && !string.IsNullOrEmpty(resolved)
                ? $"目前最快：{resolved}"
                : $"自動測速擇優（{cnt} 個節點）";
            profiles.Add(new(autoTag, "📦", $"{sub.Name}（自動最快）", leaf, Color.FromArgb(255, 14, 165, 233)));
        }

        var manualNodes = _vm.Nodes.Where(n => string.IsNullOrEmpty(n.SubscriptionId) && n.Enabled).ToList();
        if (manualNodes.Count == 1)
        {
            var only = manualNodes[0];
            string delayNote = only.LastRealDelayMs > 0 ? $"真延遲 {only.LastRealDelayMs} ms"
                : only.LastLatencyMs > 0 ? $"TCP {only.LastLatencyMs} ms"
                : $"{only.Type.ToUpperInvariant()} · {only.Server}";
            profiles.Add(new(only.Tag, string.IsNullOrEmpty(only.Region.FlagEmoji) ? "🌐" : only.Region.FlagEmoji, only.Tag, $"手動節點 · {delayNote}", Color.FromArgb(255, 16, 185, 129)));
        }
        else if (manualNodes.Count > 1)
        {
            profiles.Add(new(VPangNConstants.TagAutoUrlTest, "✨", "全部自訂節點（自動容災）", $"自動選取最快節點（{manualNodes.Count} 個手動節點）", Color.FromArgb(255, 16, 185, 129)));
        }

        if (_vm.WarpChainEnabled)
        {
            profiles.Add(new(VPangNConstants.TagWarpChain, "🔗", "自訂節點 + WARP 落地", "經由自訂節點中轉後從 WARP 乾淨出口", Color.FromArgb(255, 139, 92, 246)));
        }

        // If user explicitly selected a specific single node inside a subscription, show a clean chip for it so they always see what's active!
        if (!profiles.Any(p => string.Equals(p.TargetTag, _vm.SelectedOutbound, StringComparison.OrdinalIgnoreCase))
            && !string.IsNullOrEmpty(_vm.SelectedOutbound)
            && _vm.SelectedOutbound != VPangNConstants.TagDirect)
        {
            var activeNode = _vm.Nodes.FirstOrDefault(n => string.Equals(n.Tag, _vm.SelectedOutbound, StringComparison.OrdinalIgnoreCase));
            string flag = activeNode is not null && !string.IsNullOrEmpty(activeNode.Region.FlagEmoji) ? activeNode.Region.FlagEmoji : "🎯";
            profiles.Insert(1, new(_vm.SelectedOutbound, flag, $"{_vm.SelectedOutbound}（單選節點）", "目前手動指定的代理節點", Color.FromArgb(255, 16, 185, 129)));
        }

        profiles.Add(new(VPangNConstants.TagDirect, "🏠", "本地直連 (Direct)", "不經過代理節點直接連網", Color.FromArgb(255, 100, 116, 139)));

        // Lay out cleanly in 2-column rows
        for (int i = 0; i < profiles.Count; i += 2)
        {
            var rowGrid = new Grid { ColumnSpacing = 12 };
            rowGrid.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
            rowGrid.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });

            var leftCard = BuildProfileCard(profiles[i]);
            Grid.SetColumn(leftCard, 0);
            rowGrid.Children.Add(leftCard);

            if (i + 1 < profiles.Count)
            {
                var rightCard = BuildProfileCard(profiles[i + 1]);
                Grid.SetColumn(rightCard, 1);
                rowGrid.Children.Add(rightCard);
            }

            ProfileCardsPanel.Children.Add(rowGrid);
        }
    }

    private Border BuildProfileCard(ProfileOption opt)
    {
        bool isSelected = _vm is not null && string.Equals(_vm.SelectedOutbound, opt.TargetTag, StringComparison.OrdinalIgnoreCase);

        var grid = new Grid { ColumnSpacing = 12 };
        grid.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
        grid.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
        grid.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });

        var iconBox = new Border
        {
            Width = 36,
            Height = 36,
            CornerRadius = new CornerRadius(10),
            Background = new SolidColorBrush(Color.FromArgb(32, opt.AccentColor.R, opt.AccentColor.G, opt.AccentColor.B)),
            VerticalAlignment = VerticalAlignment.Center,
            Child = new TextBlock { Text = opt.Icon, FontSize = 18, HorizontalAlignment = HorizontalAlignment.Center, VerticalAlignment = VerticalAlignment.Center }
        };
        Grid.SetColumn(iconBox, 0);
        grid.Children.Add(iconBox);

        var info = new StackPanel { VerticalAlignment = VerticalAlignment.Center, Spacing = 2 };
        info.Children.Add(new TextBlock
        {
            Text = opt.Title,
            FontSize = 13,
            FontWeight = Microsoft.UI.Text.FontWeights.SemiBold,
            TextTrimming = TextTrimming.CharacterEllipsis
        });
        info.Children.Add(new TextBlock
        {
            Text = opt.Subtitle,
            FontSize = 11,
            Foreground = (Brush)Application.Current.Resources["VpMutedText"],
            TextTrimming = TextTrimming.CharacterEllipsis
        });
        Grid.SetColumn(info, 1);
        grid.Children.Add(info);

        if (isSelected)
        {
            var badge = new Border
            {
                CornerRadius = new CornerRadius(999),
                Padding = new Thickness(9, 3, 9, 3),
                VerticalAlignment = VerticalAlignment.Center,
                Background = new SolidColorBrush(Color.FromArgb(38, opt.AccentColor.R, opt.AccentColor.G, opt.AccentColor.B)),
                Child = new TextBlock
                {
                    Text = "使用中",
                    FontSize = 11,
                    FontWeight = Microsoft.UI.Text.FontWeights.SemiBold,
                    Foreground = new SolidColorBrush(opt.AccentColor)
                }
            };
            Grid.SetColumn(badge, 2);
            grid.Children.Add(badge);
        }

        var card = new Border
        {
            CornerRadius = new CornerRadius(12),
            Padding = new Thickness(14, 10, 14, 10),
            Background = isSelected
                ? new SolidColorBrush(Color.FromArgb(24, opt.AccentColor.R, opt.AccentColor.G, opt.AccentColor.B))
                : (Brush)Application.Current.Resources["VpSubtleSurface"],
            BorderThickness = new Thickness(isSelected ? 1.5 : 1),
            BorderBrush = isSelected
                ? new SolidColorBrush(opt.AccentColor)
                : (Brush)Application.Current.Resources["VpCardBorder"],
            Child = grid
        };
        card.Tapped += async (_, _) =>
        {
            if (_vm is not null)
            {
                await _vm.SelectGroupOutboundAsync(VPangNConstants.TagProxySelect, opt.TargetTag);
            }
        };
        return card;
    }

    private async void OnConnectButtonClicked(object? sender, EventArgs e)
    {
        if (_vm is not null) await _vm.ToggleConnectionAsync();
    }

    private async void OnRefreshDelayClick(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.RefreshActiveDelayAsync();
    }

    private void OnOpenNodesClick(object sender, RoutedEventArgs e)
    {
        App.MainWin?.NavigateToPage("nodes");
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
