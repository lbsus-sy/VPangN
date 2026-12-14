using System.Diagnostics;
using System.Runtime.InteropServices;

namespace VPangN.CoreClient.Services;

public sealed record WindowsServiceInfo(bool Installed, bool IsRunning, string State, string DisplayLabel);

/// <summary>
/// Read-only Windows Service Control Manager (SCM) status probe + UAC-elevated launcher for VPangN.Service.exe.
/// </summary>
public static class WindowsServiceHelper
{
    public const string ServiceName = "VPangNCoreService";

    public static WindowsServiceInfo QueryServiceStatus()
    {
        if (!OperatingSystem.IsWindows())
        {
            return new WindowsServiceInfo(false, false, "UnsupportedOS", "非 Windows 平台");
        }

        IntPtr scm = OpenSCManagerW(null, null, 0x0001);
        if (scm == IntPtr.Zero)
        {
            return new WindowsServiceInfo(false, false, "Unknown", "無法查詢系統服務");
        }

        try
        {
            IntPtr svc = OpenServiceW(scm, ServiceName, 0x0004);
            if (svc == IntPtr.Zero)
            {
                int err = Marshal.GetLastWin32Error();
                if (err == 1060)
                {
                    return new WindowsServiceInfo(false, false, "NotInstalled", "尚未安裝（本機使用者模式）");
                }
                return new WindowsServiceInfo(false, false, "Unknown", $"狀態未知 (Win32 {err})");
            }

            try
            {
                if (!QueryServiceStatusNative(svc, out var st))
                {
                    return new WindowsServiceInfo(true, false, "Unknown", "已安裝（狀態未知）");
                }

                return st.dwCurrentState switch
                {
                    4 => new WindowsServiceInfo(true, true, "Running", "運行中 · LocalSystem（WinTUN 就緒）"),
                    2 => new WindowsServiceInfo(true, false, "StartPending", "啟動中…"),
                    3 => new WindowsServiceInfo(true, false, "StopPending", "停止中…"),
                    1 => new WindowsServiceInfo(true, false, "Stopped", "已安裝（已停止）"),
                    _ => new WindowsServiceInfo(true, false, $"State({st.dwCurrentState})", $"狀態 {st.dwCurrentState}")
                };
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

    public static string ResolveServiceHelperExecutable(string? explicitPath = null)
    {
        if (!string.IsNullOrWhiteSpace(explicitPath) && File.Exists(explicitPath))
        {
            return explicitPath;
        }

        var candidates = new[]
        {
            Path.Combine(AppContext.BaseDirectory, "CoreBin", "VPangN.Service.exe"),
            Path.Combine(AppContext.BaseDirectory, "VPangN.Service.exe"),
            Path.GetFullPath(Path.Combine(AppContext.BaseDirectory, "..", "..", "..", "..", "VPangN.Service", "bin", "Debug", "net9.0-windows", "VPangN.Service.exe")),
            Path.GetFullPath(Path.Combine(AppContext.BaseDirectory, "..", "..", "..", "..", "VPangN.Service", "bin", "Release", "net9.0-windows", "VPangN.Service.exe"))
        };

        foreach (var path in candidates)
        {
            if (File.Exists(path)) return path;
        }
        return candidates[0];
    }

    /// <summary>
    /// Launches VPangN.Service.exe with UAC elevation ("runas") for install/start/stop/uninstall.
    /// </summary>
    public static async Task<(bool Success, string Message)> RunElevatedActionAsync(
        string action,
        string? coreExePath = null,
        string? serviceHelperExePath = null,
        CancellationToken ct = default)
    {
        if (!OperatingSystem.IsWindows())
        {
            return (false, "僅支援 Windows 系統服務。");
        }

        var helperExe = ResolveServiceHelperExecutable(serviceHelperExePath);
        if (!File.Exists(helperExe))
        {
            return (false, $"找不到服務安裝輔助程式：{helperExe}");
        }

        string arguments = action.ToLowerInvariant() switch
        {
            "install" => $"install \"{CoreProcessManager.ResolveCoreExecutable(coreExePath)}\"",
            "start" => "start",
            "stop" => "stop",
            "uninstall" => "uninstall",
            _ => throw new ArgumentException($"Unsupported service action: {action}", nameof(action))
        };

        var psi = new ProcessStartInfo
        {
            FileName = helperExe,
            Arguments = arguments,
            UseShellExecute = true,
            Verb = "runas",
            WindowStyle = ProcessWindowStyle.Hidden
        };

        try
        {
            using var proc = Process.Start(psi);
            if (proc is null)
            {
                return (false, "無法啟動提權服務管理程式。");
            }
            await proc.WaitForExitAsync(ct).ConfigureAwait(false);
            if (proc.ExitCode == 0)
            {
                return (true, $"背景系統服務動作「{action}」執行完成。");
            }
            return (false, $"服務管理程式結束代碼：{proc.ExitCode}");
        }
        catch (System.ComponentModel.Win32Exception ex) when (ex.NativeErrorCode == 1223)
        {
            return (false, "使用者已取消系統管理員權限（UAC）確認。");
        }
        catch (Exception ex)
        {
            return (false, $"執行服務動作失敗：{ex.Message}");
        }
    }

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

    [DllImport("advapi32.dll", EntryPoint = "QueryServiceStatus", SetLastError = true)]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static extern bool QueryServiceStatusNative(IntPtr hService, out SERVICE_STATUS lpServiceStatus);

    [DllImport("advapi32.dll", SetLastError = true)]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static extern bool CloseServiceHandle(IntPtr hSCObject);
}
