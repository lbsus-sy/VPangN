package shields

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	C "github.com/sagernet/sing-box/constant"
	"github.com/vpangn/vpangn/core/schema"
)

type mockRoundTripper func(*http.Request) (*http.Response, error)

func (f mockRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestShieldsTiersAndRuleGeneration(t *testing.T) {
	cfg := schema.NewDefaultConfig()
	mgr := NewManager(t.TempDir())

	// 1. Off -> zero lists
	cfg.Shields.Level = schema.ShieldsOff
	if got := ActiveLists(&cfg.Shields); len(got) != 0 {
		t.Fatalf("expected 0 active lists for off, got %d", len(got))
	}

	// 2. Standard -> AdGuard DNS + OISD Small + HaGeZi Multi PRO (3 lists)
	cfg.Shields.Level = schema.ShieldsStandard
	stdSets, err := mgr.EnsureCompiledRuleSets(&cfg.Shields)
	if err != nil {
		t.Fatalf("EnsureCompiledRuleSets standard failed: %v", err)
	}
	if len(stdSets) != 3 {
		t.Fatalf("expected 3 standard rule sets, got %d", len(stdSets))
	}

	// 3. Aggressive -> all 5 lists + custom blocklist
	cfg.Shields.Level = schema.ShieldsAggressive
	cfg.Shields.BlocklistDomains = []string{"ad.test.vpangn.local"}
	cfg.Shields.AllowlistDomains = []string{"safe.doubleclick.net"}
	aggSets, err := mgr.EnsureCompiledRuleSets(&cfg.Shields)
	if err != nil {
		t.Fatalf("EnsureCompiledRuleSets aggressive failed: %v", err)
	}
	if len(aggSets) != 6 {
		t.Fatalf("expected 6 aggressive+custom rule sets, got %d", len(aggSets))
	}

	// Verify offline MatchDomain respects allowlist and catches ads
	if blocked, tag := MatchDomain("ads.doubleclick.net", &cfg.Shields, aggSets); !blocked || tag == "" {
		t.Fatalf("expected ads.doubleclick.net to be blocked")
	}
	if blocked, _ := MatchDomain("safe.doubleclick.net", &cfg.Shields, aggSets); blocked {
		t.Fatalf("expected allowlisted safe.doubleclick.net NOT to be blocked")
	}
	if blocked, tag := MatchDomain("sub.ad.test.vpangn.local", &cfg.Shields, aggSets); !blocked || tag != "shields-custom-block" {
		t.Fatalf("expected custom ad domain blocked, got blocked=%v tag=%q", blocked, tag)
	}

	// Verify sing-box rule generation includes DNS reject + QUIC + UDP/443 + general route reject
	ruleSets, dnsRules, routeRules := BuildSingBoxRules(&cfg.Shields, aggSets, BlockOutboundTag, schema.TagProxySelect)
	if len(ruleSets) != 6 {
		t.Fatalf("expected 6 sing-box rule sets, got %d", len(ruleSets))
	}
	if len(dnsRules) != 1 || dnsRules[0].LogicalOptions.Action != C.RuleActionTypeReject {
		t.Fatalf("expected logical DNS reject rule when allowlist is set, got %+v", dnsRules)
	}
	// Expect: allowlist route (1) + QUIC block (1) + UDP/443 block (1) + general block (1) = 4 route rules
	if len(routeRules) != 4 {
		t.Fatalf("expected 4 route rules (allowlist + QUIC + UDP/443 + general), got %d", len(routeRules))
	}
}

func TestShieldsUpdateListWithETag(t *testing.T) {
	mgr := NewManager(t.TempDir())
	hits := 0
	mgr.HTTPClient = &http.Client{
		Transport: mockRoundTripper(func(r *http.Request) (*http.Response, error) {
			hits++
			if r.Header.Get("If-None-Match") == `"v1-etag"` {
				return &http.Response{
					StatusCode: http.StatusNotModified,
					Header:     make(http.Header),
					Body:       io.NopCloser(bytes.NewReader(nil)),
				}, nil
			}
			body := "||ad.example.com^\n||tracker.example.net^\n"
			h := make(http.Header)
			h.Set("ETag", `"v1-etag"`)
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     h,
				Body:       io.NopCloser(bytes.NewReader([]byte(body))),
			}, nil
		}),
	}

	list := &schema.ShieldListConfig{
		Tag:    "test-adguard",
		URL:    "https://filters.mock.local/adguard.txt",
		Format: "adguard",
	}
	updated, count, err := mgr.UpdateList(context.Background(), list)
	if err != nil || !updated || count != 2 {
		t.Fatalf("expected first UpdateList success updated=true count=2, got updated=%v count=%d err=%v", updated, count, err)
	}

	// Second call sends If-None-Match and receives 304 Not Modified
	updated2, count2, err := mgr.UpdateList(context.Background(), list)
	if err != nil || updated2 || count2 != 2 || hits != 2 {
		t.Fatalf("expected 304 no-op on second call, got updated=%v count=%d hits=%d err=%v", updated2, count2, hits, err)
	}
}

func TestStatsTrackerPulseAndPersistence(t *testing.T) {
	statsPath := filepath.Join(t.TempDir(), "shields_stats.json")
	tracker := NewStatsTracker(50000, statsPath)

	ch, unsub := tracker.Subscribe()
	defer unsub()

	ev := tracker.RecordBlock("ad.test.vpangn.local", "tcp", "tls", "shields-adguard-dns")
	if ev.EstimatedSavedBytes != 50000 {
		t.Fatalf("unexpected saved bytes: %+v", ev)
	}

	select {
	case got := <-ch:
		if got.Domain != "ad.test.vpangn.local" {
			t.Fatalf("unexpected pulse event: %+v", got)
		}
	case <-time.After(time.Second):
		t.Fatalf("timed out waiting for live Shields pulse event")
	}

	tracker.RecordBlock("ad.test.vpangn.local", "udp", "quic", "shields-adguard-dns")
	snap := tracker.Snapshot(5)
	if snap.TodayBlockedCount != 2 || snap.TodaySavedBytes != 100000 {
		t.Fatalf("unexpected stats snapshot: %+v", snap)
	}
	if len(snap.TopDomains) != 1 || snap.TopDomains[0].Count != 2 {
		t.Fatalf("unexpected top domains: %+v", snap.TopDomains)
	}

	// Reload from disk into a fresh tracker instance
	reloaded := NewStatsTracker(50000, statsPath)
	snap2 := reloaded.Snapshot(5)
	if snap2.TodayBlockedCount != 2 || snap2.TotalBlockedCount != 2 {
		t.Fatalf("persisted stats mismatch after reload: %+v", snap2)
	}
}
