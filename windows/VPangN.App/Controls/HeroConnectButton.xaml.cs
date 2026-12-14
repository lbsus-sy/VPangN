using Microsoft.UI;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Media;
using Microsoft.UI.Xaml.Media.Animation;
using VPangN.CoreClient.Models;
using Windows.Foundation;
using Windows.UI;

namespace VPangN.App.Controls;

public sealed partial class HeroConnectButton : UserControl
{
    private Storyboard? _pulseStoryboard;

    public event EventHandler? Clicked;

    public HeroConnectButton()
    {
        InitializeComponent();
        ApplyVisualState(VPangNConstants.SemanticDisconnected, false);
    }

    public void UpdateState(string semanticState, bool isBusy)
    {
        ApplyVisualState(semanticState, isBusy);
    }

    private void ApplyVisualState(string semanticState, bool isBusy)
    {
        BusyRing.IsActive = isBusy;
        BusyRing.Visibility = isBusy ? Visibility.Visible : Visibility.Collapsed;
        PowerGlyph.Visibility = isBusy ? Visibility.Collapsed : Visibility.Visible;
        PowerButton.IsEnabled = !isBusy;

        Color c1, c2;
        bool shouldPulse;

        switch (semanticState)
        {
            case VPangNConstants.SemanticWarpProtected:
                c1 = Color.FromArgb(255, 245, 158, 11); // Warm Golden Amber
                c2 = Color.FromArgb(255, 234, 88, 12);
                shouldPulse = true;
                break;
            case VPangNConstants.SemanticNodeAccelerated:
                c1 = Color.FromArgb(255, 14, 165, 233); // Electric Blue -> Emerald Green
                c2 = Color.FromArgb(255, 16, 185, 129);
                shouldPulse = true;
                break;
            default:
                c1 = Color.FromArgb(255, 71, 85, 105);  // Quiet Deep Slate Blue
                c2 = Color.FromArgb(255, 30, 41, 59);
                shouldPulse = false;
                break;
        }

        var grad = new LinearGradientBrush
        {
            StartPoint = new Point(0, 0),
            EndPoint = new Point(1, 1)
        };
        grad.GradientStops.Add(new GradientStop { Color = c1, Offset = 0 });
        grad.GradientStops.Add(new GradientStop { Color = c2, Offset = 1 });

        PowerButton.Background = grad;
        OuterHalo.Fill = new SolidColorBrush(c1);
        MidRing.Fill = new SolidColorBrush(c2);

        if (shouldPulse)
        {
            StartHaloPulse();
        }
        else
        {
            StopHaloPulse();
        }
    }

    private void StartHaloPulse()
    {
        if (_pulseStoryboard is not null) return;

        var animX = new DoubleAnimation
        {
            From = 0.96,
            To = 1.07,
            Duration = new Duration(TimeSpan.FromSeconds(1.8)),
            AutoReverse = true,
            RepeatBehavior = RepeatBehavior.Forever,
            EasingFunction = new SineEase { EasingMode = EasingMode.EaseInOut }
        };
        var animY = new DoubleAnimation
        {
            From = 0.96,
            To = 1.07,
            Duration = new Duration(TimeSpan.FromSeconds(1.8)),
            AutoReverse = true,
            RepeatBehavior = RepeatBehavior.Forever,
            EasingFunction = new SineEase { EasingMode = EasingMode.EaseInOut }
        };

        Storyboard.SetTarget(animX, HaloScale);
        Storyboard.SetTargetProperty(animX, "ScaleX");
        Storyboard.SetTarget(animY, HaloScale);
        Storyboard.SetTargetProperty(animY, "ScaleY");

        _pulseStoryboard = new Storyboard();
        _pulseStoryboard.Children.Add(animX);
        _pulseStoryboard.Children.Add(animY);
        _pulseStoryboard.Begin();
    }

    private void StopHaloPulse()
    {
        _pulseStoryboard?.Stop();
        _pulseStoryboard = null;
        HaloScale.ScaleX = 1.0;
        HaloScale.ScaleY = 1.0;
    }

    private void OnPowerButtonClick(object sender, RoutedEventArgs e)
    {
        Clicked?.Invoke(this, EventArgs.Empty);
    }
}
