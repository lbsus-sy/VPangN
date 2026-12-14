package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/sagernet/sing-box/adapter"
	"github.com/vpangn/vpangn/core/engine"
	"github.com/vpangn/vpangn/core/parser"
	"github.com/vpangn/vpangn/core/schema"
	"github.com/vpangn/vpangn/core/shields"
	"github.com/vpangn/vpangn/core/updater"
	"github.com/vpangn/vpangn/core/warp"
)

const (
	ProductName    = "VPangN"
	ProductSlogan  = "唯鵬鵬"
	CoreAPIVersion = "1.4.0"
)

// ServerOptions configures VPangN's local HTTP REST + WebSocket control server.
type ServerOptions struct {
	DataDir           string
	ConfigPath        string
	AuthToken         string
	ServiceMode       bool
	IPCPipeName       string
	InitialConfig     *schema.VPangNConfig
	Engine            engine.ProxyEngine
	PlatformInterface adapter.PlatformInterface
	EventSink         func(eventType string, data any)
	ShieldsManager    *shields.Manager
	ShieldsStats      *shields.StatsTracker
	WarpStore         warp.KeyStore
	WarpRegistrar     *warp.Registrar
	WarpScanner       *warp.Scanner
}

// Server exposes VPangN's local control API over HTTP REST and WebSocket (TCP, Named Pipe, or in-process mobile bridge).
type Server struct {
	mu                sync.RWMutex
	dataDir           string
	configPath        string
	authToken         string
	serviceMode       bool
	ipcPipeName       string
	cfg               *schema.VPangNConfig
	engine            engine.ProxyEngine
	platformInterface adapter.PlatformInterface
	eventSink         func(eventType string, data any)
	shieldMgr         *shields.Manager
	shieldStats       *shields.StatsTracker
	warpStore         warp.KeyStore
	warpReg           *warp.Registrar
	warpScanner       *warp.Scanner
	netWatch          *engine.NetworkWatchdog
	httpServers       []*http.Server
	hub               *wsHub
	stopBg            context.CancelFunc
	bgDone            chan struct{}
	unsubShields      func()
	unsubNetWatch     func()
	unsubLogs         func()
	customWarpScanner bool
	autoShieldsSync   bool
	bgCtx             context.Context
	shieldsSyncMu     sync.Mutex
}

// NewServer constructs a fully wired VPangN local control API Server.
func NewServer(opts ServerOptions) (*Server, error) {
	dataDir := opts.DataDir
	if dataDir == "" {
		dataDir = filepath.Join(os.TempDir(), "vpangn-data")
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}

	configPath := opts.ConfigPath
	if configPath == "" {
		configPath = filepath.Join(dataDir, "config.json")
	}

	shieldMgr := opts.ShieldsManager
	if shieldMgr == nil {
		shieldMgr = shields.NewManager(dataDir)
	}
	shieldStats := opts.ShieldsStats
	if shieldStats == nil {
		shieldStats = shields.NewStatsTracker(49152, filepath.Join(dataDir, "shields_stats.json"))
	}
	eng := opts.Engine
	if eng == nil {
		eng = engine.NewSingBoxEngine(shieldMgr, shieldStats)
	}
	warpStore := opts.WarpStore
	if warpStore == nil {
		warpStore = warp.NewEncryptedFileStore(filepath.Join(dataDir, "warp_vault.enc"), "")
	}
	warpReg := opts.WarpRegistrar
	if warpReg == nil {
		warpReg = warp.NewRegistrar()
	}
	warpScanner := opts.WarpScanner
	customWarpScanner := warpScanner != nil
	if warpScanner == nil {
		warpScanner = warp.NewScanner()
	}

	// Auto-prune orphaned fallback cache-*.db & leftover update temp files on startup (zero storage bloat)
	_, _ = updater.CleanupOrphanCacheFiles(dataDir)

	cfg := opts.InitialConfig
	if cfg == nil {
		loaded, err := loadConfigFile(configPath)
		if err == nil && loaded != nil {
			cfg = loaded
			if migrateLoadedConfig(cfg) {
				cfg.Touch()
				_ = saveConfigFile(configPath, cfg)
			}
		} else {
			cfg = schema.NewDefaultConfig()
		}
	}

	authToken := opts.AuthToken
	if authToken == "" {
		authToken = cfg.Engine.ControlAPI.AuthToken
	}

	s := &Server{
		dataDir:           dataDir,
		configPath:        configPath,
		authToken:         authToken,
		serviceMode:       opts.ServiceMode,
		ipcPipeName:       opts.IPCPipeName,
		cfg:               cfg,
		engine:            eng,
		platformInterface: opts.PlatformInterface,
		eventSink:         opts.EventSink,
		shieldMgr:         shieldMgr,
		shieldStats:       shieldStats,
		warpStore:         warpStore,
		warpReg:           warpReg,
		warpScanner:       warpScanner,
		customWarpScanner: customWarpScanner,
		netWatch: engine.NewNetworkWatchdog(func(reason string) error {
			return eng.ResetNetwork(reason)
		}),
		hub:    newWSHub(),
		bgDone: make(chan struct{}),
	}

	bgCtx, cancel := context.WithCancel(context.Background())
	s.bgCtx = bgCtx
	s.stopBg = cancel
	s.autoShieldsSync = opts.ShieldsManager == nil
	s.netWatch.Start(bgCtx)
	s.startTelemetryLoop(bgCtx)
	if s.autoShieldsSync && cfg.Shields.Level != schema.ShieldsOff {
		s.triggerShieldsSyncAsync(2 * time.Second)
	}

	return s, nil
}

