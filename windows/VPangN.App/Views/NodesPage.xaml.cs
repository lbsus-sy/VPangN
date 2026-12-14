using System.ComponentModel;
using System.Runtime.InteropServices.WindowsRuntime;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Media;
using Microsoft.UI.Xaml.Media.Imaging;
using VPangN.CoreClient.Models;
using VPangN.CoreClient.Services;
using VPangN.CoreClient.ViewModels;
using Windows.ApplicationModel.DataTransfer;
using Windows.Storage.Streams;
using Windows.UI;

namespace VPangN.App.Views;

public sealed partial class NodesPage : Page
{
    private const string FilterAll = "__ALL__";
    private const string FilterManual = "__MANUAL__";

    private MainViewModel? _vm;
    private string _selectedSubFilter = FilterAll;
    private int _gridColumns = 2;

    public NodesPage()
    {
        InitializeComponent();
        Loaded += OnLoaded;
        Unloaded += OnUnloaded;
    }

    private void OnLoaded(object sender, RoutedEventArgs e)
    {
        _vm = App.ViewModel;
        _vm.PropertyChanged += OnVmChanged;
        _vm.GroupsStateChanged += RefreshNodes;
        _gridColumns = ActualWidth > 0 && ActualWidth < 680 ? 1 : 2;
        RefreshNodes();
    }

    private void OnUnloaded(object sender, RoutedEventArgs e)
    {
        if (_vm is null) return;
        _vm.PropertyChanged -= OnVmChanged;
        _vm.GroupsStateChanged -= RefreshNodes;
    }

    private void OnPageSizeChanged(object sender, SizeChangedEventArgs e)
    {
        int nextCols = e.NewSize.Width < 680 ? 1 : 2;
        if (nextCols != _gridColumns)
        {
            _gridColumns = nextCols;
            RefreshNodes();
        }
    }

    private void OnVmChanged(object? sender, PropertyChangedEventArgs e)
    {
        if (e.PropertyName is nameof(MainViewModel.UploadSpeedDisplay)
            or nameof(MainViewModel.DownloadSpeedDisplay)
            or nameof(MainViewModel.UptimeDisplay)
            or nameof(MainViewModel.ActiveDelayLastUpdatedDisplay))
            return;
        RefreshNodes();
    }

    private SubscriptionConfig? GetActiveSubscription()
    {
        if (_vm is null || _selectedSubFilter is FilterAll or FilterManual) return null;
        return _vm.Subscriptions.FirstOrDefault(s => s.Id == _selectedSubFilter);
    }

    private void RefreshNodes()
    {
        if (_vm is null) return;

        WarpMetaLineText.Text = $"{_vm.WarpAccountStatus}  ·  端點：{_vm.WarpEndpointDisplay}  ·  延遲：{_vm.WarpLatencyDisplay}";
        bool isWarpActive = string.Equals(_vm.SelectedOutbound, VPangNConstants.TagWarpBuiltin, StringComparison.OrdinalIgnoreCase);
        BtnSelectWarp.Content = isWarpActive ? "✅ 使用中" : "選用 WARP";

        TestingProgressBar.Visibility = _vm.IsTestingNodes ? Visibility.Visible : Visibility.Collapsed;
        BtnTcping.IsEnabled = !_vm.IsTestingNodes;
        BtnRealDelay.IsEnabled = !_vm.IsTestingNodes;
        BtnSpeedTest.IsEnabled = !_vm.IsTestingNodes;

        if (_selectedSubFilter is not FilterAll and not FilterManual && GetActiveSubscription() is null)
        {
            _selectedSubFilter = FilterAll;
        }

        RefreshSubscriptionTabs();
        RefreshActiveSubCard();

        var q = SearchBox.Text?.Trim() ?? string.Empty;
        var filtered = _vm.Nodes.Where(n =>
        {
            if (_selectedSubFilter == FilterManual && !string.IsNullOrEmpty(n.SubscriptionId)) return false;
            if (_selectedSubFilter is not FilterAll and not FilterManual && n.SubscriptionId != _selectedSubFilter) return false;
            if (string.IsNullOrEmpty(q)) return true;
            return n.Tag.Contains(q, StringComparison.OrdinalIgnoreCase)
                || n.Type.Contains(q, StringComparison.OrdinalIgnoreCase)
                || n.Server.Contains(q, StringComparison.OrdinalIgnoreCase)
                || (n.Region.CountryCode?.Contains(q, StringComparison.OrdinalIgnoreCase) ?? false);
        }).ToList();

        NodeCountLabel.Text = $"{filtered.Count} / {_vm.Nodes.Count} 個節點";
        EmptyStateCard.Visibility = _vm.Nodes.Count == 0 ? Visibility.Visible : Visibility.Collapsed;

        // Render clean Hiddify-style 2-column (or 1-column on narrow windows) proxy card grid
        NodesListPanel.Children.Clear();
        int cols = Math.Max(1, _gridColumns);
        for (int i = 0; i < filtered.Count; i += cols)
        {
            var rowGrid = new Grid { ColumnSpacing = 12 };
            for (int c = 0; c < cols; c++)
            {
                rowGrid.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
            }

            for (int c = 0; c < cols && i + c < filtered.Count; c++)
            {
                var node = filtered[i + c];
                int origIdx = _vm.Nodes.IndexOf(node);
                bool isSelected = string.Equals(_vm.SelectedOutbound, node.Tag, StringComparison.OrdinalIgnoreCase);
                bool isResolved = string.Equals(_vm.ResolvedOutbound, node.Tag, StringComparison.OrdinalIgnoreCase);
                var card = BuildHiddifyProxyCard(node, origIdx, isSelected, isResolved);
                Grid.SetColumn(card, c);
                rowGrid.Children.Add(card);
            }
            NodesListPanel.Children.Add(rowGrid);
        }
    }

