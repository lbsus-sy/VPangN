using System.Net;
using System.Net.Http.Headers;
using System.Text;
using System.Text.Json;
using VPangN.CoreClient.Models;

namespace VPangN.CoreClient.Services;

public sealed class CoreApiException : Exception
{
    public HttpStatusCode StatusCode { get; }
    public ValidationResult? Validation { get; }

    public CoreApiException(HttpStatusCode statusCode, string message, ValidationResult? validation = null)
        : base(message)
    {
        StatusCode = statusCode;
        Validation = validation;
    }
}

/// <summary>
/// Typed HTTP REST client for Phase 1's Go local control API (core/api).
/// </summary>
public sealed class CoreApiClient : IDisposable
{
    private readonly HttpClient _http;
    private readonly bool _ownsHttpClient;

    public Uri BaseUri { get; }
    public string AuthToken { get; }
    public bool IsNamedPipe { get; }

    public CoreApiClient(string baseUrl, string authToken = "", HttpClient? httpClient = null)
        : this(baseUrl, authToken, httpClient, ownsHttpClient: httpClient is null, isNamedPipe: false)
    {
    }

    private CoreApiClient(string baseUrl, string authToken, HttpClient? httpClient, bool ownsHttpClient, bool isNamedPipe)
    {
        BaseUri = new Uri(baseUrl.TrimEnd('/') + "/");
        AuthToken = authToken;
        IsNamedPipe = isNamedPipe;
        _ownsHttpClient = ownsHttpClient;
        _http = httpClient ?? new HttpClient { Timeout = TimeSpan.FromSeconds(90) };
        _http.BaseAddress = BaseUri;
        if (!string.IsNullOrEmpty(authToken))
        {
            _http.DefaultRequestHeaders.Authorization = new AuthenticationHeaderValue("Bearer", authToken);
        }
    }

    public static CoreApiClient CreateForNamedPipe(
        string pipeName = NamedPipeTransport.DefaultPipeName,
        string authToken = "",
        TimeSpan? timeout = null,
        int connectTimeoutMs = 3000)
    {
        var client = NamedPipeTransport.CreatePipeHttpClient(pipeName, authToken, timeout, connectTimeoutMs);
        return new CoreApiClient(NamedPipeTransport.VirtualPipeBaseUrl, authToken, client, ownsHttpClient: true, isNamedPipe: true);
    }

    public Task<HealthResponse> GetHealthAsync(CancellationToken ct = default)
        => SendAsync<HealthResponse>(HttpMethod.Get, "api/v1/health", null, ct);

    public Task<StatusEnvelope> GetStatusAsync(CancellationToken ct = default)
        => SendAsync<StatusEnvelope>(HttpMethod.Get, "api/v1/status", null, ct);

    public Task<EngineStatus> ConnectAsync(CancellationToken ct = default)
        => SendAsync<EngineStatus>(HttpMethod.Post, "api/v1/connect", null, ct);

    public Task<EngineStatus> DisconnectAsync(CancellationToken ct = default)
        => SendAsync<EngineStatus>(HttpMethod.Post, "api/v1/disconnect", null, ct);

    public Task<EngineStatus> ReloadAsync(CancellationToken ct = default)
        => SendAsync<EngineStatus>(HttpMethod.Post, "api/v1/reload", null, ct);

    public Task<SelectOutboundResponse> SelectOutboundAsync(string groupTag, string outboundTag, CancellationToken ct = default)
        => SendAsync<SelectOutboundResponse>(
            HttpMethod.Put,
            $"api/v1/groups/{Uri.EscapeDataString(groupTag)}/select",
            new { outbound = outboundTag },
            ct);

    public Task<VPangNConfig> GetConfigAsync(CancellationToken ct = default)
        => SendAsync<VPangNConfig>(HttpMethod.Get, "api/v1/config", null, ct);

    public Task<PutConfigResponse> SaveConfigAsync(VPangNConfig config, bool reload = false, CancellationToken ct = default)
        => SendAsync<PutConfigResponse>(
            HttpMethod.Put,
            reload ? "api/v1/config?reload=true" : "api/v1/config",
            config,
            ct);

