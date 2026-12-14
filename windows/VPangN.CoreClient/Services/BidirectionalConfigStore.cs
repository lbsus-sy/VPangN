using System.Text.Json;
using System.Text.RegularExpressions;
using VPangN.CoreClient.Models;

namespace VPangN.CoreClient.Services;

public enum ConfigChangeOrigin
{
    Server,
    NodeForm,
    RoutingCanvas,
    CodeEditor,
    QuickAction
}

public sealed record JsonDiagnostic(int Line, int Column, string Path, string Message, string Severity);

/// <summary>
/// Single source of truth powering live bidirectional synchronization across:
/// Layer 1 (Node Form) <-> Layer 2 (Drag-and-Drop Routing Canvas) <-> Layer 3 (JSON Code Editor).
/// </summary>
public sealed class BidirectionalConfigStore
{
    private VPangNConfig _config = new();
    private string _rawJson = "{}";
    private ValidationResult _validation = new() { Valid = true };
    private string? _jsonParseError;
    private int _jsonParseErrorLine;
    private bool _isDirty;

    public VPangNConfig CurrentConfig => _config;
    public string RawJson => _rawJson;
    public ValidationResult LastValidation => _validation;
    public string? JsonParseError => _jsonParseError;
    public int JsonParseErrorLine => _jsonParseErrorLine;
    public bool IsDirty => _isDirty;

    public event Action<ConfigChangeOrigin>? ConfigChanged;
    public event Action<ValidationResult>? ValidationUpdated;

    public void LoadFromServer(VPangNConfig config)
    {
        _config = config.Clone();
        _rawJson = SerializePretty(_config);
        _jsonParseError = null;
        _jsonParseErrorLine = 0;
        _isDirty = false;
        _validation = new ValidationResult { Valid = true };
        ConfigChanged?.Invoke(ConfigChangeOrigin.Server);
        ValidationUpdated?.Invoke(_validation);
    }

    public void CommitVisualChange(Action<VPangNConfig> mutator, ConfigChangeOrigin origin)
    {
        mutator(_config);
        NormalizeRuleOrders(_config);
        _rawJson = SerializePretty(_config);
        _jsonParseError = null;
        _jsonParseErrorLine = 0;
        _isDirty = true;
        ConfigChanged?.Invoke(origin);
    }

    public bool TryApplyRawJson(string rawJson)
    {
        _rawJson = rawJson;
        try
        {
            var parsed = JsonSerializer.Deserialize<VPangNConfig>(rawJson, VPangNConstants.JsonOptions);
            if (parsed is null)
            {
                _jsonParseError = "JSON 內容不可為 null";
                _jsonParseErrorLine = 1;
                return false;
            }
            _config = parsed;
            _jsonParseError = null;
            _jsonParseErrorLine = 0;
            _isDirty = true;
            ConfigChanged?.Invoke(ConfigChangeOrigin.CodeEditor);
            return true;
        }
        catch (JsonException ex)
        {
            _jsonParseError = ex.Message;
            _jsonParseErrorLine = (int)((ex.LineNumber ?? 0) + 1);
            return false;
        }
    }

    public void FormatRawJson()
    {
        if (_jsonParseError is not null) return;
        _rawJson = SerializePretty(_config);
        ConfigChanged?.Invoke(ConfigChangeOrigin.QuickAction);
    }

    public async Task<ValidationResult> ValidateWithCoreAsync(CoreApiClient api, CancellationToken ct = default)
    {
        if (_jsonParseError is not null)
        {
            _validation = new ValidationResult
            {
                Valid = false,
                Errors =
                [
                    new ValidationError
                    {
                        Path = "$json",
                        Code = "JSON_SYNTAX",
                        Message = _jsonParseError,
                        Severity = "error"
                    }
                ]
            };
            ValidationUpdated?.Invoke(_validation);
            return _validation;
        }

        _validation = await api.ValidateConfigAsync(_config, ct).ConfigureAwait(false);
        ValidationUpdated?.Invoke(_validation);
        return _validation;
    }

