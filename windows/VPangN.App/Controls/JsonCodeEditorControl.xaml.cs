using System.Text.Json;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.Web.WebView2.Core;
using VPangN.CoreClient.Services;

namespace VPangN.App.Controls;

/// <summary>
/// Local zero-CDN WebView2 JSON Schema smart editor with syntax highlighting, autocomplete,
/// red squiggle error markers, and instant bidirectional sync with C# BidirectionalConfigStore.
/// </summary>
public sealed partial class JsonCodeEditorControl : UserControl
{
    private bool _isReady;
    private bool _useFallback;
    private bool _suppressFallbackEvent;
    private string _pendingContent = "{}";
    private string _pendingSchema = "{}";
    private string _pendingTheme = "Dark";
    private IReadOnlyList<JsonDiagnostic> _pendingDiagnostics = [];

    public event Action<string>? ContentEdited;

    public JsonCodeEditorControl()
    {
        InitializeComponent();
        Loaded += OnLoaded;
    }

    private async void OnLoaded(object sender, RoutedEventArgs e)
    {
        if (_isReady || _useFallback) return;
        try
        {
            await EditorWebView.EnsureCoreWebView2Async();
            EditorWebView.CoreWebView2.WebMessageReceived += OnWebMessageReceived;
            EditorWebView.CoreWebView2.Settings.AreDefaultContextMenusEnabled = true;
            EditorWebView.CoreWebView2.Settings.AreDevToolsEnabled = false;

            var htmlPath = Path.Combine(AppContext.BaseDirectory, "Assets", "json-editor.html");
            if (File.Exists(htmlPath))
            {
                var html = await File.ReadAllTextAsync(htmlPath);
                EditorWebView.NavigateToString(html);
            }
            else
            {
                EnableFallback();
            }
        }
        catch
        {
            EnableFallback();
        }
    }

    private void EnableFallback()
    {
        _useFallback = true;
        EditorWebView.Visibility = Visibility.Collapsed;
        FallbackTextBox.Visibility = Visibility.Visible;
        _suppressFallbackEvent = true;
        FallbackTextBox.Text = _pendingContent;
        _suppressFallbackEvent = false;
    }

    private void OnWebMessageReceived(CoreWebView2 sender, CoreWebView2WebMessageReceivedEventArgs args)
    {
        try
        {
            using var doc = JsonDocument.Parse(args.WebMessageAsJson);
            var type = doc.RootElement.GetProperty("type").GetString();
            if (type == "ready")
            {
                _isReady = true;
                PushTheme(_pendingTheme);
                PushSchema(_pendingSchema);
                PushContent(_pendingContent, _pendingDiagnostics);
            }
            else if (type == "content_changed" && doc.RootElement.TryGetProperty("content", out var contentEl))
            {
                var content = contentEl.GetString() ?? "";
                _pendingContent = content;
                ContentEdited?.Invoke(content);
            }
        }
        catch
        {
            // Ignore malformed JS bridge payloads
        }
    }

    public void SetSchema(string jsonSchema)
    {
        _pendingSchema = jsonSchema;
        if (_isReady) PushSchema(jsonSchema);
    }

    public void SetTheme(string theme)
    {
        _pendingTheme = theme;
        if (_isReady) PushTheme(theme);
    }

    public void SetContentAndDiagnostics(string json, IReadOnlyList<JsonDiagnostic> diagnostics)
    {
        _pendingContent = json;
        _pendingDiagnostics = diagnostics;

        if (_useFallback)
        {
            if (FallbackTextBox.Text != json)
            {
                _suppressFallbackEvent = true;
                FallbackTextBox.Text = json;
                _suppressFallbackEvent = false;
            }
            return;
        }
        if (_isReady)
        {
            PushContent(json, diagnostics);
        }
    }

    private void PushSchema(string schemaJson)
    {
        Post(new { type = "set_schema", schema = schemaJson });
    }

    private void PushTheme(string theme)
    {
        Post(new { type = "set_theme", theme });
    }

    private void PushContent(string content, IReadOnlyList<JsonDiagnostic> diagnostics)
    {
        var diagDtos = diagnostics.Select(d => new
        {
            line = d.Line,
            column = d.Column,
            path = d.Path,
            message = d.Message,
            severity = d.Severity
        }).ToArray();

        Post(new { type = "set_content", content, diagnostics = diagDtos });
    }

    private void Post(object payload)
    {
        try
        {
            EditorWebView.CoreWebView2?.PostWebMessageAsJson(JsonSerializer.Serialize(payload));
        }
        catch
        {
            // Ignore if control is tearing down
        }
    }

    private void OnFallbackTextChanged(object sender, TextChangedEventArgs e)
    {
        if (_suppressFallbackEvent) return;
        _pendingContent = FallbackTextBox.Text;
        ContentEdited?.Invoke(_pendingContent);
    }
}