    private void RefreshSubscriptionTabs()
    {
        if (_vm is null) return;
        SubscriptionTabsPanel.Children.Clear();

        void AddTab(string filterId, string title)
        {
            bool active = _selectedSubFilter == filterId;
            var btn = new Button
            {
                Content = title,
                CornerRadius = new CornerRadius(999),
                Padding = new Thickness(14, 6, 14, 6),
                Background = active
                    ? new SolidColorBrush(Color.FromArgb(56, 14, 165, 233))
                    : (Brush)Application.Current.Resources["VpSubtleSurface"],
                BorderBrush = active
                    ? new SolidColorBrush(Color.FromArgb(255, 14, 165, 233))
                    : new SolidColorBrush(Color.FromArgb(0, 0, 0, 0))
            };
            btn.Click += (_, _) =>
            {
                _selectedSubFilter = filterId;
                RefreshNodes();
            };
            SubscriptionTabsPanel.Children.Add(btn);
        }

        AddTab(FilterAll, $"全部節點 ({_vm.Nodes.Count})");
        int manualCount = _vm.Nodes.Count(n => string.IsNullOrEmpty(n.SubscriptionId));
        if (manualCount > 0 || _vm.Subscriptions.Count > 0)
        {
            AddTab(FilterManual, $"手動匯入 ({manualCount})");
        }
        foreach (var sub in _vm.Subscriptions)
        {
            int cnt = _vm.Nodes.Count(n => n.SubscriptionId == sub.Id);
            AddTab(sub.Id, $"📦 {sub.Name} ({cnt})");
        }
    }