// triggerShieldsSyncAsync asynchronously fetches full remote AdGuard DNS, OISD & HaGeZi Multi PRO rule sets
// whenever active lists are still on offline seeds (< 1000 rules) or >24h old, falling back through the live
// proxy if direct network access is blocked, and hot-reloading the engine seamlessly once compiled.
func (s *Server) triggerShieldsSyncAsync(initialDelay time.Duration) {
	if !s.autoShieldsSync || s.bgCtx == nil {
		return
	}
	go func() {
		ctx := s.bgCtx
		if initialDelay > 0 {
			select {
			case <-ctx.Done():
				return
			case <-time.After(initialDelay):
			}
		}
		if !s.shieldsSyncMu.TryLock() {
			return
		}
		defer s.shieldsSyncMu.Unlock()

		s.mu.RLock()
		shieldsCopy := s.cfg.Shields
		shieldsCopy.Lists = append([]schema.ShieldListConfig(nil), s.cfg.Shields.Lists...)
		s.mu.RUnlock()

		if shieldsCopy.Level == schema.ShieldsOff {
			return
		}
		needsSync := false
		for _, l := range shields.ActiveLists(&shieldsCopy) {
			if l.RuleCount < 1000 || strings.TrimSpace(l.LastUpdated) == "" {
				needsSync = true
				break
			}
			if ts, err := time.Parse(time.RFC3339, l.LastUpdated); err != nil || time.Since(ts) > 24*time.Hour {
				needsSync = true
				break
			}
		}
		if !needsSync {
			return
		}

		syncCtx, cancel := context.WithTimeout(ctx, 75*time.Second)
		defer cancel()
		summary := s.shieldMgr.UpdateAllActiveListsWithClient(syncCtx, &shieldsCopy, s.proxyFallbackHTTPClient())
		if ctx.Err() != nil {
			return
		}
		if summary.UpdatedCount > 0 {
			s.mu.Lock()
			s.cfg.Shields.Lists = shieldsCopy.Lists
			s.cfg.Touch()
			_ = saveConfigFile(s.configPath, s.cfg)
			cfgCopy, _ := s.cfg.Clone()
			s.mu.Unlock()

			if lb := s.engine.LogBuffer(); lb != nil {
				lb.Append("info", "shields", fmt.Sprintf("已於背景自動同步最新去廣告規則庫（共 %d 條規則）", summary.TotalRules))
			}
			s.reloadIfRunning(ctx, cfgCopy)
			s.broadcast(WSEvent{Type: "shields_updated", Data: summary})
		}
	}()
}

func (s *Server) broadcast(ev WSEvent) {
	s.hub.Broadcast(ev)
	if s.eventSink != nil {
		s.eventSink(ev.Type, ev.Data)
	}
}

func (s *Server) startOptions(warpAcc *warp.Account) engine.StartOptions {
	return engine.StartOptions{
		WarpAccount:       warpAcc,
		PlatformInterface: s.platformInterface,
	}
}

func (s *Server) startTelemetryLoop(ctx context.Context) {
	shieldCh, unsub := s.shieldStats.Subscribe()
	s.unsubShields = unsub
	netCh, unsubNet := s.netWatch.Subscribe()
	s.unsubNetWatch = unsubNet
	var logCh <-chan engine.LogEntry
	if lb := s.engine.LogBuffer(); lb != nil {
		ch, unsubLog := lb.Subscribe()
		logCh = ch
		s.unsubLogs = unsubLog
	}

	go func() {
		defer close(s.bgDone)
		ticker := time.NewTicker(1 * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case ev, ok := <-shieldCh:
				if !ok {
					return
				}
				s.broadcast(WSEvent{
					Type: "shields_pulse",
					Data: map[string]any{
						"event": ev,
						"stats": s.shieldStats.Snapshot(10),
					},
				})
			case netEv, ok := <-netCh:
				if !ok {
					return
				}
				s.broadcast(WSEvent{
					Type: "network_recovery",
					Data: netEv,
				})
			case logEv, ok := <-logCh:
				if !ok {
					logCh = nil
					continue
				}
				s.broadcast(WSEvent{
					Type: "log",
					Data: logEv,
				})
			case <-ticker.C:
				if s.engine.Status().Running {
					s.broadcast(WSEvent{
						Type: "traffic",
						Data: s.engine.TrafficSnapshot(),
					})
				}
			}
		}
	}()
}

