//go:build windows

package warp

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestDPAPIKeyStoreRoundTripAndNoPlaintextLeak(t *testing.T) {
	vaultPath := filepath.Join(t.TempDir(), "warp_dpapi.enc")
	store := NewDPAPIKeyStore(vaultPath, false)

	if _, err := store.Load(); !errors.Is(err, ErrAccountNotFound) {
		t.Fatalf("expected ErrAccountNotFound, got %v", err)
	}

	acc := &Account{
		AccountID:     "dpapi-acc-01",
		AccessToken:   "dpapi-token-secret",
		PrivateKey:    "DPAPI_SUPER_SECRET_WG_KEY_BASE64==",
		PublicKey:     "DPAPI_PUB_KEY==",
		PeerPublicKey: DefaultCloudflarePeerPublicKey,
		Reserved:      []uint8{4, 5, 6},
		IPv4:          "172.16.0.2/32",
		EndpointHost:  "162.159.192.1",
		EndpointPort:  2408,
	}

	if err := store.Save(acc); err != nil {
		t.Fatalf("DPAPI Save failed: %v", err)
	}

	onDisk, err := os.ReadFile(vaultPath)
	if err != nil {
		t.Fatalf("read dpapi file: %v", err)
	}
	if bytes.Contains(onDisk, []byte(acc.PrivateKey)) || bytes.Contains(onDisk, []byte(acc.AccessToken)) {
		t.Fatalf("DPAPI vault leaked plaintext credentials on disk!")
	}

	loaded, err := store.Load()
	if err != nil {
		t.Fatalf("DPAPI Load failed: %v", err)
	}
	if loaded.PrivateKey != acc.PrivateKey || loaded.AccountID != acc.AccountID {
		t.Fatalf("DPAPI loaded mismatch: %+v", loaded)
	}

	if err := store.Delete(); err != nil {
		t.Fatalf("DPAPI Delete failed: %v", err)
	}
	if _, err := store.Load(); !errors.Is(err, ErrAccountNotFound) {
		t.Fatalf("expected ErrAccountNotFound after delete, got %v", err)
	}
}
