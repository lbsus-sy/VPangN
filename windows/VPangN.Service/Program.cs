using System.Text.Json;
using VPangN.Service;

var jsonOptions = new JsonSerializerOptions
{
    PropertyNamingPolicy = JsonNamingPolicy.SnakeCaseLower,
    WriteIndented = true
};

if (args.Length == 0)
{
    Console.Error.WriteLine("Usage: VPangN.Service <status|install <coreExePath> [--data-dir <dir>] [--no-start]|start|stop|uninstall>");
    return 1;
}

string action = args[0].Trim().ToLowerInvariant();
ServiceOperationResult result;

switch (action)
{
    case "status":
    {
        var snap = ServiceInstaller.QueryStatus();
        Console.WriteLine(JsonSerializer.Serialize(snap, jsonOptions));
        return 0;
    }
    case "install":
    {
        string coreExe = args.Length > 1 ? args[1] : Path.Combine(AppContext.BaseDirectory, "vpangn-core.exe");
        string? dataDir = null;
        bool startAfter = true;
        for (int i = 2; i < args.Length; i++)
        {
            if (args[i] == "--data-dir" && i + 1 < args.Length)
            {
                dataDir = args[++i];
            }
            else if (args[i] == "--no-start")
            {
                startAfter = false;
            }
        }
        result = await ServiceInstaller.InstallAsync(coreExe, dataDir, startAfterInstall: startAfter);
        break;
    }
    case "start":
        result = await ServiceInstaller.StartAsync();
        break;
    case "stop":
        result = await ServiceInstaller.StopAsync();
        break;
    case "uninstall":
        result = await ServiceInstaller.UninstallAsync();
        break;
    default:
        Console.Error.WriteLine($"Unknown action: {action}");
        return 2;
}

Console.WriteLine(JsonSerializer.Serialize(result, jsonOptions));
return result.Success ? 0 : (result.ExitCode != 0 ? result.ExitCode : 1);
