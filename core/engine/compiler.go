package engine

import (
	"fmt"
	"net"
	"net/netip"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json/badoption"
	"github.com/vpangn/vpangn/core/parser"
	"github.com/vpangn/vpangn/core/schema"
	"github.com/vpangn/vpangn/core/shields"
	"github.com/vpangn/vpangn/core/warp"
)

// CompileOptions supplies runtime data needed when compiling VPangNConfig to sing-box option.Options.
type CompileOptions struct {
	WarpAccount    *warp.Account
	ShieldSets     []shields.CompiledShieldSet
	XrayBridgeAddr string
	CacheFilePath  string
}

// CompileSingBoxOptions translates a unified VPangNConfig into sing-box v1.14+ option.Options:
//   - WireGuard / WARP compiled to root-level `endpoints` (with optional `detour` chain landing)
//   - Modern typed `dns.servers` + DNS-level Shields reject rules
//   - Modern Route Actions (`sniff`, `hijack-dns`, `route`, `reject`) + QUIC/UDP-443 Shields blocking
//   - Selector & URLTest policy groups with automatic WARP failover
func CompileSingBoxOptions(cfg *schema.VPangNConfig, opts CompileOptions) (option.Options, error) {
	if cfg == nil {
		return option.Options{}, fmt.Errorf("config must not be nil")
	}

	sb := option.Options{
		Log: &option.LogOptions{
			Level:     defaultString(cfg.Engine.LogLevel, "info"),
			Timestamp: true,
		},
	}

	availableTags := make(map[string]bool)

	// 1. Base built-in outbounds: direct, shields-block, reject
	sb.Outbounds = append(sb.Outbounds,
		option.Outbound{
			Type:    C.TypeDirect,
			Tag:     schema.TagDirect,
			Options: &option.DirectOutboundOptions{},
		},
		option.Outbound{
			Type:    C.TypeBlock,
			Tag:     shields.BlockOutboundTag,
			Options: &option.StubOptions{},
		},
		option.Outbound{
			Type:    C.TypeBlock,
			Tag:     schema.TagReject,
			Options: &option.StubOptions{},
		},
	)
	availableTags[schema.TagDirect] = true
	availableTags[shields.BlockOutboundTag] = true
	availableTags[schema.TagReject] = true

	// Optional Xray-core bridge outbound (for XHTTP or explicit Xray nodes)
	if opts.XrayBridgeAddr != "" {
		if host, portStr, err := net.SplitHostPort(opts.XrayBridgeAddr); err == nil {
			if port, convErr := strconv.Atoi(portStr); convErr == nil {
				sb.Outbounds = append(sb.Outbounds, option.Outbound{
					Type: C.TypeSOCKS,
					Tag:  "xray-bridge",
					Options: &option.SOCKSOutboundOptions{
						ServerOptions: option.ServerOptions{
							Server:     host,
							ServerPort: uint16(port),
						},
						Version: "5",
					},
				})
				availableTags["xray-bridge"] = true
			}
		}
	}

	// 2. Compile user proxy nodes (WireGuard -> endpoints; others -> outbounds)
	var userNodeTags []string
	subNodeTags := make(map[string][]string)
	for _, n := range cfg.Nodes {
		if !n.Enabled {
			continue
		}
		if n.Type == schema.NodeWireGuard {
			ep, err := compileWireGuardNodeEndpoint(&n)
			if err != nil {
				return option.Options{}, fmt.Errorf("compile wireguard node %q: %w", n.Tag, err)
			}
			sb.Endpoints = append(sb.Endpoints, ep)
			availableTags[n.Tag] = true
			userNodeTags = append(userNodeTags, n.Tag)
			if n.SubscriptionID != "" {
				subNodeTags[n.SubscriptionID] = append(subNodeTags[n.SubscriptionID], n.Tag)
			}
			continue
		}
		// Route XHTTP / explicit Xray nodes through Xray bridge if running
		if (n.Transport.Type == schema.TransportXHTTP || n.EngineHint == schema.CoreXray) && availableTags["xray-bridge"] {
			// Skip direct sing-box outbound; group resolution can use xray-bridge
			continue
		}
		out, err := compileNodeOutbound(&n)
		if err != nil {
			return option.Options{}, fmt.Errorf("compile node %q: %w", n.Tag, err)
		}
		sb.Outbounds = append(sb.Outbounds, out)
		availableTags[n.Tag] = true
		userNodeTags = append(userNodeTags, n.Tag)
		if n.SubscriptionID != "" {
			subNodeTags[n.SubscriptionID] = append(subNodeTags[n.SubscriptionID], n.Tag)
		}
	}

	// 2b. Compile per-subscription auto-fastest URLTest groups (Hiddify / v2rayN style)
	var subAutoGroupTags []string
	for _, sub := range cfg.Subscriptions {
		members := subNodeTags[sub.ID]
		if len(members) == 0 {
			continue
		}
		subGroupTag := sub.AutoGroupTag
		if strings.TrimSpace(subGroupTag) == "" {
			subGroupTag = schema.SubAutoGroupTag(sub.ID)
		}
		if availableTags[subGroupTag] {
			continue
		}
		urlTestURL := defaultString(cfg.Warp.Failover.HealthCheckURL, "https://www.gstatic.com/generate_204")
		sb.Outbounds = append(sb.Outbounds, option.Outbound{
			Type: C.TypeURLTest,
			Tag:  subGroupTag,
			Options: &option.URLTestOutboundOptions{
				Outbounds:                 members,
				URL:                       urlTestURL,
				Interval:                  badoption.Duration(3 * time.Minute),
				Tolerance:                 50,
				InterruptExistConnections: false,
			},
		})
		availableTags[subGroupTag] = true
		subAutoGroupTags = append(subAutoGroupTags, subGroupTag)
	}

	// 3. Compile built-in Cloudflare WARP endpoint (and optional Chain/Detour WARP landing)
	if cfg.Warp.Enabled && opts.WarpAccount != nil {
		warpEP, err := compileWarpEndpoint(schema.TagWarpBuiltin, &cfg.Warp, opts.WarpAccount, "")
		if err != nil {
			return option.Options{}, fmt.Errorf("compile warp-builtin endpoint: %w", err)
		}
		sb.Endpoints = append(sb.Endpoints, warpEP)
		availableTags[schema.TagWarpBuiltin] = true
	}

	// 4. Compile policy groups (urltest/fallback first, then selector, then dependent selectors)
	// First pass: URLTest & Fallback groups
	var selectorGroups []schema.PolicyGroupConfig
	for _, g := range cfg.Groups {
		if g.Type == schema.GroupSelector {
			selectorGroups = append(selectorGroups, g)
			continue
		}
		members := resolveGroupMembers(g, userNodeTags, availableTags, cfg.Warp.Failover.Enabled)
		if len(members) == 0 {
			members = []string{schema.TagDirect}
		}
		interval := time.Duration(g.IntervalSec) * time.Second
		if interval <= 0 {
			interval = 3 * time.Minute
		}
		tolerance := uint16(g.ToleranceMs)
		if tolerance == 0 {
			tolerance = 80
		}
		sb.Outbounds = append(sb.Outbounds, option.Outbound{
			Type: C.TypeURLTest,
			Tag:  g.Tag,
			Options: &option.URLTestOutboundOptions{
				Outbounds:                 members,
				URL:                       defaultString(g.URLTestURL, "https://www.gstatic.com/generate_204"),
				Interval:                  badoption.Duration(interval),
				Tolerance:                 tolerance,
				InterruptExistConnections: false,
			},
		})
		availableTags[g.Tag] = true
	}

	// Optional WARP Chain/Detour landing endpoint (routes WARP UDP through upstream custom node/urltest!)
	if cfg.Warp.Enabled && opts.WarpAccount != nil && cfg.Warp.ChainDetour.Enabled {
		upstream := cfg.Warp.ChainDetour.UpstreamTag
		if !availableTags[upstream] && len(userNodeTags) > 0 {
			upstream = userNodeTags[0]
		}
		if upstream != "" && availableTags[upstream] && upstream != schema.TagWarpBuiltin {
			chainEP, err := compileWarpEndpoint(schema.TagWarpChain, &cfg.Warp, opts.WarpAccount, upstream)
			if err != nil {
				return option.Options{}, fmt.Errorf("compile warp-chain endpoint: %w", err)
			}
			sb.Endpoints = append(sb.Endpoints, chainEP)
			availableTags[schema.TagWarpChain] = true
		}
	}

	// Second pass: Selector groups (register primary proxy-select first so sub-groups can reference it)
	sort.SliceStable(selectorGroups, func(i, j int) bool {
		if selectorGroups[i].Tag == schema.TagProxySelect {
			return true
		}
		if selectorGroups[j].Tag == schema.TagProxySelect {
			return false
		}
		return false
	})

	for _, g := range selectorGroups {
		members := resolveGroupMembersWithSubs(g, subAutoGroupTags, userNodeTags, availableTags, false)
		if len(members) == 0 {
			members = []string{schema.TagDirect}
		}
		selected := g.Selected
		if !containsString(members, selected) {
			selected = members[0]
		}
		sb.Outbounds = append(sb.Outbounds, option.Outbound{
			Type: C.TypeSelector,
			Tag:  g.Tag,
			Options: &option.SelectorOutboundOptions{
				Outbounds:                 members,
				Default:                   selected,
				InterruptExistConnections: false,
			},
		})
		availableTags[g.Tag] = true
	}

	// 5. Compile Inbounds (Mixed HTTP/SOCKS5 and optional TUN)
	if cfg.Engine.MixedInbound.Enabled {
		listenAddr := defaultString(cfg.Engine.MixedInbound.Listen, "127.0.0.1")
		parsedAddr, err := netip.ParseAddr(listenAddr)
		if err != nil {
			return option.Options{}, fmt.Errorf("invalid mixed inbound listen address %q: %w", listenAddr, err)
		}
		addrOpt := badoption.Addr(parsedAddr)
		// On Windows, sing-box's SetSystemProxy writes "http://127.0.0.1:PORT" into HKCU ProxyServer,
		// which breaks HTTPS CONNECT in Chrome/Edge and fails under SYSTEM Windows Service.
		// Windows system proxy is instead applied natively via WinINet ("127.0.0.1:PORT" without http://)
		// by the user-session app. Keep sing-box's SetSystemProxy disabled on Windows.
		setSysProxy := cfg.Engine.MixedInbound.SetSystemProxy && !cfg.Engine.TUN.Enabled && runtime.GOOS != "windows"
		sb.Inbounds = append(sb.Inbounds, option.Inbound{
			Type: C.TypeMixed,
			Tag:  "mixed-in",
			Options: &option.HTTPMixedInboundOptions{
				ListenOptions: option.ListenOptions{
					Listen:     &addrOpt,
					ListenPort: uint16(cfg.Engine.MixedInbound.Port),
				},
				SetSystemProxy: setSysProxy,
			},
		})
	}

	if cfg.Engine.TUN.Enabled {
		var prefixes badoption.Listable[netip.Prefix]
		if cfg.Engine.TUN.Inet4Address != "" {
			p4, err := netip.ParsePrefix(cfg.Engine.TUN.Inet4Address)
			if err != nil {
				return option.Options{}, fmt.Errorf("invalid TUN inet4_address: %w", err)
			}
			prefixes = append(prefixes, p4)
		}
		if cfg.Engine.TUN.Inet6Address != "" {
			p6, err := netip.ParsePrefix(cfg.Engine.TUN.Inet6Address)
			if err != nil {
				return option.Options{}, fmt.Errorf("invalid TUN inet6_address: %w", err)
			}
			prefixes = append(prefixes, p6)
		}
		mtu := uint32(cfg.Engine.TUN.MTU)
		if mtu == 0 {
			mtu = 1280
		}
		// Prevent PMTU fragmentation blackholes when tunneling inside Cloudflare WARP WireGuard (MTU 1280).
		if cfg.Warp.Enabled && mtu > 1280 {
			mtu = 1280
		}
		dnsMode := ""
		if cfg.DNS.PreventLeak {
			dnsMode = "hijack"
		}
		sb.Inbounds = append(sb.Inbounds, option.Inbound{
			Type: C.TypeTun,
			Tag:  "tun-in",
			Options: &option.TunInboundOptions{
				InterfaceName: defaultString(cfg.Engine.TUN.InterfaceName, "vpangn-tun"),
				MTU:           mtu,
				Address:       prefixes,
				DNSMode:       dnsMode,
				AutoRoute:     cfg.Engine.TUN.AutoRoute,
				StrictRoute:   cfg.Engine.TUN.StrictRoute,
				Stack:         defaultString(cfg.Engine.TUN.Stack, "mixed"),
			},
		})
	}

	// 6. Compile VPangN Shields rule sets, DNS rules, and Route rules
	routingMode := strings.ToLower(strings.TrimSpace(cfg.Meta.RoutingMode))
	if routingMode == "" {
		routingMode = schema.RoutingModeRule
	}

	finalOutbound := cfg.Routing.FinalOutbound
	if routingMode == schema.RoutingModeDirect {
		finalOutbound = schema.TagDirect
	} else if !availableTags[finalOutbound] {
		if availableTags[schema.TagProxySelect] {
			finalOutbound = schema.TagProxySelect
		} else if availableTags[schema.TagWarpBuiltin] {
			finalOutbound = schema.TagWarpBuiltin
		} else {
			finalOutbound = schema.TagDirect
		}
	}

	shieldRuleSets, shieldDNSRules, shieldRouteRules := shields.BuildSingBoxRules(
		&cfg.Shields,
		opts.ShieldSets,
		shields.BlockOutboundTag,
		finalOutbound,
	)

	// 7. Compile DNS (sing-box v1.12+/v1.14+ typed servers)
	// Force IPv4-only resolution when WARP IPv6 is disabled so dual-stack websites never stall/timeout
	// trying to dial IPv6 over an IPv4-only WireGuard WARP tunnel!
	ipv4Only := cfg.Warp.Enabled && !cfg.Warp.IPv6
	dnsOpts, err := compileDNSOptions(&cfg.DNS, availableTags, shieldDNSRules, ipv4Only)
	if err != nil {
		return option.Options{}, fmt.Errorf("compile DNS options: %w", err)
	}
	sb.DNS = dnsOpts

	// 8. Compile Route (Rule Actions + Shields + User RuleSets + Ordered Rules)
	routeOpts := &option.RouteOptions{
		Final:               finalOutbound,
		AutoDetectInterface: cfg.Routing.AutoDetectInterface,
	}
	if cfg.Routing.DefaultDomainResolver != "" && dnsOpts != nil {
		for _, srv := range dnsOpts.Servers {
			if srv.Tag == cfg.Routing.DefaultDomainResolver {
				routeOpts.DefaultDomainResolver = &option.DomainResolveOptions{
					Server: srv.Tag,
				}
				break
			}
		}
	}

	// Modern sing-box v1.11+ protocol sniff rule action
	routeOpts.Rules = append(routeOpts.Rules, option.Rule{
		Type: C.RuleTypeDefault,
		DefaultOptions: option.DefaultRule{
			RuleAction: option.RuleAction{
				Action: C.RuleActionTypeSniff,
			},
		},
	})

	// DNS hijack rule action when TUN is active
	if cfg.Engine.TUN.Enabled {
		routeOpts.Rules = append(routeOpts.Rules, option.Rule{
			Type: C.RuleTypeDefault,
			DefaultOptions: option.DefaultRule{
				RawDefaultRule: option.RawDefaultRule{
					Protocol: badoption.Listable[string]{C.ProtocolDNS},
				},
				RuleAction: option.RuleAction{
					Action: C.RuleActionTypeHijackDNS,
				},
			},
		})
	}

	// Add Shields rule sets & route rules right after sniff/dns-hijack
	routeOpts.RuleSet = append(routeOpts.RuleSet, shieldRuleSets...)
	routeOpts.Rules = append(routeOpts.Rules, shieldRouteRules...)

	// Add user rule sets (.srs local or remote)
	knownRuleSets := make(map[string]bool)
	for _, rs := range shieldRuleSets {
		for _, tag := range rs.Tag {
			knownRuleSets[tag] = true
		}
	}
	for _, rs := range cfg.Routing.RuleSets {
		if rs.LocalSRSPath != "" {
			routeOpts.RuleSet = append(routeOpts.RuleSet, option.RuleSet{
				Type:   C.RuleSetTypeLocal,
				Tag:    badoption.Listable[string]{rs.Tag},
				Format: C.RuleSetFormatBinary,
				LocalOptions: option.LocalRuleSet{
					Path: rs.LocalSRSPath,
				},
			})
			knownRuleSets[rs.Tag] = true
		} else if rs.SourceType == "srs_remote" && rs.URL != "" {
			routeOpts.RuleSet = append(routeOpts.RuleSet, option.RuleSet{
				Type:   C.RuleSetTypeRemote,
				Tag:    badoption.Listable[string]{rs.Tag},
				Format: C.RuleSetFormatBinary,
				RemoteOptions: option.RemoteRuleSet{
					URL: rs.URL,
				},
			})
			knownRuleSets[rs.Tag] = true
		}
	}

	// Sort and compile ordered routing rules according to RoutingMode (rule | global | direct)
	sortedRules := make([]schema.RouteRuleConfig, len(cfg.Routing.Rules))
	copy(sortedRules, cfg.Routing.Rules)
	sort.SliceStable(sortedRules, func(i, j int) bool {
		return sortedRules[i].Order < sortedRules[j].Order
	})
	for _, r := range sortedRules {
		if !r.Enabled {
			continue
		}
		// In global mode, only keep private/LAN bypass and reject/hijack rules so all external traffic proxies.
		if routingMode == schema.RoutingModeGlobal {
			isPrivateDirect := r.Match.IPPrivate && (r.Action == schema.ActionDirect || r.Target == schema.TagLANDirect)
			if !isPrivateDirect && r.Action != schema.ActionReject && r.Action != schema.ActionHijackDNS {
				continue
			}
		}
		// In direct mode, skip proxy routing rules (keep only reject/hijack-dns/direct).
		if routingMode == schema.RoutingModeDirect {
			if r.Action != schema.ActionReject && r.Action != schema.ActionHijackDNS && r.Action != schema.ActionDirect {
				continue
			}
		}
		compiled, ok := compileRouteRule(&r, availableTags, knownRuleSets)
		if ok {
			routeOpts.Rules = append(routeOpts.Rules, compiled)
		}
	}
	sb.Route = routeOpts

	// 9. Experimental options: explicit writable cache-file path inside DataDir (prevents CWD/System32
	// bbolt lock conflicts & "initialize cache-file: timeout") + optional Clash API.
	exp := &option.ExperimentalOptions{}
	if strings.TrimSpace(opts.CacheFilePath) != "" {
		exp.CacheFile = &option.CacheFileOptions{
			Enabled: true,
			Path:    opts.CacheFilePath,
		}
	}
	if cfg.Engine.ClashAPI.ExternalController != "" {
		exp.ClashAPI = &option.ClashAPIOptions{
			ExternalController: cfg.Engine.ClashAPI.ExternalController,
			Secret:             cfg.Engine.ClashAPI.Secret,
		}
	}
	if exp.CacheFile != nil || exp.ClashAPI != nil {
		sb.Experimental = exp
	}

	return sb, nil
}

