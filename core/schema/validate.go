package schema

import (
	"fmt"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
)

// ValidationError carries an exact JSON field path for bidirectional UI/code editor highlighting.
type ValidationError struct {
	Path     string `json:"path"`
	Code     string `json:"code"`
	Message  string `json:"message"`
	Severity string `json:"severity"` // error | warning
}

// ValidationResult summarizes all errors and warnings for a VPangNConfig.
type ValidationResult struct {
	Valid    bool              `json:"valid"`
	Errors   []ValidationError `json:"errors"`
	Warnings []ValidationError `json:"warnings"`
}

func (r *ValidationResult) addError(path, code, msg string) {
	r.Valid = false
	r.Errors = append(r.Errors, ValidationError{
		Path:     path,
		Code:     code,
		Message:  msg,
		Severity: "error",
	})
}

func (r *ValidationResult) addWarning(path, code, msg string) {
	r.Warnings = append(r.Warnings, ValidationError{
		Path:     path,
		Code:     code,
		Message:  msg,
		Severity: "warning",
	})
}

// Validate performs deep structural and semantic validation on VPangNConfig.
func Validate(cfg *VPangNConfig) ValidationResult {
	res := ValidationResult{
		Valid:    true,
		Errors:   []ValidationError{},
		Warnings: []ValidationError{},
	}
	if cfg == nil {
		res.addError("", "CONFIG_NIL", "configuration must not be nil")
		return res
	}

	if strings.TrimSpace(cfg.SchemaVersion) == "" {
		res.addError("schema_version", "REQUIRED", "schema_version is required")
	}

	validateMeta(&cfg.Meta, &res)
	validateEngine(&cfg.Engine, &res)
	validateWarp(&cfg.Warp, &res)

	knownTargets := map[string]bool{
		TagDirect:      true,
		TagReject:      true,
		TagWarpBuiltin: true,
		TagWarpChain:   true,
	}

	nodeTags := validateNodes(cfg.Nodes, &cfg.Engine, &res)
	for tag := range nodeTags {
		knownTargets[tag] = true
	}

	validateSubscriptions(cfg.Subscriptions, &res)
	for _, sub := range cfg.Subscriptions {
		tag := sub.AutoGroupTag
		if tag == "" && sub.ID != "" {
			tag = SubAutoGroupTag(sub.ID)
		}
		if tag != "" {
			knownTargets[tag] = true
		}
	}

	groupTags := validateGroups(cfg.Groups, knownTargets, &res)
	for tag := range groupTags {
		knownTargets[tag] = true
	}

	validateShields(&cfg.Shields, &res)
	validateRouting(&cfg.Routing, knownTargets, &cfg.Shields, &res)
	validateDNS(&cfg.DNS, knownTargets, &res)
	validateLabs(&cfg.Labs, &res)

	return res
}

func validateMeta(m *MetaConfig, res *ValidationResult) {
	if strings.TrimSpace(m.Name) == "" {
		res.addError("meta.name", "REQUIRED", "profile name must not be empty")
	}
	switch m.ActiveMode {
	case ModeWarp, ModeCustom, ModeChainWarp, ModeRule:
	default:
		res.addError("meta.active_mode", "INVALID_ENUM", fmt.Sprintf("unsupported active_mode %q", m.ActiveMode))
	}
	switch m.RoutingMode {
	case "", RoutingModeRule, RoutingModeGlobal, RoutingModeDirect:
	default:
		res.addError("meta.routing_mode", "INVALID_ENUM", fmt.Sprintf("unsupported routing_mode %q", m.RoutingMode))
	}
}

