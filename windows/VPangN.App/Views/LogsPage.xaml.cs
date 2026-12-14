using System.ComponentModel;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Media;
using VPangN.CoreClient.Services;
using VPangN.CoreClient.ViewModels;
using Windows.ApplicationModel.DataTransfer;
using Windows.UI;

namespace VPangN.App.Views;

public sealed partial class LogsPage : Page
{
    private MainViewModel? _vm;
    private bool _showingConnections;

    public LogsPage()
    {
        InitializeComponent();
        Loaded += OnLoaded;
        Unloaded += OnUnloaded;
    }

    private async void OnLoaded(object sender, RoutedEventArgs e)
    {
        _vm = App.ViewModel;
        _vm.PropertyChanged += OnVmChanged;
        _vm.LogsUpdated += RefreshLists;
        await _vm.RefreshLogsAsync();
        await _vm.RefreshConnectionsAsync();
        RefreshLists();
    }

    private void OnUnloaded(object sender, RoutedEventArgs e)
    {
        if (_vm is null) return;
        _vm.PropertyChanged -= OnVmChanged;
        _vm.LogsUpdated -= RefreshLists;
    }

    private void OnVmChanged(object? sender, PropertyChangedEventArgs e)
    {
        if (_vm is null) return;
        DiagExitIpText.Text = _vm.ExitIpSummary;
    }

    private void RefreshLists()
    {
        if (_vm is null) return;
        DiagExitIpText.Text = _vm.ExitIpSummary;

        var activeBg = new SolidColorBrush(Color.FromArgb(52, 14, 165, 233));
        var clearBg = new SolidColorBrush(Color.FromArgb(0, 0, 0, 0));
        BtnTabLogs.Background = !_showingConnections ? activeBg : clearBg;
        BtnTabConns.Background = _showingConnections ? activeBg : clearBg;
        BtnTabLogs.Content = $"即時核心日誌 ({_vm.Logs.Count})";
        BtnTabConns.Content = $"活動連線列表 ({_vm.ActiveConnectionsList.Count})";

        LogsScroll.Visibility = _showingConnections ? Visibility.Collapsed : Visibility.Visible;
        ConnsScroll.Visibility = _showingConnections ? Visibility.Visible : Visibility.Collapsed;

        var q = FilterBox.Text?.Trim() ?? string.Empty;

        if (!_showingConnections)
        {
            LogsPanel.Children.Clear();
            var filtered = _vm.Logs.Where(l =>
                string.IsNullOrEmpty(q) ||
                l.Message.Contains(q, StringComparison.OrdinalIgnoreCase) ||
                l.Level.Contains(q, StringComparison.OrdinalIgnoreCase) ||
                l.Source.Contains(q, StringComparison.OrdinalIgnoreCase)).TakeLast(200);

            foreach (var entry in filtered)
            {
                Color lvlColor = entry.Level switch
                {
                    "error" => Color.FromArgb(255, 239, 68, 68),
                    "warn" => Color.FromArgb(255, 245, 158, 11),
                    "debug" => Color.FromArgb(255, 148, 163, 184),
                    _ => Color.FromArgb(255, 14, 165, 233)
                };

                var row = new Grid { ColumnSpacing = 10, Padding = new Thickness(4, 2, 4, 2) };
                row.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
                row.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
                row.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });

                var ts = new TextBlock
                {
                    Text = entry.Timestamp,
                    FontFamily = new FontFamily("Cascadia Code, Consolas"),
                    FontSize = 11,
                    Foreground = (Brush)Application.Current.Resources["VpMutedText"]
                };
                Grid.SetColumn(ts, 0);
                row.Children.Add(ts);

                var badge = new Border
                {
                    CornerRadius = new CornerRadius(4),
                    Padding = new Thickness(6, 1, 6, 1),
                    Background = new SolidColorBrush(Color.FromArgb(35, lvlColor.R, lvlColor.G, lvlColor.B)),
                    Child = new TextBlock
                    {
                        Text = $"{entry.Level.ToUpperInvariant()}·{entry.Source}",
                        FontSize = 10,
                        FontWeight = Microsoft.UI.Text.FontWeights.SemiBold,
                        Foreground = new SolidColorBrush(lvlColor)
                    }
                };
                Grid.SetColumn(badge, 1);
                row.Children.Add(badge);

                var msg = new TextBlock
                {
                    Text = entry.Message,
                    FontFamily = new FontFamily("Cascadia Code, Consolas"),
                    FontSize = 12,
                    TextWrapping = TextWrapping.Wrap,
                    IsTextSelectionEnabled = true
                };
                Grid.SetColumn(msg, 2);
                row.Children.Add(msg);

                LogsPanel.Children.Add(row);
            }

