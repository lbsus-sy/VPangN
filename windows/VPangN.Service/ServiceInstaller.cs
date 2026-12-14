using System.Diagnostics;
using System.Runtime.InteropServices;
using System.Security.Principal;

namespace VPangN.Service;

public sealed record ServiceStatusSnapshot(
    string ServiceName,
    bool Installed,
    string State,
    bool IsRunning,
    bool IsProcessElevated,
    string? Error = null);

public sealed record ServiceOperationResult(
    bool Success,
    string Action,
    string Message,
    int ExitCode,
    ServiceStatusSnapshot Status);

/// <summary>
/// Manages Windows SCM lifecycle for VPangNCoreService (LocalSystem, DelayedAutoStart, failure auto-restart).
/// </summary>
public static class ServiceInstaller
{
    public const string ServiceName = "VPangNCoreService";
    public const string DisplayName = "VPangN（唯鵬鵬）Core & WinTUN Service";
    public const string ServiceDescription =
        "VPangN（唯鵬鵬）背景提權核心服務：管理 WinTUN 全域通道、零洩漏 DNS 劫持與斷網自動重連，並透過 Windows Named Pipe 提供一般權限桌面介面安全控制。";
    public const string DefaultPipeName = @"\\.\pipe\vpangn-core";

    public static bool IsCurrentProcessElevated()
    {
        if (!OperatingSystem.IsWindows()) return false;
        using var identity = WindowsIdentity.GetCurrent();
        var principal = new WindowsPrincipal(identity);
        return principal.IsInRole(WindowsBuiltInRole.Administrator);
    }

    public static string BuildServiceBinPath(string coreExePath, string dataDir, string pipeName = DefaultPipeName)
    {
        var fullCore = Path.GetFullPath(coreExePath);
        var fullData = Path.GetFullPath(dataDir);
        return $"\\\"{fullCore}\\\" -service -pipe {pipeName} -dpapi -data-dir \\\"{fullData}\\\"";
    }

    public static ServiceStatusSnapshot QueryStatus(string serviceName = ServiceName)
    {
        bool elevated = IsCurrentProcessElevated();
        if (!OperatingSystem.IsWindows())
        {
            return new ServiceStatusSnapshot(serviceName, false, "UnsupportedOS", false, false);
        }

        IntPtr scm = OpenSCManagerW(null, null, ScManagerConnect);
        if (scm == IntPtr.Zero)
        {
            return new ServiceStatusSnapshot(serviceName, false, "Unknown", false, elevated,
                $"OpenSCManager failed (Win32 {Marshal.GetLastWin32Error()})");
        }

        try
        {
            IntPtr svc = OpenServiceW(scm, serviceName, ServiceQueryStatus);
            if (svc == IntPtr.Zero)
            {
                int err = Marshal.GetLastWin32Error();
                if (err == ErrorServiceDoesNotExist)
                {
                    return new ServiceStatusSnapshot(serviceName, false, "NotInstalled", false, elevated);
                }
                return new ServiceStatusSnapshot(serviceName, false, "Unknown", false, elevated,
                    $"OpenService failed (Win32 {err})");
            }

            try
            {
                if (!QueryServiceStatus(svc, out var status))
                {
                    return new ServiceStatusSnapshot(serviceName, true, "Unknown", false, elevated,
                        $"QueryServiceStatus failed (Win32 {Marshal.GetLastWin32Error()})");
                }

                string stateName = status.dwCurrentState switch
                {
                    1 => "Stopped",
                    2 => "StartPending",
                    3 => "StopPending",
                    4 => "Running",
                    5 => "ContinuePending",
                    6 => "PausePending",
                    7 => "Paused",
                    _ => $"State({status.dwCurrentState})"
                };

                return new ServiceStatusSnapshot(serviceName, true, stateName, status.dwCurrentState == 4, elevated);
            }
            finally
            {
                CloseServiceHandle(svc);
            }
        }
        finally
        {
            CloseServiceHandle(scm);
        }
    }

