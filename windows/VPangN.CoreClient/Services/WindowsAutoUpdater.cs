using System.Diagnostics;
using System.Net;
using System.Security.Cryptography;
using VPangN.CoreClient.Models;

namespace VPangN.CoreClient.Services;

/// <summary>
/// Zero-waste dynamic Windows auto-updater:
///  - Downloads ONLY the Windows ZIP asset to %TEMP%\VPangN-Update\ with streaming SHA-256 verification.
///  - Performs in-place replacement over the existing install directory (never duplicating folders).
///  - Automatically deletes the downloaded ZIP, staging directory, and self-deleting updater script immediately after apply
///    AND sweeps any aborted leftovers on every app startup -> 0 bytes wasted storage!
/// </summary>
public static class WindowsAutoUpdater
{
    public static string UpdateTempRoot => Path.Combine(Path.GetTempPath(), "VPangN-Update");

    /// <summary>
    /// Cleans up all temporary update archives, partial downloads, and self-deleting helper scripts.
    /// Safe to invoke on startup, before new downloads, and from "清除快取".
    /// </summary>
    public static (int RemovedItems, long FreedBytes) CleanupTempUpdates()
    {
        int removed = 0;
        long freed = 0;

        try
        {
            if (Directory.Exists(UpdateTempRoot))
            {
                foreach (var file in Directory.EnumerateFiles(UpdateTempRoot, "*", SearchOption.AllDirectories))
                {
                    try { freed += new FileInfo(file).Length; } catch { }
                }
                Directory.Delete(UpdateTempRoot, recursive: true);
                removed++;
            }
        }
        catch { }

        try
        {
            foreach (var script in Directory.EnumerateFiles(Path.GetTempPath(), "vpangn-apply-update*.ps1"))
            {
                try
                {
                    freed += new FileInfo(script).Length;
                    File.Delete(script);
                    removed++;
                }
                catch { }
            }
        }
        catch { }

        return (removed, freed);
    }

    /// <summary>
    /// Streams the release ZIP directly to a temporary .part file while computing SHA-256 on the fly.
    /// Falls back through local proxy (if running) when direct GitHub download fails.
    /// Deletes temporary files immediately on error or SHA-256 mismatch (zero disk leak).
    /// </summary>
    public static async Task<string> DownloadVerifiedPackageAsync(
        UpdateInfoResponse updateInfo,
        string? fallbackProxyListen = null,
        IProgress<(long Downloaded, long Total)>? progress = null,
        CancellationToken ct = default)
    {
        if (string.IsNullOrWhiteSpace(updateInfo.AssetUrl))
        {
            throw new InvalidOperationException("此版本未包含適用於 Windows x64 的更新壓縮檔。");
        }

        CleanupTempUpdates();
        Directory.CreateDirectory(UpdateTempRoot);

        var fileName = string.IsNullOrWhiteSpace(updateInfo.AssetName)
            ? $"VPangN-v{updateInfo.LatestVersion}-windows-x64.zip"
            : Path.GetFileName(updateInfo.AssetName);
        var destPath = Path.Combine(UpdateTempRoot, fileName);
        var partPath = destPath + ".part";

        try
        {
            await StreamDownloadAsync(updateInfo.AssetUrl, partPath, updateInfo.AssetSha256, proxyUrl: null, progress, ct)
                .ConfigureAwait(false);
        }
        catch when (!ct.IsCancellationRequested && !string.IsNullOrWhiteSpace(fallbackProxyListen))
        {
            TryDelete(partPath);
            var proxyUri = fallbackProxyListen.StartsWith("http", StringComparison.OrdinalIgnoreCase)
                ? fallbackProxyListen
                : $"http://{fallbackProxyListen}";
            await StreamDownloadAsync(updateInfo.AssetUrl, partPath, updateInfo.AssetSha256, proxyUri, progress, ct)
                .ConfigureAwait(false);
        }

        TryDelete(destPath);
        File.Move(partPath, destPath);
        return destPath;
    }

