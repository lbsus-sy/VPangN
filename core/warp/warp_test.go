package warp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestGenerateKeyPairAndDecodeReserved(t *testing.T) {
	priv, pub, err := GenerateKeyPair()
	if err != nil {
		t.Fatalf("GenerateKeyPair failed: %v", err)
	}
	if priv == "" || pub == "" || priv == pub {
		t.Fatalf("expected distinct non-empty keypair")
	}
	privRaw, err := base64.StdEncoding.DecodeString(priv)
	if err != nil || len(privRaw) != 32 {
		t.Fatalf("expected 32-byte private key, err=%v len=%d", err, len(privRaw))
	}

	// 3 bytes: [116, 106, 122] -> "dGp6"
	reserved, err := DecodeReserved(base64.StdEncoding.EncodeToString([]byte{116, 106, 122}))
	if err != nil {
		t.Fatalf("DecodeReserved failed: %v", err)
	}
	if len(reserved) != 3 || reserved[0] != 116 || reserved[1] != 106 || reserved[2] != 122 {
		t.Fatalf("unexpected reserved bytes: %v", reserved)
	}
}

func TestEncryptedFileStoreRoundTripAndTamperDetection(t *testing.T) {
	dir := t.TempDir()
	vaultPath := filepath.Join(dir, "warp_vault.enc")
	store := NewEncryptedFileStore(vaultPath, "unit-test-secret")

	if _, err := store.Load(); !errors.Is(err, ErrAccountNotFound) {
		t.Fatalf("expected ErrAccountNotFound on fresh vault, got %v", err)
	}

	acc := &Account{
		AccountID:     "acc-12345",
		AccessToken:   "secret-token-xyz",
		PrivateKey:    "SUPER_SECRET_WG_PRIVATE_KEY_BASE64=",
		PublicKey:     "PUBLIC_KEY_BASE64=",
		PeerPublicKey: DefaultCloudflarePeerPublicKey,
		ClientID:      "dGp6",
		Reserved:      []uint8{116, 106, 122},
		IPv4:          "172.16.0.2/32",
		IPv6:          "2606:4700:110::2/128",
		EndpointHost:  "162.159.192.1",
		EndpointPort:  2408,
	}

	if err := store.Save(acc); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	// Verify file contents are encrypted (plaintext private key must NOT appear on disk)
	rawBytes, err := os.ReadFile(vaultPath)
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}
	if bytes.Contains(rawBytes, []byte(acc.PrivateKey)) {
		t.Fatalf("vault file leaks plaintext private key!")
	}

	loaded, err := store.Load()
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if loaded.PrivateKey != acc.PrivateKey || loaded.AccountID != acc.AccountID || len(loaded.Reserved) != 3 {
		t.Fatalf("loaded account mismatch: %+v", loaded)
	}

	// Flip a byte in ciphertext and verify GCM authentication fails
	rawBytes[len(rawBytes)-1] ^= 0xFF
	if err := os.WriteFile(vaultPath, rawBytes, 0o600); err != nil {
		t.Fatalf("WriteFile tamper failed: %v", err)
	}
	if _, err := store.Load(); err == nil {
		t.Fatalf("expected tampered vault to fail decryption")
	}
}

func TestRegistrarRegisterAndEnsureAccount(t *testing.T) {
	calls := 0
	mockClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.Method != http.MethodPost || r.URL.Path != "/v0a2158/reg" {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				return &http.Response{
					StatusCode: http.StatusNotFound,
					Body:       io.NopCloser(bytes.NewReader(nil)),
					Header:     make(http.Header),
				}, nil
			}
			var req map[string]any
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Errorf("invalid json body: %v", err)
			}
			if req["key"] == "" {
				t.Errorf("missing wireguard public key in registration payload")
			}

			respPayload, _ := json.Marshal(map[string]any{
				"id":    "cf-device-001",
				"token": "cf-token-abc",
				"account": map[string]any{
					"license": "LIC-TEST-999",
				},
				"config": map[string]any{
					"client_id": base64.StdEncoding.EncodeToString([]byte{12, 34, 56}),
					"interface": map[string]any{
						"addresses": map[string]any{
							"v4": "172.16.0.2",
							"v6": "2606:4700:110:8a36::1",
						},
					},
					"peers": []map[string]any{
						{
							"public_key": DefaultCloudflarePeerPublicKey,
							"endpoint": map[string]any{
								"host": "engage.cloudflareclient.com:2408",
							},
						},
					},
				},
			})
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewReader(respPayload)),
				Header:     http.Header{"Content-Type": []string{"application/json"}},
			}, nil
		}),
	}

	reg := &Registrar{
		BaseURL:    "https://warp.mock.local",
		APIVersion: DefaultAPIVersion,
		HTTPClient: mockClient,
	}
	store := NewEncryptedFileStore(filepath.Join(t.TempDir(), "warp.enc"), "test-secret")

	// First call registers and saves
	acc1, created1, err := EnsureAccount(context.Background(), store, reg)
	if err != nil {
		t.Fatalf("EnsureAccount first call failed: %v", err)
	}
	if !created1 || calls != 1 {
		t.Fatalf("expected newly registered account on first call, created=%v calls=%d", created1, calls)
	}
	if acc1.IPv4 != "172.16.0.2/32" || acc1.IPv6 != "2606:4700:110:8a36::1/128" {
		t.Fatalf("unexpected addresses: v4=%s v6=%s", acc1.IPv4, acc1.IPv6)
	}
	if len(acc1.Reserved) != 3 || acc1.Reserved[0] != 12 || acc1.Reserved[1] != 34 || acc1.Reserved[2] != 56 {
		t.Fatalf("unexpected reserved: %v", acc1.Reserved)
	}

	// Second call must reuse local encrypted vault without hitting API
	acc2, created2, err := EnsureAccount(context.Background(), store, reg)
	if err != nil {
		t.Fatalf("EnsureAccount second call failed: %v", err)
	}
	if created2 || calls != 1 {
		t.Fatalf("expected cached account reuse, created=%v calls=%d", created2, calls)
	}
	if acc2.PrivateKey != acc1.PrivateKey {
		t.Fatalf("reloaded private key mismatch")
	}
}

func TestScannerRanksLowestLatencyEndpoint(t *testing.T) {
	latencies := map[string]time.Duration{
		"162.159.192.1": 85 * time.Millisecond,
		"162.159.192.2": 18 * time.Millisecond,
		"162.159.192.3": 42 * time.Millisecond,
	}

	scanner := &Scanner{
		Timeout:     500 * time.Millisecond,
		Concurrency: 4,
		Prober: func(ctx context.Context, ip string, port uint16) (time.Duration, error) {
			if d, ok := latencies[ip]; ok {
				return d, nil
			}
			return 0, errors.New("unreachable")
		},
	}

	candidates := []EndpointCandidate{
		{IP: "162.159.192.99", Port: 2408},
		{IP: "162.159.192.1", Port: 2408},
		{IP: "162.159.192.3", Port: 500},
		{IP: "162.159.192.2", Port: 2408},
	}

	best, err := scanner.PickFastest(context.Background(), candidates)
	if err != nil {
		t.Fatalf("PickFastest failed: %v", err)
	}
	if best.IP != "162.159.192.2" || best.LatencyMs != 18 {
		t.Fatalf("expected fastest 162.159.192.2 (18ms), got %+v", best)
	}

	sampled := SampleCandidates(DefaultAnycastCIDRs(), DefaultWARPPorts(), 12)
	if len(sampled) != 12 {
		t.Fatalf("expected 12 sampled candidates, got %d", len(sampled))
	}
}
