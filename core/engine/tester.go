package engine

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/urltest"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/vpangn/vpangn/core/schema"
	"github.com/vpangn/vpangn/core/warp"
)

const (
	DefaultRealDelayURL = "https://www.gstatic.com/generate_204"
	DefaultSpeedTestURL = "https://speed.cloudflare.com/__down?bytes=8388608" // 8 MB test chunk
	DefaultTraceURL     = "https://1.1.1.1/cdn-cgi/trace"
)

// TestNodes measures TCPing, Real Delay (end-to-end URLTest through sing-box), or both for target nodes.
func (e *SingBoxEngine) TestNodes(
	ctx context.Context,
	cfg *schema.VPangNConfig,
	nodeTags []string,
	mode string,
	testURL string,
	timeout time.Duration,
) []NodePingResult {
	if cfg == nil {
		return nil
	}
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "" {
		mode = "tcping"
	}
	if strings.TrimSpace(testURL) == "" {
		testURL = DefaultRealDelayURL
	}
	if timeout <= 0 {
		if mode == "tcping" {
			timeout = 3 * time.Second
		} else {
			timeout = 5 * time.Second
		}
	}

	targets := selectTargetNodes(cfg, nodeTags)
	if len(targets) == 0 {
		return nil
	}

	results := make([]NodePingResult, len(targets))
	for i, n := range targets {
		results[i] = NodePingResult{
			NodeID: n.ID,
			Tag:    n.Tag,
			Mode:   mode,
		}
	}

	// Step 1: TCPing (when mode == tcping or both)
	if mode == "tcping" || mode == "both" {
		var wg sync.WaitGroup
		sem := make(chan struct{}, 16)
		for i, node := range targets {
			wg.Add(1)
			go func(idx int, n schema.NodeConfig) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()

				dialCtx, cancel := context.WithTimeout(ctx, timeout)
				defer cancel()
				d := &net.Dialer{}
				start := time.Now()
				conn, err := d.DialContext(dialCtx, "tcp", net.JoinHostPort(n.Server, fmt.Sprintf("%d", n.Port)))
				if err != nil {
					results[idx].TCPingMs = -1
					if mode == "tcping" {
						results[idx].Reachable = false
						results[idx].LatencyMs = -1
						results[idx].Error = err.Error()
					}
					return
				}
				_ = conn.Close()
				ms := clampPositiveMs(time.Since(start))
				results[idx].TCPingMs = ms
				if mode == "tcping" {
					results[idx].Reachable = true
					results[idx].LatencyMs = ms
				}
			}(i, node)
		}
		wg.Wait()
	}

	// Step 2: Real Delay (true end-to-end sing-box protocol URLTest — works for TCP + UDP/QUIC/Hysteria2/TUIC/WireGuard!)
	if mode == "real" || mode == "both" {
		dialers, cleanup, err := e.resolveNodeDialers(targets)
		if cleanup != nil {
			defer cleanup()
		}
		if err != nil {
			for i := range results {
				results[i].RealDelayMs = -1
				if !results[i].Reachable {
					results[i].Error = err.Error()
				}
			}
			return results
		}

		var wg sync.WaitGroup
		sem := make(chan struct{}, 10)
		for i, node := range targets {
			wg.Add(1)
			go func(idx int, n schema.NodeConfig) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()

				dialer, ok := dialers[n.Tag]
				if !ok || dialer == nil {
					results[idx].RealDelayMs = -1
					results[idx].Error = "outbound unavailable for real delay test"
					return
				}

				tCtx, cancel := context.WithTimeout(ctx, timeout)
				defer cancel()
				delay, err := urltest.URLTest(tCtx, testURL, dialer)
				if err != nil {
					results[idx].RealDelayMs = -1
					results[idx].Reachable = false
					results[idx].LatencyMs = -1
					results[idx].Error = err.Error()
					return
				}
				ms := int(delay)
				if ms <= 0 {
					ms = 1
				}
				results[idx].RealDelayMs = ms
				results[idx].Reachable = true
				results[idx].LatencyMs = ms
				results[idx].Error = ""
			}(i, node)
		}
		wg.Wait()
	}

	return results
}