func validateEngine(e *EngineConfig, res *ValidationResult) {
	switch e.PrimaryCore {
	case CoreSingBox, CoreXray:
	default:
		res.addError("engine.primary_core", "INVALID_ENUM", fmt.Sprintf("unsupported primary_core %q", e.PrimaryCore))
	}
	switch e.LogLevel {
	case "trace", "debug", "info", "warn", "error", "fatal", "panic", "":
	default:
		res.addError("engine.log_level", "INVALID_ENUM", fmt.Sprintf("unsupported log_level %q", e.LogLevel))
	}
	if e.MixedInbound.Enabled {
		if e.MixedInbound.Port < 1 || e.MixedInbound.Port > 65535 {
			res.addError("engine.mixed_inbound.port", "OUT_OF_RANGE", "port must be between 1 and 65535")
		}
	}
	if e.TUN.Enabled {
		if e.TUN.MTU < 576 || e.TUN.MTU > 65535 {
			res.addError("engine.tun.mtu", "OUT_OF_RANGE", "TUN MTU must be between 576 and 65535")
		}
		if _, err := netip.ParsePrefix(e.TUN.Inet4Address); err != nil {
			res.addError("engine.tun.inet4_address", "INVALID_CIDR", "invalid IPv4 CIDR for TUN")
		}
		if e.TUN.Inet6Address != "" {
			if _, err := netip.ParsePrefix(e.TUN.Inet6Address); err != nil {
				res.addError("engine.tun.inet6_address", "INVALID_CIDR", "invalid IPv6 CIDR for TUN")
			}
		}
		switch e.TUN.Stack {
		case "system", "gvisor", "mixed":
		default:
			res.addError("engine.tun.stack", "INVALID_ENUM", fmt.Sprintf("unsupported TUN stack %q", e.TUN.Stack))
		}
	}
	if e.XrayBridge.Enabled {
		if e.XrayBridge.LocalSocksPort < 1 || e.XrayBridge.LocalSocksPort > 65535 {
			res.addError("engine.xray_bridge.local_socks_port", "OUT_OF_RANGE", "local_socks_port must be 1..65535")
		}
	}
}

func validateWarp(w *WarpConfig, res *ValidationResult) {
	if !w.Enabled {
		return
	}
	if w.MTU != 0 && (w.MTU < 1200 || w.MTU > 1500) {
		res.addError("warp.mtu", "OUT_OF_RANGE", "WARP MTU should be between 1200 and 1500")
	}
	if w.Endpoint.Port < 1 || w.Endpoint.Port > 65535 {
		res.addError("warp.endpoint.port", "OUT_OF_RANGE", "WARP endpoint port must be between 1 and 65535")
	}
	for i, cidr := range w.Endpoint.PreferredCIDRs {
		if _, err := netip.ParsePrefix(cidr); err != nil {
			res.addError(fmt.Sprintf("warp.endpoint.preferred_cidrs[%d]", i), "INVALID_CIDR", fmt.Sprintf("invalid CIDR %q", cidr))
		}
	}
}

