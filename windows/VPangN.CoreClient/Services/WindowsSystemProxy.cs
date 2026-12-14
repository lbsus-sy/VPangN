using System.Runtime.InteropServices;
using Microsoft.Win32;

namespace VPangN.CoreClient.Services;

/// <summary>
/// Native Windows HKCU WinINet System Proxy & Auto-Start manager.
/// Uses the official Win32 InternetSetOptionW(INTERNET_OPTION_PER_CONNECTION_OPTION) API so Windows
/// atomically updates BOTH HKCU Internet Settings (ProxyEnable/ProxyServer/ProxyOverride) AND the binary
/// Connections\DefaultConnectionSettings blob, then broadcasts SETTINGS_CHANGED + PROXY_SETTINGS_CHANGED + REFRESH
/// so Google Chrome, Microsoft Edge, Brave, and WinHTTP pick up the proxy immediately (<50ms) without Admin rights!
/// </summary>
public static class WindowsSystemProxy
{
    private const string InternetSettingsPath = @"Software\Microsoft\Windows\CurrentVersion\Internet Settings";
    private const string AutoStartRunPath = @"Software\Microsoft\Windows\CurrentVersion\Run";
    private const string AutoStartValueName = "VPangN";

    private const int INTERNET_OPTION_REFRESH = 37;
    private const int INTERNET_OPTION_SETTINGS_CHANGED = 39;
    private const int INTERNET_OPTION_PER_CONNECTION_OPTION = 75;
    private const int INTERNET_OPTION_PROXY_SETTINGS_CHANGED = 95;

    private const uint INTERNET_PER_CONNECTION_FLAGS = 1;
    private const uint INTERNET_PER_CONNECTION_PROXY_SERVER = 2;
    private const uint INTERNET_PER_CONNECTION_PROXY_BYPASS = 3;

    private const uint PROXY_TYPE_DIRECT = 0x00000001;
    private const uint PROXY_TYPE_PROXY = 0x00000002;

    private const string DefaultProxyOverride =
        "localhost;127.*;10.*;172.16.*;172.17.*;172.18.*;172.19.*;172.20.*;172.21.*;172.22.*;172.23.*;172.24.*;172.25.*;172.26.*;172.27.*;172.28.*;172.29.*;172.30.*;172.31.*;192.168.*;<local>";

    private static bool _appliedByApp;

    [StructLayout(LayoutKind.Explicit)]
    private struct INTERNET_PER_CONNECTION_OPTION_VALUE
    {
        [FieldOffset(0)] public uint dwValue;
        [FieldOffset(0)] public IntPtr pszValue;
        [FieldOffset(0)] public long ftValue;
    }

    [StructLayout(LayoutKind.Sequential)]
    private struct INTERNET_PER_CONNECTION_OPTION
    {
        public uint dwOption;
        public INTERNET_PER_CONNECTION_OPTION_VALUE Value;
    }

    [StructLayout(LayoutKind.Sequential, CharSet = CharSet.Unicode)]
    private struct INTERNET_PER_CONNECTION_OPTION_LIST
    {
        public int dwSize;
        public IntPtr pszConnection;
        public int dwOptionCount;
        public int dwOptionError;
        public IntPtr pOptions;
    }

    [StructLayout(LayoutKind.Sequential, CharSet = CharSet.Unicode)]
    private struct WINHTTP_CURRENT_USER_IE_PROXY_CONFIG
    {
        public bool fAutoDetect;
        public IntPtr lpszAutoConfigUrl;
        public IntPtr lpszProxy;
        public IntPtr lpszProxyBypass;
    }

    [DllImport("wininet.dll", EntryPoint = "InternetSetOptionW", CharSet = CharSet.Unicode, SetLastError = true)]
    private static extern bool InternetSetOption(IntPtr hInternet, int dwOption, IntPtr lpBuffer, int dwBufferLength);

    [DllImport("winhttp.dll", CharSet = CharSet.Unicode, SetLastError = true)]
    private static extern bool WinHttpGetIEProxyConfigForCurrentUser(ref WINHTTP_CURRENT_USER_IE_PROXY_CONFIG pProxyConfig);

    [DllImport("kernel32.dll", SetLastError = true)]
    private static extern IntPtr GlobalFree(IntPtr hMem);

    public static bool IsAppliedByApp => _appliedByApp;

    /// <summary>
    /// Enables Windows HKCU System Proxy pointing to host:port (e.g. "127.0.0.1:20808", NO scheme prefix)
    /// using native WinINet Per-Connection API so Chrome/Edge/Brave immediately route traffic through sing-box.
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

        bool winInetOk = SetPerConnectionProxy(enable: true, proxyServer: clean, proxyBypass: DefaultProxyOverride);

        // Also mirror standard HKCU values for legacy tools that inspect Registry directly
        try
        {
            using var key = Registry.CurrentUser.OpenSubKey(InternetSettingsPath, writable: true);
            if (key is not null)
            {
                key.SetValue("ProxyEnable", 1, RegistryValueKind.DWord);
                key.SetValue("ProxyServer", clean, RegistryValueKind.String);
                key.SetValue("ProxyOverride", DefaultProxyOverride, RegistryValueKind.String);
                key.DeleteValue("AutoConfigURL", throwOnMissingValue: false);
                winInetOk = true;
            }
        }
        catch { }

        if (winInetOk)
        {
            _appliedByApp = true;
            NotifyWinInetChanged();
        }
        return winInetOk;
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