func compileWarpEndpoint(tag string, w *schema.WarpConfig, acc *warp.Account, detourTag string) (option.Endpoint, error) {
	var addrs badoption.Listable[netip.Prefix]
	if acc.IPv4 != "" {
		p, err := netip.ParsePrefix(acc.IPv4)
		if err != nil {
			return option.Endpoint{}, fmt.Errorf("invalid warp ipv4 %q: %w", acc.IPv4, err)
		}
		addrs = append(addrs, p)
	}
	if w.IPv6 && acc.IPv6 != "" {
		p, err := netip.ParsePrefix(acc.IPv6)
		if err != nil {
			return option.Endpoint{}, fmt.Errorf("invalid warp ipv6 %q: %w", acc.IPv6, err)
		}
		addrs = append(addrs, p)
	}
	if len(addrs) == 0 {
		addrs = append(addrs, netip.MustParsePrefix("172.16.0.2/32"))
	}

	host := w.Endpoint.Address
	if host == "" {
		host = acc.EndpointHost
	}
	if host == "" {
		host = warp.DefaultWARPEndpointHost
	}
	port := uint16(w.Endpoint.Port)
	if port == 0 {
		port = acc.EndpointPort
	}
	if port == 0 {
		port = warp.DefaultWARPEndpointPort
	}

	allowedIPs := badoption.Listable[netip.Prefix]{netip.MustParsePrefix("0.0.0.0/0")}
	if w.IPv6 {
		allowedIPs = append(allowedIPs, netip.MustParsePrefix("::/0"))
	}

	mtu := uint32(w.MTU)
	if mtu == 0 {
		mtu = 1280
	}

	wgOpts := &option.WireGuardEndpointOptions{
		System:     false,
		MTU:        mtu,
		Address:    addrs,
		PrivateKey: acc.PrivateKey,
		Workers:    2,
		UDPTimeout: badoption.Duration(30 * time.Second),
		Peers: []option.WireGuardPeer{
			{
				Address:                     host,
				Port:                        port,
				PublicKey:                   defaultString(acc.PeerPublicKey, warp.DefaultCloudflarePeerPublicKey),
				AllowedIPs:                  allowedIPs,
				PersistentKeepaliveInterval: 25,
				Reserved:                    acc.Reserved,
			},
		},
	}
	if detourTag != "" && detourTag != schema.TagDirect {
		wgOpts.DialerOptions.Detour = detourTag
	}

	return option.Endpoint{
		Type:    C.TypeWireGuard,
		Tag:     tag,
		Options: wgOpts,
	}, nil
}

