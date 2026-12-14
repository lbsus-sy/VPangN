using System.Collections.ObjectModel;
using System.ComponentModel;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Media;
using VPangN.CoreClient.Models;
using VPangN.CoreClient.Services;
using VPangN.CoreClient.ViewModels;
using Windows.UI;

namespace VPangN.App.Views;

public sealed partial class EditorPage : Page
{
    private MainViewModel? _vm;
    private bool _suppressFormEvents;
    private readonly ObservableCollection<Border> _ruleCards = [];
    private List<RouteRuleConfig> _boundRules = [];

    public EditorPage()
    {
        InitializeComponent();
        Loaded += OnLoaded;
        Unloaded += OnUnloaded;
    }

    private void OnLoaded(object sender, RoutedEventArgs e)
    {
        _vm = App.ViewModel;
        _vm.PropertyChanged += OnVmPropertyChanged;
        _vm.CodeEditorSyncRequested += OnCodeEditorSyncRequested;
        _vm.ThemeChangeRequested += OnThemeChanged;

        CodeEditor.SetSchema(_vm.EditorJsonSchema);
        CodeEditor.SetTheme(ActualTheme == ElementTheme.Light ? "Light" : "Dark");
        CodeEditor.SetContentAndDiagnostics(_vm.EditorRawJson, _vm.ConfigStore.BuildCodeDiagnostics());

        SelectTab(0);
        RefreshAllViews();
    }

    private void OnUnloaded(object sender, RoutedEventArgs e)
    {
        if (_vm is null) return;
        _vm.PropertyChanged -= OnVmPropertyChanged;
        _vm.CodeEditorSyncRequested -= OnCodeEditorSyncRequested;
        _vm.ThemeChangeRequested -= OnThemeChanged;
    }

    private void OnVmPropertyChanged(object? sender, PropertyChangedEventArgs e)
    {
        if (e.PropertyName is nameof(MainViewModel.ValidationSummary) or nameof(MainViewModel.IsConfigValid) or nameof(MainViewModel.NodePingTestResult) or nameof(MainViewModel.LastRuleTestResult))
        {
            RefreshValidationAndTestOutputs();
            return;
        }
        if (e.PropertyName == nameof(MainViewModel.EditingNode))
        {
            LoadEditingNodeIntoForm();
        }
    }

    private void OnCodeEditorSyncRequested(string json, IReadOnlyList<JsonDiagnostic> diagnostics, ConfigChangeOrigin origin)
    {
        CodeEditor.SetContentAndDiagnostics(json, diagnostics);
        // Never overwrite NodeForm TextBoxes while the user is actively typing inside them!
        if (origin == ConfigChangeOrigin.NodeForm)
        {
            RefreshValidationAndTestOutputs();
            return;
        }
        RefreshAllViews();
    }

    private void OnThemeChanged(string theme)
    {
        CodeEditor.SetTheme(theme == "Light" ? "Light" : "Dark");
    }

    private void SelectTab(int idx)
    {
        LayerFormPanel.Visibility = idx == 0 ? Visibility.Visible : Visibility.Collapsed;
        LayerCanvasPanel.Visibility = idx == 1 ? Visibility.Visible : Visibility.Collapsed;
        LayerCodePanel.Visibility = idx == 2 ? Visibility.Visible : Visibility.Collapsed;

        var activeBg = new SolidColorBrush(Color.FromArgb(52, 14, 165, 233));
        var activeBorder = new SolidColorBrush(Color.FromArgb(255, 14, 165, 233));
        var clear = new SolidColorBrush(Color.FromArgb(0, 0, 0, 0));

        TabFormBtn.Background = idx == 0 ? activeBg : clear;
        TabFormBtn.BorderBrush = idx == 0 ? activeBorder : clear;
        TabCanvasBtn.Background = idx == 1 ? activeBg : clear;
        TabCanvasBtn.BorderBrush = idx == 1 ? activeBorder : clear;
        TabCodeBtn.Background = idx == 2 ? activeBg : clear;
        TabCodeBtn.BorderBrush = idx == 2 ? activeBorder : clear;
    }

