using System.ComponentModel;
using System.Text;
using Microsoft.UI.Dispatching;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Media;
using VPangN.CoreClient.Services;
using VPangN.CoreClient.ViewModels;
using Windows.ApplicationModel.DataTransfer;
using Windows.UI;

namespace VPangN.App.Views;

/// <summary>
/// Zero-freeze Diagnostics & Logs viewer:
/// Uses a 400ms DispatcherQueueTimer debounce + single lightweight selectable TextBox
/// so even 500+ log lines/sec never rebuilds hundreds of XAML controls or freezes the UI thread.
/// </summary>
public sealed partial class LogsPage : Page
{
    private MainViewModel? _vm;
    private bool _showingConnections;
    private bool _pendingRefresh;
    private bool _isLoaded;
    private DispatcherQueueTimer? _throttleTimer;

    public LogsPage()
    {
        InitializeComponent();
        Loaded += OnLoaded;
        Unloaded += OnUnloaded;
    }

    private async void OnLoaded(object sender, RoutedEventArgs e)
    {
        _isLoaded = true;
        _vm = App.ViewModel;
        _vm.PropertyChanged += OnVmChanged;
        _vm.LogsUpdated += OnLogsUpdated;

        _throttleTimer = DispatcherQueue.CreateTimer();
        _throttleTimer.Interval = TimeSpan.FromMilliseconds(400);
        _throttleTimer.IsRepeating = true;
        _throttleTimer.Tick += (_, _) =>
        {
            if (!_pendingRefresh || !_isLoaded) return;
            _pendingRefresh = false;
            RefreshLists();
        };
        _throttleTimer.Start();

        RefreshLists();
        try
        {
            await _vm.RefreshLogsAsync();
            if (_showingConnections)
            {
                await _vm.RefreshConnectionsAsync();
            }
            if (_isLoaded) RefreshLists();
        }
        catch { }
    }

    private void OnUnloaded(object sender, RoutedEventArgs e)
    {
        _isLoaded = false;
        if (_throttleTimer is not null)
        {
            _throttleTimer.Stop();
            _throttleTimer = null;
        }
        if (_vm is null) return;
        _vm.PropertyChanged -= OnVmChanged;
        _vm.LogsUpdated -= OnLogsUpdated;
    }

    private void OnLogsUpdated()
    {
        _pendingRefresh = true;
    }

    private void OnVmChanged(object? sender, PropertyChangedEventArgs e)
    {
        if (!_isLoaded || _vm is null) return;
        if (e.PropertyName == nameof(MainViewModel.ExitIpSummary))
        {
            DiagExitIpText.Text = _vm.ExitIpSummary;
        }
    }

    private void RefreshLists()
    {
        if (!_isLoaded || _vm is null) return;
        DiagExitIpText.Text = _vm.ExitIpSummary;

        var activeBg = new SolidColorBrush(Color.FromArgb(52, 14, 165, 233));
        var clearBg = new SolidColorBrush(Color.FromArgb(0, 0, 0, 0));
        BtnTabLogs.Background = !_showingConnections ? activeBg : clearBg;
        BtnTabConns.Background = _showingConnections ? activeBg : clearBg;
        BtnTabLogs.Content = $"即時核心日誌 ({_vm.Logs.Count})";
        BtnTabConns.Content = $"活動連線列表 ({_vm.ActiveConnectionsList.Count})";

        LogsTextBox.Visibility = _showingConnections ? Visibility.Collapsed : Visibility.Visible;
        ConnsScroll.Visibility = _showingConnections ? Visibility.Visible : Visibility.Collapsed;

        var q = FilterBox.Text?.Trim() ?? string.Empty;

        if (!_showingConnections)
        {
            // Snapshot to avoid collection-modified exceptions while WS streams logs
            var snapshot = _vm.Logs.ToArray();
            var sb = new StringBuilder(capacity: Math.Min(snapshot.Length, 200) * 96);
            int count = 0;
            int start = Math.Max(0, snapshot.Length - 220);
            for (int i = start; i < snapshot.Length; i++)
            {
                var entry = snapshot[i];
                if (!string.IsNullOrEmpty(q)
                    && !entry.Message.Contains(q, StringComparison.OrdinalIgnoreCase)
                    && !entry.Level.Contains(q, StringComparison.OrdinalIgnoreCase)
                    && !entry.Source.Contains(q, StringComparison.OrdinalIgnoreCase))
                {
                    continue;
                }
                sb.Append('[').Append(entry.Timestamp).Append("] [")
                  .Append(entry.Level.ToUpperInvariant()).Append('·').Append(entry.Source)
                  .Append("] ").AppendLine(entry.Message);
                count++;
            }

            var rendered = count == 0 ? string.Empty : sb.ToString();
            if (!string.Equals(LogsTextBox.Text, rendered, StringComparison.Ordinal))
            {
                LogsTextBox.Text = rendered;
            }
        }
        else
        {
            ConnsPanel.Children.Clear();
            var filtered = _vm.ActiveConnectionsList.ToArray().Where(c =>
                string.IsNullOrEmpty(q) ||
                c.Destination.Contains(q, StringComparison.OrdinalIgnoreCase) ||
                c.Outbound.Contains(q, StringComparison.OrdinalIgnoreCase) ||
                (c.Rule?.Contains(q, StringComparison.OrdinalIgnoreCase) ?? false)).Take(100);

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

    private void OnTabLogsClick(object sender, RoutedEventArgs e)
    {
        _showingConnections = false;
        RefreshLists();
    }

    private async void OnTabConnsClick(object sender, RoutedEventArgs e)
    {
        _showingConnections = true;
        if (_vm is not null) await _vm.RefreshConnectionsAsync();
        RefreshLists();
    }

    private void OnFilterChanged(object sender, TextChangedEventArgs e) => _pendingRefresh = true;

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
        RefreshLists();
    }

    private void OnCopyLogsClick(object sender, RoutedEventArgs e)
    {
        if (_vm is null || _vm.Logs.Count == 0) return;
        var text = string.Join(Environment.NewLine, _vm.Logs.ToArray().Select(l => $"[{l.Timestamp}] [{l.Level.ToUpperInvariant()}/{l.Source}] {l.Message}"));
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