func compileWireGuardNodeEndpoint(n *schema.NodeConfig) (option.Endpoint, error) {
	var addrs badoption.Listable[netip.Prefix]
	for _, raw := range n.Auth.WGLocalAddresses {
		p, err := netip.ParsePrefix(raw)
		if err != nil {
			return option.Endpoint{}, err
		}
		addrs = append(addrs, p)
	}
	mtu := uint32(n.Auth.WGMTU)
	if mtu == 0 {
		mtu = 1280
	}
	var reservedBytes []uint8
	for _, b := range n.Auth.WGReserved {
		if b >= 0 && b <= 255 {
			reservedBytes = append(reservedBytes, uint8(b))
		}
	}
	wgOpts := &option.WireGuardEndpointOptions{
		System:     false,
		MTU:        mtu,
		Address:    addrs,
		PrivateKey: n.Auth.WGPrivateKey,
		Peers: []option.WireGuardPeer{
			{
				Address:                     n.Server,
				Port:                        uint16(n.Port),
				PublicKey:                   n.Auth.WGPublicKey,
				PreSharedKey:                n.Auth.WGPresharedKey,
				AllowedIPs:                  badoption.Listable[netip.Prefix]{netip.MustParsePrefix("0.0.0.0/0"), netip.MustParsePrefix("::/0")},
				PersistentKeepaliveInterval: 25,
				Reserved:                    reservedBytes,
			},
		},
	}
	if n.Detour != "" && n.Detour != schema.TagDirect {
		wgOpts.DialerOptions.Detour = n.Detour
	}
	return option.Endpoint{
		Type:    C.TypeWireGuard,
		Tag:     n.Tag,
		Options: wgOpts,
	}, nil
}