    public Task<ValidationResult> ValidateConfigAsync(VPangNConfig config, CancellationToken ct = default)
        => SendAsync<ValidationResult>(HttpMethod.Post, "api/v1/config/validate", config, ct);

    public async Task<string> GetJsonSchemaRawAsync(CancellationToken ct = default)
    {
        using var resp = await _http.GetAsync("api/v1/config/schema", ct).ConfigureAwait(false);
        var body = await resp.Content.ReadAsStringAsync(ct).ConfigureAwait(false);
        if (!resp.IsSuccessStatusCode)
        {
            throw new CoreApiException(resp.StatusCode, $"Failed to fetch JSON Schema: {body}");
        }
        return body;
    }

    public Task<ImportUriResponse> ImportUriAsync(string text, bool addToConfig = true, CancellationToken ct = default)
        => SendAsync<ImportUriResponse>(
            HttpMethod.Post,
            "api/v1/import/uri",
            new { text, add_to_config = addToConfig },
            ct);

    public Task<ImportSubscriptionResponse> ImportSubscriptionAsync(string url, string name, bool addToConfig = true, CancellationToken ct = default)
        => SendAsync<ImportSubscriptionResponse>(
            HttpMethod.Post,
            "api/v1/import/subscription",
            new { url, name, add_to_config = addToConfig },
            ct);

    public Task<ConvertQxResponse> ConvertQuantumultXAsync(string tag, string name, string content, bool saveToConfig = true, CancellationToken ct = default)
        => SendAsync<ConvertQxResponse>(
            HttpMethod.Post,
            "api/v1/rules/convert-qx",
            new { tag, name, content, save_to_config = saveToConfig },
            ct);

    public Task<PingNodesResponse> PingNodesAsync(
        IEnumerable<string>? tags = null,
        int timeoutMs = 3000,
        CancellationToken ct = default,
        string mode = "tcping",
        string? subscriptionId = null,
        string? testUrl = null)
        => SendAsync<PingNodesResponse>(
            HttpMethod.Post,
            "api/v1/nodes/ping",
            new
            {
                tags = tags?.ToList() ?? new List<string>(),
                subscription_id = subscriptionId ?? string.Empty,
                mode,
                test_url = testUrl ?? string.Empty,
                timeout_ms = timeoutMs
            },
            ct);

    public Task<SpeedTestNodesResponse> SpeedTestNodesAsync(
        IEnumerable<string>? tags = null,
        string? subscriptionId = null,
        int timeoutMs = 8000,
        string? testUrl = null,
        CancellationToken ct = default)
        => SendAsync<SpeedTestNodesResponse>(
            HttpMethod.Post,
            "api/v1/nodes/speedtest",
            new
            {
                tags = tags?.ToList() ?? new List<string>(),
                subscription_id = subscriptionId ?? string.Empty,
                test_url = testUrl ?? string.Empty,
                timeout_ms = timeoutMs
            },
            ct);

    public Task<NodeCountActionResponse> SortNodesAsync(string by = "real_delay", string? subscriptionId = null, CancellationToken ct = default)
        => SendAsync<NodeCountActionResponse>(
            HttpMethod.Post,
            "api/v1/nodes/sort",
            new { by, subscription_id = subscriptionId ?? string.Empty },
            ct);

    public Task<NodeCountActionResponse> DeduplicateNodesAsync(CancellationToken ct = default)
        => SendAsync<NodeCountActionResponse>(HttpMethod.Post, "api/v1/nodes/deduplicate", new { }, ct);

    public Task<NodeCountActionResponse> PruneDeadNodesAsync(string? subscriptionId = null, CancellationToken ct = default)
        => SendAsync<NodeCountActionResponse>(
            HttpMethod.Post,
            "api/v1/nodes/prune-dead",
            new { subscription_id = subscriptionId ?? string.Empty },
            ct);