// Handler builds the HTTP router for all REST endpoints and the WebSocket event stream.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/v1/health", s.handleHealth)
	mux.HandleFunc("GET /api/v1/status", s.withAuth(s.handleStatus))
	mux.HandleFunc("POST /api/v1/connect", s.withAuth(s.handleConnect))
	mux.HandleFunc("POST /api/v1/disconnect", s.withAuth(s.handleDisconnect))
	mux.HandleFunc("POST /api/v1/reload", s.withAuth(s.handleReload))

	mux.HandleFunc("PUT /api/v1/groups/{tag}/select", s.withAuth(s.handleSelectOutbound))

	mux.HandleFunc("GET /api/v1/config", s.withAuth(s.handleGetConfig))
	mux.HandleFunc("PUT /api/v1/config", s.withAuth(s.handlePutConfig))
	mux.HandleFunc("POST /api/v1/config/validate", s.withAuth(s.handleValidateConfig))
	mux.HandleFunc("GET /api/v1/config/schema", s.withAuth(s.handleGetJSONSchema))

	mux.HandleFunc("POST /api/v1/import/uri", s.withAuth(s.handleImportURI))
	mux.HandleFunc("POST /api/v1/import/subscription", s.withAuth(s.handleImportSubscription))
	mux.HandleFunc("POST /api/v1/subscriptions/{id}/update", s.withAuth(s.handleUpdateSubscription))
	mux.HandleFunc("POST /api/v1/subscriptions/update-all", s.withAuth(s.handleUpdateAllSubscriptions))
	mux.HandleFunc("DELETE /api/v1/subscriptions/{id}", s.withAuth(s.handleDeleteSubscription))
	mux.HandleFunc("POST /api/v1/rules/convert-qx", s.withAuth(s.handleConvertQX))

	mux.HandleFunc("POST /api/v1/nodes/ping", s.withAuth(s.handlePingNodes))
	mux.HandleFunc("POST /api/v1/nodes/speedtest", s.withAuth(s.handleSpeedTestNodes))
	mux.HandleFunc("POST /api/v1/nodes/sort", s.withAuth(s.handleSortNodes))
	mux.HandleFunc("POST /api/v1/nodes/deduplicate", s.withAuth(s.handleDeduplicateNodes))
	mux.HandleFunc("POST /api/v1/nodes/prune-dead", s.withAuth(s.handlePruneDeadNodes))
	mux.HandleFunc("GET /api/v1/nodes/{id}/uri", s.withAuth(s.handleExportNodeURI))

	mux.HandleFunc("POST /api/v1/warp/register", s.withAuth(s.handleWarpRegister))
	mux.HandleFunc("POST /api/v1/warp/scan", s.withAuth(s.handleWarpScan))

	mux.HandleFunc("PUT /api/v1/shields/level", s.withAuth(s.handleSetShieldsLevel))
	mux.HandleFunc("GET /api/v1/shields/stats", s.withAuth(s.handleShieldsStats))
	mux.HandleFunc("POST /api/v1/shields/update", s.withAuth(s.handleUpdateShields))

	mux.HandleFunc("POST /api/v1/routing/test", s.withAuth(s.handleTestRuleMatch))
	mux.HandleFunc("PUT /api/v1/routing/mode", s.withAuth(s.handleSetRoutingMode))

	mux.HandleFunc("GET /api/v1/system/status", s.withAuth(s.handleSystemStatus))
	mux.HandleFunc("GET /api/v1/system/ip-check", s.withAuth(s.handleCheckExitIP))
	mux.HandleFunc("GET /api/v1/system/active-delay", s.withAuth(s.handleActiveDelay))
	mux.HandleFunc("PUT /api/v1/system/tun", s.withAuth(s.handleSetTun))
	mux.HandleFunc("PUT /api/v1/system/proxy", s.withAuth(s.handleSetSystemProxy))
	mux.HandleFunc("POST /api/v1/system/reset-network", s.withAuth(s.handleResetNetwork))
	mux.HandleFunc("POST /api/v1/system/clear-cache", s.withAuth(s.handleClearCache))
	mux.HandleFunc("GET /api/v1/system/update-check", s.withAuth(s.handleCheckUpdate))

	mux.HandleFunc("GET /api/v1/logs", s.withAuth(s.handleGetLogs))
	mux.HandleFunc("DELETE /api/v1/logs", s.withAuth(s.handleClearLogs))
	mux.HandleFunc("GET /api/v1/connections", s.withAuth(s.handleGetConnections))

	mux.HandleFunc("GET /api/v1/ws/events", s.withAuth(s.handleWSEvents))

	return mux
}