// SpeedTestNodes measures real HTTP download speed (MB/s) through each target node's sing-box outbound.
func (e *SingBoxEngine) SpeedTestNodes(
	ctx context.Context,
	cfg *schema.VPangNConfig,
	nodeTags []string,
	testURL string,
	timeout time.Duration,
) []NodeSpeedResult {
	if cfg == nil {
		return nil
	}
	if strings.TrimSpace(testURL) == "" {
		testURL = DefaultSpeedTestURL
	}
	if timeout <= 0 {
		timeout = 8 * time.Second
	}

	targets := selectTargetNodes(cfg, nodeTags)
	if len(targets) == 0 {
		return nil
	}

	results := make([]NodeSpeedResult, len(targets))
	for i, n := range targets {
		results[i] = NodeSpeedResult{
			NodeID: n.ID,
			Tag:    n.Tag,
		}
	}

	dialers, cleanup, err := e.resolveNodeDialers(targets)
	if cleanup != nil {
		defer cleanup()
	}
	if err != nil {
		for i := range results {
			results[i].Error = err.Error()
		}
		return results
	}

	// Keep concurrency at 2 so parallel downloads do not starve each other's bandwidth measurement.
	var wg sync.WaitGroup
	sem := make(chan struct{}, 2)
	for i, node := range targets {
		wg.Add(1)
		go func(idx int, n schema.NodeConfig) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			dialer, ok := dialers[n.Tag]
			if !ok || dialer == nil {
				results[idx].Error = "outbound unavailable for speed test"
				return
			}

			tCtx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()

			client := newOutboundHTTPClient(dialer, timeout)
			req, err := http.NewRequestWithContext(tCtx, http.MethodGet, testURL, nil)
			if err != nil {
				results[idx].Error = err.Error()
				return
			}
			req.Header.Set("User-Agent", "VPangN/1.1 SpeedTest")

			reqStart := time.Now()
			resp, err := client.Do(req)
			if err != nil {
				results[idx].Error = err.Error()
				return
			}
			ttfb := clampPositiveMs(time.Since(reqStart))
			defer resp.Body.Close()

			if resp.StatusCode < 200 || resp.StatusCode >= 400 {
				results[idx].Error = fmt.Sprintf("HTTP %d", resp.StatusCode)
				return
			}

			dlStart := time.Now()
			buf := make([]byte, 32*1024)
			var total int64
			for {
				nr, rErr := resp.Body.Read(buf)
				if nr > 0 {
					total += int64(nr)
				}
				if rErr != nil {
					break
				}
				if time.Since(dlStart) >= timeout-500*time.Millisecond {
					break
				}
			}

			elapsed := time.Since(dlStart)
			if total == 0 {
				results[idx].Error = "0 bytes received"
				return
			}
			sec := elapsed.Seconds()
			if sec < 0.05 {
				sec = 0.05
			}
			mbps := (float64(total) / (1024.0 * 1024.0)) / sec
			mbps = math.Round(mbps*100) / 100

			results[idx] = NodeSpeedResult{
				NodeID:     n.ID,
				Tag:        n.Tag,
				SpeedMBps:  mbps,
				BytesRead:  total,
				DurationMs: elapsed.Milliseconds(),
				LatencyMs:  ttfb,
				Reachable:  true,
			}
		}(i, node)
	}
	wg.Wait()
	return results
}

// CheckExitIP verifies actual live connectivity, external exit IP, country code, and Cloudflare WARP status
// through the active running proxy (or direct if disconnected).
func (e *SingBoxEngine) CheckExitIP(ctx context.Context, cfg *schema.VPangNConfig, timeout time.Duration) ExitIPCheckResult {
	if timeout <= 0 {
		timeout = 6 * time.Second
	}
	st := e.Status()
	res := ExitIPCheckResult{
		ViaProxy:         st.Running,
		ActiveOutbound:   st.SelectedOutbound,
		ResolvedOutbound: st.ResolvedOutbound,
	}

	tCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var client *http.Client
	if st.Running {
		// Prefer dialing directly through the live proxy-select outbound so it works even on Android VpnService
		// or when mixed inbound is disabled.
		e.mu.RLock()
		inst := e.instance
		e.mu.RUnlock()
		if inst != nil {
			outTag := st.SelectedOutbound
			if outTag == "" {
				outTag = schema.TagProxySelect
			}
			if out, ok := inst.Outbound().Outbound(outTag); ok {
				client = newOutboundHTTPClient(out, timeout)
			}
		}
		if client == nil && st.MixedListen != "" {
			proxyURL, _ := url.Parse("http://" + st.MixedListen)
			client = &http.Client{
				Timeout: timeout,
				Transport: &http.Transport{
					Proxy:           http.ProxyURL(proxyURL),
					TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12},
				},
			}
		}
	}
	if client == nil {
		client = &http.Client{Timeout: timeout}
	}

	req, err := http.NewRequestWithContext(tCtx, http.MethodGet, DefaultTraceURL, nil)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
	if err != nil {
		res.Error = err.Error()
		return res
	}
	res.LatencyMs = clampPositiveMs(time.Since(start))
	kv := parseCloudflareTrace(string(body))
	res.ExitIP = kv["ip"]
	res.CountryCode = kv["loc"]
	res.Colo = kv["colo"]
	res.WarpStatus = kv["warp"]
	return res
}

