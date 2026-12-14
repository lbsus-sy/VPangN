// Package libbox exposes VPangN（唯鵬鵬）'s shared Go core (sing-box + WARP + Quantumult X .srs + Shields)
// as a gomobile-compatible Android AAR library (io.vpangn.libbox).
//
// Zero proxy/routing/WARP/Shields logic is duplicated on Android: all control operations dispatch
// in-process into core/api.Server while VpnService supplies tunFd and protect(fd) via AndroidPlatformBridge.
package libbox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/vpangn/vpangn/core/api"
	"github.com/vpangn/vpangn/core/engine"
	"github.com/vpangn/vpangn/core/schema"
)

// AndroidPlatformBridge is implemented by Kotlin's VPangNVpnService to supply Android VpnService
// TUN file descriptors, socket protection against VPN routing loops, and live UI telemetry push.
type AndroidPlatformBridge interface {
	OpenTun(mtu int32, ipv4Cidr string, ipv6Cidr string, dnsServer string, strictRoute bool) (int32, error)
	Protect(fd int32) bool
	OnEvent(eventType string, jsonPayload string)
}

// VPangNCore is the single in-process mobile controller exported into libbox.aar.
type VPangNCore struct {
	mu       sync.RWMutex
	server   *api.Server
	handler  http.Handler
	platform *engine.AndroidPlatformAdapter
	closed   bool
}

// NewVPangNCore initializes VPangN's shared Go core bound to dataDir (Android Context.filesDir)
// and an optional AndroidPlatformBridge (VpnService callbacks + live event push).
func NewVPangNCore(dataDir string, bridge AndroidPlatformBridge) (*VPangNCore, error) {
	if strings.TrimSpace(dataDir) == "" {
		return nil, errors.New("dataDir must not be empty")
	}

	var platform *engine.AndroidPlatformAdapter
	var eventSink func(eventType string, data any)

	if bridge != nil {
		platform = engine.NewAndroidPlatformAdapter(engine.AndroidTunCallbacks{
			OpenTun: func(mtu int32, ipv4Cidr, ipv6Cidr, dnsServer string, strictRoute bool) (int32, error) {
				return bridge.OpenTun(mtu, ipv4Cidr, ipv6Cidr, dnsServer, strictRoute)
			},
			Protect: func(fd int32) bool {
				return bridge.Protect(fd)
			},
		})
		eventSink = func(eventType string, data any) {
			raw, err := json.Marshal(data)
			if err != nil {
				return
			}
			bridge.OnEvent(eventType, string(raw))
		}
	}

	var initialCfg *schema.VPangNConfig
	if runtime.GOOS == "android" {
		if _, statErr := os.Stat(filepath.Join(dataDir, "config.json")); os.IsNotExist(statErr) {
			cfg := schema.NewDefaultConfig()
			cfg.Engine.TUN.Stack = "gvisor"
			cfg.Engine.ClashAPI.ExternalController = ""
			initialCfg = cfg
		}
	}

	srv, err := api.NewServer(api.ServerOptions{
		DataDir:           dataDir,
		InitialConfig:     initialCfg,
		PlatformInterface: platform,
		EventSink:         eventSink,
	})
	if err != nil {
		return nil, fmt.Errorf("init VPangNCore: %w", err)
	}

	return &VPangNCore{
		server:   srv,
		handler:  srv.Handler(),
		platform: platform,
	}, nil
}

// Version returns VPangN core brand & version string.
func Version() string {
	return fmt.Sprintf("%s（%s）· %s", api.ProductName, api.ProductSlogan, api.CoreAPIVersion)
}

// HealthJSON returns core health & brand metadata JSON.
func (c *VPangNCore) HealthJSON() (string, error) {
	return c.dispatch(http.MethodGet, "/api/v1/health", "")
}

// StatusJSON returns engine status, live traffic stats, and Shields stats JSON.
func (c *VPangNCore) StatusJSON() (string, error) {
	return c.dispatch(http.MethodGet, "/api/v1/status", "")
}

// SystemStatusJSON returns TUN, DNS leak audit, and network watchdog diagnostics JSON.
func (c *VPangNCore) SystemStatusJSON() (string, error) {
	return c.dispatch(http.MethodGet, "/api/v1/system/status", "")
}

// Connect starts the proxy core (auto-registering WARP if enabled and opening Android VpnService TUN when enabled).
func (c *VPangNCore) Connect() (string, error) {
	return c.dispatch(http.MethodPost, "/api/v1/connect", "")
}

// Disconnect gracefully stops the proxy core and releases the TUN interface.
func (c *VPangNCore) Disconnect() (string, error) {
	return c.dispatch(http.MethodPost, "/api/v1/disconnect", "")
}

