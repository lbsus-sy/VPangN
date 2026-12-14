package schema

import (
	"runtime"
	"time"

	"github.com/google/uuid"
)

func boolPtr(v bool) *bool { return &v }

// NewDefaultConfig constructs an out-of-the-box VPangN configuration:
// - Zero-config built-in Cloudflare WARP ready for one-click connect
// - 5 visual strategy group cards + main selector & auto-urltest
// - Standard VPangN Shields (AdGuard DNS + OISD Small + HaGeZi Multi PRO + QUIC/UDP-443 ad blocking)
// - Leak-preventing DoH DNS and disabled-by-default Labs HTTPS Rewrite
func NewDefaultConfig() *VPangNConfig {
	now := time.Now().UTC().Format(time.RFC3339)

	return &VPangNConfig{
		SchemaVersion: CurrentSchemaVersion,
		Meta: MetaConfig{
			ProfileID:        uuid.NewString(),
			Name:             "VPangN Default",
			ActiveMode:       ModeWarp,
			RoutingMode:      RoutingModeRule,
			SelectedGroup:    TagProxySelect,
			DisconnectOnExit: boolPtr(true),
			UpdatedAt:        now,
		},
		Engine: EngineConfig{
			PrimaryCore: CoreSingBox,
			XrayBridge: XrayBridgeConfig{
				Enabled:          false,
				LocalSocksPort:   20810,
				RoutedTransports: []string{TransportXHTTP},
			},
			LogLevel: "info",
			MixedInbound: MixedInboundConfig{
				Enabled:        true,
				Listen:         "127.0.0.1",
				Port:           20808,
				SetSystemProxy: runtime.GOOS == "windows",
			},
			TUN: TUNConfig{
				Enabled:       false,
				InterfaceName: "vpangn-tun",
				MTU:           1280,
				Inet4Address:  "172.19.0.1/30",
				Inet6Address:  "fdfe:dcba:9876::1/126",
				Stack:         "mixed",
				AutoRoute:     true,
				StrictRoute:   true,
				Sniff:         true,
			},
			ClashAPI: ClashAPIConfig{
				ExternalController: "",
			},
			ControlAPI: ControlAPIConfig{
				Listen:  "127.0.0.1:29091",
				IPCPipe: `\\.\pipe\vpangn-core`,
			},
		},
		Warp: WarpConfig{
			Enabled:      true,
			AutoRegister: true,
			Endpoint: WarpEndpointConfig{
				Address:           "engage.cloudflareclient.com",
				Port:              2408,
				AutoScan:          true,
				ScanIntervalHours: 24,
				PreferredCIDRs: []string{
					"162.159.192.0/24",
					"162.159.193.0/24",
					"162.159.195.0/24",
					"188.114.96.0/24",
					"188.114.97.0/24",
				},
			},
			MTU:  1280,
			IPv6: false,
			ChainDetour: WarpChainConfig{
				Enabled:     false,
				UpstreamTag: TagAutoURLTest,
			},
			Failover: WarpFailoverConfig{
				Enabled:        true,
				HealthCheckURL: "https://www.gstatic.com/generate_204",
				IntervalSec:    180,
				ToleranceMs:    80,
			},
		},
		Nodes:         []NodeConfig{},
		Subscriptions: []SubscriptionConfig{},
		Groups: []PolicyGroupConfig{
			{
				ID:            "grp-proxy-select",
				Tag:           TagProxySelect,
				Name:          "主節點選擇",
				Icon:          "globe",
				Type:          GroupSelector,
				Members:       []string{TagWarpBuiltin, TagAutoURLTest, TagDirect},
				Selected:      TagWarpBuiltin,
				BuiltinPreset: "default_proxy",
			},
			{
				ID:            "grp-auto-urltest",
				Tag:           TagAutoURLTest,
				Name:          "自動測速容災",
				Icon:          "zap",
				Type:          GroupURLTest,
				Members:       []string{TagWarpBuiltin},
				URLTestURL:    "https://www.gstatic.com/generate_204",
				IntervalSec:   180,
				ToleranceMs:   80,
				BuiltinPreset: "auto_urltest",
			},
			{
				ID:            "grp-ai-services",
				Tag:           TagAIServices,
				Name:          "AI 服務（OpenAI / Gemini / Claude）",
				Icon:          "sparkles",
				Type:          GroupSelector,
				Members:       []string{TagProxySelect, TagWarpBuiltin, TagDirect},
				Selected:      TagProxySelect,
				BuiltinPreset: "ai_services",
			},
			{
				ID:            "grp-streaming",
				Tag:           TagStreaming,
				Name:          "串流媒體",
				Icon:          "play",
				Type:          GroupSelector,
				Members:       []string{TagProxySelect, TagWarpBuiltin, TagDirect},
				Selected:      TagProxySelect,
				BuiltinPreset: "streaming",
			},
			{
				ID:            "grp-region-fast",
				Tag:           TagRegionFast,
				Name:          "港台日韓加速",
				Icon:          "rocket",
				Type:          GroupSelector,
				Members:       []string{TagProxySelect, TagWarpBuiltin, TagDirect},
				Selected:      TagProxySelect,
				BuiltinPreset: "hk_tw_jp_kr",
			},
			{
				ID:            "grp-ad-block",
				Tag:           TagAdBlock,
				Name:          "廣告攔截",
				Icon:          "shield",
				Type:          GroupSelector,
				Members:       []string{TagReject, TagDirect},
				Selected:      TagReject,
				BuiltinPreset: "ad_block",
			},
			{
				ID:            "grp-lan-direct",
				Tag:           TagLANDirect,
				Name:          "區網與本地直連",
				Icon:          "home",
				Type:          GroupSelector,
				Members:       []string{TagDirect, TagProxySelect},
				Selected:      TagDirect,
				BuiltinPreset: "lan_direct",
			},
		},
		Routing: RoutingConfig{
			FinalOutbound:         TagProxySelect,
			AutoDetectInterface:   true,
			DefaultDomainResolver: "dns-local",
			RuleSets:              []RuleSetConfig{},
			Rules: []RouteRuleConfig{
				{
					ID:      "rule-lan-direct",
					Order:   10,
					Enabled: true,
					Name:    "區網與本地位址直連",
					Match: RouteRuleMatch{
						IPPrivate: true,
						DomainSuffixes: []string{
							".local",
							".lan",
							".localhost",
						},
					},
					Action: ActionRoute,
					Target: TagLANDirect,
				},
				{
					ID:      "rule-ai-services",
					Order:   20,
					Enabled: true,
					Name:    "AI 服務（OpenAI / Gemini / Claude）",
					Match: RouteRuleMatch{
						DomainSuffixes: []string{
							"openai.com",
							"chatgpt.com",
							"oaistatic.com",
							"oaiusercontent.com",
							"anthropic.com",
							"claude.ai",
							"gemini.google.com",
							"aistudio.google.com",
							"generativelanguage.googleapis.com",
						},
					},
					Action: ActionRoute,
					Target: TagAIServices,
				},
				{
					ID:      "rule-streaming",
					Order:   30,
					Enabled: true,
					Name:    "串流媒體",
					Match: RouteRuleMatch{
						DomainSuffixes: []string{
							"netflix.com",
							"nflxvideo.net",
							"youtube.com",
							"googlevideo.com",
							"disneyplus.com",
							"spotify.com",
						},
					},
					Action: ActionRoute,
					Target: TagStreaming,
				},
				{
					ID:      "rule-region-fast",
					Order:   40,
					Enabled: true,
					Name:    "港台日韓常用服務",
					Match: RouteRuleMatch{
						DomainSuffixes: []string{
							"bahamut.com.tw",
							"gamer.com.tw",
							"ptt.cc",
							"dmm.co.jp",
							"nicovideo.jp",
							"naver.com",
						},
					},
					Action: ActionRoute,
					Target: TagRegionFast,
				},
			},
		},
		Shields: ShieldsConfig{
			Level:           ShieldsStandard,
			BlockQUICForAds: true,
			DNSRejectMode:   DNSRejectNXDomain,
			Lists: []ShieldListConfig{
				{
					ID:                  "shield-adguard-dns",
					Tag:                 "shields-adguard-dns",
					Name:                "AdGuard DNS Filter",
					Tier:                ShieldsStandard,
					URL:                 "https://adguardteam.github.io/AdGuardSDNSFilter/Filters/filter.txt",
					Format:              "adguard",
					Enabled:             true,
					UpdateIntervalHours: 24,
				},
				{
					ID:                  "shield-oisd-small",
					Tag:                 "shields-oisd-small",
					Name:                "OISD Small",
					Tier:                ShieldsStandard,
					URL:                 "https://small.oisd.nl/domainswild2",
					Format:              "oisd",
					Enabled:             true,
					UpdateIntervalHours: 24,
				},
				{
					ID:                  "shield-hagezi-pro",
					Tag:                 "shields-hagezi-pro",
					Name:                "HaGeZi Multi PRO",
					Tier:                ShieldsStandard,
					URL:                 "https://cdn.jsdelivr.net/gh/hagezi/dns-blocklists@latest/adblock/pro.txt",
					Format:              "adguard",
					Enabled:             true,
					UpdateIntervalHours: 24,
				},
				{
					ID:                  "shield-oisd-big",
					Tag:                 "shields-oisd-big",
					Name:                "OISD Big",
					Tier:                ShieldsAggressive,
					URL:                 "https://big.oisd.nl/domainswild2",
					Format:              "oisd",
					Enabled:             true,
					UpdateIntervalHours: 24,
				},
				{
					ID:                  "shield-easylist",
					Tag:                 "shields-easylist",
					Name:                "HaGeZi PRO++ & EasyPrivacy",
					Tier:                ShieldsAggressive,
					URL:                 "https://cdn.jsdelivr.net/gh/hagezi/dns-blocklists@latest/adblock/pro.plus.txt",
					Format:              "adguard",
					Enabled:             true,
					UpdateIntervalHours: 48,
				},
			},
			AllowlistDomains: []string{},
			BlocklistDomains: []string{},
			Stats: ShieldsStatsConfig{
				Enabled:               true,
				AvgSavedBytesPerBlock: 49152, // ~48 KB per blocked ad/tracker asset
				RetentionDays:         30,
			},
		},
		DNS: DNSConfig{
			Servers: []DNSServerConfig{
				{
					Tag:        "dns-remote",
					Type:       "https",
					Server:     "1.1.1.1",
					ServerPort: 443,
					Path:       "/dns-query",
					Detour:     TagProxySelect,
				},
				{
					Tag:  "dns-local",
					Type: "local",
				},
			},
			FakeIP: FakeIPConfig{
				Enabled:    false,
				Inet4Range: "198.18.0.0/15",
				Inet6Range: "fc00::/18",
			},
			IndependentCache: true,
			FinalServer:      "dns-remote",
			PreventLeak:      true,
		},
		Labs: LabsConfig{
			HTTPSRewrite: HTTPSRewriteConfig{
				Enabled:       false,
				TargetDomains: []string{},
				Rules:         []RewriteRule{},
			},
		},
	}
}
