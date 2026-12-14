using System.Diagnostics;
using System.Net;
using System.Net.Sockets;
using System.Security.Cryptography;
using System.Text.Json;
using System.Text.Json.Serialization;

namespace VPangN.CoreClient.Services;

/// <summary>
/// Manages local vpangn-core.exe daemon lifecycle for user-mode desktop sessions:
///  - Re-attaches cleanly to an already-running vpangn-core.exe if one is alive for this DataDir
///    (prevents "cache-file: timeout" and UI/VPN state desync after restarts!).
///  - Passes -parent-pid so vpangn-core.exe auto-disconnects VPN and restores Windows System Proxy
///    if VPangN.App.exe crashes unexpectedly while DisconnectOnExit is enabled.
///  - Supports configurable DisconnectOnExit (either clean tear-down or leave-VPN-running detach).
/// </summary>
public sealed class CoreProcessManager : IDisposable
{
    private sealed class RuntimeLockInfo
    {
        [JsonPropertyName("pid")] public int Pid { get; set; }
        [JsonPropertyName("base_url")] public string BaseUrl { get; set; } = string.Empty;
        [JsonPropertyName("token")] public string Token { get; set; } = string.Empty;
        [JsonPropertyName("started_at")] public string StartedAt { get; set; } = string.Empty;
    }

    private Process? _process;
    private int _attachedPid;

    public string BaseUrl { get; private set; } = string.Empty;
    public string AuthToken { get; private set; } = string.Empty;
    public string DataDir { get; }
    public bool IsReattached { get; private set; }
    public bool IsRunning => (_process is { HasExited: false }) || IsPidAlive(_attachedPid);

    private string RuntimeLockPath => Path.Combine(DataDir, "core_runtime.json");

    public CoreProcessManager(string? dataDir = null)
    {
        DataDir = dataDir ?? GetDefaultDataDir();
    }