// Reload hot-reloads configuration when structural changes (Shields tier, rule-sets) occur.
func (c *VPangNCore) Reload() (string, error) {
	return c.dispatch(http.MethodPost, "/api/v1/reload", "")
}

// SelectOutbound performs millisecond zero-restart hot-switching on a policy group selector.
func (c *VPangNCore) SelectOutbound(groupTag string, outboundTag string) (string, error) {
	payload, _ := json.Marshal(map[string]string{"outbound": outboundTag})
	path := "/api/v1/groups/" + url.PathEscape(groupTag) + "/select"
	return c.dispatch(http.MethodPut, path, string(payload))
}

// GetConfigJSON returns the full unified VPangNConfig JSON.
func (c *VPangNCore) GetConfigJSON() (string, error) {
	return c.dispatch(http.MethodGet, "/api/v1/config", "")
}

// SaveConfigJSON validates, persists, and optionally reloads VPangNConfig.
func (c *VPangNCore) SaveConfigJSON(configJSON string, reload bool) (string, error) {
	path := "/api/v1/config"
	if reload {
		path += "?reload=true"
	}
	return c.dispatch(http.MethodPut, path, configJSON)
}

// ValidateConfigJSON validates raw VPangNConfig JSON and returns structured path errors/warnings.
func (c *VPangNCore) ValidateConfigJSON(configJSON string) (string, error) {
	return c.dispatch(http.MethodPost, "/api/v1/config/validate", configJSON)
}

// GetJSONSchema returns the VPangNConfig JSON Schema draft for mobile code-editor validation.
func (c *VPangNCore) GetJSONSchema() (string, error) {
	return c.dispatch(http.MethodGet, "/api/v1/config/schema", "")
}

// ImportURIJSON parses one or more proxy URIs (VLESS/VMess/Trojan/SS/Hysteria2/TUIC/WireGuard) and adds them to config.
func (c *VPangNCore) ImportURIJSON(uriText string, addToConfig bool) (string, error) {
	payload, _ := json.Marshal(map[string]any{
		"text":          uriText,
		"add_to_config": addToConfig,
	})
	return c.dispatch(http.MethodPost, "/api/v1/import/uri", string(payload))
}

// ImportSubscriptionJSON fetches a remote subscription URL and imports parsed nodes.
func (c *VPangNCore) ImportSubscriptionJSON(subURL string, name string, addToConfig bool) (string, error) {
	payload, _ := json.Marshal(map[string]any{
		"url":           subURL,
		"name":          name,
		"add_to_config": addToConfig,
	})
	return c.dispatch(http.MethodPost, "/api/v1/import/subscription", string(payload))
}

// ConvertQuantumultXJSON compiles Quantumult X rules directly into a binary sing-box .srs rule-set.
func (c *VPangNCore) ConvertQuantumultXJSON(tag string, name string, content string, saveToConfig bool) (string, error) {
	payload, _ := json.Marshal(map[string]any{
		"tag":            tag,
		"name":           name,
		"content":        content,
		"save_to_config": saveToConfig,
	})
	return c.dispatch(http.MethodPost, "/api/v1/rules/convert-qx", string(payload))
}

// PingNodesJSON runs concurrent TCPing latency probes on all enabled nodes (or comma-separated tags).
func (c *VPangNCore) PingNodesJSON(tagsCSV string, timeoutMs int32) (string, error) {
	return c.TestNodesJSON(tagsCSV, "", "tcping", "", timeoutMs)
}

// TestNodesJSON runs TCPing, Real Delay (end-to-end URLTest), or both on target nodes or a subscription.
func (c *VPangNCore) TestNodesJSON(tagsCSV string, subscriptionID string, mode string, testURL string, timeoutMs int32) (string, error) {
	var tags []string
	for _, raw := range strings.Split(tagsCSV, ",") {
		if t := strings.TrimSpace(raw); t != "" {
			tags = append(tags, t)
		}
	}
	payload, _ := json.Marshal(map[string]any{
		"tags":            tags,
		"subscription_id": subscriptionID,
		"mode":            mode,
		"test_url":        testURL,
		"timeout_ms":      timeoutMs,
	})
	return c.dispatch(http.MethodPost, "/api/v1/nodes/ping", string(payload))
}

// SpeedTestNodesJSON measures real HTTP download throughput (MB/s) through target nodes or a subscription.
func (c *VPangNCore) SpeedTestNodesJSON(tagsCSV string, subscriptionID string, testURL string, timeoutMs int32) (string, error) {
	var tags []string
	for _, raw := range strings.Split(tagsCSV, ",") {
		if t := strings.TrimSpace(raw); t != "" {
			tags = append(tags, t)
		}
	}
	payload, _ := json.Marshal(map[string]any{
		"tags":            tags,
		"subscription_id": subscriptionID,
		"test_url":        testURL,
		"timeout_ms":      timeoutMs,
	})
	return c.dispatch(http.MethodPost, "/api/v1/nodes/speedtest", string(payload))
}