func validateNodes(nodes []NodeConfig, eng *EngineConfig, res *ValidationResult) map[string]bool {
	seenIDs := make(map[string]bool, len(nodes))
	seenTags := make(map[string]bool, len(nodes))

	for i, n := range nodes {
		p := fmt.Sprintf("nodes[%d]", i)
		if strings.TrimSpace(n.ID) == "" {
			res.addError(p+".id", "REQUIRED", "node id is required")
		} else if seenIDs[n.ID] {
			res.addError(p+".id", "DUPLICATE", fmt.Sprintf("duplicate node id %q", n.ID))
		} else {
			seenIDs[n.ID] = true
		}

		if strings.TrimSpace(n.Tag) == "" {
			res.addError(p+".tag", "REQUIRED", "node tag is required")
		} else if seenTags[n.Tag] {
			res.addError(p+".tag", "DUPLICATE", fmt.Sprintf("duplicate node tag %q", n.Tag))
		} else {
			seenTags[n.Tag] = true
		}

		if strings.TrimSpace(n.Server) == "" {
			res.addError(p+".server", "REQUIRED", "server address is required")
		}
		if n.Port < 1 || n.Port > 65535 {
			res.addError(p+".port", "OUT_OF_RANGE", "port must be between 1 and 65535")
		}

		switch n.Type {
		case NodeVLESS:
			if strings.TrimSpace(n.Auth.UUID) == "" {
				res.addError(p+".auth.uuid", "REQUIRED", "VLESS requires auth.uuid")
			}
		case NodeVMess:
			if strings.TrimSpace(n.Auth.UUID) == "" {
				res.addError(p+".auth.uuid", "REQUIRED", "VMess requires auth.uuid")
			}
		case NodeTrojan:
			if strings.TrimSpace(n.Auth.Password) == "" {
				res.addError(p+".auth.password", "REQUIRED", "Trojan requires auth.password")
			}
		case NodeShadowsocks:
			if strings.TrimSpace(n.Auth.Method) == "" {
				res.addError(p+".auth.method", "REQUIRED", "Shadowsocks requires auth.method")
			}
			if strings.TrimSpace(n.Auth.Password) == "" {
				res.addError(p+".auth.password", "REQUIRED", "Shadowsocks requires auth.password")
			}
		case NodeHysteria2:
			if strings.TrimSpace(n.Auth.Password) == "" {
				res.addError(p+".auth.password", "REQUIRED", "Hysteria2 requires auth.password")
			}
		case NodeTUIC:
			if strings.TrimSpace(n.Auth.UUID) == "" {
				res.addError(p+".auth.uuid", "REQUIRED", "TUIC requires auth.uuid")
			}
			if strings.TrimSpace(n.Auth.Password) == "" {
				res.addError(p+".auth.password", "REQUIRED", "TUIC requires auth.password")
			}
		case NodeWireGuard:
			if strings.TrimSpace(n.Auth.WGPrivateKey) == "" {
				res.addError(p+".auth.wg_private_key", "REQUIRED", "WireGuard requires auth.wg_private_key")
			}
			if strings.TrimSpace(n.Auth.WGPublicKey) == "" {
				res.addError(p+".auth.wg_public_key", "REQUIRED", "WireGuard requires auth.wg_public_key")
			}
			if len(n.Auth.WGLocalAddresses) == 0 {
				res.addError(p+".auth.wg_local_addresses", "REQUIRED", "WireGuard requires at least one local address CIDR")
			}
			for j, addr := range n.Auth.WGLocalAddresses {
				if _, err := netip.ParsePrefix(addr); err != nil {
					res.addError(fmt.Sprintf("%s.auth.wg_local_addresses[%d]", p, j), "INVALID_CIDR", fmt.Sprintf("invalid WireGuard address %q", addr))
				}
			}
		case NodeSOCKS, NodeHTTP:
			// Username/password optional for SOCKS5 and HTTP outbounds
		default:
			res.addError(p+".type", "INVALID_ENUM", fmt.Sprintf("unsupported node type %q", n.Type))
		}

		// Transport validation
		switch n.Transport.Type {
		case "", TransportTCP, TransportWS, TransportGRPC, TransportHTTPUpgrade, TransportH2:
		case TransportXHTTP:
			if eng != nil && !eng.XrayBridge.Enabled {
				res.addWarning(p+".transport.type", "XRAY_REQUIRED", "xhttp transport requires Xray-core adapter (engine.xray_bridge.enabled=true)")
			}
		default:
			res.addError(p+".transport.type", "INVALID_ENUM", fmt.Sprintf("unsupported transport type %q", n.Transport.Type))
		}

		// TLS & REALITY validation
		if n.TLS.Reality.Enabled {
			if !n.TLS.Enabled {
				res.addError(p+".tls.enabled", "REALITY_REQUIRES_TLS", "tls.enabled must be true when REALITY is enabled")
			}
			if strings.TrimSpace(n.TLS.Reality.PublicKey) == "" {
				res.addError(p+".tls.reality.public_key", "REQUIRED", "REALITY requires public_key")
			}
			if strings.TrimSpace(n.TLS.ServerName) == "" {
				res.addError(p+".tls.server_name", "REQUIRED", "REALITY requires tls.server_name (SNI)")
			}
		}
	}

	return seenTags
}

func validateSubscriptions(subs []SubscriptionConfig, res *ValidationResult) {
	seenIDs := make(map[string]bool, len(subs))
	for i, s := range subs {
		p := fmt.Sprintf("subscriptions[%d]", i)
		if strings.TrimSpace(s.ID) == "" {
			res.addError(p+".id", "REQUIRED", "subscription id is required")
		} else if seenIDs[s.ID] {
			res.addError(p+".id", "DUPLICATE", fmt.Sprintf("duplicate subscription id %q", s.ID))
		} else {
			seenIDs[s.ID] = true
		}
		parsed, err := url.Parse(s.URL)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			res.addError(p+".url", "INVALID_URL", "subscription url must be a valid http/https URL")
		}
	}
}