// Serve binds the HTTP server to an existing net.Listener (TCP loopback, Named Pipe, or UDS).
func (s *Server) Serve(ln net.Listener) error {
	srv := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	s.mu.Lock()
	s.httpServers = append(s.httpServers, srv)
	s.mu.Unlock()
	err := srv.Serve(ln)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// ListenAndServeIPC binds the Control API on a Windows Named Pipe (or Unix Domain Socket).
func (s *Server) ListenAndServeIPC(pipeName string) error {
	ln, err := ListenIPC(pipeName)
	if err != nil {
		return err
	}
	s.mu.Lock()
	if pipeName == "" {
		s.ipcPipeName = DefaultIPCPipeName
	} else {
		s.ipcPipeName = pipeName
	}
	s.mu.Unlock()
	return s.Serve(ln)
}

// TriggerPowerResume resets stale connections immediately when Windows resumes from sleep.
func (s *Server) TriggerPowerResume() {
	if s.netWatch != nil {
		s.netWatch.TriggerRecovery("power_resume")
	}
}

// ListenAndServe listens on addr (defaults to 127.0.0.1:29091).
func (s *Server) ListenAndServe(addr string) error {
	if addr == "" {
		addr = "127.0.0.1:29091"
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	return s.Serve(ln)
}

// Shutdown stops all HTTP listeners, background telemetry goroutines, watchdog, WebSocket hub, and proxy engine.
func (s *Server) Shutdown(ctx context.Context) error {
	if s.stopBg != nil {
		s.stopBg()
	}
	if s.netWatch != nil {
		s.netWatch.Stop()
	}
	if s.unsubShields != nil {
		s.unsubShields()
	}
	if s.unsubNetWatch != nil {
		s.unsubNetWatch()
	}
	if s.unsubLogs != nil {
		s.unsubLogs()
	}
	<-s.bgDone
	s.hub.CloseAll()

	_ = s.engine.Stop()

	s.mu.RLock()
	servers := make([]*http.Server, len(s.httpServers))
	copy(servers, s.httpServers)
	s.mu.RUnlock()

	var firstErr error
	for _, srv := range servers {
		if err := srv.Shutdown(ctx); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (s *Server) withAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.authToken != "" {
			token := ""
			if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
				token = strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
			}
			if token == "" {
				token = r.URL.Query().Get("token")
			}
			if token != s.authToken {
				writeError(w, http.StatusUnauthorized, "unauthorized: invalid or missing bearer token")
				return
			}
		}
		next(w, r)
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"product": ProductName,
		"slogan":  ProductSlogan,
		"version": CoreAPIVersion,
	})
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"engine":  s.engine.Status(),
		"traffic": s.engine.TrafficSnapshot(),
		"shields": s.shieldStats.Snapshot(5),
	})
}

