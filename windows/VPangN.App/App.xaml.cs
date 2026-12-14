using Microsoft.UI.Dispatching;
using Microsoft.UI.Xaml;
using VPangN.App.Views;
using VPangN.CoreClient.Services;
using VPangN.CoreClient.ViewModels;

namespace VPangN.App;

public partial class App : Application
{
    private static CoreConnectionCoordinator? _coordinator;

    public static MainViewModel ViewModel { get; private set; } = null!;
    public static MainWindow? MainWin { get; private set; }

    public App()
    {
        UnhandledException += (_, e) =>
        {
            try
            {
                File.WriteAllText(
                    Path.Combine(Path.GetTempPath(), "vpangn-app-error.log"),
                    $"[{DateTime.Now:O}] UnhandledException: {e.Message}\n{e.Exception}\n");
            }
            catch { }
        };
        InitializeComponent();
    }

    protected override async void OnLaunched(LaunchActivatedEventArgs args)
    {
        var dispatcherQueue = DispatcherQueue.GetForCurrentThread();
        ViewModel = new MainViewModel(action =>
        {
            if (dispatcherQueue.HasThreadAccess) action();
            else dispatcherQueue.TryEnqueue(() => action());
        })
        {
            ManageWindowsSystemProxy = true
        };

        ViewModel.ReconnectCoreRequested = ConnectCoreAsync;

        var cmdArgs = Environment.GetCommandLineArgs();
        bool startMinimized = cmdArgs.Any(a => string.Equals(a, "--minimized", StringComparison.OrdinalIgnoreCase));

        MainWin = new MainWindow();
        if (!startMinimized)
        {
            MainWin.Activate();
        }
        else
        {
            MainWin.HideToTray();
        }

        // Parse optional CLI flags for automated UI screenshot/demo verification (--page <tag>)
        string? initialPage = null;
        for (int i = 0; i < cmdArgs.Length - 1; i++)
        {
            if (cmdArgs[i] == "--page") initialPage = cmdArgs[i + 1];
        }

        await ConnectCoreAsync(CancellationToken.None);

        if (!string.IsNullOrEmpty(initialPage))
        {
            MainWin.NavigateToPage(initialPage);
        }
    }

    public static async Task ConnectCoreAsync(CancellationToken ct = default)
    {
        try
        {
            if (_coordinator is not null)
            {
                await _coordinator.DisposeAsync();
            }

            // Prefer elevated VPangNCoreService over Named Pipe; fall back transparently to user-mode vpangn-core.exe
            _coordinator = new CoreConnectionCoordinator();
            var (api, ws, _) = await _coordinator.ConnectAsync(allowUserModeFallback: true, ct: ct);
            await ViewModel.InitializeAsync(api, ws, ct);
        }
        catch (Exception ex)
        {
            ViewModel.LastError = $"核心啟動失敗：{ex.Message}";
            ViewModel.StatusBannerMessage = "離線展示模式";
            MainWin?.DismissSplash();
        }
    }

    public static void ShutdownCore()
    {
        try
        {
            if (WindowsSystemProxy.IsAppliedByApp)
            {
                WindowsSystemProxy.Clear();
            }
            var coord = _coordinator;
            if (coord is not null)
            {
                Task.Run(() => coord.DisconnectAsync()).Wait(TimeSpan.FromSeconds(4));
            }
        }
        catch { }
    }
}
