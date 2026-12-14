using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Media;
using VPangN.CoreClient.Models;
using VPangN.CoreClient.ViewModels;
using Windows.UI;

namespace VPangN.App.Views;

public sealed partial class GroupsPage : Page
{
    private MainViewModel? _vm;

    public GroupsPage()
    {
        InitializeComponent();
        Loaded += OnLoaded;
        Unloaded += OnUnloaded;
    }

    private void OnLoaded(object sender, RoutedEventArgs e)
    {
        _vm = App.ViewModel;
        _vm.GroupsStateChanged += RenderGroups;
        RenderGroups();
    }

    private void OnUnloaded(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) _vm.GroupsStateChanged -= RenderGroups;
    }

    private void RenderGroups()
    {
        if (_vm is null) return;
        GroupsGrid.Children.Clear();
        GroupsGrid.ColumnDefinitions.Clear();
        GroupsGrid.RowDefinitions.Clear();

        GroupsGrid.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
        GroupsGrid.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });

        int rowCount = (_vm.Groups.Count + 1) / 2;
        for (int r = 0; r < rowCount; r++)
        {
            GroupsGrid.RowDefinitions.Add(new RowDefinition { Height = GridLength.Auto });
        }

        for (int i = 0; i < _vm.Groups.Count; i++)
        {
            var card = BuildGroupCard(_vm.Groups[i]);
            Grid.SetRow(card, i / 2);
            Grid.SetColumn(card, i % 2);
            GroupsGrid.Children.Add(card);
        }
    }

    private Border BuildGroupCard(PolicyGroupConfig group)
    {
        string activeSel = _vm is not null && _vm.LiveGroupSelections.TryGetValue(group.Tag, out var live)
            ? live
            : (group.Selected ?? group.Members.FirstOrDefault() ?? "");

        var (glyph, accent) = group.BuiltinPreset switch
        {
            "ai_services" => ("\uE945", Color.FromArgb(255, 139, 92, 246)),
            "streaming" => ("\uE768", Color.FromArgb(255, 236, 72, 153)),
            "hk_tw_jp_kr" => ("\uE774", Color.FromArgb(255, 14, 165, 233)),
            "ad_block" => ("\uEA18", Color.FromArgb(255, 16, 185, 129)),
            "lan_direct" => ("\uE80F", Color.FromArgb(255, 100, 116, 139)),
            "auto_urltest" => ("\uE945", Color.FromArgb(255, 245, 158, 11)),
            _ => ("\uE704", Color.FromArgb(255, 14, 165, 233))
        };

        var root = new StackPanel { Spacing = 14 };

        var header = new Grid { ColumnSpacing = 10 };
        header.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
        header.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });

        var titleLeft = new Grid { ColumnSpacing = 10 };
        titleLeft.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
        titleLeft.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });

        var iconBox = new Border
        {
            Width = 36,
            Height = 36,
            CornerRadius = new CornerRadius(10),
            Background = new SolidColorBrush(Color.FromArgb(40, accent.R, accent.G, accent.B)),
            Child = new FontIcon { Glyph = glyph, FontSize = 16, Foreground = new SolidColorBrush(accent) }
        };
        Grid.SetColumn(iconBox, 0);
        titleLeft.Children.Add(iconBox);

        var nameCol = new StackPanel { VerticalAlignment = VerticalAlignment.Center };
        nameCol.Children.Add(new TextBlock
        {
            Text = group.Name,
            FontSize = 14,
            FontWeight = Microsoft.UI.Text.FontWeights.SemiBold,
            TextTrimming = TextTrimming.CharacterEllipsis
        });
        nameCol.Children.Add(new TextBlock
        {
            Text = $"{group.Tag} · {group.Type.ToUpperInvariant()}",
            FontSize = 11,
            Foreground = (Brush)Application.Current.Resources["VpMutedText"]
        });
        Grid.SetColumn(nameCol, 1);
        titleLeft.Children.Add(nameCol);

        Grid.SetColumn(titleLeft, 0);
        header.Children.Add(titleLeft);

        var pill = new Border
        {
            HorizontalAlignment = HorizontalAlignment.Right,
            VerticalAlignment = VerticalAlignment.Center,
            CornerRadius = new CornerRadius(999),
            Padding = new Thickness(10, 4, 10, 4),
            Background = new SolidColorBrush(Color.FromArgb(36, accent.R, accent.G, accent.B)),
            Child = new TextBlock
            {
                Text = activeSel,
                FontSize = 11,
                FontWeight = Microsoft.UI.Text.FontWeights.SemiBold,
                Foreground = new SolidColorBrush(accent)
            }
        };
        Grid.SetColumn(pill, 1);
        header.Children.Add(pill);
        root.Children.Add(header);

        // Selectable member buttons inside horizontal scroll container so long node/sub names never clip
        var members = group.Members.ToList();
        if (group.Tag == VPangNConstants.TagProxySelect && _vm is not null)
        {
            foreach (var sub in _vm.Subscriptions)
            {
                if (sub.NodeCount > 0)
                {
                    var autoTag = string.IsNullOrWhiteSpace(sub.AutoGroupTag)
                        ? $"sub-auto-{(sub.Id.Length > 12 ? sub.Id[..12] : sub.Id)}"
                        : sub.AutoGroupTag;
                    if (!members.Contains(autoTag)) members.Insert(Math.Min(1, members.Count), autoTag);
                }
            }
            foreach (var n in _vm.Nodes.Where(x => x.Enabled))
            {
                if (!members.Contains(n.Tag)) members.Add(n.Tag);
            }
        }

        var wrap = new StackPanel { Orientation = Orientation.Horizontal, Spacing = 8, Padding = new Thickness(0, 0, 0, 4) };
        foreach (var member in members.Take(16))
        {
            var capturedMember = member;
            bool isSelected = string.Equals(activeSel, capturedMember, StringComparison.OrdinalIgnoreCase);
            var label = _vm is not null
                ? VPangN.CoreClient.Services.Formatters.FormatOutboundLabel(capturedMember, _vm.Subscriptions)
                : capturedMember;
            var btn = new Button
            {
                Content = label,
                CornerRadius = new CornerRadius(8),
                Padding = new Thickness(12, 6, 12, 6),
                FontSize = 12,
                IsEnabled = group.Type == "selector",
                Background = isSelected
                    ? new SolidColorBrush(Color.FromArgb(52, accent.R, accent.G, accent.B))
                    : (Brush)Application.Current.Resources["VpSubtleSurface"],
                BorderBrush = isSelected
                    ? new SolidColorBrush(accent)
                    : new SolidColorBrush(Color.FromArgb(0, 0, 0, 0))
            };
            btn.Click += async (_, _) =>
            {
                if (_vm is not null) await _vm.SelectGroupOutboundAsync(group.Tag, capturedMember);
            };
            wrap.Children.Add(btn);
        }
        var scroller = new ScrollViewer
        {
            HorizontalScrollBarVisibility = ScrollBarVisibility.Auto,
            VerticalScrollBarVisibility = ScrollBarVisibility.Disabled,
            Content = wrap
        };
        root.Children.Add(scroller);

        return new Border
        {
            Style = (Style)Application.Current.Resources["VpGlassCardStyle"],
            Child = root
        };
    }
}
