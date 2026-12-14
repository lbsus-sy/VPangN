package engine

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/vpangn/vpangn/core/schema"
)

func TestWinTUNCompilationAndDNSLeakAudit(t *testing.T) {
	cfg := schema.NewDefaultConfig()
	cfg.Engine.TUN.Enabled = true
	cfg.Engine.TUN.AutoRoute = true
	cfg.Engine.TUN.StrictRoute = true
	cfg.DNS.PreventLeak = true

	// 1. Default secure TUN config must pass zero-DNS-leak audit
	audit := AuditDNSLeakProtection(cfg)
	if !audit.Protected || !audit.TUNEnabled || !audit.StrictRoute || !audit.DNSHijackActive || !audit.RemoteDoHConfigured {
		t.Fatalf("expected full DNS leak protection, got: %+v", audit)
	}

	// 2. Compiled sing-box options must include TunInboundOptions with DNSMode="hijack" & StrictRoute=true + hijack-dns route rule
	sbOpts, err := CompileSingBoxOptions(cfg, CompileOptions{})
	if err != nil {
		t.Fatalf("CompileSingBoxOptions failed: %v", err)
	}

	foundTUN := false
	for _, inb := range sbOpts.Inbounds {
		if inb.Type == C.TypeTun {
			foundTUN = true
			tunOpts := inb.Options.(*option.TunInboundOptions)
			if !tunOpts.AutoRoute || !tunOpts.StrictRoute || tunOpts.DNSMode != "hijack" {
				t.Fatalf("unexpected TUN leak-protection options: %+v", tunOpts)
			}
		}
	}
	if !foundTUN {
		t.Fatalf("expected tun-in inbound when TUN enabled")
	}

	foundHijackRule := false
	for _, r := range sbOpts.Route.Rules {
		if r.DefaultOptions.RuleAction.Action == C.RuleActionTypeHijackDNS {
			foundHijackRule = true
			break
		}
	}
	if !foundHijackRule {
		t.Fatalf("expected hijack-dns route action when TUN is enabled")
	}

	// 3. Disabling StrictRoute or using plaintext UDP DNS must flag audit issues
	cfg.Engine.TUN.StrictRoute = false
	cfg.DNS.FinalServer = "dns-local"
	leaky := AuditDNSLeakProtection(cfg)
	if leaky.Protected || len(leaky.Issues) < 2 {
		t.Fatalf("expected DNS leak audit to catch misconfiguration, got: %+v", leaky)
	}
}

func TestNetworkWatchdogDebouncedAutoReconnect(t *testing.T) {
	var currentState atomic.Value
	currentState.Store("Wi-Fi=192.168.1.10/24")

	var recoveries atomic.Int32
	wd := NewNetworkWatchdog(func(reason string) error {
		recoveries.Add(1)
		return nil
	})
	wd.PollInterval = 15 * time.Millisecond
	wd.Debounce = 40 * time.Millisecond
	wd.Snapshot = func() (string, error) {
		return currentState.Load().(string), nil
	}

	evCh, unsub := wd.Subscribe()
	defer unsub()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	wd.Start(ctx)
	defer wd.Stop()

	// Simulate Wi-Fi drop -> Ethernet switch
	currentState.Store("Ethernet=10.0.0.55/24")

	select {
	case ev := <-evCh:
		if !ev.ResetSucceeded || ev.Reason != "network_interface_changed" {
			t.Fatalf("unexpected recovery event: %+v", ev)
		}
		if ev.CurrentFingerprint != "Ethernet=10.0.0.55/24" {
			t.Fatalf("expected updated fingerprint, got %+v", ev)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for NetworkWatchdog recovery event")
	}

	if recoveries.Load() != 1 {
		t.Fatalf("expected exactly 1 debounced recovery, got %d", recoveries.Load())
	}

	// Simulate manual power-resume trigger
	resumeEv := wd.TriggerRecovery("power_resume")
	if !resumeEv.ResetSucceeded || wd.Status().RecoveryCount != 2 {
		t.Fatalf("expected power_resume recovery count=2, got %+v", wd.Status())
	}
}
