using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Media;
using Microsoft.UI.Xaml.Media.Animation;
using VPangN.CoreClient.Models;
using Windows.UI;

namespace VPangN.App.Controls;

public sealed partial class ShieldsPulseCard : UserControl
{
    public event Action<string>? TierSelected;

    public ShieldsPulseCard()
    {
        InitializeComponent();
        UpdateDisplay(VPangNConstants.ShieldsStandard, 0, "0 B", "尚無攔截紀錄");
    }

    public void UpdateDisplay(string level, long todayBlocked, string savedTraffic, string lastBlocked)
    {
        BlockedCountText.Text = todayBlocked.ToString("N0");
        SavedTrafficText.Text = savedTraffic;
        LastBlockedText.Text = $"最近攔截：{lastBlocked}";

        var activeBrush = new SolidColorBrush(Color.FromArgb(44, 16, 185, 129));
        var activeBorder = new SolidColorBrush(Color.FromArgb(255, 16, 185, 129));
        var clear = new SolidColorBrush(Color.FromArgb(0, 0, 0, 0));

        BtnOff.Background = level == VPangNConstants.ShieldsOff ? new SolidColorBrush(Color.FromArgb(44, 100, 116, 139)) : clear;
        BtnStandard.Background = level == VPangNConstants.ShieldsStandard ? activeBrush : clear;
        BtnStandard.BorderBrush = level == VPangNConstants.ShieldsStandard ? activeBorder : clear;
        BtnAggressive.Background = level == VPangNConstants.ShieldsAggressive ? new SolidColorBrush(Color.FromArgb(44, 139, 92, 246)) : clear;
        BtnAggressive.BorderBrush = level == VPangNConstants.ShieldsAggressive ? new SolidColorBrush(Color.FromArgb(255, 139, 92, 246)) : clear;

        TierBadgeText.Text = level switch
        {
            VPangNConstants.ShieldsOff => "已關閉",
            VPangNConstants.ShieldsAggressive => "強力護盾",
            _ => "標準護盾"
        };
    }

    /// <summary>
    /// Fires a smooth 650ms micro-glow pulse whenever Shields intercepts an ad or tracker.
    /// </summary>
    public void TriggerMicroPulse(string domain)
    {
        LastBlockedText.Text = $"⚡ 剛攔截：{domain}";

        var fadeIn = new DoubleAnimation
        {
            From = 0.0,
            To = 0.85,
            Duration = new Duration(TimeSpan.FromMilliseconds(140)),
            AutoReverse = true,
            EasingFunction = new QuadraticEase { EasingMode = EasingMode.EaseOut }
        };
        Storyboard.SetTarget(fadeIn, PulseGlowBorder);
        Storyboard.SetTargetProperty(fadeIn, "Opacity");

        var sb = new Storyboard();
        sb.Children.Add(fadeIn);
        sb.Begin();
    }

    private void OnOffClick(object sender, RoutedEventArgs e) => TierSelected?.Invoke(VPangNConstants.ShieldsOff);
    private void OnStandardClick(object sender, RoutedEventArgs e) => TierSelected?.Invoke(VPangNConstants.ShieldsStandard);
    private void OnAggressiveClick(object sender, RoutedEventArgs e) => TierSelected?.Invoke(VPangNConstants.ShieldsAggressive);
}