func compileNodeOutbound(n *schema.NodeConfig) (option.Outbound, error) {
	detour := n.Detour
	if detour == schema.TagDirect {
		detour = ""
	}
	dialer := option.DialerOptions{Detour: detour}
	srv := option.ServerOptions{Server: n.Server, ServerPort: uint16(n.Port)}

	// Auto-heal WebSocket / HTTPUpgrade ?ed=2048 early data, Host <-> SNI parity, bracketed Host values,
	// and WS TLS ALPN (http/1.1) so both newly imported and previously saved Cloudflare/Railway/Xray nodes
	// work identically to Hiddify!
	trCopy := n.Transport
	tlsCopy := n.TLS
	parser.SyncTransportAndTLS(&trCopy, &tlsCopy)

	tlsOpts := compileOutboundTLS(&tlsCopy)
	transportOpts := compileV2RayTransport(&trCopy)
	muxOpts := compileMultiplex(&n.Multiplex)

	switch n.Type {
	case schema.NodeVLESS:
		flow := n.Auth.Flow
		if trCopy.Type != "" && trCopy.Type != schema.TransportTCP {
			flow = ""
		}
		opts := &option.VLESSOutboundOptions{
			DialerOptions:               dialer,
			ServerOptions:               srv,
			UUID:                        n.Auth.UUID,
			Flow:                        flow,
			OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{TLS: tlsOpts},
			Multiplex:                   muxOpts,
			Transport:                   transportOpts,
		}
		if n.Auth.PacketEncoding != "" {
			pe := n.Auth.PacketEncoding
			opts.PacketEncoding = &pe
		}
		return option.Outbound{Type: C.TypeVLESS, Tag: n.Tag, Options: opts}, nil

	case schema.NodeVMess:
		return option.Outbound{
			Type: C.TypeVMess,
			Tag:  n.Tag,
			Options: &option.VMessOutboundOptions{
				DialerOptions:               dialer,
				ServerOptions:               srv,
				UUID:                        n.Auth.UUID,
				Security:                    defaultString(n.Auth.Security, "auto"),
				AlterId:                     n.Auth.AlterID,
				PacketEncoding:              n.Auth.PacketEncoding,
				OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{TLS: tlsOpts},
				Multiplex:                   muxOpts,
				Transport:                   transportOpts,
			},
		}, nil

	case schema.NodeTrojan:
		return option.Outbound{
			Type: C.TypeTrojan,
			Tag:  n.Tag,
			Options: &option.TrojanOutboundOptions{
				DialerOptions:               dialer,
				ServerOptions:               srv,
				Password:                    n.Auth.Password,
				OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{TLS: tlsOpts},
				Multiplex:                   muxOpts,
				Transport:                   transportOpts,
			},
		}, nil

	case schema.NodeShadowsocks:
		return option.Outbound{
			Type: C.TypeShadowsocks,
			Tag:  n.Tag,
			Options: &option.ShadowsocksOutboundOptions{
				DialerOptions: dialer,
				ServerOptions: srv,
				Method:        n.Auth.Method,
				Password:      n.Auth.Password,
				Multiplex:     muxOpts,
			},
		}, nil

	case schema.NodeHysteria2:
		opts := &option.Hysteria2OutboundOptions{
			DialerOptions:               dialer,
			ServerOptions:               srv,
			Password:                    n.Auth.Password,
			UpMbps:                      n.Auth.UpMbps,
			DownMbps:                    n.Auth.DownMbps,
			OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{TLS: tlsOpts},
		}
		if n.Auth.ObfsType != "" {
			opts.Obfs = &option.Hysteria2Obfs{
				Type:     n.Auth.ObfsType,
				Password: n.Auth.ObfsPassword,
			}
		}
		return option.Outbound{Type: C.TypeHysteria2, Tag: n.Tag, Options: opts}, nil

	case schema.NodeTUIC:
		return option.Outbound{
			Type: C.TypeTUIC,
			Tag:  n.Tag,
			Options: &option.TUICOutboundOptions{
				DialerOptions:               dialer,
				ServerOptions:               srv,
				UUID:                        n.Auth.UUID,
				Password:                    n.Auth.Password,
				CongestionControl:           defaultString(n.Auth.CongestionControl, "bbr"),
				OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{TLS: tlsOpts},
			},
		}, nil

	case schema.NodeSOCKS:
		return option.Outbound{
			Type: C.TypeSOCKS,
			Tag:  n.Tag,
			Options: &option.SOCKSOutboundOptions{
				DialerOptions: dialer,
				ServerOptions: srv,
				Version:       "5",
				Username:      n.Auth.Username,
				Password:      n.Auth.Password,
			},
		}, nil

	case schema.NodeHTTP:
		return option.Outbound{
			Type: C.TypeHTTP,
			Tag:  n.Tag,
			Options: &option.HTTPOutboundOptions{
				DialerOptions:               dialer,
				ServerOptions:               srv,
				Username:                    n.Auth.Username,
				Password:                    n.Auth.Password,
				OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{TLS: tlsOpts},
			},
		}, nil

	default:
		return option.Outbound{}, fmt.Errorf("unsupported node type %q", n.Type)
	}
}

