package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/vpangn/vpangn/core/engine"
	"github.com/vpangn/vpangn/core/parser"
	"github.com/vpangn/vpangn/core/schema"
	"github.com/vpangn/vpangn/core/updater"
	"github.com/vpangn/vpangn/core/warp"
)

// deduplicateNodeTagsAgainstExisting ensures newly imported nodes never collide with existing node tags or reserved tags.
func deduplicateNodeTagsAgainstExisting(existing []schema.NodeConfig, incoming []schema.NodeConfig) []schema.NodeConfig {
	used := map[string]bool{
		schema.TagDirect:      true,
		schema.TagReject:      true,
		schema.TagWarpBuiltin: true,
		schema.TagWarpChain:   true,
		schema.TagProxySelect: true,
		schema.TagAutoURLTest: true,
		schema.TagAIServices:  true,
		schema.TagStreaming:   true,
		schema.TagRegionFast:  true,
		schema.TagAdBlock:     true,
		schema.TagLANDirect:   true,
	}
	for _, n := range existing {
		used[n.Tag] = true
	}

	out := make([]schema.NodeConfig, len(incoming))
	copy(out, incoming)
	for i := range out {
		if out[i].ID == "" {
			out[i].ID = uuid.NewString()
		}
		base := strings.TrimSpace(out[i].Tag)
		if base == "" {
			base = fmt.Sprintf("%s-%s:%d", out[i].Type, out[i].Server, out[i].Port)
		}
		tag := base
		for suffix := 2; used[tag]; suffix++ {
			tag = fmt.Sprintf("%s #%d", base, suffix)
		}
		out[i].Tag = tag
		used[tag] = true
	}
	return out
}

func (s *Server) reloadIfRunning(ctx context.Context, cfgCopy *schema.VPangNConfig) {
	if !s.engine.Status().Running || cfgCopy == nil {
		return
	}
	var warpAcc *warp.Account
	if cfgCopy.Warp.Enabled {
		warpAcc, _ = s.warpStore.Load()
	}
	if err := s.engine.Reload(ctx, cfgCopy, s.startOptions(warpAcc)); err != nil {
		if lb := s.engine.LogBuffer(); lb != nil {
			lb.Append("error", "core", fmt.Sprintf("熱重載失敗: %v", err))
		}
	}
	s.broadcast(WSEvent{Type: "status", Data: s.engine.Status()})
}

// upsertSubscriptionLocked saves or replaces a subscription and all of its grouped nodes,
// creates/preserves its deterministic urltest AutoGroupTag ("sub-auto-<id>"), and optionally selects it.
func (s *Server) upsertSubscriptionLocked(subID, name, subURL, userAgent string, res *parser.SubscriptionResult, autoSelect bool) schema.SubscriptionConfig {
	now := time.Now().UTC().Format(time.RFC3339)

	// Match existing subscription by ID or URL so re-importing updates cleanly instead of duplicating
	existingIdx := -1
	for i, existing := range s.cfg.Subscriptions {
		if (subID != "" && existing.ID == subID) || (subURL != "" && strings.EqualFold(strings.TrimSpace(existing.URL), strings.TrimSpace(subURL))) {
			existingIdx = i
			subID = existing.ID
			break
		}
	}
	if subID == "" {
		subID = uuid.NewString()
	}
	autoGroupTag := schema.SubAutoGroupTag(subID)

	resolvedName := strings.TrimSpace(name)
	if resolvedName == "" && res.Title != "" {
		resolvedName = res.Title
	}
	if resolvedName == "" && existingIdx >= 0 {
		resolvedName = s.cfg.Subscriptions[existingIdx].Name
	}
	if resolvedName == "" {
		resolvedName = fmt.Sprintf("訂閱 %d", len(s.cfg.Subscriptions)+1)
	}

	// Keep all nodes NOT belonging to this subscription
	retained := make([]schema.NodeConfig, 0, len(s.cfg.Nodes))
	for _, n := range s.cfg.Nodes {
		if n.SubscriptionID != subID {
			retained = append(retained, n)
		}
	}

	// Stamp subscription_id & deduplicate tags globally
	tagged := make([]schema.NodeConfig, len(res.Nodes))
	copy(tagged, res.Nodes)
	for i := range tagged {
		tagged[i].SubscriptionID = subID
		tagged[i].Enabled = true
	}
	deduped := deduplicateNodeTagsAgainstExisting(retained, tagged)
	s.cfg.Nodes = append(retained, deduped...)

	sub := schema.SubscriptionConfig{
		ID:                  subID,
		Name:                resolvedName,
		URL:                 strings.TrimSpace(subURL),
		UserAgent:           strings.TrimSpace(userAgent),
		AutoGroupTag:        autoGroupTag,
		AutoUpdate:          true,
		UpdateIntervalHours: 24,
		LastUpdated:         now,
		NodeCount:           len(deduped),
		TrafficInfo:         res.Traffic,
	}
	if existingIdx >= 0 {
		s.cfg.Subscriptions[existingIdx] = sub
	} else {
		s.cfg.Subscriptions = append(s.cfg.Subscriptions, sub)
	}

	// Auto-select this subscription's fastest-node urltest group (Hiddify / v2rayN UX) when requested or currently on WARP
	if len(deduped) > 0 && autoSelect {
		if g := s.cfg.FindGroupByTag(schema.TagProxySelect); g != nil {
			if g.Selected == "" || g.Selected == schema.TagWarpBuiltin || existingIdx < 0 {
				g.Selected = autoGroupTag
				s.cfg.Meta.SelectedNodeID = autoGroupTag
				s.cfg.Meta.ActiveMode = schema.ModeCustom
			}
		}
	}

	s.cfg.Touch()
	_ = saveConfigFile(s.configPath, s.cfg)
	return sub
}

