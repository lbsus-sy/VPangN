using Microsoft.UI.Dispatching;
using Microsoft.UI.Xaml;
using VPangN.App.Views;
using VPangN.CoreClient.Services;
using VPangN.CoreClient.ViewModels;

namespace VPangN.App;

public partial class App : Application
{
    private const string SingleInstanceMutexName = @"Local\VPangN_SingleInstance_Mutex";
    private const string ShowWindowEventName = @"Local\VPangN_ShowWindow_Event";

    private static Mutex? _singleInstanceMutex;
    private static EventWaitHandle? _showWindowEvent;
    private static CoreConnectionCoordinator? _coordinator;
    private static int _shutdownStarted;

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
            try
            {
                if (ViewModel is null || ViewModel.DisconnectOnExit)
                {
                    ShutdownCore(disconnectVpn: true);
                }
            }
            catch { }
        };
        AppDomain.CurrentDomain.ProcessExit += (_, _) =>
        {
            try
            {
                if (ViewModel is null || ViewModel.DisconnectOnExit)
                {
                    ShutdownCore(disconnectVpn: true);
                }
            }
            catch { }
        };
        InitializeComponent();
    }

    protected override async void OnLaunched(LaunchActivatedEventArgs args)
    {
        var cmdArgs = Environment.GetCommandLineArgs();
        bool allowMulti = cmdArgs.Any(a => string.Equals(a, "--allow-multi", StringComparison.OrdinalIgnoreCase));

        // Enforce single instance so clicking VPangN icon while minimized to tray restores the existing window
        // instead of launching a second conflicting instance!
        if (!allowMulti)
        {
            _singleInstanceMutex = new Mutex(initiallyOwned: true, SingleInstanceMutexName, out bool isFirstInstance);
            if (!isFirstInstance)
            {
                try
                {
                    using var ev = EventWaitHandle.OpenExisting(ShowWindowEventName);
                    ev.Set();
                }
                catch { }
                Environment.Exit(0);
                return;
            }
            StartShowWindowListener();
        }

        var dispatcherQueue = DispatcherQueue.GetForCurrentThread();
        ViewModel = new MainViewModel(action =>
        {
            if (dispatcherQueue.HasThreadAccess) action();
            else dispatcherQueue.TryEnqueue(() => action());
        })
        {
            ManageWindowsSystemProxy = true
        };

        // Sweep any leftover temporary update ZIPs/scripts from prior sessions (zero storage waste)
        WindowsAutoUpdater.CleanupTempUpdates();

        ViewModel.ReconnectCoreRequested = ConnectCoreAsync;
        ViewModel.PrepareAppExitForUpdateRequested = async () =>
        {
            if (MainWin is not null)
            {
                await MainWin.ExitApplicationGracefullyAsync();
            }
        };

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

    private static void StartShowWindowListener()
    {
        try
        {
            _showWindowEvent = new EventWaitHandle(false, EventResetMode.AutoReset, ShowWindowEventName);
            var listenerThread = new Thread(() =>
            {
                while (_shutdownStarted == 0)
                {
                    try
                    {
                        if (_showWindowEvent.WaitOne())
                        {
                            if (_shutdownStarted != 0) break;
                            MainWin?.RestoreWindowFromAnyThread();
                        }
                    }
                    catch
                    {
                        break;
                    }
                }
            })
            {
                IsBackground = true,
                Name = "VPangN-SingleInstance-Listener"
            };
            listenerThread.Start();
        }
        catch { }
    }

    public static async Task ConnectCoreAsync(CancellationToken ct = default)
    {
        try
        {
            if (_coordinator is not null)
            {
                await _coordinator.DisconnectAsync(disconnectVpn: false);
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

    public static void ShutdownCore(bool disconnectVpn = true)
    {
        if (Interlocked.Exchange(ref _shutdownStarted, 1) != 0)
        {
            return;
        }
        try { _showWindowEvent?.Set(); } catch { }
        try
        {
            if (disconnectVpn && (ViewModel?.ManageWindowsSystemProxy ?? true))
            {
                WindowsSystemProxy.Clear();
            }
            var coord = _coordinator;
            if (coord is not null)
            {
                Task.Run(() => coord.DisconnectAsync(disconnectVpn)).Wait(TimeSpan.FromSeconds(3.5));
            }
        }
        catch { }
        try { _singleInstanceMutex?.Dispose(); } catch { }
    }
}
