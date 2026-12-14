using System.IO.Pipes;
using System.Net.Http.Headers;

namespace VPangN.CoreClient.Services;

/// <summary>
/// Provides HTTP and WebSocket transport over Windows Named Pipes (\\.\pipe\vpangn-core)
/// with zero TCP port exposure for elevated VPangNCoreService IPC.
/// </summary>
public static class NamedPipeTransport
{
    public const string DefaultPipeName = @"\\.\pipe\vpangn-core";
    public const string VirtualPipeBaseUrl = "http://vpangn.pipe/";

    /// <summary>
    /// Converts either "\\.\pipe\vpangn-core" or "vpangn-core" into the bare pipe name expected by NamedPipeClientStream.
    /// </summary>
    public static string NormalizePipeShortName(string? pipeName)
    {
        var raw = string.IsNullOrWhiteSpace(pipeName) ? DefaultPipeName : pipeName.Trim();
        const string prefix = @"\\.\pipe\";
        if (raw.StartsWith(prefix, StringComparison.OrdinalIgnoreCase))
        {
            return raw[prefix.Length..];
        }
        return raw.TrimStart('\\');
    }

    public static string NormalizeFullPipePath(string? pipeName)
    {
        return @"\\.\pipe\" + NormalizePipeShortName(pipeName);
    }

    /// <summary>
    /// Creates a SocketsHttpHandler tunneling HTTP/1.1 & WebSocket upgrade requests directly over a Windows Named Pipe.
    /// Note: Intentionally omits PipeOptions.CurrentUserOnly so standard-user UI can connect to LocalSystem VPangNCoreService.
    /// </summary>
    public static SocketsHttpHandler CreatePipeHandler(string pipeName, int connectTimeoutMs = 3000)
    {
        var shortName = NormalizePipeShortName(pipeName);
        return new SocketsHttpHandler
        {
            ConnectCallback = async (_, ct) =>
            {
                var pipe = new NamedPipeClientStream(
                    serverName: ".",
                    pipeName: shortName,
                    direction: PipeDirection.InOut,
                    options: PipeOptions.Asynchronous);

                using var timeoutCts = CancellationTokenSource.CreateLinkedTokenSource(ct);
                timeoutCts.CancelAfter(connectTimeoutMs);
                try
                {
                    await pipe.ConnectAsync(timeoutCts.Token).ConfigureAwait(false);
                    return pipe;
                }
                catch
                {
                    await pipe.DisposeAsync().ConfigureAwait(false);
                    throw;
                }
            },
            PooledConnectionLifetime = TimeSpan.FromMinutes(2),
            PooledConnectionIdleTimeout = TimeSpan.FromSeconds(30)
        };
    }

    public static HttpClient CreatePipeHttpClient(string pipeName, string authToken = "", TimeSpan? timeout = null, int connectTimeoutMs = 3000)
    {
        var handler = CreatePipeHandler(pipeName, connectTimeoutMs);
        var client = new HttpClient(handler, disposeHandler: true)
        {
            BaseAddress = new Uri(VirtualPipeBaseUrl),
            Timeout = timeout ?? TimeSpan.FromSeconds(25)
        };
        if (!string.IsNullOrEmpty(authToken))
        {
            client.DefaultRequestHeaders.Authorization = new AuthenticationHeaderValue("Bearer", authToken);
        }
        return client;
    }

    public static HttpMessageInvoker CreatePipeInvoker(string pipeName, int connectTimeoutMs = 3000)
    {
        return new HttpMessageInvoker(CreatePipeHandler(pipeName, connectTimeoutMs), disposeHandler: true);
    }
}
