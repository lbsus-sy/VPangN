using VPangN.CoreClient.Models;
using VPangN.CoreClient.Services;
using Xunit;

namespace VPangN.Tests;

public sealed class BidirectionalConfigStoreTests
{
    [Fact]
    public void VisualFormMutation_ImmediatelySyncsToRawJson_AndBack()
    {
        var store = new BidirectionalConfigStore();
        var initial = new VPangNConfig();
        initial.Nodes.Add(new NodeConfig
        {
            Id = "n1",
            Tag = "HK-REALITY",
            Type = "vless",
            Server = "hk.example.com",
            Port = 443,
            Auth = new NodeAuthConfig { Uuid = "11111111-2222-3333-4444-555555555555" },
            Tls = new NodeTlsConfig
            {
                Enabled = true,
                ServerName = "www.microsoft.com",
                Reality = new RealityConfig { Enabled = true, PublicKey = "PBK123" }
            }
        });

        store.LoadFromServer(initial);
        Assert.False(store.IsDirty);
        Assert.Contains("HK-REALITY", store.RawJson);

        // 1. Mutate from Layer 1 (Node Form) -> Layer 3 JSON updates immediately
        store.CommitVisualChange(cfg => cfg.Nodes[0].Port = 8443, ConfigChangeOrigin.NodeForm);
        Assert.True(store.IsDirty);
        Assert.Contains("\"port\": 8443", store.RawJson);

        // 2. Edit Layer 3 Raw JSON -> Layer 1 Form & Layer 2 Canvas sync immediately
        var editedJson = store.RawJson.Replace("HK-REALITY", "JP-TOKYO-REALITY");
        Assert.True(store.TryApplyRawJson(editedJson));
        Assert.Equal("JP-TOKYO-REALITY", store.CurrentConfig.Nodes[0].Tag);
        Assert.Null(store.JsonParseError);

        // 3. Invalid JSON syntax records line number without destroying valid visual config
        Assert.False(store.TryApplyRawJson("{\n  \"meta\": { broken json\n}"));
        Assert.NotNull(store.JsonParseError);
        Assert.True(store.JsonParseErrorLine >= 1);
        Assert.Equal("JP-TOKYO-REALITY", store.CurrentConfig.Nodes[0].Tag);
    }

    [Fact]
    public void RoutingCanvasReorder_NormalizesRuleOrders()
    {
        var store = new BidirectionalConfigStore();
        var cfg = new VPangNConfig();
        cfg.Routing.Rules.Add(new RouteRuleConfig { Id = "r1", Order = 10, Name = "First" });
        cfg.Routing.Rules.Add(new RouteRuleConfig { Id = "r2", Order = 20, Name = "Second" });
        store.LoadFromServer(cfg);

        // Drag r2 above r1
        store.CommitVisualChange(c =>
        {
            var r2 = c.Routing.Rules[1];
            var r1 = c.Routing.Rules[0];
            c.Routing.Rules = [r2, r1];
        }, ConfigChangeOrigin.RoutingCanvas);

        Assert.Equal("r2", store.CurrentConfig.Routing.Rules[0].Id);
        Assert.Equal(10, store.CurrentConfig.Routing.Rules[0].Order);
        Assert.Equal("r1", store.CurrentConfig.Routing.Rules[1].Id);
        Assert.Equal(20, store.CurrentConfig.Routing.Rules[1].Order);
    }

    [Fact]
    public void LocateJsonLineForPath_FindsExactNestedFieldLine()
    {
        var store = new BidirectionalConfigStore();
        var cfg = new VPangNConfig();
        cfg.Nodes.Add(new NodeConfig
        {
            Id = "n1",
            Tag = "TestNode",
            Type = "vless",
            Server = "example.com",
            Port = 443,
            Tls = new NodeTlsConfig
            {
                Enabled = true,
                Reality = new RealityConfig { Enabled = true, PublicKey = "KEY_HERE" }
            }
        });
        store.LoadFromServer(cfg);

        int line = BidirectionalConfigStore.LocateJsonLineForPath(store.RawJson, "nodes[0].tls.reality.public_key");
        var lines = store.RawJson.Replace("\r\n", "\n").Split('\n');
        Assert.InRange(line, 1, lines.Length);
        Assert.Contains("\"public_key\"", lines[line - 1]);
    }

    [Fact]
    public void Formatters_ProduceReadableUnits()
    {
        Assert.Equal("0 B", Formatters.FormatBytes(0));
        Assert.Equal("48.0 KB", Formatters.FormatBytes(49152));
        Assert.Equal("1.5 MB/s", Formatters.FormatSpeed(1572864));
        Assert.Equal("01:05", Formatters.FormatUptime(65));
        Assert.Equal("01:02:03", Formatters.FormatUptime(3723));
    }
}