// CheckActiveDelay measures the live end-to-end real delay (URLTest) through the currently active
// proxy outbound so the Dashboard can display real-time latency with manual + 60s auto-refresh.
func (e *SingBoxEngine) CheckActiveDelay(ctx context.Context, testURL string, timeout time.Duration) ActiveDelayResult {
	if strings.TrimSpace(testURL) == "" {
		testURL = DefaultRealDelayURL
	}
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	st := e.Status()
	res := ActiveDelayResult{
		Running:          st.Running,
		ActiveOutbound:   st.SelectedOutbound,
		ResolvedOutbound: st.ResolvedOutbound,
		RealDelayMs:      -1,
		TestedAt:         time.Now().UTC().Format(time.RFC3339),
	}
	if !st.Running {
		res.Error = "engine not running"
		return res
	}

	e.mu.RLock()
	inst := e.instance
	e.mu.RUnlock()
	if inst == nil {
		res.Error = "engine instance unavailable"
		return res
	}

	outTag := st.SelectedOutbound
	if outTag == "" {
		outTag = schema.TagProxySelect
	}
	out, ok := inst.Outbound().Outbound(outTag)
	if !ok {
		out, ok = inst.Outbound().Outbound(schema.TagProxySelect)
	}
	if !ok || out == nil {
		res.Error = fmt.Sprintf("outbound %q unavailable", outTag)
		return res
	}

	tCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	delay, err := urltest.URLTest(tCtx, testURL, out)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	ms := int(delay)
	if ms <= 0 {
		ms = 1
	}
	res.RealDelayMs = ms
	res.Reachable = true
	// Re-read status in case urltest group updated its resolved leaf outbound during the probe
	after := e.Status()
	if after.ResolvedOutbound != "" {
		res.ResolvedOutbound = after.ResolvedOutbound
	}
	return res
}

// VerifyWarpEndpoint tests an actual WireGuard handshake + HTTPS Cloudflare trace through an ephemeral
// headless sing-box instance, guaranteeing the endpoint genuinely passes WARP traffic (warp=on/plus).
func VerifyWarpEndpoint(
	ctx context.Context,
	acc *warp.Account,
	host string,
	port uint16,
	mtu int,
	timeout time.Duration,
) (time.Duration, map[string]string, error) {
	if acc == nil || acc.PrivateKey == "" {
		return 0, nil, fmt.Errorf("WARP account not registered")
	}
	if timeout <= 0 {
		timeout = 4 * time.Second
	}
	if mtu <= 0 {
		mtu = 1280
	}

	wCfg := &schema.WarpConfig{
		Enabled: true,
		MTU:     mtu,
		IPv6:    false,
		Endpoint: schema.WarpEndpointConfig{
			Address: host,
			Port:    int(port),
		},
	}
	ep, err := compileWarpEndpoint("warp-probe", wCfg, acc, "")
	if err != nil {
		return 0, nil, err
	}

	sbOpts := option.Options{
		Log: &option.LogOptions{Disabled: true},
		DNS: &option.DNSOptions{
			RawDNSOptions: option.RawDNSOptions{
				Servers: []option.DNSServerOptions{
					{
						Type:    C.DNSTypeLocal,
						Tag:     "dns-local",
						Options: &option.LocalDNSServerOptions{},
					},
				},
				Final: "dns-local",
			},
		},
		Endpoints: []option.Endpoint{ep},
		Outbounds: []option.Outbound{
			{
				Type:    C.TypeDirect,
				Tag:     schema.TagDirect,
				Options: &option.DirectOutboundOptions{},
			},
		},
		Route: &option.RouteOptions{
			Final: "warp-probe",
			DefaultDomainResolver: &option.DomainResolveOptions{
				Server: "dns-local",
			},
		},
	}

	boxCtx := include.Context(context.Background())
	inst, err := box.New(box.Options{
		Context: boxCtx,
		Options: sbOpts,
	})
	if err != nil {
		return 0, nil, fmt.Errorf("create warp probe: %w", err)
	}
	if err := inst.Start(); err != nil {
		_ = inst.Close()
		return 0, nil, fmt.Errorf("start warp probe: %w", err)
	}
	defer func() { _ = inst.Close() }()

	out, ok := inst.Outbound().Outbound("warp-probe")
	if !ok {
		return 0, nil, fmt.Errorf("warp-probe outbound missing")
	}

	tCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	client := newOutboundHTTPClient(out, timeout)
	req, err := http.NewRequestWithContext(tCtx, http.MethodGet, DefaultTraceURL, nil)
	if err != nil {
		return 0, nil, err
	}
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8192))
	if err != nil {
		return 0, nil, err
	}
	rtt := time.Since(start)
	kv := parseCloudflareTrace(string(raw))
	if kv["warp"] != "on" && kv["warp"] != "plus" {
		return 0, kv, fmt.Errorf("endpoint %s:%d trace returned warp=%q", host, port, kv["warp"])
	}
	return rtt, kv, nil
}