            if (LogsPanel.Children.Count == 0)
            {
                LogsPanel.Children.Add(new TextBlock
                {
                    Text = "尚無符合條件的核心日誌",
                    Style = (Style)Application.Current.Resources["VpCaptionMutedStyle"]
                });
            }
        }
        else
        {
            ConnsPanel.Children.Clear();
            var filtered = _vm.ActiveConnectionsList.Where(c =>
                string.IsNullOrEmpty(q) ||
                c.Destination.Contains(q, StringComparison.OrdinalIgnoreCase) ||
                c.Outbound.Contains(q, StringComparison.OrdinalIgnoreCase) ||
                (c.Rule?.Contains(q, StringComparison.OrdinalIgnoreCase) ?? false));

            foreach (var conn in filtered)
            {
                var card = new Border
                {
                    Background = (Brush)Application.Current.Resources["VpSubtleSurface"],
                    CornerRadius = new CornerRadius(10),
                    Padding = new Thickness(12, 8, 12, 8)
                };
                var g = new Grid { ColumnSpacing = 12 };
                g.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
                g.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });

                var left = new StackPanel { Spacing = 2 };
                left.Children.Add(new TextBlock { Text = conn.Destination, FontWeight = Microsoft.UI.Text.FontWeights.SemiBold, FontSize = 13 });
                left.Children.Add(new TextBlock
                {
                    Text = $"{conn.Network.ToUpperInvariant()} {conn.Protocol} · 出口 {conn.Outbound} · {conn.StartedAt}",
                    Style = (Style)Application.Current.Resources["VpCaptionMutedStyle"]
                });
                Grid.SetColumn(left, 0);
                g.Children.Add(left);

                var right = new TextBlock
                {
                    Text = $"↑ {Formatters.FormatBytes(conn.UploadBytes)}   ↓ {Formatters.FormatBytes(conn.DownloadBytes)}",
                    FontFamily = new FontFamily("Cascadia Code, Consolas"),
                    FontSize = 12,
                    VerticalAlignment = VerticalAlignment.Center,
                    Foreground = new SolidColorBrush(Color.FromArgb(255, 16, 185, 129))
                };
                Grid.SetColumn(right, 1);
                g.Children.Add(right);

                card.Child = g;
                ConnsPanel.Children.Add(card);
            }

            if (ConnsPanel.Children.Count == 0)
            {
                ConnsPanel.Children.Add(new TextBlock
                {
                    Text = "目前無活躍代理連線（連線後瀏覽網頁即可即時檢視分流與流量）",
                    Style = (Style)Application.Current.Resources["VpCaptionMutedStyle"]
                });
            }
        }
    }

    private void OnTabLogsClick(object sender, RoutedEventArgs e) { _showingConnections = false; RefreshLists(); }
    private async void OnTabConnsClick(object sender, RoutedEventArgs e)
    {
        _showingConnections = true;
        if (_vm is not null) await _vm.RefreshConnectionsAsync();
        RefreshLists();
    }

    private void OnFilterChanged(object sender, TextChangedEventArgs e) => RefreshLists();

    private async void OnRefreshClick(object sender, RoutedEventArgs e)
    {
        if (_vm is null) return;
        await _vm.RefreshLogsAsync();
        await _vm.RefreshConnectionsAsync();
        RefreshLists();
    }

    private async void OnClearLogsClick(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.ClearLogsAsync();
    }

    private void OnCopyLogsClick(object sender, RoutedEventArgs e)
    {
        if (_vm is null || _vm.Logs.Count == 0) return;
        var text = string.Join(Environment.NewLine, _vm.Logs.Select(l => $"[{l.Timestamp}] [{l.Level.ToUpperInvariant()}/{l.Source}] {l.Message}"));
        var pkg = new DataPackage();
        pkg.SetText(text);
        Clipboard.SetContent(pkg);
        _vm.StatusBannerMessage = "已複製全部核心日誌至剪貼簿";
    }

    private async void OnCheckIpClick(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.CheckExitIPAsync();
    }
}
