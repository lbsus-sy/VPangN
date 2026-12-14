using System.Net;
using System.Text;
using VPangN.CoreClient.Models;
using VPangN.CoreClient.Services;
using VPangN.CoreClient.ViewModels;
using Xunit;

namespace VPangN.Tests;

public sealed class V11ParityIntegrationTests
{
    [Fact]
    public async Task CSharpViewModel_V11SubscriptionsRealDelayQrRoutingModeAndLogs_EndToEnd()
    {
        var tempDir = Path.Combine(Path.GetTempPath(), $"vpangn-v11-test-{Guid.NewGuid():N}");
        Directory.CreateDirectory(tempDir);

        // Start a local mock Clash YAML subscription server
        using var subListener = new HttpListener();
        int subPort = GetFreeTcpPort();
        var subPrefix = $"http://127.0.0.1:{subPort}/";
        subListener.Prefixes.Add(subPrefix);
        subListener.Start();

        var clashYaml = """
            proxies:
              - name: "🇭🇰 香港節點 01"
                type: vless
                server: 127.0.0.1
                port: 1
                uuid: 11111111-2222-3333-4444-555555555555
                tls: false
              - name: "🇯🇵 東京節點 02"
                type: vless
                server: 127.0.0.1
                port: 1
                uuid: 22222222-3333-4444-5555-666666666666
                tls: false
            """;

        var subTask = Task.Run(async () =>
        {
            while (subListener.IsListening)
            {
                try
                {
                    var ctx = await subListener.GetContextAsync();
                    ctx.Response.Headers["Subscription-Userinfo"] = "upload=1048576; download=2097152; total=10737418240; expire=1893456000";
                    ctx.Response.Headers["Profile-Title"] = "base64:" + Convert.ToBase64String(Encoding.UTF8.GetBytes("唯鵬鵬測試訂閱"));
                    var bytes = Encoding.UTF8.GetBytes(clashYaml);
                    ctx.Response.ContentLength64 = bytes.Length;
                    await ctx.Response.OutputStream.WriteAsync(bytes);
                    ctx.Response.Close();
                }
                catch { break; }
            }
        });

        using var proc = new CoreProcessManager(tempDir);
        try
        {
            var (baseUrl, token) = await proc.StartAsync();
            using var api = new CoreApiClient(baseUrl, token);
            await using var ws = new CoreWebSocketClient(baseUrl, token);

            var vm = new MainViewModel { ManageWindowsSystemProxy = false };
            await vm.InitializeAsync(api, ws);
            try
            {
                Assert.True(vm.IsCoreReady);
                Assert.Contains("1.4.0", vm.CoreVersion);
                Assert.True(vm.DisconnectOnExit);

                // 0. Active Delay API returns clean structured response when disconnected
                var delay = await api.GetActiveDelayAsync();
                Assert.False(delay.Running);
                Assert.False(string.IsNullOrEmpty(delay.TestedAt));

                // 0b. WARP Register deserializes reserved as List<int> (v1.2.0 Bug 1 regression test)
                await vm.RegisterWarpAsync();
                Assert.True(string.IsNullOrEmpty(vm.LastError), $"RegisterWarp failed: {vm.LastError}");
                Assert.Contains("金鑰", vm.WarpAccountStatus);

                // 1. Import Clash YAML subscription
                var subRes = await vm.ImportSubscriptionAsync(subPrefix + "sub", "");
                Assert.NotNull(subRes?.Subscription);
                Assert.Equal("唯鵬鵬測試訂閱", subRes!.Subscription!.Name);
                Assert.Single(vm.Subscriptions);
                Assert.Equal(2, vm.Nodes.Count);
                Assert.StartsWith("sub-auto-", subRes.Subscription.AutoGroupTag);

                // 2. Export Share URI & QR Code PNG Base64
                var share = await vm.ExportNodeUriAsync(vm.Nodes[0].Id);
                Assert.NotNull(share);
                Assert.StartsWith("vless://", share!.Uri);
                Assert.True(Convert.FromBase64String(share.QrPngBase64).Length > 100);

                // 3. Routing Mode switch (rule -> global -> direct -> rule)
                await vm.SetRoutingModeAsync(VPangNConstants.RoutingModeGlobal);
                Assert.Equal(VPangNConstants.RoutingModeGlobal, vm.RoutingMode);
                await vm.SetRoutingModeAsync(VPangNConstants.RoutingModeRule);
                Assert.Equal(VPangNConstants.RoutingModeRule, vm.RoutingMode);

                // 3b. Connection Mode buttons actually switch proxy-select outbound (v1.3.0 Bug 2 regression)
                await vm.SetModeAsync(VPangNConstants.ModeCustom);
                Assert.Equal(VPangNConstants.ModeCustom, vm.ActiveMode);
                Assert.Equal(subRes.Subscription.AutoGroupTag, vm.SelectedOutbound);

                await vm.SetModeAsync(VPangNConstants.ModeChainWarp);
                Assert.Equal(VPangNConstants.ModeChainWarp, vm.ActiveMode);
                Assert.True(vm.WarpChainEnabled);
                Assert.Equal(VPangNConstants.TagWarpChain, vm.SelectedOutbound);

                // Audit Bug #2 regression: turning OFF ChainDetourSwitch while in ModeChainWarp MUST disable chain!
                await vm.SetModeAsync(VPangNConstants.ModeChainWarp, chainWarp: false);
                Assert.False(vm.WarpChainEnabled);
                Assert.Equal(VPangNConstants.ModeCustom, vm.ActiveMode);
                Assert.NotEqual(VPangNConstants.TagWarpChain, vm.SelectedOutbound);

                await vm.SetModeAsync(VPangNConstants.ModeWarp);
                Assert.Equal(VPangNConstants.ModeWarp, vm.ActiveMode);
                Assert.False(vm.WarpChainEnabled);
                Assert.Equal(VPangNConstants.TagWarpBuiltin, vm.SelectedOutbound);

                // 3c. DisconnectOnExit preference & ClearCache endpoint (v1.3.0 Bugs 10 & 11)
                await vm.SetDisconnectOnExitAsync(false);
                Assert.False(vm.DisconnectOnExit);
                await vm.SetDisconnectOnExitAsync(true);
                Assert.True(vm.DisconnectOnExit);
                await vm.ClearCacheAsync();
                Assert.True(string.IsNullOrEmpty(vm.LastError), $"ClearCache failed: {vm.LastError}");

                // 4. Logs & Connections diagnostic APIs
                await vm.RefreshLogsAsync();
                Assert.NotEmpty(vm.Logs);
                await vm.RefreshConnectionsAsync();

                // 5. Sort & Delete subscription cleanly removes its nodes
                await vm.SortNodesAsync("name");
                await vm.DeleteSubscriptionAsync(subRes.Subscription.Id);
                Assert.Empty(vm.Subscriptions);
                Assert.Empty(vm.Nodes);
            }
            finally
            {
                vm.StopBackgroundLoops();
            }
        }
        finally
        {
            subListener.Stop();
            proc.Stop();
            try { await subTask; } catch { }
            try { Directory.Delete(tempDir, recursive: true); } catch { }
        }
    }

