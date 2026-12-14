package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/include"
	sbLog "github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/protocol/group"
	singService "github.com/sagernet/sing/service"
	"github.com/vpangn/vpangn/core/schema"
	"github.com/vpangn/vpangn/core/shields"
)

// SingBoxEngine embeds sing-box v1.14+ as VPangN's primary proxy engine, providing
// zero-restart selector hot-switching, Shields tracking, and optional XrayAdapter bridging.
type SingBoxEngine struct {
	mu              sync.RWMutex
	instance        *box.Box
	cfg             *schema.VPangNConfig
	shieldMgr       *shields.Manager
	shieldStats     *shields.StatsTracker
	xray            *XrayAdapter
	tracker         *TelemetryTracker
	logs            *LogBuffer
	compiledShields []shields.CompiledShieldSet
	startedAt       time.Time
	running         bool
	startCount      atomic.Int64
}

var _ ProxyEngine = (*SingBoxEngine)(nil)

// NewSingBoxEngine creates a new SingBoxEngine bound to a Shields Manager and StatsTracker.
func NewSingBoxEngine(shieldMgr *shields.Manager, shieldStats *shields.StatsTracker) *SingBoxEngine {
	lb := NewLogBuffer(300)
	lb.Append("info", "core", "VPangN（唯鵬鵬）sing-box 引擎已初始化")
	return &SingBoxEngine{
		shieldMgr:   shieldMgr,
		shieldStats: shieldStats,
		xray:        NewXrayAdapter(),
		tracker:     NewTelemetryTracker(shieldStats),
		logs:        lb,
	}
}

type singBoxLogWriter struct {
	buf *LogBuffer
}

func (w *singBoxLogWriter) WriteMessage(level sbLog.Level, message string) {
	if w.buf == nil {
		return
	}
	lvl := "info"
	switch level {
	case sbLog.LevelFatal, sbLog.LevelPanic, sbLog.LevelError:
		lvl = "error"
	case sbLog.LevelWarn:
		lvl = "warn"
	case sbLog.LevelDebug, sbLog.LevelTrace:
		lvl = "debug"
	}
	w.buf.Append(lvl, "sing-box", message)
}

// LogBuffer exposes the live core log ring buffer for API/WebSocket diagnostics.
func (e *SingBoxEngine) LogBuffer() *LogBuffer {
	return e.logs
}

// ActiveConnections returns currently active TCP/UDP connections tracked by the router.
func (e *SingBoxEngine) ActiveConnections() []ActiveConnectionInfo {
	e.mu.RLock()
	tr := e.tracker
	e.mu.RUnlock()
	if tr == nil {
		return []ActiveConnectionInfo{}
	}
	return tr.ActiveConnections()
}

func (e *SingBoxEngine) Name() string {
	return schema.CoreSingBox
}