    public Task<ExportNodeUriResponse> ExportNodeUriAsync(string idOrTag, CancellationToken ct = default)
        => SendAsync<ExportNodeUriResponse>(HttpMethod.Get, $"api/v1/nodes/{Uri.EscapeDataString(idOrTag)}/uri", null, ct);

    public Task<UpdateSubscriptionResponse> UpdateSubscriptionAsync(string subscriptionId, CancellationToken ct = default)
        => SendAsync<UpdateSubscriptionResponse>(
            HttpMethod.Post,
            $"api/v1/subscriptions/{Uri.EscapeDataString(subscriptionId)}/update",
            new { },
            ct);

    public Task<UpdateAllSubscriptionsResponse> UpdateAllSubscriptionsAsync(CancellationToken ct = default)
        => SendAsync<UpdateAllSubscriptionsResponse>(HttpMethod.Post, "api/v1/subscriptions/update-all", new { }, ct);

    public Task<DeleteSubscriptionResponse> DeleteSubscriptionAsync(string subscriptionId, CancellationToken ct = default)
        => SendAsync<DeleteSubscriptionResponse>(
            HttpMethod.Delete,
            $"api/v1/subscriptions/{Uri.EscapeDataString(subscriptionId)}",
            null,
            ct);

    public Task<RoutingModeResponse> SetRoutingModeAsync(string routingMode, CancellationToken ct = default)
        => SendAsync<RoutingModeResponse>(
            HttpMethod.Put,
            "api/v1/routing/mode",
            new { routing_mode = routingMode },
            ct);

    public Task<ExitIPCheckResult> CheckExitIPAsync(CancellationToken ct = default)
        => SendAsync<ExitIPCheckResult>(HttpMethod.Get, "api/v1/system/ip-check", null, ct);

    public Task<ActiveDelayResult> GetActiveDelayAsync(string? testUrl = null, CancellationToken ct = default)
        => SendAsync<ActiveDelayResult>(
            HttpMethod.Get,
            string.IsNullOrWhiteSpace(testUrl)
                ? "api/v1/system/active-delay"
                : $"api/v1/system/active-delay?url={Uri.EscapeDataString(testUrl)}",
            null,
            ct);

    public Task<LogsResponse> GetLogsAsync(int limit = 150, CancellationToken ct = default)
        => SendAsync<LogsResponse>(HttpMethod.Get, $"api/v1/logs?limit={limit}", null, ct);

    public Task<JsonElement> ClearLogsAsync(CancellationToken ct = default)
        => SendAsync<JsonElement>(HttpMethod.Delete, "api/v1/logs", null, ct);

    public Task<ConnectionsResponse> GetConnectionsAsync(CancellationToken ct = default)
        => SendAsync<ConnectionsResponse>(HttpMethod.Get, "api/v1/connections", null, ct);

    public Task<WarpRegisterResponse> RegisterWarpAsync(CancellationToken ct = default)
        => SendAsync<WarpRegisterResponse>(HttpMethod.Post, "api/v1/warp/register", null, ct);

    public Task<WarpScanResponse> ScanWarpEndpointsAsync(int maxCandidates = 20, bool applyBest = true, CancellationToken ct = default)
        => SendAsync<WarpScanResponse>(
            HttpMethod.Post,
            "api/v1/warp/scan",
            new { max_candidates = maxCandidates, apply_best = applyBest },
            ct);

    public Task<SetShieldsLevelResponse> SetShieldsLevelAsync(string level, bool? blockQuicForAds = null, CancellationToken ct = default)
        => SendAsync<SetShieldsLevelResponse>(
            HttpMethod.Put,
            "api/v1/shields/level",
            new { level, block_quic_for_ads = blockQuicForAds },
            ct);

    public Task<ShieldsStatsSnapshot> GetShieldsStatsAsync(CancellationToken ct = default)
        => SendAsync<ShieldsStatsSnapshot>(HttpMethod.Get, "api/v1/shields/stats", null, ct);

    public Task<ShieldsUpdateSummary> UpdateShieldsListsAsync(CancellationToken ct = default)
        => SendAsync<ShieldsUpdateSummary>(HttpMethod.Post, "api/v1/shields/update", new { }, ct);