func (s *Server) handleUpdateSubscription(w http.ResponseWriter, r *http.Request) {
	subID := strings.TrimSpace(r.PathValue("id"))
	s.mu.RLock()
	var target *schema.SubscriptionConfig
	for i := range s.cfg.Subscriptions {
		if s.cfg.Subscriptions[i].ID == subID {
			cp := s.cfg.Subscriptions[i]
			target = &cp
			break
		}
	}
	s.mu.RUnlock()

	if target == nil {
		writeError(w, http.StatusNotFound, fmt.Sprintf("subscription %q not found", subID))
		return
	}

	res, err := parser.FetchSubscription(r.Context(), nil, target.URL, target.UserAgent)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if len(res.Nodes) == 0 {
		writeError(w, http.StatusUnprocessableEntity, "訂閱連結未解析到任何有效節點")
		return
	}

	s.mu.Lock()
	sub := s.upsertSubscriptionLocked(target.ID, target.Name, target.URL, target.UserAgent, res, false)
	cfgCopy, _ := s.cfg.Clone()
	s.mu.Unlock()

	if lb := s.engine.LogBuffer(); lb != nil {
		lb.Append("info", "core", fmt.Sprintf("已更新訂閱「%s」：%d 個節點", sub.Name, sub.NodeCount))
	}
	s.reloadIfRunning(r.Context(), cfgCopy)

	writeJSON(w, http.StatusOK, map[string]any{
		"subscription": sub,
		"nodes_count":  sub.NodeCount,
		"warnings":     res.Warnings,
	})
}

func (s *Server) handleUpdateAllSubscriptions(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	subs := make([]schema.SubscriptionConfig, len(s.cfg.Subscriptions))
	copy(subs, s.cfg.Subscriptions)
	s.mu.RUnlock()

	type subUpdateItem struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		NodeCount int    `json:"node_count"`
		Error     string `json:"error,omitempty"`
	}
	results := make([]subUpdateItem, 0, len(subs))
	anyUpdated := false

	for _, sub := range subs {
		res, err := parser.FetchSubscription(r.Context(), nil, sub.URL, sub.UserAgent)
		if err != nil {
			results = append(results, subUpdateItem{ID: sub.ID, Name: sub.Name, Error: err.Error()})
			continue
		}
		if len(res.Nodes) == 0 {
			results = append(results, subUpdateItem{ID: sub.ID, Name: sub.Name, Error: "無有效節點"})
			continue
		}
		s.mu.Lock()
		updated := s.upsertSubscriptionLocked(sub.ID, sub.Name, sub.URL, sub.UserAgent, res, false)
		s.mu.Unlock()
		results = append(results, subUpdateItem{ID: updated.ID, Name: updated.Name, NodeCount: updated.NodeCount})
		anyUpdated = true
	}

	if anyUpdated {
		s.mu.RLock()
		cfgCopy, _ := s.cfg.Clone()
		s.mu.RUnlock()
		s.reloadIfRunning(r.Context(), cfgCopy)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"updated": len(results),
		"results": results,
	})
}

