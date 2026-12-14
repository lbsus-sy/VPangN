//go:build windows

package warp

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

var dpapiEntropy = []byte("vpangn-warp-dpapi-v1")

// DPAPIKeyStore protects Cloudflare WARP WireGuard credentials using native Windows DPAPI
// (CryptProtectData / CryptUnprotectData). When localMachine is true (Windows Service mode),
// keys are machine-scoped so LocalSystem service restarts decrypt them reliably.
type DPAPIKeyStore struct {
	path         string
	localMachine bool
}

var _ KeyStore = (*DPAPIKeyStore)(nil)

// NewDPAPIKeyStore creates a Windows DPAPI-backed KeyStore at filePath.
func NewDPAPIKeyStore(filePath string, localMachine bool) *DPAPIKeyStore {
	return &DPAPIKeyStore{
		path:         filePath,
		localMachine: localMachine,
	}
}

// NewPlatformKeyStore returns Windows DPAPIKeyStore when preferDPAPI is true,
// otherwise falls back to EncryptedFileStore.
func NewPlatformKeyStore(dataDir string, preferDPAPI bool, localMachine bool) KeyStore {
	if preferDPAPI {
		return NewDPAPIKeyStore(filepath.Join(dataDir, "warp_vault.dpapi"), localMachine)
	}
	return NewEncryptedFileStore(filepath.Join(dataDir, "warp_vault.enc"), "")
}

func (s *DPAPIKeyStore) Save(account *Account) error {
	if account == nil {
		return errors.New("account must not be nil")
	}
	plaintext, err := json.Marshal(account)
	if err != nil {
		return fmt.Errorf("marshal warp account: %w", err)
	}

	inBlob := bytesToDataBlob(plaintext)
	entropyBlob := bytesToDataBlob(dpapiEntropy)
	var outBlob windows.DataBlob

	var flags uint32 = windows.CRYPTPROTECT_UI_FORBIDDEN
	if s.localMachine {
		flags |= windows.CRYPTPROTECT_LOCAL_MACHINE
	}

	if err := windows.CryptProtectData(&inBlob, nil, &entropyBlob, 0, nil, flags, &outBlob); err != nil {
		return fmt.Errorf("dpapi CryptProtectData: %w", err)
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(outBlob.Data)))

	protected := dataBlobToBytes(&outBlob)
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return fmt.Errorf("create dpapi vault dir: %w", err)
	}
	tmpPath := s.path + ".tmp"
	if err := os.WriteFile(tmpPath, protected, 0o600); err != nil {
		return fmt.Errorf("write dpapi vault tmp: %w", err)
	}
	if err := os.Rename(tmpPath, s.path); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("commit dpapi vault: %w", err)
	}
	return nil
}

func (s *DPAPIKeyStore) Load() (*Account, error) {
	protected, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrAccountNotFound
		}
		return nil, fmt.Errorf("read dpapi vault: %w", err)
	}
	if len(protected) == 0 {
		return nil, errors.New("dpapi vault file is empty")
	}

	inBlob := bytesToDataBlob(protected)
	entropyBlob := bytesToDataBlob(dpapiEntropy)
	var outBlob windows.DataBlob

	if err := windows.CryptUnprotectData(&inBlob, nil, &entropyBlob, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &outBlob); err != nil {
		return nil, fmt.Errorf("dpapi CryptUnprotectData: %w", err)
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(outBlob.Data)))

	plaintext := dataBlobToBytes(&outBlob)
	var acc Account
	if err := json.Unmarshal(plaintext, &acc); err != nil {
		return nil, fmt.Errorf("unmarshal dpapi warp account: %w", err)
	}
	return &acc, nil
}

func (s *DPAPIKeyStore) Delete() error {
	if err := os.Remove(s.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func bytesToDataBlob(b []byte) windows.DataBlob {
	if len(b) == 0 {
		return windows.DataBlob{}
	}
	return windows.DataBlob{
		Size: uint32(len(b)),
		Data: &b[0],
	}
}

func dataBlobToBytes(blob *windows.DataBlob) []byte {
	if blob == nil || blob.Size == 0 || blob.Data == nil {
		return nil
	}
	src := unsafe.Slice(blob.Data, int(blob.Size))
	out := make([]byte, len(src))
	copy(out, src)
	return out
}