    private void RefreshActiveSubCard()
    {
        var sub = GetActiveSubscription();
        if (sub is null || _vm is null)
        {
            ActiveSubCard.Visibility = Visibility.Collapsed;
            return;
        }
        ActiveSubCard.Visibility = Visibility.Visible;
        ActiveSubNameText.Text = $"📦 {sub.Name}";
        int cnt = _vm.Nodes.Count(n => n.SubscriptionId == sub.Id);
        ActiveSubCountBadge.Text = $"{cnt} 個節點";

        var autoTag = string.IsNullOrWhiteSpace(sub.AutoGroupTag)
            ? $"sub-auto-{(sub.Id.Length > 12 ? sub.Id[..12] : sub.Id)}"
            : sub.AutoGroupTag;
        bool isAutoSelected = string.Equals(_vm.SelectedOutbound, autoTag, StringComparison.OrdinalIgnoreCase);
        string resolvedHint = _vm.LiveGroupSelections.TryGetValue(autoTag, out var leaf) && !string.IsNullOrEmpty(leaf)
            ? $"目前自動最快：{leaf}"
            : "點擊右側按鈕自動挑選此訂閱內最快節點（斷線自動容災）";
        ActiveSubMetaText.Text = $"{resolvedHint} · 同步於 {(string.IsNullOrEmpty(sub.LastUpdated) ? "剛剛" : sub.LastUpdated)}";
        BtnSelectSubAuto.Content = isAutoSelected ? "✅ 已啟用自動最快" : "⚡ 連線此訂閱最快節點";

        if (sub.TrafficInfo is { TotalBytes: > 0 } ti)
        {
            ActiveSubTrafficRow.Visibility = Visibility.Visible;
            long used = ti.UploadBytes + ti.DownloadBytes;
            double pct = Math.Clamp((double)used / ti.TotalBytes * 100.0, 0, 100);
            ActiveSubQuotaBar.Value = pct;
            ActiveSubQuotaText.Text =
                $"流量 {Formatters.FormatBytes(used)} / {Formatters.FormatBytes(ti.TotalBytes)} · 到期 {Formatters.FormatExpireUnix(ti.ExpireUnix)}";
        }
        else
        {
            ActiveSubTrafficRow.Visibility = Visibility.Collapsed;
        }
    }

