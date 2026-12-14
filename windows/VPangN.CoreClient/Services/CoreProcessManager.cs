using System.Diagnostics;
using System.Net;
using System.Net.Sockets;
using System.Security.Cryptography;

namespace VPangN.CoreClient.Services;

/// <summary>
/// Manages local vpangn-core.exe daemon lifecycle for Phase 2 standalone UI sessions.
/// In Phase 3, this cleanly delegates to the elevated Windows Service over Named Pipe IPC.
/// </summary>
public sealed class CoreProcessManager : IDisposable
{
    private Process? _process;

    public string BaseUrl { get; private set; } = string.Empty;
    public string AuthToken { get; private set; } = string.Empty;
    public string DataDir { get; }
    public bool IsRunning => _process is { HasExited: false };

    public CoreProcessManager(string? dataDir = null)
    {
        DataDir = dataDir ?? Path.Combine(
            Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),
            "VPangN");
    }

    public async Task<(string BaseUrl, string AuthToken)> StartAsync(
        string? explicitCoreExePath = null,
        int port = 0,
        CancellationToken ct = default)
    {
        if (IsRunning && !string.IsNullOrEmpty(BaseUrl))
        {
            return (BaseUrl, AuthToken);
        }

        var exePath = ResolveCoreExecutable(explicitCoreExePath);
        if (!File.Exists(exePath))
        {
            throw new FileNotFoundException($"vpangn-core.exe not found at {exePath}", exePath);
        }

        Directory.CreateDirectory(DataDir);
        if (port <= 0)
        {
            port = AllocateFreeLoopbackPort();
        }

        AuthToken = Convert.ToHexString(RandomNumberGenerator.GetBytes(24));
        var listenAddr = $"127.0.0.1:{port}";
        BaseUrl = $"http://{listenAddr}";

        var dpapiFlag = OperatingSystem.IsWindows() ? " -dpapi" : string.Empty;
        var psi = new ProcessStartInfo
        {
            FileName = exePath,
            Arguments = $"-data-dir \"{DataDir}\" -listen \"{listenAddr}\" -token \"{AuthToken}\"{dpapiFlag}",
            UseShellExecute = false,
            CreateNoWindow = true,
            RedirectStandardOutput = true,
            RedirectStandardError = true
        };

        _process = Process.Start(psi) ?? throw new InvalidOperationException("Failed to start vpangn-core.exe");
        _process.BeginOutputReadLine();
        _process.BeginErrorReadLine();

        using var healthClient = new CoreApiClient(BaseUrl, AuthToken);
        var deadline = DateTime.UtcNow.AddSeconds(10);
        Exception? lastErr = null;
        while (DateTime.UtcNow < deadline && !ct.IsCancellationRequested)
        {
            if (_process.HasExited)
            {
                throw new InvalidOperationException($"vpangn-core.exe exited prematurely with code {_process.ExitCode}");
            }
            try
            {
                var health = await healthClient.GetHealthAsync(ct).ConfigureAwait(false);
                if (health.Status == "ok")
                {
                    return (BaseUrl, AuthToken);
                }
            }
            catch (Exception ex)
            {
                lastErr = ex;
            }
            await Task.Delay(120, ct).ConfigureAwait(false);
        }

        Stop();
        throw new TimeoutException($"Timed out waiting for vpangn-core.exe health check: {lastErr?.Message}");
    }

    public void Stop()
    {
        if (_process is null) return;
        try
        {
            if (!_process.HasExited)
            {
                // Best-effort graceful disconnect so sing-box restores system proxy before process exit
                if (!string.IsNullOrEmpty(BaseUrl))
                {
                    try
                    {
                        using var client = new CoreApiClient(BaseUrl, AuthToken);
                        using var cts = new CancellationTokenSource(TimeSpan.FromSeconds(2));
                        client.DisconnectAsync(cts.Token).GetAwaiter().GetResult();
                    }
                    catch
                    {
                        // Ignore if already disconnected or unreachable
                    }
                }
                _process.Kill(entireProcessTree: true);
                _process.WaitForExit(3000);
            }
        }
        catch
        {
            // Ignore shutdown races
        }
        finally
        {
            _process.Dispose();
            _process = null;
        }
    }

    public static string ResolveCoreExecutable(string? explicitPath = null)
    {
        if (!string.IsNullOrWhiteSpace(explicitPath) && File.Exists(explicitPath))
        {
            return explicitPath;
        }

        var candidates = new[]
        {
            Path.Combine(AppContext.BaseDirectory, "CoreBin", "vpangn-core.exe"),
            Path.Combine(AppContext.BaseDirectory, "vpangn-core.exe"),
            Path.GetFullPath(Path.Combine(AppContext.BaseDirectory, "..", "..", "..", "..", "VPangN.App", "CoreBin", "vpangn-core.exe")),
            Path.GetFullPath(Path.Combine(AppContext.BaseDirectory, "..", "..", "..", "..", "..", "windows", "VPangN.App", "CoreBin", "vpangn-core.exe"))
        };

        foreach (var path in candidates)
        {
            if (File.Exists(path)) return path;
        }
        return candidates[0];
    }

    private static int AllocateFreeLoopbackPort()
    {
        using var listener = new TcpListener(IPAddress.Loopback, 0);
        listener.Start();
        var port = ((IPEndPoint)listener.LocalEndpoint).Port;
        listener.Stop();
        return port;
    }

    public void Dispose()
    {
        Stop();
    }
}