func compileOutboundTLS(t *schema.NodeTLSConfig) *option.OutboundTLSOptions {
	if t == nil || !t.Enabled {
		return nil
	}
	out := &option.OutboundTLSOptions{
		Enabled:    true,
		ServerName: t.ServerName,
		Insecure:   t.Insecure,
		ALPN:       badoption.Listable[string](t.ALPN),
	}
	if t.UTLSFingerprint != "" {
		out.UTLS = &option.OutboundUTLSOptions{
			Enabled:     true,
			Fingerprint: t.UTLSFingerprint,
		}
	}
	if t.Reality.Enabled {
		out.Reality = &option.OutboundRealityOptions{
			Enabled:   true,
			PublicKey: t.Reality.PublicKey,
			ShortID:   t.Reality.ShortID,
		}
		if out.UTLS == nil {
			out.UTLS = &option.OutboundUTLSOptions{
				Enabled:     true,
				Fingerprint: "chrome",
			}
		}
	}
	return out
}

func compileV2RayTransport(tr *schema.NodeTransportConfig) *option.V2RayTransportOptions {
	if tr == nil || tr.Type == "" || tr.Type == schema.TransportTCP {
		return nil
	}
	headers := make(badoption.HTTPHeader)
	for k, v := range tr.Headers {
		headers[k] = badoption.Listable[string]{v}
	}
	switch tr.Type {
	case schema.TransportWS:
		if tr.Host != "" {
			headers["Host"] = badoption.Listable[string]{tr.Host}
		}
		return &option.V2RayTransportOptions{
			Type: C.V2RayTransportTypeWebsocket,
			WebsocketOptions: option.V2RayWebsocketOptions{
				Path:                tr.Path,
				Headers:             headers,
				MaxEarlyData:        uint32(tr.MaxEarlyData),
				EarlyDataHeaderName: tr.EarlyDataHeader,
			},
		}
	case schema.TransportGRPC:
		return &option.V2RayTransportOptions{
			Type: C.V2RayTransportTypeGRPC,
			GRPCOptions: option.V2RayGRPCOptions{
				ServiceName: tr.ServiceName,
			},
		}
	case schema.TransportHTTPUpgrade:
		return &option.V2RayTransportOptions{
			Type: C.V2RayTransportTypeHTTPUpgrade,
			HTTPUpgradeOptions: option.V2RayHTTPUpgradeOptions{
				Host:    tr.Host,
				Path:    tr.Path,
				Headers: headers,
			},
		}
	case schema.TransportH2:
		var hosts badoption.Listable[string]
		if tr.Host != "" {
			hosts = badoption.Listable[string]{tr.Host}
		}
		return &option.V2RayTransportOptions{
			Type: C.V2RayTransportTypeHTTP,
			HTTPOptions: option.V2RayHTTPOptions{
				Host:    hosts,
				Path:    tr.Path,
				Headers: headers,
			},
		}
	default:
		return nil
	}
}