// resolveNodeDialers returns N.Dialer handles for every target node:
// reuses live outbounds from the running sing-box instance when available, and spins up a single
// lightweight zero-inbound headless test Box for any remaining nodes.
func (e *SingBoxEngine) resolveNodeDialers(targets []schema.NodeConfig) (map[string]N.Dialer, func(), error) {
	dialers := make(map[string]N.Dialer, len(targets))
	var missing []schema.NodeConfig

	e.mu.RLock()
	if e.running && e.instance != nil {
		for _, n := range targets {
			if out, ok := e.instance.Outbound().Outbound(n.Tag); ok {
				dialers[n.Tag] = out
			} else {
				missing = append(missing, n)
			}
		}
	} else {
		missing = append(missing, targets...)
	}
	e.mu.RUnlock()

	if len(missing) == 0 {
		return dialers, nil, nil
	}

	// Build a minimal headless sing-box containing ONLY the missing nodes + direct + local DNS (no inbounds!)
	sbOpts := option.Options{
		Log: &option.LogOptions{Disabled: true},
		DNS: &option.DNSOptions{
			RawDNSOptions: option.RawDNSOptions{
				Servers: []option.DNSServerOptions{
					{
						Type:    C.DNSTypeLocal,
						Tag:     "dns-local",
						Options: &option.LocalDNSServerOptions{},
					},
				},
				Final: "dns-local",
			},
		},
		Outbounds: []option.Outbound{
			{
				Type:    C.TypeDirect,
				Tag:     schema.TagDirect,
				Options: &option.DirectOutboundOptions{},
			},
		},
		Route: &option.RouteOptions{
			Final: schema.TagDirect,
			DefaultDomainResolver: &option.DomainResolveOptions{
				Server: "dns-local",
			},
		},
	}

	compiledTags := make([]string, 0, len(missing))
	for _, n := range missing {
		if n.Type == schema.NodeWireGuard {
			if ep, err := compileWireGuardNodeEndpoint(&n); err == nil {
				sbOpts.Endpoints = append(sbOpts.Endpoints, ep)
				compiledTags = append(compiledTags, n.Tag)
			}
			continue
		}
		if out, err := compileNodeOutbound(&n); err == nil {
			sbOpts.Outbounds = append(sbOpts.Outbounds, out)
			compiledTags = append(compiledTags, n.Tag)
		}
	}
	if len(compiledTags) == 0 {
		return dialers, nil, nil
	}

	boxCtx := include.Context(context.Background())
	inst, err := box.New(box.Options{
		Context: boxCtx,
		Options: sbOpts,
	})
	if err != nil {
		return dialers, nil, fmt.Errorf("create headless test core: %w", err)
	}
	if err := inst.Start(); err != nil {
		_ = inst.Close()
		return dialers, nil, fmt.Errorf("start headless test core: %w", err)
	}

	for _, tag := range compiledTags {
		if out, ok := inst.Outbound().Outbound(tag); ok {
			dialers[tag] = out
		}
	}

	cleanup := func() {
		_ = inst.Close()
	}
	return dialers, cleanup, nil
}

func newOutboundHTTPClient(dialer N.Dialer, timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			DisableKeepAlives: true,
			TLSClientConfig:   &tls.Config{MinVersion: tls.VersionTLS12},
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				dest := M.ParseSocksaddr(addr)
				return dialer.DialContext(ctx, network, dest)
			},
		},
	}
}

func selectTargetNodes(cfg *schema.VPangNConfig, nodeTags []string) []schema.NodeConfig {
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
	return targets
}

func parseCloudflareTrace(raw string) map[string]string {
	out := make(map[string]string)
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		kv := strings.SplitN(strings.TrimSpace(line), "=", 2)
		if len(kv) == 2 {
			out[strings.TrimSpace(kv[0])] = strings.TrimSpace(kv[1])
		}
	}
	return out
}

func clampPositiveMs(d time.Duration) int {
	ms := int(d.Milliseconds())
	if ms <= 0 {
		return 1
	}
	return ms
}

// resolveActiveLeafOutbound follows nested selector/urltest group selections to find the concrete leaf node tag.
func resolveActiveLeafOutbound(startTag string, selections map[string]string) string {
	cur := startTag
	visited := make(map[string]bool, 8)
	for cur != "" && !visited[cur] {
		visited[cur] = true
		next, ok := selections[cur]
		if !ok || next == "" || next == cur {
			break
		}
		cur = next
	}
	return cur
}

var _ adapter.Outbound = (adapter.Outbound)(nil)
