using System.Diagnostics;
using System.Net;
using System.Net.Sockets;
using VPangN.CoreClient.Models;
using VPangN.CoreClient.Services;
using VPangN.CoreClient.ViewModels;
using Xunit;

namespace VPangN.Tests;

public sealed class NamedPipeIntegrationTests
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
    public void WindowsServiceHelper_QueryStatusDoesNotThrowAndReturnsValidState()
    {
        var info = WindowsServiceHelper.QueryServiceStatus();
        Assert.False(string.IsNullOrWhiteSpace(info.State));
        Assert.False(string.IsNullOrWhiteSpace(info.DisplayLabel));
    }

    [Fact]
    public async Task CSharpNamedPipeClient_TalksToGoCoreWithZeroTcpPorts()
    {
        if (!OperatingSystem.IsWindows()) return;

        var coreExe = CoreProcessManager.ResolveCoreExecutable();
        Assert.True(File.Exists(coreExe), $"vpangn-core.exe missing at {coreExe}");

        var suffix = Guid.NewGuid().ToString("N")[..10];
        var pipeName = $@"\\.\pipe\vpangn-cs-pipe-{suffix}";
        var token = $"pipe-tok-{suffix}";
        var tempDir = Path.Combine(Path.GetTempPath(), $"vpangn-pipe-test-{suffix}");
        Directory.CreateDirectory(tempDir);

        // Launch real vpangn-core.exe with -listen "" (ZERO TCP ports) + Windows Named Pipe + DPAPI keystore
        var psi = new ProcessStartInfo
        {
            FileName = coreExe,
            Arguments = $"-data-dir \"{tempDir}\" -pipe \"{pipeName}\" -listen \"\" -dpapi -token \"{token}\"",
            UseShellExecute = false,
            CreateNoWindow = true,
            RedirectStandardOutput = true,
            RedirectStandardError = true
        };

        using var proc = Process.Start(psi) ?? throw new InvalidOperationException("Failed to start vpangn-core.exe");
        proc.BeginOutputReadLine();
        proc.BeginErrorReadLine();

        await using var coordinator = new CoreConnectionCoordinator(pipeName: pipeName, pipeAuthToken: token);
        try
        {
            // Wait until Named Pipe is listening
            var ready = false;
            var deadline = DateTime.UtcNow.AddSeconds(10);
            while (DateTime.UtcNow < deadline)
            {
                if (proc.HasExited)
                {
                    Assert.Fail($"vpangn-core.exe exited prematurely with code {proc.ExitCode}");
                }
                if (await coordinator.ProbeNamedPipeAsync())
                {
                    ready = true;
                    break;
                }
                await Task.Delay(120);
            }
            Assert.True(ready, $"Named Pipe {pipeName} did not become ready in time");

            // Connect purely over Named Pipe (disallow TCP fallback!)
            var (api, ws, mode) = await coordinator.ConnectAsync(allowUserModeFallback: false);
            Assert.Equal(CoreTransportMode.NamedPipeService, mode);
            Assert.True(api.IsNamedPipe);

            var snapshotTcs = new TaskCompletionSource<StatusEnvelope>(TaskCreationOptions.RunContinuationsAsynchronously);
            var recoveryTcs = new TaskCompletionSource<NetworkRecoveryEventDto>(TaskCreationOptions.RunContinuationsAsynchronously);
            ws.SnapshotReceived += snap => snapshotTcs.TrySetResult(snap);

            var vm = new MainViewModel();
            vm.NetworkRecoveryTriggered += ev => recoveryTcs.TrySetResult(ev);

            await vm.InitializeAsync(api, ws);

            Assert.True(vm.IsCoreReady);
            Assert.Contains("Named Pipe", vm.TransportModeLabel);
            Assert.Contains("唯鵬鵬", vm.CoreVersion);
            Assert.True(vm.IsWintunEmbedded);
            Assert.True(vm.DnsLeakProtected);

            // Verify system status endpoint over Named Pipe
            var sys = await api.GetSystemStatusAsync();
            Assert.True(sys.WintunEmbedded);
            Assert.True(sys.DnsLeakAudit.Protected);
            Assert.True(sys.NetworkWatchdog.Active);
            Assert.Equal(pipeName, sys.IpcPipe);

            // Verify WebSocket over Named Pipe delivered initial snapshot
            var snap = await snapshotTcs.Task.WaitAsync(TimeSpan.FromSeconds(5));
            Assert.NotNull(snap.Engine);

            // Trigger network stack reset over Named Pipe and verify live WS network_recovery frame over Named Pipe!
            await vm.ResetNetworkAsync();
            var recoveryEv = await recoveryTcs.Task.WaitAsync(TimeSpan.FromSeconds(5));
            Assert.Equal("manual_api", recoveryEv.Reason);
            Assert.True(recoveryEv.ResetSucceeded);
            Assert.True(vm.NetworkRecoveryCount >= 1);

            // Unprivileged process attempting to enable TUN receives clear VPangNCoreService guidance
            if (!sys.Elevated)
            {
                await vm.SetTunAsync(enabled: true, strictRoute: true, preventDnsLeak: true);
                Assert.False(vm.IsTunEnabled);
                Assert.NotNull(vm.LastError);
                Assert.Contains("VPangNCoreService", vm.LastError);
            }
        }
        finally
        {
            await coordinator.DisconnectAsync();
            try
            {
                if (!proc.HasExited)
                {
                    proc.Kill(entireProcessTree: true);
                    proc.WaitForExit(3000);
                }
            }
            catch { }
            try { Directory.Delete(tempDir, recursive: true); } catch { }
        }
    }

    [Fact]
    public async Task Coordinator_FallsBackToLocalUserProcessWhenPipeUnavailable()
    {
        var missingPipe = $@"\\.\pipe\vpangn-missing-{Guid.NewGuid():N}";
        var tempDir = Path.Combine(Path.GetTempPath(), $"vpangn-fallback-{Guid.NewGuid().ToString("N")[..8]}");
        Directory.CreateDirectory(tempDir);

        await using var coordinator = new CoreConnectionCoordinator(pipeName: missingPipe, dataDir: tempDir);
        try
        {
            Assert.False(await coordinator.ProbeNamedPipeAsync());

            if (!CanBindAndConnectLoopback())
            {
                return;
            }

            var (api, _, mode) = await coordinator.ConnectAsync(allowUserModeFallback: true);
            Assert.Equal(CoreTransportMode.LocalUserProcess, mode);
            Assert.False(api.IsNamedPipe);

            var health = await api.GetHealthAsync();
            Assert.Equal("ok", health.Status);
            Assert.Equal("唯鵬鵬", health.Slogan);
        }
        finally
        {
            await coordinator.DisconnectAsync();
            try { Directory.Delete(tempDir, recursive: true); } catch { }
        }
    }
}
