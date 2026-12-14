package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/vpangn/vpangn/core/api"
	"github.com/vpangn/vpangn/core/schema"
	"github.com/vpangn/vpangn/core/service"
	"github.com/vpangn/vpangn/core/warp"
)

func main() {
	var (
		dataDir      = flag.String("data-dir", "", "VPangN local data directory (defaults to .vpangn or ProgramData\\VPangN in service mode)")
		listenAddr   = flag.String("listen", "127.0.0.1:29091", "Control API TCP listen address (empty to disable TCP when -pipe is set)")
		pipeName     = flag.String("pipe", "", "Optional Windows Named Pipe / UDS IPC path (e.g. \\\\.\\pipe\\vpangn-core)")
		authToken    = flag.String("token", "", "Optional Bearer auth token for Control API")
		serviceMode  = flag.Bool("service", false, "Run as Windows SCM background service (VPangNCoreService)")
		useDPAPI     = flag.Bool("dpapi", false, "Protect WARP keystore with Windows DPAPI")
		parentPID    = flag.Int("parent-pid", 0, "Optional parent UI PID to watch for crash/exit auto-disconnect")
		exportSchema = flag.String("export-schema", "", "Export VPangNConfig JSON Schema to file path and exit")
	)
	flag.Parse()

	if *exportSchema != "" {
		if err := schema.WriteJSONSchemaFile(*exportSchema); err != nil {
			log.Fatalf("export JSON schema failed: %v", err)
		}
		fmt.Printf("Exported VPangNConfig JSON Schema to %s\n", *exportSchema)
		return
	}

	// Track which flags were explicitly set on the CLI.
	explicitFlags := make(map[string]bool)
	flag.Visit(func(f *flag.Flag) {
		explicitFlags[f.Name] = true
	})

	isSCM, _ := service.IsWindowsService()
	inService := *serviceMode || isSCM

	resolvedDataDir := strings.TrimSpace(*dataDir)
	if resolvedDataDir == "" {
		if inService && runtime.GOOS == "windows" {
			programData := os.Getenv("ProgramData")
			if programData == "" {
				programData = `C:\ProgramData`
			}
			resolvedDataDir = filepath.Join(programData, "VPangN")
		} else {
			resolvedDataDir = ".vpangn"
		}
	}

	resolvedPipe := strings.TrimSpace(*pipeName)
	resolvedListen := strings.TrimSpace(*listenAddr)
	if inService {
		if resolvedPipe == "" {
			resolvedPipe = api.DefaultIPCPipeName
		}
		// In Windows Service mode, default to pure Named Pipe IPC with zero TCP port exposure
		// unless the administrator explicitly passed -listen.
		if !explicitFlags["listen"] {
			resolvedListen = ""
		}
	}
	if resolvedPipe == "" && resolvedListen == "" {
		resolvedListen = "127.0.0.1:29091"
	}

	enableDPAPI := *useDPAPI || (inService && runtime.GOOS == "windows")
	warpStore := warp.NewPlatformKeyStore(resolvedDataDir, enableDPAPI, inService)

	srv, err := api.NewServer(api.ServerOptions{
		DataDir:     resolvedDataDir,
		AuthToken:   *authToken,
		ServiceMode: inService,
		IPCPipeName: resolvedPipe,
		WarpStore:   warpStore,
	})
	if err != nil {
		log.Fatalf("init vpangn-core server: %v", err)
	}

	if inService {
		runAsWindowsService(srv, resolvedPipe, resolvedListen)
		return
	}

	if *parentPID > 0 {
		startParentProcessWatchdog(*parentPID, srv)
	}

	runConsoleMode(srv, resolvedPipe, resolvedListen)
}

func runAsWindowsService(srv *api.Server, pipeName, listenAddr string) {
	errCh := make(chan error, 2)
	err := service.RunWindowsService(service.Callbacks{
		OnStart: func(ctx context.Context) error {
			if pipeName != "" {
				ln, err := api.ListenIPC(pipeName)
				if err != nil {
					return err
				}
				go func() {
					log.Printf("%s（%s）service IPC listening on %s", api.ProductName, api.ProductSlogan, pipeName)
					if serveErr := srv.Serve(ln); serveErr != nil {
						errCh <- serveErr
					}
				}()
			}
			if listenAddr != "" {
				go func() {
					log.Printf("%s（%s）service TCP listening on http://%s", api.ProductName, api.ProductSlogan, listenAddr)
					if serveErr := srv.ListenAndServe(listenAddr); serveErr != nil {
						errCh <- serveErr
					}
				}()
			}
			return nil
		},
		OnStop: func(ctx context.Context) error {
			return srv.Shutdown(ctx)
		},
		OnPowerResume: func() {
			srv.TriggerPowerResume()
		},
	})
	if err != nil {
		log.Fatalf("windows service exited with error: %v", err)
	}
}

func runConsoleMode(srv *api.Server, pipeName, listenAddr string) {
	errCh := make(chan error, 2)
	if pipeName != "" {
		go func() {
			log.Printf("%s（%s）core IPC listening on %s", api.ProductName, api.ProductSlogan, pipeName)
			errCh <- srv.ListenAndServeIPC(pipeName)
		}()
	}
	if listenAddr != "" {
		go func() {
			log.Printf("%s（%s）core API listening on http://%s", api.ProductName, api.ProductSlogan, listenAddr)
			errCh <- srv.ListenAndServe(listenAddr)
		}()
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)

	select {
	case sig := <-sigCh:
		log.Printf("received signal %v, shutting down vpangn-core...", sig)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	case serveErr := <-errCh:
		if serveErr != nil {
			log.Fatalf("vpangn-core server error: %v", serveErr)
		}
	}
}