func validateGroups(groups []PolicyGroupConfig, knownTargets map[string]bool, res *ValidationResult) map[string]bool {
	groupTags := make(map[string]bool, len(groups))
	for i, g := range groups {
		p := fmt.Sprintf("groups[%d]", i)
		if strings.TrimSpace(g.Tag) == "" {
			res.addError(p+".tag", "REQUIRED", "group tag is required")
			continue
		}
		if groupTags[g.Tag] {
			res.addError(p+".tag", "DUPLICATE", fmt.Sprintf("duplicate group tag %q", g.Tag))
		}
		groupTags[g.Tag] = true
	}

	for i, g := range groups {
		p := fmt.Sprintf("groups[%d]", i)
		switch g.Type {
		case GroupSelector, GroupURLTest, GroupFallback:
		default:
			res.addError(p+".type", "INVALID_ENUM", fmt.Sprintf("unsupported group type %q", g.Type))
		}
		if len(g.Members) == 0 {
			res.addError(p+".members", "REQUIRED", "policy group must have at least one member")
		}
		for j, m := range g.Members {
			if !knownTargets[m] && !groupTags[m] {
				res.addWarning(fmt.Sprintf("%s.members[%d]", p, j), "UNKNOWN_MEMBER", fmt.Sprintf("member %q not found in current nodes or groups", m))
			}
		}
	}
	return groupTags
}

func validateShields(s *ShieldsConfig, res *ValidationResult) {
	switch s.Level {
	case ShieldsOff, ShieldsStandard, ShieldsAggressive:
	default:
		res.addError("shields.level", "INVALID_ENUM", fmt.Sprintf("unsupported shields level %q", s.Level))
	}
	switch s.DNSRejectMode {
	case "", DNSRejectNXDomain, DNSRejectRefused, DNSRejectZeroIP:
	default:
		res.addError("shields.dns_reject_mode", "INVALID_ENUM", fmt.Sprintf("unsupported dns_reject_mode %q", s.DNSRejectMode))
	}
	seenTags := make(map[string]bool, len(s.Lists))
	for i, l := range s.Lists {
		p := fmt.Sprintf("shields.lists[%d]", i)
		if strings.TrimSpace(l.Tag) == "" {
			res.addError(p+".tag", "REQUIRED", "shield list tag is required")
		} else if seenTags[l.Tag] {
			res.addError(p+".tag", "DUPLICATE", fmt.Sprintf("duplicate shield list tag %q", l.Tag))
		} else {
			seenTags[l.Tag] = true
		}
	}
}

