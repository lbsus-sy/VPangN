package warp

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/crypto/hkdf"
)

// ErrAccountNotFound indicates no WARP account has been persisted yet.
var ErrAccountNotFound = errors.New("warp account not found")

// KeyStore abstracts secure local storage for Cloudflare WARP credentials.
// Phase 1 provides AES-256-GCM encrypted file storage; Phase 3/4 can plug in Windows DPAPI / Android Keystore.
type KeyStore interface {
	Save(account *Account) error
	Load() (*Account, error)
	Delete() error
}

// EncryptedFileStore stores WARP credentials encrypted with AES-256-GCM on disk.
// On-disk envelope format: [4B magic "VPNW"][1B version=1][16B salt][12B nonce][ciphertext+16B GCM tag]
type EncryptedFileStore struct {
	path   string
	secret []byte
}

var vaultMagic = [4]byte{'V', 'P', 'N', 'W'}

const vaultVersion byte = 1

// NewEncryptedFileStore creates a file-backed AES-256-GCM WARP key store.
// If secret is empty, a machine/user-scoped key seed is derived automatically.
func NewEncryptedFileStore(filePath string, secret string) *EncryptedFileStore {
	if secret == "" {
		host, _ := os.Hostname()
		secret = "vpangn-warp-vault-v1:" + host + ":" + filepath.Clean(filePath)
	}
	return &EncryptedFileStore{
		path:   filePath,
		secret: []byte(secret),
	}
}

func (s *EncryptedFileStore) deriveKey(salt []byte) ([]byte, error) {
	r := hkdf.New(sha256.New, s.secret, salt, []byte("vpangn-warp-aes256gcm"))
	key := make([]byte, 32)
	if _, err := io.ReadFull(r, key); err != nil {
		return nil, err
	}
	return key, nil
}

// Save encrypts and atomically writes the WARP account to disk.
func (s *EncryptedFileStore) Save(account *Account) error {
	if account == nil {
		return errors.New("account must not be nil")
	}
	plaintext, err := json.Marshal(account)
	if err != nil {
		return fmt.Errorf("marshal warp account: %w", err)
	}

	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return fmt.Errorf("generate salt: %w", err)
	}
	key, err := s.deriveKey(salt)
	if err != nil {
		return fmt.Errorf("derive vault key: %w", err)
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return fmt.Errorf("generate nonce: %w", err)
	}

	header := make([]byte, 0, 4+1+len(salt)+len(nonce))
	header = append(header, vaultMagic[:]...)
	header = append(header, vaultVersion)
	header = append(header, salt...)
	header = append(header, nonce...)

	ciphertext := aead.Seal(nil, nonce, plaintext, header)
	blob := append(header, ciphertext...)

	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return fmt.Errorf("create vault dir: %w", err)
	}
	tmpPath := s.path + ".tmp"
	if err := os.WriteFile(tmpPath, blob, 0o600); err != nil {
		return fmt.Errorf("write vault tmp: %w", err)
	}
	if err := os.Rename(tmpPath, s.path); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("commit vault file: %w", err)
	}
	return nil
}

// Load decrypts and verifies the persisted WARP account.
func (s *EncryptedFileStore) Load() (*Account, error) {
	blob, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrAccountNotFound
		}
		return nil, fmt.Errorf("read vault file: %w", err)
	}

	const headerLen = 4 + 1 + 16 + 12
	if len(blob) <= headerLen {
		return nil, errors.New("corrupted warp vault: truncated file")
	}
	if blob[0] != vaultMagic[0] || blob[1] != vaultMagic[1] || blob[2] != vaultMagic[2] || blob[3] != vaultMagic[3] {
		return nil, errors.New("corrupted warp vault: invalid magic header")
	}
	if blob[4] != vaultVersion {
		return nil, fmt.Errorf("unsupported warp vault version %d", blob[4])
	}

	header := blob[:headerLen]
	salt := blob[5:21]
	nonce := blob[21:33]
	ciphertext := blob[headerLen:]

	key, err := s.deriveKey(salt)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	plaintext, err := aead.Open(nil, nonce, ciphertext, header)
	if err != nil {
		return nil, fmt.Errorf("decrypt warp vault (integrity check failed): %w", err)
	}

	var acc Account
	if err := json.Unmarshal(plaintext, &acc); err != nil {
		return nil, fmt.Errorf("unmarshal warp account: %w", err)
	}
	return &acc, nil
}

// Delete removes the persisted encrypted vault file.
func (s *EncryptedFileStore) Delete() error {
	if err := os.Remove(s.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
