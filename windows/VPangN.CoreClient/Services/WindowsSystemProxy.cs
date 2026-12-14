using System.Runtime.InteropServices;
using Microsoft.Win32;

namespace VPangN.CoreClient.Services;

/// <summary>
/// Native Windows HKCU WinINet System Proxy & Auto-Start manager.
/// Writes standard "127.0.0.1:PORT" (strictly without "http://" prefix so Chrome/Edge HTTPS works reliably),
/// configures LAN/loopback bypasses, and broadcasts InternetSetOption refresh immediately.
/// Works identically in both User Mode and elevated Windows Service Mode.
/// </summary>
public static class WindowsSystemProxy
{
    private const string InternetSettingsPath = @"Software\Microsoft\Windows\CurrentVersion\Internet Settings";
    private const string AutoStartRunPath = @"Software\Microsoft\Windows\CurrentVersion\Run";
    private const string AutoStartValueName = "VPangN";

    private const int INTERNET_OPTION_SETTINGS_CHANGED = 39;
    private const int INTERNET_OPTION_REFRESH = 37;

    private const string DefaultProxyOverride =
        "localhost;127.*;10.*;172.16.*;172.17.*;172.18.*;172.19.*;172.20.*;172.21.*;172.22.*;172.23.*;172.24.*;172.25.*;172.26.*;172.27.*;172.28.*;172.29.*;172.30.*;172.31.*;192.168.*;<local>";

    private static bool _appliedByApp;

    [DllImport("wininet.dll", SetLastError = true)]
    private static extern bool InternetSetOption(IntPtr hInternet, int dwOption, IntPtr lpBuffer, int dwBufferLength);

    public static bool IsAppliedByApp => _appliedByApp;

    /// <summary>
    /// Enables Windows HKCU System Proxy pointing to host:port (e.g. "127.0.0.1:20808", NO scheme prefix).
    /// </summary>
    public static bool Apply(string hostPort)
    {
        if (!OperatingSystem.IsWindows() || string.IsNullOrWhiteSpace(hostPort))
        {
            return false;
        }

        // Strip any accidental scheme so WinINet/Chrome/Edge always negotiate HTTP + HTTPS CONNECT properly
        var clean = hostPort.Trim();
        if (clean.StartsWith("http://", StringComparison.OrdinalIgnoreCase))
            clean = clean["http://".Length..];
        else if (clean.StartsWith("https://", StringComparison.OrdinalIgnoreCase))
            clean = clean["https://".Length..];
        clean = clean.TrimEnd('/');

        try
        {
            using var key = Registry.CurrentUser.OpenSubKey(InternetSettingsPath, writable: true);
            if (key is null) return false;

            key.SetValue("ProxyEnable", 1, RegistryValueKind.DWord);
            key.SetValue("ProxyServer", clean, RegistryValueKind.String);
            key.SetValue("ProxyOverride", DefaultProxyOverride, RegistryValueKind.String);
            _appliedByApp = true;
            NotifyWinInetChanged();
            return true;
        }
        catch
        {
            return false;
        }
    }

    /// <summary>
    /// Disables Windows HKCU System Proxy cleanly and notifies running browsers immediately.
    /// </summary>
    public static bool Clear()
    {
        if (!OperatingSystem.IsWindows())
        {
            return false;
        }

        try
        {
            using var key = Registry.CurrentUser.OpenSubKey(InternetSettingsPath, writable: true);
            if (key is null) return false;

            key.SetValue("ProxyEnable", 0, RegistryValueKind.DWord);
            _appliedByApp = false;
            NotifyWinInetChanged();
            return true;
        }
        catch
        {
            return false;
        }
    }

    /// <summary>
    /// Returns whether Windows HKCU ProxyEnable is currently active.
    /// </summary>
    public static bool IsSystemProxyCurrentlyEnabled()
    {
        if (!OperatingSystem.IsWindows()) return false;
        try
        {
            using var key = Registry.CurrentUser.OpenSubKey(InternetSettingsPath, writable: false);
            return key?.GetValue("ProxyEnable") is int v && v == 1;
        }
        catch
        {
            return false;
        }
    }

    public static bool IsAutoStartEnabled()
    {
        if (!OperatingSystem.IsWindows()) return false;
        try
        {
            using var key = Registry.CurrentUser.OpenSubKey(AutoStartRunPath, writable: false);
            var val = key?.GetValue(AutoStartValueName) as string;
            return !string.IsNullOrWhiteSpace(val);
        }
        catch
        {
            return false;
        }
    }

    public static bool SetAutoStartEnabled(bool enabled)
    {
        if (!OperatingSystem.IsWindows()) return false;
        try
        {
            using var key = Registry.CurrentUser.OpenSubKey(AutoStartRunPath, writable: true);
            if (key is null) return false;

            if (enabled)
            {
                var exePath = Environment.ProcessPath;
                if (string.IsNullOrWhiteSpace(exePath)) return false;
                key.SetValue(AutoStartValueName, $"\"{exePath}\" --minimized", RegistryValueKind.String);
            }
            else
            {
                key.DeleteValue(AutoStartValueName, throwOnMissingValue: false);
            }
            return true;
        }
        catch
        {
            return false;
        }
    }

    private static void NotifyWinInetChanged()
    {
        try
        {
            InternetSetOption(IntPtr.Zero, INTERNET_OPTION_SETTINGS_CHANGED, IntPtr.Zero, 0);
            InternetSetOption(IntPtr.Zero, INTERNET_OPTION_REFRESH, IntPtr.Zero, 0);
        }
        catch
        {
            // Ignore in headless environments
        }
    }
}