func validateRouting(rt *RoutingConfig, knownTargets map[string]bool, sh *ShieldsConfig, res *ValidationResult) {
	if strings.TrimSpace(rt.FinalOutbound) == "" {
		res.addError("routing.final_outbound", "REQUIRED", "routing.final_outbound is required")
	} else if !knownTargets[rt.FinalOutbound] {
		res.addWarning("routing.final_outbound", "UNKNOWN_TARGET", fmt.Sprintf("final_outbound %q does not match any known node or group", rt.FinalOutbound))
	}

	knownRuleSets := make(map[string]bool)
	for i, rs := range rt.RuleSets {
		p := fmt.Sprintf("routing.rule_sets[%d]", i)
		if strings.TrimSpace(rs.Tag) == "" {
			res.addError(p+".tag", "REQUIRED", "rule_set tag is required")
		} else if knownRuleSets[rs.Tag] {
			res.addError(p+".tag", "DUPLICATE", fmt.Sprintf("duplicate rule_set tag %q", rs.Tag))
		} else {
			knownRuleSets[rs.Tag] = true
		}
	}
	if sh != nil {
		for _, sl := range sh.Lists {
			knownRuleSets[sl.Tag] = true
		}
	}

	for i, r := range rt.Rules {
		p := fmt.Sprintf("routing.rules[%d]", i)
		switch r.Action {
		case ActionRoute:
			if strings.TrimSpace(r.Target) == "" {
				res.addError(p+".target", "REQUIRED", "route action requires target outbound/group")
			} else if !knownTargets[r.Target] {
				res.addWarning(p+".target", "UNKNOWN_TARGET", fmt.Sprintf("route target %q not found", r.Target))
			}
		case ActionWarp, ActionDirect, ActionReject, ActionHijackDNS:
		default:
			res.addError(p+".action", "INVALID_ENUM", fmt.Sprintf("unsupported route action %q", r.Action))
		}

		for j, cidr := range r.Match.IPCIDRs {
			if _, err := netip.ParsePrefix(cidr); err != nil {
				res.addError(fmt.Sprintf("%s.match.ip_cidrs[%d]", p, j), "INVALID_CIDR", fmt.Sprintf("invalid IP CIDR %q", cidr))
			}
		}
		for j, re := range r.Match.DomainRegex {
			if _, err := regexp.Compile(re); err != nil {
				res.addError(fmt.Sprintf("%s.match.domain_regex[%d]", p, j), "INVALID_REGEX", fmt.Sprintf("invalid regex %q: %v", re, err))
			}
		}
		for j, rsTag := range r.Match.RuleSets {
			if !knownRuleSets[rsTag] {
				res.addWarning(fmt.Sprintf("%s.match.rule_sets[%d]", p, j), "UNKNOWN_RULESET", fmt.Sprintf("rule_set %q is not defined", rsTag))
			}
		}
	}
}

func validateDNS(d *DNSConfig, knownTargets map[string]bool, res *ValidationResult) {
	serverTags := make(map[string]bool, len(d.Servers))
	for i, s := range d.Servers {
		p := fmt.Sprintf("dns.servers[%d]", i)
		if strings.TrimSpace(s.Tag) == "" {
			res.addError(p+".tag", "REQUIRED", "DNS server tag is required")
		} else {
			serverTags[s.Tag] = true
		}
		switch s.Type {
		case "https", "tls", "udp", "quic", "local", "fakeip":
		default:
			res.addError(p+".type", "INVALID_ENUM", fmt.Sprintf("unsupported DNS server type %q", s.Type))
		}
		if s.Type != "local" && s.Type != "fakeip" && strings.TrimSpace(s.Server) == "" {
			res.addError(p+".server", "REQUIRED", "DNS server address is required")
		}
		if s.Detour != "" && !knownTargets[s.Detour] {
			res.addWarning(p+".detour", "UNKNOWN_TARGET", fmt.Sprintf("DNS detour %q not found", s.Detour))
		}
	}
	if d.FinalServer != "" && len(d.Servers) > 0 && !serverTags[d.FinalServer] {
		res.addError("dns.final_server", "UNKNOWN_DNS_SERVER", fmt.Sprintf("final_server %q not found in dns.servers", d.FinalServer))
	}
	if d.FakeIP.Enabled {
		if _, err := netip.ParsePrefix(d.FakeIP.Inet4Range); err != nil {
			res.addError("dns.fakeip.inet4_range", "INVALID_CIDR", "invalid FakeIP IPv4 range")
		}
		if d.FakeIP.Inet6Range != "" {
			if _, err := netip.ParsePrefix(d.FakeIP.Inet6Range); err != nil {
				res.addError("dns.fakeip.inet6_range", "INVALID_CIDR", "invalid FakeIP IPv6 range")
			}
		}
	}
}

func validateLabs(l *LabsConfig, res *ValidationResult) {
	if !l.HTTPSRewrite.Enabled {
		return
	}
	for i, rule := range l.HTTPSRewrite.Rules {
		p := fmt.Sprintf("labs.https_rewrite.rules[%d]", i)
		if _, err := regexp.Compile(rule.MatchRegex); err != nil {
			res.addError(p+".match_regex", "INVALID_REGEX", fmt.Sprintf("invalid rewrite regex: %v", err))
		}
		switch rule.Action {
		case "reject", "302", "307", "header_replace", "body_replace":
		default:
			res.addError(p+".action", "INVALID_ENUM", fmt.Sprintf("unsupported rewrite action %q", rule.Action))
		}
	}
}
