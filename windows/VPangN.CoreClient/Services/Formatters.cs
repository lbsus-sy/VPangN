namespace VPangN.CoreClient.Services;

public static class Formatters
{
    public static string FormatBytes(long bytes)
    {
        if (bytes <= 0) return "0 B";
        string[] units = ["B", "KB", "MB", "GB", "TB"];
        double value = bytes;
        int idx = 0;
        while (value >= 1024 && idx < units.Length - 1)
        {
            value /= 1024;
            idx++;
        }
        return idx == 0 ? $"{value:0} {units[idx]}" : $"{value:0.0} {units[idx]}";
    }

    public static string FormatSpeed(long bytesPerSec)
        => FormatBytes(Math.Max(0, bytesPerSec)) + "/s";

    public static string FormatUptime(long seconds)
    {
        if (seconds < 0) seconds = 0;
        var ts = TimeSpan.FromSeconds(seconds);
        return ts.TotalHours >= 1
            ? $"{(int)ts.TotalHours:D2}:{ts.Minutes:D2}:{ts.Seconds:D2}"
            : $"{ts.Minutes:D2}:{ts.Seconds:D2}";
    }

    public static string FormatSemanticLabel(string semanticState, string selectedOutbound)
    {
        return semanticState switch
        {
            Models.VPangNConstants.SemanticWarpProtected => "WARP 隱私保護中",
            Models.VPangNConstants.SemanticNodeAccelerated =>
                string.IsNullOrEmpty(selectedOutbound) ? "自訂節點加速中" : $"加速中 · {selectedOutbound}",
            _ => "未連線 · 點擊一鍵秒連"
        };
    }

    public static string FormatOutboundLabel(string tag, IEnumerable<Models.SubscriptionConfig>? subscriptions = null)
    {
        if (subscriptions is not null && tag.StartsWith("sub-auto-", StringComparison.OrdinalIgnoreCase))
        {
            var matched = subscriptions.FirstOrDefault(s =>
                string.Equals(s.AutoGroupTag, tag, StringComparison.OrdinalIgnoreCase));
            if (matched is not null)
            {
                return $"⚡ {matched.Name} (最快)";
            }
        }
        return tag switch
        {
            Models.VPangNConstants.TagWarpBuiltin => "內建 WARP",
            Models.VPangNConstants.TagWarpChain => "節點 + WARP 落地",
            Models.VPangNConstants.TagAutoUrlTest => "自動測速 (容災)",
            Models.VPangNConstants.TagDirect => "本地直連",
            Models.VPangNConstants.TagReject => "攔截阻斷",
            _ => tag
        };
    }

    public static string FormatRoutingModeLabel(string mode) => mode switch
    {
        Models.VPangNConstants.RoutingModeGlobal => "全域代理",
        Models.VPangNConstants.RoutingModeDirect => "直連模式",
        _ => "規則分流"
    };

    public static string FormatSpeedMBps(double mbps)
    {
        if (mbps < 0) return "失敗";
        if (mbps <= 0) return "";
        return mbps >= 10 ? $"{mbps:0.0} MB/s" : $"{mbps:0.00} MB/s";
    }

    public static string FormatExpireUnix(long unixSec)
    {
        if (unixSec <= 0) return "長期有效";
        try
        {
            var dt = DateTimeOffset.FromUnixTimeSeconds(unixSec).ToLocalTime();
            return dt.ToString("yyyy-MM-dd");
        }
        catch
        {
            return "未知";
        }
    }
}