func (s *Server) handleConnect(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	cfg, err := s.cfg.Clone()
	s.mu.RUnlock()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	var warpAcc *warp.Account
	if cfg.Warp.Enabled {
		if acc, loadErr := s.warpStore.Load(); loadErr == nil {
			warpAcc = acc
		} else if cfg.Warp.AutoRegister {
			if acc, _, regErr := warp.EnsureAccount(r.Context(), s.warpStore, s.warpReg); regErr == nil {
				warpAcc = acc
				s.mu.Lock()
				s.cfg.Warp.AccountRef = acc.AccountID
				s.cfg.Touch()
				_ = saveConfigFile(s.configPath, s.cfg)
				s.mu.Unlock()
			} else if len(cfg.Nodes) == 0 {
				writeError(w, http.StatusBadGateway, fmt.Sprintf("auto-register WARP failed: %v", regErr))
				return
			}
		}
	}

	// If TUN was previously enabled under an elevated session but user now runs without Admin/Service,
	// seamlessly fall back to non-admin User-Mode Proxy instead of failing to connect!
	if cfg.Engine.TUN.Enabled && !IsProcessElevated() && s.platformInterface == nil {
		cfg.Engine.TUN.Enabled = false
		cfg.Engine.MixedInbound.Enabled = true
		cfg.Engine.MixedInbound.SetSystemProxy = true
		s.mu.Lock()
		s.cfg.Engine.TUN.Enabled = false
		s.cfg.Engine.MixedInbound.Enabled = true
		s.cfg.Engine.MixedInbound.SetSystemProxy = true
		s.cfg.Touch()
		_ = saveConfigFile(s.configPath, s.cfg)
		s.mu.Unlock()
		if lb := s.engine.LogBuffer(); lb != nil {
			lb.Append("warn", "core", "未以管理員或背景服務運行，已自動降級為免管理員系統代理模式連線")
		}
	}

	if err := s.engine.Start(r.Context(), cfg, s.startOptions(warpAcc)); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	// Retry Shields rule-set sync through the live proxy if initial offline/pre-connect sync had not completed
	if cfg.Shields.Level != schema.ShieldsOff {
		s.triggerShieldsSyncAsync(1 * time.Second)
	}

	st := s.engine.Status()
	s.broadcast(WSEvent{Type: "status", Data: st})
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleDisconnect(w http.ResponseWriter, r *http.Request) {
	if err := s.engine.Stop(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	st := s.engine.Status()
	s.broadcast(WSEvent{Type: "status", Data: st})
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleReload(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	cfg, err := s.cfg.Clone()
	s.mu.RUnlock()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var warpAcc *warp.Account
	if cfg.Warp.Enabled {
		warpAcc, _ = s.warpStore.Load()
	}
	if err := s.engine.Reload(r.Context(), cfg, s.startOptions(warpAcc)); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	st := s.engine.Status()
	s.broadcast(WSEvent{Type: "status", Data: st})
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleSelectOutbound(w http.ResponseWriter, r *http.Request) {
	groupTag := r.PathValue("tag")
	var req struct {
		Outbound string `json:"outbound"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Outbound) == "" {
		writeError(w, http.StatusBadRequest, "request body requires non-empty 'outbound'")
		return
	}

	start := time.Now()
	if err := s.engine.SwitchGroupOutbound(groupTag, req.Outbound); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	switchMs := time.Since(start).Microseconds()

	// Persist selected outbound in VPangNConfig
	s.mu.Lock()
	if g := s.cfg.FindGroupByTag(groupTag); g != nil {
		g.Selected = req.Outbound
	}
	if groupTag == s.cfg.Meta.SelectedGroup {
		s.cfg.Meta.SelectedNodeID = req.Outbound
	}
	s.cfg.Touch()
	_ = saveConfigFile(s.configPath, s.cfg)
	s.mu.Unlock()

	st := s.engine.Status()
	s.broadcast(WSEvent{Type: "status", Data: st})
	writeJSON(w, http.StatusOK, map[string]any{
		"switched":        true,
		"group":           groupTag,
		"outbound":        req.Outbound,
		"switch_microsec": switchMs,
		"status":          st,
	})
}

func (s *Server) handleGetConfig(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	cfg := s.cfg
	s.mu.RUnlock()
	writeJSON(w, http.StatusOK, cfg)
}

func (s *Server) handlePutConfig(w http.ResponseWriter, r *http.Request) {
	var newCfg schema.VPangNConfig
	if err := json.NewDecoder(r.Body).Decode(&newCfg); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid config JSON: %v", err))
		return
	}
	valRes := schema.Validate(&newCfg)
	if !valRes.Valid {
		writeJSON(w, http.StatusUnprocessableEntity, valRes)
		return
	}
	newCfg.Touch()

	s.mu.Lock()
	s.cfg = &newCfg
	err := saveConfigFile(s.configPath, s.cfg)
	s.mu.Unlock()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if r.URL.Query().Get("reload") == "true" && s.engine.Status().Running {
		var warpAcc *warp.Account
		if newCfg.Warp.Enabled {
			warpAcc, _ = s.warpStore.Load()
		}
		if err := s.engine.Reload(r.Context(), &newCfg, s.startOptions(warpAcc)); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"saved":      true,
		"validation": valRes,
		"config":     &newCfg,
	})
}

func (s *Server) handleValidateConfig(w http.ResponseWriter, r *http.Request) {
	var candidate schema.VPangNConfig
	if err := json.NewDecoder(r.Body).Decode(&candidate); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid config JSON: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, schema.Validate(&candidate))
}

func (s *Server) handleGetJSONSchema(w http.ResponseWriter, r *http.Request) {
	raw, err := schema.GenerateJSONSchema()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/schema+json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func (s *Server) handleImportURI(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text        string `json:"text"`
		AddToConfig bool   `json:"add_to_config"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	nodes, warnings := parser.ParseAutoContent(req.Text)
	if req.AddToConfig && len(nodes) > 0 {
		s.mu.Lock()
		deduped := deduplicateNodeTagsAgainstExisting(s.cfg.Nodes, nodes)
		s.cfg.Nodes = append(s.cfg.Nodes, deduped...)
		s.cfg.Touch()
		_ = saveConfigFile(s.configPath, s.cfg)
		cfgCopy, _ := s.cfg.Clone()
		s.mu.Unlock()
		nodes = deduped

		s.reloadIfRunning(r.Context(), cfgCopy)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"count":    len(nodes),
		"nodes":    nodes,
		"warnings": warnings,
	})
}

func (s *Server) handleImportSubscription(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL         string `json:"url"`
		Name        string `json:"name"`
		UserAgent   string `json:"user_agent"`
		AddToConfig bool   `json:"add_to_config"`
		AutoSelect  *bool  `json:"auto_select,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.URL) == "" {
		writeError(w, http.StatusBadRequest, "request requires subscription 'url'")
		return
	}
	res, err := parser.FetchSubscription(r.Context(), nil, req.URL, req.UserAgent)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	var savedSub *schema.SubscriptionConfig
	if req.AddToConfig && len(res.Nodes) > 0 {
		autoSel := true
		if req.AutoSelect != nil {
			autoSel = *req.AutoSelect
		}
		s.mu.Lock()
		sub := s.upsertSubscriptionLocked("", req.Name, req.URL, req.UserAgent, res, autoSel)
		savedSub = &sub
		cfgCopy, _ := s.cfg.Clone()
		s.mu.Unlock()

		if lb := s.engine.LogBuffer(); lb != nil {
			lb.Append("info", "core", fmt.Sprintf("已匯入訂閱「%s」（%d 個節點，自動最快群組 %s）", sub.Name, sub.NodeCount, sub.AutoGroupTag))
		}
		s.reloadIfRunning(r.Context(), cfgCopy)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"subscription": savedSub,
		"title":        res.Title,
		"nodes":        res.Nodes,
		"traffic_info": res.Traffic,
		"warnings":     res.Warnings,
	})
}

func (s *Server) handleConvertQX(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Tag          string `json:"tag"`
		Name         string `json:"name"`
		Content      string `json:"content"`
		SaveToConfig bool   `json:"save_to_config"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Tag) == "" {
		writeError(w, http.StatusBadRequest, "request requires 'tag' and 'content'")
		return
	}

	parsed := parser.ParseQuantumultXRules(req.Content)
	outPath := filepath.Join(s.dataDir, "rules", req.Tag+".srs")
	if err := parser.CompileToSRSFile(parsed, outPath); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	rsEntry := schema.RuleSetConfig{
		Tag:            req.Tag,
		Name:           req.Name,
		SourceType:     "qx_inline",
		Format:         "quantumult_x",
		LocalSRSPath:   outPath,
		RuleCount:      parsed.TotalCount,
		LastCompiledAt: time.Now().UTC().Format(time.RFC3339),
	}
	if req.SaveToConfig {
		s.mu.Lock()
		replaced := false
		for i := range s.cfg.Routing.RuleSets {
			if s.cfg.Routing.RuleSets[i].Tag == req.Tag {
				s.cfg.Routing.RuleSets[i] = rsEntry
				replaced = true
				break
			}
		}
		if !replaced {
			s.cfg.Routing.RuleSets = append(s.cfg.Routing.RuleSets, rsEntry)
		}
		s.cfg.Touch()
		_ = saveConfigFile(s.configPath, s.cfg)
		s.mu.Unlock()
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"rule_set": rsEntry,
		"parsed":   parsed,
	})
}

func (s *Server) handlePingNodes(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Tags           []string `json:"tags"`
		SubscriptionID string   `json:"subscription_id"`
		Mode           string   `json:"mode"` // tcping | real | both
		TestURL        string   `json:"test_url"`
		TimeoutMs      int      `json:"timeout_ms"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "" {
		mode = "tcping"
	}
	timeout := time.Duration(req.TimeoutMs) * time.Millisecond
	if timeout <= 0 {
		if mode == "tcping" {
			timeout = 3 * time.Second
		} else {
			timeout = 5 * time.Second
		}
	}

	s.mu.RLock()
	cfg, _ := s.cfg.Clone()
	s.mu.RUnlock()

	tags := req.Tags
	if len(tags) == 0 && strings.TrimSpace(req.SubscriptionID) != "" {
		for _, n := range cfg.Nodes {
			if n.SubscriptionID == req.SubscriptionID {
				tags = append(tags, n.Tag)
			}
		}
	}

	results := s.engine.TestNodes(r.Context(), cfg, tags, mode, req.TestURL, timeout)

	// Persist measured TCPing / Real Delay back to VPangNConfig so sort/prune/UI stay synced
	byTag := make(map[string]engine.NodePingResult, len(results))
	for _, res := range results {
		byTag[res.Tag] = res
	}
	s.mu.Lock()
	for i := range s.cfg.Nodes {
		if res, ok := byTag[s.cfg.Nodes[i].Tag]; ok {
			if mode == "tcping" || mode == "both" {
				if res.TCPingMs > 0 {
					s.cfg.Nodes[i].LastLatencyMs = res.TCPingMs
				} else if mode == "tcping" && res.Reachable {
					s.cfg.Nodes[i].LastLatencyMs = res.LatencyMs
				} else {
					s.cfg.Nodes[i].LastLatencyMs = -1
				}
			}
			if mode == "real" || mode == "both" {
				if res.RealDelayMs > 0 {
					s.cfg.Nodes[i].LastRealDelayMs = res.RealDelayMs
				} else {
					s.cfg.Nodes[i].LastRealDelayMs = -1
				}
			}
		}
	}
	s.cfg.Touch()
	_ = saveConfigFile(s.configPath, s.cfg)
	s.mu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{"mode": mode, "results": results})
}

func (s *Server) handleWarpRegister(w http.ResponseWriter, r *http.Request) {
	acc, newlyCreated, err := warp.EnsureAccount(r.Context(), s.warpStore, s.warpReg)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	s.mu.Lock()
	s.cfg.Warp.AccountRef = acc.AccountID
	s.cfg.Touch()
	_ = saveConfigFile(s.configPath, s.cfg)
	s.mu.Unlock()

	// Convert []uint8 (which encoding/json marshals as Base64 string!) into []int for C# / Kotlin List<int>.
	reservedInts := make([]int, len(acc.Reserved))
	for i, b := range acc.Reserved {
		reservedInts[i] = int(b)
	}

	// Never expose plaintext PrivateKey or AccessToken over HTTP API
	writeJSON(w, http.StatusOK, map[string]any{
		"newly_registered": newlyCreated,
		"account_id":       acc.AccountID,
		"public_key":       acc.PublicKey,
		"ipv4":             acc.IPv4,
		"ipv6":             acc.IPv6,
		"reserved":         reservedInts,
		"endpoint_host":    acc.EndpointHost,
		"endpoint_port":    acc.EndpointPort,
	})
}

func (s *Server) handleWarpScan(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CIDRs         []string `json:"cidrs"`
		MaxCandidates int      `json:"max_candidates"`
		ApplyBest     bool     `json:"apply_best"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	s.mu.RLock()
	cidrs := req.CIDRs
	if len(cidrs) == 0 {
		cidrs = s.cfg.Warp.Endpoint.PreferredCIDRs
	}
	warpMTU := s.cfg.Warp.MTU
	s.mu.RUnlock()

	var results []warp.ScanResult
	if s.customWarpScanner {
		candidates := warp.SampleCandidates(cidrs, warp.DefaultWARPPorts(), req.MaxCandidates)
		results = s.warpScanner.Scan(r.Context(), candidates)
	} else {
		// Ensure WARP credentials exist so we probe endpoints with REAL WireGuard handshakes + warp=on verification!
		acc, _, err := warp.EnsureAccount(r.Context(), s.warpStore, s.warpReg)
		if err != nil {
			writeError(w, http.StatusBadGateway, fmt.Sprintf("register WARP account before scanning: %v", err))
			return
		}
		candidates := warp.CuratedWARPCandidates()
		maxCand := req.MaxCandidates
		if maxCand <= 0 || maxCand > 12 {
			maxCand = 8
		}
		if len(candidates) > maxCand {
			candidates = candidates[:maxCand]
		}
		realScanner := &warp.Scanner{
			Timeout:     4 * time.Second,
			Concurrency: 4,
			Prober: func(pCtx context.Context, ip string, port uint16) (time.Duration, error) {
				rtt, _, verifyErr := engine.VerifyWarpEndpoint(pCtx, acc, ip, port, warpMTU, 4*time.Second)
				return rtt, verifyErr
			},
		}
		results = realScanner.Scan(r.Context(), candidates)
	}

	var best *warp.ScanResult
	for i := range results {
		if results[i].Reachable {
			best = &results[i]
			break
		}
	}
	if req.ApplyBest && best != nil {
		s.mu.Lock()
		s.cfg.Warp.Endpoint.Address = best.IP
		s.cfg.Warp.Endpoint.Port = int(best.Port)
		s.cfg.Warp.Endpoint.LastLatencyMs = best.LatencyMs
		s.cfg.Touch()
		_ = saveConfigFile(s.configPath, s.cfg)
		cfgCopy, _ := s.cfg.Clone()
		s.mu.Unlock()

		if lb := s.engine.LogBuffer(); lb != nil {
			lb.Append("info", "warp", fmt.Sprintf("WARP 實連測速完成，已套用最佳端點 %s:%d (%d ms · warp=on)", best.IP, best.Port, best.LatencyMs))
		}
		s.reloadIfRunning(r.Context(), cfgCopy)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"best":    best,
		"results": results,
	})
}

func (s *Server) handleSetShieldsLevel(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Level           string `json:"level"`
		BlockQUICForAds *bool  `json:"block_quic_for_ads,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	switch req.Level {
	case schema.ShieldsOff, schema.ShieldsStandard, schema.ShieldsAggressive:
	default:
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid shields level %q", req.Level))
		return
	}

	s.mu.Lock()
	s.cfg.Shields.Level = req.Level
	if req.BlockQUICForAds != nil {
		s.cfg.Shields.BlockQUICForAds = *req.BlockQUICForAds
	}
	s.cfg.Touch()
	_ = saveConfigFile(s.configPath, s.cfg)
	cfgCopy, _ := s.cfg.Clone()
	s.mu.Unlock()

	if s.engine.Status().Running {
		var warpAcc *warp.Account
		if cfgCopy.Warp.Enabled {
			warpAcc, _ = s.warpStore.Load()
		}
		if err := s.engine.Reload(r.Context(), cfgCopy, s.startOptions(warpAcc)); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}

	if cfgCopy.Shields.Level != schema.ShieldsOff {
		s.triggerShieldsSyncAsync(500 * time.Millisecond)
	}

	st := s.engine.Status()
	s.broadcast(WSEvent{Type: "status", Data: st})
	writeJSON(w, http.StatusOK, map[string]any{
		"level":              cfgCopy.Shields.Level,
		"block_quic_for_ads": cfgCopy.Shields.BlockQUICForAds,
		"status":             st,
	})
}

func (s *Server) handleShieldsStats(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.shieldStats.Snapshot(10))
}

func (s *Server) handleTestRuleMatch(w http.ResponseWriter, r *http.Request) {
	var query engine.RuleMatchQuery
	if err := json.NewDecoder(r.Body).Decode(&query); err != nil {
		writeError(w, http.StatusBadRequest, "invalid rule test query")
		return
	}
	s.mu.RLock()
	cfg, _ := s.cfg.Clone()
	s.mu.RUnlock()

	res := s.engine.TestRuleMatch(cfg, query)
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleSystemStatus(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	cfgCopy, _ := s.cfg.Clone()
	serviceMode := s.serviceMode
	pipeName := s.ipcPipeName
	s.mu.RUnlock()

	elevated := IsProcessElevated()
	audit := engine.AuditDNSLeakProtection(cfgCopy)
	var wdStatus engine.NetworkWatchdogStatus
	if s.netWatch != nil {
		wdStatus = s.netWatch.Status()
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"service_mode":     serviceMode,
		"elevated":         elevated,
		"wintun_embedded":  true,
		"tun_available":    elevated,
		"tun_enabled":      cfgCopy.Engine.TUN.Enabled,
		"set_system_proxy": cfgCopy.Engine.MixedInbound.SetSystemProxy,
		"strict_route":     cfgCopy.Engine.TUN.StrictRoute,
		"prevent_dns_leak": cfgCopy.DNS.PreventLeak,
		"ipc_pipe":         pipeName,
		"dns_leak_audit":   audit,
		"network_watchdog": wdStatus,
	})
}

func (s *Server) handleSetSystemProxy(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SetSystemProxy bool `json:"set_system_proxy"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	s.mu.Lock()
	s.cfg.Engine.MixedInbound.SetSystemProxy = req.SetSystemProxy
	s.cfg.Touch()
	_ = saveConfigFile(s.configPath, s.cfg)
	cfgCopy, _ := s.cfg.Clone()
	s.mu.Unlock()

	if s.engine.Status().Running {
		var warpAcc *warp.Account
		if cfgCopy.Warp.Enabled {
			warpAcc, _ = s.warpStore.Load()
		}
		if err := s.engine.Reload(r.Context(), cfgCopy, s.startOptions(warpAcc)); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}

	st := s.engine.Status()
	s.broadcast(WSEvent{Type: "status", Data: st})
	writeJSON(w, http.StatusOK, map[string]any{
		"set_system_proxy": cfgCopy.Engine.MixedInbound.SetSystemProxy,
		"status":           st,
	})
}

func (s *Server) handleSetTun(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled        bool  `json:"enabled"`
		StrictRoute    *bool `json:"strict_route,omitempty"`
		PreventDNSLeak *bool `json:"prevent_dns_leak,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.Enabled && !IsProcessElevated() && s.platformInterface == nil {
		writeError(w, http.StatusForbidden, "啟用 WinTUN 全域通道需要安裝並啟動 VPangN 背景系統服務（VPangNCoreService）或以系統管理員權限運行")
		return
	}

	s.mu.Lock()
	s.cfg.Engine.TUN.Enabled = req.Enabled
	if req.StrictRoute != nil {
		s.cfg.Engine.TUN.StrictRoute = *req.StrictRoute
	} else if req.Enabled {
		s.cfg.Engine.TUN.StrictRoute = true
		s.cfg.Engine.TUN.AutoRoute = true
	}
	if req.PreventDNSLeak != nil {
		s.cfg.DNS.PreventLeak = *req.PreventDNSLeak
	}
	s.cfg.Touch()
	_ = saveConfigFile(s.configPath, s.cfg)
	cfgCopy, _ := s.cfg.Clone()
	s.mu.Unlock()

	if s.engine.Status().Running {
		var warpAcc *warp.Account
		if cfgCopy.Warp.Enabled {
			warpAcc, _ = s.warpStore.Load()
		}
		if err := s.engine.Reload(r.Context(), cfgCopy, s.startOptions(warpAcc)); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}

	st := s.engine.Status()
	s.broadcast(WSEvent{Type: "status", Data: st})
	writeJSON(w, http.StatusOK, map[string]any{
		"tun_enabled":      cfgCopy.Engine.TUN.Enabled,
		"strict_route":     cfgCopy.Engine.TUN.StrictRoute,
		"prevent_dns_leak": cfgCopy.DNS.PreventLeak,
		"dns_leak_audit":   engine.AuditDNSLeakProtection(cfgCopy),
		"status":           st,
	})
}

func (s *Server) handleResetNetwork(w http.ResponseWriter, r *http.Request) {
	ev := s.netWatch.TriggerRecovery("manual_api")
	writeJSON(w, http.StatusOK, ev)
}

var wsUpgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 4096,
	CheckOrigin: func(r *http.Request) bool {
		// Local desktop/mobile control server (protected by loopback bind + Bearer token)
		return true
	},
}

func (s *Server) handleWSEvents(w http.ResponseWriter, r *http.Request) {
	conn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}

	client := s.hub.Add(conn)
	// Push initial state snapshot immediately on connect
	client.Send(WSEvent{
		Type: "snapshot",
		Data: map[string]any{
			"engine":  s.engine.Status(),
			"traffic": s.engine.TrafficSnapshot(),
			"shields": s.shieldStats.Snapshot(10),
		},
	})

	go client.writeLoop()
	client.readDrainLoop(func() {
		s.hub.Remove(client)
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{
		"error": msg,
	})
}

func saveConfigFile(path string, cfg *schema.VPangNConfig) error {
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func loadConfigFile(path string) (*schema.VPangNConfig, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cfg schema.VPangNConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}