func (s *Server) handleDeleteSubscription(w http.ResponseWriter, r *http.Request) {
	subID := strings.TrimSpace(r.PathValue("id"))
	s.mu.Lock()
	found := false
	removedGroupTag := schema.SubAutoGroupTag(subID)
	nextSubs := make([]schema.SubscriptionConfig, 0, len(s.cfg.Subscriptions))
	for _, sub := range s.cfg.Subscriptions {
		if sub.ID == subID {
			found = true
			if sub.AutoGroupTag != "" {
				removedGroupTag = sub.AutoGroupTag
			}
			continue
		}
		nextSubs = append(nextSubs, sub)
	}
	if !found {
		s.mu.Unlock()
		writeError(w, http.StatusNotFound, fmt.Sprintf("subscription %q not found", subID))
		return
	}
	s.cfg.Subscriptions = nextSubs

	removedNodes := 0
	nextNodes := make([]schema.NodeConfig, 0, len(s.cfg.Nodes))
	removedNodeTags := make(map[string]bool)
	for _, n := range s.cfg.Nodes {
		if n.SubscriptionID == subID {
			removedNodes++
			removedNodeTags[n.Tag] = true
			continue
		}
		nextNodes = append(nextNodes, n)
	}
	s.cfg.Nodes = nextNodes

	// If proxy-select pointed to the removed subscription or one of its nodes, gracefully fall back to WARP
	if g := s.cfg.FindGroupByTag(schema.TagProxySelect); g != nil {
		if g.Selected == removedGroupTag || removedNodeTags[g.Selected] {
			g.Selected = schema.TagWarpBuiltin
			s.cfg.Meta.SelectedNodeID = schema.TagWarpBuiltin
			if len(s.cfg.Nodes) == 0 {
				s.cfg.Meta.ActiveMode = schema.ModeWarp
			}
		}
	}
	s.cfg.Touch()
	_ = saveConfigFile(s.configPath, s.cfg)
	cfgCopy, _ := s.cfg.Clone()
	s.mu.Unlock()

	s.reloadIfRunning(r.Context(), cfgCopy)
	writeJSON(w, http.StatusOK, map[string]any{
		"deleted":       true,
		"removed_nodes": removedNodes,
	})
}

func (s *Server) handleSpeedTestNodes(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Tags           []string `json:"tags"`
		SubscriptionID string   `json:"subscription_id"`
		TestURL        string   `json:"test_url"`
		TimeoutMs      int      `json:"timeout_ms"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	timeout := time.Duration(req.TimeoutMs) * time.Millisecond
	if timeout <= 0 {
		timeout = 8 * time.Second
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

	results := s.engine.SpeedTestNodes(r.Context(), cfg, tags, req.TestURL, timeout)

	// Persist measured speeds back into VPangNConfig so both UI and reloads keep them
	byID := make(map[string]engine.NodeSpeedResult, len(results))
	for _, res := range results {
		byID[res.Tag] = res
	}
	s.mu.Lock()
	for i := range s.cfg.Nodes {
		if res, ok := byID[s.cfg.Nodes[i].Tag]; ok {
			if res.Reachable {
				s.cfg.Nodes[i].LastSpeedMBps = res.SpeedMBps
			} else {
				s.cfg.Nodes[i].LastSpeedMBps = -1
			}
		}
	}
	s.cfg.Touch()
	_ = saveConfigFile(s.configPath, s.cfg)
	s.mu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

func (s *Server) handleSortNodes(w http.ResponseWriter, r *http.Request) {
	var req struct {
		By             string `json:"by"` // real_delay | tcping | speed | name | region
		SubscriptionID string `json:"subscription_id"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	by := strings.ToLower(strings.TrimSpace(req.By))
	if by == "" {
		by = "real_delay"
	}

	rankDelay := func(v int) int {
		if v > 0 {
			return v
		}
		if v == 0 {
			return 999998 // untested
		}
		return 999999 // failed / timeout
	}

	s.mu.Lock()
	sort.SliceStable(s.cfg.Nodes, func(i, j int) bool {
		a, b := s.cfg.Nodes[i], s.cfg.Nodes[j]
		if req.SubscriptionID != "" && (a.SubscriptionID != req.SubscriptionID || b.SubscriptionID != req.SubscriptionID) {
			return false
		}
		switch by {
		case "tcping":
			return rankDelay(a.LastLatencyMs) < rankDelay(b.LastLatencyMs)
		case "speed":
			sa, sb := a.LastSpeedMBps, b.LastSpeedMBps
			if sa <= 0 {
				sa = -1
			}
			if sb <= 0 {
				sb = -1
			}
			return sa > sb
		case "name":
			return strings.ToLower(a.Tag) < strings.ToLower(b.Tag)
		case "region":
			return a.Region.CountryCode < b.Region.CountryCode
		default: // real_delay (falls back to tcping when real_delay untested)
			ra, rb := rankDelay(a.LastRealDelayMs), rankDelay(b.LastRealDelayMs)
			if ra == rb {
				return rankDelay(a.LastLatencyMs) < rankDelay(b.LastLatencyMs)
			}
			return ra < rb
		}
	})
	s.cfg.Touch()
	_ = saveConfigFile(s.configPath, s.cfg)
	total := len(s.cfg.Nodes)
	s.mu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{"sorted": true, "by": by, "count": total})
}

