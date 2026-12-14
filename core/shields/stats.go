package shields

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// BlockedEvent describes a single ad/tracker block event pushed to the dashboard pulse indicator.
type BlockedEvent struct {
	Timestamp           string `json:"timestamp"`
	Domain              string `json:"domain"`
	Network             string `json:"network"`
	Protocol            string `json:"protocol,omitempty"`
	RuleSetTag          string `json:"rule_set_tag,omitempty"`
	EstimatedSavedBytes int64  `json:"estimated_saved_bytes"`
}

// DomainCount aggregates blocked hits per domain.
type DomainCount struct {
	Domain string `json:"domain"`
	Count  int64  `json:"count"`
}

// StatsSnapshot is returned by GET /api/v1/shields/stats and broadcast via WebSocket.
type StatsSnapshot struct {
	Date              string         `json:"date"`
	TodayBlockedCount int64          `json:"today_blocked_count"`
	TodaySavedBytes   int64          `json:"today_saved_bytes"`
	TotalBlockedCount int64          `json:"total_blocked_count"`
	TotalSavedBytes   int64          `json:"total_saved_bytes"`
	TopDomains        []DomainCount  `json:"top_domains"`
	RecentEvents      []BlockedEvent `json:"recent_events"`
}

type persistedStats struct {
	Date              string           `json:"date"`
	TodayBlockedCount int64            `json:"today_blocked_count"`
	TodaySavedBytes   int64            `json:"today_saved_bytes"`
	TotalBlockedCount int64            `json:"total_blocked_count"`
	TotalSavedBytes   int64            `json:"total_saved_bytes"`
	DomainCounts      map[string]int64 `json:"domain_counts"`
}

// StatsTracker tracks real-time ad/tracker blocking telemetry with daily rollover and live subscribers.
type StatsTracker struct {
	mu               sync.RWMutex
	nowFunc          func() time.Time
	avgBytesPerBlock int64
	date             string
	todayBlocked     int64
	todaySavedBytes  int64
	totalBlocked     int64
	totalSavedBytes  int64
	domainCounts     map[string]int64
	recentEvents     []BlockedEvent
	maxRecent        int
	subscribers      map[int]chan BlockedEvent
	nextSubID        int
	persistPath      string
}

// NewStatsTracker creates a Shields telemetry tracker.
func NewStatsTracker(avgSavedBytesPerBlock int64, persistPath string) *StatsTracker {
	if avgSavedBytesPerBlock <= 0 {
		avgSavedBytesPerBlock = 49152 // ~48 KB default
	}
	now := time.Now
	t := &StatsTracker{
		nowFunc:          now,
		avgBytesPerBlock: avgSavedBytesPerBlock,
		date:             now().Format("2006-01-02"),
		domainCounts:     make(map[string]int64),
		recentEvents:     make([]BlockedEvent, 0, 50),
		maxRecent:        50,
		subscribers:      make(map[int]chan BlockedEvent),
		persistPath:      persistPath,
	}
	if persistPath != "" {
		_ = t.Load(persistPath)
	}
	return t
}

// RecordBlock records a blocked ad/tracker hit, increments counters, and notifies live subscribers.
func (t *StatsTracker) RecordBlock(domain, network, protocol, ruleSetTag string) BlockedEvent {
	t.mu.Lock()
	now := t.nowFunc()
	today := now.Format("2006-01-02")
	if today != t.date {
		t.date = today
		t.todayBlocked = 0
		t.todaySavedBytes = 0
		t.domainCounts = make(map[string]int64)
	}

	saved := t.avgBytesPerBlock
	t.todayBlocked++
	t.todaySavedBytes += saved
	t.totalBlocked++
	t.totalSavedBytes += saved

	if domain != "" {
		t.domainCounts[domain]++
	}

	ev := BlockedEvent{
		Timestamp:           now.UTC().Format(time.RFC3339Nano),
		Domain:              domain,
		Network:             network,
		Protocol:            protocol,
		RuleSetTag:          ruleSetTag,
		EstimatedSavedBytes: saved,
	}
	t.recentEvents = append(t.recentEvents, ev)
	if len(t.recentEvents) > t.maxRecent {
		t.recentEvents = t.recentEvents[len(t.recentEvents)-t.maxRecent:]
	}

	subs := make([]chan BlockedEvent, 0, len(t.subscribers))
	for _, ch := range t.subscribers {
		subs = append(subs, ch)
	}
	persistPath := t.persistPath
	t.mu.Unlock()

	for _, ch := range subs {
		select {
		case ch <- ev:
		default:
			// Drop if slow subscriber so packet routing never stalls
		}
	}

	if persistPath != "" {
		_ = t.Save(persistPath)
	}
	return ev
}

