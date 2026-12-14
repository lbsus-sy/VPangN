package engine

import (
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	C "github.com/sagernet/sing-box/constant"
	"github.com/vpangn/vpangn/core/parser"
	"github.com/vpangn/vpangn/core/schema"
	"github.com/vpangn/vpangn/core/shields"
)

// EvaluateRuleMatch evaluates a URL / domain / IP query deterministically against VPangNConfig's
// Shields + ordered Routing rules + Policy Group selection chain.
// Powers the drag-and-drop routing canvas instant rule hit tester.
func EvaluateRuleMatch(cfg *schema.VPangNConfig, shieldSets []shields.CompiledShieldSet, liveSelections map[string]string, query RuleMatchQuery) RuleMatchResult {
	if cfg == nil {
		return RuleMatchResult{Explanation: "empty configuration"}
	}

	host, ipAddr, port, network, protocol := normalizeQuery(query)

	// 1. Check VPangN Shields layer first (when enabled)
	if host != "" && cfg.Shields.Level != schema.ShieldsOff {
		if blocked, listTag := shields.MatchDomain(host, &cfg.Shields, shieldSets); blocked {
			extra := ""
			if cfg.Shields.BlockQUICForAds && (protocol == "quic" || (network == "udp" && port == 443)) {
				extra = " (QUIC/UDP-443 anti-bypass)"
			}
			return RuleMatchResult{
				Matched:          true,
				Layer:            "shields",
				RuleID:           listTag,
				RuleName:         "VPangN Shields (" + cfg.Shields.Level + ")",
				RuleSetTag:       listTag,
				Action:           schema.ActionReject,
				TargetOutbound:   shields.BlockOutboundTag,
				ResolvedOutbound: shields.BlockOutboundTag,
				Explanation:      fmt.Sprintf("Blocked by Shields rule-set %q%s", listTag, extra),
			}
		}
	}

	// Build local rule-set lookup map for user .srs rule sets
	userRuleSets := make(map[string]schema.RuleSetConfig, len(cfg.Routing.RuleSets))
	for _, rs := range cfg.Routing.RuleSets {
		userRuleSets[rs.Tag] = rs
	}

	// 2. Evaluate ordered Routing rules
	rules := make([]schema.RouteRuleConfig, len(cfg.Routing.Rules))
	copy(rules, cfg.Routing.Rules)
	sort.SliceStable(rules, func(i, j int) bool {
		return rules[i].Order < rules[j].Order
	})

	for _, r := range rules {
		if !r.Enabled {
			continue
		}
		matched, matchedRS, reason := matchRouteRule(&r, host, ipAddr, port, network, protocol, userRuleSets)
		if !matched {
			continue
		}
		target := targetForRuleAction(r.Action, r.Target)
		resolved := resolveOutboundSelection(cfg, liveSelections, target)
		return RuleMatchResult{
			Matched:          true,
			Layer:            "routing",
			RuleID:           r.ID,
			RuleName:         r.Name,
			RuleSetTag:       matchedRS,
			Action:           r.Action,
			TargetOutbound:   target,
			ResolvedOutbound: resolved,
			Explanation:      reason,
		}
	}

	// 3. Fallback to FinalOutbound
	finalTarget := cfg.Routing.FinalOutbound
	resolved := resolveOutboundSelection(cfg, liveSelections, finalTarget)
	return RuleMatchResult{
		Matched:          true,
		Layer:            "final",
		RuleName:         "預設兜底出口 (Final)",
		Action:           schema.ActionRoute,
		TargetOutbound:   finalTarget,
		ResolvedOutbound: resolved,
		Explanation:      fmt.Sprintf("No explicit rule matched; routed to final outbound %q", finalTarget),
	}
}

func normalizeQuery(q RuleMatchQuery) (host string, ip netip.Addr, port uint16, network string, protocol string) {
	host = strings.ToLower(strings.TrimSpace(q.Domain))
	port = q.Port
	network = strings.ToLower(strings.TrimSpace(q.Network))
	protocol = strings.ToLower(strings.TrimSpace(q.Protocol))

	if q.IP != "" {
		if parsed, err := netip.ParseAddr(strings.TrimSpace(q.IP)); err == nil {
			ip = parsed
		}
	}

	if q.Input != "" {
		in := strings.TrimSpace(q.Input)
		if strings.Contains(in, "://") {
			if u, err := url.Parse(in); err == nil {
				if protocol == "" {
					switch strings.ToLower(u.Scheme) {
					case "https":
						protocol = "tls"
						if port == 0 {
							port = 443
						}
					case "http":
						protocol = "http"
						if port == 0 {
							port = 80
						}
					case "quic", "h3":
						protocol = "quic"
						network = "udp"
						if port == 0 {
							port = 443
						}
					}
				}
				if h := u.Hostname(); h != "" {
					if parsed, err := netip.ParseAddr(h); err == nil {
						ip = parsed
					} else {
						host = strings.ToLower(h)
					}
				}
				if pStr := u.Port(); pStr != "" && port == 0 {
					if p, err := strconv.Atoi(pStr); err == nil && p > 0 && p <= 65535 {
						port = uint16(p)
					}
				}
			}
		} else {
			if h, pStr, err := net.SplitHostPort(in); err == nil {
				in = h
				if p, err := strconv.Atoi(pStr); err == nil && port == 0 && p > 0 && p <= 65535 {
					port = uint16(p)
				}
			}
			if parsed, err := netip.ParseAddr(in); err == nil {
				ip = parsed
			} else if host == "" {
				host = strings.ToLower(strings.TrimSuffix(in, "."))
			}
		}
	}

	if network == "" {
		network = "tcp"
	}
	return host, ip, port, network, protocol
}

