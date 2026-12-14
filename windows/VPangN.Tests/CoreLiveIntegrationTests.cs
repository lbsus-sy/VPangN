using System.Net;
using System.Net.Sockets;
using VPangN.CoreClient.Models;
using VPangN.CoreClient.Services;
using VPangN.CoreClient.ViewModels;
using Xunit;

namespace VPangN.Tests;

public sealed class CoreLiveIntegrationTests
{
    private static bool CanBindAndConnectLoopback()
    {
        try
        {
            using var ln = new TcpListener(IPAddress.Loopback, 0);
            ln.Start();
            var port = ((IPEndPoint)ln.LocalEndpoint).Port;
            using var cli = new TcpClient();
            cli.Connect(IPAddress.Loopback, port);
            return true;
        }
        catch
        {
            return false;
        }
    }

    [Fact]
    public async Task CSharpCoreClient_FullLifecycleWithLiveGoCore()
    {
        if (!CanBindAndConnectLoopback())
        {
            // Skip cleanly when executed inside a socket-isolated sandbox; run with socket permission for full E2E
            return;
        }

        var tempDir = Path.Combine(Path.GetTempPath(), "vpangn-cs-test-" + Guid.NewGuid().ToString("N")[..8]);
        Directory.CreateDirectory(tempDir);

        using var proc = new CoreProcessManager(tempDir);
        try
        {
            var (baseUrl, token) = await proc.StartAsync();
            using var api = new CoreApiClient(baseUrl, token);
            await using var ws = new CoreWebSocketClient(baseUrl, token);

            var vm = new MainViewModel();
            await vm.InitializeAsync(api, ws);

            Assert.True(vm.IsCoreReady);
            Assert.Contains("唯鵬鵬", vm.CoreVersion);
            Assert.Contains("VPangNConfig", vm.EditorJsonSchema);

            // 1. Import URI nodes via REST API (valid 32-byte RawURLEncoding Curve25519 pbk for sing-box REALITY)
            var importRes = await vm.ImportNodesFromTextAsync(
                "vless://aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee@hk.example.com:443?security=reality&sni=www.microsoft.com&fp=chrome&pbk=AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA&sid=a1b2#香港-REALITY\n" +
                "trojan://pass123@jp.example.com:443?sni=jp.example.com#日本-Trojan\n");
            Assert.NotNull(importRes);
            Assert.Equal(2, importRes!.Count);
            Assert.Equal(2, vm.Nodes.Count);

            // 2. Convert Quantumult X rules to binary .srs via REST API
            var qxRes = await vm.ConvertQuantumultXRuleAsync("qx-win-test", "Windows QX Test", "HOST-SUFFIX, claude.ai, AI\nHOST, api.openai.com, AI\n");
            Assert.NotNull(qxRes);
            Assert.Equal(2, qxRes!.Parsed.TotalCount);
            Assert.EndsWith("qx-win-test.srs", qxRes.RuleSet.LocalSrsPath);

            // 3. Instant rule hit test
            vm.RuleTestInput = "https://ads.doubleclick.net/banner.js";
            await vm.RunRuleMatchTestAsync();
            Assert.NotNull(vm.LastRuleTestResult);
            Assert.Equal("shields", vm.LastRuleTestResult!.Layer);

            vm.RuleTestInput = "https://api.openai.com/v1/chat";
            await vm.RunRuleMatchTestAsync();
            Assert.Equal("routing", vm.LastRuleTestResult!.Layer);
            Assert.Equal(VPangNConstants.TagAiServices, vm.LastRuleTestResult.TargetOutbound);

            // 4. Configure deterministic offline custom nodes, connect, hot-switch with StartCount == 1
            int freeMixedPort;
            using (var tmpLn = new TcpListener(IPAddress.Loopback, 0))
            {
                tmpLn.Start();
                freeMixedPort = ((IPEndPoint)tmpLn.LocalEndpoint).Port;
            }

            vm.ConfigStore.CommitVisualChange(cfg =>
            {
                cfg.Warp.Enabled = false;
                cfg.Meta.ActiveMode = VPangNConstants.ModeCustom;
                cfg.Engine.MixedInbound.Port = freeMixedPort;
                cfg.Engine.MixedInbound.SetSystemProxy = false;
                cfg.Engine.ClashApi.ExternalController = "";
                cfg.Routing.AutoDetectInterface = false;
                cfg.Dns.Servers = [new DnsServerConfig { Tag = "dns-local", Type = "local" }];
                cfg.Dns.FinalServer = "dns-local";
            }, ConfigChangeOrigin.QuickAction);
            await vm.SaveAndApplyConfigAsync();

            await vm.ToggleConnectionAsync();
            Assert.True(vm.IsConnected);
            var statusBefore = await api.GetStatusAsync();
            Assert.Equal(1, statusBefore.Engine.StartCount);

            // Millisecond zero-restart hot-switch between the two imported nodes
            await vm.SelectGroupOutboundAsync(VPangNConstants.TagProxySelect, "日本-Trojan");
            Assert.Equal("日本-Trojan", vm.SelectedOutbound);
            var statusAfter = await api.GetStatusAsync();
            Assert.Equal(1, statusAfter.Engine.StartCount);

            // 5. Switch VPangN Shields tier to aggressive
            await vm.SetShieldsLevelAsync(VPangNConstants.ShieldsAggressive, blockQuic: true);
            Assert.Equal(VPangNConstants.ShieldsAggressive, vm.ShieldsLevel);

            // 6. Clean disconnect
            await vm.ToggleConnectionAsync();
            Assert.False(vm.IsConnected);
        }
        finally
        {
            proc.Stop();
            try { Directory.Delete(tempDir, recursive: true); } catch { }
        }
    }
}
