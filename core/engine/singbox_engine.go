package engine

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"time"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/include"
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
	compiledShields []shields.CompiledShieldSet
	startedAt       time.Time
	running         bool
	startCount      atomic.Int64
}

var _ ProxyEngine = (*SingBoxEngine)(nil)

// NewSingBoxEngine creates a new SingBoxEngine bound to a Shields Manager and StatsTracker.
func NewSingBoxEngine(shieldMgr *shields.Manager, shieldStats *shields.StatsTracker) *SingBoxEngine {
	return &SingBoxEngine{
		shieldMgr:   shieldMgr,
		shieldStats: shieldStats,
		xray:        NewXrayAdapter(),
		tracker:     NewTelemetryTracker(shieldStats),
	}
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

	sbOpts, err := CompileSingBoxOptions(clonedCfg, CompileOptions{
		WarpAccount:    opts.WarpAccount,
		ShieldSets:     compiledShields,
		XrayBridgeAddr: xrayAddr,
	})
	if err != nil {
		return fmt.Errorf("compile sing-box options: %w", err)
	}

	boxCtx := include.Context(context.Background())
	if opts.PlatformInterface != nil {
		boxCtx = singService.ContextWith[adapter.PlatformInterface](boxCtx, opts.PlatformInterface)
	}
	instance, err := box.New(box.Options{
		Context: boxCtx,
		Options: sbOpts,
	})
	if err != nil {
		return fmt.Errorf("create sing-box instance: %w", err)
	}

	tracker := NewTelemetryTracker(e.shieldStats)
	instance.Router().AppendTracker(tracker)

	if err := instance.Start(); err != nil {
		_ = instance.Close()
		return fmt.Errorf("start sing-box instance: %w", err)
	}

	e.instance = instance
	e.cfg = clonedCfg
	e.compiledShields = compiledShields
	e.tracker = tracker
	e.startedAt = time.Now()
	e.running = true
	e.startCount.Add(1)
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
		st.ActiveGroup = e.cfg.Meta.SelectedGroup
		st.TUNEnabled = e.cfg.Engine.TUN.Enabled
		st.ShieldsLevel = e.cfg.Shields.Level
		if e.cfg.Engine.MixedInbound.Enabled {
			st.MixedListen = fmt.Sprintf("%s:%d", e.cfg.Engine.MixedInbound.Listen, e.cfg.Engine.MixedInbound.Port)
		}
	}
	if e.running {
		st.StartedAt = e.startedAt.UTC().Format(time.RFC3339)
		st.UptimeSec = int64(time.Since(e.startedAt).Seconds())
		if sel, ok := st.GroupSelections[st.ActiveGroup]; ok {
			st.SelectedOutbound = sel
		}
		if e.cfg != nil {
			st.SemanticState = e.cfg.SemanticState(true, st.SelectedOutbound)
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
	if cfg == nil {
		return nil
	}
	if timeout <= 0 {
		timeout = 3 * time.Second
	}

	tagFilter := make(map[string]bool, len(nodeTags))
	for _, t := range nodeTags {
		tagFilter[t] = true
	}

	var targets []schema.NodeConfig
	for _, n := range cfg.Nodes {
		if len(tagFilter) > 0 && !tagFilter[n.Tag] && !tagFilter[n.ID] {
			continue
		}
		targets = append(targets, n)
	}
	if len(targets) == 0 {
		return nil
	}

	results := make([]NodePingResult, len(targets))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)

	for i, node := range targets {
		wg.Add(1)
		go func(idx int, n schema.NodeConfig) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			res := NodePingResult{
				NodeID: n.ID,
				Tag:    n.Tag,
			}
			dialCtx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()

			d := &net.Dialer{}
			start := time.Now()
			conn, err := d.DialContext(dialCtx, "tcp", net.JoinHostPort(n.Server, fmt.Sprintf("%d", n.Port)))
			if err != nil {
				res.Reachable = false
				res.Error = err.Error()
			} else {
				_ = conn.Close()
				rtt := time.Since(start)
				ms := int(rtt.Milliseconds())
				if ms == 0 {
					ms = 1
				}
				res.Reachable = true
				res.LatencyMs = ms
			}
			results[idx] = res
		}(i, node)
	}
	wg.Wait()
	return results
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