    private void RefreshAllViews()
    {
        if (_vm is null) return;

        // Node list sidebar
        _suppressFormEvents = true;
        NodeSelectorList.Items.Clear();
        foreach (var n in _vm.Nodes)
        {
            NodeSelectorList.Items.Add($"{(string.IsNullOrEmpty(n.Region.FlagEmoji) ? "🌐" : n.Region.FlagEmoji)} {n.Tag} ({n.Type})");
        }
        if (_vm.EditingNodeIndex >= 0 && _vm.EditingNodeIndex < NodeSelectorList.Items.Count)
        {
            NodeSelectorList.SelectedIndex = _vm.EditingNodeIndex;
        }
        _suppressFormEvents = false;

        LoadEditingNodeIntoForm();
        RefreshRoutingCanvas();
        RefreshValidationAndTestOutputs();
    }

    private void LoadEditingNodeIntoForm()
    {
        if (_vm is null) return;
        var n = _vm.EditingNode;
        NodeFormBody.Opacity = n is null ? 0.55 : 1.0;
        if (n is null) return;

        _suppressFormEvents = true;
        FldTag.Text = n.Tag;
        SelectComboByContent(FldType, n.Type);
        FldServer.Text = n.Server;
        FldPort.Value = n.Port > 0 ? n.Port : 443;
        FldUuid.Text = n.Type == "wireguard" ? (n.Auth.WgPrivateKey ?? "") : (n.Auth.Uuid ?? "");
        FldPassword.Text = !string.IsNullOrEmpty(n.Auth.Flow) ? n.Auth.Flow : (n.Auth.Password ?? "");

        SelectComboByContent(FldTransport, string.IsNullOrEmpty(n.Transport.Type) ? "tcp" : n.Transport.Type);
        FldTransportPath.Text = n.Transport.Type == "grpc" ? (n.Transport.ServiceName ?? "") : (n.Transport.Path ?? "");
        FldTransportHost.Text = n.Transport.Host ?? "";
        XhttpInfoBar.IsOpen = n.Transport.Type == "xhttp";

        FldTlsEnabled.IsOn = n.Tls.Enabled;
        FldRealityEnabled.IsOn = n.Tls.Reality.Enabled;
        FldSni.Text = n.Tls.ServerName ?? "";
        SelectComboByContent(FldFingerprint, n.Tls.UtlsFingerprint ?? "");
        FldRealityPbk.Text = n.Tls.Reality.PublicKey ?? "";
        FldRealitySid.Text = n.Tls.Reality.ShortId ?? "";
        _suppressFormEvents = false;
    }

    private void CommitFormToStore()
    {
        if (_suppressFormEvents || _vm is null || _vm.EditingNodeIndex < 0) return;
        int idx = _vm.EditingNodeIndex;

        var typeStr = (FldType.SelectedItem as ComboBoxItem)?.Content?.ToString() ?? "vless";
        var trStr = (FldTransport.SelectedItem as ComboBoxItem)?.Content?.ToString() ?? "tcp";
        var fpStr = (FldFingerprint.SelectedItem as ComboBoxItem)?.Content?.ToString() ?? "";
        int portVal = double.IsNaN(FldPort.Value) ? 443 : (int)FldPort.Value;

        XhttpInfoBar.IsOpen = trStr == "xhttp";

        _vm.ConfigStore.CommitVisualChange(cfg =>
        {
            if (idx < 0 || idx >= cfg.Nodes.Count) return;
            var n = cfg.Nodes[idx];
            n.Tag = FldTag.Text.Trim();
            n.Type = typeStr;
            n.Server = FldServer.Text.Trim();
            n.Port = portVal;
            if (typeStr == "wireguard")
            {
                n.Auth.WgPrivateKey = FldUuid.Text.Trim();
            }
            else if (typeStr is "vless" or "vmess" or "tuic")
            {
                n.Auth.Uuid = FldUuid.Text.Trim();
                if (typeStr == "vless") n.Auth.Flow = FldPassword.Text.Trim();
                else n.Auth.Password = FldPassword.Text.Trim();
            }
            else
            {
                n.Auth.Password = FldPassword.Text.Trim();
            }

            n.Transport.Type = trStr;
            if (trStr == "grpc") n.Transport.ServiceName = FldTransportPath.Text.Trim();
            else n.Transport.Path = FldTransportPath.Text.Trim();
            n.Transport.Host = FldTransportHost.Text.Trim();

            n.Tls.Enabled = FldTlsEnabled.IsOn;
            n.Tls.ServerName = FldSni.Text.Trim();
            n.Tls.UtlsFingerprint = fpStr;
            n.Tls.Reality.Enabled = FldRealityEnabled.IsOn;
            n.Tls.Reality.PublicKey = FldRealityPbk.Text.Trim();
            n.Tls.Reality.ShortId = FldRealitySid.Text.Trim();
        }, ConfigChangeOrigin.NodeForm);

        _ = _vm.ValidateCurrentConfigAsync();
    }

