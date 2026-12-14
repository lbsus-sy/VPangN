using System.ComponentModel;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Media;
using VPangN.CoreClient.Models;
using VPangN.CoreClient.ViewModels;
using Windows.UI;

namespace VPangN.App.Views;

public sealed partial class ShieldsPage : Page
{
    private MainViewModel? _vm;
    private bool _suppress;

    public ShieldsPage()
    {
        InitializeComponent();
        Loaded += OnLoaded;
        Unloaded += OnUnloaded;
    }

    private void OnLoaded(object sender, RoutedEventArgs e)
    {
        _vm = App.ViewModel;
        _vm.PropertyChanged += OnVmChanged;
        Refresh();
    }

    private void OnUnloaded(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) _vm.PropertyChanged -= OnVmChanged;
    }

    private void OnVmChanged(object? sender, PropertyChangedEventArgs e)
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
        Refresh();
    }

    private void Refresh()
    {
        if (_vm is null) return;

        var defaultBorder = (Brush)Application.Current.Resources["VpCardBorder"];
        BorderOff.BorderBrush = _vm.ShieldsLevel == VPangNConstants.ShieldsOff ? new SolidColorBrush(Color.FromArgb(255, 148, 163, 184)) : defaultBorder;
        BorderStandard.BorderBrush = _vm.ShieldsLevel == VPangNConstants.ShieldsStandard ? new SolidColorBrush(Color.FromArgb(255, 16, 185, 129)) : defaultBorder;
        BorderAggressive.BorderBrush = _vm.ShieldsLevel == VPangNConstants.ShieldsAggressive ? new SolidColorBrush(Color.FromArgb(255, 139, 92, 246)) : defaultBorder;

        _suppress = true;
        QuicBlockSwitch.IsOn = _vm.BlockQuicForAds;
        _suppress = false;

        StatsBadgeText.Text = $"{_vm.TodayBlockedCount:N0} 次 · 省下 {_vm.TodaySavedTrafficDisplay}";
        BtnUpdateShields.IsEnabled = !_vm.IsUpdatingShields;
        BtnUpdateShields.Content = _vm.IsUpdatingShields ? "更新中…" : "🔄 立即更新規則庫";
        ShieldsUpdateBar.Visibility = _vm.IsUpdatingShields ? Visibility.Visible : Visibility.Collapsed;

        int totalRules = _vm.ShieldLists.Sum(l => l.RuleCount);
        TotalRulesHintText.Text = totalRules > 0
            ? $"目前已編譯 {totalRules:N0} 條二進位 .srs 去廣告規則"
            : "已內建 300+ 核心去廣告種子規則，背景自動同步完整規則庫";

        RuleListsPanel.Children.Clear();
        foreach (var list in _vm.ShieldLists)
        {
            var row = new Grid { ColumnSpacing = 8 };
            row.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
            row.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });

            var countLabel = list.RuleCount > 0 ? $"{list.RuleCount:N0} 條規則" : "內建種子規則";
            var left = new StackPanel
            {
                Children =
                {
                    new TextBlock { Text = list.Name, FontSize = 13, FontWeight = Microsoft.UI.Text.FontWeights.SemiBold, TextTrimming = TextTrimming.CharacterEllipsis },
                    new TextBlock { Text = $"{countLabel} · 等級 {list.Tier}", FontSize = 11, Foreground = (Brush)Application.Current.Resources["VpMutedText"], TextTrimming = TextTrimming.CharacterEllipsis }
                }
            };
            Grid.SetColumn(left, 0);
            row.Children.Add(left);

            var badge = new Border
            {
                HorizontalAlignment = HorizontalAlignment.Right,
                VerticalAlignment = VerticalAlignment.Center,
                CornerRadius = new CornerRadius(999),
                Padding = new Thickness(8, 2, 8, 2),
                Background = list.RuleCount >= 1000
                    ? new SolidColorBrush(Color.FromArgb(34, 16, 185, 129))
                    : (Brush)Application.Current.Resources["VpSubtleSurface"],
                Child = new TextBlock
                {
                    Text = list.RuleCount >= 1000 ? "完整規則庫" : list.Format.ToUpperInvariant(),
                    FontSize = 11,
                    Foreground = list.RuleCount >= 1000
                        ? new SolidColorBrush(Color.FromArgb(255, 16, 185, 129))
                        : (Brush)Application.Current.Resources["VpMutedText"]
                }
            };
            Grid.SetColumn(badge, 1);
            row.Children.Add(badge);

            RuleListsPanel.Children.Add(new Border
            {
                Background = (Brush)Application.Current.Resources["VpSubtleSurface"],
                CornerRadius = new CornerRadius(10),
                Padding = new Thickness(12, 8, 12, 8),
                Child = row
            });
        }

        RecentFeedPanel.Children.Clear();
        if (_vm.RecentBlockedEvents.Count == 0)
        {
            RecentFeedPanel.Children.Add(new TextBlock
            {
                Text = "目前尚無廣告攔截紀錄，連線後將即時串流顯示。",
                FontSize = 12,
                Foreground = (Brush)Application.Current.Resources["VpMutedText"]
            });
        }
        else
        {
            foreach (var ev in _vm.RecentBlockedEvents.Take(10))
            {
                RecentFeedPanel.Children.Add(new Border
                {
                    Background = (Brush)Application.Current.Resources["VpSubtleSurface"],
                    CornerRadius = new CornerRadius(8),
                    Padding = new Thickness(10, 6, 10, 6),
                    Child = new TextBlock
                    {
                        Text = $"🛡 {ev.Domain}  [{ev.Network.ToUpperInvariant()}]",
                        FontSize = 12,
                        FontFamily = new FontFamily("Cascadia Code, Consolas")
                    }
                });
            }
        }
    }

    private async void OnTierOff(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.SetShieldsLevelAsync(VPangNConstants.ShieldsOff);
    }

    private async void OnTierStandard(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.SetShieldsLevelAsync(VPangNConstants.ShieldsStandard);
    }

    private async void OnTierAggressive(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.SetShieldsLevelAsync(VPangNConstants.ShieldsAggressive);
    }

    private async void OnQuicToggled(object sender, RoutedEventArgs e)
    {
        if (_suppress || _vm is null) return;
        await _vm.SetShieldsLevelAsync(_vm.ShieldsLevel, QuicBlockSwitch.IsOn);
    }

    private async void OnUpdateShieldsClick(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.UpdateShieldsListsAsync();
    }
}
