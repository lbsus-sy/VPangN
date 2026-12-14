using System.Net;
using System.Net.WebSockets;
using System.Text;
using System.Text.Json;
using VPangN.CoreClient.Models;

namespace VPangN.CoreClient.Services;

/// <summary>
/// Auto-reconnecting WebSocket telemetry client consuming /api/v1/ws/events over HTTP TCP or Windows Named Pipe.
/// Streams snapshot, status, 1s traffic rates, Shields ad-block micro-pulses, and network recovery events.
/// </summary>
public sealed class CoreWebSocketClient : IAsyncDisposable
{
    private readonly Uri _wsUri;
    private readonly string _authToken;
    private readonly string? _pipeName;
    private CancellationTokenSource? _cts;
    private Task? _loopTask;

    public event Action<bool>? ConnectionStateChanged;
    public event Action<StatusEnvelope>? SnapshotReceived;
    public event Action<EngineStatus>? StatusReceived;
    public event Action<TrafficStats>? TrafficReceived;
    public event Action<BlockedEvent, ShieldsStatsSnapshot>? ShieldsPulseReceived;
    public event Action<NetworkRecoveryEventDto>? NetworkRecoveryReceived;
    public event Action<LogEntryDto>? LogReceived;
    public event Action<ShieldsUpdateSummary>? ShieldsUpdatedReceived;

    public CoreWebSocketClient(string baseHttpUrl, string authToken = "", string? pipeName = null)
    {
        _authToken = authToken;
        _pipeName = string.IsNullOrWhiteSpace(pipeName) ? null : NamedPipeTransport.NormalizeFullPipePath(pipeName);

        var httpUri = new Uri(baseHttpUrl.TrimEnd('/') + "/");
        var scheme = httpUri.Scheme == "https" ? "wss" : "ws";
        var builder = new UriBuilder(httpUri)
        {
            Scheme = scheme,
            Path = "/api/v1/ws/events",
            Query = string.IsNullOrEmpty(authToken) ? "" : $"token={Uri.EscapeDataString(authToken)}"
        };
        _wsUri = builder.Uri;
    }

    public static CoreWebSocketClient CreateForNamedPipe(
        string pipeName = NamedPipeTransport.DefaultPipeName,
        string authToken = "")
    {
        return new CoreWebSocketClient(NamedPipeTransport.VirtualPipeBaseUrl, authToken, pipeName);
    }

    public void Start()
    {
        if (_cts is not null) return;
        _cts = new CancellationTokenSource();
        _loopTask = Task.Run(() => RunLoopAsync(_cts.Token));
    }

    public async Task StopAsync()
    {
        if (_cts is null) return;
        await _cts.CancelAsync().ConfigureAwait(false);
        if (_loopTask is not null)
        {
            try { await _loopTask.ConfigureAwait(false); } catch { /* expected on shutdown */ }
        }
        _cts.Dispose();
        _cts = null;
        _loopTask = null;
    }

    private async Task RunLoopAsync(CancellationToken ct)
    {
        while (!ct.IsCancellationRequested)
        {
            using var ws = new ClientWebSocket();
            HttpMessageInvoker? pipeInvoker = null;
            try
            {
                if (!string.IsNullOrEmpty(_authToken))
                {
                    ws.Options.SetRequestHeader("Authorization", $"Bearer {_authToken}");
                }

                if (_pipeName is not null)
                {
                    ws.Options.HttpVersion = HttpVersion.Version11;
                    ws.Options.HttpVersionPolicy = HttpVersionPolicy.RequestVersionExact;
                    pipeInvoker = NamedPipeTransport.CreatePipeInvoker(_pipeName);
                    await ws.ConnectAsync(_wsUri, pipeInvoker, ct).ConfigureAwait(false);
                }
                else
                {
                    await ws.ConnectAsync(_wsUri, ct).ConfigureAwait(false);
                }
                ConnectionStateChanged?.Invoke(true);

                var buffer = new byte[16 * 1024];
                using var ms = new MemoryStream();

                while (ws.State == WebSocketState.Open && !ct.IsCancellationRequested)
                {
                    ms.SetLength(0);
                    WebSocketReceiveResult result;
                    do
                    {
                        result = await ws.ReceiveAsync(new ArraySegment<byte>(buffer), ct).ConfigureAwait(false);
                        if (result.MessageType == WebSocketMessageType.Close)
                        {
                            break;
                        }
                        ms.Write(buffer, 0, result.Count);
                    } while (!result.EndOfMessage);

                    if (result.MessageType == WebSocketMessageType.Close)
                    {
                        break;
                    }
                    if (ms.Length > 0)
                    {
                        DispatchMessage(Encoding.UTF8.GetString(ms.GetBuffer(), 0, (int)ms.Length));
                    }
                }
            }
            catch (OperationCanceledException)
            {
                break;
            }
            catch
            {
                // Transient disconnect; retry with short backoff
            }
            finally
            {
                pipeInvoker?.Dispose();
                ConnectionStateChanged?.Invoke(false);
            }

            try
            {
                await Task.Delay(TimeSpan.FromSeconds(1.5), ct).ConfigureAwait(false);
            }
            catch (OperationCanceledException)
            {
                break;
            }
        }
    }

    private void DispatchMessage(string json)
    {
        try
        {
            var env = JsonSerializer.Deserialize<WsEventEnvelope>(json, VPangNConstants.JsonOptions);
            if (env is null) return;

            switch (env.Type)
            {
                case "snapshot":
                    var snap = env.Data.Deserialize<StatusEnvelope>(VPangNConstants.JsonOptions);
                    if (snap is not null) SnapshotReceived?.Invoke(snap);
                    break;
                case "status":
                    var status = env.Data.Deserialize<EngineStatus>(VPangNConstants.JsonOptions);
                    if (status is not null) StatusReceived?.Invoke(status);
                    break;
                case "traffic":
                    var traffic = env.Data.Deserialize<TrafficStats>(VPangNConstants.JsonOptions);
                    if (traffic is not null) TrafficReceived?.Invoke(traffic);
                    break;
                case "shields_pulse":
                    var pulse = env.Data.Deserialize<ShieldsPulsePayload>(VPangNConstants.JsonOptions);
                    if (pulse is not null) ShieldsPulseReceived?.Invoke(pulse.Event, pulse.Stats);
                    break;
                case "network_recovery":
                    var recovery = env.Data.Deserialize<NetworkRecoveryEventDto>(VPangNConstants.JsonOptions);
                    if (recovery is not null) NetworkRecoveryReceived?.Invoke(recovery);
                    break;
                case "log":
                    var logEntry = env.Data.Deserialize<LogEntryDto>(VPangNConstants.JsonOptions);
                    if (logEntry is not null) LogReceived?.Invoke(logEntry);
                    break;
                case "shields_updated":
                    var shieldsUpd = env.Data.Deserialize<ShieldsUpdateSummary>(VPangNConstants.JsonOptions);
                    if (shieldsUpd is not null) ShieldsUpdatedReceived?.Invoke(shieldsUpd);
                    break;
            }
        }
        catch
        {
            // Ignore malformed telemetry frames
        }
    }

    public async ValueTask DisposeAsync()
    {
        await StopAsync().ConfigureAwait(false);
    }
}