    /// <summary>
    /// Hiddify-inspired compact, click-anywhere proxy card:
    ///   Top:    Flag + Node Name + overflow menu (⋯)
    ///   Middle: Protocol / Transport pill + Active / Auto-Fastest badge
    ///   Bottom: Crisp Real Delay indicator + optional TCPing & Speed MB/s badge
    /// </summary>
    private Border BuildHiddifyProxyCard(NodeConfig node, int origIdx, bool isSelected, bool isResolved)
    {
        bool active = isSelected || isResolved;
        var accent = isSelected ? Color.FromArgb(255, 16, 185, 129) : Color.FromArgb(255, 14, 165, 233);

        var root = new StackPanel { Spacing = 8 };

        // Row 1: Flag + Name + Overflow Menu (⋯)
        var topRow = new Grid { ColumnSpacing = 8 };
        topRow.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
        topRow.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
        topRow.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });

        var flagText = new TextBlock
        {
            Text = string.IsNullOrEmpty(node.Region.FlagEmoji) ? "🌐" : node.Region.FlagEmoji,
            FontSize = 20,
            VerticalAlignment = VerticalAlignment.Center
        };
        Grid.SetColumn(flagText, 0);
        topRow.Children.Add(flagText);

        var nameText = new TextBlock
        {
            Text = node.Tag,
            FontSize = 14,
            FontWeight = Microsoft.UI.Text.FontWeights.SemiBold,
            VerticalAlignment = VerticalAlignment.Center,
            TextTrimming = TextTrimming.CharacterEllipsis
        };
        Grid.SetColumn(nameText, 1);
        topRow.Children.Add(nameText);

        var moreMenu = new MenuFlyout();
        var mReal = new MenuFlyoutItem { Text = "⚡ 測真連接延遲 (Real Ping)" };
        mReal.Click += async (_, _) => { if (_vm is not null) await _vm.TestNodesAsync("real", [node.Tag]); };
        moreMenu.Items.Add(mReal);

        var mTcping = new MenuFlyoutItem { Text = "測 TCPing 延遲" };
        mTcping.Click += async (_, _) => { if (_vm is not null) await _vm.TestNodesAsync("tcping", [node.Tag]); };
        moreMenu.Items.Add(mTcping);

        var mSpeed = new MenuFlyoutItem { Text = "測真實下載速度 (MB/s)" };
        mSpeed.Click += async (_, _) => { if (_vm is not null) await _vm.SpeedTestNodesAsync([node.Tag]); };
        moreMenu.Items.Add(mSpeed);

        moreMenu.Items.Add(new MenuFlyoutSeparator());

        var mShare = new MenuFlyoutItem { Text = "複製分享連結 / 顯示 QR 碼" };
        mShare.Click += async (_, _) => await ShowShareDialogAsync(node);
        moreMenu.Items.Add(mShare);

        var mEdit = new MenuFlyoutItem { Text = "在編輯器中修改" };
        mEdit.Click += (_, _) =>
        {
            if (_vm is null) return;
            _vm.EditingNodeIndex = origIdx;
            _vm.EditingNode = node;
            App.MainWin?.NavigateToPage("editor");
        };
        moreMenu.Items.Add(mEdit);

        var mDel = new MenuFlyoutItem { Text = "刪除節點" };
        mDel.Click += async (_, _) => { if (_vm is not null) await _vm.DeleteNodeAtAsync(origIdx); };
        moreMenu.Items.Add(mDel);

        var moreBtn = new Button
        {
            Content = "⋯",
            CornerRadius = new CornerRadius(8),
            Padding = new Thickness(8, 2, 8, 2),
            Background = new SolidColorBrush(Color.FromArgb(0, 0, 0, 0)),
            BorderThickness = new Thickness(0),
            Flyout = moreMenu
        };
        moreBtn.Tapped += (_, e) => e.Handled = true;
        Grid.SetColumn(moreBtn, 2);
        topRow.Children.Add(moreBtn);
        root.Children.Add(topRow);

        // Row 2: Protocol + Transport + Active indicator
        var metaRow = new StackPanel { Orientation = Orientation.Horizontal, Spacing = 6 };
        string protoLabel = node.Type.ToUpperInvariant() + (node.Tls.Reality.Enabled ? " · REALITY" : $" · {node.Transport.Type.ToUpperInvariant()}");
        metaRow.Children.Add(MakePill(protoLabel, Color.FromArgb(255, 14, 165, 233), Color.FromArgb(26, 14, 165, 233)));

        if (isSelected)
        {
            metaRow.Children.Add(MakePill("● 使用中", Color.FromArgb(255, 16, 185, 129), Color.FromArgb(32, 16, 185, 129)));
        }
        else if (isResolved)
        {
            metaRow.Children.Add(MakePill("⚡ 自動最快", Color.FromArgb(255, 16, 185, 129), Color.FromArgb(32, 16, 185, 129)));
        }
        root.Children.Add(metaRow);

        // Row 3: Endpoint subtitle + Right-aligned Hiddify latency & speed metrics
        var bottomRow = new Grid { ColumnSpacing = 8 };
        bottomRow.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
        bottomRow.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });

        var addrText = new TextBlock
        {
            Text = $"{node.Server}:{node.Port}",
            FontSize = 11,
            Foreground = (Brush)Application.Current.Resources["VpMutedText"],
            VerticalAlignment = VerticalAlignment.Center,
            TextTrimming = TextTrimming.CharacterEllipsis
        };
        Grid.SetColumn(addrText, 0);
        bottomRow.Children.Add(addrText);

        var metrics = new StackPanel { Orientation = Orientation.Horizontal, Spacing = 6, VerticalAlignment = VerticalAlignment.Center };
        if (node.LastSpeedMBps > 0)
        {
            metrics.Children.Add(MakePill(
                Formatters.FormatSpeedMBps(node.LastSpeedMBps),
                Color.FromArgb(255, 16, 185, 129),
                Color.FromArgb(26, 16, 185, 129)));
        }
        if (node.LastRealDelayMs != 0)
        {
            metrics.Children.Add(MakeLatencyPill(string.Empty, node.LastRealDelayMs));
        }
        else if (node.LastLatencyMs != 0)
        {
            metrics.Children.Add(MakeLatencyPill("TCP", node.LastLatencyMs));
        }
        else
        {
            metrics.Children.Add(MakePill("未測速", Color.FromArgb(255, 148, 163, 184), Color.FromArgb(24, 148, 163, 184)));
        }
        Grid.SetColumn(metrics, 1);
        bottomRow.Children.Add(metrics);
        root.Children.Add(bottomRow);

        var card = new Border
        {
            Style = (Style)Application.Current.Resources["VpGlassCardStyle"],
            Padding = new Thickness(14, 11, 14, 11),
            BorderThickness = new Thickness(active ? 1.6 : 1),
            BorderBrush = active
                ? new SolidColorBrush(accent)
                : (Brush)Application.Current.Resources["VpCardBorder"],
            Child = root
        };
        card.Tapped += async (_, _) =>
        {
            if (_vm is not null)
            {
                await _vm.SelectGroupOutboundAsync(VPangNConstants.TagProxySelect, node.Tag);
            }
        };
        return card;
    }

    private static Border MakeLatencyPill(string prefix, int ms)
    {
        string text = ms > 0
            ? (string.IsNullOrEmpty(prefix) ? $"{ms} ms" : $"{prefix} {ms}ms")
            : (string.IsNullOrEmpty(prefix) ? "逾時" : $"{prefix} 逾時");
        Color col = ms > 0 && ms < 200 ? Color.FromArgb(255, 16, 185, 129)
            : ms >= 200 ? Color.FromArgb(255, 245, 158, 11)
            : Color.FromArgb(255, 239, 68, 68);
        return MakePill(text, col, Color.FromArgb(28, col.R, col.G, col.B));
    }

    private static Border MakePill(string text, Color fg, Color bg) => new()
    {
        CornerRadius = new CornerRadius(999),
        Padding = new Thickness(8, 2, 8, 2),
        Background = new SolidColorBrush(bg),
        Child = new TextBlock
        {
            Text = text,
            FontSize = 11,
            Foreground = new SolidColorBrush(fg),
            FontWeight = Microsoft.UI.Text.FontWeights.SemiBold
        }
    };

    private async Task ShowShareDialogAsync(NodeConfig node)
    {
        if (_vm is null) return;
        var res = await _vm.ExportNodeUriAsync(node.Id);
        if (res is null) return;

        var panel = new StackPanel { Spacing = 12, HorizontalAlignment = HorizontalAlignment.Center };
        if (!string.IsNullOrEmpty(res.QrPngBase64))
        {
            try
            {
                var pngBytes = Convert.FromBase64String(res.QrPngBase64);
                var bmp = new BitmapImage();
                using var stream = new InMemoryRandomAccessStream();
                await stream.WriteAsync(pngBytes.AsBuffer());
                stream.Seek(0);
                await bmp.SetSourceAsync(stream);
                panel.Children.Add(new Border
                {
                    CornerRadius = new CornerRadius(12),
                    Background = new SolidColorBrush(Color.FromArgb(255, 255, 255, 255)),
                    Padding = new Thickness(10),
                    HorizontalAlignment = HorizontalAlignment.Center,
                    Child = new Image { Source = bmp, Width = 220, Height = 220 }
                });
            }
            catch { }
        }

        var uriBox = new TextBox
        {
            Text = res.Uri,
            IsReadOnly = true,
            TextWrapping = TextWrapping.Wrap,
            Width = 420
        };
        panel.Children.Add(uriBox);

        var dlg = new ContentDialog
        {
            Title = $"分享節點：{node.Tag}",
            Content = panel,
            PrimaryButtonText = "複製分享連結",
            CloseButtonText = "關閉",
            XamlRoot = XamlRoot
        };
        if (await dlg.ShowAsync() == ContentDialogResult.Primary)
        {
            var pkg = new DataPackage();
            pkg.SetText(res.Uri);
            Clipboard.SetContent(pkg);
            _vm.StatusBannerMessage = $"已複製「{node.Tag}」分享連結至剪貼簿";
        }
    }

    private string? CurrentSubscriptionScope() =>
        _selectedSubFilter is FilterAll or FilterManual ? null : _selectedSubFilter;

    private void OnSearchTextChanged(object sender, TextChangedEventArgs e) => RefreshNodes();

    private async void OnImportClipboardClick(object sender, RoutedEventArgs e)
    {
        if (_vm is null) return;
        try
        {
            var data = Clipboard.GetContent();
            if (data.Contains(StandardDataFormats.Text))
            {
                var text = (await data.GetTextAsync()).Trim();
                if (!string.IsNullOrWhiteSpace(text))
                {
                    if ((text.StartsWith("https://", StringComparison.OrdinalIgnoreCase) || text.StartsWith("http://", StringComparison.OrdinalIgnoreCase))
                        && !text.Contains('\n'))
                    {
                        await _vm.ImportSubscriptionAsync(text, string.Empty);
                        return;
                    }
                    await _vm.ImportNodesFromTextAsync(text);
                    return;
                }
            }
        }
        catch { }

        var input = new TextBox
        {
            AcceptsReturn = true,
            Height = 150,
            PlaceholderText = "貼上分享連結（vless/vmess/trojan/ss/hy2/tuic/wireguard）、Base64、Clash YAML 或 sing-box JSON"
        };
        var dlg = new ContentDialog
        {
            Title = "匯入節點或設定內容",
            Content = input,
            PrimaryButtonText = "匯入",
            CloseButtonText = "取消",
            XamlRoot = XamlRoot
        };
        if (await dlg.ShowAsync() == ContentDialogResult.Primary && !string.IsNullOrWhiteSpace(input.Text))
        {
            await _vm.ImportNodesFromTextAsync(input.Text);
        }
    }

    private async void OnImportSubscriptionClick(object sender, RoutedEventArgs e)
    {
        if (_vm is null) return;
        var nameBox = new TextBox { Header = "訂閱名稱（留空則自動讀取伺服器標題）", PlaceholderText = "例如：我的極速訂閱" };
        var urlBox = new TextBox { Header = "訂閱連結 URL（自動支援 Base64 / Clash YAML / sing-box）", PlaceholderText = "https://..." };
        var panel = new StackPanel { Spacing = 12 };
        panel.Children.Add(nameBox);
        panel.Children.Add(urlBox);

        var dlg = new ContentDialog
        {
            Title = "匯入遠端訂閱連結",
            Content = panel,
            PrimaryButtonText = "同步並自動選最快",
            CloseButtonText = "取消",
            XamlRoot = XamlRoot
        };
        if (await dlg.ShowAsync() == ContentDialogResult.Primary && !string.IsNullOrWhiteSpace(urlBox.Text))
        {
            var res = await _vm.ImportSubscriptionAsync(urlBox.Text.Trim(), nameBox.Text.Trim());
            if (res?.Subscription is not null)
            {
                _selectedSubFilter = res.Subscription.Id;
                RefreshNodes();
            }
        }
    }

    private async void OnSelectActiveSubAutoClick(object sender, RoutedEventArgs e)
    {
        var sub = GetActiveSubscription();
        if (_vm is not null && sub is not null) await _vm.SelectSubscriptionAutoAsync(sub);
    }

    private async void OnUpdateActiveSubClick(object sender, RoutedEventArgs e)
    {
        var sub = GetActiveSubscription();
        if (_vm is not null && sub is not null) await _vm.UpdateSubscriptionAsync(sub.Id);
    }

    private async void OnDeleteActiveSubClick(object sender, RoutedEventArgs e)
    {
        var sub = GetActiveSubscription();
        if (_vm is not null && sub is not null)
        {
            await _vm.DeleteSubscriptionAsync(sub.Id);
            _selectedSubFilter = FilterAll;
            RefreshNodes();
        }
    }

    private async void OnTcpingClick(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.TestNodesAsync("tcping", subscriptionId: CurrentSubscriptionScope());
    }

    private async void OnRealDelayClick(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.TestNodesAsync("real", subscriptionId: CurrentSubscriptionScope());
    }

    private async void OnTestBothClick(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.TestNodesAsync("both", subscriptionId: CurrentSubscriptionScope());
    }

    private async void OnSpeedTestClick(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.SpeedTestNodesAsync(subscriptionId: CurrentSubscriptionScope());
    }

    private async void OnSortRealDelayClick(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.SortNodesAsync("real_delay", CurrentSubscriptionScope());
    }

    private async void OnSortSpeedClick(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.SortNodesAsync("speed", CurrentSubscriptionScope());
    }

    private async void OnSortTcpingClick(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.SortNodesAsync("tcping", CurrentSubscriptionScope());
    }

    private async void OnDeduplicateClick(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.DeduplicateNodesAsync();
    }

    private async void OnPruneDeadClick(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.PruneDeadNodesAsync(CurrentSubscriptionScope());
    }

    private async void OnUpdateAllSubsClick(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.UpdateAllSubscriptionsAsync();
    }

    private void OnAddNodeClick(object sender, RoutedEventArgs e)
    {
        _vm?.AddNewNodeDraft();
        App.MainWin?.NavigateToPage("editor");
    }

    private async void OnRegisterWarpClick(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.RegisterWarpAsync();
    }

    private async void OnScanWarpClick(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.ScanWarpEndpointsAsync();
    }

    private async void OnSelectWarpClick(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.SelectGroupOutboundAsync(VPangNConstants.TagProxySelect, VPangNConstants.TagWarpBuiltin);
    }
}