// SortNodesJSON sorts nodes by real_delay | tcping | speed | name | region.
func (c *VPangNCore) SortNodesJSON(by string, subscriptionID string) (string, error) {
	payload, _ := json.Marshal(map[string]any{
		"by":              by,
		"subscription_id": subscriptionID,
	})
	return c.dispatch(http.MethodPost, "/api/v1/nodes/sort", string(payload))
}

// DeduplicateNodesJSON removes duplicate nodes from config.
func (c *VPangNCore) DeduplicateNodesJSON() (string, error) {
	return c.dispatch(http.MethodPost, "/api/v1/nodes/deduplicate", "{}")
}

// PruneDeadNodesJSON removes failed/timed-out nodes from config or a specific subscription.
func (c *VPangNCore) PruneDeadNodesJSON(subscriptionID string) (string, error) {
	payload, _ := json.Marshal(map[string]any{"subscription_id": subscriptionID})
	return c.dispatch(http.MethodPost, "/api/v1/nodes/prune-dead", string(payload))
}

// ExportNodeURIJSON exports a node's share URI and Base64 PNG QR code.
func (c *VPangNCore) ExportNodeURIJSON(idOrTag string) (string, error) {
	return c.dispatch(http.MethodGet, "/api/v1/nodes/"+url.PathEscape(idOrTag)+"/uri", "")
}

// UpdateSubscriptionJSON refreshes a single subscription by ID.
func (c *VPangNCore) UpdateSubscriptionJSON(subID string) (string, error) {
	return c.dispatch(http.MethodPost, "/api/v1/subscriptions/"+url.PathEscape(subID)+"/update", "{}")
}

// UpdateAllSubscriptionsJSON refreshes all configured subscriptions.
func (c *VPangNCore) UpdateAllSubscriptionsJSON() (string, error) {
	return c.dispatch(http.MethodPost, "/api/v1/subscriptions/update-all", "{}")
}

// DeleteSubscriptionJSON deletes a subscription and all of its nodes.
func (c *VPangNCore) DeleteSubscriptionJSON(subID string) (string, error) {
	return c.dispatch(http.MethodDelete, "/api/v1/subscriptions/"+url.PathEscape(subID), "")
}

// SetRoutingModeJSON switches routing mode between rule | global | direct.
func (c *VPangNCore) SetRoutingModeJSON(routingMode string) (string, error) {
	payload, _ := json.Marshal(map[string]string{"routing_mode": routingMode})
	return c.dispatch(http.MethodPut, "/api/v1/routing/mode", string(payload))
}

// CheckExitIPJSON verifies live exit IP, country, colo, and Cloudflare WARP status through the active proxy.
func (c *VPangNCore) CheckExitIPJSON() (string, error) {
	return c.dispatch(http.MethodGet, "/api/v1/system/ip-check", "")
}

// ActiveDelayJSON measures live end-to-end real delay through the active outbound (for Dashboard manual + 60s refresh).
func (c *VPangNCore) ActiveDelayJSON() (string, error) {
	return c.dispatch(http.MethodGet, "/api/v1/system/active-delay", "")
}

// LogsJSON returns the latest core log entries.
func (c *VPangNCore) LogsJSON(limit int32) (string, error) {
	return c.dispatch(http.MethodGet, fmt.Sprintf("/api/v1/logs?limit=%d", limit), "")
}

// ClearLogsJSON clears the core log ring buffer.
func (c *VPangNCore) ClearLogsJSON() (string, error) {
	return c.dispatch(http.MethodDelete, "/api/v1/logs", "")
}

// ConnectionsJSON returns currently active TCP/UDP connections.
func (c *VPangNCore) ConnectionsJSON() (string, error) {
	return c.dispatch(http.MethodGet, "/api/v1/connections", "")
}

// RegisterWarpJSON registers or loads the encrypted local Cloudflare WARP WireGuard account.
func (c *VPangNCore) RegisterWarpJSON() (string, error) {
	return c.dispatch(http.MethodPost, "/api/v1/warp/register", "")
}

// ScanWarpJSON scans Cloudflare WARP Anycast endpoints and optionally applies the fastest entry.
func (c *VPangNCore) ScanWarpJSON(maxCandidates int32, applyBest bool) (string, error) {
	payload, _ := json.Marshal(map[string]any{
		"max_candidates": maxCandidates,
		"apply_best":     applyBest,
	})
	return c.dispatch(http.MethodPost, "/api/v1/warp/scan", string(payload))
}