func (s *Server) handleDeduplicateNodes(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	seen := make(map[string]bool, len(s.cfg.Nodes))
	kept := make([]schema.NodeConfig, 0, len(s.cfg.Nodes))
	removed := 0
	for _, n := range s.cfg.Nodes {
		fp := fmt.Sprintf("%s|%s|%d|%s|%s|%s|%s|%s",
			n.Type, strings.ToLower(n.Server), n.Port, n.Auth.UUID, n.Auth.Password, n.Transport.Type, n.Transport.Path, n.TLS.ServerName)
		if seen[fp] {
			removed++
			continue
		}
		seen[fp] = true
		kept = append(kept, n)
	}
	s.cfg.Nodes = kept
	recountSubscriptionsLocked(s.cfg)
	s.cfg.Touch()
	_ = saveConfigFile(s.configPath, s.cfg)
	cfgCopy, _ := s.cfg.Clone()
	s.mu.Unlock()

	if removed > 0 {
		s.reloadIfRunning(r.Context(), cfgCopy)
	}
	writeJSON(w, http.StatusOK, map[string]any{"removed": removed, "remaining": len(kept)})
}

func (s *Server) handlePruneDeadNodes(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SubscriptionID string `json:"subscription_id"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	s.mu.Lock()
	kept := make([]schema.NodeConfig, 0, len(s.cfg.Nodes))
	removed := 0
	for _, n := range s.cfg.Nodes {
		inScope := req.SubscriptionID == "" || n.SubscriptionID == req.SubscriptionID
		isDead := inScope && (n.LastRealDelayMs < 0 || (n.LastRealDelayMs == 0 && n.LastLatencyMs < 0))
		if isDead {
			removed++
			continue
		}
		kept = append(kept, n)
	}
	s.cfg.Nodes = kept
	recountSubscriptionsLocked(s.cfg)
	s.cfg.Touch()
	_ = saveConfigFile(s.configPath, s.cfg)
	cfgCopy, _ := s.cfg.Clone()
	s.mu.Unlock()

	if removed > 0 {
		s.reloadIfRunning(r.Context(), cfgCopy)
	}
	writeJSON(w, http.StatusOK, map[string]any{"removed": removed, "remaining": len(kept)})
}

func recountSubscriptionsLocked(cfg *schema.VPangNConfig) {
	counts := make(map[string]int)
	for _, n := range cfg.Nodes {
		if n.SubscriptionID != "" {
			counts[n.SubscriptionID]++
		}
	}
	for i := range cfg.Subscriptions {
		cfg.Subscriptions[i].NodeCount = counts[cfg.Subscriptions[i].ID]
	}
}

func (s *Server) handleExportNodeURI(w http.ResponseWriter, r *http.Request) {
	idOrTag := r.PathValue("id")
	s.mu.RLock()
	node := s.cfg.FindNodeByID(idOrTag)
	if node == nil {
		node = s.cfg.FindNodeByTag(idOrTag)
	}
	var cp *schema.NodeConfig
	if node != nil {
		c := *node
		cp = &c
	}
	s.mu.RUnlock()

	if cp == nil {
		writeError(w, http.StatusNotFound, fmt.Sprintf("node %q not found", idOrTag))
		return
	}
	uri, err := parser.ExportNodeURI(cp)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	qrB64, _ := parser.GenerateQRCodeBase64(uri, 320)
	writeJSON(w, http.StatusOK, map[string]any{
		"node_id":    cp.ID,
		"tag":        cp.Tag,
		"uri":        uri,
		"qr_png_b64": qrB64,
	})
}

func (s *Server) handleSetRoutingMode(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RoutingMode string `json:"routing_mode"` // rule | global | direct
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	mode := strings.ToLower(strings.TrimSpace(req.RoutingMode))
	switch mode {
	case schema.RoutingModeRule, schema.RoutingModeGlobal, schema.RoutingModeDirect:
	default:
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid routing_mode %q (use rule, global, or direct)", mode))
		return
	}

	s.mu.Lock()
	s.cfg.Meta.RoutingMode = mode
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
		"routing_mode": mode,
		"status":       st,
	})
}

func (s *Server) handleCheckExitIP(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	cfg, _ := s.cfg.Clone()
	s.mu.RUnlock()

	res := s.engine.CheckExitIP(r.Context(), cfg, 7*time.Second)
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleActiveDelay(w http.ResponseWriter, r *http.Request) {
	testURL := strings.TrimSpace(r.URL.Query().Get("url"))
	res := s.engine.CheckActiveDelay(r.Context(), testURL, 5*time.Second)
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleUpdateShields(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	shieldsCopy := s.cfg.Shields
	shieldsCopy.Lists = append([]schema.ShieldListConfig(nil), s.cfg.Shields.Lists...)
	s.mu.RUnlock()

	if shieldsCopy.Level == schema.ShieldsOff {
		writeJSON(w, http.StatusOK, map[string]any{
			"updated_count": 0,
			"total_rules":   0,
			"lists":         []any{},
			"message":       "VPangN Shields 目前已關閉",
		})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 75*time.Second)
	defer cancel()
	summary := s.shieldMgr.UpdateAllActiveListsWithClient(ctx, &shieldsCopy, s.proxyFallbackHTTPClient())

	s.mu.Lock()
	s.cfg.Shields.Lists = shieldsCopy.Lists
	s.cfg.Touch()
	_ = saveConfigFile(s.configPath, s.cfg)
	cfgCopy, _ := s.cfg.Clone()
	s.mu.Unlock()

	if lb := s.engine.LogBuffer(); lb != nil {
		lb.Append("info", "shields", fmt.Sprintf("去廣告規則庫更新完成：%d 份更新，共 %d 條規則", summary.UpdatedCount, summary.TotalRules))
	}
	if summary.UpdatedCount > 0 {
		s.reloadIfRunning(r.Context(), cfgCopy)
		s.broadcast(WSEvent{Type: "shields_updated", Data: summary})
	}
	writeJSON(w, http.StatusOK, summary)
}

// ShouldDisconnectOnExit reports whether UI exit/crash should stop the proxy core & restore system proxy.
func (s *Server) ShouldDisconnectOnExit() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.cfg == nil {
		return true
	}
	return s.cfg.Meta.ShouldDisconnectOnExit()
}

func (s *Server) proxyFallbackHTTPClient() *http.Client {
	st := s.engine.Status()
	if !st.Running || strings.TrimSpace(st.MixedListen) == "" {
		return nil
	}
	u, err := url.Parse("http://" + st.MixedListen)
	if err != nil {
		return nil
	}
	return &http.Client{
		Timeout: 45 * time.Second,
		Transport: &http.Transport{
			Proxy: http.ProxyURL(u),
		},
	}
}

func (s *Server) handleClearCache(w http.ResponseWriter, r *http.Request) {
	wasRunning := s.engine.Status().Running
	if wasRunning {
		_ = s.engine.Stop()
	}

	var freedBytes int64
	removedFiles := 0
	removeFile := func(p string) {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			sz := info.Size()
			if os.Remove(p) == nil {
				freedBytes += sz
				removedFiles++
			}
		}
	}

	// Remove sing-box bbolt cache files (main + any per-PID fallback caches)
	if matches, err := filepath.Glob(filepath.Join(s.dataDir, "cache*.db*")); err == nil {
		for _, m := range matches {
			removeFile(m)
		}
	}
	// Remove compiled Shields .srs caches & seed marker so fresh rules recompile cleanly
	if s.shieldMgr != nil && s.shieldMgr.DataDir != "" {
		removeFile(filepath.Join(s.shieldMgr.DataDir, "seed_version.txt"))
		if matches, err := filepath.Glob(filepath.Join(s.shieldMgr.DataDir, "*.srs")); err == nil {
			for _, m := range matches {
				removeFile(m)
			}
		}
	}

	// Clean any leftover update staging files / orphan fallback caches
	if orphanRemoved, orphanFreed := updater.CleanupOrphanCacheFiles(s.dataDir); orphanRemoved > 0 {
		removedFiles += orphanRemoved
		freedBytes += orphanFreed
	}

	// Reset cached rule counts & ETags so next Shields sync fetches cleanly
	s.mu.Lock()
	for i := range s.cfg.Shields.Lists {
		s.cfg.Shields.Lists[i].RuleCount = 0
		s.cfg.Shields.Lists[i].ETag = ""
		s.cfg.Shields.Lists[i].LastUpdated = ""
		s.cfg.Shields.Lists[i].LocalSRSPath = ""
	}
	s.cfg.Touch()
	_ = saveConfigFile(s.configPath, s.cfg)
	s.mu.Unlock()

	if lb := s.engine.LogBuffer(); lb != nil {
		lb.Clear()
		lb.Append("info", "core", fmt.Sprintf("已清除快取（釋放 %d bytes，移除 %d 個快取檔）", freedBytes, removedFiles))
	}

	st := s.engine.Status()
	s.broadcast(WSEvent{Type: "status", Data: st})
	writeJSON(w, http.StatusOK, map[string]any{
		"cleared":       true,
		"was_running":   wasRunning,
		"freed_bytes":   freedBytes,
		"removed_files": removedFiles,
		"status":        st,
	})
}

// migrateLoadedConfig upgrades legacy v1.0 / v1.1 / v1.2 persisted configs automatically on startup:
//  1. Fixes legacy dns-local UDP 1.1.1.1 -> OS local resolver
//  2. Resets stale pre-v1.1 fake TCP-443 WARP endpoints (e.g. 188.114.96.205 · 3ms) to Cloudflare official endpoint
//  3. Auto-heals saved WebSocket / HTTPUpgrade nodes (?ed=2048, bracketed Host, Host <-> SNI, http/1.1 ALPN)
//  4. Tunes TUN MTU 1400 -> 1280 for WARP PMTU stability & upgrades Shields lists with HaGeZi Multi PRO / PRO++
func migrateLoadedConfig(cfg *schema.VPangNConfig) bool {
	if cfg == nil {
		return false
	}
	changed := false

	// 1. Migrate legacy dns-local UDP -> local
	for i := range cfg.DNS.Servers {
		if cfg.DNS.Servers[i].Tag == "dns-local" && cfg.DNS.Servers[i].Type == "udp" {
			cfg.DNS.Servers[i].Type = "local"
			cfg.DNS.Servers[i].Server = ""
			cfg.DNS.Servers[i].ServerPort = 0
			cfg.DNS.Servers[i].Detour = ""
			changed = true
		}
	}

	// 2. Reset stale pre-v1.1 fake TCP-443 WARP endpoints (3ms / 4ms fake latency on raw Cloudflare Anycast IP)
	epAddr := strings.TrimSpace(cfg.Warp.Endpoint.Address)
	if epAddr != "" && epAddr != warp.DefaultWARPEndpointHost && net.ParseIP(epAddr) != nil &&
		cfg.Warp.Endpoint.LastLatencyMs > 0 && cfg.Warp.Endpoint.LastLatencyMs <= 12 {
		cfg.Warp.Endpoint.Address = warp.DefaultWARPEndpointHost
		cfg.Warp.Endpoint.Port = warp.DefaultWARPEndpointPort
		cfg.Warp.Endpoint.LastLatencyMs = 0
		changed = true
	}

	// 3. Auto-heal saved WebSocket / HTTPUpgrade nodes
	for i := range cfg.Nodes {
		beforeHost := cfg.Nodes[i].Transport.Host
		beforePath := cfg.Nodes[i].Transport.Path
		beforeED := cfg.Nodes[i].Transport.MaxEarlyData
		beforeSNI := cfg.Nodes[i].TLS.ServerName
		parser.SyncTransportAndTLS(&cfg.Nodes[i].Transport, &cfg.Nodes[i].TLS)
		if cfg.Nodes[i].Type == schema.NodeVLESS &&
			cfg.Nodes[i].Transport.Type != "" && cfg.Nodes[i].Transport.Type != schema.TransportTCP &&
			cfg.Nodes[i].Auth.Flow != "" {
			cfg.Nodes[i].Auth.Flow = ""
			changed = true
		}
		if cfg.Nodes[i].Transport.Host != beforeHost ||
			cfg.Nodes[i].Transport.Path != beforePath ||
			cfg.Nodes[i].Transport.MaxEarlyData != beforeED ||
			cfg.Nodes[i].TLS.ServerName != beforeSNI {
			changed = true
		}
	}

	// 4. Clamp legacy TUN MTU 1400 -> 1280 to prevent WARP PMTU fragmentation hangs
	if cfg.Warp.Enabled && cfg.Engine.TUN.MTU == 1400 {
		cfg.Engine.TUN.MTU = 1280
		changed = true
	}

	// 5. Ensure Brave-grade HaGeZi Multi PRO & PRO++ lists exist in Shields config
	hasHaGeZiPro := false
	for i := range cfg.Shields.Lists {
		if cfg.Shields.Lists[i].Tag == "shields-hagezi-pro" {
			hasHaGeZiPro = true
		}
		if cfg.Shields.Lists[i].Tag == "shields-easylist" && strings.Contains(cfg.Shields.Lists[i].URL, "easylist.to") {
			cfg.Shields.Lists[i].Name = "HaGeZi PRO++ & EasyPrivacy"
			cfg.Shields.Lists[i].URL = "https://cdn.jsdelivr.net/gh/hagezi/dns-blocklists@latest/adblock/pro.plus.txt"
			cfg.Shields.Lists[i].Format = "adguard"
			cfg.Shields.Lists[i].ETag = ""
			cfg.Shields.Lists[i].RuleCount = 0
			changed = true
		}
	}
	if !hasHaGeZiPro && len(cfg.Shields.Lists) > 0 {
		cfg.Shields.Lists = append(cfg.Shields.Lists, schema.ShieldListConfig{
			ID:                  "shield-hagezi-pro",
			Tag:                 "shields-hagezi-pro",
			Name:                "HaGeZi Multi PRO",
			Tier:                schema.ShieldsStandard,
			URL:                 "https://cdn.jsdelivr.net/gh/hagezi/dns-blocklists@latest/adblock/pro.txt",
			Format:              "adguard",
			Enabled:             true,
			UpdateIntervalHours: 24,
		})
		changed = true
	}

	return changed
}

func (s *Server) handleGetLogs(w http.ResponseWriter, r *http.Request) {
	limit := 150
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	lb := s.engine.LogBuffer()
	if lb == nil {
		writeJSON(w, http.StatusOK, map[string]any{"entries": []engine.LogEntry{}})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": lb.Entries(limit)})
}

func (s *Server) handleClearLogs(w http.ResponseWriter, r *http.Request) {
	if lb := s.engine.LogBuffer(); lb != nil {
		lb.Clear()
	}
	writeJSON(w, http.StatusOK, map[string]any{"cleared": true})
}

func (s *Server) handleGetConnections(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"connections": s.engine.ActiveConnections(),
	})
}

func (s *Server) handleCheckUpdate(w http.ResponseWriter, r *http.Request) {
	platform := strings.TrimSpace(r.URL.Query().Get("platform"))
	current := strings.TrimSpace(r.URL.Query().Get("current"))
	if current == "" {
		current = CoreAPIVersion
	}
	info, err := updater.CheckLatest(r.Context(), updater.CheckOptions{
		CurrentVersion: current,
		Platform:       platform,
		ProxyClient:    s.proxyFallbackHTTPClient(),
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, fmt.Sprintf("檢查更新失敗: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, info)
}
