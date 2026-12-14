using System.ComponentModel;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Media;
using VPangN.CoreClient.Models;
using VPangN.CoreClient.ViewModels;
using Windows.ApplicationModel.DataTransfer;
using Windows.UI;

namespace VPangN.App.Views;

public sealed partial class NodesPage : Page
{
    private MainViewModel? _vm;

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
        RefreshNodes();
    }

    private void OnUnloaded(object sender, RoutedEventArgs e)
    {
        if (_vm is null) return;
        _vm.PropertyChanged -= OnVmChanged;
        _vm.GroupsStateChanged -= RefreshNodes;
    }

    private void OnVmChanged(object? sender, PropertyChangedEventArgs e) => RefreshNodes();

    private void RefreshNodes()
    {
        if (_vm is null) return;
        WarpAccountText.Text = _vm.WarpAccountStatus;
        WarpEndpointText.Text = $"端點：{_vm.WarpEndpointDisplay}";
        WarpLatencyText.Text = $"延遲：{_vm.WarpLatencyDisplay}";

        var q = SearchBox.Text?.Trim() ?? string.Empty;
        var filtered = _vm.Nodes.Where(n =>
            string.IsNullOrEmpty(q) ||
            n.Tag.Contains(q, StringComparison.OrdinalIgnoreCase) ||
            n.Type.Contains(q, StringComparison.OrdinalIgnoreCase) ||
            n.Server.Contains(q, StringComparison.OrdinalIgnoreCase) ||
            (n.Region.CountryCode?.Contains(q, StringComparison.OrdinalIgnoreCase) ?? false)).ToList();

        NodeCountLabel.Text = $"{filtered.Count} / {_vm.Nodes.Count} 個自訂節點";
        EmptyStateCard.Visibility = _vm.Nodes.Count == 0 ? Visibility.Visible : Visibility.Collapsed;

        NodesListPanel.Children.Clear();
        for (int i = 0; i < filtered.Count; i++)
        {
            var node = filtered[i];
            int origIdx = _vm.Nodes.IndexOf(node);
            bool isSelected = string.Equals(_vm.SelectedOutbound, node.Tag, StringComparison.OrdinalIgnoreCase);
            NodesListPanel.Children.Add(BuildNodeCard(node, origIdx, isSelected));
        }
    }

    private Border BuildNodeCard(NodeConfig node, int origIdx, bool isSelected)
    {
        var grid = new Grid { ColumnSpacing = 14 };
        grid.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
        grid.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
        grid.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });

        var flagText = new TextBlock
        {
            Text = string.IsNullOrEmpty(node.Region.FlagEmoji) ? "🌐" : node.Region.FlagEmoji,
            FontSize = 24,
            VerticalAlignment = VerticalAlignment.Center
        };
        Grid.SetColumn(flagText, 0);
        grid.Children.Add(flagText);

        var info = new StackPanel { Spacing = 4, VerticalAlignment = VerticalAlignment.Center };
        var titleRow = new StackPanel { Orientation = Orientation.Horizontal, Spacing = 8 };
        titleRow.Children.Add(new TextBlock { Text = node.Tag, FontSize = 15, FontWeight = Microsoft.UI.Text.FontWeights.SemiBold });

        var protoBadge = new Border
        {
            CornerRadius = new CornerRadius(6),
            Padding = new Thickness(7, 2, 7, 2),
            Background = new SolidColorBrush(Color.FromArgb(38, 14, 165, 233)),
            Child = new TextBlock
            {
                Text = node.Type.ToUpperInvariant() + (node.Tls.Reality.Enabled ? " · REALITY" : ""),
                FontSize = 11,
                Foreground = new SolidColorBrush(Color.FromArgb(255, 14, 165, 233)),
                FontWeight = Microsoft.UI.Text.FontWeights.SemiBold
            }
        };
        titleRow.Children.Add(protoBadge);
        info.Children.Add(titleRow);

        info.Children.Add(new TextBlock
        {
            Text = $"{node.Server}:{node.Port} · 傳輸 {node.Transport.Type.ToUpperInvariant()}" +
                   (string.IsNullOrEmpty(node.Tls.UtlsFingerprint) ? "" : $" · uTLS {node.Tls.UtlsFingerprint}"),
            FontSize = 12,
            Foreground = (Brush)Application.Current.Resources["VpMutedText"]
        });
        Grid.SetColumn(info, 1);
        grid.Children.Add(info);

        var actions = new StackPanel { Orientation = Orientation.Horizontal, Spacing = 8, VerticalAlignment = VerticalAlignment.Center };

        // Latency badge
        string latencyLabel = node.LastLatencyMs > 0 ? $"{node.LastLatencyMs} ms"
            : node.LastLatencyMs < 0 ? "逾時" : "-- ms";
        Color latColor = node.LastLatencyMs > 0 && node.LastLatencyMs < 150
            ? Color.FromArgb(255, 16, 185, 129)
            : node.LastLatencyMs >= 150 ? Color.FromArgb(255, 245, 158, 11)
            : Color.FromArgb(255, 148, 163, 184);

        actions.Children.Add(new Border
        {
            CornerRadius = new CornerRadius(999),
            Padding = new Thickness(10, 4, 10, 4),
            Background = (Brush)Application.Current.Resources["VpSubtleSurface"],
            Child = new TextBlock { Text = latencyLabel, FontSize = 12, Foreground = new SolidColorBrush(latColor), FontWeight = Microsoft.UI.Text.FontWeights.SemiBold }
        });

        var selectBtn = new Button
        {
            Content = isSelected ? "已選用" : "熱切換",
            CornerRadius = new CornerRadius(8)
        };
        if (isSelected)
        {
            selectBtn.Background = new SolidColorBrush(Color.FromArgb(52, 16, 185, 129));
            selectBtn.BorderBrush = new SolidColorBrush(Color.FromArgb(255, 16, 185, 129));
        }
        selectBtn.Click += async (_, _) =>
        {
            if (_vm is not null) await _vm.SelectGroupOutboundAsync(VPangNConstants.TagProxySelect, node.Tag);
        };
        actions.Children.Add(selectBtn);

        var editBtn = new Button { Content = "編輯", CornerRadius = new CornerRadius(8) };
        editBtn.Click += (_, _) =>
        {
            if (_vm is null) return;
            _vm.EditingNodeIndex = origIdx;
            _vm.EditingNode = node;
            App.MainWin?.NavigateToPage("editor");
        };
        actions.Children.Add(editBtn);

        var delBtn = new Button { Content = "刪除", CornerRadius = new CornerRadius(8) };
        delBtn.Click += async (_, _) =>
        {
            if (_vm is not null) await _vm.DeleteNodeAtAsync(origIdx);
        };
        actions.Children.Add(delBtn);

        Grid.SetColumn(actions, 2);
        grid.Children.Add(actions);

        return new Border
        {
            Style = (Style)Application.Current.Resources["VpGlassCardStyle"],
            Padding = new Thickness(16, 12, 16, 12),
            BorderBrush = isSelected
                ? new SolidColorBrush(Color.FromArgb(200, 14, 165, 233))
                : (Brush)Application.Current.Resources["VpCardBorder"],
            Child = grid
        };
    }

    private void OnSearchTextChanged(object sender, TextChangedEventArgs e) => RefreshNodes();

    private async void OnImportClipboardClick(object sender, RoutedEventArgs e)
    {
        if (_vm is null) return;
        try
        {
            var data = Clipboard.GetContent();
            if (data.Contains(StandardDataFormats.Text))
            {
                var text = await data.GetTextAsync();
                if (!string.IsNullOrWhiteSpace(text))
                {
                    await _vm.ImportNodesFromTextAsync(text);
                    return;
                }
            }
        }
        catch { /* fallback to manual paste dialog below */ }

        var input = new TextBox
        {
            AcceptsReturn = true,
            Height = 140,
            PlaceholderText = "貼上 vless:// / vmess:// / trojan:// / ss:// / hy2:// / tuic:// / wireguard:// 或 Base64 訂閱內容"
        };
        var dlg = new ContentDialog
        {
            Title = "匯入節點連結",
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
        var nameBox = new TextBox { Header = "訂閱名稱", PlaceholderText = "例如：我的高速訂閱" };
        var urlBox = new TextBox { Header = "訂閱連結 URL", PlaceholderText = "https://..." };
        var panel = new StackPanel { Spacing = 12 };
        panel.Children.Add(nameBox);
        panel.Children.Add(urlBox);

        var dlg = new ContentDialog
        {
            Title = "匯入遠端訂閱",
            Content = panel,
            PrimaryButtonText = "拉取並匯入",
            CloseButtonText = "取消",
            XamlRoot = XamlRoot
        };
        if (await dlg.ShowAsync() == ContentDialogResult.Primary && !string.IsNullOrWhiteSpace(urlBox.Text))
        {
            await _vm.ImportSubscriptionAsync(urlBox.Text.Trim(), string.IsNullOrWhiteSpace(nameBox.Text) ? "自訂訂閱" : nameBox.Text.Trim());
        }
    }

    private async void OnBatchPingClick(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.PingAllNodesAsync();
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