// Start compiles VPangNConfig into sing-box options, attaches the telemetry/Shields tracker,
// and starts the proxy core without blocking.
func (e *SingBoxEngine) Start(ctx context.Context, cfg *schema.VPangNConfig, opts StartOptions) error {
	if cfg == nil {
		return errors.New("config must not be nil")
	}
	valRes := schema.Validate(cfg)
	if !valRes.Valid {
		return fmt.Errorf("invalid config (%d errors): first=%s (%s)", len(valRes.Errors), valRes.Errors[0].Path, valRes.Errors[0].Message)
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	if e.running && e.instance != nil {
		return errors.New("engine is already running; use Reload or Stop first")
	}

	clonedCfg, err := cfg.Clone()
	if err != nil {
		return err
	}

	// Ensure compiled binary .srs files exist for active Shields tier
	var compiledShields []shields.CompiledShieldSet
	if e.shieldMgr != nil {
		compiledShields, err = e.shieldMgr.EnsureCompiledRuleSets(&clonedCfg.Shields)
		if err != nil {
			return fmt.Errorf("prepare shields .srs: %w", err)
		}
	}

	// Optionally start Xray-core bridge if enabled and Xray-routed nodes exist
	xrayAddr := ""
	if clonedCfg.Engine.XrayBridge.Enabled {
		var xrayNodes []schema.NodeConfig
		for _, n := range clonedCfg.Nodes {
			if n.Enabled && e.xray.SupportsNode(&n) {
				xrayNodes = append(xrayNodes, n)
			}
		}
		if len(xrayNodes) > 0 {
			if err := e.xray.Start(ctx, clonedCfg.Engine.XrayBridge, xrayNodes); err == nil {
				xrayAddr = e.xray.LocalSocksAddr()
			}
		}
	}

	cachePath := ""
	if e.shieldMgr != nil && strings.TrimSpace(e.shieldMgr.DataDir) != "" {
		cachePath = filepath.Join(filepath.Dir(e.shieldMgr.DataDir), "cache.db")
	} else {
		cachePath = filepath.Join(os.TempDir(), fmt.Sprintf("vpangn-cache-%d.db", os.Getpid()))
	}

	buildAndStart := func(cfPath string) (*box.Box, *TelemetryTracker, error) {
		sbOpts, compErr := CompileSingBoxOptions(clonedCfg, CompileOptions{
			WarpAccount:    opts.WarpAccount,
			ShieldSets:     compiledShields,
			XrayBridgeAddr: xrayAddr,
			CacheFilePath:  cfPath,
		})
		if compErr != nil {
			return nil, nil, fmt.Errorf("compile sing-box options: %w", compErr)
		}

		boxCtx := include.Context(context.Background())
		if opts.PlatformInterface != nil {
			boxCtx = singService.ContextWith[adapter.PlatformInterface](boxCtx, opts.PlatformInterface)
		}
		inst, newErr := box.New(box.Options{
			Context:           boxCtx,
			Options:           sbOpts,
			PlatformLogWriter: &singBoxLogWriter{buf: e.logs},
		})
		if newErr != nil {
			return nil, nil, fmt.Errorf("create sing-box instance: %w", newErr)
		}

		tr := NewTelemetryTracker(e.shieldStats)
		inst.Router().AppendTracker(tr)

		if startErr := inst.Start(); startErr != nil {
			_ = inst.Close()
			return nil, nil, fmt.Errorf("start sing-box instance: %w", startErr)
		}
		return inst, tr, nil
	}

	instance, tracker, err := buildAndStart(cachePath)
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "cache-file") {
		// Auto-recover from locked/corrupt cache.db using an isolated per-PID cache path!
		fallbackPath := filepath.Join(filepath.Dir(cachePath), fmt.Sprintf("cache-%d.db", os.Getpid()))
		_ = os.Remove(fallbackPath)
		e.logs.Append("warn", "core", fmt.Sprintf("快取檔鎖定（%v），已自動切換獨立快取恢復啟動", err))
		instance, tracker, err = buildAndStart(fallbackPath)
	}
	if err != nil {
		e.logs.Append("error", "core", fmt.Sprintf("啟動 sing-box 失敗: %v", err))
		return err
	}

	e.instance = instance
	e.cfg = clonedCfg
	e.compiledShields = compiledShields
	e.tracker = tracker
	e.startedAt = time.Now()
	e.running = true
	e.startCount.Add(1)
	e.logs.Append("info", "core", fmt.Sprintf("sing-box 核心已啟動（路由模式: %s，節點數: %d，訂閱數: %d）",
		defaultString(clonedCfg.Meta.RoutingMode, schema.RoutingModeRule), len(clonedCfg.Nodes), len(clonedCfg.Subscriptions)))
	return nil
}

// Stop gracefully shuts down sing-box and any active Xray bridge.
func (e *SingBoxEngine) Stop() error {
	e.mu.Lock()
	defer e.mu.Unlock()

	var closeErr error
	if e.instance != nil {
		closeErr = e.instance.Close()
		e.instance = nil
	}
	if e.xray != nil && e.xray.Running() {
		_ = e.xray.Stop()
	}
	e.running = false
	e.logs.Append("info", "core", "sing-box 核心已停止")
	return closeErr
}

// Reload restarts the sing-box instance with updated configuration (e.g. Shields tier or new rules).
// For node switching within an existing selector group, ALWAYS prefer SwitchGroupOutbound instead.
func (e *SingBoxEngine) Reload(ctx context.Context, cfg *schema.VPangNConfig, opts StartOptions) error {
	_ = e.Stop()
	return e.Start(ctx, cfg, opts)
}

// ResetNetwork flushes stale connections and refreshes sing-box's network router bindings
// upon Wi-Fi/Ethernet switches or power resume WITHOUT tearing down the WinTUN adapter.
func (e *SingBoxEngine) ResetNetwork(reason string) error {
	e.mu.RLock()
	inst := e.instance
	running := e.running
	e.mu.RUnlock()

	if !running || inst == nil {
		return nil
	}
	inst.Router().ResetNetwork()
	inst.CloseIdleConnections()
	e.logs.Append("info", "core", fmt.Sprintf("網路狀態重置完成（原因: %s）", reason))
	return nil
}

// SwitchGroupOutbound hot-switches a selector policy group's active outbound in milliseconds
// WITHOUT restarting sing-box, TUN adapter, or local inbounds!
func (e *SingBoxEngine) SwitchGroupOutbound(groupTag, outboundTag string) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if !e.running || e.instance == nil {
		return errors.New("engine is not running")
	}

	out, loaded := e.instance.Outbound().Outbound(groupTag)
	if !loaded {
		return fmt.Errorf("policy group %q not found", groupTag)
	}

	selector, ok := out.(*group.Selector)
	if !ok {
		return fmt.Errorf("outbound %q is type %q, not a hot-switchable selector", groupTag, out.Type())
	}

	if !selector.SelectOutbound(outboundTag) {
		return fmt.Errorf("outbound %q is not a member of selector group %q (available: %v)", outboundTag, groupTag, selector.All())
	}

	// Sync selection back to in-memory config copy
	if e.cfg != nil {
		if g := e.cfg.FindGroupByTag(groupTag); g != nil {
			g.Selected = outboundTag
		}
		if groupTag == e.cfg.Meta.SelectedGroup {
			e.cfg.Meta.SelectedNodeID = outboundTag
		}
	}
	e.logs.Append("info", "core", fmt.Sprintf("毫秒熱切換策略組 %s -> %s", groupTag, outboundTag))
	return nil
}