func compileMultiplex(m *schema.NodeMultiplexConfig) *option.OutboundMultiplexOptions {
	if m == nil || !m.Enabled {
		return nil
	}
	return &option.OutboundMultiplexOptions{
		Enabled:        true,
		Protocol:       defaultString(m.Protocol, "h2mux"),
		MaxConnections: m.MaxConnections,
		Padding:        m.Padding,
	}
}

func compileDNSOptions(d *schema.DNSConfig, availableTags map[string]bool, shieldDNSRules []option.DNSRule, ipv4Only bool) (*option.DNSOptions, error) {
	if d == nil || len(d.Servers) == 0 {
		return nil, nil
	}

	var servers []option.DNSServerOptions
	serverTags := make(map[string]bool)

	for _, s := range d.Servers {
		detour := s.Detour
		// sing-box v1.12+ forbids detouring to an empty "direct" outbound; empty detour already dials directly.
		if detour == schema.TagDirect || (detour != "" && !availableTags[detour]) {
			detour = ""
		}
		dialer := option.DialerOptions{Detour: detour}
		addr := option.DNSServerAddressOptions{
			Server:     s.Server,
			ServerPort: s.ServerPort,
		}

		switch s.Type {
		case C.DNSTypeHTTPS:
			servers = append(servers, option.DNSServerOptions{
				Type: C.DNSTypeHTTPS,
				Tag:  s.Tag,
				Options: &option.RemoteHTTPSDNSServerOptions{
					RemoteTLSDNSServerOptions: option.RemoteTLSDNSServerOptions{
						RemoteDNSServerOptions: option.RemoteDNSServerOptions{
							RawLocalDNSServerOptions: option.RawLocalDNSServerOptions{DialerOptions: dialer},
							DNSServerAddressOptions:  addr,
						},
					},
					Path: defaultString(s.Path, "/dns-query"),
				},
			})
		case C.DNSTypeTLS:
			servers = append(servers, option.DNSServerOptions{
				Type: C.DNSTypeTLS,
				Tag:  s.Tag,
				Options: &option.RemoteTLSDNSServerOptions{
					RemoteDNSServerOptions: option.RemoteDNSServerOptions{
						RawLocalDNSServerOptions: option.RawLocalDNSServerOptions{DialerOptions: dialer},
						DNSServerAddressOptions:  addr,
					},
				},
			})
		case C.DNSTypeQUIC:
			servers = append(servers, option.DNSServerOptions{
				Type: C.DNSTypeQUIC,
				Tag:  s.Tag,
				Options: &option.RemoteTLSDNSServerOptions{
					RemoteDNSServerOptions: option.RemoteDNSServerOptions{
						RawLocalDNSServerOptions: option.RawLocalDNSServerOptions{DialerOptions: dialer},
						DNSServerAddressOptions:  addr,
					},
				},
			})
		case C.DNSTypeUDP:
			servers = append(servers, option.DNSServerOptions{
				Type: C.DNSTypeUDP,
				Tag:  s.Tag,
				Options: &option.RemoteDNSServerOptions{
					RawLocalDNSServerOptions: option.RawLocalDNSServerOptions{DialerOptions: dialer},
					DNSServerAddressOptions:  addr,
				},
			})
		case C.DNSTypeLocal:
			servers = append(servers, option.DNSServerOptions{
				Type: C.DNSTypeLocal,
				Tag:  s.Tag,
				Options: &option.LocalDNSServerOptions{
					RawLocalDNSServerOptions: option.RawLocalDNSServerOptions{DialerOptions: dialer},
				},
			})
		case C.DNSTypeFakeIP:
			fakeOpts := &option.FakeIPDNSServerOptions{}
			if d.FakeIP.Inet4Range != "" {
				if p, err := netip.ParsePrefix(d.FakeIP.Inet4Range); err == nil {
					bp := badoption.Prefix(p)
					fakeOpts.Inet4Range = &bp
				}
			}
			if d.FakeIP.Inet6Range != "" {
				if p, err := netip.ParsePrefix(d.FakeIP.Inet6Range); err == nil {
					bp := badoption.Prefix(p)
					fakeOpts.Inet6Range = &bp
				}
			}
			servers = append(servers, option.DNSServerOptions{
				Type:    C.DNSTypeFakeIP,
				Tag:     s.Tag,
				Options: fakeOpts,
			})
		default:
			continue
		}
		serverTags[s.Tag] = true
	}

	if len(servers) == 0 {
		return nil, nil
	}

	finalSrv := d.FinalServer
	if !serverTags[finalSrv] {
		finalSrv = servers[0].Tag
	}

	dnsStrategy := option.DomainStrategy(C.DomainStrategyPreferIPv4)
	if ipv4Only {
		dnsStrategy = option.DomainStrategy(C.DomainStrategyIPv4Only)
	}

	return &option.DNSOptions{
		RawDNSOptions: option.RawDNSOptions{
			Servers: servers,
			Rules:   shieldDNSRules,
			Final:   finalSrv,
			DNSClientOptions: option.DNSClientOptions{
				Strategy:         dnsStrategy,
				IndependentCache: d.IndependentCache,
			},
		},
	}, nil
}