    private static async Task StreamDownloadAsync(
        string assetUrl,
        string partPath,
        string? expectedSha256,
        string? proxyUrl,
        IProgress<(long Downloaded, long Total)>? progress,
        CancellationToken ct)
    {
        using var handler = new SocketsHttpHandler
        {
            AllowAutoRedirect = true,
            ConnectTimeout = TimeSpan.FromSeconds(15),
            UseProxy = !string.IsNullOrWhiteSpace(proxyUrl),
            Proxy = !string.IsNullOrWhiteSpace(proxyUrl) ? new WebProxy(proxyUrl) : null
        };
        using var client = new HttpClient(handler) { Timeout = TimeSpan.FromMinutes(10) };
        client.DefaultRequestHeaders.UserAgent.ParseAdd("VPangN-Updater/1.4.0");

        using var resp = await client.GetAsync(assetUrl, HttpCompletionOption.ResponseHeadersRead, ct).ConfigureAwait(false);
        resp.EnsureSuccessStatusCode();

        long total = resp.Content.Headers.ContentLength ?? -1;
        long downloaded = 0;

        try
        {
            using var sha = IncrementalHash.CreateHash(HashAlgorithmName.SHA256);
            await using (var netStream = await resp.Content.ReadAsStreamAsync(ct).ConfigureAwait(false))
            await using (var fileStream = new FileStream(partPath, FileMode.Create, FileAccess.Write, FileShare.None, 65536, useAsync: true))
            {
                var buffer = new byte[65536];
                int read;
                while ((read = await netStream.ReadAsync(buffer, ct).ConfigureAwait(false)) > 0)
                {
                    await fileStream.WriteAsync(buffer.AsMemory(0, read), ct).ConfigureAwait(false);
                    sha.AppendData(buffer, 0, read);
                    downloaded += read;
                    progress?.Report((downloaded, total));
                }
            }

            if (!string.IsNullOrWhiteSpace(expectedSha256))
            {
                var expected = expectedSha256.Trim().ToLowerInvariant();
                if (expected.StartsWith("sha256:", StringComparison.Ordinal))
                    expected = expected["sha256:".Length..];
                var actual = Convert.ToHexString(sha.GetHashAndReset()).ToLowerInvariant();
                if (!string.Equals(actual, expected, StringComparison.OrdinalIgnoreCase))
                {
                    throw new InvalidDataException($"更新檔 SHA-256 校驗不符（預期 {expected[..12]}…，實際 {actual[..12]}…），已自動刪除損毀檔案。");
                }
            }
        }
        catch
        {
            TryDelete(partPath);
            throw;
        }
    }