func matchRouteRule(
	r *schema.RouteRuleConfig,
	host string,
	ip netip.Addr,
	port uint16,
	network string,
	protocol string,
	userRuleSets map[string]schema.RuleSetConfig,
) (matched bool, matchedRS string, reason string) {
	m := r.Match

	// Network constraint
	if m.Network != "" && !strings.EqualFold(m.Network, network) {
		return false, "", ""
	}
	// Port constraint
	if len(m.Ports) > 0 {
		ok := false
		for _, p := range m.Ports {
			if p == port {
				ok = true
				break
			}
		}
		if !ok {
			return false, "", ""
		}
	}
	// Protocol constraint
	if len(m.Protocol) > 0 {
		ok := false
		for _, p := range m.Protocol {
			if strings.EqualFold(p, protocol) {
				ok = true
				break
			}
		}
		if !ok {
			return false, "", ""
		}
	}

	// Destination matchers (OR within rule conditions, matching sing-box DefaultRule semantics for domain/IP families)
	hasDestMatcher := len(m.Domains) > 0 || len(m.DomainSuffixes) > 0 || len(m.DomainKeywords) > 0 ||
		len(m.DomainRegex) > 0 || len(m.IPCIDRs) > 0 || m.IPPrivate || len(m.RuleSets) > 0
	if !hasDestMatcher {
		// Matched purely by network/port/protocol
		if m.Network != "" || len(m.Ports) > 0 || len(m.Protocol) > 0 {
			return true, "", "matched network/port/protocol condition"
		}
		return false, "", ""
	}

	if m.IPPrivate && ip.IsValid() && (ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast()) {
		return true, "", fmt.Sprintf("matched private/local IP %s", ip.String())
	}

	if host != "" {
		for _, d := range m.Domains {
			if host == strings.ToLower(strings.TrimSpace(d)) {
				return true, "", fmt.Sprintf("matched exact domain %q", d)
			}
		}
		for _, s := range m.DomainSuffixes {
			clean := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(s), "."))
			if host == clean || strings.HasSuffix(host, "."+clean) {
				return true, "", fmt.Sprintf("matched domain suffix %q", s)
			}
		}
		for _, kw := range m.DomainKeywords {
			if strings.Contains(host, strings.ToLower(strings.TrimSpace(kw))) {
				return true, "", fmt.Sprintf("matched domain keyword %q", kw)
			}
		}
		for _, reStr := range m.DomainRegex {
			if re, err := regexp.Compile(reStr); err == nil && re.MatchString(host) {
				return true, "", fmt.Sprintf("matched domain regex %q", reStr)
			}
		}
	}

	if ip.IsValid() {
		for _, cidr := range m.IPCIDRs {
			if p, err := netip.ParsePrefix(cidr); err == nil && p.Contains(ip) {
				return true, "", fmt.Sprintf("matched IP CIDR %q", cidr)
			}
		}
	}

	for _, rsTag := range m.RuleSets {
		rs, ok := userRuleSets[rsTag]
		if !ok || rs.LocalSRSPath == "" {
			continue
		}
		if matchLocalSRS(rs.LocalSRSPath, host, ip) {
			return true, rsTag, fmt.Sprintf("matched rule-set %q", rsTag)
		}
	}

	return false, "", ""
}

func matchLocalSRS(path, host string, ip netip.Addr) bool {
	compat, err := parser.ReadSRSFile(path)
	if err != nil {
		return false
	}
	for _, hr := range compat.Options.Rules {
		if hr.Type != C.RuleTypeDefault && hr.Type != "" {
			continue
		}
		o := hr.DefaultOptions
		if host != "" {
			for _, d := range o.Domain {
				if host == strings.ToLower(d) {
					return true
				}
			}
			for _, s := range o.DomainSuffix {
				clean := strings.ToLower(strings.TrimPrefix(s, "."))
				if host == clean || strings.HasSuffix(host, "."+clean) {
					return true
				}
			}
			for _, kw := range o.DomainKeyword {
				if strings.Contains(host, strings.ToLower(kw)) {
					return true
				}
			}
			for _, reStr := range o.DomainRegex {
				if re, err := regexp.Compile(reStr); err == nil && re.MatchString(host) {
					return true
				}
			}
		}
		if ip.IsValid() {
			for _, cidr := range o.IPCIDR {
				if p, err := netip.ParsePrefix(cidr); err == nil && p.Contains(ip) {
					return true
				}
			}
		}
	}
	return false
}

func targetForRuleAction(action, target string) string {
	switch action {
	case schema.ActionDirect:
		return schema.TagDirect
	case schema.ActionWarp:
		return schema.TagWarpBuiltin
	case schema.ActionReject:
		return schema.TagReject
	default:
		return target
	}
}

func resolveOutboundSelection(cfg *schema.VPangNConfig, liveSelections map[string]string, tag string) string {
	visited := make(map[string]bool)
	cur := tag
	for cur != "" && !visited[cur] {
		visited[cur] = true
		if live, ok := liveSelections[cur]; ok && live != "" {
			cur = live
			continue
		}
		g := cfg.FindGroupByTag(cur)
		if g == nil {
			break
		}
		if g.Selected != "" {
			cur = g.Selected
			continue
		}
		if len(g.Members) > 0 {
			cur = g.Members[0]
			continue
		}
		break
	}
	return cur
}
