package engine

import (
	"github.com/vpangn/vpangn/core/schema"
)

// DNSLeakAudit summarizes whether the active VPangNConfig enforces zero-DNS-leak guarantees.
type DNSLeakAudit struct {
	Protected              bool     `json:"protected"`
	TUNEnabled             bool     `json:"tun_enabled"`
	StrictRoute            bool     `json:"strict_route"`
	DNSHijackActive        bool     `json:"dns_hijack_active"`
	RemoteDoHConfigured    bool     `json:"remote_doh_configured"`
	ShieldsDNSRejectActive bool     `json:"shields_dns_reject_active"`
	Issues                 []string `json:"issues"`
}

// AuditDNSLeakProtection inspects VPangNConfig to ensure no plaintext DNS queries can leak
// outside the encrypted tunnel when prevent_leak / WinTUN is active.
func AuditDNSLeakProtection(cfg *schema.VPangNConfig) DNSLeakAudit {
	audit := DNSLeakAudit{
		Issues: []string{},
	}
	if cfg == nil {
		audit.Issues = append(audit.Issues, "configuration is nil")
		return audit
	}

	audit.TUNEnabled = cfg.Engine.TUN.Enabled
	audit.StrictRoute = cfg.Engine.TUN.Enabled && cfg.Engine.TUN.StrictRoute
	audit.DNSHijackActive = cfg.Engine.TUN.Enabled && cfg.DNS.PreventLeak
	audit.ShieldsDNSRejectActive = cfg.Shields.Level != schema.ShieldsOff

	if !cfg.DNS.PreventLeak {
		audit.Issues = append(audit.Issues, "dns.prevent_leak is disabled")
	}

	// Verify final DNS resolver is encrypted (DoH/DoT/DoQ) and detours through proxy/WARP
	var finalSrv *schema.DNSServerConfig
	for i := range cfg.DNS.Servers {
		if cfg.DNS.Servers[i].Tag == cfg.DNS.FinalServer {
			finalSrv = &cfg.DNS.Servers[i]
			break
		}
	}
	if finalSrv == nil {
		audit.Issues = append(audit.Issues, "dns.final_server does not reference an active DNS server")
	} else {
		isEncrypted := finalSrv.Type == "https" || finalSrv.Type == "tls" || finalSrv.Type == "quic"
		isTunneled := finalSrv.Detour != "" && finalSrv.Detour != schema.TagDirect
		audit.RemoteDoHConfigured = isEncrypted && isTunneled
		if !isEncrypted {
			audit.Issues = append(audit.Issues, "final DNS resolver is not encrypted (use https/tls/quic)")
		}
		if !isTunneled {
			audit.Issues = append(audit.Issues, "final DNS resolver does not detour through proxy or WARP")
		}
	}

	if cfg.Engine.TUN.Enabled {
		if !cfg.Engine.TUN.AutoRoute {
			audit.Issues = append(audit.Issues, "engine.tun.auto_route should be enabled for global tunnel routing")
		}
		if !cfg.Engine.TUN.StrictRoute {
			audit.Issues = append(audit.Issues, "engine.tun.strict_route should be enabled to prevent secondary-NIC DNS leaks")
		}
	}

	audit.Protected = len(audit.Issues) == 0
	return audit
}