func compileRouteRule(r *schema.RouteRuleConfig, availableTags map[string]bool, knownRuleSets map[string]bool) (option.Rule, bool) {
	raw := option.RawDefaultRule{
		Domain:        badoption.Listable[string](r.Match.Domains),
		DomainSuffix:  badoption.Listable[string](r.Match.DomainSuffixes),
		DomainKeyword: badoption.Listable[string](r.Match.DomainKeywords),
		DomainRegex:   badoption.Listable[string](r.Match.DomainRegex),
		IPCIDR:        badoption.Listable[string](r.Match.IPCIDRs),
		IPIsPrivate:   r.Match.IPPrivate,
		Port:          badoption.Listable[uint16](r.Match.Ports),
		Protocol:      badoption.Listable[string](r.Match.Protocol),
		ProcessName:   badoption.Listable[string](r.Match.ProcessNames),
		PackageName:   badoption.Listable[string](r.Match.PackageNames),
	}
	if r.Match.Network != "" {
		raw.Network = badoption.Listable[string]{r.Match.Network}
	}
	for _, rsTag := range r.Match.RuleSets {
		if knownRuleSets[rsTag] {
			raw.RuleSet = append(raw.RuleSet, rsTag)
		}
	}

	// Ensure rule actually has at least one match condition
	if len(raw.Domain) == 0 && len(raw.DomainSuffix) == 0 && len(raw.DomainKeyword) == 0 &&
		len(raw.DomainRegex) == 0 && len(raw.IPCIDR) == 0 && !raw.IPIsPrivate &&
		len(raw.Port) == 0 && len(raw.Network) == 0 && len(raw.Protocol) == 0 &&
		len(raw.RuleSet) == 0 && len(raw.ProcessName) == 0 && len(raw.PackageName) == 0 {
		return option.Rule{}, false
	}

	var action option.RuleAction
	switch r.Action {
	case schema.ActionDirect:
		action = option.RuleAction{
			Action:       C.RuleActionTypeRoute,
			RouteOptions: option.RouteActionOptions{Outbound: schema.TagDirect},
		}
	case schema.ActionWarp:
		target := schema.TagWarpBuiltin
		if !availableTags[target] {
			target = schema.TagDirect
		}
		action = option.RuleAction{
			Action:       C.RuleActionTypeRoute,
			RouteOptions: option.RouteActionOptions{Outbound: target},
		}
	case schema.ActionReject:
		action = option.RuleAction{
			Action:       C.RuleActionTypeRoute,
			RouteOptions: option.RouteActionOptions{Outbound: schema.TagReject},
		}
	case schema.ActionHijackDNS:
		action = option.RuleAction{Action: C.RuleActionTypeHijackDNS}
	case schema.ActionRoute:
		if !availableTags[r.Target] {
			return option.Rule{}, false
		}
		action = option.RuleAction{
			Action:       C.RuleActionTypeRoute,
			RouteOptions: option.RouteActionOptions{Outbound: r.Target},
		}
	default:
		return option.Rule{}, false
	}

	return option.Rule{
		Type: C.RuleTypeDefault,
		DefaultOptions: option.DefaultRule{
			RawDefaultRule: raw,
			RuleAction:     action,
		},
	}, true
}

