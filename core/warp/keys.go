package warp

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"strings"

	"golang.org/x/crypto/curve25519"
)

const (
	// DefaultCloudflarePeerPublicKey is Cloudflare WARP's well-known WireGuard server public key.
	DefaultCloudflarePeerPublicKey = "bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo="
	DefaultWARPEndpointHost        = "engage.cloudflareclient.com"
	DefaultWARPEndpointPort        = 2408
)

// Account holds a registered Cloudflare WARP WireGuard credential set.
type Account struct {
	AccountID     string  `json:"account_id"`
	AccessToken   string  `json:"access_token"`
	LicenseKey    string  `json:"license_key,omitempty"`
	PrivateKey    string  `json:"private_key"`
	PublicKey     string  `json:"public_key"`
	PeerPublicKey string  `json:"peer_public_key"`
	ClientID      string  `json:"client_id"`
	Reserved      []uint8 `json:"reserved"`
	IPv4          string  `json:"ipv4"`
	IPv6          string  `json:"ipv6,omitempty"`
	EndpointHost  string  `json:"endpoint_host"`
	EndpointPort  uint16  `json:"endpoint_port"`
	CreatedAt     string  `json:"created_at"`
}

// GenerateKeyPair generates a WireGuard Curve25519 key pair encoded as Base64.
func GenerateKeyPair() (privateKeyB64 string, publicKeyB64 string, err error) {
	var priv [32]byte
	if _, err = rand.Read(priv[:]); err != nil {
		return "", "", fmt.Errorf("generate random private key: %w", err)
	}
	// Standard WireGuard Curve25519 clamping
	priv[0] &= 248
	priv[31] &= 127
	priv[31] |= 64

	var pub [32]byte
	curve25519.ScalarBaseMult(&pub, &priv)

	return base64.StdEncoding.EncodeToString(priv[:]), base64.StdEncoding.EncodeToString(pub[:]), nil
}

// DecodeReserved decodes Cloudflare WARP's Base64 client_id into the 3-byte WireGuard reserved field.
func DecodeReserved(clientID string) ([]uint8, error) {
	trimmed := strings.TrimSpace(clientID)
	if trimmed == "" {
		return []uint8{0, 0, 0}, nil
	}
	raw, err := base64.StdEncoding.DecodeString(trimmed)
	if err != nil {
		raw, err = base64.RawStdEncoding.DecodeString(trimmed)
		if err != nil {
			return nil, fmt.Errorf("decode client_id %q: %w", clientID, err)
		}
	}
	if len(raw) < 3 {
		return nil, fmt.Errorf("client_id decoded length %d is shorter than 3 bytes", len(raw))
	}
	return []uint8{raw[0], raw[1], raw[2]}, nil
}