    public static string GetDefaultDataDir() =>
        Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData), "VPangN");

    public async Task<(string BaseUrl, string AuthToken)> StartAsync(
        string? explicitCoreExePath = null,
        int port = 0,
        CancellationToken ct = default)
    {
        if (IsRunning && !string.IsNullOrEmpty(BaseUrl))
        {
            return (BaseUrl, AuthToken);
        }

        Directory.CreateDirectory(DataDir);

        // Step 1: Check whether a healthy vpangn-core.exe is already running for this DataDir!
        // Re-attaching keeps exact UI <-> VPN sync (never falsely showing "未連線" while VPN is active)
        // and completely eliminates bbolt cache.db lock timeouts from duplicate cores.
        if (port <= 0 && await TryReattachExistingAsync(ct).ConfigureAwait(false))
        {
            return (BaseUrl, AuthToken);
        }

        var exePath = ResolveCoreExecutable(explicitCoreExePath);
        if (!File.Exists(exePath))
        {
            throw new FileNotFoundException($"vpangn-core.exe not found at {exePath}", exePath);
        }

        if (port <= 0)
        {
            port = AllocateFreeLoopbackPort();
        }

        AuthToken = Convert.ToHexString(RandomNumberGenerator.GetBytes(24));
        var listenAddr = $"127.0.0.1:{port}";
        BaseUrl = $"http://{listenAddr}";
        IsReattached = false;

        var dpapiFlag = OperatingSystem.IsWindows() ? " -dpapi" : string.Empty;
        var parentPidFlag = OperatingSystem.IsWindows() ? $" -parent-pid {Environment.ProcessId}" : string.Empty;
        var psi = new ProcessStartInfo
        {
            FileName = exePath,
            Arguments = $"-data-dir \"{DataDir}\" -listen \"{listenAddr}\" -token \"{AuthToken}\"{dpapiFlag}{parentPidFlag}",
            UseShellExecute = false,
            CreateNoWindow = true,
            RedirectStandardOutput = true,
            RedirectStandardError = true
        };

        _process = Process.Start(psi) ?? throw new InvalidOperationException("Failed to start vpangn-core.exe");
        _attachedPid = _process.Id;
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
                    WriteRuntimeLock(_process.Id, BaseUrl, AuthToken);
                    return (BaseUrl, AuthToken);
                }
            }
            catch (Exception ex)
            {
                lastErr = ex;
            }
            await Task.Delay(120, ct).ConfigureAwait(false);
        }

        Stop(disconnectVpn: true);
        throw new TimeoutException($"Timed out waiting for vpangn-core.exe health check: {lastErr?.Message}");
    }

    public const string ExpectedCoreVersion = "1.4.0";

    private async Task<bool> TryReattachExistingAsync(CancellationToken ct)
    {
        if (!File.Exists(RuntimeLockPath)) return false;
        RuntimeLockInfo? info;
        try
        {
            var raw = await File.ReadAllTextAsync(RuntimeLockPath, ct).ConfigureAwait(false);
            info = JsonSerializer.Deserialize<RuntimeLockInfo>(raw);
        }
        catch
        {
            TryDeleteFile(RuntimeLockPath);
            return false;
        }

        if (info is null || info.Pid <= 0 || string.IsNullOrWhiteSpace(info.BaseUrl))
        {
            TryDeleteFile(RuntimeLockPath);
            return false;
        }

        if (!IsCoreProcessAlive(info.Pid))
        {
            TryDeleteFile(RuntimeLockPath);
            return false;
        }

        try
        {
            using var probeCts = CancellationTokenSource.CreateLinkedTokenSource(ct);
            probeCts.CancelAfter(TimeSpan.FromSeconds(2));
            using var client = new CoreApiClient(info.BaseUrl, info.Token);
            var health = await client.GetHealthAsync(probeCts.Token).ConfigureAwait(false);
            if (string.Equals(health.Status, "ok", StringComparison.OrdinalIgnoreCase))
            {
                // If an older core binary is lingering while disconnected (e.g. right after an upgrade),
                // gracefully replace it with the freshly bundled vpangn-core.exe!
                if (!string.Equals(health.Version, ExpectedCoreVersion, StringComparison.OrdinalIgnoreCase))
                {
                    var st = await client.GetStatusAsync(probeCts.Token).ConfigureAwait(false);
                    if (!st.Engine.Running)
                    {
                        TryKillPid(info.Pid);
                        TryDeleteFile(RuntimeLockPath);
                        return false;
                    }
                }
                BaseUrl = info.BaseUrl;
                AuthToken = info.Token;
                _attachedPid = info.Pid;
                IsReattached = true;
                return true;
            }
        }
        catch
        {
            // Process is alive but unresponsive/zombie — terminate it cleanly so fresh start owns cache.db
            TryKillPid(info.Pid);
        }

        TryDeleteFile(RuntimeLockPath);
        return false;
    }

    public void Stop(bool disconnectVpn = true)
    {
        if (!disconnectVpn)
        {
            // User explicitly chose "Keep VPN running after app exits": detach cleanly without killing core
            _process?.Dispose();
            _process = null;
            _attachedPid = 0;
            return;
        }

        var pidToStop = _process is { HasExited: false } ? _process.Id : _attachedPid;

        try
        {
            if (!string.IsNullOrEmpty(BaseUrl) && pidToStop > 0 && IsCoreProcessAlive(pidToStop))
            {
                // Best-effort graceful disconnect so sing-box releases WinTUN, cache.db & system proxy cleanly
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

            if (_process is not null)
            {
                if (!_process.HasExited)
                {
                    _process.Kill(entireProcessTree: true);
                    _process.WaitForExit(3000);
                }
            }
            else if (pidToStop > 0 && IsCoreProcessAlive(pidToStop))
            {
                TryKillPid(pidToStop);
            }
        }
        catch
        {
            // Ignore shutdown races
        }
        finally
        {
            _process?.Dispose();
            _process = null;
            _attachedPid = 0;
            TryDeleteFile(RuntimeLockPath);
        }
    }

    /// <summary>
    /// Emergency local cleanup invoked when core is hung/crashed or user taps "清除快取與修復連線異常":
    /// restores Windows System Proxy, kills any orphaned vpangn-core.exe tracked in core_runtime.json,
    /// and wipes stale cache*.db* lock files.
    /// </summary>
    public static (int RemovedFiles, long FreedBytes) EmergencyResetLocalState(string? dataDir = null)
    {
        var dir = dataDir ?? GetDefaultDataDir();
        if (OperatingSystem.IsWindows())
        {
            try { WindowsSystemProxy.Clear(); } catch { }
        }

        var lockPath = Path.Combine(dir, "core_runtime.json");
        if (File.Exists(lockPath))
        {
            try
            {
                var info = JsonSerializer.Deserialize<RuntimeLockInfo>(File.ReadAllText(lockPath));
                if (info is not null && info.Pid > 0 && IsCoreProcessAlive(info.Pid))
                {
                    TryKillPid(info.Pid);
                }
            }
            catch { }
            TryDeleteFile(lockPath);
        }

        int removed = 0;
        long freed = 0;
        if (Directory.Exists(dir))
        {
            foreach (var file in Directory.EnumerateFiles(dir, "cache*.db*"))
            {
                try
                {
                    var len = new FileInfo(file).Length;
                    File.Delete(file);
                    removed++;
                    freed += len;
                }
                catch { }
            }
            var shieldsDir = Path.Combine(dir, "shields");
            if (Directory.Exists(shieldsDir))
            {
                foreach (var file in Directory.EnumerateFiles(shieldsDir, "*.srs"))
                {
                    try
                    {
                        var len = new FileInfo(file).Length;
                        File.Delete(file);
                        removed++;
                        freed += len;
                    }
                    catch { }
                }
                TryDeleteFile(Path.Combine(shieldsDir, "seed_version.txt"));
            }
        }
        return (removed, freed);
    }

    private void WriteRuntimeLock(int pid, string baseUrl, string token)
    {
        try
        {
            var info = new RuntimeLockInfo
            {
                Pid = pid,
                BaseUrl = baseUrl,
                Token = token,
                StartedAt = DateTime.UtcNow.ToString("O")
            };
            File.WriteAllText(RuntimeLockPath, JsonSerializer.Serialize(info));
        }
        catch { }
    }

    private static bool IsPidAlive(int pid) => pid > 0 && IsCoreProcessAlive(pid);

    private static bool IsCoreProcessAlive(int pid)
    {
        if (pid <= 0) return false;
        try
        {
            using var p = Process.GetProcessById(pid);
            if (p.HasExited) return false;
            return p.ProcessName.Contains("vpangn-core", StringComparison.OrdinalIgnoreCase);
        }
        catch
        {
            return false;
        }
    }

    private static void TryKillPid(int pid)
    {
        try
        {
            using var p = Process.GetProcessById(pid);
            if (!p.HasExited && p.ProcessName.Contains("vpangn-core", StringComparison.OrdinalIgnoreCase))
            {
                p.Kill(entireProcessTree: true);
                p.WaitForExit(3000);
            }
        }
        catch { }
    }

    private static void TryDeleteFile(string path)
    {
        try
        {
            if (File.Exists(path)) File.Delete(path);
        }
        catch { }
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
        Stop(disconnectVpn: true);
    }
}
