package shields

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json/badoption"
	"github.com/vpangn/vpangn/core/parser"
	"github.com/vpangn/vpangn/core/schema"
)

const (
	// BlockOutboundTag is the sing-box block outbound tag routed for Shields hits,
	// allowing our ConnectionTracker to count and pulse-notify every blocked ad/tracker request.
	BlockOutboundTag = "shields-block"
)

// CompiledShieldSet points to a ready-to-load binary .srs file on disk.
type CompiledShieldSet struct {
	Tag       string `json:"tag"`
	Name      string `json:"name"`
	Tier      string `json:"tier"`
	SRSPath   string `json:"srs_path"`
	RuleCount int    `json:"rule_count"`
}

// Manager manages VPangN Shields three-tier rule sets, local .srs compilation, and remote updates.
type Manager struct {
	DataDir    string
	HTTPClient *http.Client
}

// NewManager creates a Shields Manager storing compiled .srs files under dataDir/shields.
func NewManager(dataDir string) *Manager {
	return &Manager{
		DataDir:    filepath.Join(dataDir, "shields"),
		HTTPClient: &http.Client{Timeout: 45 * time.Second},
	}
}

// ShieldsListUpdateResult reports the outcome of updating a single remote Shields rule list.
type ShieldsListUpdateResult struct {
	Tag       string `json:"tag"`
	Name      string `json:"name"`
	Updated   bool   `json:"updated"`
	RuleCount int    `json:"rule_count"`
	Error     string `json:"error,omitempty"`
}

// ShieldsUpdateSummary aggregates results from updating all active Shields remote lists.
type ShieldsUpdateSummary struct {
	UpdatedCount int                       `json:"updated_count"`
	TotalRules   int                       `json:"total_rules"`
	Lists        []ShieldsListUpdateResult `json:"lists"`
}

// ActiveLists returns the enabled ShieldListConfig entries matching the configured protection tier.
func ActiveLists(cfg *schema.ShieldsConfig) []schema.ShieldListConfig {
	if cfg == nil || cfg.Level == schema.ShieldsOff {
		return nil
	}
	var out []schema.ShieldListConfig
	for _, list := range cfg.Lists {
		if !list.Enabled {
			continue
		}
		switch cfg.Level {
		case schema.ShieldsStandard:
			if list.Tier == schema.ShieldsStandard || list.Tier == "custom" {
				out = append(out, list)
			}
		case schema.ShieldsAggressive:
			out = append(out, list)
		}
	}
	return out
}

