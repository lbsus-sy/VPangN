using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Media;
using Microsoft.UI.Xaml.Shapes;
using VPangN.CoreClient.Services;
using VPangN.CoreClient.ViewModels;
using Windows.Foundation;

namespace VPangN.App.Controls;

/// <summary>
/// Hardware-accelerated native WinUI 3 smooth Catmull-Rom Cubic Bezier spline traffic chart.
/// </summary>
public sealed partial class SmoothTrafficChart : UserControl
{
    private IReadOnlyList<TrafficSample> _samples = [];
    private double _width = 360;
    private double _height = 128;

    public SmoothTrafficChart()
    {
        InitializeComponent();
    }

    public void UpdateSamples(IReadOnlyList<TrafficSample> samples, string upSpeedText, string downSpeedText)
    {
        _samples = samples;
        UpLabel.Text = upSpeedText;
        DownLabel.Text = downSpeedText;
        Redraw();
    }

    private void OnChartSizeChanged(object sender, SizeChangedEventArgs e)
    {
        _width = Math.Max(40, e.NewSize.Width);
        _height = Math.Max(40, e.NewSize.Height);
        DrawGridLines();
        Redraw();
    }

    private void DrawGridLines()
    {
        GridCanvas.Children.Clear();
        var stroke = Application.Current.Resources.TryGetValue("VpChartGrid", out var brushObj) && brushObj is Brush b
            ? b
            : new SolidColorBrush(Windows.UI.Color.FromArgb(30, 148, 163, 184));

        for (int i = 1; i <= 3; i++)
        {
            double y = _height * i / 4.0;
            GridCanvas.Children.Add(new Line
            {
                X1 = 0,
                X2 = _width,
                Y1 = y,
                Y2 = y,
                Stroke = stroke,
                StrokeThickness = 1,
                StrokeDashArray = [3, 4]
            });
        }
    }

    private void Redraw()
    {
        if (_samples.Count < 2 || _width <= 10 || _height <= 10) return;

        double actualPeak = 0;
        foreach (var s in _samples)
        {
            if (s.DownloadBytesPerSec > actualPeak) actualPeak = s.DownloadBytesPerSec;
            if (s.UploadBytesPerSec > actualPeak) actualPeak = s.UploadBytesPerSec;
        }
        double scaleMax = Math.Max(65536, actualPeak * 1.15);
        PeakLabel.Text = $"峰值 {Formatters.FormatSpeed((long)actualPeak)}";

        var downPts = BuildPoints(_samples, s => s.DownloadBytesPerSec, scaleMax);
        var upPts = BuildPoints(_samples, s => s.UploadBytesPerSec, scaleMax);

        DownloadLinePath.Data = BuildSmoothPath(downPts, closedArea: false);
        DownloadAreaPath.Data = BuildSmoothPath(downPts, closedArea: true);

        UploadLinePath.Data = BuildSmoothPath(upPts, closedArea: false);
        UploadAreaPath.Data = BuildSmoothPath(upPts, closedArea: true);
    }

    private List<Point> BuildPoints(IReadOnlyList<TrafficSample> samples, Func<TrafficSample, double> selector, double maxVal)
    {
        var pts = new List<Point>(samples.Count);
        double stepX = _width / Math.Max(1, samples.Count - 1);
        double topPad = 8;
        double usableH = _height - topPad - 4;

        for (int i = 0; i < samples.Count; i++)
        {
            double ratio = Math.Clamp(selector(samples[i]) / maxVal, 0, 1);
            double x = i * stepX;
            double y = topPad + usableH * (1.0 - ratio);
            pts.Add(new Point(x, y));
        }
        return pts;
    }

    private PathGeometry BuildSmoothPath(List<Point> pts, bool closedArea)
    {
        var fig = new PathFigure
        {
            StartPoint = pts[0],
            IsClosed = closedArea,
            IsFilled = closedArea
        };

        for (int i = 0; i < pts.Count - 1; i++)
        {
            var p0 = i > 0 ? pts[i - 1] : pts[i];
            var p1 = pts[i];
            var p2 = pts[i + 1];
            var p3 = i + 2 < pts.Count ? pts[i + 2] : p2;

            // Catmull-Rom to Cubic Bezier conversion
            var cp1 = new Point(
                p1.X + (p2.X - p0.X) / 6.0,
                Math.Clamp(p1.Y + (p2.Y - p0.Y) / 6.0, 2, _height - 2));
            var cp2 = new Point(
                p2.X - (p3.X - p1.X) / 6.0,
                Math.Clamp(p2.Y - (p3.Y - p1.Y) / 6.0, 2, _height - 2));

            fig.Segments.Add(new BezierSegment
            {
                Point1 = cp1,
                Point2 = cp2,
                Point3 = p2
            });
        }

        if (closedArea)
        {
            fig.Segments.Add(new LineSegment { Point = new Point(pts[^1].X, _height) });
            fig.Segments.Add(new LineSegment { Point = new Point(pts[0].X, _height) });
        }

        var geo = new PathGeometry();
        geo.Figures.Add(fig);
        return geo;
    }
}
