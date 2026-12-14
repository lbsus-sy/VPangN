namespace VPangN.CoreClient.Services;

public enum CoreTransportMode
{
    Disconnected,
    NamedPipeService,
    LocalUserProcess
}

/// <summary>
/// Dual-transport connection coordinator:
/// 1) Prefers elevated Windows Service over Named Pipe (\\.\pipe\vpangn-core) with zero TCP exposure.
/// 2) Seamlessly falls back to Phase 2 user-mode vpangn-core.exe child process when service is not installed/running.
/// </summary>
public sealed class CoreConnectionCoordinator : IAsyncDisposable
{
    private readonly string _pipeName;
    private readonly string? _dataDir;
    private readonly string? _explicitCoreExePath;
    private readonly string _pipeAuthToken;

    private CoreProcessManager? _fallbackProcess;

    public CoreTransportMode TransportMode { get; private set; } = CoreTransportMode.Disconnected;
    public CoreApiClient? ApiClient { get; private set; }
    public CoreWebSocketClient? WebSocketClient { get; private set; }
    public string ActiveEndpointDisplay { get; private set; } = string.Empty;

    public CoreConnectionCoordinator(
        string pipeName = NamedPipeTransport.DefaultPipeName,
        string? dataDir = null,
        string? explicitCoreExePath = null,
        string pipeAuthToken = "")
    {
        _pipeName = NamedPipeTransport.NormalizeFullPipePath(pipeName);
        _dataDir = dataDir;
        _explicitCoreExePath = explicitCoreExePath;
        _pipeAuthToken = pipeAuthToken;
    }

    /// <summary>
    /// Attempts Named Pipe IPC first; falls back to spawning local vpangn-core.exe if allowUserModeFallback is true.
    /// </summary>
    public async Task<(CoreApiClient Api, CoreWebSocketClient Ws, CoreTransportMode Mode)> ConnectAsync(
        bool allowUserModeFallback = true,
        CancellationToken ct = default)
    {
        await DisconnectAsync().ConfigureAwait(false);

        // Step 1: Fast probe elevated Windows Service Named Pipe
        if (await ProbeNamedPipeAsync(ct).ConfigureAwait(false))
        {
            ApiClient = CoreApiClient.CreateForNamedPipe(_pipeName, _pipeAuthToken);
            WebSocketClient = CoreWebSocketClient.CreateForNamedPipe(_pipeName, _pipeAuthToken);
            TransportMode = CoreTransportMode.NamedPipeService;
            ActiveEndpointDisplay = _pipeName;
            return (ApiClient, WebSocketClient, TransportMode);
        }

        if (!allowUserModeFallback)
        {
            throw new InvalidOperationException($"VPangN Named Pipe 服務不可達：{_pipeName}");
        }

        // Step 2: Seamless fallback to user-mode vpangn-core.exe
        _fallbackProcess = new CoreProcessManager(_dataDir);
        var (baseUrl, token) = await _fallbackProcess.StartAsync(_explicitCoreExePath, ct: ct).ConfigureAwait(false);
        ApiClient = new CoreApiClient(baseUrl, token);
        WebSocketClient = new CoreWebSocketClient(baseUrl, token);
        TransportMode = CoreTransportMode.LocalUserProcess;
        ActiveEndpointDisplay = baseUrl;
        return (ApiClient, WebSocketClient, TransportMode);
    }

    public async Task<bool> ProbeNamedPipeAsync(CancellationToken ct = default)
    {
        if (!OperatingSystem.IsWindows()) return false;
        try
        {
            using var probeCts = CancellationTokenSource.CreateLinkedTokenSource(ct);
            probeCts.CancelAfter(TimeSpan.FromMilliseconds(750));
            using var probeClient = CoreApiClient.CreateForNamedPipe(
                _pipeName,
                _pipeAuthToken,
                timeout: TimeSpan.FromMilliseconds(750),
                connectTimeoutMs: 500);
            var health = await probeClient.GetHealthAsync(probeCts.Token).ConfigureAwait(false);
            return string.Equals(health.Status, "ok", StringComparison.OrdinalIgnoreCase);
        }
        catch
        {
            return false;
        }
    }

    public async Task DisconnectAsync()
    {
        // When exiting a local user-mode core session (not the persistent elevated Windows Service),
        // gracefully disconnect sing-box first so Windows System Proxy settings are cleanly restored
        // before terminating the child process.
        if (TransportMode == CoreTransportMode.LocalUserProcess && ApiClient is not null)
        {
            try
            {
                using var stopCts = new CancellationTokenSource(TimeSpan.FromSeconds(3));
                await ApiClient.DisconnectAsync(stopCts.Token).ConfigureAwait(false);
            }
            catch
            {
                // Best-effort graceful disconnect
            }
        }

        if (WebSocketClient is not null)
        {
            await WebSocketClient.DisposeAsync().ConfigureAwait(false);
            WebSocketClient = null;
        }
        ApiClient?.Dispose();
        ApiClient = null;

        if (_fallbackProcess is not null)
        {
            _fallbackProcess.Stop();
            _fallbackProcess.Dispose();
            _fallbackProcess = null;
        }
        TransportMode = CoreTransportMode.Disconnected;
        ActiveEndpointDisplay = string.Empty;
    }

    public async ValueTask DisposeAsync()
    {
        await DisconnectAsync().ConfigureAwait(false);
    }
}