// EnsureCompiledRuleSets verifies that every active Shields list has a valid binary .srs file on disk.
// Missing or outdated legacy seed lists are compiled immediately from built-in comprehensive seed rules
// so startup never blocks on network while delivering strong out-of-the-box blocking.
func (m *Manager) EnsureCompiledRuleSets(cfg *schema.ShieldsConfig) ([]CompiledShieldSet, error) {
	if cfg == nil || cfg.Level == schema.ShieldsOff {
		return nil, nil
	}
	if err := os.MkdirAll(m.DataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create shields dir: %w", err)
	}

	versionFile := filepath.Join(m.DataDir, "seed_version.txt")
	existingVer, _ := os.ReadFile(versionFile)
	seedUpgraded := strings.TrimSpace(string(existingVer)) != CurrentSeedVersion

	active := ActiveLists(cfg)
	compiled := make([]CompiledShieldSet, 0, len(active)+1)

	for _, list := range active {
		srsPath := list.LocalSRSPath
		if srsPath == "" {
			srsPath = filepath.Join(m.DataDir, sanitizeTag(list.Tag)+".srs")
		}
		ruleCount := list.RuleCount
		info, statErr := os.Stat(srsPath)
		// Rebuild if missing OR if legacy v1 tiny seed (< 16 KiB) needs upgrading to v2 comprehensive seed.
		// Never overwrite large remote-downloaded lists (>= 16 KiB).
		needsSeed := statErr != nil || (seedUpgraded && info.Size() < 16*1024)
		if needsSeed {
			seedText, ok := builtInSeedRules[list.Tag]
			if !ok {
				if statErr != nil {
					continue
				}
			} else {
				parsed := parser.ParseAdBlockRules(seedText)
				if err := parser.CompileToSRSFile(parsed, srsPath); err != nil {
					return nil, fmt.Errorf("compile seed srs %s: %w", list.Tag, err)
				}
				ruleCount = parsed.TotalCount
			}
		}
		compiled = append(compiled, CompiledShieldSet{
			Tag:       list.Tag,
			Name:      list.Name,
			Tier:      list.Tier,
			SRSPath:   srsPath,
			RuleCount: ruleCount,
		})
	}
	if seedUpgraded {
		_ = os.WriteFile(versionFile, []byte(CurrentSeedVersion+"\n"), 0o644)
	}

	// Compile user custom blocklist domains into an independent binary .srs rule set
	if len(cfg.BlocklistDomains) > 0 {
		var sb strings.Builder
		for _, dom := range cfg.BlocklistDomains {
			d := strings.TrimSpace(dom)
			if d != "" {
				sb.WriteString("||")
				sb.WriteString(strings.TrimPrefix(d, "."))
				sb.WriteString("^\n")
			}
		}
		parsed := parser.ParseAdBlockRules(sb.String())
		if parsed.TotalCount > 0 {
			customPath := filepath.Join(m.DataDir, "shields-custom-block.srs")
			if err := parser.CompileToSRSFile(parsed, customPath); err != nil {
				return nil, fmt.Errorf("compile custom blocklist srs: %w", err)
			}
			compiled = append(compiled, CompiledShieldSet{
				Tag:       "shields-custom-block",
				Name:      "Custom Blocklist",
				Tier:      "custom",
				SRSPath:   customPath,
				RuleCount: parsed.TotalCount,
			})
		}
	}

	return compiled, nil
}

// UpdateList downloads a remote adblock / QX list (with ETag support), parses it, and compiles it to .srs.
func (m *Manager) UpdateList(ctx context.Context, list *schema.ShieldListConfig) (updated bool, ruleCount int, err error) {
	return m.UpdateListWithClient(ctx, list, nil)
}