        bool ok = SetPerConnectionProxy(enable: false, proxyServer: null, proxyBypass: null);

        try
        {
            using var key = Registry.CurrentUser.OpenSubKey(InternetSettingsPath, writable: true);
            if (key is not null)
            {
                key.SetValue("ProxyEnable", 0, RegistryValueKind.DWord);
                ok = true;
            }
        }
        catch { }

        _appliedByApp = false;
        NotifyWinInetChanged();
        return ok;
    }

    /// <summary>
    /// Queries Windows WinHTTP (same API Chromium/Chrome/Edge read) to verify the active system proxy string.
    /// Returns null/empty if direct connection is active.
    /// </summary>
    public static string? GetEffectiveWinHttpProxy()
    {
        if (!OperatingSystem.IsWindows()) return null;
        try
        {
            var cfg = new WINHTTP_CURRENT_USER_IE_PROXY_CONFIG();
            if (!WinHttpGetIEProxyConfigForCurrentUser(ref cfg)) return null;
            try
            {
                return cfg.lpszProxy != IntPtr.Zero ? Marshal.PtrToStringUni(cfg.lpszProxy) : null;
            }
            finally
            {
                if (cfg.lpszAutoConfigUrl != IntPtr.Zero) GlobalFree(cfg.lpszAutoConfigUrl);
                if (cfg.lpszProxy != IntPtr.Zero) GlobalFree(cfg.lpszProxy);
                if (cfg.lpszProxyBypass != IntPtr.Zero) GlobalFree(cfg.lpszProxyBypass);
            }
        }
        catch
        {
            return null;
        }
    }

    /// <summary>
    /// Returns whether Windows system proxy is currently enabled (verified via WinHTTP + HKCU Registry).
    /// </summary>
    public static bool IsSystemProxyCurrentlyEnabled()
    {
        if (!OperatingSystem.IsWindows()) return false;
        if (!string.IsNullOrWhiteSpace(GetEffectiveWinHttpProxy())) return true;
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

    private static bool SetPerConnectionProxy(bool enable, string? proxyServer, string? proxyBypass)
    {
        IntPtr pServer = IntPtr.Zero;
        IntPtr pBypass = IntPtr.Zero;
        IntPtr pOptions = IntPtr.Zero;
        IntPtr pList = IntPtr.Zero;
        try
        {
            var options = enable
                ? new INTERNET_PER_CONNECTION_OPTION[3]
                : new INTERNET_PER_CONNECTION_OPTION[1];

            options[0].dwOption = INTERNET_PER_CONNECTION_FLAGS;
            // Explicitly set ONLY PROXY_TYPE_DIRECT | PROXY_TYPE_PROXY (clears AutoDetect/WPAD & PAC overrides!)
            options[0].Value.dwValue = enable ? (PROXY_TYPE_DIRECT | PROXY_TYPE_PROXY) : PROXY_TYPE_DIRECT;

            if (enable)
            {
                pServer = Marshal.StringToHGlobalUni(proxyServer ?? string.Empty);
                pBypass = Marshal.StringToHGlobalUni(proxyBypass ?? DefaultProxyOverride);

                options[1].dwOption = INTERNET_PER_CONNECTION_PROXY_SERVER;
                options[1].Value.pszValue = pServer;

                options[2].dwOption = INTERNET_PER_CONNECTION_PROXY_BYPASS;
                options[2].Value.pszValue = pBypass;
            }

            int optSize = Marshal.SizeOf<INTERNET_PER_CONNECTION_OPTION>();
            pOptions = Marshal.AllocCoTaskMem(optSize * options.Length);
            for (int i = 0; i < options.Length; i++)
            {
                Marshal.StructureToPtr(options[i], IntPtr.Add(pOptions, i * optSize), false);
            }

            int listSize = Marshal.SizeOf<INTERNET_PER_CONNECTION_OPTION_LIST>();
            var list = new INTERNET_PER_CONNECTION_OPTION_LIST
            {
                dwSize = listSize,
                pszConnection = IntPtr.Zero, // Default LAN / Wi-Fi connection (DefaultConnectionSettings)
                dwOptionCount = options.Length,
                dwOptionError = 0,
                pOptions = pOptions
            };

            pList = Marshal.AllocCoTaskMem(listSize);
            Marshal.StructureToPtr(list, pList, false);

            return InternetSetOption(IntPtr.Zero, INTERNET_OPTION_PER_CONNECTION_OPTION, pList, listSize);
        }
        catch
        {
            return false;
        }
        finally
        {
            if (pList != IntPtr.Zero) Marshal.FreeCoTaskMem(pList);
            if (pOptions != IntPtr.Zero) Marshal.FreeCoTaskMem(pOptions);
            if (pServer != IntPtr.Zero) Marshal.FreeHGlobal(pServer);
            if (pBypass != IntPtr.Zero) Marshal.FreeHGlobal(pBypass);
        }
    }

    private static void NotifyWinInetChanged()
    {
        try
        {
            InternetSetOption(IntPtr.Zero, INTERNET_OPTION_SETTINGS_CHANGED, IntPtr.Zero, 0);
            InternetSetOption(IntPtr.Zero, INTERNET_OPTION_PROXY_SETTINGS_CHANGED, IntPtr.Zero, 0);
            InternetSetOption(IntPtr.Zero, INTERNET_OPTION_REFRESH, IntPtr.Zero, 0);
        }
        catch
        {
            // Ignore in headless environments
        }
    }
}