    public static async Task<ServiceOperationResult> InstallAsync(
        string coreExePath,
        string? dataDir = null,
        string pipeName = DefaultPipeName,
        bool startAfterInstall = true)
    {
        if (!IsCurrentProcessElevated())
        {
            return new ServiceOperationResult(false, "install", "安裝背景系統服務需要系統管理員權限（UAC）。", 5, QueryStatus());
        }

        if (string.IsNullOrWhiteSpace(coreExePath) || !File.Exists(coreExePath))
        {
            return new ServiceOperationResult(false, "install", $"找不到核心執行檔：{coreExePath}", 2, QueryStatus());
        }

        var resolvedDataDir = string.IsNullOrWhiteSpace(dataDir)
            ? Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.CommonApplicationData), "VPangN")
            : dataDir;
        Directory.CreateDirectory(resolvedDataDir);

        var binPath = BuildServiceBinPath(coreExePath, resolvedDataDir, pipeName);
        var current = QueryStatus();

        if (current.Installed)
        {
            if (current.IsRunning)
            {
                await RunScAsync($"stop {ServiceName}").ConfigureAwait(false);
                await WaitForStateAsync(running: false, TimeSpan.FromSeconds(8)).ConfigureAwait(false);
            }
            var (cfgCode, cfgOut) = await RunScAsync(
                $"config {ServiceName} binPath= \"{binPath}\" start= delayed-auto DisplayName= \"{DisplayName}\"").ConfigureAwait(false);
            if (cfgCode != 0)
            {
                return new ServiceOperationResult(false, "install", $"更新服務設定失敗：{cfgOut}", cfgCode, QueryStatus());
            }
        }
        else
        {
            var (createCode, createOut) = await RunScAsync(
                $"create {ServiceName} binPath= \"{binPath}\" start= delayed-auto DisplayName= \"{DisplayName}\"").ConfigureAwait(false);
            if (createCode != 0)
            {
                return new ServiceOperationResult(false, "install", $"建立服務失敗：{createOut}", createCode, QueryStatus());
            }
        }

        await RunScAsync($"description {ServiceName} \"{ServiceDescription}\"").ConfigureAwait(false);
        await RunScAsync($"failure {ServiceName} reset= 86400 actions= restart/3000/restart/5000/restart/10000").ConfigureAwait(false);
        await RunScAsync($"failureflag {ServiceName} 1").ConfigureAwait(false);

        if (startAfterInstall)
        {
            return await StartAsync().ConfigureAwait(false);
        }

        return new ServiceOperationResult(true, "install", "VPangN 背景系統服務安裝完成。", 0, QueryStatus());
    }

    public static async Task<ServiceOperationResult> StartAsync()
    {
        if (!IsCurrentProcessElevated())
        {
            return new ServiceOperationResult(false, "start", "啟動背景系統服務需要系統管理員權限（UAC）。", 5, QueryStatus());
        }

        var cur = QueryStatus();
        if (!cur.Installed)
        {
            return new ServiceOperationResult(false, "start", "尚未安裝 VPangNCoreService，請先執行安裝。", 1060, cur);
        }
        if (cur.IsRunning)
        {
            return new ServiceOperationResult(true, "start", "VPangN 背景系統服務已在運行中。", 0, cur);
        }

        var (code, output) = await RunScAsync($"start {ServiceName}").ConfigureAwait(false);
        if (code != 0)
        {
            return new ServiceOperationResult(false, "start", $"啟動服務失敗：{output}", code, QueryStatus());
        }

        var ok = await WaitForStateAsync(running: true, TimeSpan.FromSeconds(10)).ConfigureAwait(false);
        var snap = QueryStatus();
        return new ServiceOperationResult(
            ok,
            "start",
            ok ? "VPangN 背景系統服務已啟動（WinTUN 與 Named Pipe 就緒）。" : $"服務啟動逾時，目前狀態：{snap.State}",
            ok ? 0 : 1,
            snap);
    }

    public static async Task<ServiceOperationResult> StopAsync()
    {
        if (!IsCurrentProcessElevated())
        {
            return new ServiceOperationResult(false, "stop", "停止背景系統服務需要系統管理員權限（UAC）。", 5, QueryStatus());
        }

        var cur = QueryStatus();
        if (!cur.Installed)
        {
            return new ServiceOperationResult(true, "stop", "服務尚未安裝。", 0, cur);
        }
        if (!cur.IsRunning)
        {
            return new ServiceOperationResult(true, "stop", "服務目前已停止。", 0, cur);
        }

        var (code, output) = await RunScAsync($"stop {ServiceName}").ConfigureAwait(false);
        if (code != 0)
        {
            return new ServiceOperationResult(false, "stop", $"停止服務失敗：{output}", code, QueryStatus());
        }

        await WaitForStateAsync(running: false, TimeSpan.FromSeconds(10)).ConfigureAwait(false);
        var snap = QueryStatus();
        return new ServiceOperationResult(!snap.IsRunning, "stop", "VPangN 背景系統服務已停止。", snap.IsRunning ? 1 : 0, snap);
    }

    public static async Task<ServiceOperationResult> UninstallAsync()
    {
        if (!IsCurrentProcessElevated())
        {
            return new ServiceOperationResult(false, "uninstall", "解除安裝背景系統服務需要系統管理員權限（UAC）。", 5, QueryStatus());
        }

        var cur = QueryStatus();
        if (!cur.Installed)
        {
            return new ServiceOperationResult(true, "uninstall", "服務尚未安裝，無需移除。", 0, cur);
        }

        if (cur.IsRunning)
        {
            await RunScAsync($"stop {ServiceName}").ConfigureAwait(false);
            await WaitForStateAsync(running: false, TimeSpan.FromSeconds(10)).ConfigureAwait(false);
        }

        var (code, output) = await RunScAsync($"delete {ServiceName}").ConfigureAwait(false);
        var snap = QueryStatus();
        return new ServiceOperationResult(
            code == 0,
            "uninstall",
            code == 0 ? "已移除 VPangN 背景系統服務。" : $"移除服務失敗：{output}",
            code,
            snap);
    }

    private static async Task<bool> WaitForStateAsync(bool running, TimeSpan timeout)
    {
        var deadline = DateTime.UtcNow + timeout;
        while (DateTime.UtcNow < deadline)
        {
            var snap = QueryStatus();
            if (snap.IsRunning == running) return true;
            await Task.Delay(250).ConfigureAwait(false);
        }
        return QueryStatus().IsRunning == running;
    }

    private static async Task<(int ExitCode, string Output)> RunScAsync(string arguments)
    {
        var psi = new ProcessStartInfo
        {
            FileName = "sc.exe",
            Arguments = arguments,
            UseShellExecute = false,
            CreateNoWindow = true,
            RedirectStandardOutput = true,
            RedirectStandardError = true
        };
        using var proc = Process.Start(psi) ?? throw new InvalidOperationException("Failed to launch sc.exe");
        var stdout = await proc.StandardOutput.ReadToEndAsync().ConfigureAwait(false);
        var stderr = await proc.StandardError.ReadToEndAsync().ConfigureAwait(false);
        await proc.WaitForExitAsync().ConfigureAwait(false);
        var combined = string.Join(" ", new[] { stdout.Trim(), stderr.Trim() }.Where(s => !string.IsNullOrEmpty(s)));
        return (proc.ExitCode, combined);
    }

    // Win32 Service Control Manager P/Invoke (read-only status queries require no elevation)
    private const uint ScManagerConnect = 0x0001;
    private const uint ServiceQueryStatus = 0x0004;
    private const int ErrorServiceDoesNotExist = 1060;

    [StructLayout(LayoutKind.Sequential)]
    private struct SERVICE_STATUS
    {
        public uint dwServiceType;
        public uint dwCurrentState;
        public uint dwControlsAccepted;
        public uint dwWin32ExitCode;
        public uint dwServiceSpecificExitCode;
        public uint dwCheckPoint;
        public uint dwWaitHint;
    }

    [DllImport("advapi32.dll", CharSet = CharSet.Unicode, SetLastError = true)]
    private static extern IntPtr OpenSCManagerW(string? lpMachineName, string? lpDatabaseName, uint dwDesiredAccess);

    [DllImport("advapi32.dll", CharSet = CharSet.Unicode, SetLastError = true)]
    private static extern IntPtr OpenServiceW(IntPtr hSCManager, string lpServiceName, uint dwDesiredAccess);

    [DllImport("advapi32.dll", SetLastError = true)]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static extern bool QueryServiceStatus(IntPtr hService, out SERVICE_STATUS lpServiceStatus);

    [DllImport("advapi32.dll", SetLastError = true)]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static extern bool CloseServiceHandle(IntPtr hSCObject);
}