// UpdateListWithClient downloads a remote list using fallbackClient (e.g. via live proxy) if direct client fails.
func (m *Manager) UpdateListWithClient(ctx context.Context, list *schema.ShieldListConfig, fallbackClient *http.Client) (updated bool, ruleCount int, err error) {
	if list == nil || strings.TrimSpace(list.URL) == "" {
		return false, 0, fmt.Errorf("shield list URL is empty")
	}
	client := m.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 45 * time.Second}
	}
	doFetch := func(c *http.Client) (*http.Response, error) {
		req, reqErr := http.NewRequestWithContext(ctx, http.MethodGet, list.URL, nil)
		if reqErr != nil {
			return nil, reqErr
		}
		req.Header.Set("User-Agent", "VPangN-Shields/1.3")
		if list.ETag != "" {
			req.Header.Set("If-None-Match", list.ETag)
		}
		return c.Do(req)
	}

	resp, err := doFetch(client)
	if err != nil && fallbackClient != nil {
		resp, err = doFetch(fallbackClient)
	}
	if err != nil {
		return false, 0, fmt.Errorf("download shield list %s: %w", list.Tag, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotModified {
		return false, list.RuleCount, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return false, 0, fmt.Errorf("shield list %s returned HTTP %d", list.Tag, resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20)) // 32 MiB cap
	if err != nil {
		return false, 0, err
	}

	srsPath := list.LocalSRSPath
	if srsPath == "" {
		srsPath = filepath.Join(m.DataDir, sanitizeTag(list.Tag)+".srs")
	}

	if list.Format == "binary_srs" {
		if err := os.MkdirAll(filepath.Dir(srsPath), 0o755); err != nil {
			return false, 0, err
		}
		if err := os.WriteFile(srsPath, body, 0o644); err != nil {
			return false, 0, err
		}
		list.LocalSRSPath = srsPath
		if etag := resp.Header.Get("ETag"); etag != "" {
			list.ETag = etag
		}
		return true, list.RuleCount, nil
	}

	var parsed *parser.ParsedRuleSet
	if list.Format == "qx" {
		parsed = parser.ParseQuantumultXRules(string(body))
	} else {
		parsed = parser.ParseAdBlockRules(string(body))
	}
	// Union with our built-in curated seed for this tag (if any) so major telemetry & AdBlocker-Test
	// tracker domains remain covered even when upstream lists defer them to larger/aggressive tiers.
	if seedText, hasSeed := builtInSeedRules[list.Tag]; hasSeed && list.Format != "qx" {
		seedParsed := parser.ParseAdBlockRules(seedText)
		mergeParsedRuleSets(parsed, seedParsed)
	}
	if parsed.TotalCount == 0 {
		return false, 0, fmt.Errorf("shield list %s produced zero valid rules", list.Tag)
	}

	if err := parser.CompileToSRSFile(parsed, srsPath); err != nil {
		return false, 0, err
	}
	list.LocalSRSPath = srsPath
	list.RuleCount = parsed.TotalCount
	list.LastUpdated = time.Now().UTC().Format(time.RFC3339)
	if etag := resp.Header.Get("ETag"); etag != "" {
		list.ETag = etag
	}
	return true, parsed.TotalCount, nil
}

// UpdateAllActiveLists concurrently downloads & compiles all active remote Shields rule sets.
func (m *Manager) UpdateAllActiveLists(ctx context.Context, cfg *schema.ShieldsConfig) ShieldsUpdateSummary {
	return m.UpdateAllActiveListsWithClient(ctx, cfg, nil)
}

// UpdateAllActiveListsWithClient concurrently downloads active remote lists with an optional proxy fallback client.
func (m *Manager) UpdateAllActiveListsWithClient(ctx context.Context, cfg *schema.ShieldsConfig, fallbackClient *http.Client) ShieldsUpdateSummary {
	var summary ShieldsUpdateSummary
	if cfg == nil || cfg.Level == schema.ShieldsOff {
		return summary
	}
	activeSet := make(map[string]bool)
	for _, a := range ActiveLists(cfg) {
		activeSet[a.Tag] = true
	}

	type idxWork struct {
		idx  int
		copy schema.ShieldListConfig
	}
	var works []idxWork
	for i := range cfg.Lists {
		if activeSet[cfg.Lists[i].Tag] && strings.TrimSpace(cfg.Lists[i].URL) != "" {
			works = append(works, idxWork{idx: i, copy: cfg.Lists[i]})
		}
	}

	results := make([]ShieldsListUpdateResult, len(works))
	updatedCopies := make([]schema.ShieldListConfig, len(works))
	var wg sync.WaitGroup
	for i, w := range works {
		wg.Add(1)
		go func(slot int, item idxWork) {
			defer wg.Done()
			cp := item.copy
			updated, count, err := m.UpdateListWithClient(ctx, &cp, fallbackClient)
			updatedCopies[slot] = cp
			res := ShieldsListUpdateResult{
				Tag:       cp.Tag,
				Name:      cp.Name,
				Updated:   updated,
				RuleCount: count,
			}
			if err != nil {
				res.Error = err.Error()
			}
			results[slot] = res
		}(i, w)
	}
	wg.Wait()

	for i, w := range works {
		if results[i].Error == "" {
			cfg.Lists[w.idx] = updatedCopies[i]
			if results[i].Updated {
				summary.UpdatedCount++
			}
		}
		summary.TotalRules += cfg.Lists[w.idx].RuleCount
	}
	summary.Lists = results
	return summary
}

// BuildSingBoxRules constructs sing-box RuleSet, DNSRule, and Route Rule definitions for VPangN Shields:
//   - User allowlist bypasses Shields cleanly
//   - DNS layer rejects ad/tracker queries directly
//   - Route layer blocks both standard connections AND UDP/443 (QUIC/HTTP3) for matched ad rule sets
//     via blockOutboundTag so ConnectionTracker records real-time stats and emits UI pulse events.
func BuildSingBoxRules(
	cfg *schema.ShieldsConfig,
	sets []CompiledShieldSet,
	blockOutboundTag string,
	allowBypassOutbound string,
) (ruleSets []option.RuleSet, dnsRules []option.DNSRule, routeRules []option.Rule) {
	if cfg == nil || cfg.Level == schema.ShieldsOff || len(sets) == 0 {
		return nil, nil, nil
	}
	if blockOutboundTag == "" {
		blockOutboundTag = BlockOutboundTag
	}

	tags := make(badoption.Listable[string], 0, len(sets))
	for _, s := range sets {
		tags = append(tags, s.Tag)
		ruleSets = append(ruleSets, option.RuleSet{
			Type:   C.RuleSetTypeLocal,
			Tag:    badoption.Listable[string]{s.Tag},
			Format: C.RuleSetFormatBinary,
			LocalOptions: option.LocalRuleSet{
				Path: s.SRSPath,
			},
		})
	}

	// 1. Allowlist precedence (skip Shields when user explicitly allowlisted a domain)
	if len(cfg.AllowlistDomains) > 0 && allowBypassOutbound != "" {
		routeRules = append(routeRules, option.Rule{
			Type: C.RuleTypeDefault,
			DefaultOptions: option.DefaultRule{
				RawDefaultRule: option.RawDefaultRule{
					DomainSuffix: cleanDomainList(cfg.AllowlistDomains),
				},
				RuleAction: option.RuleAction{
					Action: C.RuleActionTypeRoute,
					RouteOptions: option.RouteActionOptions{
						Outbound: allowBypassOutbound,
					},
				},
			},
		})
	}

	// 2. DNS layer reject rule (NXDOMAIN / drop)
	dnsRejectMethod := C.RuleActionRejectMethodDefault
	if cfg.DNSRejectMode == schema.DNSRejectRefused {
		dnsRejectMethod = C.RuleActionRejectMethodDefault
	}
	if len(cfg.AllowlistDomains) > 0 {
		// Logical AND: matches ad rule_set AND NOT in allowlist
		dnsRules = append(dnsRules, option.DNSRule{
			Type: C.RuleTypeLogical,
			LogicalOptions: option.LogicalDNSRule{
				RawLogicalDNSRule: option.RawLogicalDNSRule{
					Mode: C.LogicalTypeAnd,
					Rules: []option.DNSRule{
						{
							Type: C.RuleTypeDefault,
							DefaultOptions: option.DefaultDNSRule{
								RawDefaultDNSRule: option.RawDefaultDNSRule{
									RuleSet: tags,
								},
							},
						},
						{
							Type: C.RuleTypeDefault,
							DefaultOptions: option.DefaultDNSRule{
								RawDefaultDNSRule: option.RawDefaultDNSRule{
									DomainSuffix: cleanDomainList(cfg.AllowlistDomains),
									Invert:       true,
								},
							},
						},
					},
				},
				DNSRuleAction: option.DNSRuleAction{
					Action: C.RuleActionTypeReject,
					RejectOptions: option.RejectActionOptions{
						Method: dnsRejectMethod,
					},
				},
			},
		})
	} else {
		dnsRules = append(dnsRules, option.DNSRule{
			Type: C.RuleTypeDefault,
			DefaultOptions: option.DefaultDNSRule{
				RawDefaultDNSRule: option.RawDefaultDNSRule{
					RuleSet: tags,
				},
				DNSRuleAction: option.DNSRuleAction{
					Action: C.RuleActionTypeReject,
					RejectOptions: option.RejectActionOptions{
						Method: dnsRejectMethod,
					},
				},
			},
		})
	}

	// 3. Route layer: explicit QUIC / UDP-443 anti-bypass blocking for matched ad domains
	if cfg.BlockQUICForAds {
		routeRules = append(routeRules,
			option.Rule{
				Type: C.RuleTypeDefault,
				DefaultOptions: option.DefaultRule{
					RawDefaultRule: option.RawDefaultRule{
						Protocol: badoption.Listable[string]{C.ProtocolQUIC},
						RuleSet:  tags,
					},
					RuleAction: option.RuleAction{
						Action: C.RuleActionTypeRoute,
						RouteOptions: option.RouteActionOptions{
							Outbound: blockOutboundTag,
						},
					},
				},
			},
			option.Rule{
				Type: C.RuleTypeDefault,
				DefaultOptions: option.DefaultRule{
					RawDefaultRule: option.RawDefaultRule{
						Network: badoption.Listable[string]{"udp"},
						Port:    badoption.Listable[uint16]{443},
						RuleSet: tags,
					},
					RuleAction: option.RuleAction{
						Action: C.RuleActionTypeRoute,
						RouteOptions: option.RouteActionOptions{
							Outbound: blockOutboundTag,
						},
					},
				},
			},
		)
	}

	// 4. Route layer: general ad/tracker block for all protocols
	routeRules = append(routeRules, option.Rule{
		Type: C.RuleTypeDefault,
		DefaultOptions: option.DefaultRule{
			RawDefaultRule: option.RawDefaultRule{
				RuleSet: tags,
			},
			RuleAction: option.RuleAction{
				Action: C.RuleActionTypeRoute,
				RouteOptions: option.RouteActionOptions{
					Outbound: blockOutboundTag,
				},
			},
		},
	})

	return ruleSets, dnsRules, routeRules
}

// MatchDomain checks offline whether a domain is blocked by active Shields .srs rule sets.
func MatchDomain(domain string, cfg *schema.ShieldsConfig, sets []CompiledShieldSet) (bool, string) {
	if cfg == nil || cfg.Level == schema.ShieldsOff {
		return false, ""
	}
	host := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(domain), "."))
	if host == "" {
		return false, ""
	}
	for _, allowed := range cfg.AllowlistDomains {
		if domainMatchesSuffix(host, allowed) {
			return false, ""
		}
	}
	for _, set := range sets {
		compat, err := parser.ReadSRSFile(set.SRSPath)
		if err != nil {
			continue
		}
		for _, hr := range compat.Options.Rules {
			if hr.Type != C.RuleTypeDefault && hr.Type != "" {
				continue
			}
			for _, d := range hr.DefaultOptions.Domain {
				if host == strings.ToLower(d) {
					return true, set.Tag
				}
			}
			for _, s := range hr.DefaultOptions.DomainSuffix {
				if domainMatchesSuffix(host, s) {
					return true, set.Tag
				}
			}
			for _, kw := range hr.DefaultOptions.DomainKeyword {
				if strings.Contains(host, strings.ToLower(kw)) {
					return true, set.Tag
				}
			}
		}
	}
	return false, ""
}

func domainMatchesSuffix(host, suffix string) bool {
	s := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(suffix), "."))
	if s == "" {
		return false
	}
	return host == s || strings.HasSuffix(host, "."+s)
}

func cleanDomainList(in []string) badoption.Listable[string] {
	out := make(badoption.Listable[string], 0, len(in))
	for _, d := range in {
		trimmed := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(d), "."))
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func sanitizeTag(tag string) string {
	r := strings.NewReplacer("/", "_", "\\", "_", ":", "_", " ", "_", "..", "_")
	return r.Replace(strings.TrimSpace(tag))
}

func mergeParsedRuleSets(dst, extra *parser.ParsedRuleSet) {
	if dst == nil || extra == nil {
		return
	}
	existing := make(map[string]struct{}, len(dst.DomainSuffixes))
	for _, s := range dst.DomainSuffixes {
		existing[s] = struct{}{}
	}
	added := 0
	for _, s := range extra.DomainSuffixes {
		if _, ok := existing[s]; !ok {
			dst.DomainSuffixes = append(dst.DomainSuffixes, s)
			existing[s] = struct{}{}
			added++
		}
	}
	dst.TotalCount += added
}