// GroupSelections returns the live selected outbound for every selector/urltest group.
func (e *SingBoxEngine) GroupSelections() map[string]string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.groupSelectionsLocked()
}

func (e *SingBoxEngine) groupSelectionsLocked() map[string]string {
	res := make(map[string]string)
	if !e.running || e.instance == nil {
		return res
	}
	for _, out := range e.instance.Outbound().Outbounds() {
		if grp, ok := out.(adapter.OutboundGroup); ok {
			if sel := grp.Selected("tcp"); sel != nil {
				res[out.Tag()] = sel.Tag()
			}
		}
	}
	return res
}

// Status reports comprehensive live runtime status including UI semantic color state.
func (e *SingBoxEngine) Status() EngineStatus {
	e.mu.RLock()
	defer e.mu.RUnlock()

	st := EngineStatus{
		Running:          e.running,
		CoreName:         schema.CoreSingBox,
		CoreVersion:      C.Version,
		StartCount:       e.startCount.Load(),
		GroupSelections:  e.groupSelectionsLocked(),
		SemanticState:    schema.SemanticDisconnected,
		XrayBridgeActive: e.xray != nil && e.xray.Running(),
	}
	if e.cfg != nil {
		st.ActiveMode = e.cfg.Meta.ActiveMode
		st.RoutingMode = defaultString(e.cfg.Meta.RoutingMode, schema.RoutingModeRule)
		st.ActiveGroup = e.cfg.Meta.SelectedGroup
		st.TUNEnabled = e.cfg.Engine.TUN.Enabled
		st.SetSystemProxy = e.cfg.Engine.MixedInbound.SetSystemProxy
		st.ShieldsLevel = e.cfg.Shields.Level
		if e.cfg.Engine.MixedInbound.Enabled {
			st.MixedListen = fmt.Sprintf("%s:%d", e.cfg.Engine.MixedInbound.Listen, e.cfg.Engine.MixedInbound.Port)
		}
	} else {
		st.RoutingMode = schema.RoutingModeRule
	}
	if e.running {
		st.StartedAt = e.startedAt.UTC().Format(time.RFC3339)
		st.UptimeSec = int64(time.Since(e.startedAt).Seconds())
		if sel, ok := st.GroupSelections[st.ActiveGroup]; ok {
			st.SelectedOutbound = sel
			st.ResolvedOutbound = resolveActiveLeafOutbound(sel, st.GroupSelections)
		}
		if e.cfg != nil {
			st.SemanticState = e.cfg.SemanticState(true, st.ResolvedOutbound)
		}
	}
	return st
}

// TrafficSnapshot returns the current upload/download rate and totals.
func (e *SingBoxEngine) TrafficSnapshot() TrafficStats {
	e.mu.RLock()
	tr := e.tracker
	running := e.running
	startedAt := e.startedAt
	e.mu.RUnlock()

	var snap TrafficStats
	if tr == nil {
		snap = TrafficStats{Timestamp: time.Now().UTC().Format(time.RFC3339)}
	} else {
		snap = tr.Snapshot()
	}
	if running && !startedAt.IsZero() {
		snap.UptimeSec = int64(time.Since(startedAt).Seconds())
	}
	return snap
}

// PingNodes concurrently measures TCP reachability latency to the selected nodes.
func (e *SingBoxEngine) PingNodes(ctx context.Context, cfg *schema.VPangNConfig, nodeTags []string, timeout time.Duration) []NodePingResult {
	return e.TestNodes(ctx, cfg, nodeTags, "tcping", "", timeout)
}

// TestRuleMatch evaluates a URL / domain / IP against current Shields and Routing rules.
func (e *SingBoxEngine) TestRuleMatch(cfg *schema.VPangNConfig, query RuleMatchQuery) RuleMatchResult {
	e.mu.RLock()
	sets := e.compiledShields
	selections := e.groupSelectionsLocked()
	e.mu.RUnlock()

	if len(sets) == 0 && e.shieldMgr != nil && cfg != nil {
		if compiled, err := e.shieldMgr.EnsureCompiledRuleSets(&cfg.Shields); err == nil {
			sets = compiled
		}
	}
	return EvaluateRuleMatch(cfg, sets, selections, query)
}