// Snapshot returns a point-in-time summary of today's and lifetime ad-block telemetry.
func (t *StatsTracker) Snapshot(topN int) StatsSnapshot {
	if topN <= 0 {
		topN = 10
	}
	t.mu.RLock()
	defer t.mu.RUnlock()

	today := t.nowFunc().Format("2006-01-02")
	todayBlocked := t.todayBlocked
	todaySaved := t.todaySavedBytes
	if today != t.date {
		todayBlocked = 0
		todaySaved = 0
	}

	top := make([]DomainCount, 0, len(t.domainCounts))
	if today == t.date {
		for dom, cnt := range t.domainCounts {
			top = append(top, DomainCount{Domain: dom, Count: cnt})
		}
		sort.Slice(top, func(i, j int) bool {
			if top[i].Count != top[j].Count {
				return top[i].Count > top[j].Count
			}
			return top[i].Domain < top[j].Domain
		})
		if len(top) > topN {
			top = top[:topN]
		}
	}

	recent := make([]BlockedEvent, len(t.recentEvents))
	copy(recent, t.recentEvents)

	return StatsSnapshot{
		Date:              today,
		TodayBlockedCount: todayBlocked,
		TodaySavedBytes:   todaySaved,
		TotalBlockedCount: t.totalBlocked,
		TotalSavedBytes:   t.totalSavedBytes,
		TopDomains:        top,
		RecentEvents:      recent,
	}
}

// Subscribe registers a channel that receives real-time BlockedEvent pulses.
func (t *StatsTracker) Subscribe() (<-chan BlockedEvent, func()) {
	t.mu.Lock()
	defer t.mu.Unlock()
	id := t.nextSubID
	t.nextSubID++
	ch := make(chan BlockedEvent, 64)
	t.subscribers[id] = ch
	unsubscribe := func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		if existing, ok := t.subscribers[id]; ok {
			delete(t.subscribers, id)
			close(existing)
		}
	}
	return ch, unsubscribe
}

// Save atomically persists daily and cumulative telemetry to disk.
func (t *StatsTracker) Save(path string) error {
	t.mu.RLock()
	p := persistedStats{
		Date:              t.date,
		TodayBlockedCount: t.todayBlocked,
		TodaySavedBytes:   t.todaySavedBytes,
		TotalBlockedCount: t.totalBlocked,
		TotalSavedBytes:   t.totalSavedBytes,
		DomainCounts:      make(map[string]int64, len(t.domainCounts)),
	}
	for k, v := range t.domainCounts {
		p.DomainCounts[k] = v
	}
	t.mu.RUnlock()

	raw, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// Load restores persisted telemetry from disk, rolling over daily counts if the date changed.
func (t *StatsTracker) Load(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	var p persistedStats
	if err := json.Unmarshal(raw, &p); err != nil {
		return err
	}

	t.mu.Lock()
	defer t.mu.Unlock()
	today := t.nowFunc().Format("2006-01-02")
	t.totalBlocked = p.TotalBlockedCount
	t.totalSavedBytes = p.TotalSavedBytes
	t.date = today
	if p.Date == today {
		t.todayBlocked = p.TodayBlockedCount
		t.todaySavedBytes = p.TodaySavedBytes
		if p.DomainCounts != nil {
			t.domainCounts = p.DomainCounts
		}
	} else {
		t.todayBlocked = 0
		t.todaySavedBytes = 0
		t.domainCounts = make(map[string]int64)
	}
	return nil
}