    public Task<RuleMatchResult> TestRuleMatchAsync(RuleMatchQuery query, CancellationToken ct = default)
        => SendAsync<RuleMatchResult>(HttpMethod.Post, "api/v1/routing/test", query, ct);

    public Task<SystemStatusResponse> GetSystemStatusAsync(CancellationToken ct = default)
        => SendAsync<SystemStatusResponse>(HttpMethod.Get, "api/v1/system/status", null, ct);

    public Task<SetTunResponse> SetTunAsync(bool enabled, bool? strictRoute = null, bool? preventDnsLeak = null, CancellationToken ct = default)
        => SendAsync<SetTunResponse>(
            HttpMethod.Put,
            "api/v1/system/tun",
            new { enabled, strict_route = strictRoute, prevent_dns_leak = preventDnsLeak },
            ct);

    public Task<SetSystemProxyResponse> SetSystemProxyAsync(bool enabled, CancellationToken ct = default)
        => SendAsync<SetSystemProxyResponse>(
            HttpMethod.Put,
            "api/v1/system/proxy",
            new { set_system_proxy = enabled },
            ct);

    public Task<NetworkRecoveryEventDto> ResetNetworkAsync(CancellationToken ct = default)
        => SendAsync<NetworkRecoveryEventDto>(HttpMethod.Post, "api/v1/system/reset-network", null, ct);

    public Task<ClearCacheResponse> ClearCacheAsync(CancellationToken ct = default)
        => SendAsync<ClearCacheResponse>(HttpMethod.Post, "api/v1/system/clear-cache", new { }, ct);

    public Task<UpdateInfoResponse> CheckUpdateAsync(string platform = "windows", string? currentVersion = null, CancellationToken ct = default)
    {
        var qs = $"api/v1/system/update-check?platform={Uri.EscapeDataString(platform)}";
        if (!string.IsNullOrWhiteSpace(currentVersion))
        {
            qs += $"&current={Uri.EscapeDataString(currentVersion)}";
        }
        return SendAsync<UpdateInfoResponse>(HttpMethod.Get, qs, null, ct);
    }

    private async Task<T> SendAsync<T>(HttpMethod method, string relativeUrl, object? body, CancellationToken ct)
    {
        using var req = new HttpRequestMessage(method, relativeUrl);
        if (body is not null)
        {
            var json = JsonSerializer.Serialize(body, VPangNConstants.JsonOptions);
            req.Content = new StringContent(json, Encoding.UTF8, "application/json");
        }

        using var resp = await _http.SendAsync(req, ct).ConfigureAwait(false);
        var raw = await resp.Content.ReadAsStringAsync(ct).ConfigureAwait(false);

        if (!resp.IsSuccessStatusCode)
        {
            if (resp.StatusCode == HttpStatusCode.UnprocessableEntity)
            {
                var val = JsonSerializer.Deserialize<ValidationResult>(raw, VPangNConstants.JsonOptions);
                var firstErr = val?.Errors.FirstOrDefault();
                var msg = firstErr is not null
                    ? $"{firstErr.Path}: {firstErr.Message}"
                    : "Configuration validation failed";
                throw new CoreApiException(resp.StatusCode, msg, val);
            }

            string errMsg = raw;
            try
            {
                using var doc = JsonDocument.Parse(raw);
                if (doc.RootElement.TryGetProperty("error", out var errEl))
                {
                    errMsg = errEl.GetString() ?? raw;
                }
            }
            catch
            {
                // Keep raw response string
            }
            throw new CoreApiException(resp.StatusCode, errMsg);
        }

        var result = JsonSerializer.Deserialize<T>(raw, VPangNConstants.JsonOptions);
        if (result is null)
        {
            throw new CoreApiException(resp.StatusCode, $"Empty response body for {method} {relativeUrl}");
        }
        return result;
    }

    public void Dispose()
    {
        if (_ownsHttpClient)
        {
            _http.Dispose();
        }
    }
}