    [Fact]
    public void WindowsSystemProxy_PerConnectionApi_AppliesToWinHttpAndClearsCleanly()
    {
        if (!OperatingSystem.IsWindows()) return;
        try
        {
            Assert.True(WindowsSystemProxy.Apply("127.0.0.1:20808"));
            Assert.True(WindowsSystemProxy.IsSystemProxyCurrentlyEnabled());
            var effective = WindowsSystemProxy.GetEffectiveWinHttpProxy();
            Assert.Equal("127.0.0.1:20808", effective);
        }
        finally
        {
            Assert.True(WindowsSystemProxy.Clear());
            Assert.False(WindowsSystemProxy.IsSystemProxyCurrentlyEnabled());
            Assert.True(string.IsNullOrEmpty(WindowsSystemProxy.GetEffectiveWinHttpProxy()));
        }
    }

    [Fact]
    public async Task WindowsAutoUpdater_VerifiesSha256AndCleansZeroWasteOnMismatch()
    {
        using var listener = new HttpListener();
        int port = GetFreeTcpPort();
        var prefix = $"http://127.0.0.1:{port}/";
        listener.Prefixes.Add(prefix);
        listener.Start();

        var payload = Encoding.UTF8.GetBytes("VPangN v1.4.0 updater test payload");
        var validSha = Convert.ToHexString(System.Security.Cryptography.SHA256.HashData(payload)).ToLowerInvariant();

        var serverTask = Task.Run(async () =>
        {
            while (listener.IsListening)
            {
                try
                {
                    var ctx = await listener.GetContextAsync();
                    ctx.Response.ContentLength64 = payload.Length;
                    await ctx.Response.OutputStream.WriteAsync(payload);
                    ctx.Response.Close();
                }
                catch { break; }
            }
        });

        try
        {
            var goodInfo = new UpdateInfoResponse
            {
                LatestVersion = "9.9.9",
                HasUpdate = true,
                AssetName = "VPangN-v9.9.9-windows-x64.zip",
                AssetUrl = prefix + "good.zip",
                AssetSha256 = validSha
            };
            var path = await WindowsAutoUpdater.DownloadVerifiedPackageAsync(goodInfo);
            Assert.True(File.Exists(path));

            // Bad SHA-256 must throw and leave zero temp files behind!
            var badInfo = new UpdateInfoResponse
            {
                LatestVersion = "9.9.9",
                HasUpdate = true,
                AssetName = "VPangN-v9.9.9-windows-x64.zip",
                AssetUrl = prefix + "bad.zip",
                AssetSha256 = new string('0', 64)
            };
            await Assert.ThrowsAsync<InvalidDataException>(() => WindowsAutoUpdater.DownloadVerifiedPackageAsync(badInfo));
            Assert.False(File.Exists(Path.Combine(WindowsAutoUpdater.UpdateTempRoot, "VPangN-v9.9.9-windows-x64.zip")));
            Assert.False(File.Exists(Path.Combine(WindowsAutoUpdater.UpdateTempRoot, "VPangN-v9.9.9-windows-x64.zip.part")));
        }
        finally
        {
            listener.Stop();
            WindowsAutoUpdater.CleanupTempUpdates();
            Assert.False(Directory.Exists(WindowsAutoUpdater.UpdateTempRoot));
            try { await serverTask; } catch { }
        }
    }

    private static int GetFreeTcpPort()
    {
        using var l = new System.Net.Sockets.TcpListener(IPAddress.Loopback, 0);
        l.Start();
        int p = ((IPEndPoint)l.LocalEndpoint).Port;
        l.Stop();
        return p;
    }
}
