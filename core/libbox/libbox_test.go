package libbox

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vpangn/vpangn/core/schema"
)

type mockAndroidBridge struct {
	mu           sync.Mutex
	openTunCalls int
	protectFDs   []int32
	events       []string
	eventTypes   []string
	eventCh      chan string
}

func newMockAndroidBridge() *mockAndroidBridge {
	return &mockAndroidBridge{
		eventCh: make(chan string, 32),
	}
}

func (m *mockAndroidBridge) OpenTun(mtu int32, ipv4Cidr, ipv6Cidr, dnsServer string, strictRoute bool) (int32, error) {
	m.mu.Lock()
	m.openTunCalls++
	m.mu.Unlock()
	return 42, nil
}

func (m *mockAndroidBridge) Protect(fd int32) bool {
	m.mu.Lock()
	m.protectFDs = append(m.protectFDs, fd)
	m.mu.Unlock()
	return true
}

func (m *mockAndroidBridge) OnEvent(eventType string, jsonPayload string) {
	m.mu.Lock()
	m.eventTypes = append(m.eventTypes, eventType)
	m.events = append(m.events, jsonPayload)
	m.mu.Unlock()
	select {
	case m.eventCh <- eventType:
	default:
	}
}

func TestVPangNMobileCoreInProcessBridgeAndEvents(t *testing.T) {
	dir := t.TempDir()
	bridge := newMockAndroidBridge()

	core, err := NewVPangNCore(dir, bridge)
	if err != nil {
		t.Fatalf("NewVPangNCore failed: %v", err)
	}
	defer func() { _ = core.Shutdown() }()

	if !strings.Contains(Version(), "唯鵬鵬") {
		t.Fatalf("Version() missing brand slogan: %s", Version())
	}

	// 1. Health check (in-process, zero TCP)
	health, err := core.HealthJSON()
	if err != nil || !strings.Contains(health, `"status":"ok"`) {
		t.Fatalf("HealthJSON failed: %v %s", err, health)
	}

	// 2. Import URI nodes
	importRes, err := core.ImportURIJSON(
		"vless://aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee@hk.example.com:443?security=reality&sni=www.microsoft.com&fp=chrome&pbk=AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA&sid=a1b2#香港-Mobile\n"+
			"trojan://pass123@jp.example.com:443?sni=jp.example.com#日本-Mobile\n",
		true,
	)
	if err != nil || !strings.Contains(importRes, `"count":2`) {
		t.Fatalf("ImportURIJSON failed: %v %s", err, importRes)
	}

	// 3. Convert Quantumult X rules into binary .srs
	qxRes, err := core.ConvertQuantumultXJSON("qx-android", "Android QX", "HOST-SUFFIX, openai.com, AI\nHOST, claude.ai, AI\n", true)
	if err != nil || !strings.Contains(qxRes, "qx-android.srs") {
		t.Fatalf("ConvertQuantumultXJSON failed: %v %s", err, qxRes)
	}

	// 4. Instant rule hit test (Shields ad block + AI routing)
	adMatch, err := core.TestRuleMatchJSON("https://ads.doubleclick.net/pixel.js")
	if err != nil || !strings.Contains(adMatch, `"layer":"shields"`) {
		t.Fatalf("expected shields layer match, got %v %s", err, adMatch)
	}
	aiMatch, err := core.TestRuleMatchJSON("https://api.openai.com/v1/chat")
	if err != nil || !strings.Contains(aiMatch, schema.TagAIServices) {
		t.Fatalf("expected AI Services match, got %v %s", err, aiMatch)
	}

	// 5. Switch Shields tier to aggressive
	shieldsResp, err := core.SetShieldsLevelJSON(schema.ShieldsAggressive, true)
	if err != nil || !strings.Contains(shieldsResp, `"level":"aggressive"`) {
		t.Fatalf("SetShieldsLevelJSON failed: %v %s", err, shieldsResp)
	}

	// 6. Trigger network recovery and verify AndroidPlatformBridge.OnEvent receives "network_recovery"
	resetResp, err := core.ResetNetworkJSON()
	if err != nil || !strings.Contains(resetResp, `"reset_succeeded":true`) {
		t.Fatalf("ResetNetworkJSON failed: %v %s", err, resetResp)
	}

	gotNetEvent := false
	deadline := time.After(2 * time.Second)
	for !gotNetEvent {
		select {
		case evType := <-bridge.eventCh:
			if evType == "network_recovery" {
				gotNetEvent = true
			}
		case <-deadline:
			t.Fatalf("timed out waiting for network_recovery callback on AndroidPlatformBridge.OnEvent")
		}
	}

	// 7. Verify Android TUN toggle is permitted because AndroidPlatformBridge is attached
	tunResp, err := core.SetTunJSON(true, true, true)
	if err != nil {
		t.Fatalf("SetTunJSON failed on Android mobile core: %v", err)
	}
	var tunParsed struct {
		TunEnabled   bool `json:"tun_enabled"`
		DNSLeakAudit struct {
			Protected       bool `json:"protected"`
			DNSHijackActive bool `json:"dns_hijack_active"`
		} `json:"dns_leak_audit"`
	}
	if err := json.Unmarshal([]byte(tunResp), &tunParsed); err != nil {
		t.Fatalf("decode SetTunJSON failed: %v", err)
	}
	if !tunParsed.TunEnabled || !tunParsed.DNSLeakAudit.Protected || !tunParsed.DNSLeakAudit.DNSHijackActive {
		t.Fatalf("expected Android TUN enabled + DNS hijack protected, got %+v", tunParsed)
	}

	// 8. Verify UpdateDefaultInterface does not panic
	core.UpdateDefaultInterface("wlan0", 3)
}