func resolveGroupMembers(g schema.PolicyGroupConfig, userNodeTags []string, availableTags map[string]bool, appendWarpFailover bool) []string {
	return resolveGroupMembersWithSubs(g, nil, userNodeTags, availableTags, appendWarpFailover)
}

func resolveGroupMembersWithSubs(g schema.PolicyGroupConfig, subAutoGroupTags []string, userNodeTags []string, availableTags map[string]bool, appendWarpFailover bool) []string {
	seen := make(map[string]bool)
	out := make([]string, 0, len(g.Members)+len(subAutoGroupTags)+len(userNodeTags)+2)
	add := func(tag string) {
		if tag == "" || tag == g.Tag || seen[tag] || !availableTags[tag] {
			return
		}
		seen[tag] = true
		out = append(out, tag)
	}

	for _, m := range g.Members {
		add(m)
	}
	// Automatically populate proxy-select with subscription auto-fastest groups + all enabled custom nodes + warp-chain
	if g.Tag == schema.TagProxySelect {
		for _, sg := range subAutoGroupTags {
			add(sg)
		}
		for _, nt := range userNodeTags {
			add(nt)
		}
		add(schema.TagWarpChain)
	} else if g.Tag == schema.TagAutoURLTest {
		for _, nt := range userNodeTags {
			add(nt)
		}
	}
	if appendWarpFailover {
		add(schema.TagWarpBuiltin)
	}
	return out
}

func containsString(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}

func defaultString(val, fallback string) string {
	if strings.TrimSpace(val) == "" {
		return fallback
	}
	return val
}