// SetShieldsLevelJSON switches VPangN Shields between off / standard / aggressive with QUIC anti-bypass.
func (c *VPangNCore) SetShieldsLevelJSON(level string, blockQuicForAds bool) (string, error) {
	payload, _ := json.Marshal(map[string]any{
		"level":              level,
		"block_quic_for_ads": blockQuicForAds,
	})
	return c.dispatch(http.MethodPut, "/api/v1/shields/level", string(payload))
}

// ShieldsStatsJSON returns today's blocked count, estimated saved traffic, top domains, and recent events.
func (c *VPangNCore) ShieldsStatsJSON() (string, error) {
	return c.dispatch(http.MethodGet, "/api/v1/shields/stats", "")
}

// UpdateShieldsJSON downloads and compiles the latest remote AdGuard DNS & OISD binary .srs rule sets.
func (c *VPangNCore) UpdateShieldsJSON() (string, error) {
	return c.dispatch(http.MethodPost, "/api/v1/shields/update", "{}")
}

// TestRuleMatchJSON simulates rule evaluation for a URL/domain/IP and returns the matched layer & outbound.
func (c *VPangNCore) TestRuleMatchJSON(input string) (string, error) {
	payload, _ := json.Marshal(map[string]string{"input": input})
	return c.dispatch(http.MethodPost, "/api/v1/routing/test", string(payload))
}

// SetTunJSON toggles TUN mode, StrictRoute, and DNS leak prevention.
func (c *VPangNCore) SetTunJSON(enabled bool, strictRoute bool, preventDNSLeak bool) (string, error) {
	payload, _ := json.Marshal(map[string]any{
		"enabled":          enabled,
		"strict_route":     strictRoute,
		"prevent_dns_leak": preventDNSLeak,
	})
	return c.dispatch(http.MethodPut, "/api/v1/system/tun", string(payload))
}

// ResetNetworkJSON resets sing-box network sockets without restarting VpnService TUN (e.g. Wi-Fi <-> 5G).
func (c *VPangNCore) ResetNetworkJSON() (string, error) {
	return c.dispatch(http.MethodPost, "/api/v1/system/reset-network", "")
}

// ClearCacheJSON stops the engine if needed, clears sing-box cache.db and stale .srs files, and resets logs.
func (c *VPangNCore) ClearCacheJSON() (string, error) {
	return c.dispatch(http.MethodPost, "/api/v1/system/clear-cache", "{}")
}

// UpdateDefaultInterface informs sing-box's Android interface monitor when ConnectivityManager switches networks.
func (c *VPangNCore) UpdateDefaultInterface(interfaceName string, interfaceIndex int32) {
	c.mu.RLock()
	p := c.platform
	c.mu.RUnlock()
	if p != nil {
		p.UpdateDefaultInterface(interfaceName, interfaceIndex)
	}
}

// CheckUpdateJSON dynamically queries GitHub Releases for the latest Android APK update.
func (c *VPangNCore) CheckUpdateJSON(currentVersion string) (string, error) {
	q := "?platform=android"
	if strings.TrimSpace(currentVersion) != "" {
		q += "&current=" + url.QueryEscape(strings.TrimSpace(currentVersion))
	}
	return c.dispatch(http.MethodGet, "/api/v1/system/update-check"+q, "")
}

// Shutdown stops the proxy core and releases all background goroutines cleanly.
func (c *VPangNCore) Shutdown() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true
	srv := c.server
	c.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return srv.Shutdown(ctx)
}

func (c *VPangNCore) dispatch(method string, path string, body string) (string, error) {
	c.mu.RLock()
	if c.closed || c.handler == nil {
		c.mu.RUnlock()
		return "", errors.New("VPangNCore is closed")
	}
	h := c.handler
	c.mu.RUnlock()

	var req *http.Request
	var err error
	if body != "" {
		req, err = http.NewRequest(method, "http://vpangn.mobile"+path, bytes.NewBufferString(body))
		if err != nil {
			return "", err
		}
		req.Header.Set("Content-Type", "application/json")
	} else {
		req, err = http.NewRequest(method, "http://vpangn.mobile"+path, nil)
		if err != nil {
			return "", err
		}
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	respBody := strings.TrimSpace(rec.Body.String())
	if rec.Code >= 400 {
		var errObj struct {
			Error string `json:"error"`
		}
		if json.Unmarshal([]byte(respBody), &errObj) == nil && errObj.Error != "" {
			return "", fmt.Errorf("HTTP %d: %s", rec.Code, errObj.Error)
		}
		return "", fmt.Errorf("HTTP %d: %s", rec.Code, respBody)
	}
	return respBody, nil
}
