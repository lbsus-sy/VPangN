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

    private void OnVmChanged(object? sender, PropertyChangedEventArgs e) => Refresh();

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

        RuleListsPanel.Children.Clear();
        foreach (var list in _vm.ShieldLists)
        {
            var row = new Grid();
            row.Children.Add(new StackPanel
            {
                Children =
                {
                    new TextBlock { Text = list.Name, FontSize = 13, FontWeight = Microsoft.UI.Text.FontWeights.SemiBold },
                    new TextBlock { Text = $"{list.Tag} · 等級 {list.Tier}", FontSize = 11, Foreground = (Brush)Application.Current.Resources["VpMutedText"] }
                }
            });
            row.Children.Add(new Border
            {
                HorizontalAlignment = HorizontalAlignment.Right,
                VerticalAlignment = VerticalAlignment.Center,
                CornerRadius = new CornerRadius(999),
                Padding = new Thickness(8, 2, 8, 2),
                Background = (Brush)Application.Current.Resources["VpSubtleSurface"],
                Child = new TextBlock { Text = list.Format.ToUpperInvariant(), FontSize = 11 }
            });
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
}