    private void RefreshRoutingCanvas()
    {
        if (_vm is null) return;
        _boundRules = _vm.ConfigStore.CurrentConfig.Routing.Rules.OrderBy(r => r.Order).ToList();
        _ruleCards.Clear();

        for (int i = 0; i < _boundRules.Count; i++)
        {
            var r = _boundRules[i];
            _ruleCards.Add(BuildRuleCard(r));
        }
        RoutingRulesListView.ItemsSource = _ruleCards;
    }

    private Border BuildRuleCard(RouteRuleConfig rule)
    {
        var grid = new Grid { ColumnSpacing = 12 };
        grid.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
        grid.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
        grid.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
        grid.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });

        var dragHandle = new FontIcon
        {
            Glyph = "\uE700",
            FontSize = 14,
            Foreground = (Brush)Application.Current.Resources["VpMutedText"],
            VerticalAlignment = VerticalAlignment.Center
        };
        Grid.SetColumn(dragHandle, 0);
        grid.Children.Add(dragHandle);

        var summary = SummarizeRuleCondition(rule);
        var info = new StackPanel { Spacing = 2, VerticalAlignment = VerticalAlignment.Center };
        info.Children.Add(new TextBlock
        {
            Text = $"#{rule.Order}  {rule.Name}",
            FontSize = 14,
            FontWeight = Microsoft.UI.Text.FontWeights.SemiBold
        });
        info.Children.Add(new TextBlock
        {
            Text = summary,
            FontSize = 12,
            Foreground = (Brush)Application.Current.Resources["VpMutedText"],
            TextTrimming = TextTrimming.CharacterEllipsis
        });
        Grid.SetColumn(info, 1);
        grid.Children.Add(info);

        string actionTarget = rule.Action == "route" ? $"→ {rule.Target}" : $"→ {rule.Action.ToUpperInvariant()}";
        Color badgeColor = rule.Action switch
        {
            "reject" => Color.FromArgb(255, 239, 68, 68),
            "direct" => Color.FromArgb(255, 100, 116, 139),
            "warp" => Color.FromArgb(255, 245, 158, 11),
            _ => Color.FromArgb(255, 14, 165, 233)
        };
        var badge = new Border
        {
            CornerRadius = new CornerRadius(999),
            Padding = new Thickness(12, 4, 12, 4),
            VerticalAlignment = VerticalAlignment.Center,
            Background = new SolidColorBrush(Color.FromArgb(38, badgeColor.R, badgeColor.G, badgeColor.B)),
            Child = new TextBlock
            {
                Text = actionTarget,
                FontSize = 12,
                FontWeight = Microsoft.UI.Text.FontWeights.SemiBold,
                Foreground = new SolidColorBrush(badgeColor)
            }
        };
        Grid.SetColumn(badge, 2);
        grid.Children.Add(badge);

        var delBtn = new Button { Content = "✕", CornerRadius = new CornerRadius(8), Padding = new Thickness(8, 4, 8, 4) };
        delBtn.Click += (_, _) =>
        {
            if (_vm is null) return;
            _vm.ConfigStore.CommitVisualChange(cfg =>
            {
                cfg.Routing.Rules.RemoveAll(x => x.Id == rule.Id);
            }, ConfigChangeOrigin.RoutingCanvas);
            RefreshRoutingCanvas();
        };
        Grid.SetColumn(delBtn, 3);
        grid.Children.Add(delBtn);

        return new Border
        {
            Style = (Style)Application.Current.Resources["VpGlassCardStyle"],
            Padding = new Thickness(14, 10, 14, 10),
            Tag = rule,
            Child = grid
        };
    }

    private static string SummarizeRuleCondition(RouteRuleConfig r)
    {
        var parts = new List<string>();
        if (r.Match.IpPrivate) parts.Add("區網 / 私有 IP");
        if (r.Match.DomainSuffixes?.Count > 0) parts.Add($"後綴: {string.Join(", ", r.Match.DomainSuffixes.Take(3))}" + (r.Match.DomainSuffixes.Count > 3 ? "…" : ""));
        if (r.Match.Domains?.Count > 0) parts.Add($"域名: {string.Join(", ", r.Match.Domains.Take(2))}");
        if (r.Match.RuleSets?.Count > 0) parts.Add($".srs 規則集: {string.Join(", ", r.Match.RuleSets)}");
        if (r.Match.IpCidrs?.Count > 0) parts.Add($"CIDR: {string.Join(", ", r.Match.IpCidrs.Take(2))}");
        return parts.Count > 0 ? string.Join(" · ", parts) : "通用規則條件";
    }

    private void RefreshValidationAndTestOutputs()
    {
        if (_vm is null) return;
        ValidationPillText.Text = _vm.IsConfigValid ? $"✔ {_vm.ValidationSummary}" : $"✖ {_vm.ValidationSummary}";
        ValidationPillText.Foreground = new SolidColorBrush(_vm.IsConfigValid
            ? Color.FromArgb(255, 16, 185, 129)
            : Color.FromArgb(255, 239, 68, 68));

        if (_vm.EditingNodeIndex >= 0)
        {
            var nodeErrs = _vm.ConfigStore.GetErrorsForPrefix($"nodes[{_vm.EditingNodeIndex}]");
            NodeValidationInfoBar.IsOpen = nodeErrs.Count > 0;
            NodeValidationInfoBar.Message = string.Join("；", nodeErrs.Select(x => $"{x.Path}: {x.Message}"));
        }

        PingResultLabel.Text = _vm.NodePingTestResult;

        if (_vm.LastRuleTestResult is { } rt)
        {
            RuleTestResultBanner.Visibility = Visibility.Visible;
            RuleTestResultText.Text =
                $"🎯 命中層級：{rt.Layer.ToUpperInvariant()}  |  規則：{rt.RuleName}  |  目標：{rt.TargetOutbound}  →  實際出口：{rt.ResolvedOutbound}\n{rt.Explanation}";
        }
    }

    private static void SelectComboByContent(ComboBox combo, string value)
    {
        for (int i = 0; i < combo.Items.Count; i++)
        {
            if (combo.Items[i] is ComboBoxItem item && string.Equals(item.Content?.ToString(), value, StringComparison.OrdinalIgnoreCase))
            {
                combo.SelectedIndex = i;
                return;
            }
        }
        combo.SelectedIndex = 0;
    }

    private void OnTabFormClick(object sender, RoutedEventArgs e) => SelectTab(0);
    private void OnTabCanvasClick(object sender, RoutedEventArgs e) => SelectTab(1);
    private void OnTabCodeClick(object sender, RoutedEventArgs e) => SelectTab(2);

    private void OnNodeSelectionChanged(object sender, SelectionChangedEventArgs e)
    {
        if (_suppressFormEvents || _vm is null) return;
        int idx = NodeSelectorList.SelectedIndex;
        if (idx >= 0 && idx < _vm.Nodes.Count)
        {
            _vm.EditingNodeIndex = idx;
            _vm.EditingNode = _vm.Nodes[idx];
        }
    }

    private void OnAddNodeInFormClick(object sender, RoutedEventArgs e)
    {
        _vm?.AddNewNodeDraft();
        RefreshAllViews();
    }

    private void OnFormFieldChanged(object sender, TextChangedEventArgs e) => CommitFormToStore();
    private void OnFormComboChanged(object sender, SelectionChangedEventArgs e) => CommitFormToStore();
    private void OnPortChanged(NumberBox sender, NumberBoxValueChangedEventArgs args) => CommitFormToStore();
    private void OnFormToggleChanged(object sender, RoutedEventArgs e) => CommitFormToStore();

    private async void OnTestConnectivityClick(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.TestEditingNodeConnectivityAsync();
    }

    private async void OnRunRuleTestClick(object sender, RoutedEventArgs e)
    {
        if (_vm is null) return;
        _vm.RuleTestInput = RuleTestBox.Text;
        await _vm.RunRuleMatchTestAsync();
    }

    private void OnRuleDragCompleted(ListViewBase sender, DragItemsCompletedEventArgs args)
    {
        if (_vm is null) return;
        var reordered = _ruleCards.Select(b => b.Tag as RouteRuleConfig).Where(r => r is not null).Cast<RouteRuleConfig>().ToList();
        _vm.ReorderRoutingRules(reordered);
        RefreshRoutingCanvas();
    }

    private async void OnImportQxClick(object sender, RoutedEventArgs e)
    {
        if (_vm is null) return;
        var tagBox = new TextBox { Header = "規則集 Tag", PlaceholderText = "例如：qx-custom-ai" };
        var contentBox = new TextBox
        {
            Header = "貼上 Quantumult X 規則內容",
            AcceptsReturn = true,
            Height = 160,
            PlaceholderText = "HOST-SUFFIX, perplexity.ai, AI\nHOST, api.deepseek.com, AI\nIP-CIDR, 198.51.100.0/24, PROXY"
        };
        var panel = new StackPanel { Spacing = 10 };
        panel.Children.Add(tagBox);
        panel.Children.Add(contentBox);

        var dlg = new ContentDialog
        {
            Title = "匯入 Quantumult X 規則並編譯為 .srs",
            Content = panel,
            PrimaryButtonText = "編譯並加入",
            CloseButtonText = "取消",
            XamlRoot = XamlRoot
        };
        if (await dlg.ShowAsync() == ContentDialogResult.Primary && !string.IsNullOrWhiteSpace(tagBox.Text))
        {
            await _vm.ConvertQuantumultXRuleAsync(tagBox.Text.Trim(), tagBox.Text.Trim(), contentBox.Text);
        }
    }

    private async void OnAddRuleClick(object sender, RoutedEventArgs e)
    {
        if (_vm is null) return;
        var nameBox = new TextBox { Header = "規則名稱", PlaceholderText = "例如：開發工具走節點" };
        var suffixBox = new TextBox { Header = "匹配域名後綴（逗號分隔）", PlaceholderText = "github.com, githubusercontent.com" };
        var actionCombo = new ComboBox { Header = "動作", SelectedIndex = 0, HorizontalAlignment = HorizontalAlignment.Stretch };
        actionCombo.Items.Add(new ComboBoxItem { Content = "走主節點 (proxy-select)", Tag = "route:proxy-select" });
        actionCombo.Items.Add(new ComboBoxItem { Content = "走內建 WARP", Tag = "warp:" });
        actionCombo.Items.Add(new ComboBoxItem { Content = "本地直連 (direct)", Tag = "direct:" });
        actionCombo.Items.Add(new ComboBoxItem { Content = "阻斷 (reject)", Tag = "reject:" });

        var panel = new StackPanel { Spacing = 10 };
        panel.Children.Add(nameBox);
        panel.Children.Add(suffixBox);
        panel.Children.Add(actionCombo);

        var dlg = new ContentDialog
        {
            Title = "新增分流規則卡片",
            Content = panel,
            PrimaryButtonText = "新增",
            CloseButtonText = "取消",
            XamlRoot = XamlRoot
        };
        if (await dlg.ShowAsync() == ContentDialogResult.Primary)
        {
            var tagVal = (actionCombo.SelectedItem as ComboBoxItem)?.Tag?.ToString() ?? "route:proxy-select";
            var parts = tagVal.Split(':');
            var suffixes = suffixBox.Text.Split(',', StringSplitOptions.RemoveEmptyEntries | StringSplitOptions.TrimEntries).ToList();
            _vm.ConfigStore.CommitVisualChange(cfg =>
            {
                cfg.Routing.Rules.Insert(0, new RouteRuleConfig
                {
                    Id = "rule-" + Guid.NewGuid().ToString("N")[..8],
                    Name = string.IsNullOrWhiteSpace(nameBox.Text) ? "自訂規則" : nameBox.Text.Trim(),
                    Enabled = true,
                    Match = new RouteRuleMatch { DomainSuffixes = suffixes },
                    Action = parts[0],
                    Target = parts.Length > 1 && !string.IsNullOrEmpty(parts[1]) ? parts[1] : null
                });
            }, ConfigChangeOrigin.RoutingCanvas);
            RefreshRoutingCanvas();
        }
    }

    private async void OnCodeEditorEdited(string rawJson)
    {
        if (_vm is not null) await _vm.ApplyRawJsonFromEditorAsync(rawJson);
    }

    private void OnFormatJsonClick(object sender, RoutedEventArgs e)
    {
        _vm?.ConfigStore.FormatRawJson();
    }

    private async void OnValidateClick(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.ValidateCurrentConfigAsync();
    }

    private async void OnSaveApplyClick(object sender, RoutedEventArgs e)
    {
        if (_vm is not null) await _vm.SaveAndApplyConfigAsync();
    }
}
