//go:build !windows

package warp

import "path/filepath"

// NewPlatformKeyStore returns the AES-256-GCM EncryptedFileStore on non-Windows platforms.
func NewPlatformKeyStore(dataDir string, _ bool, _ bool) KeyStore {
	return NewEncryptedFileStore(filepath.Join(dataDir, "warp_vault.enc"), "")
}