    /// <summary>
    /// Spawns a detached, self-deleting PowerShell updater that performs in-place replacement over installDir,
    /// prunes obsolete binaries, deletes the ZIP + staging folder + itself (zero storage waste), and relaunches VPangN.App.exe.
    /// </summary>
    public static void LaunchInPlaceSelfDeletingUpdater(string zipPath, string installDir, int currentPid)
    {
        if (!OperatingSystem.IsWindows())
            throw new PlatformNotSupportedException("In-place Windows updater only runs on Windows.");

        var scriptPath = Path.Combine(Path.GetTempPath(), $"vpangn-apply-update-{Guid.NewGuid():N}.ps1");
        var extractDir = Path.Combine(UpdateTempRoot, "extract");

        var script = $$"""
            $ErrorActionPreference = 'SilentlyContinue'
            $ZipPath = '{{EscapePs(zipPath)}}'
            $InstallDir = '{{EscapePs(installDir)}}'
            $ExtractDir = '{{EscapePs(extractDir)}}'
            $TempRoot = '{{EscapePs(UpdateTempRoot)}}'
            $ParentPid = {{currentPid}}

            # 1. Wait gracefully for VPangN.App.exe and vpangn-core.exe inside InstallDir to exit
            for ($i = 0; $i -lt 60; $i++) {
                $alive = Get-Process -Id $ParentPid -ErrorAction SilentlyContinue
                if (-not $alive) { break }
                Start-Sleep -Milliseconds 250
            }
            Get-Process -Name 'vpangn-core' -ErrorAction SilentlyContinue | Where-Object {
                $_.Path -and $_.Path.StartsWith($InstallDir, [System.StringComparison]::OrdinalIgnoreCase)
            } | Stop-Process -Force -ErrorAction SilentlyContinue
            Start-Sleep -Milliseconds 400

            try {
                if (Test-Path $ExtractDir) { Remove-Item -Recurse -Force $ExtractDir }
                Add-Type -AssemblyName System.IO.Compression.FileSystem
                [System.IO.Compression.ZipFile]::ExtractToDirectory($ZipPath, $ExtractDir)

                # Unwrap single top-level directory inside release ZIP (e.g. VPangN-v1.4.0-windows-x64\)
                $sourceRoot = $ExtractDir
                $topDirs = Get-ChildItem -Path $ExtractDir -Directory
                $topFiles = Get-ChildItem -Path $ExtractDir -File
                if ($topDirs.Count -eq 1 -and $topFiles.Count -eq 0) {
                    $sourceRoot = $topDirs[0].FullName
                }

                # Track new relative file paths to prune obsolete DLLs/EXEs cleanly (zero disk bloat!)
                $newRelSet = New-Object 'System.Collections.Generic.HashSet[string]' ([System.StringComparer]::OrdinalIgnoreCase)
                Get-ChildItem -Path $sourceRoot -Recurse -File | ForEach-Object {
                    $rel = $_.FullName.Substring($sourceRoot.Length).TrimStart('\')
                    [void]$newRelSet.Add($rel)
                    $target = Join-Path $InstallDir $rel
                    $targetParent = Split-Path -Parent $target
                    if (-not (Test-Path $targetParent)) { New-Item -ItemType Directory -Force -Path $targetParent | Out-Null }
                    Copy-Item -Force -Path $_.FullName -Destination $target
                }

                # Prune obsolete binaries no longer present in the new version
                Get-ChildItem -Path $InstallDir -Recurse -File | Where-Object {
                    $_.Extension -in @('.dll', '.exe', '.pri', '.winmd', '.mui', '.json')
                } | ForEach-Object {
                    $rel = $_.FullName.Substring($InstallDir.Length).TrimStart('\')
                    if (-not $newRelSet.Contains($rel)) {
                        Remove-Item -Force -Path $_.FullName -ErrorAction SilentlyContinue
                    }
                }
            } finally {
                # 2. IMMEDIATELY delete ZIP, extracted staging directory & self -> 0 bytes wasted!
                if (Test-Path $TempRoot) { Remove-Item -Recurse -Force $TempRoot -ErrorAction SilentlyContinue }
                $exe = Join-Path $InstallDir 'VPangN.App.exe'
                if (Test-Path $exe) {
                    Start-Process -FilePath $exe -WorkingDirectory $InstallDir
                }
                Remove-Item -Force -Path $MyInvocation.MyCommand.Path -ErrorAction SilentlyContinue
            }
            """;

        File.WriteAllText(scriptPath, script, System.Text.Encoding.UTF8);

        Process.Start(new ProcessStartInfo
        {
            FileName = "powershell.exe",
            Arguments = $"-NoProfile -ExecutionPolicy Bypass -WindowStyle Hidden -File \"{scriptPath}\"",
            UseShellExecute = false,
            CreateNoWindow = true
        });
    }

    private static string EscapePs(string s) => s.Replace("'", "''");

    private static void TryDelete(string path)
    {
        try { if (File.Exists(path)) File.Delete(path); } catch { }
    }
}