    public async Task<PutConfigResponse> SaveToCoreAsync(CoreApiClient api, bool reload = true, CancellationToken ct = default)
    {
        if (_jsonParseError is not null)
        {
            throw new InvalidOperationException($"JSON 語法錯誤（第 {_jsonParseErrorLine} 行）：{_jsonParseError}");
        }

        var resp = await api.SaveConfigAsync(_config, reload, ct).ConfigureAwait(false);
        _config = resp.Config.Clone();
        _rawJson = SerializePretty(_config);
        _validation = resp.Validation;
        _isDirty = false;
        ConfigChanged?.Invoke(ConfigChangeOrigin.Server);
        ValidationUpdated?.Invoke(_validation);
        return resp;
    }

    public IReadOnlyList<ValidationError> GetErrorsForPrefix(string pathPrefix)
    {
        return _validation.Errors
            .Concat(_validation.Warnings)
            .Where(e => e.Path.Equals(pathPrefix, StringComparison.OrdinalIgnoreCase) ||
                        e.Path.StartsWith(pathPrefix + ".", StringComparison.OrdinalIgnoreCase) ||
                        e.Path.StartsWith(pathPrefix + "[", StringComparison.OrdinalIgnoreCase))
            .ToList();
    }

    public IReadOnlyList<JsonDiagnostic> BuildCodeDiagnostics()
    {
        var list = new List<JsonDiagnostic>();
        if (_jsonParseError is not null)
        {
            list.Add(new JsonDiagnostic(Math.Max(1, _jsonParseErrorLine), 1, "$json", _jsonParseError, "error"));
            return list;
        }

        foreach (var err in _validation.Errors)
        {
            var line = LocateJsonLineForPath(_rawJson, err.Path);
            list.Add(new JsonDiagnostic(line, 1, err.Path, $"{err.Path}: {err.Message}", "error"));
        }
        foreach (var warn in _validation.Warnings)
        {
            var line = LocateJsonLineForPath(_rawJson, warn.Path);
            list.Add(new JsonDiagnostic(line, 1, warn.Path, $"{warn.Path}: {warn.Message}", "warning"));
        }
        return list;
    }

    /// <summary>
    /// Locates the approximate 1-based line number in formatted JSON for a core/schema field path
    /// (e.g. "nodes[0].tls.reality.public_key" or "meta.active_mode").
    /// </summary>
    public static int LocateJsonLineForPath(string json, string path)
    {
        if (string.IsNullOrWhiteSpace(json) || string.IsNullOrWhiteSpace(path))
            return 1;

        var lines = json.Replace("\r\n", "\n").Split('\n');
        var segments = Regex.Matches(path, @"([a-zA-Z0-9_]+)|\[(\d+)\]")
            .Select(m => m.Value)
            .ToList();

        int searchFrom = 0;
        int bestLine = 1;

        for (int s = 0; s < segments.Count; s++)
        {
            var seg = segments[s];
            if (seg.StartsWith('['))
            {
                if (!int.TryParse(seg.Trim('[', ']'), out int targetIndex)) continue;
                int foundIdx = -1;
                int depth = 0;
                for (int i = searchFrom; i < lines.Length; i++)
                {
                    var trimmed = lines[i].Trim();
                    if (trimmed.StartsWith('{'))
                    {
                        if (depth == 0)
                        {
                            foundIdx++;
                            if (foundIdx == targetIndex)
                            {
                                searchFrom = i;
                                bestLine = i + 1;
                                break;
                            }
                        }
                        depth++;
                    }
                    else if (trimmed.StartsWith('}'))
                    {
                        depth = Math.Max(0, depth - 1);
                    }
                }
            }
            else
            {
                var token = $"\"{seg}\":";
                for (int i = searchFrom; i < lines.Length; i++)
                {
                    if (lines[i].Contains(token, StringComparison.Ordinal))
                    {
                        searchFrom = i;
                        bestLine = i + 1;
                        break;
                    }
                }
            }
        }

        return bestLine;
    }

    private static void NormalizeRuleOrders(VPangNConfig cfg)
    {
        for (int i = 0; i < cfg.Routing.Rules.Count; i++)
        {
            cfg.Routing.Rules[i].Order = (i + 1) * 10;
        }
    }

    private static string SerializePretty(VPangNConfig cfg)
        => JsonSerializer.Serialize(cfg, VPangNConstants.JsonOptions);
}
